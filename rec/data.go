package rec

import (
	"errors"
	"fmt"
	"slices"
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
	var doubt []dataErr // failures that lean on a record itself at fault
	for _, e := range d.recs {
		if e.row == nil {
			continue
		}
		st.leans = false
		r, at, err := d.judge(e, st)
		switch {
		case err == nil:
			out = append(out, Stored{e.key, r})
		case st.leans:
			doubt = append(doubt, dataErr{at, err})
		default:
			d.fail(at, err)
		}
	}
	// A fault is told once, not wherever it is named; but records whose
	// only fault is each other's are still at fault.
	if len(d.errs) == 0 {
		d.errs = doubt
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

func (st *dataState) Each(t string, f func(*Record) bool) {
	for _, e := range st.d.recs {
		if e.rc != nil && e.rc.name == t {
			var k any
			if h := e.rc.keys[0].hole; h != "" {
				k = e.vals[h]
			}
			st.Get(t, k)
		}
	}
	st.State.Each(t, f)
}

// data is the reading of some .data files.
type data struct {
	s     *Schema
	files []File
	recs  []*dataRec
	keys  map[string]line // where each key is
	errs  []dataErr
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
		if l[0] != ' ' && l[0] != '\t' {
			e = &dataRec{at: at, vals: map[string]any{}, from: map[string]line{}}
			d.recs = append(d.recs, e)
			if err == nil {
				err = d.head(e, w)
			}
		} else if e == nil {
			if err == nil {
				err = errors.New("an indented line before any record")
			}
			d.fail(at, err)
			continue
		} else if e.rc == nil {
			continue // its first line is the error
		} else if err == nil {
			err = d.field(e, w, at)
		}
		if err != nil {
			e.bad = true
			d.fail(at, err)
		}
	}
}

// head reads a record's first line: its type, and the value its key holds.
func (d *data) head(e *dataRec, w []string) error {
	rc := d.s.recs[w[0]]
	if rc == nil {
		return fmt.Errorf("no record type %s", w[0])
	}
	if rc.hold == "rows" {
		return fmt.Errorf("%s is held as rows, the schema's alone", rc.name)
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
			return fmt.Errorf("%s has one record and no key, not %s", rc.name, w[1])
		}
	} else {
		if len(w) != 2 {
			return fmt.Errorf("want %s and its %s alone", rc.name, k.hole)
		}
		if t == nil {
			t = named(k.hole)
		}
		v, err := d.cell(t, w[1])
		if err != nil {
			return fmt.Errorf("%s: %w", k.hole, err)
		}
		e.vals[k.hole], e.from[k.hole] = v, e.at
		e.key += text(v)
	}
	if was, ok := d.keys[e.key]; ok {
		return fmt.Errorf("%s is at %s already", e.key, d.where(was))
	}
	d.keys[e.key] = e.at
	return nil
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
		var has []string
		for _, p := range e.rc.pos {
			has = append(has, fieldOf(p).name)
		}
		return fmt.Errorf("%s has no field %s; it has %s", e.rc.name, name, strings.Join(has, ", "))
	}
	if was, ok := e.from[name]; ok {
		return fmt.Errorf("%s is at %s already", name, d.where(was))
	}
	e.from[name] = at
	if p != f && len(w) == 1 && w[0] == "none" {
		e.vals[name] = nil
		return nil
	}
	t, _, _ := d.s.flatten(f.typ, nil)
	if t.base != "" {
		if len(w) != 1 {
			return fmt.Errorf("%s: want one value, not %d; a string with a space is quoted", name, len(w))
		}
		v, err := d.cell(t, w[0])
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		e.vals[name] = v
		return nil
	}
	if len(t.list) != 1 || t.list[0].alts != nil {
		return fmt.Errorf("%s: %w", name, errRows)
	}
	l := row.Row{}
	for _, c := range w {
		v, err := d.cell(t.list[0].typ, c)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		l = append(l, v)
	}
	e.vals[name] = l
	return nil
}

var errRows = errors.New("it holds more than values, which .data does not write")

// cell reads one value of type t.
func (d *data) cell(t *typ, c string) (any, error) {
	t, _, _ = d.s.flatten(t, nil)
	if t.base == "" {
		return nil, errRows
	}
	if c == "none" {
		return nil, fmt.Errorf(`want %s, not none (the word is quoted, "none")`, article(t.base))
	}
	return literal(t.base, c)
}

// whole lays a record out as its row, every field being stated.
func (d *data) whole(e *dataRec) bool {
	if e.bad {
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
		d.fail(e.at, fmt.Errorf("%s has no %s", e.key, strings.Join(miss, ", ")))
		return false
	}
	e.row = r
	return true
}

// judge decodes a record, live. Decode is the check; the walk before it, by
// Decode's own steps, finds the line of a field at fault.
func (d *data) judge(e *dataRec, st State) (*Record, line, error) {
	sc := &scope{map[string]any{}, nil}
	for i, p := range e.rc.pos {
		if _, err := (view{d.s, st}).decodePos([]*pos{p}, e.row[i+1:i+2], 0, sc, nil, true, e.rc.name); err != nil {
			return nil, e.from[fieldOf(p).name], err
		}
	}
	r, err := d.s.Decode(e.key, e.row, st, true)
	return r, e.at, err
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
				return nil, errors.New("a string with no closing quote")
			}
			if j < len(l) && l[j] != ' ' && l[j] != '\t' {
				return nil, errors.New("a string ends at its quote; a space follows it")
			}
		} else {
			for j < len(l) && l[j] != ' ' && l[j] != '\t' {
				j++
			}
			if l[i:j] == "#" {
				break
			}
			if strings.Contains(l[i:j], `"`) {
				return nil, fmt.Errorf("%s: a string that holds a quote is quoted", l[i:j])
			}
		}
		out = append(out, l[i:j])
		i = j
	}
	return out, nil
}
