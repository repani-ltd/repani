package rec

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"repani.com/row"
)

// The checking rules (REC.t, Checking) not held elsewhere; each test
// names its rule.

// TestCheckingCited: every test REC.t's Checking names exists.
func TestCheckingCited(t *testing.T) {
	spec, err := os.ReadFile("REC.t")
	if err != nil {
		t.Fatal(err)
	}
	_, sec, _ := strings.Cut(string(spec), "\n# 9. Checking\n")
	sec, _, _ = strings.Cut(sec, "\n# 11.")
	var src strings.Builder
	for _, n := range []string{"rec_test.go", "js_test.go", "checking_test.go", "data_test.go"} {
		b, _ := os.ReadFile(n)
		src.Write(b)
	}
	cited := regexp.MustCompile(`\bTest[A-Z]\w*`).FindAllString(sec, -1)
	if len(cited) < 8 {
		t.Fatalf("Checking cites %d tests", len(cited))
	}
	for _, name := range cited {
		if !strings.Contains(src.String(), "func "+name+"(") {
			t.Errorf("REC.t's Checking cites %s, which no test file has", name)
		}
	}
}

// C11 COMPATIBLE: a next schema keeps every statement of the current
// one and each of its rows, spacing aside, and only adds.
func TestCompatible(t *testing.T) {
	const base = `name = str /[a-z]+/
iso  code:str digits:int  at iso/{code} once
  - EUR 2
  - JPY 0
x    cur:str in iso amount:int > 0  at x/{id:str}
  check Small: amount < 1000
`
	parse := func(text string) *Schema {
		t.Helper()
		s, err := Parse(File{"s.rec", text})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	current := parse(base)
	for _, c := range []struct{ what, next, want string }{
		{"unchanged", base, ""},
		{"spacing aside", strings.ReplaceAll(base, "  at x/", "     at   x/"), ""},
		{"a record type added", base + "y  v:name  at y\n", ""},
		{"a row added", strings.Replace(base, "  - JPY 0\n", "  - JPY 0\n  - KWD 3\n", 1), ""},
		{"a constraint changed", strings.Replace(base, "> 0", ">= 0", 1), "x: changed"},
		{"a check added", base + "  check Some: amount > 1\n", "x: changed"},
		{"a check dropped", strings.Replace(base, "  check Small: amount < 1000\n", "", 1), "x: changed"},
		{"a named type loosened", strings.Replace(base, "[a-z]+", "[a-z0-9]+", 1), "name: changed"},
		{"a row changed", strings.Replace(base, "JPY 0", "JPY 2", 1), "iso: its row iso/JPY changed"},
		{"a row gone", strings.Replace(base, "  - EUR 2\n", "", 1), "iso: its row iso/EUR gone"},
		{"a type gone", strings.Replace(base, "name = str /[a-z]+/\n", "", 1), "name: gone"},
	} {
		err := Compatible(current, parse(c.next))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.what, err, c.want)
		}
	}
}

// C1 ONE CHECK: Encode lays a record out and checks nothing; Decode is
// what refuses.
func TestEncodeChecksNothing(t *testing.T) {
	s := schema(t)
	r := &Record{Type: "p", Fields: map[string]any{"date": row.Day(20736), "cur": "EUR",
		"amount": row.Decimal{Mantissa: 900, Scale: 1}, "payer": "ANNA0000", "payee": "ANNA0000"}}
	items, err := s.Encode(r, trip)
	if err != nil {
		t.Fatalf("Encode checked: %v", err)
	}
	if _, err := s.Decode("e/0123456789ABCDEF0123456789", items, trip, false); err == nil {
		t.Fatal("Decode took a row Encode laid out with a wrong scale and one person paying themself")
	}
}

// C2 IN ORDER: the positions in order, then the key, then the checks in
// the file's order; the first failure is the answer, a check's naming it.
func TestOrder(t *testing.T) {
	s, err := Parse(File{"order.rec", "a x:int > 0 y:int > 0 at a/{x}\n  check A: x > 5\n  check B: y > 5\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key   string
		x, y  int64
		want  string
		check string
	}{
		{"a/-1", -1, -1, "a.x:", ""},    // the first position, though the second fails too
		{"a/2", 1, -1, "a.y:", ""},      // the positions before the key
		{"a/2", 1, 1, "key says x", ""}, // the key before the checks
		{"a/1", 1, 1, "A (x > 5)", "A"}, // the checks in order
		{"a/9", 9, 1, "B (y > 5)", "B"},
		{"a/9", 9, 9, "", ""},
	} {
		_, err := s.Decode(c.key, row.Row{"a", c.x, c.y}, nil, false)
		var ce *CheckError
		errors.As(err, &ce)
		got := ""
		if ce != nil {
			got = ce.Check
		}
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) || got != c.check {
			t.Errorf("%s %d %d: %v (check %q), want %q (check %q)", c.key, c.x, c.y, err, got, c.want, c.check)
		}
	}
}

// C5 KEYED: a check reading a field only the key holds runs under a key,
// and a record read alone (key "") skips it.
func TestKeyed(t *testing.T) {
	s := schema(t)
	rate := row.Row{"rate", "EUR", row.Decimal{Mantissa: 172}, "JPY"}
	if _, err := s.Decode("", rate, trip, false); err != nil {
		t.Errorf("a rate read alone: %v", err)
	}
	if _, err := s.Decode("rate/KWD", rate, trip, false); err == nil || !strings.Contains(err.Error(), "Foreign") {
		t.Errorf("a rate under another's key: %v", err)
	}
}

// C8 THE STATE: of stored bodies, the last under a key stands, an empty
// one deletes, and one that does not decode is no record; a store's own,
// read through its Store, reads alike, by a key or by one type's
// templates, and never the stream whole.
func TestState(t *testing.T) {
	s := schema(t)
	bodies := []Body{
		{"settle", enc(t, row.Row{"settle", "JPY", nil})},
		{"cur/EUR", enc(t, row.Row{"cur", "EUR", nil})},
		{"cur/EUR", enc(t, row.Row{"cur", "EUR", "€"})},
		{"cur/USD", enc(t, row.Row{"cur", "USD", nil})},
		{"cur/USD", nil},
		{"cur/GBP", enc(t, row.Row{"cur", "gbp", nil})}, // no currency: no record
		{"cur/XXX", []byte("not a row")},
		{"guest/AAAAAAAA", enc(t, row.Row{"guest", "zoe"})},
	}
	store := &readStore{by: map[string][]byte{}}
	for _, b := range bodies {
		store.by[b.Key] = b.Body
	}
	for name, st := range map[string]State{"State": s.State(bodies), "StateOf": s.StateOf(store)} {
		if r := st.Get("cur", "EUR"); r == nil || r.Fields["symbol"] != "€" {
			t.Errorf("%s: the last under a key: %v", name, r)
		}
		for _, k := range []string{"USD", "GBP", "XXX"} {
			if r := st.Get("cur", k); r != nil {
				t.Errorf("%s: cur/%s: %v, want none", name, k, r)
			}
		}
		n := 0
		st.Each("cur", func(*Record) bool { n++; return true })
		if n != 1 {
			t.Errorf("%s: %d currencies, want EUR alone", name, n)
		}
	}
	if len(store.scanned) != 1 || store.scanned[0] != "cur/" {
		t.Errorf("a store scanned %q, want cur's template alone", store.scanned)
	}
}

// readStore is a Store over bodies by key, noting the prefixes scanned.
type readStore struct {
	by      map[string][]byte
	scanned []string
}

func (r *readStore) Body(key string) []byte { return r.by[key] }

func (r *readStore) Each(prefix string, f func(string, []byte) bool) {
	r.scanned = append(r.scanned, prefix)
	var keys []string
	for k := range r.by {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !f(k, r.by[k]) {
			return
		}
	}
}

// C9 STAYS READABLE: a record accepted as it landed, read later with live
// false, reads the same however the records put again have changed;
// live, the same row is judged against the state now.
func TestStaysReadable(t *testing.T) {
	s := schema(t)
	x := payment(row.Decimal{Mantissa: 9000, Scale: 2})
	key := "e/0123456789ABCDEF0123456789"
	if _, err := s.Decode(key, x, trip, true); err != nil {
		t.Fatalf("as it landed: %v", err)
	}
	later := mem{"settle": trip["settle"]} // EUR's declaration gone since
	if _, err := s.Decode(key, x, later, false); err != nil {
		t.Errorf("read later: %v", err)
	}
	if _, err := s.Decode(key, x, later, true); err == nil {
		t.Error("live against the state now: accepted an undeclared currency")
	}
}
