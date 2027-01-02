package tbl

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"repani.com/typeset/wrap/hyphen"
)

// build applies each line of src -- ".fmt SPEC" lines, starting a new
// table at each full format, and row lines -- and lays the tables out
// on measure.
func build(t *testing.T, src string, measure int) []LaidRow {
	t.Helper()
	var (
		fs  Formats
		fm  Format
		tb  *Table
		out []LaidRow
	)
	flush := func() {
		if tb != nil {
			_, laid, err := tb.Layout(measure)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, laid...)
		}
	}
	for n, line := range strings.Split(strings.TrimPrefix(src, "\n"), "\n") {
		if spec, ok := strings.CutPrefix(line, ".fmt"); ok {
			f, full, err := fs.Apply(spec, 1, 5)
			if err != nil {
				t.Fatalf("line %d: %v", n+1, err)
			}
			if full {
				flush()
				tb = &Table{Hyphenator: hyphen.Default}
			}
			fm = f
			continue
		}
		r, err := ParseRow(line, 1, 1)
		if err != nil {
			t.Fatalf("line %d: %v", n+1, err)
		}
		if err := tb.Add(fm, r); err != nil {
			t.Fatalf("line %d: %v", n+1, err)
		}
	}
	flush()
	return out
}

// text draws the laid rows as plain lines: boxes at their columns,
// gaps blank, a rule as dashes, trailing spaces kept to the measure.
func text(rows []LaidRow, measure int) string {
	var b strings.Builder
	for _, r := range rows {
		switch {
		case r.Role == Rule:
			b.WriteString(strings.Repeat("-", measure) + "|\n")
		case len(r.Lines) == 0:
			b.WriteString(strings.Repeat(" ", measure) + "|\n")
		}
		for _, line := range r.Lines {
			cells := []rune(strings.Repeat(" ", measure))
			for _, p := range line {
				copy(cells[p.Start:p.End], []rune(p.Text))
			}
			b.WriteString(string(cells) + "|\n")
		}
	}
	return b.String()
}

func check(t *testing.T, rows []LaidRow, measure int, want string) {
	t.Helper()
	if got := text(rows, measure); got != strings.TrimPrefix(want, "\n") {
		t.Errorf("laid out\n%s\nwant\n%s", got, strings.TrimPrefix(want, "\n"))
	}
}

func TestLayoutDepartures(t *testing.T) {
	rows := build(t, `
.fmt w/b 31L 8R
REPANI LIVE | 22:41
.fmt 5L 13L 7L *L
.fmt c
^TIME | DESTINATION | FLIGHT | STATUS
.fmt
22:50 | Athens | A3 903 | :r Gate closed
.fmt L L S Lg
23:40 | Paphos (crew change) | Boarding
.fmt
---

01:05 | Rhodes | A3 912 | On time`, 40)
	check(t, rows, 40, `
REPANI LIVE                        22:41|
TIME  DESTINATION   FLIGHT  STATUS      |
22:50 Athens        A3 903  Gate closed |
23:40 Paphos (crew change)  Boarding    |
----------------------------------------|
                                        |
01:05 Rhodes        A3 912  On time     |
`)
	if r := rows[0]; r.FG != White || r.BG != Blue || r.Lines[0][0].BG != Blue {
		t.Errorf("title bar colours %+v", r)
	}
	if r := rows[1]; r.Role != Header || r.FG != Cyan || r.Lines[0][3].FG != Cyan {
		t.Errorf("header %+v", r)
	}
	if p := rows[2].Lines[0][3]; p.FG != Red || rows[2].FG != Default {
		t.Errorf("status cell %+v, row %v", p, rows[2].FG)
	}
	// S joins columns 1 and 2 (6..19, 20..27): one box 6 to 27, the
	// gap inside.
	if p := rows[3].Lines[0][1]; p.Start != 6 || p.End != 27 || rows[3].Lines[0][2].FG != Green {
		t.Errorf("joined box %+v, last %+v", p, rows[3].Lines[0][2])
	}
}

func TestLayoutShortRowAndLinks(t *testing.T) {
	rows := build(t, `
.fmt *L 8R
ΓΕΩΡΓΙΟΥ ΑΝΔΡΕΑΣ | @tel:+35725101189 25101189
.fmt /b
Makariou & Kosti Palama 187
.fmt
a |`, 40)
	check(t, rows, 40, `
ΓΕΩΡΓΙΟΥ ΑΝΔΡΕΑΣ                25101189|
Makariou & Kosti Palama 187             |
a                                       |
`)
	if p := rows[0].Lines[0][1]; p.Target != "tel:+35725101189" || p.Start != 32 || p.End != 40 {
		t.Errorf("phone box %+v", p)
	}
	// The short row's one cell spans both columns, on blue.
	if p := rows[1].Lines[0][0]; p.Start != 0 || p.End != 40 || p.BG != Blue {
		t.Errorf("address box %+v", p)
	}
	if n := len(rows[2].Lines[0]); n != 2 {
		t.Errorf("a | has %d boxes, want 2: the empty cell keeps its column", n)
	}
}

func TestLayoutWrapAndClip(t *testing.T) {
	rows := build(t, `
.fmt 6L 6L! *R
Isolated thunderstorms | clipped text | ok
.fmt C C! C
mid | x | y`, 20)
	check(t, rows, 20, `
Iso-   clippe     ok|
lated               |
thun-               |
der-                |
storms              |
 mid     x      y   |
`)
	// Every line carries every box, its colours and link included.
	if n := len(rows[0].Lines[4]); n != 3 {
		t.Errorf("last line has %d boxes, want 3", n)
	}
}

func TestLayoutNumberTooWide(t *testing.T) {
	// A cell with a digit in it that is wider than its N box is an
	// error, never a shorter number, whatever stands beside the digits.
	var fs Formats
	fm, _, _ := fs.Apply("5N", 1, 1)
	for _, s := range []string{"1234567", "(12.5)", "£123.45", "CHF 12", "–123.4"} {
		var tb Table
		r, _ := ParseRow(s, 1, 1)
		tb.Add(fm, r)
		if _, _, err := tb.Layout(5); !errors.Is(err, ErrNumber) {
			t.Errorf("%q in 5N: %v", s, err)
		}
	}
	// Words wrap, set right, and so does a header's label, digits and
	// all: nothing is cut.
	check(t, build(t, `
.fmt 6L 10N
^Item | Price for 2026
Flare | on request only
Rope | £1,250.5`, 17), 17, `
Item    Price for|
             2026|
Flare  on request|
             only|
Rope     £1,250.5|
`)
	var tb Table
	// The error gives the line and column of its cell.
	r, _ := ParseRow("  1234567", 7, 3)
	tb.Add(fm, r)
	var e *Error
	if _, _, err := tb.Layout(5); !errors.As(err, &e) || e.Line != 7 || e.Col != 5 {
		t.Errorf("position of the error: %v", err)
	}
	// A format that does not fit gives the line and column of its spec.
	var fs2 Formats
	wide, _, _ := fs2.Apply("30L 30L", 4, 6)
	var tw Table
	tw.Add(wide, Row{})
	if _, _, err := tw.Layout(40); !errors.As(err, &e) || !errors.Is(err, ErrFit) || e.Line != 4 || e.Col != 6 {
		t.Errorf("position of the fit error: %v", err)
	}
}

func TestLayoutDecimalComma(t *testing.T) {
	// The numbers of a column decide its point together: a comma when
	// one of them can only be read so and none only with a full stop.
	rows := build(t, `
.fmt 7L 11N
^Είδος | Ποσό
Σχοινί | 1.500,00
Άγκυρα | 14,5
Βαφή | 100
= Σύνολο | (1.614,50)`, 19)
	check(t, rows, 19, `
Είδος      Ποσό    |
Σχοινί    1.500,00 |
Άγκυρα       14,5  |
Βαφή        100    |
Σύνολο   (1.614,50)|
`)
	for _, c := range []struct {
		cells []string
		comma bool
	}{
		{[]string{"14,5", "1.500"}, true},
		{[]string{"1.234,50"}, true},
		{[]string{"-3,25%", "€7"}, true},
		{[]string{"1,500", "2,250"}, false}, // thousands, as ever
		{[]string{"1.500", "2.250"}, false},
		{[]string{"1,234.50", "1,500"}, false},
		{[]string{"14,5", "12.5"}, false}, // both marks: the full stop
	} {
		var fs Formats
		fm, _, _ := fs.Apply("12N", 1, 1)
		var tb Table
		for _, s := range c.cells {
			r, _ := ParseRow(s, 1, 1)
			tb.Add(fm, r)
		}
		g, err := tb.Columns(12)
		if err != nil || g.Nums()[0].Comma != c.comma {
			t.Errorf("%q: %+v, %v; want a comma %v", c.cells, g.Nums(), err, c.comma)
		}
	}
}

func TestLayoutFitted(t *testing.T) {
	// A first format without widths takes them from the cells: every
	// column as wide as its widest, two blanks between them, a bold
	// header's label a cell wider than it reads.
	rows := strings.Split(`^Item | Net | Remark
Paper | 1,250.00 | A4
Ink and toner | (3.5) | restated
.. a note of any length weighs nothing | |
.fmt L S S
A cell over several columns weighs nothing`, "\n")
	check(t, build(t, ".fmt L N L\n"+strings.Join(rows, "\n"), 34), 34, `
Item             Net      Remark  |
Paper          1,250.00   A4      |
Ink and toner     (3.5)   restated|
a note of any                     |
length weighs                     |
nothing                           |
A cell over several columns       |
weighs nothing                    |
`)

	var tb Table
	var f Formats
	fm, full := apply(t, &f, "L N L")
	if !full {
		t.Error("a first format without widths is relative")
	}
	for i, line := range rows[:4] {
		r, err := ParseRow(line, i+1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := tb.Add(fm, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		measure int
		want    []Span
	}{
		{80, []Span{{0, 13}, {15, 24}, {26, 34}}}, // no wider than its cells
		{32, []Span{{0, 13}, {14, 23}, {24, 32}}}, // one blank before a cell wraps
		{28, []Span{{0, 7}, {9, 18}, {20, 28}}},   // a word each, the rest to the wider
		{24, []Span{{0, 5}, {6, 15}, {16, 24}}},
		{20, []Span{{0, 3}, {4, 13}, {14, 20}}}, // words break, the number does not
	} {
		g, err := tb.Columns(tc.measure)
		if err != nil || !slices.Equal(g.Spans(), tc.want) {
			t.Errorf("at %d: %v, %v, want %v", tc.measure, g, err, tc.want)
		}
	}
	if _, err := tb.Columns(12); !errors.Is(err, ErrFit) {
		t.Errorf("a number and two columns in 12: %v", err)
	}

	// A date stands whole beside a sentence that wraps.
	check(t, build(t, `
.fmt L L
^When | What
Sat 10 Jan | Wassail at dusk, with lanterns.
Sun 8 Feb | Grafting for beginners.`, 30), 30, `
When        What              |
Sat 10 Jan  Wassail at dusk,  |
            with lanterns.    |
Sun 8 Feb   Grafting for      |
            beginners.        |
`)
}

func TestBetween(t *testing.T) {
	for _, c := range []struct {
		room              int
		least, most, want []int
	}{
		{60, []int{3, 8}, []int{10, 40}, []int{10, 40}},
		{30, []int{3, 8}, []int{10, 40}, []int{10, 20}}, // the short one whole
		{20, []int{3, 8}, []int{10, 40}, []int{4, 16}},  // no longer short: each by its need
		{30, []int{4, 4, 4}, []int{6, 44, 24}, []int{6, 14, 10}},
		{10, []int{3, 8}, []int{10, 40}, nil},
	} {
		if got := between(c.least, c.most, c.room); !slices.Equal(got, c.want) {
			t.Errorf("%v to %v in %d: %v, want %v", c.least, c.most, c.room, got, c.want)
		}
	}
}

// With no hyphenator a word breaks only at a mark of its own.
func TestLayoutUnhyphenated(t *testing.T) {
	var fs Formats
	fm, _, err := fs.Apply("12L", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var tb Table
	r, _ := ParseRow("Via Nomentana, well-known", 1, 1)
	if err := tb.Add(fm, r); err != nil {
		t.Fatal(err)
	}
	_, rows, err := tb.Layout(12)
	if err != nil {
		t.Fatal(err)
	}
	check(t, rows, 12, `
Via         |
Nomentana,  |
well-known  |
`)
}

func TestLongest(t *testing.T) {
	for s, want := range map[string]int{
		"":                       0,
		"two words":              5,
		"well-known":             5, // after a hyphen of its own
		"typeset/tbl/SPEC.t now": 8, // at the seams of a path
		"unbreakable":            11,
	} {
		if got := longest(s); got != want {
			t.Errorf("longest(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestLayoutNumbers(t *testing.T) {
	rows := build(t, `
.fmt 6L 8N
^Day | Temp
Mon | 25.5
Tue | (3.25)
= Avg | 11.13`, 15)
	// The point sits one place after the widest integer part, the
	// paren slot is reserved, and the header ends at the units.
	check(t, rows, 15, `
Day    Temp    |
Mon      25.5  |
Tue      (3.25)|
Avg      11.13 |
`)
	// An N cell whose box spans has no column metrics: it aligns right.
	rows = build(t, `
.fmt 8N 4L
1.5 | x
12.25`, 13)
	check(t, rows, 13, `
     1.5 x   |
        12.25|
`)
}

func TestLayoutNarrowing(t *testing.T) {
	rows := build(t, `
.fmt g/b 20 *L 5R
narrow | 1`, 40)
	if p := rows[0].Lines[0][1]; p.End != 20 || rows[0].BG != Blue {
		t.Errorf("narrowed to %d, row bg %v", p.End, rows[0].BG)
	}
	// A narrowing wider than the measure is ignored.
	rows = build(t, `
.fmt 60 *L 5R
wide | 1`, 40)
	if p := rows[0].Lines[0][1]; p.End != 40 {
		t.Errorf("box ends at %d, want 40", p.End)
	}
}

func TestLayoutPrecedence(t *testing.T) {
	rows := build(t, `
.fmt 5Lr/y 5L/m *L
a | b | c
.fmt c/b
:d d | e | :/g f`, 20)
	l := rows[0].Lines[0]
	if l[0].FG != Red || l[0].BG != Yellow || l[1].FG != Default || l[1].BG != Magenta {
		t.Errorf("columns: %+v %+v", l[0], l[1])
	}
	l = rows[1].Lines[0]
	switch {
	case l[0].FG != Default || l[0].BG != Blue: // cell d over row c, row b over column y
		t.Errorf("cell 0 %+v", l[0])
	case l[1].FG != Cyan || l[1].BG != Blue: // row over column m
		t.Errorf("cell 1 %+v", l[1])
	case l[2].FG != Cyan || l[2].BG != Green:
		t.Errorf("cell 2 %+v", l[2])
	}
}

func TestTableErrors(t *testing.T) {
	var fs Formats
	fm, _, _ := fs.Apply("5L 5L", 1, 1)
	var tb Table
	r, _ := ParseRow("a | b | c", 1, 1)
	if err := tb.Add(fm, r); !errors.Is(err, ErrCells) || err.(*Error).Col != 9 {
		t.Errorf("three cells in two columns: %v", err)
	}
	r, _ = ParseRow(".. note", 1, 1)
	if err := tb.Add(fm, r); !errors.Is(err, ErrNote) {
		t.Errorf("note first: %v", err)
	}
	r, _ = ParseRow("", 1, 1)
	if err := tb.Add(fm, r); err != nil {
		t.Fatal(err)
	}
	r, _ = ParseRow(".. note", 1, 1)
	if err := tb.Add(fm, r); !errors.Is(err, ErrNote) {
		t.Errorf("note after a blank row only: %v", err)
	}
	other, _, _ := fs.Apply("6L 5L", 1, 1)
	if err := tb.Add(other, r); err == nil {
		t.Error("a row of another grid accepted")
	}
	if _, err := fit(fm, 10); err == nil || !errors.Is(err, ErrFit) {
		t.Errorf("5+1+5 in 10: %v", err)
	}
	if _, err := fit(fm, 11); err != nil {
		t.Errorf("5+1+5 in 11: %v", err)
	}
	if _, rows, err := new(Table).Layout(40); rows != nil || err == nil {
		t.Errorf("empty table: %v, %v", rows, err)
	}
	if _, _, err := (&Table{entries: []entry{{fm: fm, row: Row{}}}}).Layout(9); !errors.Is(err, ErrFit) {
		t.Errorf("layout in 9: %v", err)
	}
}

// A cell that a program builds is laid out as the same text in a row line
// is: a letter and its accent typed apart are one, and a run of spaces is
// one space. The program's own cells stay as they are, and are its own to
// change once the row is added.
func TestAddText(t *testing.T) {
	const cafe = "Cafe\u0301"
	for _, c := range []struct{ spec, text, want string }{
		{"6R", cafe, "  Café"},
		{"6C", cafe, " Café "},
		{"4L!", cafe, "Café"},
		{"4L", cafe, "Café"},
		{"L", cafe, "Café"},
		{"8L!", " a  b\n\tc ", "a b c   "},
		{"8L", " a  b\n\tc ", "a b c   "},
		{"8N", "1\t250", "   1 250"},
	} {
		fm, _, err := new(Formats).Apply(c.spec, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		var tb Table
		cells := []Cell{{Text: c.text}}
		if err := tb.Add(fm, Row{Cells: cells}); err != nil {
			t.Errorf("%s %q: %v", c.spec, c.text, err)
			continue
		}
		if cells[0].Text != c.text {
			t.Errorf("%s %q: Add made the program's cell %q", c.spec, c.text, cells[0].Text)
		}
		cells[0].Text = "another"
		if _, rows, err := tb.Layout(8); err != nil || len(rows[0].Lines) != 1 || rows[0].Lines[0][0].Text != c.want {
			t.Errorf("%s %q: %+v, %v, want %q", c.spec, c.text, rows, err, c.want)
		}
	}
}

// A row without cells is blank or a rule, and a rule has none.
func TestAddRoles(t *testing.T) {
	fm, _, err := new(Formats).Apply("5L", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	a := []Cell{{Text: "a"}}
	for _, c := range []struct {
		row Row
		ok  bool
	}{
		{Row{}, true}, {Row{Role: Rule}, true}, {Row{Role: Header, Cells: a}, true},
		{Row{Role: Rule, Cells: a}, false}, {Row{Role: Header}, false}, {Row{Role: Total}, false}, {Row{Role: Note}, false},
	} {
		if err := new(Table).Add(fm, c.row); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.row, err)
		}
	}
}
