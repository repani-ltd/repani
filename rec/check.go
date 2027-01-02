package rec

import (
	"fmt"
	"regexp"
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

func parseCheck(src string, where string) (c *check) {
	name, body, ok := strings.Cut(src, ":")
	name = strings.TrimSpace(name)
	if !ok || !checkName.MatchString(name) {
		panic(failure(where + ": a check is Name: expression"))
	}
	p := &parser{t: lexExpr(body), where: where}
	c = &check{name: name, src: strings.TrimSpace(body), where: where}
	c.x = p.or()
	if p.peek().k != 0 {
		p.fail("trailing")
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
		p.expect(")")
		return x
	case t.k == 'n' && (t.s == "none" || t.s == "true" || t.s == "false"):
		p.next()
		return xLit{map[string]any{"none": nil, "true": true, "false": false}[t.s]}
	case t.k == 'n':
		n := p.name()
		var names []string
		var look *xLook
		if p.is("[") {
			p.next()
			look = &xLook{table: n}
			if !p.is("]") {
				look.key = p.or()
			}
			p.expect("]")
		} else {
			names = []string{n}
		}
		for p.is(".") {
			p.next()
			names = append(names, p.name())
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
			p.fail("%v", err)
		}
		return xLit{v}
	case t.k == 'l' && t.s[0] >= '0' && t.s[0] <= '9':
		p.next()
		typ := "int"
		if strings.Contains(t.s, ".") {
			typ = "dec"
		}
		v, err := row.ParseValue(typ, t.s)
		if err != nil {
			p.fail("%v", err)
		}
		return xLit{v}
	}
	p.fail("want a value")
	return nil
}

// lintCheck resolves a check's names and decides when it runs.
func (s *Schema) lintCheck(r *recType, c *check) {
	var walk func(x expr)
	walk = func(x expr) {
		switch e := x.(type) {
		case xUn:
			if e.op == "unique" {
				c.live = true
				if _, ok := e.x.(xPath); !ok {
					panic(fmt.Sprintf("%s: unique takes a field", c.where))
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
			case s.recs[n] != nil:
				panic(fmt.Sprintf("%s: %s is no field of %s; a record is %s[key], or %s[] for one under a key with no hole", c.where, n, r.name, n, n))
			default:
				panic(fmt.Sprintf("%s: %s is no field of %s", c.where, n, r.name))
			}
		case xLook:
			t := s.recs[e.table]
			switch {
			case t == nil:
				panic(fmt.Sprintf("%s: %s[...] reads no record type", c.where, e.table))
			case e.key == nil && t.keys[0].hole != "":
				panic(fmt.Sprintf("%s: %s[] names no one record: %s has a record per key", c.where, e.table, e.table))
			case e.key != nil && t.keys[0].hole == "":
				panic(fmt.Sprintf("%s: %s has one record, %s[]; it takes no key", c.where, e.table, e.table))
			}
			if !s.immutable(e.table) {
				c.live = true
			}
			if e.key != nil {
				walk(e.key)
			}
		}
	}
	walk(c.x)
}

// runCheck evaluates a check on a decoded record.
func (v view) runCheck(rc *recType, c *check, rec *Record) error {
	got, err := v.eval(c.x, rec)
	if err != nil {
		return &CheckError{c.name, fmt.Sprintf("%s: %s: %v", rc.name, c.name, err)}
	}
	if !truthy(got) {
		return &CheckError{c.name, fmt.Sprintf("%s: %s (%s)", rc.name, c.name, c.src)}
	}
	return nil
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
