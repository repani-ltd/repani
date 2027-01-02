package rec

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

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
	src   map[string]string // each statement's text, by name, spacing aside
}

type pos struct {
	name string   // the field; "" for none
	typ  *typ     // nil for none
	alts [][]*pos // a group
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

type recType struct {
	name   string
	where  string // file:line of its statement, for errors
	pos    []*pos
	keys   []key
	hold   string
	rows   [][]string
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
			cells[r.Key] = strings.Join(nc.rows[i], " ")
		}
		for i, r := range current.rows[name] {
			switch c, ok := cells[r.Key]; {
			case !ok:
				errs = append(errs, fmt.Errorf("%s: its row %s gone", name, r.Key))
			case c != strings.Join(rc.rows[i], " "):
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
	k     byte // 'n' name, 'l' literal, 's' string, 'p' pattern, 'k' key, 'o' punctuation, 0 end
	s     string
	after bool // a space before it: a type's arguments, money(cur), have none
}

// lex reads a statement's tokens; lexExpr a check's, where / divides and
// starts no pattern.
func lex(src string) []tok     { return lexer(src, true) }
func lexExpr(src string) []tok { return lexer(src, false) }

func lexer(src string, patterns bool) []tok {
	var out []tok
	keys := false
	sp := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
	spaced := false
	for i := 0; i < len(src); {
		c := src[i]
		before := len(out)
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
				out = append(out, tok{'n', w, false})
			case "|":
				out = append(out, tok{'o', w, false})
			default:
				out = append(out, tok{'k', w, false})
			}
		case c == '"' || c == '/' && patterns:
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) {
				panic("unterminated " + string(c))
			}
			if c == '"' {
				out = append(out, tok{'s', src[i : j+1], false})
			} else {
				out = append(out, tok{'p', src[i+1 : j], false})
			}
			i = j + 1
		case c >= 'a' && c <= 'z' || c == '_':
			j := i
			for j < len(src) && (src[j] >= 'a' && src[j] <= 'z' || src[j] >= '0' && src[j] <= '9' || src[j] == '_') {
				j++
			}
			out = append(out, tok{'n', src[i:j], false})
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
			out = append(out, tok{'l', src[i:j], false})
			i = j
		case strings.HasPrefix(src[i:], ">=") || strings.HasPrefix(src[i:], "<=") ||
			strings.HasPrefix(src[i:], "!=") || strings.HasPrefix(src[i:], "=="):
			out = append(out, tok{'o', src[i : i+2], false})
			i += 2
		default:
			out = append(out, tok{'o', string(c), false})
			i++
		}
		if len(out) > before {
			out[before].after = spaced
			spaced = false
		}
	}
	return append(out, tok{})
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
	where string // file:line, for errors
}

// failure is a parse error, carried by panic within a statement.
type failure string

func (p *parser) peek() tok { return p.t[p.i] }
func (p *parser) next() tok { t := p.t[p.i]; p.i++; return t }
func (p *parser) is(s string) bool {
	t := p.peek()
	return (t.k == 'o' || t.k == 'n') && t.s == s
}
func (p *parser) fail(f string, a ...any) {
	at := quote(p.peek().s)
	if p.peek().k == 0 {
		at = "the end"
	}
	panic(failure(fmt.Sprintf("%s: %s, at %s", p.where, fmt.Sprintf(f, a...), at)))
}
func (p *parser) expect(s string) {
	if !p.is(s) {
		p.fail("want %s", s)
	}
	p.i++
}
func (p *parser) name() string {
	t := p.next()
	if t.k != 'n' {
		p.i--
		p.fail("want a name")
	}
	return t.s
}

// File is one .rec file: its name, for errors, and its text.
type File struct{ Name, Text string }

// Parse reads a schema's .rec files together, in order, and checks them
// (REC.t): an app's own file and, say, a generated one of rows beside it.
func Parse(files ...File) (s *Schema, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(failure); ok {
				s, err = nil, fmt.Errorf("rec: %s", string(f))
				return
			}
			if m, ok := r.(string); ok {
				s, err = nil, fmt.Errorf("rec: %s", m)
				return
			}
			panic(r)
		}
	}()
	s = &Schema{defs: map[string]*typeDef{}, recs: map[string]*recType{}, rows: map[string][]Stored{}}
	type stmt struct {
		head   string
		where  string
		rows   [][]string
		checks []string
		cwhere []string
	}
	var ss []*stmt
	for _, f := range files {
		begun := false
		for n, l := range strings.Split(f.Text, "\n") {
			where := fmt.Sprintf("%s:%d", f.Name, n+1)
			l = stripComment(l)
			t := strings.TrimSpace(l)
			switch {
			case t == "":
			case l[0] != ' ' && l[0] != '\t':
				ss = append(ss, &stmt{head: l, where: where})
				begun = true
			case !begun:
				panic(failure(where + ": an indented line before any statement"))
			case t == "-" || strings.HasPrefix(t, "- "):
				ss[len(ss)-1].rows = append(ss[len(ss)-1].rows, splitCells(strings.TrimPrefix(t, "-")))
			case strings.HasPrefix(t, "check "):
				ss[len(ss)-1].checks = append(ss[len(ss)-1].checks, strings.TrimPrefix(t, "check "))
				ss[len(ss)-1].cwhere = append(ss[len(ss)-1].cwhere, where)
			default:
				ss[len(ss)-1].head += "\n" + l
			}
		}
	}
	s.src = map[string]string{}
	for _, st := range ss {
		p := &parser{t: lex(st.head), where: st.where}
		n := p.name()
		// its text, spacing aside, its checks with it: what Compatible
		// compares
		s.src[n] = strings.Join(append([]string{strings.Join(strings.Fields(st.head), " ")}, st.checks...), "\n  check ")
		switch {
		case p.hasEquals():
			d := &typeDef{where: st.where}
			if p.is("(") {
				p.next()
				for !p.is(")") {
					d.params = append(d.params, p.name())
					if p.is(",") {
						p.next()
					}
				}
				p.next()
			}
			p.expect("=")
			d.typ = p.typ()
			if len(st.rows) > 0 || len(st.checks) > 0 {
				p.fail("a named type has no rows or checks")
			}
			if s.defs[n] != nil || s.recs[n] != nil {
				p.fail("%s twice", n)
			}
			s.defs[n] = d
			s.named = append(s.named, n)
		default:
			r := &recType{name: n, where: st.where, rows: st.rows}
			r.pos = p.fields(func() bool { return p.is("at") })
			p.expect("at")
			for {
				t := p.next()
				if t.k != 'k' {
					p.i--
					p.fail("want a key")
				}
				r.keys = append(r.keys, p.key(t.s))
				if !p.is("|") {
					break
				}
				p.next()
			}
			if p.is("once") || p.is("rows") {
				r.hold = p.next().s
			}
			for i, c := range st.checks {
				r.checks = append(r.checks, parseCheck(c, st.cwhere[i]))
			}
			if s.defs[n] != nil || s.recs[n] != nil {
				p.fail("%s twice", n)
			}
			s.recs[n] = r
			s.order = append(s.order, n)
		}
		if p.peek().k != 0 {
			p.fail("trailing")
		}
	}
	s.lint()
	s.loadRows()
	return s, nil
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

func (p *parser) key(s string) key {
	i := strings.IndexByte(s, '{')
	if i < 0 {
		return key{prefix: s}
	}
	if !strings.HasSuffix(s, "}") || strings.Count(s, "{") != 1 {
		p.fail("a key has at most one hole, at its end")
	}
	k := key{prefix: s[:i]}
	hole := s[i+1 : len(s)-1]
	if n, t, ok := strings.Cut(hole, ":"); ok {
		k.hole = n
		k.typ = (&parser{t: lex(t), where: p.where}).typ()
	} else {
		k.hole = hole
	}
	return k
}

func (p *parser) fields(stop func() bool) []*pos {
	var ps []*pos
	for !stop() {
		if p.peek().k == 0 {
			p.fail("unterminated fields")
		}
		ps = append(ps, p.field())
	}
	return ps
}

func noneAlt() []*pos { return []*pos{{}} }

func (p *parser) field() *pos {
	if p.is("(") {
		p.next()
		g := &pos{}
		for {
			if p.is("none") {
				p.next()
				g.alts = append(g.alts, noneAlt())
			} else {
				g.alts = append(g.alts, p.fields(func() bool { return p.is("|") || p.is(")") }))
			}
			if p.is(")") {
				p.next()
				break
			}
			p.expect("|")
		}
		if p.is("?") {
			p.next()
			g.alts = append(g.alts, noneAlt())
		}
		return g
	}
	f := &pos{name: p.name()}
	if p.is(":") {
		p.next()
		f.typ = p.typ()
	} else {
		f.typ = named(f.name)
	}
	if p.is("?") {
		p.next()
		return &pos{alts: [][]*pos{{f}, noneAlt()}}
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
	switch {
	case p.is("{"):
		p.next()
		t = &typ{row: p.fields(func() bool { return p.is("}") })}
		p.next()
	case p.is("["):
		p.next()
		t = &typ{list: p.fields(func() bool { return p.is("]") })}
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
			p.expect("|")
		}
	default:
		t = named(p.name())
		if t.ref != "" && p.is("(") && !p.peek().after { // money(cur); "person (" is a group after it

			p.next()
			for !p.is(")") {
				t.args = append(t.args, p.name())
				if p.is(",") {
					p.next()
				}
			}
			p.next()
		}
	}
	for {
		tk := p.peek()
		switch {
		case tk.k == 'p':
			p.next()
			t.cons = append(t.cons, &cons{pat: p.pattern(tk.s)})
		case tk.k == 'o' && cmpOK[tk.s] != nil && tk.s != "==":
			p.next()
			t.cons = append(t.cons, &cons{op: tk.s, lit: p.next().s})
		case p.is("len") || p.is("bytes"):
			w := p.next().s
			op := p.next()
			if op.k != 'o' || cmpOK[op.s] == nil || op.s == "!=" || op.s == "==" {
				p.fail("%s takes >, >=, < or <=", w)
			}
			t.cons = append(t.cons, &cons{count: true, bytes: w == "bytes", op: op.s, lit: p.next().s})
		case p.is("scale"):
			p.next()
			c := &cons{isScale: true}
			if p.peek().k == 'l' {
				c.scale = p.next().s
			} else {
				c.table = p.name()
				p.expect("[")
				c.key = p.name()
				p.expect("]")
				p.expect(".")
				c.field = p.name()
			}
			t.cons = append(t.cons, c)
		case p.is("in"):
			p.next()
			c := &cons{isIn: true}
			if p.is("(") {
				p.next()
				for !p.is(")") {
					c.elems = append(c.elems, p.elem())
				}
				p.next()
			} else {
				c.elems = append(c.elems, p.elem())
			}
			t.cons = append(t.cons, c)
		default:
			return t
		}
	}
}

// elem is a reference (a name: T or T.f) or a literal (anything else).
func (p *parser) elem() elem {
	t := p.next()
	switch t.k {
	case 'n':
		e := elem{table: t.s}
		if p.is("[") {
			p.fail("a domain is every record's value: %s or %s.f; %s[k] is one record, in a check", t.s, t.s, t.s)
		}
		if p.is(".") {
			p.next()
			e.field = p.name()
		}
		return e
	case 'l', 's':
		return elem{lit: t.s}
	}
	p.i--
	p.fail("want a reference or a literal")
	return elem{}
}

// pattern compiles a pattern anchored at both ends, "." matching any
// character, in the part of regular expressions Go and JavaScript (with its
// u flag) read alike: no lookaround, backreferences, flags, POSIX classes,
// \p, \b, or \s (whose spaces differ).
func (p *parser) pattern(s string) *regexp.Regexp {
	for _, bad := range []string{"(?=", "(?!", "(?<", `\p`, `\P`, `\b`, `\B`, `\s`, `\S`, "[[:", `\x{`} {
		if strings.Contains(s, bad) {
			p.fail("pattern /%s/ uses %s, which Go and JavaScript read apart", s, bad)
		}
	}
	if regexp.MustCompile(`\\u([^{]|$)`).MatchString(s) {
		p.fail("pattern /%s/ uses \\u without braces, which Go and JavaScript read apart", s)
	}
	if i := strings.Index(s, "(?"); i >= 0 && !strings.HasPrefix(s[i:], "(?:") {
		p.fail("pattern /%s/ uses (?, which Go and JavaScript read apart", s)
	}
	if regexp.MustCompile(`\\[1-9]`).MatchString(s) {
		p.fail("pattern /%s/ has a backreference", s)
	}
	// A character by its code point, \u{2028} as JavaScript reads it, is
	// Go's \x{2028}; a pattern holds no \x{ of its own (above).
	re, err := regexp.Compile("^(?s:" + strings.ReplaceAll(s, `\u{`, `\x{`) + ")$")
	if err != nil {
		p.fail("pattern /%s/: %v", s, err)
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
// plain fields of base types only, each key once.
func (s *Schema) loadRows() {
	for _, name := range s.order {
		rc := s.recs[name]
		bad := func(f string, a ...any) { panic(failure(rc.where + ": " + name + ": " + fmt.Sprintf(f, a...))) }
		if rc.hold == "rows" && len(rc.rows) == 0 {
			bad("held as rows, it has no row")
		}
		seen := map[string]bool{}
		for _, cells := range rc.rows {
			if len(cells) != len(rc.pos) {
				bad("row %v: %d cells for %d fields", cells, len(cells), len(rc.pos))
			}
			items := row.Row{name}
			k := rc.keys[0].prefix
			for i, p := range rc.pos {
				if p.alts != nil {
					bad("a record with rows has plain fields of base types only")
				}
				term, _, _ := s.flatten(p.typ, nil)
				if term.base == "" {
					bad("a record with rows has plain fields of base types only")
				}
				if !strings.HasPrefix(cells[i], `"`) && strings.Contains(cells[i], `"`) {
					bad("row %v: a bare cell holds no quote", cells)
				}
				v, err := literal(term.base, cells[i])
				if err != nil {
					bad("row %v: %v", cells, err)
				}
				items = append(items, v)
				if p.name == rc.keys[0].hole {
					k += text(v)
				}
			}
			if seen[k] {
				bad("two rows under %s", k)
			}
			seen[k] = true
			r, err := s.Decode(k, items, nil, false)
			if err != nil {
				bad("row %v: %v", cells, err)
			}
			s.rows[name] = append(s.rows[name], Stored{k, r})
		}
	}
}
