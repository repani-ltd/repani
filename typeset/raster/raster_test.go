package raster

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// some is a row of a few random segments, often alike and often spaces.
func some(rnd *rand.Rand) Row {
	r := Row{Role: Role(rnd.IntN(5))}
	for range rnd.IntN(4) {
		var s Segment
		for range 1 + rnd.IntN(3) {
			s.Text += string([]rune("   aé€")[rnd.IntN(6)])
		}
		s.FG, s.BG, s.Bold = Color(rnd.IntN(3)), Color(rnd.IntN(2)*4), rnd.IntN(4) == 0
		s.Target = []string{"", "", "x", "y"}[rnd.IntN(4)]
		r.Segments = append(r.Segments, s)
	}
	return r
}

func random(rnd *rand.Rand) *Board {
	b := &Board{Width: uint8(10 + rnd.IntN(2)), AsOf: uint32(rnd.IntN(2))}
	for range rnd.IntN(5) {
		b.Add(some(rnd)) // or not, if it is one that cannot be sent
	}
	return b
}

func read(t *testing.T, r *Reader, b []byte) {
	t.Helper()
	if err := r.Read(b); err != nil {
		t.Fatal(err)
	}
}

// What is written reads back the same, whatever the reader held, and an
// update turns the board it was made from into the other.
func TestRoundTrip(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		old, now := random(rnd), random(rnd)
		whole, err := now.Append(nil)
		if err != nil {
			t.Fatal(err)
		}
		var r Reader
		first, _ := old.Append(nil)
		read(t, &r, first)
		held := r
		read(t, &r, whole)
		if !reflect.DeepEqual(show(r.Board()), show(now)) {
			t.Fatalf("whole board\n%+v\nwant\n%+v", r.Board(), now)
		}
		if again, err := r.Board().Append(nil); err != nil || !bytes.Equal(again, whole) {
			t.Fatalf("written again % x, %v\nwant % x", again, err, whole)
		}
		up, err := now.AppendUpdate(nil, old)
		if err != nil || len(up) > len(whole) {
			t.Fatalf("update % x, %v", up, err)
		}
		read(t, &held, up)
		if !reflect.DeepEqual(show(held.Board()), show(now)) {
			t.Fatalf("update % x leaves\n%+v\nwant\n%+v", up, held.Board(), now)
		}
	}
}

func TestUpdate(t *testing.T) {
	row := func(s string) Row { return Row{Segments: []Segment{{Text: s}}} }
	old := &Board{Width: 9, Rows: []Row{row("a"), row("b"), {}}}
	header := func(height, asOf byte) string {
		return string([]byte{0, 9, height, 9, 0, asOf, 0, 0, 0, 0, 0})
	}
	for _, c := range []struct {
		name string
		now  Board
		want string
	}{
		{"nothing", *old, ""},
		{"the same in another form", Board{Width: 9, Rows: []Row{row("a  "), {Segments: []Segment{{Text: "b"}, {Text: " "}}}, {}}}, ""},
		{"a row", Board{Width: 9, Rows: []Row{row("a"), row("B"), {}}}, "\x02\x00\x01\x00B\x00"},
		{"a row made blank", Board{Width: 9, Rows: []Row{row("a"), {}, {}}}, "\x02\x00\x00"},
		{"a role", Board{Width: 9, Rows: []Row{{Title, row("a").Segments}, row("b"), {}}}, "\x01\x01\x01\x00a\x00"},
		{"a time", Board{Width: 9, AsOf: 7, Rows: old.Rows}, header(3, 7)},
		{"fewer rows", Board{Width: 9, Rows: old.Rows[:1]}, header(1, 0)},
		{"more rows, blank", Board{Width: 9, Rows: append(old.Rows[:3:3], Row{})}, header(4, 0)},
		{"more rows", Board{Width: 9, Rows: append(old.Rows[:3:3], row("d"))}, header(4, 0) + "\x04\x00\x01\x00d\x00"},
	} {
		got, err := c.now.AppendUpdate([]byte("before"), old)
		if want := "before" + c.want; err != nil || string(got) != want {
			t.Errorf("%s: %q, %v, want %q", c.name, got, err, want)
		}
	}
}

// An error leaves what there was.
func TestErrorsChangeNothing(t *testing.T) {
	b := Board{Width: 3}
	if err := b.Add(Row{Segments: []Segment{{Text: "four"}}}); err == nil || len(b.Rows) != 0 {
		t.Errorf("Add: %v, %d rows", err, len(b.Rows))
	}
	b.Rows = []Row{{}, {Segments: []Segment{{Text: "four"}}}}
	got, err := b.Append([]byte{1, 2})
	if want := "raster: row 2: 4 columns, on a board of 3"; err == nil || err.Error() != want || !bytes.Equal(got, []byte{1, 2}) {
		t.Errorf("Append = % x, %v, want %q", got, err, want)
	}
}

// Add leaves the row it was given alone, and a board a Reader has given
// is not changed by what it reads later.
func TestKept(t *testing.T) {
	segs := []Segment{{Text: "a "}, {Text: "b  "}}
	b := Board{Width: 9}
	if err := b.Add(Row{Segments: segs}); err != nil {
		t.Fatal(err)
	}
	if segs[0].Text != "a " || segs[1].Text != "b  " {
		t.Errorf("Add changed its row: %v", segs)
	}
	var r Reader
	whole, _ := b.Append(nil)
	read(t, &r, whole)
	was := r.Board()
	read(t, &r, []byte("\x01\x00\x01\x00c\x00"))
	if was.Line(0) != "a b      " || r.Board().Line(0) != "c        " {
		t.Errorf("%q, then %q", was.Line(0), r.Board().Line(0))
	}
}

// A malformed input is refused with the byte it goes wrong at.
func TestReadErrors(t *testing.T) {
	for in, want := range map[string]string{
		"\x00\x08":                      "byte 1: a header of 8 bytes",
		"\x01\x00\x01":                  "byte 3: the input ends",
		"\x01\x00\x01\x00\xe2\x82":      "byte 6: the input ends",
		"\x01\x00\x01\x80\x00a\x00":     "byte 4: a link with no target",
		"\x01\x00\x01\x80\x03a b.\x00":  "byte 6: 20 in a target",
		"\x01\x00\x02\x00a\xc0\x80\x00": "byte 5: text that is not UTF-8",
		"\x01\x00\xff\x00" + strings.Repeat("a", 255) + "\x01\x00a\x00": "byte 259: a row of more than 255",
	} {
		var r Reader
		if err := r.Read([]byte(in)); err == nil || !strings.HasPrefix(err.Error(), "raster: "+want) {
			t.Errorf("Read(%.20q) = %v, want %q", in, err, want)
		}
	}
}

func TestANSI(t *testing.T) {
	b := Board{Width: 6, Rows: []Row{{Role: Rule}, {Segments: []Segment{{Text: "ab", Target: "x"}, {Text: "cd", FG: Red, BG: Blue, Bold: true}}}}}
	want := "──────\n\x1b[0;4mab\x1b[0m\x1b[0;1;31;44mcd\x1b[0m\x1b[0;44m  \x1b[0m\n"
	if got := b.ANSI(); got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
}

func TestNames(t *testing.T) {
	if Rule.String() != "rule" || White.String() != "white" || Italian.String() != "Italian" || Role(9).String() != "Role(9)" {
		t.Error("names")
	}
}

// FuzzRead holds a Reader to any bytes: it never panics, what it takes
// shows a full row for each, and a board of it in the one form reads back.
func FuzzRead(f *testing.F) {
	v := Board{Width: 9, Rows: []Row{{Title, []Segment{{Text: "aé", FG: Red, BG: Blue}}}, {Role: Rule}, {Text, []Segment{{Text: "€", Target: "x"}}}}}
	b, err := v.Append(nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(b)
	f.Fuzz(func(t *testing.T, in []byte) {
		var r Reader
		if r.Read(in) != nil || r.Board() == nil {
			return
		}
		b := r.Board()
		b.ANSI()
		for i, row := range b.Rows {
			if n := len([]rune(b.Line(i))); row.Role != Rule && n != int(b.Width) {
				t.Fatalf("row %d shows %d columns of %d", i, n, b.Width)
			}
		}
		out, err := b.Append(nil)
		if err != nil {
			return
		}
		var again Reader
		read(t, &again, out)
		for i := range b.Rows {
			if got, want := again.Board().Line(i), b.Line(i); got != want {
				t.Fatalf("row %d is %q, was %q", i, got, want)
			}
		}
	})
}

// A board of twenty-four rows, as a program makes one.
func benchBoard(tb testing.TB) *Board {
	b := &Board{Width: 40}
	for i := range 24 {
		r := Row{Segments: []Segment{{Text: "22:50 Thessaloniki  "}, {Text: "A3 903", Target: "flight/a3903"}, {Text: "  Gate closed", FG: Color(i % 8)}}}
		if err := b.Add(r); err != nil {
			tb.Fatal(err)
		}
	}
	return b
}

func BenchmarkAppend(b *testing.B) {
	board, buf := benchBoard(b), []byte(nil)
	b.ReportAllocs()
	for b.Loop() {
		buf, _ = board.Append(buf[:0])
	}
}

func BenchmarkRead(b *testing.B) {
	in, _ := benchBoard(b).Append(nil)
	var r Reader
	b.ReportAllocs()
	for b.Loop() {
		if err := r.Read(in); err != nil {
			b.Fatal(err)
		}
	}
}
