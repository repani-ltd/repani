package rec

import (
	"reflect"
	"strings"
	"testing"

	"repani.com/row"
)

const dataSchema = `role    = str in ("ops" "sales" "finance" "head")
iso     code:str digits:int          at iso/{code} rows
        - EUR 2
        - JPY 0
money(c) = dec scale iso[c].digits
request makers:[role] first:[role]? second:[role]?  at request/{id:str}
        check Order: second == none or first != none
now     at:utc temp:f64 humid:f64 >= 0 place:str wind:dur?  at now
unit    id:str /[a-z]+/ partner:str in unit names:[n:str]   at unit/{id}
price   cur:str amount:money(cur)    at price/{n:int}
holder  member:str                   at holder/{role}
trade   lots:[lot:int size:int]      at trade
item    kind:str                     at item/{k:str} once
verdict pass:bool                    at verdict/{item:str} once
        check Approvable: item[item].kind == "approve"
p       x:int                        at p/{i:str} once
        check Q: q[i].x == x
q       x:int                        at q/{i:str} once
        check P: p[i].x == x
either  (x:int | y:str)              at either
member  = str in crew
crew    head:str in crew? size:int >= 0      at crew/{id:str}
        check NotSelf: head == none or head != id
        check Small: size < 5
        check Less: head == none or size < crew[head].size
seat    n:int > 0                    at seat/{member}
        check Few: n < 5 or member == "chair"
post    boss:str in crew             at post/{role}
word    = str /[a-z]+/
tool    id:word n:int                at tool/{id:word}
chip    mac:bin                      at chip/{id:str}
        check Mac: unique mac
ccy     digits:int >= 0              at ccy/{code:str} once
pot     cur:str in ccy sums:[x:dec scale ccy[cur].digits] n:int > 0   at pot/{id:str}
        check Most: sum sums <= 9
`

func dataOf(t *testing.T, files ...File) ([]Stored, error) {
	t.Helper()
	// a field cannot be named at: the schema's word
	s, err := Parse(File{"s.rec", strings.Replace(dataSchema, "at:utc", "seen:utc", 1)})
	if err != nil {
		t.Fatal(err)
	}
	return s.Data(files...)
}

// D1-D5: what is read, in the files' order, each record as Decode gives it.
func TestData(t *testing.T) {
	got, err := dataOf(t, File{"a.data", `# who may do what
request amend   # the office's
  makers   ops sales
  first    finance
  second   head

request import
  second   none
	makers		ops
  first none
now
  place "Larnaca  airport" # two spaces
  seen 2026-07-10T05:30:00Z
  temp -3
  humid 61.2
  wind 1h30m` + "\r\n"}, File{"b.data", `
unit ha
 partner acre
 names
unit acre
 partner ha
 names acre "none" "" "a # b" # #1 = [x] "say \"so\""
price 05
 cur JPY
 amount 1500
holder ops
 member "none"
`}, File{"c.data", ""})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	by := map[string]map[string]any{}
	for _, r := range got {
		keys = append(keys, r.Key)
		by[r.Key] = r.Rec.Fields
	}
	if want := "request/amend request/import now unit/ha unit/acre price/5 holder/ops"; strings.Join(keys, " ") != want {
		t.Errorf("keys %v, want %s", keys, want)
	}
	for _, c := range []struct {
		key, field string
		want       any
	}{
		{"request/amend", "makers", []any{"ops", "sales"}},
		{"request/import", "first", nil},
		{"request/amend", "id", "amend"},
		{"now", "place", "Larnaca  airport"},
		{"now", "temp", -3.0},
		{"now", "wind", row.Duration(5400000)},
		{"unit/ha", "names", []any{}},
		{"unit/acre", "names", []any{"acre", "none", "", "a # b"}},
		{"price/5", "amount", row.Decimal{Mantissa: 1500}},
		{"price/5", "n", int64(5)},
		{"holder/ops", "member", "none"},
	} {
		if v, ok := by[c.key][c.field]; !ok || !reflect.DeepEqual(v, c.want) {
			t.Errorf("%s %s: %#v, want %#v", c.key, c.field, v, c.want)
		}
	}
	// a # is a comment only when it stands alone
	got, err = dataOf(t, File{"d.data", "unit a\n partner a\n names #1 c# = [x] é \"say \\\"so\\\"\" \"#\"\n"})
	if err != nil {
		t.Fatal(err)
	}
	if v, want := got[0].Rec.Fields["names"], []any{"#1", "c#", "=", "[x]", "é", `say "so"`, "#"}; !reflect.DeepEqual(v, want) {
		t.Errorf("names %#v, want %#v", v, want)
	}
}

// Each mistake is told where it is, and hides no other.
func TestDataErrors(t *testing.T) {
	const ok = "unit a\n partner a\n names a\n"
	for _, c := range []struct {
		what, text string
		want       []string // every line, in order, by a part of it
	}{
		{"no such type", "units a\n partner a\n", []string{"x.data:1: no record type units"}},
		{"a schema in data", "u = str\n", []string{"1: no record type u"}},
		{"held as rows", "iso USD\n digits 2\n", []string{"1: iso is held as rows"}},
		{"a field of no record", " partner a\n" + ok, []string{"1: an indented line before any record"}},
		{"no key", "unit\n partner a\n names\n", []string{"1: want unit and its id alone"}},
		{"two keys", "unit a b\n partner a\n names\n", []string{"1: want unit and its id alone"}},
		{"a key where none is", "now x\n", []string{"1: now has one record and no key, not x"}},
		{"a key's type", "price x\n cur EUR\n amount 1.00\n", []string{"1: n: x is not an int; an int is written 12"}},
		{"a key's constraint", "unit A\n partner a\n names\n" + ok, []string{"1: unit.id: "}},
		{"a key-only field's constraint", "holder boss\n member x\n", []string{"1: holder key role: boss is not in"}},
		{"an empty key", "request \"\"\n makers\n first none\n second none\n", []string{"1: id: an empty key"}},
		{"a key given twice", ok + "\n" + ok, []string{"5: unit/a is at x.data:1 already"}},
		{"one record twice, as a key reads", "price 5\n cur JPY\n amount 1\nprice 05\n cur JPY\n amount 1\n", []string{"4: price/5 is at x.data:1 already"}},
		{"no such field", "unit a\n partnr a\n names\n", []string{"2: unit has no field partnr; it has id, partner, names"}},
		{"the key's field again", "unit a\n id a\n partner a\n names\n", []string{"2: id is at x.data:1 already"}},
		{"a field twice", "unit a\n partner a\n names\n partner a\n", []string{"4: partner is at x.data:2 already"}},
		{"fields missing", "request a\n makers ops\n", []string{"1: request/a has no first, second"}},
		{"none for a value due", "unit a\n partner none\n names none\n", []string{`2: partner: want a str, not none`, "3: names: want a list, not none; an empty list is its name alone"}},
		{"no value", "unit a\n partner\n names\n", []string{"2: partner: want one value, not 0"}},
		{"a string unquoted", "holder ops\n member Ann Lee\n", []string{"2: member: want one value, not 2"}},
		{"a string not closed", "holder ops\n member \"Ann\nunit A\n", []string{"2: a string with no closing quote", "3: unit/A has no partner, names"}},
		{"strings run together", "unit a\n partner a\n names \"a\"b\n", []string{"3: a string ends at its quote"}},
		{"a quote within", "unit a\n partner a\n names a\"b\n", []string{"3: a\"b: a string that holds a quote"}},
		{"a value's type", "now\n seen yesterday\n temp hot\n humid 1\n place x\n wind none\n", []string{"2: seen: yesterday is not a utc; a utc is written 2027-", "3: temp: hot is not an f64; an f64 is written 12.5"}},
		{"a value's constraint", "now\n seen 2026-07-10T05:30:00Z\n temp 1\n place x\n wind none\n humid -1\n", []string{"6: now.humid: -1 is not >= 0"}},
		{"a list's element", "request a\n makers ops boss\n first none\n second none\n", []string{"2: request.makers: boss is not in"}},
		{"a scale", "price 1\n cur JPY\n amount 1.50\n", []string{"3: price.amount: "}},
		{"a reference", "unit a\n partner b\n names\n", []string{"2: unit.partner: b is not in unit"}},
		{"a check", "request a\n makers ops\n first none\n second head\n", []string{"1: request: Order"}},
		{"nested rows", "trade\n lots 1 2\n", []string{"2: lots: it holds more than values"}},
		{"a group", "either\n x 1\n", []string{"1: either has a group"}},
		{"what is held once, wherever it stands", "verdict b\n pass true\nverdict c\n pass true\nitem b\n kind ack\n", []string{"1: verdict: Approvable", "3: verdict: Approvable"}},
		{"what is held once, itself at fault", "verdict b\n pass true\nitem b\n", []string{"3: item/b has no kind"}},
		{"records at fault by each other", "p a\n x 1\nq a\n x 2\n", []string{"1: p: Q", "3: q: P"}},
		// b is at fault, so nothing is said of a, which names it
		{"one fault told once", "unit a\n partner b\n names\nunit b\n partner b\n nams\n", []string{"6: unit has no field nams"}},
		{"one fault told once, a key's", "crew a\n head none\n size 9\nseat a\n n 1\n", []string{"1: crew: Small"}},
		{"one fault told once, a lookup's", "crew a\n head none\n size -1\ncrew b\n head a\n size 1\n", []string{"3: crew.size: -1"}},
		{"one fault told once, a scale's", "ccy EUR\n digits -2\npot a\n cur EUR\n sums 1.50\n n 1\n", []string{"2: ccy.digits: -2"}},
		{"one fault told once, a scale's field's", "ccy EUR\n digits 2\npot a\n cur EUX\n sums 1.50\n n 1\n", []string{"4: pot.cur: EUX is not in ccy; did you mean EUR?"}},
		// what leans on another's fault hides none of a record's own
		{"itself named, and a check", "crew a\n head a\n size 1\ncrew b\n head none\n size 2\nseat a\n n 1\n", []string{"1: crew: NotSelf"}},
		{"each other named, and a check each", "crew a\n head b\n size 9\ncrew b\n head a\n size 8\n", []string{"1: crew: Small", "4: crew: Small"}},
		{"one at fault named, and a field", "crew a\n head b\n size -1\ncrew b\n head none\n size 9\n", []string{"3: crew.size: -1", "4: crew: Small"}},
		{"one at fault named, and a check", "crew a\n head b\n size 9\ncrew b\n head none\n size x\n", []string{"1: crew: Small", "6: size: x is not an int"}},
		{"one at fault named, held once, and a field", "ccy EUR\n digits -2\npot a\n cur EUR\n sums 1.50\n n -1\n", []string{"2: ccy.digits: -2", "6: pot.n: -1"}},
		{"a scale's at fault, and a check of its list", "ccy EUR\n digits -2\npot a\n cur EUR\n sums 5.00 6.00\n n 1\n", []string{"2: ccy.digits: -2", "3: pot: Most (sum sums <= 9) does not hold: sum sums is 11.00"}},
		{"a key's at fault, and a check of it", "crew a\n head none\n size 9\nseat a\n n 9\n", []string{"1: crew: Small", `4: seat: Few (n < 5 or member == "chair") does not hold: n is 9, member is "a"`}},
		{"one at fault named, and a key", "crew a\n head none\n size 9\npost zz\n boss a\n", []string{"1: crew: Small", "4: post key role: zz is not in"}},
		{"a key and its field, of one rule", "tool A\n n 1\n", []string{"1: tool.id: "}},
		{"a field, and so no check", "crew a\n head a\n size -1\n", []string{"3: crew.size: -1 is not >= 0"}},
		{"a key-only field, and a field", "seat a\n n 0\n", []string{"1: seat key member: a is not in crew", "2: seat.n: 0 is not > 0"}},
		{"two alike, and another at fault", "chip a\n mac 0x0a\nchip b\n mac 0x0a\nchip c\n mac x\n", []string{"1: chip: Mac", "3: chip: Mac", "6: mac: x is not a bin"}},
		{"bins alike", "chip a\n mac 0x0a\nchip b\n mac 0x0A\nchip c\n mac 0x0b\n", []string{"1: chip: Mac", "3: chip: Mac"}},
	} {
		got, err := dataOf(t, File{"x.data", c.text})
		if err == nil || got != nil {
			t.Errorf("%s: read", c.what)
			continue
		}
		lines := strings.Split(err.Error(), "\n")
		if len(lines) != len(c.want) {
			t.Errorf("%s: %q, want %q", c.what, lines, c.want)
			continue
		}
		for i, w := range c.want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("%s: %q, want %q", c.what, lines[i], w)
			}
		}
	}
}
