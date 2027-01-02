package tbl

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"repani.com/typeset/raster"
)

// put sets rows on p under one full format, and relative ones after it
// where rows are under those: a string is a format, a Row a row.
func put(p *raster.Page, lines ...any) error {
	var (
		fs Formats
		fm Format
		t  Table
	)
	for i, l := range lines {
		switch l := l.(type) {
		case string:
			f, _, err := fs.Apply(l, i+1, 1)
			if err != nil {
				return err
			}
			fm = f
		case Row:
			l.Line = i + 1
			if err := t.Add(fm, l); err != nil {
				return err
			}
		}
	}
	return Set(p, &t)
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
	var p raster.Page
	for _, table := range [][]any{
		{"w/b 22L 17R", cells("LARNACA DEPARTURES", "Sun 15 Nov 22:41"), Row{Kind: Blank}},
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
			Row{Kind: Rule},
		},
		{"*L", Row{Cells: []Cell{coloured(yellow, "Security queue about 15 min.")}}},
		{"19L *R", Row{Cells: []Cell{{Text: "Arrivals", Target: "arrivals"}, {Text: "Paphos departures", Target: "paphos"}}}},
	} {
		if err := put(&p, table...); err != nil {
			t.Fatal(err)
		}
	}
	got, err := raster.Append(nil, p.Records()...)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../raster/testdata/samples/departures.raster")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		for i := range p.Height() {
			t.Logf("%d %s |%s|", i, p.Row(i).Role, p.Row(i).Text())
		}
		t.Error("not the saved sample")
	}
}

// A program's values are text whatever they hold, and a value changed
// is an update of its row alone.
func TestSetValues(t *testing.T) {
	page := func(status string) *raster.Page {
		p := new(raster.Page)
		if err := put(p, "5L *L 12L", cells("22:50", "Paphos | crew", status), cells("23:10", "@home", ":r Gate 4")); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old, now := page("On time"), page("Cancelled")
	for i, want := range []string{
		"22:50 Paphos | crew         Cancelled   ",
		"23:10 @home                 :r Gate 4   ",
	} {
		if got := now.Row(i).Text(); got != want {
			t.Errorf("row %d: %q, want %q", i, got, want)
		}
	}
	if up := now.Since(old); len(up) != 1 || up[0].(raster.Row).Index != 0 {
		t.Errorf("update %v, want row 0 alone", up)
	}
}

// A header of one cell across the row is a heading, however the cell
// comes to span, and one of several is not; a role is on every line of
// its row, and a continued box leaves each row its own.
func TestSetRoles(t *testing.T) {
	total := cells("total")
	total.Role = Total
	h, l, n := raster.Heading, raster.Header, raster.None
	for _, c := range []struct {
		name  string
		lines []any
		want  []raster.Role
	}{
		{"headings", []any{"*L 8R", header("NICOSIA"), header("NAME", "PHONE"), header("NAME", ""), "L S", header("PAPHOS")}, []raster.Role{h, l, l, h}},
		{"wrapped", []any{"10L", header("storms blow inland"), total}, []raster.Role{h, h, h, raster.Total}},
		{"wrapped header", []any{"6L *L", header("Isolated", "storms")}, []raster.Role{l, l}},
		{"continued", []any{"6L *L 8R", header("Athens", "Gate closed and boarding complete", "22:50"), "L ^ R", cells("Pafos", "23:05")}, []raster.Role{l, n}},
	} {
		var p raster.Page
		if err := put(&p, c.lines...); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if p.Height() != len(c.want) {
			t.Errorf("%s: height %d, want %d", c.name, p.Height(), len(c.want))
			continue
		}
		for i, want := range c.want {
			if got := p.Row(i).Role; got != want {
				t.Errorf("%s: row %d %q: role %v, want %v", c.name, i, p.Row(i).Text(), got, want)
			}
		}
	}
}

// A page's words break only where they are marked, unless the table
// has a hyphenator.
func TestSetUnhyphenated(t *testing.T) {
	var p raster.Page
	if err := put(&p, "28L", cells("Santa Costanza, Via Nomentana: concerto")); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(p.Row(0).Text()); got != "Santa Costanza, Via" {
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
		{"a note", []any{"5L 5L", cells("a", "b"), note}, ErrPage, 3},
		{"256 rows", full(256), ErrPage, 257},
		{"too wide", []any{"30L 30L", cells("a", "b")}, ErrFit, 1},
		{"too many cells", []any{"5L 5L", cells("a", "b", "c")}, ErrCells, 2},
	} {
		var (
			p raster.Page
			e *Error
		)
		if err := put(&p, c.lines...); !errors.As(err, &e) || !errors.Is(err, c.kind) || e.Line != c.line {
			t.Errorf("%s: %v, want %v at line %d", c.name, err, c.kind, c.line)
		}
	}
	var p raster.Page
	if err := put(&p, "5L", cells("東京")); err == nil {
		t.Error("a wide code point was set")
	}
	if err := put(&p, full(255)...); err != nil || p.Height() != 255 {
		t.Errorf("255 rows: %v, height %d", err, p.Height())
	}
}
