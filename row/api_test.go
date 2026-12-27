package row

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

// TestAccepted: Encode takes the variants of ROW.t 8 and decodes them
// back as the canonical Go values.
func TestAccepted(t *testing.T) {
	when := time.Date(2026, 11, 21, 11, 30, 0, 5e6, time.FixedZone("x", 2*3600))
	in := Row{int(7), uint8(8), int32(-9), uint64(10), float32(1.5), when, 90 * time.Minute, []any{"a", nil}}
	b, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Row{int64(7), int64(8), int64(-9), int64(10), float64(1.5), when.UTC(), Duration(90 * 60000), Row{"a", nil}}
	again, _ := Encode(want)
	if !bytes.Equal(b, again) {
		t.Errorf("variants encode %x, canonical %x", b, again)
	}
	if !reflect.DeepEqual(out, want) { // the canonical Go types, and UTC
		t.Errorf("decoded %#v, want %#v", out, want)
	}
}

// TestScan: each item lands in a variable of its type, one that may be
// none in a pointer, and a row of another shape is refused at the item
// at fault.
func TestScan(t *testing.T) {
	when := time.Date(2026, 11, 21, 9, 30, 0, 0, time.UTC)
	b, err := Encode(Row{true, 7, Decimal{8640, 2}, 1.5, Day(20778), when, TimeOfDay(1), Duration(2), "x", []byte{1}, Row{"in", nil}, nil})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	var (
		yes  bool
		n    int64
		dec  Decimal
		f    float64
		day  Day
		at   time.Time
		tod  TimeOfDay
		dur  Duration
		s    string
		bin  []byte
		in   Row
		what any
	)
	if err := Scan(r, &yes, &n, &dec, &f, &day, &at, &tod, &dur, &s, &bin, &in, &what); err != nil {
		t.Fatal(err)
	}
	if got := (Row{yes, n, dec, f, day, at, tod, dur, s, bin, in, what}); !reflect.DeepEqual(got, r) {
		t.Errorf("scanned %#v, want %#v", got, r)
	}
	some, none := (*string)(nil), &n
	if err := Scan(r[10], &some, &none); err != nil || some == nil || *some != "in" || none != nil { // an item that is a row
		t.Errorf("Scan of %v into pointers = %v, %v, %v", r[10], some, none, err)
	}
	if err := Scan([]any{int8(3)}, &n); err != nil || n != 3 { // what Encode takes
		t.Errorf("Scan of an int8 = %d, %v", n, err)
	}
	for _, c := range []struct {
		r          any
		dst        []any
		code, path string
	}{
		{Row{"a"}, []any{&n}, "S001", "0"},
		{Row{"a", nil}, []any{&s, &bin}, "S001", "1"}, // none is not empty bytes
		{Row{"a", 1}, []any{&s, &some}, "S001", "1"},
		{Row{"a"}, []any{&s, &n}, "S002", "1"},
		{Row{"a", 1, 2}, []any{&s}, "S003", "1"},
		{"a", nil, "S001", ""},
		{nil, nil, "S001", ""},
		{Row{"a"}, []any{new(int)}, "V009", "0"},
		{Row{"a", int64(1 << 53)}, []any{&s, &n}, "V001", "1"},
		{struct{}{}, nil, "V009", ""},
	} {
		e, ok := code(Scan(c.r, c.dst...))
		if !ok || e.Code != c.code || pathString(e.Path) != c.path {
			t.Errorf("Scan(%#v, %T): %v, want %s at %q", c.r, c.dst, e, c.code, c.path)
		}
	}
}

// TestString: a value prints as its canonical text, and one outside its
// type, which has none, as Go writes it.
func TestString(t *testing.T) {
	r := Row{Decimal{9000, 2}, Day(20778), TimeOfDay(34200000), Duration(5415250)}
	if got, want := fmt.Sprint(r), "[90.00 2026-11-21 09:30:00.000 1h30m15.25s]"; got != want {
		t.Errorf("a row prints %s, want %s", got, want)
	}
	for _, v := range []fmt.Stringer{Decimal{1, -1}, Decimal{math.MinInt64, 99}, Day(math.MaxInt64), TimeOfDay(-1), Duration(math.MinInt64)} {
		if got, want := v.String(), fmt.Sprintf("%#v", v); got != want {
			t.Errorf("%#v prints %s, want %s", v, got, want)
		}
	}
}

// TestLabelAndValue: FormatLabeled checks its labels, and FormatValue
// refuses a row whatever it holds, as row.js does.
func TestLabelAndValue(t *testing.T) {
	if _, err := FormatLabeled([]Labeled{{Label: "\xff", Row: Row{}}}); err == nil || err.(*Error).Code != "V008" {
		t.Errorf("a label that is no UTF-8: %v, want V008", err)
	}
	if _, err := FormatValue(Row{math.NaN()}); err == nil || err.(*Error).Code != "T004" {
		t.Errorf("FormatValue(Row{NaN}): %v, want T004", err)
	}
}

// TestLabeledLine: ParseLabeled gives each row the line of its own line,
// wherever that stands among the text's lines and its blank ones, as
// row.js does.
func TestLabeledLine(t *testing.T) {
	got, err := ParseLabeled(labeledLines)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Label != "b" || got[0].Line != 5 || got[1].Label != "a" || got[1].Line != 4 {
		t.Errorf("ParseLabeled = %+v, want b at line 5, a at line 4", got)
	}
}

// labeledLines is the text of TestLabeledLine, and of its twin in
// testdata/row_test.js.
const labeledLines = "\n\"b\" 0: int = 1\n\n\"a\": row\n\"b\": row\n"

// TestRefused: a value outside its type fails Encode and Format alike,
// never rounded.
func TestRefused(t *testing.T) {
	cases := []struct {
		v    any
		code string
	}{
		{int64(1 << 53), "V001"},
		{uint64(1 << 60), "V001"},
		{Decimal{1, 16}, "V002"},
		{Decimal{1 << 53, 2}, "V002"},
		{math.NaN(), "V003"},
		{math.Copysign(0, -1), "V003"},
		{float32(math.Inf(1)), "V003"},
		{Day(maxDay + 1), "V004"},
		{time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC), "V005"},
		{time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), "V005"},
		{time.Unix(1<<61, 0), "V005"}, // whose milliseconds wrap around to 0
		{TimeOfDay(maxTime + 1), "V006"},
		{Duration(1 << 53), "V007"},
		{time.Duration(1500), "V007"},
		{"\xff", "V008"},
		{map[string]int{}, "V009"},
		{struct{}{}, "V009"},
		{Row{Row{Row{Row{}}}}, "R005"},
	}
	for _, c := range cases {
		for name, f := range map[string]func(Row) error{
			"encode": func(r Row) error { _, err := Encode(r); return err },
			"format": func(r Row) error { _, err := Format(r); return err },
		} {
			err := f(Row{"x", c.v})
			e, ok := code(err)
			if !ok || e.Code != c.code {
				t.Errorf("%s %#v: %v, want %s", name, c.v, err, c.code)
				continue
			}
			if c.code != "R005" && pathString(e.Path) != "1" {
				t.Errorf("%s %#v: path %v, want 1", name, c.v, e.Path)
			}
		}
	}
}
