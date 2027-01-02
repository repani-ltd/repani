package rec

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"repani.com/dec"
	"repani.com/row"
)

// A check is a record's invariant, written on an indented line under it:
// check Name: expr (REC.t, Checks). It reads the record's fields, records
// read by key, and, through unique, the other records of its type. One that
// reads only what never changes runs on decode; any other when a write
// lands. Its sums and comparisons of numbers are exact (repani.com/dec).
type check struct {
	name, src string
	x         expr
	live      bool
	keyed     bool // it reads a field only the key holds: judged under a key
	where     string
}

type expr any

type (
	xLit  struct{ v any }
	xPath struct{ names []string } // a field of the record, then fields of it
	// xLook is a record read by key, T[k].f..., or T[] for a type whose
	// key has no hole: the only way a check reaches another record.
	xLook struct {
		table string
		key   expr // nil for T[]
		names []string
	}
	xUn struct {
		op string // "-", "not", or a function: sum any all len distinct unique
		x  expr
	}
	xBin struct {
		op   string
		l, r expr
	}
)

var checkName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

var funcs = map[string]bool{"sum": true, "any": true, "all": true, "len": true, "distinct": true, "unique": true}

func parseCheck(src, where, of string, known map[string]string, errs *[]string) (c *check) {
	name, body, ok := strings.Cut(src, ":")
	name = strings.TrimSpace(name)
	if !ok || !checkName.MatchString(name) {
		panic(failure(where + ": a check is Name: expression, as check Order: first <= last"))
	}
	p := newParser(body, []string{where}, of+": "+name, known, errs, lexExpr)
	c = &check{name: name, src: strings.TrimSpace(body), where: where}
	c.x = p.or()
	if p.peek().k != 0 {
		p.fail("trailing", p.afterHint())
	}
	return c
}

func (p *parser) or() expr {
	l := p.and()
	for p.is("or") {
		p.next()
		l = xBin{"or", l, p.and()}
	}
	return l
}

func (p *parser) and() expr {
	l := p.not()
	for p.is("and") {
		p.next()
		l = xBin{"and", l, p.not()}
	}
	return l
}

func (p *parser) not() expr {
	if p.is("not") {
		p.next()
		return xUn{"not", p.not()}
	}
	l := p.sum()
	if t := p.peek(); t.k == 'o' && cmpOK[t.s] != nil {
		p.next()
		return xBin{t.s, l, p.sum()}
	}
	return l
}

func (p *parser) sum() expr {
	l := p.unary()
	for p.is("+") || p.is("-") {
		op := p.next().s
		l = xBin{op, l, p.unary()}
	}
	return l
}

func (p *parser) unary() expr {
	switch t := p.peek(); {
	case p.is("-"):
		p.next()
		return xUn{"-", p.unary()}
	case t.k == 'n' && funcs[t.s]:
		p.next()
		return xUn{t.s, p.unary()}
	case p.is("("):
		p.next()
		x := p.or()
		p.expect(")", "a ( is not closed")
		return x
	case t.k == 'n' && (t.s == "none" || t.s == "true" || t.s == "false"):
		p.next()
		return xLit{map[string]any{"none": nil, "true": true, "false": false}[t.s]}
	case t.k == 'n':
		n := p.name("a name", "")
		var names []string
		var look *xLook
		if p.is("[") {
			p.next()
			look = &xLook{table: n}
			if !p.is("]") {
				look.key = p.or()
			}
			p.expect("]", "a record is read by its key, as item[id].kind")
		} else {
			names = []string{n}
		}
		for p.is(".") {
			p.next()
			names = append(names, p.name("a field's name", ""))
		}
		if look != nil {
			look.names = names
			return *look
		}
		return xPath{names}
	case t.k == 's':
		p.next()
		v, err := row.ParseValue("str", t.s)
		if err != nil {
			p.fail(err.Error(), "")
		}
		return xLit{v}
	case t.k == 'l' && dated.MatchString(p.src[t.i:]):
		p.fail("a check has no dates or times written out", "one is a rule on the field, as day:date >= 2027-01-31, and a check compares fields")
	case t.k == 'l' && t.s[0] >= '0' && t.s[0] <= '9':
		p.next()
		typ := "int"
		if strings.Contains(t.s, ".") {
			typ = "dec"
		}
		v, err := row.ParseValue(typ, t.s)
		if err != nil {
			p.fail(err.Error(), "")
		}
		return xLit{v}
	}
	p.fail("want a value", p.valueHint())
	return nil
}

// dated is a date or a time where a check's number would start.
var dated = regexp.MustCompile(`^(\d{4}-\d\d-\d\d|\d\d?:\d\d)\b`)

// afterHint is for what follows a whole expression.
func (p *parser) afterHint() string {
	t, prev := p.peek(), tok{}
	if p.i > 0 {
		prev = p.t[p.i-1]
	}
	if prev.k == 'n' && prev.s == "if" || isTok(t, "then") || isTok(t, "implies") {
		return "if a then b is written not a or b"
	}
	switch t.s {
	case "=":
		return "equal is =="
	case "&":
		return "and is written and"
	case "|":
		return "or is written or"
	case "!":
		return "not is written not"
	case "in":
		i := p.i + 1
		if prev.k == 'n' && p.i > 1 && slices.Contains([]string{"all", "any"}, p.t[p.i-2].s) {
			return "a list of values is a rule on the list's item: write " + prev.s + ":[" + itemOf(prev.s) + ":str in " + p.choice(i) + "]"
		}
		if prev.k == 'n' {
			return "a list of values is a rule on the field: write " + prev.s + ":str in " + p.choice(i)
		}
		return "a list of values is a rule on a field, as k:str in " + p.choice(i)
	case "*", "/", "%":
		return "a check only adds, subtracts, sums and compares"
	case "(", ".":
		if prev.k == 'n' && prev.s == "in" && p.i > 2 && isTok(p.t[p.i-2], ".") {
			return "a list of values is a rule on the field, or on a list's item: write x:str in " + p.choice(p.i)
		}
		if prev.k == 'n' {
			return "there is no function " + prev.s + "; there are sum any all len distinct unique"
		}
	}
	return "a check is one expression: parts are joined by and, or"
}

// valueHint is for what stands where a value should.
func (p *parser) valueHint() string {
	t := p.peek()
	switch {
	case t.s == "'" || t.s == "“" || t.s == "‘":
		return "a string is in double quotes: write " + quote(p.ahead(1).s)
	case t.s == "!":
		return "not is written not"
	case t.s == "=" && p.i > 0 && isTok(p.t[p.i-1], "=="):
		return "equal is =="
	case t.s == "/":
		return `a pattern is a rule on a field, as k:str /[a-z]+/`
	case t.s == "[" || t.s == "{":
		return "a list of values is a rule on a field, as k:str in (1 2)"
	case t.k == 'o' && cmpOK[t.s] != nil:
		return "a comparison has a value on both sides, as a " + t.s + " b"
	}
	return "a value is a field, a number, a string in double quotes, true, false or none"
}

// kind is what a check's expression is known to give: number, list, or a
// base type; "" for what only a record tells.
func (s *Schema) kind(r *recType, x expr) string {
	switch e := x.(type) {
	case xLit:
		if e.v == nil {
			return ""
		}
		if _, ok := num(e.v); ok {
			return "number"
		}
		return row.TypeName(e.v)
	case xUn:
		switch e.op {
		case "-", "sum", "len":
			return "number"
		}
		return "bool"
	case xBin:
		if e.op == "+" || e.op == "-" {
			return "number"
		}
		return "bool"
	case xPath:
		t := fieldType(r, e.names[0])
		for _, k := range r.keys {
			if t == nil && k.hole == e.names[0] && !r.own[k.hole] {
				if t = k.typ; t == nil {
					t = named(k.hole)
				}
			}
		}
		if t == nil || len(e.names) > 1 {
			return ""
		}
		switch term, _, _ := s.flatten(t, nil); {
		case term.base == "int" || term.base == "dec":
			return "number"
		case term.list != nil:
			return "list"
		default:
			return term.base
		}
	}
	return ""
}

// lintKinds refuses what no record could pass or what would fail on every
// one: a comparison of two kinds, a sum of what is no number, a list's
// function on a value.
func (s *Schema) lintKinds(r *recType, c *check, x expr) {
	say := func(f string, a ...any) { panic(r.name + ": " + c.name + ": " + fmt.Sprintf(f, a...)) }
	switch e := x.(type) {
	case xBin:
		if e.op == "and" || e.op == "or" {
			return
		}
		a, b := s.kind(r, e.l), s.kind(r, e.r)
		if e.op == "+" || e.op == "-" {
			for i, k := range []string{a, b} {
				if k != "" && k != "number" {
					say("%s is %s, and %s takes numbers", shown([]expr{e.l, e.r}[i]), article(k), e.op)
				}
			}
			return
		}
		if a == "" || b == "" || a == b {
			return
		}
		hint := "; fields of one type compare"
		if p, ok := e.l.(xPath); ok {
			if l, ok := e.r.(xLit); ok && l.v != nil {
				val, typ := text(l.v), a
				if a == "str" {
					val = quote(val)
				}
				if a == "bool" {
					val = "true"
				}
				if a == "number" {
					typ = "int"
				}
				if e.op == "==" {
					val = "(" + val + ")"
				}
				hint = fmt.Sprintf("; a rule on the field does it, as %s:%s %s %s", p.names[0], typ, map[bool]string{true: "in", false: e.op}[e.op == "=="], val)
			}
		}
		say("%s is %s and %s %s: they never compare%s", shown(e.l), article(a), shown(e.r), article(b), hint)
	case xUn:
		if e.op == "not" || e.op == "-" || e.op == "unique" {
			return
		}
		if k := s.kind(r, e.x); k == "str" && e.op == "len" {
			say("len counts a list, and %s is a str; its length is a rule on the field, as %s:str bytes <= 10", shown(e.x), shown(e.x))
		} else if k != "" && k != "list" {
			say("%s takes a list, and %s is %s", e.op, shown(e.x), article(k))
		}
	}
}

// shown is an expression as a message names it.
func shown(x expr) string {
	switch e := x.(type) {
	case xLit:
		if str, ok := e.v.(string); ok {
			return quote(str)
		}
		return text(e.v)
	case xPath:
		return strings.Join(e.names, ".")
	case xLook:
		k := ""
		if e.key != nil {
			k = shown(e.key)
		}
		return strings.Join(append([]string{e.table + "[" + k + "]"}, e.names...), ".")
	case xUn:
		if _, ok := e.x.(xBin); ok {
			return e.op + " (" + shown(e.x) + ")"
		}
		return e.op + " " + shown(e.x)
	case xBin:
		return shown(e.l) + " " + e.op + " " + shown(e.r)
	}
	return ""
}

// lintCheck resolves a check's names and decides when it runs.
func (s *Schema) lintCheck(r *recType, c *check) {
	say := func(f string, a ...any) { panic(r.name + ": " + c.name + ": " + fmt.Sprintf(f, a...)) }
	has := func() string {
		var ns []string
		for _, p := range r.pos {
			if f := fieldOf(p); f.name != "" {
				ns = append(ns, f.name)
			}
		}
		for _, k := range r.keys {
			if k.hole != "" && !slices.Contains(ns, k.hole) {
				ns = append(ns, k.hole)
			}
		}
		return strings.Join(ns, ", ")
	}
	var walk func(x expr)
	walk = func(x expr) {
		switch e := x.(type) {
		case xUn:
			if e.op == "unique" {
				c.live = true
				if _, ok := e.x.(xPath); !ok {
					say("unique takes a field, as unique name")
				}
			}
			walk(e.x)
		case xBin:
			walk(e.l)
			walk(e.r)
		case xPath:
			n := e.names[0]
			switch {
			case r.fields[n]:
				c.keyed = c.keyed || !r.own[n]
				s.lintPath(say, "", everyField(r), e.names)
			case s.recs[n] != nil:
				say("%s is no field of %s; a record is %s[key], or %s[] for one under a key with no hole", n, r.name, n, n)
			case n == "today" || n == "now":
				say("%s is no field of %s; a check reads no clock: leave the check out", n, r.name)
			default:
				say("%s is no field of %s; it has %s, and a string is quoted, %s", n, r.name, has(), quote(n))
			}
		case xLook:
			t := s.recs[e.table]
			switch {
			case t == nil && r.fields[e.table]:
				say("%s[...] reads no record type; %s is a field, and a field has no parts to index: what a str holds is a rule on it, as %s:str /[a-z]+/", e.table, e.table, e.table)
			case t == nil:
				say("%s[...] reads no record type; the record types are %s", e.table, strings.Join(s.order, ", "))
			case e.key == nil && t.keys[0].hole != "":
				say("%s[] names no one record: %s has a record per key, %s[key]", e.table, e.table, e.table)
			case e.key != nil && t.keys[0].hole == "":
				say("%s has one record, %s[]; it takes no key", e.table, e.table)
			}
			if !s.immutable(e.table) {
				c.live = true
			}
			if e.key != nil {
				walk(e.key)
			}
			s.lintPath(say, shown(xLook{e.table, e.key, nil}), everyField(t), e.names)
		}
		s.lintKinds(r, c, x)
	}
	walk(c.x)
}

// lintPath follows a check's path by the types, as path does along a
// record: names, one after another, from the fields ps of what at shows. A
// name that is no field there would read as none on every record, and a sum
// of it as 0, so it is refused.
func (s *Schema) lintPath(say func(string, ...any), at string, ps []*pos, names []string) {
	for i, n := range names {
		var ts []*typ // n's, one for each record of a union that has it
		var has []string
		eachField(ps, func(p *pos) {
			if p.name == n {
				ts = append(ts, p.typ)
			}
			if !slices.Contains(has, p.name) {
				has = append(has, p.name)
			}
		})
		if ts == nil {
			hint := ""
			if m := near(n, has); m != "" {
				hint = "; did you mean " + m + "?"
			}
			say("%s has no field %s; it has %s%s", at, n, cmp.Or(strings.Join(has, ", "), "none"), hint)
		}
		at = strings.TrimPrefix(at+"."+n, ".")
		ps = nil
		for _, t := range ts {
			ps = append(ps, s.inside(t)...)
		}
		if rest := names[i+1:]; len(rest) > 0 && ps == nil {
			say("%s", s.pastValue(ts[0], at, rest))
		}
	}
}

// pastValue is for a path that goes on, by rest, past a value, which has no
// fields: at shows the value, of type t.
func (s *Schema) pastValue(t *typ, at string, rest []string) string {
	path := strings.Join(rest, ".")
	t, _, cs := s.flatten(t, nil)
	if t.list != nil {
		return fmt.Sprintf("%s is a list of values, not of rows, and is named alone; write %s, not %s.%s", at, at, at, path)
	}
	hint := fmt.Sprintf("write %s, not %s.%s", at, at, path)
	for _, bc := range cs {
		for _, e := range bc.c.elems {
			if r := s.recs[e.table]; r != nil && e.field == "" {
				eachField(everyField(r), func(p *pos) {
					if p.name == rest[0] {
						hint = fmt.Sprintf("it names %s record: write %s[%s].%s", article(r.name), r.name, at, path)
					}
				})
			}
		}
	}
	return fmt.Sprintf("%s is %s, which has no fields; %s", at, article(kindName(t)), hint)
}

// inside is the fields a path goes on to in a value of type t: a row's or a
// carried record's, those of each record of a union, and of a list its
// elements'. A base value has none.
func (s *Schema) inside(t *typ) []*pos {
	t, _, _ = s.flatten(t, nil)
	switch {
	case s.recs[t.ref] != nil:
		return s.recs[t.ref].pos
	case t.row != nil:
		return t.row
	case len(t.list) == 1 && t.list[0].alts == nil: // the item itself
		return s.inside(t.list[0].typ)
	}
	ps := t.list
	for _, m := range t.union {
		ps = append(ps, s.inside(m)...)
	}
	return ps
}

// everyField is a record's fields under its key, which may declare one.
func everyField(r *recType) []*pos {
	ps := slices.Clone(r.pos)
	for _, k := range r.keys {
		own := k.hole == ""
		eachField(r.pos, func(p *pos) { own = own || p.name == k.hole })
		if t := k.typ; !own {
			if t == nil {
				t = named(k.hole)
			}
			ps = append(ps, &pos{name: k.hole, typ: t})
		}
	}
	return ps
}

// eachField calls f with each field among ps, in a group or not.
func eachField(ps []*pos, f func(*pos)) {
	for _, p := range ps {
		for _, a := range p.alts {
			eachField(a, f)
		}
		if p.name != "" {
			f(p)
		}
	}
}

// runCheck evaluates a check on a decoded record.
func (v view) runCheck(rc *recType, c *check, rec *Record) error {
	got, err := v.eval(c.x, rec)
	if err != nil {
		return &CheckError{c.name, fmt.Sprintf("%s: %s: %v", rc.name, c.name, err)}
	}
	if !truthy(got) {
		return &CheckError{c.name, fmt.Sprintf("%s: %s (%s) does not hold%s", rc.name, c.name, c.src, v.given(rc, c, rec))}
	}
	return nil
}

// given is what a check that does not hold read: each field and lookup in
// it with its value.
func (v view) given(rc *recType, c *check, rec *Record) string {
	var out []string
	add := func(x expr) {
		got, err := v.eval(x, rec)
		if err != nil {
			return
		}
		val := ""
		switch y := got.(type) {
		case string:
			val = quote(y)
		case list, *Record:
			return
		default:
			val = text(y)
		}
		if is := shown(x) + " is " + val; !slices.Contains(out, is) {
			out = append(out, is)
		}
	}
	var walk func(x expr)
	walk = func(x expr) {
		switch e := x.(type) {
		case xUn:
			if e.op == "unique" {
				if got, err := v.eval(e, rec); err == nil && got == false {
					out = append(out, "another "+rc.name+" has the same "+shown(e.x))
				}
				return
			}
			walk(e.x)
			if e.op == "sum" || e.op == "len" {
				add(e)
			}
		case xBin:
			walk(e.l)
			walk(e.r)
		case xPath, xLook:
			add(e)
		}
	}
	walk(c.x)
	if len(out) == 0 {
		return ""
	}
	return ": " + strings.Join(out, ", ")
}

// list is a list as a check reads it: the values a path takes along a
// repeated row, none dropped.
type list []any

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case string:
		return x != ""
	case row.Decimal:
		return x.Mantissa != 0
	case dec.Big:
		return x.Sign() != 0
	case list:
		return len(x) > 0
	}
	return true
}

// num is a number as a dec.Big: an int, a ROW decimal, or a sum.
func num(v any) (dec.Big, bool) {
	switch x := v.(type) {
	case int64:
		return dec.Int(x), true
	case row.Decimal:
		return dec.Of(x), true
	case dec.Big:
		return x, true
	}
	return dec.Big{}, false
}

// path reads names along a value: a field of a record (a nested row, a
// record type's), and along a repeated row each element's, none dropped.
func path(val any, names []string) any {
	if len(names) == 0 {
		if xs, ok := val.([]any); ok {
			return elems(xs, nil)
		}
		return val
	}
	switch x := val.(type) {
	case *Record:
		return path(x.Fields[names[0]], names[1:])
	case []any:
		return elems(x, names)
	}
	return nil
}

func elems(xs []any, names []string) list {
	out := list{}
	for _, el := range xs {
		if y := path(el, names); y != nil {
			out = append(out, y)
		}
	}
	return out
}

func (v view) eval(x expr, rec *Record) (any, error) {
	switch e := x.(type) {
	case xLit:
		return e.v, nil
	case xPath:
		return path(rec, e.names), nil
	case xLook:
		var k any
		if e.key != nil {
			var err error
			if k, err = v.eval(e.key, rec); err != nil {
				return nil, err
			}
		}
		r := v.get(e.table, k)
		if r == nil {
			return nil, nil
		}
		return path(r, e.names), nil
	case xUn:
		if e.op == "unique" {
			return v.unique(e.x.(xPath), rec), nil
		}
		a, err := v.eval(e.x, rec)
		if err != nil {
			return nil, err
		}
		switch e.op {
		case "not":
			return !truthy(a), nil
		case "-":
			n, ok := num(a)
			if !ok {
				return nil, fmt.Errorf("- %s: not a number", text(a))
			}
			return n.Neg(), nil
		}
		xs, ok := a.(list)
		if !ok {
			return nil, fmt.Errorf("%s %s: not a list", e.op, text(a))
		}
		switch e.op {
		case "len":
			return int64(len(xs)), nil
		case "distinct": // no value twice
			for i := range xs {
				for j := range i {
					if eq(xs[i], xs[j]) {
						return false, nil
					}
				}
			}
			return true, nil
		case "any", "all":
			for _, y := range xs {
				if truthy(y) == (e.op == "any") {
					return e.op == "any", nil
				}
			}
			return e.op == "all", nil
		case "sum":
			s := dec.Int(0)
			for _, y := range xs {
				n, ok := num(y)
				if !ok {
					return nil, fmt.Errorf("sum of %s: not a number", text(y))
				}
				s = s.Add(n)
			}
			return s, nil
		}
	case xBin:
		a, err := v.eval(e.l, rec)
		if err != nil {
			return nil, err
		}
		switch e.op {
		case "and":
			if !truthy(a) {
				return false, nil
			}
			b, err := v.eval(e.r, rec)
			return truthy(b), err
		case "or":
			if truthy(a) {
				return true, nil
			}
			b, err := v.eval(e.r, rec)
			return truthy(b), err
		}
		b, err := v.eval(e.r, rec)
		if err != nil {
			return nil, err
		}
		n, ok1 := num(a)
		m, ok2 := num(b)
		switch {
		case e.op == "+" || e.op == "-":
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("%s %s %s: not numbers", text(a), e.op, text(b))
			}
			if e.op == "+" {
				return n.Add(m), nil
			}
			return n.Sub(m), nil
		case ok1 && ok2:
			return cmpOK[e.op](n.Cmp(m)), nil
		case e.op == "==":
			return eq(a, b), nil
		case e.op == "!=":
			return !eq(a, b), nil
		}
		r, err := compare(a, b)
		if err != nil {
			return nil, err
		}
		return cmpOK[e.op](r), nil
	}
	return nil, fmt.Errorf("no value")
}

// unique: no other record of the type has the same value at the path.
func (v view) unique(p xPath, rec *Record) bool {
	mine := path(rec, p.names)
	me := v.keyOf(rec.Type, rec)
	dup := false
	v.each(rec.Type, func(o *Record) bool {
		if v.keyOf(rec.Type, o) == me {
			return true
		}
		dup = eq(mine, path(o, p.names))
		return !dup
	})
	return !dup
}
