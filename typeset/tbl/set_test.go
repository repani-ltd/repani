package tbl

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"repani.com/typeset/raster"
)

// put sets rows on b under one full format, and relative ones after it
// where rows are under those: a string is a format, a Row a row, and a
// raster.Role what they are on the board, if not text.
func put(b *raster.Board, lines ...any) error {
	var (
		role raster.Role
		fs   Formats
		fm   Format
		t    Table
	)
	for i, l := range lines {
		switch l := l.(type) {
		case string:
			f, _, err := fs.Apply(l, i+1, 1)
			if err != nil {
				return err
			}
			fm = f
		case raster.Role:
			role = l
		case Row:
			l.Line = i + 1
			if err := t.Add(fm, l); err != nil {
				return err
			}
		}
	}
	return Set(b, role, &t)
}

func cells(texts ...string) Row {
	r := Row{}
	for _, s := range texts {
		r.Cells = append(r.Cells, Cell{Text: s})
	}
	return r
}

func header(texts ...string) Row {
	r := cells(texts...)
	r.Role = Header
	return r
}

func coloured(c raster.Color, s string) Cell {
	return Cell{Text: s, Code: Code{FG: c, HasFG: true}}
}

// The departures sample, built as a program builds a page, is raster's
// saved one to the byte: title bar, blank and rule rows, a header in a
// relative format's colour, statuses in their own, links.
func TestSetDepartures(t *testing.T) {
	status := func(time, to, flight string, s Cell) Row {
		r := cells(time, to, flight)
		r.Cells = append(r.Cells, s)
		return r
	}
	plain := func(s string) Cell { return Cell{Text: s} }
	red, green, yellow := raster.Red, raster.Green, raster.Yellow
	b := raster.Board{Width: 40, Language: raster.English}
	for _, table := range [][]any{
		{raster.Title, "w/b 22L 17R", cells("LARNACA DEPARTURES", "Sun 15 Nov 22:41"), Row{}},
		{
			"5L 14L 7L *L", "c", header("TIME", "DESTINATION", "FLIGHT", "STATUS"), "",
			status("22:50", "Athens", "A3 903", coloured(red, "Gate closed")),
			status("22:55", "Tel Aviv", "CY 712", coloured(green, "Boarding 9")),
			status("23:10", "London Gatwick", "U2 8266", coloured(yellow, "Exp 23:40")),
			status("23:25", "Dubai", "EK 110", coloured(green, "Boarding 4")),
			status("23:40", "Beirut", "ME 264", plain("Gate 14")),
			status("23:55", "Frankfurt", "LH 1309", plain("Gate 6")),
			status("00:10", "Kraków", "FR 2915", plain("Check-in 7")),
			status("00:30", "Doha", "QR 248", plain("Check-in 11")),
			status("00:45", "Bucharest", "W4 3612", coloured(red, "Cancelled")),
			status("01:05", "Manchester", "LS 1772", plain("Check-in 3")),
			status("06:00", "Heraklion", "A3 7101", plain("Opens 04:00")),
			status("06:15", "Thessaloniki", "CY 302", plain("Opens 04:15")),
			Row{Role: Rule},
		},
		{"*L", Row{Cells: []Cell{coloured(yellow, "Security queue about 15 min.")}}},
		{raster.Footer, "19L *R", Row{Cells: []Cell{{Text: "Arrivals", Target: "arrivals"}, {Text: "Paphos departures", Target: "paphos"}}}},
	} {
		if err := put(&b, table...); err != nil {
			t.Fatal(err)
		}
	}
	got, err := b.Append(nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../raster/testdata/samples/departures.raster")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Logf("\n%s", b.ANSI())
		t.Error("not the saved sample")
	}
}

// A program's values are text whatever they hold, and a value changed
// is an update of its row alone.
func TestSetValues(t *testing.T) {
	board := func(status string) *raster.Board {
		b := &raster.Board{Width: 40}
		if err := put(b, "5L *L 12L", cells("22:50", "Paphos | crew", status), cells("23:10", "@home", ":r Gate 4")); err != nil {
			t.Fatal(err)
		}
		return b
	}
	old, now := board("On time"), board("Cancelled")
	for i, want := range []string{
		"22:50 Paphos | crew         Cancelled   ",
		"23:10 @home                 :r Gate 4   ",
	} {
		if got := now.Line(i); got != want {
			t.Errorf("row %d: %q, want %q", i, got, want)
		}
	}
	whole, _ := now.Append(nil)
	up, err := now.AppendUpdate(nil, old)
	if first := whole[11 : 11+len(up)]; err != nil || len(up) == 0 || !bytes.Equal(up, first) || whole[11+len(up)] != 2 {
		t.Errorf("update % x, %v, want row 1 alone", up, err)
	}
}

// A header of one cell across the row is a heading, however the cell
// comes to span, and one of several is not; a role is on every line of
// its row, and a continued box leaves each row its own.
func TestSetRoles(t *testing.T) {
	total := cells("total")
	total.Role = Total
	h, l, n, f := raster.Heading, raster.Labels, raster.Text, raster.Footer
	for _, c := range []struct {
		name  string
		lines []any
		want  []raster.Role
	}{
		{"headings", []any{"*L 8R", header("NICOSIA"), header("NAME", "PHONE"), header("NAME", ""), "L S", header("PAPHOS")}, []raster.Role{h, l, l, h}},
		{"wrapped", []any{"10L", header("storms blow inland"), total}, []raster.Role{h, h, h, n}},
		{"wrapped header", []any{"6L *L", header("Isolated", "storms")}, []raster.Role{l, l}},
		{"a footer", []any{raster.Footer, "*L 8R", header("A", "B"), cells("a", "b"), Row{}, Row{Role: Rule}, cells("c")}, []raster.Role{l, f, n, raster.Rule, f}},
		{"continued", []any{"6L *L 8R", header("Athens", "Gate closed and boarding complete", "22:50"), "L ^ R", cells("Pafos", "23:05")}, []raster.Role{l, n}},
	} {
		b := raster.Board{Width: 40}
		if err := put(&b, c.lines...); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(b.Rows) != len(c.want) {
			t.Errorf("%s: height %d, want %d", c.name, len(b.Rows), len(c.want))
			continue
		}
		for i, want := range c.want {
			if got := b.Rows[i].Role; got != want {
				t.Errorf("%s: row %d %q: role %v, want %v", c.name, i, b.Line(i), got, want)
			}
		}
	}
}

// A board's words break only where they are marked, unless the table
// has a hyphenator.
func TestSetUnhyphenated(t *testing.T) {
	b := raster.Board{Width: 40}
	if err := put(&b, "28L", cells("Santa Costanza, Via Nomentana: concerto")); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(b.Line(0)); got != "Santa Costanza, Via" {
		t.Errorf("row 0 %q", got)
	}
}

func TestSetRefuses(t *testing.T) {
	note := cells("a note")
	note.Role = Note
	full := func(n int) []any {
		lines := []any{"5L"}
		for range n {
			lines = append(lines, cells("a"))
		}
		return lines
	}
	for _, c := range []struct {
		name  string
		lines []any
		kind  error
		line  int
	}{
		{"a note", []any{"5L 5L", cells("a", "b"), note}, ErrBoard, 3},
		{"256 rows", full(256), ErrBoard, 257},
		{"too wide", []any{"30L 30L", cells("a", "b")}, ErrFit, 1},
		{"too many cells", []any{"5L 5L", cells("a", "b", "c")}, ErrCells, 2},
		{"a wide character", []any{"5L", cells("東京")}, ErrText, 2},
		{"a character not in raster's list", []any{"5L", cells("Vi\u1ec7t")}, ErrBoard, 2},
	} {
		var e *Error
		b := raster.Board{Width: 40, Rows: make([]raster.Row, 1, 9)}
		if c.line > 9 {
			b.Rows = nil
		}
		had := len(b.Rows)
		if err := put(&b, c.lines...); !errors.As(err, &e) || !errors.Is(err, c.kind) || e.Line != c.line {
			t.Errorf("%s: %v, want %v at line %d", c.name, err, c.kind, c.line)
		}
		if len(b.Rows) != had {
			t.Errorf("%s: %d rows left on a board of %d", c.name, len(b.Rows), had)
		}
	}
	b := raster.Board{Width: 40}
	if err := put(&b, full(255)...); err != nil || len(b.Rows) != 255 {
		t.Errorf("255 rows: %v, height %d", err, len(b.Rows))
	}
}

// A table is laid on the width its board has.
func TestSetWidth(t *testing.T) {
	for width, want := range map[uint8]string{20: "Athens         22:50", 24: "Athens             22:50"} {
		b := raster.Board{Width: width}
		if err := put(&b, "*L 5R", cells("Athens", "22:50")); err != nil || b.Line(0) != want {
			t.Errorf("width %d: %q, %v, want %q", width, b.Line(0), err, want)
		}
	}
}

// Bold is a cell's own; a no-break space holds its words together and is
// a space on the board, and a letter typed with its accent apart is one.
func TestSetText(t *testing.T) {
	b := raster.Board{Width: 12}
	if err := put(&b, "*L", Row{Cells: []Cell{{Text: "Gate\u00a04 Cafe\u0301", Bold: true}}}); err != nil {
		t.Fatal(err)
	}
	want := []raster.Segment{{Text: "Gate 4 Café", Bold: true}}
	if got := b.Rows[0].Segments; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}
