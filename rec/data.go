package rec

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"repani.com/row"
)

// Data reads .data files (REC.t, Data): records as text, a line for each
// field, all the files' judged together, live, as writes into a stream
// that holds them and nothing else. It returns them in the files' order,
// or what is wrong, a line for each error, in order, naming its file and
// line.
func (s *Schema) Data(files ...File) ([]Stored, error) {
	d := &data{s: s, files: files, keys: map[string]line{}}
	for i, f := range files {
		d.read(i, f.Text)
	}
	var bodies []Body
	for _, e := range d.recs {
		if !d.whole(e) {
			continue
		}
		b, err := row.Encode(e.row)
		if err != nil {
			e.row = nil
			d.fail(e.at, err)
			continue
		}
		bodies = append(bodies, Body{e.key, b})
	}
	st := &dataState{State: s.State(bodies), d: d}
	var out []Stored
	for _, e := range d.recs {
		if e.row == nil {
			continue
		}
		if r := d.judge(e, st); r != nil {
			out = append(out, Stored{e.key, r})
		}
	}
	// A fault is told once, not wherever it is named; but records whose
	// only fault is each other's are still at fault.
	if len(d.errs) == 0 {
		d.errs = d.doubt
	}
	if len(d.errs) > 0 {
		return nil, d.err()
	}
	return out, nil
}

// dataState is the records' state, and whether a lookup since leans was
// last cleared named a record the files have and the state does not: one
// at fault.
type dataState struct {
	State
	d     *data
	leans bool
}

func (st *dataState) Get(t string, k any) *Record {
	r := st.State.Get(t, k)
	if r == nil {
		for _, kt := range st.d.s.Keys(t) {
			key := kt.Prefix
			if k != nil {
				key += text(k)
			}
			if _, ok := st.d.keys[key]; ok {
				st.leans = true
			}
		}
	}
	return r
}

// Each reads the records there are, then, when f still wants one, asks for
// each the files have: one at fault may be what it looks for.
func (st *dataState) Each(t string, f func(*Record) bool) {
	more := true
	st.State.Each(t, func(r *Record) bool {
		more = f(r)
		return more
	})
	for _, e := range st.d.recs {
		if more && e.rc != nil && e.rc.name == t {
			var k any
			if h := e.rc.keys[0].hole; h != "" {
				k = e.vals[h]
			}
			st.Get(t, k)
		}
	}
}

// data is the reading of some .data files.
type data struct {
	s     *Schema
	files []File
	recs  []*dataRec
	keys  map[string]line // where each key is
	errs  []dataErr
	doubt []dataErr // failures that lean on a record or a field itself at fault
}

type line struct{ file, n int } // n from 1

type dataErr struct {
	at  line
	err error
}

// dataRec is a record as it is read: its fields' values, each from a line.
type dataRec struct {
	rc   *recType // nil when its first line is at fault
	at   line
	key  string
	vals map[string]any
	from map[string]line
	bad  bool    // an error is told already
	off  bool    // its first line is at fault, and says nothing of its fields
	row  row.Row // nil until it is whole
}

func (d *data) fail(at line, err error) { d.errs = append(d.errs, dataErr{at, err}) }

func (d *data) where(at line) string { return fmt.Sprintf("%s:%d", d.files[at.file].Name, at.n) }

func (d *data) err() error {
	slices.SortStableFunc(d.errs, func(a, b dataErr) int {
		return slices.Compare([]int{a.at.file, a.at.n}, []int{b.at.file, b.at.n})
	})
	var errs []error
	for _, e := range d.errs {
		errs = append(errs, fmt.Errorf("%s: %w", d.where(e.at), e.err))
	}
	return errors.Join(errs...)
}

// read reads one file's lines into records.
func (d *data) read(file int, text string) {
	var e *dataRec
	for i, l := range strings.Split(text, "\n") {
		at := line{file, i + 1}
		l = strings.TrimSuffix(l, "\r")
		w, err := dataCells(l)
		if err == nil && len(w) == 0 {
			continue
		}
		if err == nil && e != nil && e.rc != nil && l[0] != ' ' && l[0] != '\t' && d.unindented(e, w) {
			e.bad = true
			d.fail(at, fmt.Errorf("no record type %s; it is a field of %s: indent its line", w[0], e.rc.name))
			if err := d.field(e, w, at); err != nil {
				d.fail(at, err)
			}
			continue
		}
		if l[0] != ' ' && l[0] != '\t' {
			e = &dataRec{at: at, vals: map[string]any{}, from: map[string]line{}}
			d.recs = append(d.recs, e)
			if err == nil {
				err = d.head(e, w)
			}
			e.off = err != nil
		} else if e == nil {
			if err == nil {
				err = errors.New("an indented line before any record; a record starts at the line's start, with its type")
			}
			d.fail(at, err)
			continue
		} else if e.rc == nil {
			continue // its first line is the error
		} else if err == nil {
			err = d.field(e, w, at)
		} else {
			d.stated(e, strings.Fields(l)[0], at)
		}
		if err != nil {
			e.bad = true
			d.fail(at, err)
		}
	}
}

// unindented: the line at a line's start is a field of the record above,
// not a record.
func (d *data) unindented(e *dataRec, w []string) bool {
	return d.s.recs[w[0]] == nil && e.rc.pos != nil && slices.ContainsFunc(e.rc.pos, func(p *pos) bool { return fieldOf(p).name == w[0] })
}

// head reads a record's first line: its type, and the value its key holds.
func (d *data) head(e *dataRec, w []string) error {
	rc := d.s.recs[w[0]]
	if rc == nil {
		return fmt.Errorf("no record type %s; %s", w[0], d.headHint(w))
	}
	if rc.hold == "rows" {
		return fmt.Errorf("%s is held as rows, the schema's alone: leave this record out", rc.name)
	}
	k := rc.keys[0]
	t := k.typ
	for _, p := range rc.pos {
		f := fieldOf(p)
		if f.alts != nil {
			return fmt.Errorf("%s has a group of alternatives, which .data does not write", rc.name)
		}
		if k.hole != "" && f.name == k.hole {
			t = f.typ
		}
	}
	e.rc, e.key = rc, k.prefix
	if k.hole == "" {
		if len(w) > 1 {
			return fmt.Errorf("%s has one record and no key, not %s; write %s alone%s", rc.name, strings.Join(w[1:], " "), rc.name, d.belongs(rc, w[1:]))
		}
	} else {
		if t == nil {
			t = named(k.hole)
		}
		if len(w) != 2 {
			like := rc.name + " " + d.valueLike(t)
			if len(w) > 2 {
				like = d.oneValue(rc.name, t, w[1:])
			}
			return fmt.Errorf("want %s and its %s alone; write %s", rc.name, k.hole, like)
		}
		v, err := d.cell(t, w[1])
		if err != nil {
			return fmt.Errorf("%s: %w", k.hole, err)
		}
		if text(v) == "" {
			return fmt.Errorf("%s: an empty key; write %s and a value for its %s", k.hole, rc.name, k.hole)
		}
		e.vals[k.hole], e.from[k.hole] = v, e.at
		e.key += text(v)
	}
	if was, ok := d.keys[e.key]; ok {
		why := "each " + rc.name + " has a " + k.hole + " of its own"
		if k.hole == "" {
			why = "there is one " + rc.name + " record"
		}
		return fmt.Errorf("%s is at %s already; %s", e.key, d.where(was), why)
	}
	d.keys[e.key] = e.at
	return nil
}

// headHint is for a line at a line's start that names no record type.
func (d *data) headHint(w []string) string {
	t := w[0]
	switch {
	case strings.HasPrefix(t, "```"):
		return "a .data file holds its records alone: leave out the ``` lines"
	case strings.HasPrefix(t, "//"), strings.HasPrefix(t, "#"), strings.HasPrefix(t, "--"):
		return "a comment starts with # and a space"
	}
	if a, b, ok := strings.Cut(t, "/"); ok && d.s.recs[a] != nil && b != "" {
		return "write " + a + " " + b
	}
	rest := ""
	if len(w) > 1 {
		rest = " " + strings.Join(w[1:], " ")
	}
	if t == "-" && len(w) > 1 && d.s.recs[w[1]] != nil {
		return "a record starts with its type: write" + rest
	}
	if c := strings.Trim(t, ":[]{}"); c != t && d.s.recs[c] != nil {
		return "a record starts with its type alone: write " + c + rest
	}
	if n := near(t, d.s.order); n != "" {
		return "did you mean " + n + "?"
	}
	if len(w) == 1 && len(d.s.order) == 1 && headName.FindString(t) == t && d.s.recs[d.s.order[0]].keys[0].hole != "" {
		return "a record starts with its type: write " + d.s.order[0] + " " + t
	}
	return "the record types are " + strings.Join(d.s.order, ", ")
}

// belongs is where the values after a record's type go, its key having no
// hole: the field each is a value of, if one is.
func (d *data) belongs(rc *recType, w []string) string {
	if len(w) == 1 {
		for _, p := range rc.pos {
			f := fieldOf(p)
			if _, err := d.cell(f.typ, w[0]); err == nil {
				return ", and a value on its field's line, as " + f.name + " " + w[0]
			}
		}
	}
	return ", and each value on its field's line"
}

// field reads a field's line: its name, then its value, or a list's values.
func (d *data) field(e *dataRec, w []string, at line) error {
	var p, f *pos
	for _, p = range e.rc.pos {
		if f = fieldOf(p); f.name == w[0] {
			break
		}
		f = nil
	}
	name, w := w[0], w[1:]
	if f == nil {
		return d.noField(e, name, w, at)
	}
	if was, ok := e.from[name]; ok {
		why := "a field is stated once, a list's values all on its line"
		if was == e.at && name == e.rc.keys[0].hole {
			why = "the record's first line states it: leave this line out"
		}
		return fmt.Errorf("%s is at %s already; %s", name, d.where(was), why)
	}
	e.from[name] = at
	if p != f && len(w) == 1 && w[0] == "none" {
		e.vals[name] = nil
		return nil
	}
	t, _, _ := d.s.flatten(f.typ, nil)
	if t.base != "" {
		if len(w) == 0 {
			hint := "write " + name + " " + d.valueLike(f.typ)
			if t.base == "str" {
				hint = "write " + name + ` "" for an empty string`
			}
			if p != f {
				hint = "write " + name + " none"
			}
			return fmt.Errorf("%s: want one value, not 0; %s", name, hint)
		}
		if len(w) > 1 {
			return fmt.Errorf("%s: want one value, not %d; write %s", name, len(w), d.oneValue(name, t, w))
		}
		v, err := d.cell(t, w[0])
		if err != nil {
			if p != f && nothing[strings.ToLower(w[0])] {
				return fmt.Errorf("%s: %s is not %s; write %s none", name, w[0], article(t.base), name)
			}
			return fmt.Errorf("%s: %w", name, err)
		}
		e.vals[name] = v
		return nil
	}
	if len(t.list) != 1 || t.list[0].alts != nil {
		return fmt.Errorf("%s: %w", name, errRows)
	}
	if len(w) == 1 && (w[0] == "none" || w[0] == "[]") {
		return fmt.Errorf("%s: want a list, not %s; an empty list is its name alone: write %s", name, w[0], name)
	}
	l := row.Row{}
	for _, c := range w {
		v, err := d.cell(t.list[0].typ, c)
		if err != nil {
			if plain := unlisted(w); !slices.Equal(plain, w) {
				return fmt.Errorf("%s: %s: a list's values are parted by spaces, with no commas or brackets; write %s", name, c, strings.Join(append([]string{name}, plain...), " "))
			}
			return fmt.Errorf("%s: %w", name, err)
		}
		l = append(l, v)
	}
	e.vals[name] = l
	return nil
}

// nothing is what stands for no value elsewhere.
var nothing = map[string]bool{"null": true, "nil": true, "n/a": true, "na": true, "-": true, "empty": true, "undefined": true, `""`: true}

// stated marks a field as given by a line that cannot be read, so that the
// record is not said to lack it too.
func (d *data) stated(e *dataRec, name string, at line) {
	for _, p := range e.rc.pos {
		if _, ok := e.from[name]; !ok && fieldOf(p).name == name {
			e.from[name] = at
		}
	}
}

// noField tells of a line that names no field of its record. One that
// names it with a colon is read as it was meant, so that the rest of what
// is wrong is told too.
func (d *data) noField(e *dataRec, name string, w []string, at line) error {
	var has []string
	for _, p := range e.rc.pos {
		has = append(has, fieldOf(p).name)
	}
	hint := ""
	plain := strings.Trim(name, ":,=\"'")
	switch {
	case plain != name && slices.Contains(has, plain):
		hint = "a field's line is its name and its value, with a space and no colon: write " + strings.Join(append([]string{plain}, w...), " ")
		if _, ok := e.from[plain]; !ok {
			if err := d.field(e, append([]string{plain}, w...), at); err != nil {
				d.fail(at, err)
			}
		}
	case name == "#" || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "//"):
		hint = "a comment starts with # and a space"
	case name == "-":
		hint = "a list's values stand on its field's line, parted by spaces"
	case name == e.rc.keys[0].hole:
		hint = "the record's first line states it: leave this line out"
	case near(name, has) != "":
		hint = "did you mean " + near(name, has) + "?"
		d.stated(e, near(name, has), at)
	case d.s.recs[name] != nil:
		hint = "a record starts at the line's start: do not indent it"
	default:
		hint = "leave it out, or add it to the schema"
	}
	if has == nil {
		return fmt.Errorf("%s has no field %s, and no others; %s", e.rc.name, name, hint)
	}
	return fmt.Errorf("%s has no field %s; it has %s; %s", e.rc.name, name, strings.Join(has, ", "), hint)
}

// unlisted is a list's values without the commas and brackets of another
// language's list.
func unlisted(w []string) []string {
	var out []string
	for _, c := range w {
		if c = strings.Trim(c, "[](),;"); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// oneValue is a line as it gives its one value, where w is more.
func (d *data) oneValue(name string, t *typ, w []string) string {
	t, _, _ = d.s.flatten(t, nil)
	if (w[0] == "=" || w[0] == ":") && len(w) > 1 {
		w = w[1:]
	}
	noted := false
	for i, c := range w {
		if i > 0 && (strings.HasPrefix(c, "//") || strings.HasPrefix(c, "#")) {
			w, noted = w[:i], true
			break
		}
	}
	if len(w) == 1 {
		if noted {
			return name + " " + w[0] + ": a comment starts with # and a space"
		}
		return name + " " + w[0]
	}
	if t.base == "str" {
		v := strings.Join(w, " ")
		for _, q := range []string{"'", "“”", "‘’", "`"} {
			v = strings.Trim(v, q)
		}
		return name + " " + quote(strings.ReplaceAll(v, `"`, ""))
	}
	if t.base != "" {
		if m := mend(t.base, strings.Join(w, " ")); m != "" {
			return name + " " + m
		}
	}
	return name + " " + d.valueLike(t) + ", a value having no space"
}

// valueLike is what a value of type t is written like: its choices, or
// its base type's form.
func (d *data) valueLike(t *typ) string {
	t, _, cs := d.s.flatten(t, nil)
	for _, c := range cs {
		if c.c.isIn && c.c.elems != nil && c.c.elems[0].table == "" {
			return c.c.elems[0].lit
		}
	}
	return map[string]string{"int": "12", "dec": "12.50", "f64": "12.5", "bool": "true", "date": "2027-01-31", "utc": "2027-01-31T06:30:00Z",
		"time": "06:30", "dur": "1h30m", "bin": "0x0aff", "str": `"a string"`}[t.base]
}

// lineOf is a field's line as it might be, for a record that lacks it.
func (d *data) lineOf(rc *recType, n string) string {
	for _, p := range rc.pos {
		f := fieldOf(p)
		if f.name != n {
			continue
		}
		if p != f {
			return `"` + n + ` none" if it has none`
		}
		if t, _, _ := d.s.flatten(f.typ, nil); t.list != nil {
			return `"` + n + `" alone if it is empty`
		}
	}
	return n + " with its value"
}

var errRows = errors.New("it holds more than values, which .data does not write; its type is a base type or a list of one, [x:str]")

// cell reads one value of type t.
func (d *data) cell(t *typ, c string) (any, error) {
	t, _, _ = d.s.flatten(t, nil)
	if t.base == "" {
		return nil, errRows
	}
	if c == "none" {
		return nil, fmt.Errorf(`want %s, not none; only a field whose type ends in ? may have none (the word itself is quoted, "none")`, article(t.base))
	}
	v, err := literal(t.base, c)
	if err == nil {
		return v, nil
	}
	if m := mend(t.base, c); m != "" {
		return nil, fmt.Errorf("%s is not %s; write %s", c, article(t.base), m)
	}
	return nil, errors.New(misread(t.base, c, err))
}

var (
	dayParts = regexp.MustCompile(`^(\d{4})[-/.](\d\d?)[-/.](\d\d?)$`)
	clock    = regexp.MustCompile(`^(\d\d?)(?::(\d\d))?(?::(\d\d))? ?([aApP][mM])?$`)
	instant  = regexp.MustCompile(`^(\d{4}-\d\d-\d\d)[T ](\d\d:\d\d)(:\d\d)?(Z|[+-]\d\d:\d\d)?$`)
	amount   = regexp.MustCompile(`^[€$£¥]?(-?\d{1,3}(?:,\d{3})+|-?\d+)(\.\d+)?[€$£¥%]?$`)
	span     = regexp.MustCompile(`^(\d+) ?(d|days?|h|hrs?|hours?|min|mins|minutes?|s|secs?|seconds?)$`)
)

// mend is how s, no value of a base type, is written as one, when what it
// means is plain; else "".
func mend(base, s string) string {
	if len(s) > 1 && s[0] == '"' {
		if v, err := row.ParseValue("str", s); err == nil {
			s, _ = v.(string)
			if _, err := literal(base, s); err == nil {
				return s
			}
		}
	}
	out := ""
	two := func(n string) string { return strings.Repeat("0", max(0, 2-len(n))) + n }
	switch base {
	case "bool":
		out = map[string]string{"true": "true", "yes": "true", "on": "true", "false": "false", "no": "false", "off": "false"}[strings.ToLower(s)]
	case "date":
		if m := dayParts.FindStringSubmatch(s); m != nil {
			out = m[1] + "-" + two(m[2]) + "-" + two(m[3])
		}
	case "time":
		if m := clock.FindStringSubmatch(s); m != nil && m[2]+m[4] != "" {
			h, _ := strconv.Atoi(m[1])
			if m[4] != "" {
				if h < 1 || h > 12 {
					return ""
				}
				if h %= 12; strings.EqualFold(m[4], "pm") {
					h += 12
				}
			}
			if m[2] == "" {
				m[2] = "00"
			}
			if out = two(strconv.Itoa(h)) + ":" + m[2]; m[3] != "" {
				out += ":" + m[3]
			}
		}
	case "utc":
		if m := instant.FindStringSubmatch(s); m != nil {
			if m[3] == "" {
				m[3] = ":00"
			}
			if m[4] == "" {
				m[4] = "Z"
			}
			out = m[1] + "T" + m[2] + m[3] + m[4]
		}
	case "int", "dec", "f64":
		if m := amount.FindStringSubmatch(s); m != nil {
			out = strings.ReplaceAll(m[1], ",", "")
			if base != "int" || strings.Trim(m[2], ".0") != "" {
				out += m[2]
			}
		}
	case "dur":
		if m := span.FindStringSubmatch(s); m != nil {
			out = m[1] + m[2][:1]
			if n, err := strconv.Atoi(m[1]); m[2][0] == 'd' && err == nil && n < 1e6 {
				out = strconv.Itoa(n*24) + "h"
			}
		}
	}
	if _, err := literal(base, out); out == "" || err != nil || out == s {
		return ""
	}
	return out
}

// judgeHint is what to write for a field whose value its type refuses: a
// decimal at its scale, a list without commas, a key that is there.
func (d *data) judgeHint(e *dataRec, f *pos, item any, sc *scope) string {
	items := []any{item}
	t, _, cs := d.s.flatten(f.typ, nil)
	if l, ok := item.(row.Row); ok && len(t.list) == 1 {
		items = l
		if _, _, cs = d.s.flatten(t.list[0].typ, nil); cs == nil {
			return ""
		}
		var w []string
		for _, x := range l {
			w = append(w, text(x))
		}
		if plain := unlisted(w); !slices.Equal(plain, w) {
			return "a list's values are parted by spaces, with no commas or brackets: write " + strings.Join(append([]string{f.name}, plain...), " ")
		}
	}
	for _, bc := range cs {
		if x, ok := item.(row.Decimal); ok && bc.c.isScale {
			n, err := (view{d.s, nil}).scaleOf(bc, sc)
			for err == nil && x.Scale < n && x.Mantissa < 1e14 && x.Mantissa > -1e14 {
				x.Scale++
				x.Mantissa *= 10
			}
			if err == nil && x != item && x.Scale == n {
				return "write " + text(x)
			}
		}
		if !bc.c.isIn || len(bc.c.elems) != 1 || bc.c.elems[0].table == "" || bc.c.elems[0].field != "" {
			continue
		}
		rc := d.s.recs[bc.c.elems[0].table]
		var keys []string
		for _, r := range d.s.rows[rc.name] {
			keys = append(keys, strings.TrimPrefix(r.Key, rc.keys[0].prefix))
		}
		for _, r := range d.recs {
			if r.rc == rc {
				keys = append(keys, strings.TrimPrefix(r.key, rc.keys[0].prefix))
			}
		}
		for _, x := range items {
			if slices.Contains(keys, text(x)) {
				continue
			}
			if n := near(text(x), keys); n != "" {
				return "did you mean " + n + "?"
			}
			if len(keys) == 0 || len(keys) > 12 {
				return "it is the key of a " + rc.name + " record, and none has this one"
			}
			return "the " + rc.name + " records are " + strings.Join(keys, ", ") + ": name one, or add " + rc.name + " " + cellOf(text(x))
		}
	}
	return ""
}

// cellOf is a str as .data writes it, bare when it may be.
func cellOf(s string) string {
	if s == "" || s == "none" || s == "#" || strings.ContainsAny(s, " \t\"") {
		return quote(s)
	}
	return s
}

// whole lays a record out as its row, every field being stated.
func (d *data) whole(e *dataRec) bool {
	if e.rc == nil || e.off {
		return false
	}
	r := row.Row{e.rc.name}
	var miss []string
	for _, p := range e.rc.pos {
		n := fieldOf(p).name
		if _, ok := e.from[n]; !ok {
			miss = append(miss, n)
		}
		r = append(r, e.vals[n])
	}
	if miss != nil {
		var add []string
		for _, n := range miss {
			add = append(add, d.lineOf(e.rc, n))
		}
		d.fail(e.at, fmt.Errorf("%s has no %s; every field is stated: add %s", e.key, strings.Join(miss, ", "), strings.Join(add, ", ")))
	}
	if miss != nil || e.bad {
		return false
	}
	e.row = r
	return true
}

// judge decodes a record, live: Decode is the check. One it refuses is nil,
// and is walked by Decode's own steps past the first failure: each field at
// its line, the key, then, when none of these has a fault of its own, every
// check. A failure that leans on a fault elsewhere goes in doubt and hides
// no other: the checks still run, and read that field as the file has it.
func (d *data) judge(e *dataRec, st *dataState) *Record {
	r, refused := d.s.Decode(e.key, e.row, st, true)
	if refused == nil {
		return r
	}
	r = &Record{e.rc.name, map[string]any{}}
	sc, v := &scope{r.Fields, nil}, view{d.s, st}
	own, leant := len(d.errs), len(d.doubt)
	tell := func(at line, err error) {
		if st.leans {
			d.doubt = append(d.doubt, dataErr{at, err})
		} else {
			d.fail(at, err)
		}
	}
	bad := map[string]bool{}
	for i, p := range e.rc.pos {
		f, item := fieldOf(p), e.row[i+1]
		st.leans = scaledBy(f.typ, bad)
		if _, err := v.decodePos([]*pos{p}, row.Row{item}, 0, sc, nil, true, e.rc.name); err != nil {
			if h := d.judgeHint(e, f, item, sc); h != "" {
				said, _, _ := strings.Cut(err.Error(), "; did you mean")
				err = errors.New(said + "; " + h)
			}
			tell(e.from[f.name], err)
			bad[f.name] = true
			if l, ok := item.(row.Row); ok {
				item = []any(l)
			}
			r.Fields[f.name] = item
		}
	}
	if h := e.rc.keys[0].hole; h != "" {
		st.leans = false
		if err := v.keyFields(e.rc, e.key, sc, true); err != nil && !bad[h] {
			tell(e.at, err)
		}
		r.Fields[h] = e.vals[h]
	}
	if len(d.errs) == own {
		for _, c := range e.rc.checks {
			st.leans = false
			if err := v.runCheck(e.rc, c, r); err != nil {
				tell(e.at, err)
			}
		}
	}
	if len(d.errs) == own && len(d.doubt) == leant {
		d.fail(e.at, refused) // Decode's word stands, whatever the walk finds
	}
	return nil
}

// scaledBy: a type's scale is looked up by one of the fields in bad.
func scaledBy(t *typ, bad map[string]bool) bool {
	return slices.ContainsFunc(t.args, func(a string) bool { return bad[a] }) ||
		slices.ContainsFunc(t.cons, func(c *cons) bool { return bad[c.key] }) ||
		len(t.list) == 1 && scaledBy(t.list[0].typ, bad)
}

// fieldOf is the field of an x?, or p itself.
func fieldOf(p *pos) *pos {
	if len(p.alts) == 2 && len(p.alts[0]) == 1 && p.alts[1][0].typ == nil {
		return p.alts[0][0]
	}
	return p
}

// dataCells splits a line at its spaces and tabs, a quoted string being one
// cell; a # alone begins a comment.
func dataCells(l string) ([]string, error) {
	var out []string
	for i := 0; i < len(l); {
		if l[i] == ' ' || l[i] == '\t' {
			i++
			continue
		}
		j := i
		if l[i] == '"' {
			for j++; j < len(l) && l[j] != '"'; j++ {
				if l[j] == '\\' {
					j++
				}
			}
			if j++; j > len(l) {
				return nil, errors.New("a string with no closing quote; it opens and closes on one line, and a quote inside it is written \\\"")
			}
			if j < len(l) && l[j] != ' ' && l[j] != '\t' {
				return nil, errors.New("a string ends at its quote; a space follows it, and a quote inside a string is written \\\"")
			}
		} else {
			for j < len(l) && l[j] != ' ' && l[j] != '\t' {
				j++
			}
			if l[i:j] == "#" {
				break
			}
			if strings.Contains(l[i:j], `"`) {
				return nil, fmt.Errorf("%s: a string that holds a quote is quoted, and the quote inside written \\\"", l[i:j])
			}
		}
		out = append(out, l[i:j])
		i = j
	}
	return out, nil
}
