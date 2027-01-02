package rec

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// lint checks what the grammar alone cannot (REC.t, The file's own checks):
// alternatives told apart by their first item and found by their first
// field; references that look back; key templates that do not overlap;
// scales that read only records that never change; checks that name
// fields, record types and nothing else. Every named type is checked as
// it is written, used or not, then every record type.
func (s *Schema) lint() {
	for _, name := range s.named {
		s.lintDef(name, s.defs[name])
	}
	for _, name := range s.order {
		s.lintRec(s.recs[name])
	}
	if len(s.errs) > 0 {
		return
	}
	for _, name := range s.order {
		s.lintDepth(s.recs[name])
	}
}

// maxLevels is ROW's four levels (ROW.t), the record itself the first.
const maxLevels = 4

// lintDepth refuses a record type with a row deeper than a ROW row holds.
// A record type within itself is not followed round: how deep its records
// go is theirs, and ROW's to refuse.
func (s *Schema) lintDepth(r *recType) {
	defer s.placed(r.where)
	within := map[string]bool{r.name: true}
	var walk func(ps []*pos, level int, at string)
	var item func(t *typ, level int, at string)
	deeper := func(level int, at string) int {
		if level == maxLevels {
			panic(fmt.Sprintf("%s: a row at level %d; ROW holds %d", at, level+1, maxLevels))
		}
		return level + 1
	}
	walk = func(ps []*pos, level int, at string) {
		for _, p := range ps {
			for _, a := range p.alts {
				walk(a, level, at)
			}
			if p.typ != nil {
				item(p.typ, level, at+"."+p.name)
			}
		}
	}
	item = func(t *typ, level int, at string) {
		t, _, _ = s.flatten(t, nil)
		switch {
		case t.ref != "":
			level = deeper(level, at)
			if !within[t.ref] {
				within[t.ref] = true
				walk(s.recs[t.ref].pos, level, at)
				delete(within, t.ref)
			}
		case t.row != nil:
			walk(t.row, deeper(level, at), at)
		case t.list != nil:
			level = deeper(level, at)
			if len(t.list) > 1 { // each element a row of them
				level = deeper(level, at)
			}
			walk(t.list, level, at)
		case t.union != nil:
			for _, m := range t.union {
				item(m, level, at)
			}
		}
	}
	walk(r.pos, 1, r.name)
}

// placed keeps a lint failure, naming where it is, and the lint goes on
// with what comes after.
func (s *Schema) placed(where string) {
	switch x := recover().(type) {
	case nil:
	case string:
		s.errs = append(s.errs, where+": "+x)
	default:
		panic(x)
	}
}

// lintDef checks one named type alone, its parameters standing for the
// fields a use will give them.
func (s *Schema) lintDef(name string, d *typeDef) {
	defer s.placed(d.where)
	params := map[string]bool{}
	for _, p := range d.params {
		params[p] = true
	}
	s.lintType(d.typ, nil, []map[string]bool{params}, name)
}

// lintRec checks one record type: each field, its keys, then each check.
func (s *Schema) lintRec(r *recType) {
	r.own, r.fields = map[string]bool{}, map[string]bool{}
	collect(r.pos, r.own)
	collect(r.pos, r.fields)
	scope := map[string]bool{}
	for _, p := range r.pos {
		func() {
			defer s.placed(p.where)
			s.lintPos([]*pos{p}, []map[string]bool{scope}, r.name)
		}()
		collect([]*pos{p}, scope) // what comes after may name it, right or wrong
	}
	for i := range r.keys {
		func() {
			defer s.placed(r.where)
			s.lintKey(r, i)
		}()
	}
	for _, c := range r.checks {
		func() {
			defer s.placed(c.where)
			s.lintCheck(r, c)
		}()
	}
}

// lintKey checks a record type's i'th key template.
func (s *Schema) lintKey(r *recType, i int) {
	a := r.keys[i]
	if a.hole != "" {
		r.fields[a.hole] = true // a field the key declares, or the record's own
	}
	for j, b := range r.keys {
		if i != j && strings.HasPrefix(a.prefix, b.prefix) {
			panic(fmt.Sprintf("%s: key %s... overlaps %s...; each template starts its own way", r.name, a.prefix, b.prefix))
		}
	}
	if a.hole == "" {
		return
	}
	t := a.typ
	if t == nil {
		if t = fieldType(r, a.hole); t != nil {
			if term, _, _ := s.flatten(t, nil); term.base == "" {
				panic(fmt.Sprintf("%s: the hole {%s} is of a base type, as a key's text is read; %s is %s", r.name, a.hole, a.hole, article(kindName(term))))
			}
			return
		}
		if r.own[a.hole] {
			return
		}
		if s.defs[a.hole] == nil && !bases[a.hole] {
			hint := "declare it there, as {" + a.hole + ":str}"
			if n := near(a.hole, sortedKeys(r.own)); n != "" {
				hint += ", or write {" + n + "}"
			}
			panic(fmt.Sprintf("%s: the hole {%s} names no field and no type; %s", r.name, a.hole, hint))
		}
		t = named(a.hole)
	}
	if term, _, _ := s.flatten(t, nil); term.base == "" {
		panic(fmt.Sprintf("%s: the hole {%s} is of a base type, as a key's text is read", r.name, a.hole))
	}
	s.lintType(t, nil, []map[string]bool{{}}, r.name+" key "+a.hole)
}

// fieldType is the type of a record's field that stands in no group, or nil.
func fieldType(r *recType, n string) *typ {
	for _, p := range r.pos {
		if f := fieldOf(p); f.alts == nil && f.name == n {
			return f.typ
		}
	}
	return nil
}

func sortedKeys(m map[string]bool) []string { return slices.Sorted(maps.Keys(m)) }

func collect(ps []*pos, into map[string]bool) {
	for _, p := range ps {
		if p.alts != nil {
			for _, a := range p.alts {
				collect(a, into)
			}
		} else if p.name != "" {
			into[p.name] = true
		}
	}
}

func seen(scope []map[string]bool, n string) bool {
	for _, s := range scope {
		if s[n] {
			return true
		}
	}
	return false
}

func (s *Schema) lintPos(ps []*pos, scope []map[string]bool, at string) {
	cur := scope[len(scope)-1]
	for _, p := range ps {
		if p.alts == nil {
			if p.typ != nil {
				if cur[p.name] {
					panic(fmt.Sprintf("%s: %s twice; each field has a name of its own", at, p.name))
				}
				s.lintType(p.typ, nil, scope, at+"."+p.name)
				cur[p.name] = true
			}
			continue
		}
		kinds := map[string]bool{}
		names := map[string]bool{}
		for _, a := range p.alts {
			if a[0].alts != nil {
				panic(fmt.Sprintf("%s: an alternative starts with a group or an optional field; its first item tells it apart, so it is a plain field", at))
			}
			for _, k := range s.firstKinds(a) {
				if kinds[k] || (k == "row" && anyPrefix(kinds, "row:")) || (strings.HasPrefix(k, "row:") && kinds["row"]) {
					panic(fmt.Sprintf("%s: two alternatives start with a %s, and the first item tells them apart; make them one field, or start each with its own type", at, k))
				}
				kinds[k] = true
			}
			fs := map[string]bool{}
			collect(a, fs)
			for f := range fs {
				if names[f] {
					panic(fmt.Sprintf("%s: %s in two alternatives", at, f))
				}
				names[f] = true
			}
			s.lintPos(a, scope, at)
		}
	}
}

func anyPrefix(m map[string]bool, pre string) bool {
	for k := range m {
		if strings.HasPrefix(k, pre) {
			return true
		}
	}
	return false
}

// firstKinds is what an alternative's first item may be: a ROW type, or
// "row:T" for a record of type T.
func (s *Schema) firstKinds(alt []*pos) []string {
	if alt[0].typ == nil {
		return []string{"none"}
	}
	return s.kinds(alt[0].typ, nil)
}

func (s *Schema) kinds(t *typ, bind map[string]string) []string {
	term, b, _ := s.flatten(t, bind)
	switch {
	case term.base != "":
		return []string{term.base}
	case term.ref != "":
		return []string{"row:" + term.ref}
	case term.union != nil:
		var ks []string
		for _, m := range term.union {
			ks = append(ks, s.kinds(m, b)...)
		}
		return ks
	}
	return []string{"row"}
}

func (s *Schema) immutable(t string) bool { return s.recs[t] != nil && s.recs[t].hold != "" }

func (s *Schema) lintType(t *typ, bind map[string]string, scope []map[string]bool, at string) {
	for _, a := range t.args {
		if !seen(scope, a) && bind[a] == "" {
			panic(fmt.Sprintf("%s: %s names no field before it; a type's argument is a field that stands earlier in the record", at, a))
		}
	}
	if d := s.defs[t.ref]; d != nil && len(t.args) != len(d.params) {
		panic(fmt.Sprintf("%s: %s takes %s", at, t.ref, plural(len(d.params), "argument")))
	}
	term, _, _ := s.flatten(t, bind)
	lit := func(base, l string) {
		if _, err := literal(base, l); err != nil {
			panic(at + ": " + misread(base, l, err))
		}
	}
	for _, c := range t.cons {
		switch {
		case c.pat != nil && term.base != "str":
			panic(fmt.Sprintf("%s: a pattern matches a str, not %s; an int's bounds are written >= 0 <= 9", at, article(kindName(term))))
		case c.bytes:
			if term.base != "str" && term.base != "bin" {
				panic(fmt.Sprintf("%s: bytes counts a str's or a bin's bytes, not %s's%s", at, article(kindName(term)), map[bool]string{true: "; a list's or a row's items are its len"}[term.base == ""]))
			}
			lit("int", c.lit)
		case c.count:
			if term.row == nil && term.list == nil {
				panic(fmt.Sprintf("%s: len counts a row's items, not %s's%s", at, article(kindName(term)), map[bool]string{true: "; a str's length is its bytes: write bytes " + c.op + " " + c.lit}[term.base == "str"]))
			}
			lit("int", c.lit)
		case c.op != "":
			if term.base == "" {
				panic(fmt.Sprintf("%s: %s compares values, not %s", at, c.op, article(kindName(term))))
			}
			lit(term.base, c.lit)
		case c.isScale:
			if term.base != "dec" {
				panic(fmt.Sprintf("%s: scale is a dec's, not %s's; write dec scale 2", at, article(kindName(term))))
			}
			if c.scale != "" {
				if n, err := strconv.Atoi(c.scale); err != nil || n > 15 || strings.Trim(c.scale, "0123456789") != "" {
					panic(fmt.Sprintf("%s: scale %s is not 0 to 15", at, c.scale))
				}
			}
		case c.isIn:
			if term.base == "" {
				panic(fmt.Sprintf("%s: in lists values, not %s; put it on the item, as [x:str in (\"a\" \"b\")]", at, article(kindName(term))))
			}
			for _, e := range c.elems {
				if e.table == "" {
					lit(term.base, e.lit)
				}
			}
		}
		if c.isScale && c.table != "" {
			k := c.key
			if m, ok := bind[k]; ok {
				k = m
			}
			if !seen(scope, k) {
				panic(fmt.Sprintf("%s: scale looks up %s, which names no field before it", at, k))
			}
			if !s.immutable(c.table) {
				panic(fmt.Sprintf("%s: scale looks up %s, which can change; a scale reads a record held once", at, c.table))
			}
		}
		for _, e := range c.elems {
			if e.table != "" && s.recs[e.table] == nil {
				panic(fmt.Sprintf("%s: in %s, which is no record type but a named type; make it the field's type, as x:%s", at, e.table, e.table))
			}
		}
	}
	switch {
	case t.ref != "" && s.defs[t.ref] != nil:
		d := s.defs[t.ref]
		nb := map[string]string{}
		for i, prm := range d.params {
			a := t.args[i]
			if m, ok := bind[a]; ok {
				a = m
			}
			nb[prm] = a
		}
		s.lintType(d.typ, nb, scope, at)
	case t.row != nil:
		s.lintPos(t.row, append(scope, map[string]bool{}), at)
	case t.list != nil:
		s.lintPos(t.list, append(scope, map[string]bool{}), at)
	case t.union != nil:
		ks := map[string]bool{}
		for _, m := range t.union {
			s.lintType(m, bind, scope, at)
			if mt, _, _ := s.flatten(m, bind); mt.ref == "" || s.recs[mt.ref] == nil {
				panic(fmt.Sprintf("%s: a union is of record types, as (x | p | n); for others, a group", at))
			}
			for _, k := range s.kinds(m, bind) {
				if ks[k] {
					panic(fmt.Sprintf("%s: two alternatives are a %s", at, k))
				}
				ks[k] = true
			}
		}
	}
}

// kindName is what a term is, for a message: its base type, list or row.
func kindName(t *typ) string {
	if t.base != "" {
		return t.base
	}
	if t.list != nil {
		return "list"
	}
	return "row"
}

// article puts a or an before a word: an int, an f64, a str, a utc.
func article(w string) string {
	if w == "f64" || w != "" && w != "utc" && strings.ContainsRune("aeiou", rune(w[0])) {
		return "an " + w
	}
	return "a " + w
}

// plural is n and the word, an s on it unless n is 1.
func plural(n int, w string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", w)
	}
	return fmt.Sprintf("%d %ss", n, w)
}
