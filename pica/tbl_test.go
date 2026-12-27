package pica

import (
	"errors"
	"strings"
	"testing"

	"repani.com/typeset/tbl"
)

// table parses a .fmt block of spec and rows on a page wide enough
// for any test table, failing the test on error.
func table(t *testing.T, spec string, rows ...string) *Table {
	t.Helper()
	d, err := Parse("T\n\n.fmt " + spec + "\n" + strings.Join(rows, "\n") + "\n.end\n\n.width 200\n")
	if err != nil {
		t.Fatalf("table %q: %v", spec, err)
	}
	return d.Blocks[0].Table
}

// layout lays tb out at width, failing the test on error.
func layout(t *testing.T, tb *Table, width int) *TableLayout {
	t.Helper()
	tl, err := tb.Layout(width)
	if err != nil {
		t.Fatalf("Layout(%d): %v", width, err)
	}
	return tl
}

// render is Layout joined to text.
func render(t *testing.T, tb *Table, width int) string {
	t.Helper()
	return strings.Join(layout(t, tb, width).Lines(), "\n")
}

func TestTable_Basic(t *testing.T) {
	tb := table(t, "3L 5L 4R", "^Day | Time | Temp", "Mon | 09:00 | 25", "Tue | 14:30 | 22")
	want := strings.Join([]string{
		"Day Time  Temp",
		"--- ----- ----",
		"Mon 09:00   25",
		"Tue 14:30   22",
	}, "\n")
	if got := render(t, tb, 40); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTable_AutoSpan(t *testing.T) {
	// 3 + 1 + auto + 1 + 4 = 40 -> auto = 31; the same table lays out
	// at another width.
	tb := table(t, "3L *L 4R", "^Day | Forecast | Temp", "Mon | Sunny | 25")
	for _, w := range []int{40, 28} {
		for ln := range strings.SplitSeq(render(t, tb, w), "\n") {
			if len([]rune(ln)) > w {
				t.Errorf("line exceeds %d: %q", w, ln)
			}
		}
	}
}

func TestTable_CellsWrapByDefault(t *testing.T) {
	tb := table(t, "6L *L 4R", "^Day | Conditions | Temp",
		"Sat 11 | High cloud thickening late in the day | 30", "Sun 12 | Clear | 29")
	tl := layout(t, tb, 30)
	// Row 0 wraps: several lines, the other columns blank on the
	// continuations; the short row stays one line; every line fits.
	if len(tl.Rows[0].Lines) < 2 {
		t.Fatalf("expected a wrapped row, got %q", tl.Rows[0].Lines)
	}
	if cont := tl.Rows[0].Lines[1]; !strings.HasPrefix(cont, strings.Repeat(" ", 7)) {
		t.Errorf("continuation does not blank the first column: %q", cont)
	}
	if len(tl.Rows[1].Lines) != 1 {
		t.Errorf("short row wrapped: %q", tl.Rows[1].Lines)
	}
	for _, ln := range tl.Lines() {
		if len([]rune(ln)) > 30 {
			t.Errorf("line exceeds width: %q", ln)
		}
	}
}

func TestTable_ClipModifier(t *testing.T) {
	if got := render(t, table(t, "6L! 4R", "This is far too long | 25"), 12); got != "This i   25" {
		t.Errorf("got %q", got)
	}
}

func TestTable_LongWordHardCut(t *testing.T) {
	tl := layout(t, table(t, "5L", "abcdefghij"), 5)
	if got := tl.Rows[0].Lines; len(got) != 2 || got[0] != "abcde" || got[1] != "fghij" {
		t.Errorf("hard cut wrong: %q", got)
	}
}

func TestTable_Alignment(t *testing.T) {
	// Trailing pad is trimmed.
	if got := render(t, table(t, "5L 5R 5C", "L | R | C"), 17); got != "L         R   C" {
		t.Errorf("got %q", got)
	}
}

func TestTable_NumericColumn(t *testing.T) {
	tb := table(t, "*L 10N", "^Client | Amount", "Alpha | 1,234.56", "Beta | 12.5", "Gamma | (2.00)", "Delta | n/a")
	got := render(t, tb, 20)
	want := strings.Join([]string{
		"Client    Amount",
		"--------- ----------",
		"Alpha      1,234.56",
		"Beta          12.5",
		"Gamma         (2.00)",
		"Delta        n/a",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestTable_Numbers(t *testing.T) {
	// A writer that sets numbers itself gets each single N box's
	// number split at the point and the column its point occupies --
	// the cell every formatted line puts it in -- and nothing for a
	// cell that is not a number or a box that spans.
	tb := table(t, "*L 10N", "^Client | Amount", "Alpha | 1,234.56", "Gamma | (2.00)", "Delta | n/a", "a cell across both")
	tl := layout(t, tb, 20)
	for i, want := range []NumCell{
		{Box: Span{Start: 10, End: 20}, Sep: 16, Int: "1,234", Tail: ".56"},
		{Box: Span{Start: 10, End: 20}, Sep: 16, Int: "(2", Tail: ".00)"},
	} {
		r := tl.Rows[i]
		if len(r.Nums) != 1 || r.Nums[0] != want {
			t.Errorf("row %d: %+v, want %+v", i, r.Nums, want)
		}
		if at := strings.LastIndex(r.Lines[0], "."); at != want.Sep {
			t.Errorf("row %d: point at %d in %q, Sep %d", i, at, r.Lines[0], want.Sep)
		}
	}
	if n := tl.Rows[2].Nums; n != nil {
		t.Errorf("n/a: %+v", n)
	}
	// "a cell across both" spans the N column: not a number, and its
	// text stays in the line, whatever a writer does with numbers.
	if n := tl.Rows[3].Nums; n != nil {
		t.Errorf("spanning cell: %+v", n)
	}
	tl = layout(t, table(t, "6L 6N", "Q1 | 10.5", "See 2024"), 13)
	if n := tl.Rows[1].Nums; n != nil {
		t.Errorf("a short row's digits read as a number: %+v", n)
	}
}

func TestTable_NumericColumnIntegers(t *testing.T) {
	// No fractions, no parens: N degrades to plain right-align.
	if got := render(t, table(t, "3L 5N", "a | 100", "b | 7"), 9); got != "a     100\nb       7" {
		t.Errorf("got %q", got)
	}
}

func TestTable_NumericHeaderLongerFraction(t *testing.T) {
	// A header that reads as a number with a longer fraction than any
	// data row right-aligns flush rather than panicking on a negative
	// pad.
	if got := render(t, table(t, "6N", "^1.50", "2", "(3)"), 6); got != "  1.50\n------\n    2\n   (3)" {
		t.Errorf("got %q", got)
	}
}

func TestTable_NoteRows(t *testing.T) {
	tb := table(t, "6L 5N", "^Client | Amt", ".. | eur", "Alpha | 12.50", ".. prime broker |", "Beta | 3.00")
	tl := layout(t, tb, 12)
	// Half-grid notes: widths and the column gap double, cells
	// left-align in their boxes.
	if got := tl.Header.Notes; !equalLines(got, []string{"              eur"}) {
		t.Errorf("header notes %q", got)
	}
	if got := tl.Rows[0].Notes; !equalLines(got, []string{"prime broker"}) {
		t.Errorf("row notes %q", got)
	}
	if tl.Rows[1].Notes != nil {
		t.Errorf("row 1 notes %q, want none", tl.Rows[1].Notes)
	}
	// Plain text: notes render as ordinary full-size rows in order.
	want := strings.Join([]string{
		"Client Amt",
		"       eur",
		"------ -----",
		"Alpha  12.50",
		"prime",
		"broker",
		"Beta    3.00",
	}, "\n")
	if got := strings.Join(tl.Lines(), "\n"); got != want {
		t.Errorf("Lines():\n%s\nwant:\n%s", got, want)
	}
}

func equalLines(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestTable_TotalRows(t *testing.T) {
	tb := table(t, "6L 8N", "^Client | Amt", "Alpha | 100.00", "Beta | 25.50", "= Total | 125.50")
	want := strings.Join([]string{
		"Client   Amt",
		"------ --------",
		"Alpha    100.00",
		"Beta      25.50",
		"------ --------",
		"Total    125.50",
	}, "\n")
	if got := render(t, tb, 15); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	tl := layout(t, tb, 15)
	if tl.Rows[0].Total || tl.Rows[1].Total || !tl.Rows[2].Total {
		t.Errorf("totals %v %v %v", tl.Rows[0].Total, tl.Rows[1].Total, tl.Rows[2].Total)
	}
}

func TestTable_ProseColumn(t *testing.T) {
	tb := table(t, "4L *P", "^key | meaning", "em | the point size squared, the unit of measure", "box | a rectangle")

	// Mono path: P lays out exactly as L, nothing measured.
	tlm := layout(t, tb, 20)
	if tlm.Rows[0].Prose != nil {
		t.Error("mono Layout must not measure prose cells")
	}
	if !strings.Contains(tlm.Rows[0].Lines[0], "the point size") {
		t.Errorf("mono P cell not laid out as L: %q", tlm.Rows[0].Lines)
	}

	// Measured path: the formatted rows reserve the cell blank at the
	// measured height.
	tl, err := tb.LayoutMeasured(20, Mono, nil, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	pc := tl.Rows[0].Prose[0]
	if pc.Box != (Span{Start: 5, End: 20}) || pc.Align != 'P' || len(pc.Lines) == 0 {
		t.Fatalf("prose cell %+v", pc)
	}
	if got := len(tl.Rows[0].Lines); got != len(pc.Lines) {
		t.Errorf("row height %d, measured lines %d", got, len(pc.Lines))
	}
	for _, physical := range tl.Rows[0].Lines {
		if strings.Contains(physical, "point") {
			t.Errorf("measured P cell not blanked: %q", physical)
		}
	}
	if !strings.HasPrefix(tl.Rows[0].Lines[0], "em") {
		t.Errorf("mono cell missing: %q", tl.Rows[0].Lines[0])
	}
}

func TestTable_ClippedProseIsOneLine(t *testing.T) {
	// "!" holds for a measured P cell as for a mono one: one line.
	tl, err := table(t, "3L 8P!", "a | one two three four five").LayoutMeasured(12, Mono, nil, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Rows[0].Lines) != 1 || len(tl.Rows[0].Prose[0].Lines) != 1 {
		t.Errorf("rows %q, measured lines %d", tl.Rows[0].Lines, len(tl.Rows[0].Prose[0].Lines))
	}
}

func TestTable_MeasuredNotes(t *testing.T) {
	// Each cell of a note row measured in its box at the note's own size
	// -- here one unit and a half a rune -- under its row, aligned as its
	// column is; empty cells are none.
	tl, err := table(t, "10P 8N", "Alpha | 1.5", ".. | restated twice", ".. seen by the auditor |").LayoutMeasured(19, Mono, nil, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	r := tl.Rows[0]
	if len(r.Notes) != 0 || len(r.NoteCells) != 2 || len(r.NoteCells[0]) != 1 || len(r.NoteCells[1]) != 1 {
		t.Fatalf("notes %q, cells %+v", r.Notes, r.NoteCells)
	}
	if c := r.NoteCells[0][0]; c.Align != 'N' || c.Box != (Span{Start: 11, End: 19}) || len(c.Lines) != 1 {
		t.Errorf("right note %+v", c)
	}
	if c := r.NoteCells[1][0]; c.Align != 'P' || c.Box != (Span{Start: 0, End: 10}) || len(c.Lines) != 1 {
		t.Errorf("left note %+v", c)
	}
}

func TestTable_LayoutMeasuredHeader(t *testing.T) {
	tb := table(t, "6L 5N", "^Client name | Amt", "Alpha | 12.50")
	plain := layout(t, tb, 12)
	for _, tc := range []struct {
		name       string
		mHead      Measurer
		wantHeight int // header lines
	}{
		{"nil header measurer", nil, 0},
		{"mono header measurer", Mono, 2},
		{"wide header measurer at ten units per rune", wideMeasurer{}, 2},
	} {
		runeUnits := 1
		if tc.mHead != nil {
			runeUnits = tc.mHead.Width("x")
		}
		tl, err := tb.LayoutMeasured(12, Mono, tc.mHead, runeUnits, runeUnits)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.mHead == nil {
			if tl.Header.Prose != nil || !equalLines(tl.Header.Lines, plain.Header.Lines) {
				t.Errorf("%s: header %+v, want Layout's", tc.name, tl.Header)
			}
			continue
		}
		h := tl.Header
		if len(h.Prose) != 2 || len(h.Lines) != tc.wantHeight || len(h.Prose[0].Lines) != tc.wantHeight {
			t.Errorf("%s: header %d lines, %d cells, first %d lines", tc.name, len(h.Lines), len(h.Prose), len(h.Prose[0].Lines))
		}
		for _, ln := range h.Lines {
			if strings.TrimSpace(ln) != "" {
				t.Errorf("%s: measured header not blanked: %q", tc.name, ln)
			}
		}
		// Everything else is exactly Layout.
		if !equalLines(tl.Rows[0].Lines, plain.Rows[0].Lines) {
			t.Errorf("%s: rows differ from Layout", tc.name)
		}
	}
}

func TestTable_InvalidSpec(t *testing.T) {
	for _, spec := range []string{"", "3X", "abc", "3L *L *R", "4L/q"} {
		if _, _, err := new(tbl.Formats).Apply(spec, 1, 1); err == nil {
			t.Errorf("spec %q accepted", spec)
		}
	}
	// Fit errors surface at layout time.
	if _, err := table(t, "50L 50L", "a | b").Layout(40); !errors.Is(err, tbl.ErrFit) {
		t.Errorf("50L 50L in 40: %v", err)
	}
}

func TestTable_RuneAware(t *testing.T) {
	// "λεμεσός" is 7 runes.
	if got := render(t, table(t, "7L", "λεμεσός"), 7); got != "λεμεσός" {
		t.Errorf("got %q", got)
	}
	if got := render(t, table(t, "4L!", "λεμεσός"), 4); got != "λεμε" {
		t.Errorf("got %q", got)
	}
}

func TestTable_CellsHyphenate(t *testing.T) {
	// At 17 runes, greedy wrapping needed 3 lines (Isolated /
	// thunderstorms / inland); Knuth-Plass with hyphenation fits 2.
	lines := layout(t, table(t, "17L", "Isolated thunderstorms inland"), 17).Rows[0].Lines
	if len(lines) != 2 || !strings.Contains(lines[0], "-") {
		t.Errorf("cell set in %q, want 2 lines, hyphenated", lines)
	}
}

func TestTable_NoBreakSpace(t *testing.T) {
	got := render(t, table(t, "9L", "Open sig Page.Row body"), 9)
	if !strings.Contains(got, "Open sig") || strings.Contains(got, "Open\n") {
		t.Errorf("no-break space broke:\n%s", got)
	}
}

// A .fmt block with a relative format, a ^ continuation and a second grid:
// the cover sheet's entity box and its overview under it.
const coverBlock = `T

.fmt 10L 5L 5L *L
^Role | Entity
.fmt L L S S
Investor | Example Pension Fund
.fmt ^ L L L
RM# | N/A | 1953
.fmt 10L *L
Overview | A defined contribution scheme.
.end

.width 40
`

func TestFmtBlockGrids(t *testing.T) {
	d := mustParse(t, coverBlock)
	if len(d.Blocks) != 2 || d.Blocks[0].Kind != TableBlk || d.Blocks[1].Kind != TableBlk {
		t.Fatalf("blocks %+v, want two table grids", d.Blocks)
	}
	if d.Blocks[0].Tight || !d.Blocks[1].Tight {
		t.Errorf("tight %v %v: the second grid stacks under the first", d.Blocks[0].Tight, d.Blocks[1].Tight)
	}
	want := `T

Role       Entity
---------- ----- ----- -----------------
Investor   Example Pension Fund
           RM#   N/A   1953
Overview   A defined contribution
           scheme.
`
	if got := d.Text(); got != want {
		t.Errorf("text\n%s\nwant\n%s", got, want)
	}
	tl, err := d.Blocks[0].Table.Layout(40)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Rows) != 2 || tl.Rows[0].Cont || !tl.Rows[1].Cont {
		t.Errorf("rows %+v: the identifier row continues the label", tl.Rows)
	}
}

func TestFmtBlockHTMLRowspan(t *testing.T) {
	h := mustParse(t, coverBlock).HTML()
	for _, want := range []string{
		`<td rowspan="2">Investor</td><td colspan="3">Example Pension Fund</td>`,
		`<tr><td>RM#</td><td>N/A</td><td>1953</td></tr>`,
	} {
		if !strings.Contains(h, want) {
			t.Errorf("HTML lacks %s:\n%s", want, h)
		}
	}
}

// Colours become inline styles from the print palette: the cell's red
// ink, the column's yellow fill.
func TestFmtColourHTML(t *testing.T) {
	h := mustParse(t, "T\n\n.fmt 10L 10L/y\nLaws | :r Required\n.end\n").HTML()
	want := `<td>Laws</td><td style="color:#bf1414;background:#ffffe0">Required</td>`
	if !strings.Contains(h, want) {
		t.Errorf("HTML lacks %s:\n%s", want, h)
	}
}

// A comment beside short rows runs down them; when it needs more
// lines, the last row it covers grows.
func TestFmtContinueGrowsLastRow(t *testing.T) {
	d := mustParse(t, `T

.fmt 8L 3L *L
Laws | REQ | The act that founded the scheme and its sponsor.
.fmt L L ^
Major | REQ
.end

.width 30
`)
	want := `T

Laws     REQ The act that
Major    REQ founded the
             scheme and its
             sponsor.
`
	if got := d.Text(); got != want {
		t.Errorf("text\n%s\nwant\n%s", got, want)
	}
}

func TestFittedTable(t *testing.T) {
	// A block whose first format gives no widths takes them from its
	// cells, at whatever .width the document has; what cannot fit is
	// Parse's to refuse, with its line.
	const src = "T\n\n.fmt L N P\n^Item | Net | Remark\nInk | 1,250.00 | restated after the audit\n.fmt L S S\nover all three\n.end\n\n.width "
	for width, want := range map[string]string{
		"60": "T\n\nItem     Net     Remark\n-----  --------  ------------------------\nInk    1,250.00  restated after the audit\nover all three\n",
		"30": "T\n\nItem     Net     Remark\n-----  --------  -------------\nInk    1,250.00  restated\n                 after the\n                 audit\nover all three\n",
	} {
		if got := mustParse(t, src+width+"\n").Text(); got != want {
			t.Errorf(".width %s:\n%s\nwant\n%s", width, got, want)
		}
	}
	var e *tbl.Error
	if _, err := Parse(src + "10\n"); !errors.Is(err, tbl.ErrFit) || !errors.As(err, &e) || e.Line != 3 {
		t.Errorf(".width 10: %v", err)
	}
}

func TestFmtBlockErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      error
	}{
		{"relative first", "T\n\n.fmt\na | b\n.end\n", tbl.ErrNoFull},
		{"empty grid mid-block", "T\n\n.fmt 4L\na\n.fmt 4L 4L\n.fmt 4L\nb\n.end\n", ErrTableEmpty},
		{"empty grid at the end", "T\n\n.fmt 4L\na\n.fmt 4L 4L\n.end\n", ErrTableEmpty},
		{"caret with no row above", "T\n\n.fmt 4L 4L\n.fmt ^ L\na\n.end\n", tbl.ErrContinue},
		{"caret across grids", "T\n\n.fmt 4L 4L\na | b\n.fmt 4L 4L\n.fmt ^ L\nc\n.end\n", tbl.ErrContinue},
		{"the old word", "T\n\n.table 4L\na\n.end\n", ErrUnknownCommand},
	} {
		if _, err := Parse(tc.src); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// A header or total rule never crosses a box that runs down past it:
// the rule leaves its columns out (the review's d.t and e.t).
func TestFmtRuleSkipsRunningBox(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"T\n\n.fmt 10L 6N\n^Item | Amount\nFees and other long charges | 1.50\n.fmt ^ N\n= 10.25\n.end\n\n.width 20\n", `T

Item       Amount
---------- ------
Fees and     1.50
           ------
other long  10.25
charges
`},
		{"T\n\n.fmt 10L 6L 6L\n^Group heading long text | b | c\n.fmt ^ L L\nx | y\n.fmt L L L\np | q | r\n.end\n\n.width 24\n", `T

Group      b      c
           ------ ------
heading    x      y
long text
p          q      r
`},
	} {
		if got := mustParse(t, tc.src).Text(); got != tc.want {
			t.Errorf("text\n%s\nwant\n%s", got, tc.want)
		}
	}
}

// A note row that a box runs down through is an ordinary row for the
// half-size writers: its lines and the box's are one text, which the
// half-size grid would cut apart (the review's e2.t and b.t).
func TestFmtNoteInRunIsRow(t *testing.T) {
	for _, src := range []string{
		"T\n\n.fmt 10L 6L\n^Head | b\n.. a note under head that is long | n\n.fmt ^ L\nx\n.end\n\n.width 20\n",
		"T\n\n.fmt 8L 8L 8L\nlong text that wraps over many many lines here | b | c\n.fmt ^ L L\n.. n1 | n2\nx | y\n.end\n\n.width 30\n",
	} {
		tl, err := mustParse(t, src).Blocks[0].Table.Layout(30)
		if err != nil {
			t.Fatal(err)
		}
		notes := 0
		if tl.Header != nil {
			notes += len(tl.Header.Notes)
		}
		for _, r := range tl.Rows {
			notes += len(r.Notes)
		}
		if notes != 0 {
			t.Errorf("%q: %d half-size note lines, want the note as a row", src, notes)
		}
	}
}

// A note's cells are L and wrap whatever their columns, resolved once
// in tbl for every writer: a clip column does not clip a note (the
// review's j.t).
func TestFmtNoteIgnoresClip(t *testing.T) {
	d := mustParse(t, "T\n\n.fmt 6L! 10R\nlabel | value\n.. a long note that wraps | n\n.end\n")
	for _, c := range d.Blocks[0].Table.Cells()[1].Cells {
		if c.Clip || c.Align != 'L' {
			t.Errorf("note cell %+v: want L, unclipped", c)
		}
	}
}

// A later grid of a .fmt block is More; a table that only follows a
// paragraph line with no blank between is Tight but its own block.
func TestFmtMore(t *testing.T) {
	d := mustParse(t, "T\n\nSome para\n.fmt 5L 5L\na | b\n.fmt 5L\nc\n.end\n")
	if b := d.Blocks[1]; b.Kind != TableBlk || !b.Tight || b.More {
		t.Errorf("first grid %+v: Tight, not More", b)
	}
	if b := d.Blocks[2]; b.Kind != TableBlk || !b.More {
		t.Errorf("second grid %+v: More", b)
	}
}
