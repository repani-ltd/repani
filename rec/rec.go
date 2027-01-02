package rec

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"repani.com/row"
)

// Record is a record's fields by name. A field holds what ROW decodes
// (string, int64, bool, row.Decimal, row.Day, ...), except that a nested row
// or record is a *Record, a repeated one a []any, and an absent one nil.
type Record struct {
	Type   string // the record type; "" for a nested row
	Fields map[string]any
}

// State is a stream's records as they now stand, read by references.
type State interface {
	// Get returns the stored record of type typ whose key field is k (k is
	// nil for a type with one key and no field), or nil.
	Get(typ string, k any) *Record
	// Each calls f with each stored record of type typ until f is false.
	Each(typ string, f func(*Record) bool)
}

// Key is one key template: a prefix and the field its hole names, if any.
type Key struct{ Prefix, Hole string }

// Stored is a record with its key.
type Stored struct {
	Key string
	Rec *Record
}

// Schema is a parsed .rec file.
type Schema struct {
	defs  map[string]*typeDef
	named []string // the named types, in the files' order
	recs  map[string]*recType
	order []string
	rows  map[string][]Stored
	errs  []string          // what is wrong, as it is found
	src   map[string]string // each statement's text, by name, spacing aside
}

type pos struct {
	name  string   // the field; "" for none
	where string   // its file:line, for errors
	typ   *typ     // nil for none
	alts  [][]*pos // a group
}

type typ struct {
	base  string
	ref   string
	args  []string
	row   []*pos
	list  []*pos
	union []*typ
	cons  []*cons
}

type cons struct {
	pat               *regexp.Regexp
	op, lit           string
	count             bool // len: a row's items, or with bytes a str's or bin's bytes
	bytes             bool
	isScale           bool
	scale             string
	table, key, field string
	isIn              bool
	elems             []elem
}

type elem struct{ table, field, lit string }

type typeDef struct {
	params []string
	typ    *typ
	where  string // its statement's file and line
}

type key struct {
	prefix, hole string
	typ          *typ
}

// cells is one row's, and its file:line.
type cells struct {
	c     []string
	where string
}

type recType struct {
	name   string
	where  string // file:line of its statement, for errors
	pos    []*pos
	keys   []key
	hold   string
	rows   []cells
	own    map[string]bool // the fields its positions hold
	fields map[string]bool // those, and the fields its key declares
	checks []*check
}

var bases = map[string]bool{"str": true, "int": true, "dec": true, "f64": true, "bool": true,
	"date": true, "utc": true, "time": true, "dur": true, "bin": true}

// Types returns the record types, in the file's order.
func (s *Schema) Types() []string { return append([]string(nil), s.order...) }

// Keys returns a record type's key templates.
func (s *Schema) Keys(t string) []Key {
	var ks []Key
	for _, k := range s.recs[t].keys {
		ks = append(ks, Key{k.prefix, k.hole})
	}
	return ks
}

// Hold returns how a record type is held: "once", "rows" (its rows alone:
// no store holds a record of it), or "" (put again).
func (s *Schema) Hold(t string) string { return s.recs[t].hold }

// Rows returns a record type's rows in the file: records in every stream,
// beneath what is stored.
func (s *Schema) Rows(t string) []Stored { return s.rows[t] }

// Compatible reports, nil, whether next keeps every record current
// accepts (REC.t, Checking, C11): each statement of current (a named
// type, a record type with its key and checks) is in next unchanged,
// spacing aside, and so is each of its rows; next adds statements and
// rows, and nothing else. Any other change is reported, a looser one
// too and a check dropped: what is stored was judged by current, and
// whether a change keeps all of it is not for text to prove. A new rule
// is a new record type.
func Compatible(current, next *Schema) error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(current.src)) {
		switch was, now := current.src[name], next.src[name]; {
		case now == "":
			errs = append(errs, fmt.Errorf("%s: gone", name))
		case now != was:
			errs = append(errs, fmt.Errorf("%s: changed: was %q, now %q", name, was, now))
		}
	}
	for _, name := range current.order {
		rc, nc := current.recs[name], next.recs[name]
		if nc == nil {
			continue // said above
		}
		cells := map[string]string{}
		for i, r := range next.rows[name] {
			cells[r.Key] = strings.Join(nc.rows[i].c, " ")
		}
		for i, r := range current.rows[name] {
			switch c, ok := cells[r.Key]; {
			case !ok:
				errs = append(errs, fmt.Errorf("%s: its row %s gone", name, r.Key))
			case c != strings.Join(rc.rows[i].c, " "):
				errs = append(errs, fmt.Errorf("%s: its row %s changed", name, r.Key))
			}
		}
	}
	return errors.Join(errs...)
}

// CheckError is a record refused by one of its checks, named Check: a
// program words the refusal by the name.
type CheckError struct{ Check, Msg string }

func (e *CheckError) Error() string { return e.Msg }

// KeyOf is the key a record is stored under, by its type's first template:
// the prefix and the value of the field its hole names, which a record
// carries as it carries its own (a decoded one has it from its key).
func (s *Schema) KeyOf(r *Record) (string, error) {
	rc := s.recs[r.Type]
	if rc == nil {
		return "", fmt.Errorf("no record type %s", quote(r.Type))
	}
	k := rc.keys[0]
	if k.hole == "" {
		return k.prefix, nil
	}
	v := r.Fields[k.hole]
	if v == nil {
		return "", fmt.Errorf("%s: no %s, which its key holds", r.Type, k.hole)
	}
	return k.prefix + text(v), nil
}

// Valid reports whether v is a value of the named type (a base type or one
// the schema names), checked as a field of it would be alone: nil when it
// is, else why not.
func (s *Schema) Valid(name string, v any) error {
	if s.defs[name] == nil && !bases[name] {
		return fmt.Errorf("no type %s", quote(name))
	}
	if d := s.defs[name]; d != nil && len(d.params) > 0 {
		return fmt.Errorf("%s takes %s, which only a record has", name, plural(len(d.params), "argument"))
	}
	_, err := view{s, nil}.decodeItem(named(name), v, &scope{map[string]any{}, nil}, nil, false, name)
	return err
}

// Body is a stored row as a stream holds it: its key and its bytes.
type Body struct {
	Key  string
	Body []byte
}

// State is the stream that bodies make, as a State: a record is decoded
// when a reference first reads it, so the order they came in does not
// matter. A body that does not decode is no record; one empty is deleted.
func (s *Schema) State(bodies []Body) State {
	m := &bodyStore{by: map[string][]byte{}}
	// keys in the order they first appear; the last body under one stands
	for _, b := range bodies {
		if _, had := m.by[b.Key]; !had {
			m.keys = append(m.keys, b.Key)
		}
		m.by[b.Key] = b.Body
	}
	return s.StateOf(m)
}

// Store is a stream as a store holds it, read for StateOf: Body is the
// body stored under a key, empty for none; Each calls f with each key
// that begins with prefix and its body, until f returns false.
type Store interface {
	Body(key string) []byte
	Each(prefix string, f func(key string, body []byte) bool)
}

// StateOf is the stream a store holds, as a State read through it: a
// record is read and decoded when a reference first reads it, by its key
// or by the prefixes of its type's templates, so a check costs what it
// names, never the stream whole (REC.t, Checks). A body that does not
// decode is no record; one empty is deleted.
func (s *Schema) StateOf(store Store) State {
	return &storeState{s: s, store: store, memo: map[string]*Record{}}
}

// bodyStore is the bodies State is given, as a Store.
type bodyStore struct {
	by   map[string][]byte
	keys []string
}

func (m *bodyStore) Body(key string) []byte { return m.by[key] }

func (m *bodyStore) Each(prefix string, f func(string, []byte) bool) {
	for _, k := range m.keys {
		if strings.HasPrefix(k, prefix) && !f(k, m.by[k]) {
			return
		}
	}
}

type storeState struct {
	s     *Schema
	store Store
	memo  map[string]*Record
}

// at is the record under key, decoded from the body body gives, once.
func (st *storeState) at(key string, body func() []byte) *Record {
	if r, ok := st.memo[key]; ok {
		return r
	}
	st.memo[key] = nil // a record whose checks read itself reads nothing
	b := body()
	if len(b) == 0 {
		return nil
	}
	items, err := row.Decode(b)
	if err != nil {
		return nil
	}
	r, err := st.s.Decode(key, items, st, false)
	if err != nil {
		return nil
	}
	st.memo[key] = r
	return r
}

func (st *storeState) Get(t string, k any) *Record {
	for _, kt := range st.s.Keys(t) {
		key := kt.Prefix
		if k != nil {
			key += text(k)
		}
		if r := st.at(key, func() []byte { return st.store.Body(key) }); r != nil && r.Type == t {
			return r
		}
	}
	return nil
}

// Each reads the records of type t by its templates' prefixes, one scan
// each; a key is under one of a type's templates at most (REC.t, Keys).
func (st *storeState) Each(t string, f func(*Record) bool) {
	for _, kt := range st.s.Keys(t) {
		more := true
		st.store.Each(kt.Prefix, func(key string, b []byte) bool {
			if r := st.at(key, func() []byte { return b }); r != nil && r.Type == t {
				more = f(r)
			}
			return more
		})
		if !more {
			return
		}
	}
}

// ---------------------------------------------------------------- lexing

type tok struct {
	k      byte // 'n' name, 'l' literal, 's' string, 'p' pattern, 'k' key, 'o' punctuation, 0 end
	s      string
	after  bool // a space before it: a type's arguments, money(cur), have none
	i, end int  // where it stands in the source
}

// lex reads a statement's tokens; lexExpr a check's, where / divides and
// starts no pattern.
// open is called for a string or a pattern its line does not close, with
// where it starts and how it reads closed.
type opened func(i int, msg, hint string)

func lex(src string, open opened) []tok     { return lexer(src, true, open) }
func lexExpr(src string, open opened) []tok { return lexer(src, false, open) }

func lexer(src string, patterns bool, open opened) []tok {
	var out []tok
	keys := false
	sp := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
	spaced := false
	for i := 0; i < len(src); {
		c := src[i]
		i0, before := i, len(out)
		switch {
		case sp(c):
			i++
			spaced = true
			continue
		case keys:
			j := i
			for j < len(src) && !sp(src[j]) {
				j++
			}
			w := src[i:j]
			i = j
			switch w {
			case "once", "rows":
				keys = false
				out = append(out, tok{k: 'n', s: w})
			case "|":
				out = append(out, tok{k: 'o', s: w})
			default:
				out = append(out, tok{k: 'k', s: w})
			}
		case c == '"' || c == '/' && patterns:
			j := i + 1
			for j < len(src) && src[j] != c && src[j] != '\n' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) || src[j] != c {
				w := src[i : i+1+strings.IndexAny(src[i+1:]+" ", " \t\n)]")]
				what := "string"
				if c == '/' {
					what = "pattern"
				}
				as := w
				if c == '/' {
					as, _ = unanchored(w[1:])
					as = "/" + as
				}
				open(i, fmt.Sprintf("the %s %s has no closing %c", what, w, c), "write "+as+string(c))
			}
			if c == '"' {
				out = append(out, tok{k: 's', s: src[i : j+1]})
			} else {
				out = append(out, tok{k: 'p', s: src[i+1 : j]})
			}
			i = j + 1
		case c >= 'a' && c <= 'z' || c == '_':
			j := i
			for j < len(src) && (src[j] >= 'a' && src[j] <= 'z' || src[j] >= '0' && src[j] <= '9' || src[j] == '_') {
				j++
			}
			out = append(out, tok{k: 'n', s: src[i:j]})
			keys = src[i:j] == "at"
			i = j
		case c >= '0' && c <= '9' || patterns && (c == '-' || c == '+' || c >= 'A' && c <= 'Z'):
			// a sign starts a literal in a statement (> -5); in a check it is
			// the parser's, unary or binary, and a literal is a number: 2-1 is
			// a subtraction
			chars := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz._:+-"
			if !patterns {
				chars = "0123456789."
			}
			j := i + 1
			for j < len(src) && strings.IndexByte(chars, src[j]) >= 0 {
				j++
			}
			out = append(out, tok{k: 'l', s: src[i:j]})
			i = j
		case strings.HasPrefix(src[i:], ">=") || strings.HasPrefix(src[i:], "<=") ||
			strings.HasPrefix(src[i:], "!=") || strings.HasPrefix(src[i:], "=="):
			out = append(out, tok{k: 'o', s: src[i : i+2]})
			i += 2
		default:
			_, n := utf8.DecodeRuneInString(src[i:])
			out = append(out, tok{k: 'o', s: src[i : i+n]})
			i += n
		}
		if len(out) > before {
			out[before].after = spaced
			out[before].i, out[before].end = i0, i
			spaced = false
		}
	}
	return append(out, tok{after: true, i: len(src), end: len(src)})
}

// stripComment drops a # comment: a # at the line's start or after a
// space, followed by a space or the end, outside a string or a pattern.
func stripComment(l string) string {
	var in byte
	for i := 0; i < len(l); i++ {
		switch c := l[i]; {
		case in != 0 && c == '\\':
			i++
		case c == in:
			in = 0
		case in == 0 && c == '"':
			in = c
		case in == 0 && c == '#' && (i == 0 || l[i-1] == ' ') && (i+1 == len(l) || l[i+1] == ' '):
			return strings.TrimRight(l[:i], " \t")
		}
	}
	return l
}

// ---------------------------------------------------------------- parsing

type parser struct {
	t     []tok
	i     int
	src   string
	lines []string          // the file:line of each of the source's lines
	at    string            // what it reads, for errors: a record's name, a.b its field
	known map[string]string // every statement's name, and its file:line
	errs  *[]string
	last  int  // the token its latest field starts at
	list  bool // it reads a list's fields
}

// failure is a parse error, carried by panic within a statement.
type failure string

func (p *parser) peek() tok { return p.t[p.i] }

// next is the next token; the last, the end, is never passed.
func (p *parser) next() tok {
	t := p.t[p.i]
	if t.k != 0 {
		p.i++
	}
	return t
}
func (p *parser) is(s string) bool { return isTok(p.peek(), s) }

func isTok(t tok, s string) bool { return (t.k == 'o' || t.k == 'n') && t.s == s }

// ahead is the token n past the next one.
func (p *parser) ahead(n int) tok { return p.t[min(p.i+n, len(p.t)-1)] }

// where is the file:line of a place in the source.
func (p *parser) where(i int) string {
	n := strings.Count(strings.TrimRight(p.src[:i], " \t\n"), "\n")
	if i < len(p.src) {
		n = strings.Count(p.src[:i], "\n")
	}
	return p.lines[n]
}

// said is a message as it is told: its place, what is wrong, then what to
// write instead.
func (p *parser) said(i int, msg, hint string) string {
	m := p.where(i) + ": "
	if p.at != "" {
		m += p.at + ": "
	}
	m += msg
	if hint != "" {
		m += "; " + hint
	}
	return m
}

// fail ends the statement's reading; note tells an error and reads on.
func (p *parser) fail(msg, hint string) {
	t := p.peek()
	at := "the end"
	if t.k != 0 {
		at = quote(t.s)
	}
	if h := p.swallowed(); h != "" {
		hint = h
	}
	panic(failure(p.said(t.i, msg+", at "+at, hint)))
}

func (p *parser) note(i int, msg, hint string) { *p.errs = append(*p.errs, p.said(i, msg, hint)) }

func (p *parser) expect(s, hint string) {
	if !p.is(s) {
		p.fail("want "+s, hint)
	}
	p.i++
}

func (p *parser) name(want, hint string) string {
	t := p.next()
	if t.k != 'n' {
		if t.k != 0 {
			p.i--
		}
		p.fail("want "+want, hint)
	}
	return t.s
}

// File is one .rec file: its name, for errors, and its text.
type File struct{ Name, Text string }

// stmt is a statement as its lines are gathered.
type stmt struct {
	head   string
	where  []string // of each line of head
	rows   []cells
	checks []string
	cwhere []string
}

// Parse reads a schema's .rec files together, in order, and checks them
// (REC.t): an app's own file and, say, a generated one of rows beside it.
// Its error holds a line for each thing wrong: every statement's reading,
// then, when all read, every field's and check's own faults.
func Parse(files ...File) (*Schema, error) {
	s := &Schema{defs: map[string]*typeDef{}, recs: map[string]*recType{}, rows: map[string][]Stored{}, src: map[string]string{}}
	var ss []*stmt
	known := map[string]string{}
	for _, f := range files {
		begun := false
		for n, l := range strings.Split(f.Text, "\n") {
			where := fmt.Sprintf("%s:%d", f.Name, n+1)
			l = stripComment(l)
			t := strings.TrimSpace(l)
			switch {
			case t == "":
			case l[0] != ' ' && l[0] != '\t':
				ss = append(ss, &stmt{head: l, where: []string{where}})
				begun = true
				if n := headName.FindString(l); n != "" && known[n] == "" {
					known[n] = where
				}
			case !begun:
				s.errs = append(s.errs, where+": an indented line before any statement; a statement starts at the line's start")
			case t == "-" || strings.HasPrefix(t, "- "):
				st := ss[len(ss)-1]
				st.rows = append(st.rows, cells{splitCells(strings.TrimPrefix(t, "-")), where})
			case strings.HasPrefix(t, "check "):
				st := ss[len(ss)-1]
				st.checks = append(st.checks, strings.TrimPrefix(t, "check "))
				st.cwhere = append(st.cwhere, where)
			default:
				st := ss[len(ss)-1]
				st.head += "\n" + l
				st.where = append(st.where, where)
			}
		}
	}
	for _, st := range ss {
		s.statement(st, known)
	}
	if len(s.errs) == 0 {
		s.circles()
	}
	if len(s.errs) == 0 {
		s.lint()
	}
	if len(s.errs) == 0 {
		s.loadRows()
	}
	if len(s.errs) > 0 {
		return nil, fmt.Errorf("rec: %s", strings.Join(s.errs, "\n"))
	}
	return s, nil
}

// headName is a statement's name, if it starts with one.
var headName = regexp.MustCompile(`^[a-z_][a-z0-9_]*`)

// told runs f, a part of the reading, and keeps the failure that ends it.
func (s *Schema) told(f func()) {
	defer func() {
		switch x := recover().(type) {
		case nil:
		case failure:
			s.errs = append(s.errs, string(x))
		default:
			panic(x)
		}
	}()
	f()
}

// newParser lexes src and stands at its start.
func newParser(src string, lines []string, at string, known map[string]string, errs *[]string, lexes func(string, opened) []tok) *parser {
	p := &parser{src: src, lines: lines, at: at, known: known, errs: errs}
	p.t = lexes(src, func(i int, msg, hint string) { panic(failure(p.said(i, msg, hint))) })
	return p
}

// statement reads one statement: a named type or a record type.
func (s *Schema) statement(st *stmt, known map[string]string) {
	n := headName.FindString(st.head)
	// its checks are read whether or not the rest of it is
	var checks []*check
	defer func() {
		for i, c := range st.checks {
			s.told(func() { checks = append(checks, parseCheck(c, st.cwhere[i], n, known, &s.errs)) })
		}
		if r := s.recs[n]; r != nil && r.where == st.where[0] {
			r.checks = checks
		}
	}()
	s.told(func() {
		if was := known[n]; n != "" && was != st.where[0] {
			panic(failure(fmt.Sprintf(`%s: %s twice; it is declared at %s. A record of it goes in a .data file, not here`, st.where[0], n, was)))
		}
		p := newParser(st.head, st.where, n, known, &s.errs, lex)
		if n == "" || p.t[1].i == p.t[0].end && !p.t[1].after && p.t[1].k == 'l' {
			p.at = ""
			p.fail("want a record type's or a named type's name", p.headHint())
		}
		if n == "at" && p.peek().k == 'n' && p.ahead(1).k == 'k' {
			p.at = ""
			p.fail("at begins no statement", "indent it, under its record's fields")
		}
		if n == "check" && !slices.ContainsFunc(p.t, func(t tok) bool { return t.k == 'k' }) && !p.hasEquals() {
			p.at = ""
			p.fail("a check begins no statement", "indent it, under its record")
		}
		p.next()
		// its text, spacing aside, its checks with it: what Compatible
		// compares
		s.src[n] = strings.Join(append([]string{strings.Join(strings.Fields(st.head), " ")}, st.checks...), "\n  check ")
		if p.hasEquals() {
			d := &typeDef{where: st.where[0]}
			if p.is("(") {
				p.next()
				for !p.is(")") {
					d.params = append(d.params, p.name("a parameter or )", ""))
					if p.is(",") {
						p.next()
					}
				}
				p.next()
			}
			if !p.is("=") {
				for !p.is("=") {
					p.next()
				}
				p.fail("a record's field takes no =", `a fixed value is a rule, as k:int in (5) or k:str in ("a"), and there are no default values`)
			}
			p.next()
			d.typ = p.typ()
			if len(st.rows) > 0 || len(st.checks) > 0 {
				p.fail("a named type has no rows or checks", "they go under a record type")
			}
			if p.peek().k != 0 {
				p.fail("trailing", "a named type is one type and its rules, as "+n+` = str in ("a" "b")`)
			}
			s.defs[n] = d
			s.named = append(s.named, n)
			return
		}
		r := &recType{name: n, where: st.where[0], rows: st.rows}
		r.pos = p.fields("at")
		p.next()
		for {
			if p.peek().k != 'k' {
				p.fail("want a key", "at is followed by the record's key, as "+p.keyLike())
			}
			r.keys = append(r.keys, p.key())
			if !p.is("|") {
				break
			}
			p.next()
		}
		if p.is("once") || p.is("rows") {
			r.hold = p.next().s
		}
		if p.peek().k != 0 {
			p.fail("trailing", "after the key come only once, rows, or | and another key: fields stand before at, a rule on the record is an indented check line, and a new statement starts at the line's start")
		}
		s.recs[n] = r
		s.order = append(s.order, n)
	})
}

// circles refuses a named type that is made of itself.
func (s *Schema) circles() {
	state := map[string]int{} // 1 while it is followed, 2 after
	var visit func(n string) bool
	var typs func(t *typ) bool
	all := func(ps []*pos) bool {
		var walk func(ps []*pos) bool
		walk = func(ps []*pos) bool {
			for _, p := range ps {
				if p.typ != nil && typs(p.typ) {
					return true
				}
				for _, a := range p.alts {
					if walk(a) {
						return true
					}
				}
			}
			return false
		}
		return walk(ps)
	}
	typs = func(t *typ) bool {
		for _, m := range t.union {
			if typs(m) {
				return true
			}
		}
		return t.ref != "" && visit(t.ref) || all(t.row) || all(t.list)
	}
	visit = func(n string) bool {
		d := s.defs[n]
		if d == nil || state[n] == 2 {
			return false
		}
		if state[n] == 1 {
			return true
		}
		state[n] = 1
		in := typs(d.typ)
		state[n] = 2
		return in
	}
	for _, n := range s.named {
		if visit(n) {
			s.errs = append(s.errs, fmt.Sprintf("%s: %s: a type made of itself; a named type stands for a base type, a list or a row, as %s = str", s.defs[n].where, n, n))
		}
	}
}

// hasEquals: a statement with "=" in it is a named type; records hold none.
func (p *parser) hasEquals() bool {
	for _, t := range p.t {
		if t.k == 'o' && t.s == "=" {
			return true
		}
	}
	return false
}

// key reads a key template, the next token.
func (p *parser) key() key {
	s := p.peek().s
	i := strings.IndexByte(s, '{')
	if i < 0 {
		p.next()
		return key{prefix: s}
	}
	j := strings.IndexByte(s, '}')
	switch {
	case j < 0:
		p.fail("a key has at most one hole, at its end, and this one is not closed", "write "+s+"}; a key holds no space")
	case strings.Count(s, "{") != 1:
		p.fail("a key has at most one hole, at its end", "write "+s[:j+1]+"; a record of two parts has one field that names it")
	case j != len(s)-1:
		p.fail("a key has at most one hole, at its end", "write "+s[:j+1])
	}
	k := key{prefix: s[:i]}
	hole := s[i+1 : len(s)-1]
	if n, t, ok := strings.Cut(hole, ":"); ok {
		k.hole = n
		q := newParser(t, []string{p.where(p.peek().i)}, p.at+" key "+n, p.known, p.errs, lex)
		k.typ = q.typ()
		if q.peek().k != 0 {
			q.fail("trailing", "a hole's type is a name, as {"+n+":str}")
		}
	} else {
		k.hole = hole
	}
	if !wholeName.MatchString(k.hole) {
		p.fail("want a field's name in the key's hole", "as "+p.keyLike())
	}
	p.next()
	return k
}

var wholeName = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// fields reads fields up to what ends them: "at", or a bracket it passes
// over for no one; "|" and ")" both end an alternative's.
func (p *parser) fields(end string) []*pos {
	var ps []*pos
	for !p.is(end) && !(end == ")" && p.is("|")) {
		t := p.peek()
		if end == "at" && t.k == 0 {
			p.fail("no at and key after the fields", "end it with its key, as "+p.keyLike())
		}
		if end != "at" && (t.k == 0 || isTok(t, "at") && p.ahead(1).k == 'k') {
			p.fail("want "+end, "a bracket is not closed")
		}
		ps = append(ps, p.field())
	}
	if len(ps) == 0 && end != "at" {
		p.fail("want a field", map[string]string{"]": "a list names its items: write [" + p.item() + ":str]",
			"}": "a row names its items, as {x:str y:int}"}[end])
	}
	return ps
}

func noneAlt() []*pos { return []*pos{{}} }

func (p *parser) field() *pos {
	where := p.where(p.peek().i)
	if p.is("(") {
		if args := p.apart(); args != "" {
			p.fail("a type's arguments touch its name", "write "+args)
		}
		p.next()
		g := &pos{where: where}
		for {
			if p.is("none") {
				p.next()
				g.alts = append(g.alts, noneAlt())
			} else {
				g.alts = append(g.alts, p.fields(")"))
			}
			if p.is(")") {
				p.next()
				break
			}
			p.expect("|", "")
		}
		if p.is("?") {
			p.next()
			g.alts = append(g.alts, noneAlt())
		}
		return g
	}
	t := p.peek()
	if t.k != 'n' || p.ruleAhead() {
		p.fail("want a field", p.strayHint())
	}
	p.last = p.i
	p.next()
	f := &pos{name: t.s, where: where}
	over := p.at
	p.at += "." + f.name
	if over == "" {
		p.at = f.name
	}
	switch nt := p.peek(); {
	case !nt.after && (nt.k == 'l' || isTok(nt, ".") || isTok(nt, "-")):
		p.at = over
		p.i--
		p.fail("want a field", misnamed(p.wordAt(t.i)))
	case p.is(":"):
		p.next()
		f.typ = p.typ()
	default:
		p.bare(over, t)
		f.typ = named(f.name)
	}
	p.at = over
	if p.is("?") {
		p.next()
		return &pos{where: where, alts: [][]*pos{{f}, noneAlt()}}
	}
	return f
}

func named(n string) *typ {
	if bases[n] {
		return &typ{base: n}
	}
	return &typ{ref: n}
}

var cmpOK = map[string]func(int) bool{">": func(r int) bool { return r > 0 }, ">=": func(r int) bool { return r >= 0 },
	"<": func(r int) bool { return r < 0 }, "<=": func(r int) bool { return r <= 0 },
	"!=": func(r int) bool { return r != 0 }, "==": func(r int) bool { return r == 0 }}

func (p *parser) typ() *typ {
	var t *typ
	list := p.list
	start := p.i
	switch {
	case p.is("{"):
		p.next()
		p.list = false
		t = &typ{row: p.fields("}")}
		p.next()
	case p.is("["):
		p.next()
		p.list = true
		t = &typ{list: p.fields("]")}
		p.next()
	case p.is("("):
		p.next()
		t = &typ{}
		for {
			t.union = append(t.union, p.typ())
			if p.is(")") {
				p.next()
				break
			}
			p.expect("|", "a union of record types is (x | y)")
		}
	default:
		tk := p.peek()
		if tk.k != 'n' {
			p.fail("want a type", p.typeHint())
		}
		p.untyped(tk)
		p.next()
		t = named(tk.s)
		if t.ref != "" && p.is("(") && !p.peek().after { // money(cur); "person (" is a group after it

			p.next()
			for !p.is(")") {
				t.args = append(t.args, p.name("a field's name or )", "a type's arguments are fields before it, as money(cur)"))
				if p.is(",") {
					p.next()
				}
			}
			p.next()
		}
	}
	p.list = list
	for {
		tk := p.peek()
		if t.list != nil && p.ruleAhead() && !p.is("len") {
			p.fail("a rule on a list's items", p.insideHint(start))
		}
		switch {
		case tk.k == 'p':
			t.cons = append(t.cons, &cons{pat: p.pattern(tk.s)})
			p.next()
		case tk.k == 'o' && cmpOK[tk.s] != nil && tk.s != "==":
			p.next()
			t.cons = append(t.cons, &cons{op: tk.s, lit: p.lit(tk.s)})
		case p.is("len") || p.is("bytes"):
			w := p.next().s
			op := p.peek()
			if op.k != 'o' || cmpOK[op.s] == nil || op.s == "!=" || op.s == "==" {
				p.fail(w+" takes >, >=, < or <=", "as "+w+" <= 10")
			}
			p.next()
			t.cons = append(t.cons, &cons{count: true, bytes: w == "bytes", op: op.s, lit: p.lit(op.s)})
		case p.is("scale"):
			p.next()
			c := &cons{isScale: true}
			if p.peek().k == 'l' {
				c.scale = p.next().s
			} else {
				const as = "a scale is a number, as dec scale 2, or looked up, as scale iso[cur].digits"
				c.table = p.name("a scale", as)
				p.expect("[", as)
				c.key = p.name("a field's name", as)
				p.expect("]", as)
				p.expect(".", as)
				c.field = p.name("a field's name", as)
			}
			t.cons = append(t.cons, c)
		case p.is("in"):
			p.next()
			t.cons = append(t.cons, p.domain())
		default:
			if p.is("[") && !tk.after {
				p.fail("trailing", "a list is written ["+p.item()+":"+p.text(start, p.i)+"]")
			}
			return t
		}
	}
}

// lit is the value a comparison takes.
func (p *parser) lit(op string) string {
	t := p.peek()
	if t.k != 'l' && t.k != 's' && !isTok(t, "true") && !isTok(t, "false") {
		p.fail("want a value after "+op, p.litHint(op))
	}
	return p.next().s
}

// domain reads what follows in: an elem, or several in parentheses.
func (p *parser) domain() *cons {
	c := &cons{isIn: true}
	start := p.i
	many := p.is("(")
	if many {
		p.next()
	}
	said := false
	for !many || !p.is(")") {
		t := p.peek()
		switch {
		case t.k == 0 || isTok(t, "at") && p.ahead(1).k == 'k':
			if many {
				p.fail("want a value or )", "the ( is not closed: write in "+p.choice(start))
			}
			fallthrough
		case t.k != 'n' && t.k != 'l' && t.k != 's':
			p.fail("want a reference or a literal", "the values stand in parentheses, parted by spaces, a str's in double quotes: write in "+p.choice(start))
		}
		p.next()
		if t.k != 'n' {
			c.elems = append(c.elems, elem{lit: t.s})
		} else {
			if p.is("[") {
				p.fail(fmt.Sprintf("a domain is every record's value: %s or %s.f; %s[k] is one record, in a check", t.s, t.s, t.s), "")
			}
			e := elem{table: t.s}
			if p.is(".") {
				p.next()
				e.field = p.name("a field's name", "")
			}
			c.elems = append(c.elems, e)
			if p.known[t.s] == "" && !said {
				said = true
				if !many { // the words that go on with it
					for p.peek().k == 'n' && p.ahead(1).s != ":" && p.ahead(1).k != 'k' && p.known[p.peek().s] == "" && !p.ruleAhead() {
						p.next()
					}
				}
				p.note(t.i, fmt.Sprintf("in %s, which is no record type", t.s), p.domainHint(t.s, start))
			}
		}
		if !many {
			if n := p.peek().k; t.k != 'n' && (n == 'l' || n == 's') {
				p.fail("trailing", "several values stand in parentheses: write in "+p.choice(start))
			}
			return c
		}
	}
	if len(c.elems) == 0 {
		p.fail("want a value", `in lists the values allowed, as in ("a" "b")`)
	}
	p.next()
	return c
}

// pattern compiles a pattern anchored at both ends, "." matching any
// character, in the part of regular expressions Go and JavaScript (with its
// u flag) read alike: no lookaround, backreferences, flags, POSIX classes,
// \p, \b, or \s (whose spaces differ).
func (p *parser) pattern(s string) *regexp.Regexp {
	if b, ok := bracketed(p.peek()); ok {
		p.fail("the pattern holds the list's ]", "its closing / goes before the ]: write /"+b+"/]")
	}
	for _, bad := range []string{"(?=", "(?!", "(?<", `\p`, `\P`, `\b`, `\B`, `\s`, `\S`, "[[:", `\x{`} {
		if strings.Contains(s, bad) {
			p.fail(fmt.Sprintf("pattern /%s/ uses %s, which Go and JavaScript read apart", s, bad), "")
		}
	}
	if regexp.MustCompile(`\\u([^{]|$)`).MatchString(s) {
		p.fail(fmt.Sprintf("pattern /%s/ uses \\u without braces, which Go and JavaScript read apart", s), "")
	}
	if i := strings.Index(s, "(?"); i >= 0 && !strings.HasPrefix(s[i:], "(?:") {
		p.fail(fmt.Sprintf("pattern /%s/ uses (?, which Go and JavaScript read apart", s), "")
	}
	if regexp.MustCompile(`\\[1-9]`).MatchString(s) {
		p.fail(fmt.Sprintf("pattern /%s/ has a backreference", s), "")
	}
	if strings.HasPrefix(s, "^") {
		p.note(p.peek().i, "the pattern /"+s+"/ starts with ^, and a pattern matches the whole value", wholeHint(s))
	}
	// A character by its code point, \u{2028} as JavaScript reads it, is
	// Go's \x{2028}; a pattern holds no \x{ of its own (above).
	re, err := regexp.Compile("^(?s:" + strings.ReplaceAll(s, `\u{`, `\x{`) + ")$")
	if err != nil {
		p.fail(fmt.Sprintf("pattern /%s/: %v", s, err), "")
	}
	return re
}

// splitCells splits a row into cells: bare words, or ROW strings.
func splitCells(l string) []string {
	var out []string
	for i := 0; i < len(l); {
		switch {
		case l[i] == ' ' || l[i] == '\t':
			i++
		case l[i] == '"':
			j := i + 1
			for j < len(l) && l[j] != '"' {
				if l[j] == '\\' {
					j++
				}
				j++
			}
			out = append(out, l[i:min(j+1, len(l))])
			i = j + 1
		default:
			j := i
			for j < len(l) && l[j] != ' ' && l[j] != '\t' {
				j++
			}
			out = append(out, l[i:j])
			i = j
		}
	}
	return out
}

// loadRows reads each record type's rows, as stored rows under their keys:
// plain fields of base types only, each key once. An error names its row.
func (s *Schema) loadRows() {
	for _, name := range s.order {
		rc := s.recs[name]
		if rc.hold == "rows" && len(rc.rows) == 0 {
			s.errs = append(s.errs, fmt.Sprintf(`%s: %s: held as rows, it has no row; each is an indented line starting "- "`, rc.where, name))
		}
		if len(rc.rows) == 0 {
			continue
		}
		plain := true
		var names []string
		for _, p := range rc.pos {
			if p.alts != nil {
				plain = false
				break
			}
			names = append(names, p.name)
			term, _, _ := s.flatten(p.typ, nil)
			plain = plain && term.base != ""
		}
		if !plain {
			s.errs = append(s.errs, fmt.Sprintf("%s: %s: a record with rows has plain fields of base types only; its records go in a .data file instead", rc.where, name))
			continue
		}
		seen := map[string]bool{}
		for _, r := range rc.rows {
			k, rec, msg := s.loadRow(rc, r.c, names)
			if msg == "" && seen[k] {
				msg = "two rows under " + k
			}
			if msg != "" {
				s.errs = append(s.errs, fmt.Sprintf("%s: %s: %s", r.where, name, msg))
				continue
			}
			seen[k] = true
			s.rows[name] = append(s.rows[name], Stored{k, rec})
		}
	}
}

// loadRow reads one row: its key and record, or what is wrong with it.
func (s *Schema) loadRow(rc *recType, cells, names []string) (string, *Record, string) {
	shown := "row " + strings.Join(cells, " ")
	if len(cells) != len(names) {
		return "", nil, fmt.Sprintf("%s: %s for %s: %s; a str with a space is quoted", shown,
			plural(len(cells), "value"), plural(len(names), "field"), strings.Join(names, " "))
	}
	items := row.Row{rc.name}
	k := rc.keys[0].prefix
	for i, p := range rc.pos {
		if !strings.HasPrefix(cells[i], `"`) && strings.Contains(cells[i], `"`) {
			return "", nil, shown + ": a bare cell holds no quote"
		}
		term, _, _ := s.flatten(p.typ, nil)
		v, err := literal(term.base, cells[i])
		if err != nil {
			return "", nil, fmt.Sprintf("%s: %s: %s", shown, p.name, misread(term.base, cells[i], err))
		}
		items = append(items, v)
		if p.name == rc.keys[0].hole {
			k += text(v)
		}
	}
	r, err := s.Decode(k, items, nil, false)
	if err != nil {
		return "", nil, shown + ": " + err.Error()
	}
	return k, r, ""
}
