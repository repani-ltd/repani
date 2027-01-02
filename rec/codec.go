package rec

import (
	"bytes"
	"cmp"
	"fmt"
	"regexp"
	"strings"
	"time"

	"repani.com/row"
)

// view is a stream's records with the .rec's rows beneath them: a stored
// record at a row's key stands in its place (REC.t, Holding).
type view struct {
	s  *Schema
	st State
}

func (v view) keyOf(t string, r *Record) string {
	h := v.s.recs[t].keys[0].hole
	if h == "" {
		return ""
	}
	return text(r.Fields[h])
}

// get is the record of type t at key k: the stored one, else the .rec's row;
// a type held as rows is its rows alone, whatever is stored. For a type
// whose key has a hole, a none k names no record.
func (v view) get(t string, k any) *Record {
	if k == nil && v.s.recs[t].keys[0].hole != "" {
		return nil
	}
	if v.st != nil && v.s.recs[t].hold != "rows" {
		if r := v.st.Get(t, k); r != nil {
			return r
		}
	}
	ks := ""
	if k != nil {
		ks = text(k)
	}
	for _, x := range v.s.rows[t] {
		if v.keyOf(t, x.Rec) == ks {
			return x.Rec
		}
	}
	return nil
}

func (v view) each(t string, f func(*Record) bool) {
	stored := map[string]bool{}
	stop := false
	if v.st != nil && v.s.recs[t].hold != "rows" {
		v.st.Each(t, func(r *Record) bool {
			stored[v.keyOf(t, r)] = true
			if !f(r) {
				stop = true
			}
			return !stop
		})
	}
	for _, x := range v.s.rows[t] {
		if stop {
			return
		}
		if !stored[v.keyOf(t, x.Rec)] {
			stop = !f(x.Rec)
		}
	}
}

// ---------------------------------------------------------------- values

// text is a value as it reads in a key or a message: a str as itself, any
// other value as ROW's text writes it.
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return "none"
	case string:
		return x
	}
	if s, err := row.FormatValue(v); err == nil {
		return s
	}
	return fmt.Sprint(v)
}

// eq: two values that are not rows are the same; numbers by value, across
// scales (1.0 is 1.00).
func eq(a, b any) bool {
	if r, err := compare(a, b); err == nil {
		return r == 0
	}
	switch x := a.(type) {
	case nil, bool:
		return a == b
	case []byte:
		y, ok := b.([]byte)
		return ok && bytes.Equal(x, y)
	}
	return false
}

// compare orders two values of one kind: numbers (ints and decimals) by
// value, dates, times, durations, instants, floats, and strings by their
// characters' code points (UTF-8's byte order).
func compare(a, b any) (int, error) {
	if n, ok := num(a); ok {
		if m, ok := num(b); ok {
			return n.Cmp(m), nil
		}
	}
	switch x := a.(type) {
	case row.Day:
		if y, ok := b.(row.Day); ok {
			return cmp.Compare(x, y), nil
		}
	case row.TimeOfDay:
		if y, ok := b.(row.TimeOfDay); ok {
			return cmp.Compare(x, y), nil
		}
	case row.Duration:
		if y, ok := b.(row.Duration); ok {
			return cmp.Compare(x, y), nil
		}
	case time.Time:
		if y, ok := b.(time.Time); ok {
			return x.Compare(y), nil
		}
	case string:
		if y, ok := b.(string); ok {
			return strings.Compare(x, y), nil
		}
	case float64:
		if y, ok := b.(float64); ok {
			return cmp.Compare(x, y), nil
		}
	}
	return 0, fmt.Errorf("cannot compare %s with %s", text(a), text(b))
}

// literal reads a constraint's or a row cell's text as a value of base: a
// quoted string is ROW's text; a bare one stands for itself.
func literal(base, s string) (any, error) {
	if base == "str" && !strings.HasPrefix(s, `"`) {
		return s, nil
	}
	return row.ParseValue(base, s)
}

func rowKind(v any) string {
	if v == nil {
		return "none"
	}
	return row.TypeName(v)
}

// itemKind is what an item is, as firstKinds names it.
func (s *Schema) itemKind(v any) string {
	if r, ok := v.(row.Row); ok && len(r) > 0 {
		if n, ok := r[0].(string); ok && s.recs[n] != nil {
			return "row:" + n
		}
	}
	return rowKind(v)
}

func (s *Schema) fits(ks []string, v any) bool {
	k := s.itemKind(v)
	for _, x := range ks {
		if x == k || x == "row" && rowKind(v) == "row" {
			return true
		}
	}
	return false
}

type scope struct {
	f  map[string]any
	up *scope
}

func (sc *scope) look(n string) any {
	for ; sc != nil; sc = sc.up {
		if v, ok := sc.f[n]; ok {
			return v
		}
	}
	return nil
}

// ---------------------------------------------------------------- types

// bcons is a constraint with the arguments of the named type it came from.
type bcons struct {
	c    *cons
	bind map[string]string
}

// flatten follows named types to the term they stand for, gathering their
// constraints, each with its arguments bound.
func (s *Schema) flatten(t *typ, bind map[string]string) (*typ, map[string]string, []bcons) {
	var cs []bcons
	for {
		for _, c := range t.cons {
			cs = append(cs, bcons{c, bind})
		}
		d := s.defs[t.ref]
		if d == nil {
			return t, bind, cs
		}
		nb := map[string]string{}
		for i, prm := range d.params {
			if i >= len(t.args) { // the lint tells of it
				break
			}
			a := t.args[i]
			if m, ok := bind[a]; ok {
				a = m
			}
			nb[prm] = a
		}
		t, bind = d.typ, nb
	}
}

func (v view) scaleOf(bc bcons, sc *scope) (int, error) {
	c := bc.c
	if c.scale != "" {
		var n int
		_, err := fmt.Sscan(c.scale, &n)
		return n, err
	}
	k := c.key
	if m, ok := bc.bind[k]; ok {
		k = m
	}
	kv := sc.look(k)
	if kv == nil {
		return 0, fmt.Errorf("%s is none, so it names no %s", k, c.table)
	}
	r := v.get(c.table, kv)
	if r == nil {
		return 0, fmt.Errorf("%s is not in %s", text(kv), c.table)
	}
	d, ok := r.Fields[c.field].(int64)
	if !ok {
		return 0, fmt.Errorf("%s[%s].%s is not an int", c.table, text(kv), c.field)
	}
	return int(d), nil
}

// constrain runs one constraint on a ROW item. A domain that reads a record
// type that can change is checked only live, when a write lands.
func (v view) constrain(bc bcons, base string, item any, sc *scope, live bool) error {
	c := bc.c
	switch {
	case c.pat != nil:
		str, ok := item.(string)
		if !ok || !c.pat.MatchString(str) {
			// The pattern as written: Go's \x{ is the file's \u{ (pattern).
			src := strings.TrimSuffix(strings.TrimPrefix(c.pat.String(), "^(?s:"), ")$")
			whole := ""
			if ok && regexp.MustCompile("(?s:"+src+")").MatchString(str) {
				whole = "; a pattern is for the whole value, its start and end too"
				if strings.HasPrefix(src, "^") && !strings.HasSuffix(src, "$") {
					whole = "; a pattern is for the whole value: for one that starts so, the schema has /" + strings.ReplaceAll(src, `\x{`, `\u{`) + ".*/"
				}
			}
			return fmt.Errorf("%s does not match /%s/%s", quote(text(item)), strings.ReplaceAll(src, `\x{`, `\u{`), whole)
		}
	case c.count:
		var n int64
		fmt.Sscan(c.lit, &n)
		var got int64
		what := "items"
		switch x := item.(type) {
		case row.Row:
			got = int64(len(x))
		case string: // its UTF-8 bytes
			got, what = int64(len(x)), "bytes"
		case []byte:
			got, what = int64(len(x)), "bytes"
		}
		if r, _ := compare(got, n); !cmpOK[c.op](r) {
			return fmt.Errorf("%d %s, not %s %s", got, what, c.op, c.lit)
		}
	case c.op != "":
		lit, err := literal(base, c.lit)
		if err != nil {
			return err
		}
		holds := !eq(item, lit)
		if c.op != "!=" { // a bool and a bin have no order, but are another or not
			r, err := compare(item, lit)
			if err != nil {
				return err
			}
			holds = cmpOK[c.op](r)
		}
		if !holds {
			return fmt.Errorf("%s is not %s %s", text(item), c.op, c.lit)
		}
	case c.isScale:
		n, err := v.scaleOf(bc, sc)
		if err != nil {
			return err
		}
		d, ok := item.(row.Decimal)
		if !ok || d.Scale != n {
			return fmt.Errorf("%s is not at scale %d: it has %s after the point", text(item), n, plural(n, "digit"))
		}
	case c.isIn:
		if !live {
			for _, e := range c.elems {
				if e.table != "" && !v.s.immutable(e.table) {
					return nil // it reads records that can change: checked when a write lands
				}
			}
		}
		var names, lits []string
		for _, e := range c.elems {
			switch {
			case e.table == "":
				if lit, err := literal(base, e.lit); err == nil && eq(lit, item) {
					return nil
				}
				names = append(names, e.lit)
				lits = append(lits, e.lit)
			case e.field == "":
				if v.get(e.table, item) != nil {
					return nil
				}
				names = append(names, e.table)
			default:
				found := false
				v.each(e.table, func(r *Record) bool {
					found = eq(r.Fields[e.field], item)
					return !found
				})
				if found {
					return nil
				}
				names = append(names, e.table+"."+e.field)
			}
		}
		hint := ""
		if x, ok := item.(string); ok {
			if n := near(quote(x), lits); n != "" {
				hint = "; did you mean " + n + "?"
			}
		}
		return fmt.Errorf("%s is not in %s%s", text(item), strings.Join(names, " "), hint)
	}
	return nil
}

// ---------------------------------------------------------------- decode

// Decode reads a stored row under its key (REC.t, Checks): from the row, its
// key and the records that never change. live also checks what reads records
// that can change, as when a write lands; st is the stream as it then
// stands, with the write in it.
func (s *Schema) Decode(key string, r row.Row, st State, live bool) (*Record, error) {
	v := view{s, st}
	rec, err := v.decodeRecord(r, "", live)
	if err != nil {
		return nil, err
	}
	rc := s.recs[rec.Type]
	if key != "" {
		if err := v.keyFields(rc, key, &scope{rec.Fields, nil}, live); err != nil {
			return nil, err
		}
	}
	return rec, v.runChecks(rc, rec, key != "", live)
}

// runChecks runs a record's checks: those reading what can change only
// live, and those reading a field only a key holds only under a key.
func (v view) runChecks(rc *recType, rec *Record, keyed, live bool) error {
	for _, c := range rc.checks {
		if c.live && !live || c.keyed && !keyed {
			continue
		}
		if err := v.runCheck(rc, c, rec); err != nil {
			return err
		}
	}
	return nil
}

// decodeNested reads a record carried inside another (an edit's
// replacement): its own checks run, as it has no key of its own.
func (v view) decodeNested(r row.Row, only string, live bool) (*Record, error) {
	rec, err := v.decodeRecord(r, only, live)
	if err != nil {
		return nil, err
	}
	return rec, v.runChecks(v.s.recs[rec.Type], rec, false, live)
}

func (v view) decodeRecord(r row.Row, only string, live bool) (*Record, error) {
	if len(r) == 0 {
		return nil, fmt.Errorf("an empty row")
	}
	name, _ := r[0].(string)
	rc := v.s.recs[name]
	if rc == nil || (only != "" && name != only) {
		return nil, fmt.Errorf("no record type %s here", quote(name))
	}
	f := map[string]any{}
	n, err := v.decodePos(rc.pos, r, 1, &scope{f, nil}, nil, live, name)
	if err != nil {
		return nil, err
	}
	if n != len(r) {
		return nil, fmt.Errorf("%s: %d items, not %d", name, len(r), n)
	}
	return &Record{Type: name, Fields: f}, nil
}

func (v view) decodePos(ps []*pos, r row.Row, i int, sc *scope, bind map[string]string, live bool, at string) (int, error) {
	for _, p := range ps {
		if i >= len(r) {
			return i, fmt.Errorf("%s: the row ends where %s is due", at, posName(p))
		}
		if p.alts != nil {
			var chosen []*pos
			for _, a := range p.alts {
				for _, q := range a {
					if q.name != "" {
						sc.f[q.name] = nil
					}
				}
				if v.s.fits(v.s.firstKinds(a), r[i]) {
					chosen = a
				}
			}
			if chosen == nil {
				return i, fmt.Errorf("%s: %s, not %s", at, article(rowKind(r[i])), posName(p))
			}
			var err error
			if i, err = v.decodePos(chosen, r, i, sc, bind, live, at); err != nil {
				return i, err
			}
			continue
		}
		if p.typ == nil {
			if r[i] != nil {
				return i, fmt.Errorf("%s: %s where none is due", at, article(rowKind(r[i])))
			}
			i++
			continue
		}
		x, err := v.decodeItem(p.typ, r[i], sc, bind, live, at+"."+p.name)
		if err != nil {
			return i, err
		}
		sc.f[p.name] = x
		i++
	}
	return i, nil
}

func posName(p *pos) string {
	if p.alts == nil {
		return p.name
	}
	var ns []string
	for _, a := range p.alts {
		if a[0].typ == nil {
			ns = append(ns, "none")
		} else {
			ns = append(ns, a[0].name)
		}
	}
	return "one of " + strings.Join(ns, " | ")
}

// decodeElem: a list of one position holds the item itself; of several, a row.
func (v view) decodeElem(list []*pos, el any, sc *scope, bind map[string]string, live bool, at string) (any, error) {
	if len(list) == 1 && list[0].alts == nil {
		return v.decodeItem(list[0].typ, el, sc, bind, live, at)
	}
	er := row.Row{el}
	if len(list) > 1 {
		var ok bool
		if er, ok = el.(row.Row); !ok {
			return nil, fmt.Errorf("%s: an element that is not a row", at)
		}
	}
	f := map[string]any{}
	n, err := v.decodePos(list, er, 0, &scope{f, sc}, bind, live, at)
	if err != nil {
		return nil, err
	}
	if n != len(er) {
		return nil, fmt.Errorf("%s: an element of %d items, not %d", at, len(er), n)
	}
	return &Record{Fields: f}, nil
}

func (v view) decodeItem(t *typ, item any, sc *scope, bind map[string]string, live bool, at string) (any, error) {
	term, tb, cs := v.s.flatten(t, bind)
	app := item
	switch {
	case term.base != "":
		if rowKind(item) != term.base {
			return nil, fmt.Errorf("%s: %s, not %s", at, article(rowKind(item)), article(term.base))
		}
	case term.ref != "": // a record type, nested: a scope of its own
		rr, ok := item.(row.Row)
		if !ok {
			return nil, fmt.Errorf("%s: %s, not a row", at, article(rowKind(item)))
		}
		rec, err := v.decodeNested(rr, term.ref, live)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", at, err) // a CheckError stays one
		}
		app = rec
	case term.row != nil:
		rr, ok := item.(row.Row)
		if !ok {
			return nil, fmt.Errorf("%s: %s, not a row", at, article(rowKind(item)))
		}
		f := map[string]any{}
		n, err := v.decodePos(term.row, rr, 0, &scope{f, sc}, tb, live, at)
		if err != nil {
			return nil, err
		}
		if n != len(rr) {
			return nil, fmt.Errorf("%s: %d items, not %d", at, len(rr), n)
		}
		app = &Record{Fields: f}
	case term.list != nil:
		rr, ok := item.(row.Row)
		if !ok {
			return nil, fmt.Errorf("%s: %s, not a row", at, article(rowKind(item)))
		}
		out := []any{}
		for _, el := range rr {
			x, err := v.decodeElem(term.list, el, sc, tb, live, at)
			if err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		app = out
	case term.union != nil:
		var m *typ
		for _, u := range term.union {
			if v.s.fits(v.s.kinds(u, tb), item) {
				m = u
			}
		}
		if m == nil {
			return nil, fmt.Errorf("%s: %s, none of its alternatives", at, article(v.s.itemKind(item)))
		}
		var err error
		if app, err = v.decodeItem(m, item, sc, tb, live, at); err != nil {
			return nil, err
		}
	}
	for _, bc := range cs {
		if err := v.constrain(bc, term.base, item, sc, live); err != nil {
			return nil, fmt.Errorf("%s: %v", at, err)
		}
	}
	return app, nil
}

// keyFields reads what a key carries. A hole names a field: one of the
// record's, which the key must agree with, or one the hole declares.
func (v view) keyFields(rc *recType, key string, sc *scope, live bool) error {
	for _, k := range rc.keys {
		if k.hole == "" {
			if key == k.prefix {
				return nil
			}
			continue
		}
		if !strings.HasPrefix(key, k.prefix) || len(key) == len(k.prefix) {
			continue
		}
		hv := key[len(k.prefix):]
		if rc.own[k.hole] {
			switch {
			case sc.f[k.hole] == nil:
				return fmt.Errorf("%s: key says %s %s, the row has none", rc.name, k.hole, quote(hv))
			case text(sc.f[k.hole]) != hv:
				return fmt.Errorf("%s: key says %s %s, the row %s", rc.name, k.hole, quote(hv), text(sc.f[k.hole]))
			case k.typ == nil:
				return nil // the field's own type checked it
			}
		}
		t := k.typ
		if t == nil {
			t = named(k.hole)
		}
		// the hole's text read as its type's base: {n:int} under a/5 is 5
		term, _, _ := v.s.flatten(t, nil)
		val, err := literal(term.base, hv)
		if err != nil {
			return fmt.Errorf("%s key %s: %s", rc.name, k.hole, misread(term.base, hv, err))
		}
		if _, err := v.decodeItem(t, val, sc, nil, live, rc.name+" key "+k.hole); err != nil {
			return err
		}
		if !rc.own[k.hole] {
			sc.f[k.hole] = val
		}
		return nil
	}
	return fmt.Errorf("%s does not belong under %s", rc.name, key)
}

// quote is a string as ROW's text writes it, for a message.
func quote(s string) string {
	q, _ := row.FormatValue(s)
	return q
}

// ---------------------------------------------------------------- encode

// Encode lays a record's fields out as its row. It only converts: decoding
// the row is what checks it, and names the field at fault.
func (s *Schema) Encode(r *Record, st State) (row.Row, error) {
	return view{s, st}.encodeRecord(r)
}

func (v view) encodeRecord(r *Record) (row.Row, error) {
	rc := v.s.recs[r.Type]
	if rc == nil {
		return nil, fmt.Errorf("no record type %s", r.Type)
	}
	return v.encodePos(rc.pos, &scope{r.Fields, nil}, nil, row.Row{r.Type}, r.Type)
}

func (v view) encodePos(ps []*pos, sc *scope, bind map[string]string, out row.Row, at string) (row.Row, error) {
	for _, p := range ps {
		if p.alts != nil {
			// the alternative whose first field is present; else none
			var fit []*pos
			for _, a := range p.alts {
				if a[0].typ == nil {
					if fit == nil {
						fit = a
					}
				} else if sc.f[a[0].name] != nil {
					fit = a
					break
				}
			}
			if fit == nil {
				return nil, fmt.Errorf("%s: %s missing", at, posName(p))
			}
			var err error
			if out, err = v.encodePos(fit, sc, bind, out, at); err != nil {
				return nil, err
			}
			continue
		}
		if p.typ == nil {
			out = append(out, nil)
			continue
		}
		item, err := v.encodeItem(p.typ, sc.f[p.name], sc, bind, at+"."+p.name)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (v view) encodeItem(t *typ, x any, sc *scope, bind map[string]string, at string) (any, error) {
	term, tb, _ := v.s.flatten(t, bind)
	if x == nil {
		return nil, fmt.Errorf("%s: missing", at)
	}
	switch {
	case term.base != "":
		return x, nil
	case term.ref != "":
		r, ok := x.(*Record)
		if !ok || r.Type != term.ref {
			return nil, fmt.Errorf("%s: not a %s record", at, term.ref)
		}
		return v.encodeRecord(r)
	case term.row != nil:
		r, ok := x.(*Record)
		if !ok {
			return nil, fmt.Errorf("%s: not a row", at)
		}
		return v.encodePos(term.row, &scope{r.Fields, sc}, tb, row.Row{}, at)
	case term.list != nil:
		xs, ok := x.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: not a list", at)
		}
		out := row.Row{}
		for _, el := range xs {
			if len(term.list) == 1 && term.list[0].alts == nil {
				e, err := v.encodeItem(term.list[0].typ, el, sc, tb, at)
				if err != nil {
					return nil, err
				}
				out = append(out, e)
				continue
			}
			r, ok := el.(*Record)
			if !ok {
				return nil, fmt.Errorf("%s: an element that is not a row", at)
			}
			e, err := v.encodePos(term.list, &scope{r.Fields, sc}, tb, row.Row{}, at)
			if err != nil {
				return nil, err
			}
			if len(term.list) == 1 {
				out = append(out, e[0]) // one group: the item itself
			} else {
				out = append(out, e)
			}
		}
		return out, nil
	case term.union != nil:
		if r, ok := x.(*Record); ok {
			for _, m := range term.union {
				if mt, _, _ := v.s.flatten(m, tb); mt.ref == r.Type {
					return v.encodeItem(m, x, sc, tb, at)
				}
			}
		}
		return nil, fmt.Errorf("%s: fits none of its alternatives", at)
	}
	return nil, fmt.Errorf("%s: no term", at)
}
