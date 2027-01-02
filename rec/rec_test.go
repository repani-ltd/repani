package rec

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"repani.com/row"
)

// mem is a State: records by type, each under its key field's value.
type mem map[string][]*Record

func (m mem) Get(t string, k any) *Record {
	for _, r := range m[t] {
		if k == nil || r.Fields[keyField[t]] == k {
			return r
		}
	}
	return nil
}

func (m mem) Each(t string, f func(*Record) bool) {
	for _, r := range m[t] {
		if !f(r) {
			return
		}
	}
}

var keyField = map[string]string{"settle": "", "cur": "code", "iso": "code", "guest": "id"}

func rec(t string, kv ...any) *Record {
	r := &Record{Type: t, Fields: map[string]any{}}
	for i := 0; i < len(kv); i += 2 {
		r.Fields[kv[i].(string)] = kv[i+1]
	}
	return r
}

// trip is the stream the vectors are read against: JPY the trip's, EUR,
// KWD and BTC declared, BTC stored by the trip as a currency of its own
// (8 digits), which iso, held as rows, never reads; and Anna a guest.
var trip = mem{
	"settle": {rec("settle", "code", "JPY")},
	"cur":    {rec("cur", "code", "EUR"), rec("cur", "code", "KWD"), rec("cur", "code", "BTC")},
	"iso":    {rec("iso", "code", "BTC", "digits", int64(8), "name", "Bitcoin")},
	"guest":  {rec("guest", "id", "ANNA0000", "name", "anna")},
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// tripFiles are a trip's schema.
func tripFiles(t *testing.T) []File {
	return []File{{"names.rec", read(t, "testdata/names.rec")}, {"trip.rec", read(t, "testdata/trip.rec")}, {"iso.rec", read(t, "testdata/iso.rec")}}
}

func schema(t *testing.T) *Schema {
	t.Helper()
	s, err := Parse(tripFiles(t)...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSchema(t *testing.T) {
	s := schema(t)
	if got := strings.Join(s.Types(), " "); got != "settle cur rate guest x p n r tag iso" {
		t.Errorf("types %s", got)
	}
	if n := len(s.Rows("iso")); n != 12 {
		t.Errorf("%d iso rows", n)
	}
	if s.Hold("x") != "once" || s.Hold("cur") != "" || s.Keys("p")[1] != (Key{"pay/", "id"}) {
		t.Error("holds or keys")
	}
}

// vector is one stored row of testdata/vectors.txt: "ok" reads alone and
// live, "bad" fails alone, "live" reads alone and fails when its write lands.
type vector struct{ want, key, what, text string }

func vectors(t *testing.T) []vector {
	var vs []vector
	for _, block := range strings.Split(read(t, "testdata/vectors.txt"), "== ")[1:] {
		head, body, _ := strings.Cut(block, "\n")
		f := strings.Fields(head)
		vs = append(vs, vector{f[0], f[1], strings.Join(f[2:], " "), body})
	}
	return vs
}

func TestVectors(t *testing.T) {
	s := schema(t)
	for _, v := range vectors(t) {
		r, err := row.Parse(v.text)
		if err != nil {
			t.Fatalf("%s: %v", v.what, err)
		}
		_, e1 := s.Decode(v.key, r, trip, false)
		_, e2 := s.Decode(v.key, r, trip, true)
		got, why := "ok", e2
		switch {
		case e1 != nil:
			got, why = "bad", e1
		case e2 != nil:
			got = "live"
		}
		if got != v.want {
			t.Errorf("%s: %s, want %s (%v; %v)", v.what, got, v.want, e1, e2)
		}
		t.Logf("%-4s %-55s %v", got, v.what, why)
		if got == "ok" {
			// a row that reads encodes back to itself
			d, _ := s.Decode(v.key, r, trip, false)
			again, err := s.Encode(d, trip)
			if err != nil {
				t.Errorf("%s: encode: %v", v.what, err)
			} else if x, y := enc(t, again), enc(t, r); !bytes.Equal(x, y) {
				t.Errorf("%s: encodes to %x, was %x", v.what, x, y)
			}
		}
	}
}

func enc(t *testing.T, r row.Row) []byte {
	b, err := row.Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// beneath: the trip holds iso as rows (REC.t, C12), so a record stored at a row's
// key, as an app upgrade shipping a row a trip had stored would meet, is none
// of it: a payment in EUR is under the row's 2 digits, a stored 3 or none. (A
// type held once or put again keeps a stored record in a row's place: fixCases.)
type beneathCase struct {
	st   mem
	d    row.Decimal
	want string
}

func beneathCases() []beneathCase {
	plain := mem{"settle": trip["settle"], "cur": {rec("cur", "code", "EUR")}}
	over := mem{"settle": trip["settle"], "cur": plain["cur"], "iso": {rec("iso", "code", "EUR", "digits", int64(3), "name", "Euro")}}
	return []beneathCase{
		{plain, row.Decimal{Mantissa: 9000, Scale: 2}, ""},
		{over, row.Decimal{Mantissa: 9000, Scale: 2}, ""},
		{over, row.Decimal{Mantissa: 90000, Scale: 3}, "is not at scale 2"},
	}
}

func payment(d row.Decimal) row.Row {
	return row.Row{"p", row.Day(20736), "EUR", d, nil, "ANNA0000", "BEN00000"}
}

func TestBeneath(t *testing.T) {
	s := schema(t)
	for _, c := range beneathCases() {
		_, err := s.Decode("e/0123456789ABCDEF0123456789", payment(c.d), c.st, true)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("EUR at %v: %v, want %q", c.d, err, c.want)
		}
	}
}

// lookupSrc: a check reaches another record only by key. A field may share
// a record type's name: bare, the name is the field. A lookup into records
// that never change runs on decode; into ones put again, when a write lands.
const lookupSrc = `
iso  code:str digits:int     at iso/{code} once
  - EUR 2
  - KWD 3
  - XXX 2
cur  code:str                at cur/{code}
a    cur:str                 at a/{cur}
  check Digits:   iso[cur].digits <= 2
  check Declared: cur[cur].code == cur
  check Field:    cur != "XXX"
`

type lookupCase struct {
	cur  string
	st   mem
	live bool
	want string
}

func lookupCases() []lookupCase {
	declared := mem{"cur": {rec("cur", "code", "EUR"), rec("cur", "code", "KWD")}}
	return []lookupCase{
		{"EUR", nil, false, ""},
		{"EUR", declared, true, ""},
		{"EUR", nil, true, "Declared"},
		{"KWD", declared, false, "Digits"},
		{"XXX", nil, false, "Field"},
		{"ZZZ", nil, false, "Digits: cannot compare none with 2"}, // no such record: none, and the check says so
	}
}

func TestLookup(t *testing.T) {
	s, err := Parse(File{"lookup.rec", lookupSrc})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range lookupCases() {
		_, err := s.Decode("a/"+c.cur, row.Row{"a", c.cur}, c.st, c.live)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s live=%v: %v, want %q", c.cur, c.live, err, c.want)
		}
	}
}

// lintCases: each ambiguity REC.t's rules remove is refused when the file is
// read, naming why; and the forms they leave read as meant (want "").
var lintCases = []struct{ src, want string }{
	// ROW's four levels: the record, x, its elements, their q
	{"a x:[p:int q:[r:int]] at a\n", ""},
	{"a x:[p:int q:[r:int s:int]] at a\n", "test.rec:1: a.x.q: a row at level 5; ROW holds 4"},
	{"a x:[p:int q:{r:int s:[t:int]}] at a\n", "a.x.q.s: a row at level 5"},
	{"lines = [p:int q:[r:int]]\na x:lines at a\n", ""},
	{"lines = [p:int q:[r:int]]\na (x:{y:lines} | none) at a\n", "a.x.y.q: a row at level 5"},
	{"b x:[p:int q:[r:int]] at b\na was:b at a\n", "test.rec:2: a.was.x.q: a row at level 5"},
	{"b x:int at b\nc x:[p:int q:[r:int]] at c\na was:(b | c) at a\n", "a.was.x.q: a row at level 5"},
	{"a x:int was:a? at a\n", ""}, // within itself: its records' depth is theirs
	{"a (x:int | y:int) at a\n", "two alternatives start with a int"},
	{"a (x:int? y:int | none) at a\n", "starts with a group or an optional field"},
	{"a (x:int | x:str) at a\n", "x in two alternatives"},
	{"money(c) = dec scale iso[c].digits\niso code:str digits:int at iso/{code} once\na amount:money(cur) cur:str at a\n", "cur names no field before it"},
	{"money(c) = dec scale iso[c].digits\niso code:str digits:int at iso/{code}\na cur:str amount:money(cur) at a\n", "which can change"},
	{"a x:int at e/{x} | e/x/{x}\n", "overlaps"},
	{"a x:int at a/{y}\n", "names no field and no type"},
	{"t = str /(?=a)b/\n", "uses (?="},
	{"b x:int at b\na r:(b | b) at a\n", "two alternatives are a row:b"},
	{"a x:int at a\n  check C: y > 1\n", "test.rec:2: a: C: y is no field of a; it has x, and a string is quoted, \"y\""},
	{"b x:int at b\na y:int at a\n  check C: b.x > 1\n", "b is no field of a; a record is b[key], or b[]"},
	{"b x:int at b/{x}\na y:int at a\n  check C: b[].x > 1\n", "b[] names no one record"},
	{"b x:int at b\na y:int at a\n  check C: b[y].x > 1\n", "takes no key"},
	{"a y:int at a\n  check C: zz[y].x > 1\n", "zz[...] reads no record type"},
	{"a x:int at a\na y:int at a\n", "a twice"},
	{"r (a:int | none) at r/{k:str}\n", ""}, // a record may start with a group: no "=", so no named type
	{"a x:int at a\n  check C: x\n  check D x\n", "test.rec:3: a check is Name: expression"},
	{"b x:int at b\na y:int in (b[].x) at a\n", "a domain is every record's value: b or b.f; b[k] is one record, in a check"},
	// a type's arguments touch its name; after a space, ( starts a group
	{"id = str\na s:[p:id (w:int | f:str)] at a\n", ""},
	{"money(c) = dec scale iso[c].digits\niso code:str digits:int at iso/{code} once\na c:str x:money (c) at a\n", "a type's arguments touch its name, at \"(\"; write money(c)"},
	// the review's: what the file can say wrong is said when it is read
	{"a s:str len>=1 at a\n", "test.rec:1: a.s: len counts a row's items, not a str's"},
	{"a x:int bytes <= 2 at a\n", "a.x: bytes counts a str's or a bin's bytes, not an int's"},
	{"a s:str bytes == 2 at a\n", "bytes takes >, >=, < or <="},
	{"a x:int > abc at a\n", "test.rec:1: a.x: want a value after >, at \"abc\""},
	{"a x:dec scale 99 at a\n", "a.x: scale 99 is not 0 to 15"},
	{"a x:int scale 2 at a\n", "a.x: scale is a dec's, not an int's"},
	{"a x:int /[0-9]+/ at a\n", "a.x: a pattern matches a str, not an int"},
	{"a x:str in (1 2) at a\nb y:int in (1 \"x\") at b\n", "b.y: \"x\" is not an int"},
	{"a x:(int | str) at a\n", "a union is of record types"},
	{"a x:str at a/{n:int}\n", ""},
	{"lab = {y:int}\na x:str at a/{n:lab}\n", "the hole {n} is of a base type"},
	{"iso code:str at iso/{code} once\n  - EUR\n  - EUR\n", "test.rec:3: iso: two rows under iso/EUR"},
	{"iso code:str at iso/{code} once\n  - EU\"R\n", "a bare cell holds no quote"},
	{"a x:str /a\\S/ at a\n", "uses \\S"},
	{"a x:str /[[:digit:]]/ at a\n", "uses [[:"},
	{"a x:str /(?i)a/ at a\n", "uses (?"},
	// a named type is checked as written, whether a field uses it or not
	{"x = str in nope\n", "test.rec:1: x: in nope, which is no record type"},
	{"t = nope\n", "test.rec:1: t: no type nope"},
	{"t = int /a/\n", "test.rec:1: t: a pattern matches a str, not an int"},
	{"money(c) = dec scale iso[c].digits\niso code:str digits:int at iso/{code}\n", "test.rec:1: money: scale looks up iso, which can change"},
	{"money(c) = dec scale iso[c].digits\niso code:str digits:int at iso/{code} once\n", ""},
	// rows: a type held as its rows alone ships some
	{"iso code:str at iso/{code} rows\n", "test.rec:1: iso: held as rows, it has no row"},
	{"iso code:str at iso/{code} rows\n  - EUR\n", ""},
	// a character by its code point: \u{...}, which both read alike
	{"a x:str /[^\\u{200b}]+/ at a\n", ""},
	{"a x:str /[^\\x{200b}]+/ at a\n", "uses \\x{"},
	{"a x:str /[^\\u200b]+/ at a\n", "uses \\u without braces"},
	// the cuts: no stream statement, no const hold, no unions of base types
	{"stream trip\n", "test.rec:1:"},
	{"a x:int at a const\n", "test.rec:1:"},
	{"a x:int at a\n  check C: x * 2 > 0\n", "trailing, at \"*\""}, // no arithmetic but + and -
	{"a x:int at a\n  check C: x == 2-1\n", ""},                    // in a check, 2-1 is a subtraction
}

// fixCases: a stored row read against a schema, for the review's bugs.
type fixCase struct {
	what, src, key string
	r              row.Row
	st             mem
	want           string
}

func fixCases() []fixCase {
	x := "x a:int b:int at x/{id:str}\n  check Over: b <= a\nr rep:(x) at r/{e:str}\n"
	kwd := mem{"iso": {rec("iso", "code", "KWD", "digits", int64(3))}}
	iso := "iso code:str digits:int at iso/{code} once\n"
	rows := "iso code:str digits:int at iso/{code} rows\n  - EUR 2\nmoney(c) = dec scale iso[c].digits\na c:str m:money(c) at a\n"
	return []fixCase{
		{"an edit's replacement runs its checks", x, "r/1", row.Row{"r", row.Row{"x", int64(1), int64(5)}}, nil, "x: Over (b <= a)"},
		{"a lookup by a none key names no record", iso + "a c:str? at a\n  check K: iso[c].digits == 3\n", "a", row.Row{"a", nil}, kwd, "a: K (iso[c].digits == 3)"},
		{"a scale by a none field", iso + "money(c) = dec scale iso[c].digits\na c:str? m:money(c) at a\n", "a", row.Row{"a", nil, row.Decimal{Mantissa: 1}}, kwd, "a.m: c is none, so it names no iso"},
		{"times compare", "a t:time > 07:00 at a\n  check C: t == t\n", "a", row.Row{"a", row.TimeOfDay(8 * 3600000)}, nil, ""},
		{"times in a set", "a t:time in (08:00) at a\n", "a", row.Row{"a", row.TimeOfDay(8 * 3600000)}, nil, ""},
		{"durations compare", "a d:dur at a\n  check C: d == d\n", "a", row.Row{"a", row.Duration(1500)}, nil, ""},
		{"an int hole is read as an int", "a x:str at a/{n:int}\n  check N: n == 5\n", "a/5", row.Row{"a", "s"}, nil, ""},
		{"an int hole is no int", "a x:str at a/{n:int}\n", "a/q", row.Row{"a", "s"}, nil, "a key n: q is not an int; an int is written 12"},
		{"in compares decimals by value", "a x:dec in (1.0) at a\n", "a", row.Row{"a", row.Decimal{Mantissa: 100, Scale: 2}}, nil, ""},
		{"bytes counts a str's UTF-8", "a s:str bytes <= 4 at a\n", "a", row.Row{"a", "café"}, nil, "a.s: 5 bytes, not <= 4"},
		{"bytes within", "a s:str bytes <= 4 at a\n", "a", row.Row{"a", "cafe"}, nil, ""},
		{"bytes of a bin", "a b:bin bytes >= 2 at a\n", "a", row.Row{"a", []byte{1}}, nil, "a.b: 1 bytes, not >= 2"},
		{"an absent own hole matches no key", "a (x:str | none) at a/{x}\n", "a/none", row.Row{"a", nil}, nil, "a: key says x \"none\", the row has none"},
		// a type held once keeps a record stored at a row's key in its place
		// (REC.t, Holding and rows): an upgrade adding a row never invalidates
		// what a stream stored
		{"a stored record in a row's place", strings.Replace(rows, " rows\n", " once\n", 1), "a", row.Row{"a", "EUR", row.Decimal{Mantissa: 1500, Scale: 3}},
			mem{"iso": {rec("iso", "code", "EUR", "digits", int64(3))}}, ""},
		// a type held as rows is its rows: a record stored of it, over a row
		// or beside one, is none of it (REC.t, C12)
		{"rows over what is stored", rows, "a", row.Row{"a", "EUR", row.Decimal{Mantissa: 150, Scale: 2}},
			mem{"iso": {rec("iso", "code", "EUR", "digits", int64(0))}}, ""},
		{"rows alone", rows, "a", row.Row{"a", "ZZZ", row.Decimal{Mantissa: 1}},
			mem{"iso": {rec("iso", "code", "ZZZ", "digits", int64(0))}}, "ZZZ is not in iso"},
		// a character named by its code point, \u{200b}, a zero-width space
		{"a code point named", "a s:str /[^\\u{200b}]+/ at a\n", "a", row.Row{"a", "a\xe2\x80\x8bb"}, nil, "does not match /[^\\u{200b}]+/"},
		{"a code point named, absent", "a s:str /[^\\u{200b}]+/ at a\n", "a", row.Row{"a", "ab"}, nil, ""},
		// a bin and a bool have no order, but one is another or is not
		{"bins alike", "a b:bin c:bin at a\n  check C: b == c\n", "a", row.Row{"a", []byte{1, 2}, []byte{1, 2}}, nil, ""},
		{"bins alike, not to be", "a b:bin c:bin at a\n  check C: b != c\n", "a", row.Row{"a", []byte{1, 2}, []byte{1, 2}}, nil, "a: C (b != c) does not hold: b is 0x0102, c is 0x0102"},
		{"bins of two lengths", "a b:bin c:bin at a\n  check C: b == c\n", "a", row.Row{"a", []byte{1, 2}, []byte{1}}, nil, "a: C (b == c)"},
		{"bins of one length", "a b:bin c:bin at a\n  check C: b == c\n", "a", row.Row{"a", []byte{1, 2}, []byte{1, 3}}, nil, "a: C (b == c)"},
		{"a bin and none", "a b:bin c:bin? at a\n  check C: b == c\n", "a", row.Row{"a", []byte{}, nil}, nil, "a: C (b == c)"},
		{"a bin twice in a list", "a l:[x:bin] at a\n  check C: distinct l\n", "a", row.Row{"a", row.Row{[]byte{1}, []byte{2}, []byte{1}}}, nil, "a: C (distinct l)"},
		{"bins apart in a list", "a l:[x:bin] at a\n  check C: distinct l\n", "a", row.Row{"a", row.Row{[]byte{1}, []byte{2}, []byte{}}}, nil, ""},
		{"a bin in a set", "a b:bin in (0x01 0x02) at a\n", "a", row.Row{"a", []byte{2}}, nil, ""},
		{"a bin in no set", "a b:bin in (0x01 0x02) at a\n", "a", row.Row{"a", []byte{3}}, nil, "a.b: 0x03 is not in 0x01 0x02"},
		{"a bin that is not one", "a b:bin != 0x at a\n", "a", row.Row{"a", []byte{1}}, nil, ""},
		{"a bin that is", "a b:bin != 0x at a\n", "a", row.Row{"a", []byte{}}, nil, "a.b: 0x is not != 0x"},
		{"a bool that is not one", "a b:bool != false at a\n", "a", row.Row{"a", true}, nil, ""},
		{"a bool that is", "a b:bool != false at a\n", "a", row.Row{"a", false}, nil, "a.b: false is not != false"},
	}
}

func TestFixes(t *testing.T) {
	for _, c := range fixCases() {
		s, err := Parse(File{"fix.rec", c.src})
		if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		_, err = s.Decode(c.key, c.r, c.st, false)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.what, err, c.want)
		}
	}
}

// TestFiles: a schema is its files read together: a type one file declares,
// another uses; a type twice across them is refused; errors name the file.
func TestFiles(t *testing.T) {
	app := File{"app.rec", "a cur:str in iso amount:dec scale iso[cur].digits at a/{cur}\n"}
	iso := File{"iso.rec", "iso code:str digits:int at iso/{code} once\n  - EUR 2\n"}
	s, err := Parse(app, iso)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decode("a/EUR", row.Row{"a", "EUR", row.Decimal{Mantissa: 900, Scale: 2}}, nil, false); err != nil {
		t.Errorf("a type from the other file: %v", err)
	}
	if _, err := Parse(app, iso, File{"more.rec", "\niso code:str at iso/{code}\n"}); err == nil || !strings.Contains(err.Error(), "more.rec:2: iso twice") {
		t.Errorf("iso twice: %v", err)
	}
}

func TestLint(t *testing.T) {
	for _, c := range lintCases {
		_, err := Parse(File{"test.rec", c.src})
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.src, err, c.want)
		}
	}
}

// arithSrc is an expense of 90.00 EUR at 172, fixed shares of 10.00 and
// 20.00 EUR, settled exactly as 15480 JPY; each arithCase a check on it.
const arithSrc = `
iso  code:str digits:int at iso/{code} once
  - EUR 2
  - JPY 0
money(c) = dec scale iso[c].digits
e    cur:str amount:money(cur) rate:dec fixed:[v:money(cur)] settled:{cur:str amount:money(cur)} at e/{id:str}
`

var arithRow = row.Row{"e", "EUR", row.Decimal{Mantissa: 9000, Scale: 2}, row.Decimal{Mantissa: 172},
	row.Row{row.Decimal{Mantissa: 1000, Scale: 2}, row.Decimal{Mantissa: 2000, Scale: 2}},
	row.Row{"JPY", row.Decimal{Mantissa: 15480}}}

// arithCases: sums and comparisons, exact, numbers by value across scales;
// no other arithmetic.
var arithCases = []struct{ check, want string }{
	{"sum fixed == 30", ""}, // 30.00 is 30
	{"sum fixed <= amount", ""},
	{"amount - sum fixed == 60", ""},
	{"rate + 1 == 173", ""},
	{"-amount < 0", ""},
	{"sum fixed + 0.001 > 30", ""}, // at the larger scale
	{"settled.amount == 15480", ""},
	{"settled.cur == \"JPY\"", ""},
	{"amount + settled.cur > 0", "not numbers"},
	{"amount > 100", "C (amount > 100)"}, // a check that does not hold
}

// TestNoArithmetic: what checks do not do is refused as the file is read.
func TestNoArithmetic(t *testing.T) {
	for _, c := range []string{"amount * rate == 1", "amount / rate to 2 == 1", "round(amount, 0) == 90", "amount as cur == 1"} {
		if _, err := Parse(File{"arith.rec", arithSrc + "  check C: " + c + "\n"}); err == nil {
			t.Errorf("%s: read", c)
		}
	}
}

func TestArithmetic(t *testing.T) {
	for _, c := range arithCases {
		s, err := Parse(File{"arith.rec", arithSrc + "  check C: " + c.check + "\n"})
		if err != nil {
			t.Fatalf("%s: %v", c.check, err)
		}
		_, err = s.Decode("e/1", arithRow, nil, false)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.check, err, c.want)
		}
	}
}
