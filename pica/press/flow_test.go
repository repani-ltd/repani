package press

import (
	"fmt"
	"strings"
	"testing"
)

// mkSegs builds n single-line segments labeled prefix1..prefixN.
func mkSegs(prefix string, n int) []seg {
	out := make([]seg, n)
	for i := range out {
		out[i] = seg{lines: []sline{{text: fmt.Sprintf("%s%d", prefix, i+1)}}}
	}
	return out
}

func fixedCap(n int) func(int) int { return func(int) int { return n } }

// checkCols verifies no column exceeds its capacity (measured in
// half-line units) and returns the flattened non-blank texts.
func checkCols(t *testing.T, cols [][]sline, capacity func(int) int) []string {
	t.Helper()
	var flat []string
	for i, col := range cols {
		units := 0
		for _, ln := range col {
			units += roleUnits(ln.role)
		}
		if units > 2*capacity(i) {
			t.Fatalf("column %d holds %d half-line units, capacity %d lines", i, units, capacity(i))
		}
		for _, ln := range col {
			if strings.TrimSpace(ln.text) != "" {
				flat = append(flat, ln.text)
			}
		}
	}
	return flat
}

func TestFlow_OrphanNeverSingleSegAtBottom(t *testing.T) {
	blocks := []fblock{
		{segs: mkSegs("fill", 2)},
		{segs: mkSegs("para", 6)},
	}
	cols := flow(blocks, fixedCap(4))
	checkCols(t, cols, fixedCap(4))
	if len(cols[0]) != 2 {
		t.Fatalf("column 0 = %v, want just the filler", cols[0])
	}
	if len(cols[1]) != 4 || cols[1][0].text != "para1" {
		t.Fatalf("column 1 wrong: %v", cols[1])
	}
	if len(cols[2]) != 2 || cols[2][0].text != "para5" {
		t.Fatalf("column 2 wrong: %v", cols[2])
	}
}

func TestFlow_WidowNeverSingleSegAtTop(t *testing.T) {
	blocks := []fblock{{segs: mkSegs("p", 5)}}
	cols := flow(blocks, fixedCap(4))
	checkCols(t, cols, fixedCap(4))
	if len(cols) != 2 || len(cols[0]) != 3 || len(cols[1]) != 2 {
		t.Fatalf("split %d cols, want 3/2 lines", len(cols))
	}
}

func TestFlow_AtomicNeverSplits(t *testing.T) {
	blocks := []fblock{
		{segs: mkSegs("a", 3)},
		{segs: []seg{{lines: toSlines([]string{"pre1", "pre2", "pre3"})}}, atomic: true},
	}
	cols := flow(blocks, fixedCap(5))
	checkCols(t, cols, fixedCap(5))
	if len(cols) != 2 || len(cols[1]) != 3 {
		t.Fatalf("cols = %v", cols)
	}
}

func TestFlow_HeadingKeepsWithNext(t *testing.T) {
	blocks := []fblock{
		{segs: mkSegs("fill", 4)},
		{segs: []seg{{lines: []sline{{text: "Heading", style: styleBold}}}}, keepNext: true, atomic: true},
		{segs: mkSegs("body", 4)},
	}
	cols := flow(blocks, fixedCap(6))
	checkCols(t, cols, fixedCap(6))
	if len(cols[0]) != 4 {
		t.Fatalf("column 0 = %v, want only filler", cols[0])
	}
	if cols[1][0].text != "Heading" || cols[1][2].text != "body1" {
		t.Fatalf("column 1 = %v, want heading atop its body", cols[1])
	}
}

func TestFlow_TableSplitRepeatsHeader(t *testing.T) {
	table := fblock{
		segs:   append([]seg{{lines: toSlines([]string{"Hour  Level", "----  -----"})}}, mkSegs("row", 10)...),
		repeat: 1,
	}
	cols := flow([]fblock{table}, fixedCap(6))
	checkCols(t, cols, fixedCap(6))
	if len(cols) < 2 {
		t.Fatalf("expected a split, got %d column(s)", len(cols))
	}
	var rows []string
	for i, col := range cols {
		if col[0].text != "Hour  Level" || col[1].text != "----  -----" {
			t.Fatalf("column %d does not start with the header: %v", i, col)
		}
		if len(col)-2 < minKeep {
			t.Fatalf("column %d has %d data rows", i, len(col)-2)
		}
		for _, ln := range col[2:] {
			rows = append(rows, ln.text)
		}
	}
	for i, r := range rows {
		if want := fmt.Sprintf("row%d", i+1); r != want {
			t.Fatalf("data row %d = %q, want %q", i, r, want)
		}
	}
	if len(rows) != 10 {
		t.Fatalf("data rows = %d, want 10", len(rows))
	}
}

func TestFlow_HeadingChainKeeps(t *testing.T) {
	// A section heading directly over a subsection heading must
	// bind through it to the subsection's first content: the keep
	// walks the chain, so neither heading strands at a column foot.
	filler := fblock{segs: mkSegs("fill", 5)}
	h1 := fblock{segs: []seg{{lines: []sline{{text: "h1", style: styleBold}}}}, keepNext: true, atomic: true}
	h2 := fblock{segs: []seg{{lines: []sline{{text: "h2", style: styleBold}}}}, keepNext: true, atomic: true}
	para := fblock{segs: mkSegs("para", 4)}

	// Capacity 10 lines: h1 alone plus h2's opening would fit after
	// the filler (the one-level keep), but the chain through h2 to
	// para's first minKeep lines does not — both headings must move.
	cols := flow([]fblock{filler, h1, h2, para}, fixedCap(10))
	checkCols(t, cols, fixedCap(10))
	if len(cols) < 2 {
		t.Fatalf("expected a column break, got %d column(s)", len(cols))
	}
	for _, ln := range cols[0] {
		if ln.text == "h1" || ln.text == "h2" {
			t.Fatalf("heading %q stranded in column 0: %v", ln.text, cols[0])
		}
	}
	if cols[1][0].text != "h1" || cols[1][2].text != "h2" {
		t.Fatalf("column 1 does not open with the heading chain: %v", cols[1])
	}
}

func TestFlow_HeadingNeedsWhatFollows(t *testing.T) {
	// Room for the heading and two lines of a paragraph of three, which
	// will not split there: the heading goes with it.
	h := fblock{segs: []seg{{lines: []sline{{text: "h", role: roleHeading}}}}, keepNext: true, atomic: true}
	cols := flow([]fblock{{segs: mkSegs("fill", 3)}, h, {segs: mkSegs("p", 3)}}, fixedCap(9))
	checkCols(t, cols, fixedCap(9))
	if len(cols) != 2 || len(cols[0]) != 3 || cols[1][0].text != "h" {
		t.Fatalf("heading stranded: %v", cols)
	}
	// Of four lines, two may stand: it stays.
	cols = flow([]fblock{{segs: mkSegs("fill", 3)}, h, {segs: mkSegs("p", 4)}}, fixedCap(9))
	checkCols(t, cols, fixedCap(9))
	if len(cols) != 2 || cols[0][len(cols[0])-1].text != "p2" {
		t.Fatalf("heading moved with room under it: %v", cols)
	}
}

func TestFlow_HeadingStandsNearerItsText(t *testing.T) {
	// Three body lines over a heading's first baseline and two under its
	// last, at either level; the odd half-line of one that turns over
	// falls over it.
	for _, c := range []struct {
		roles []sizeRole
		over  int
	}{
		{[]sizeRole{roleHeading}, 6},
		{[]sizeRole{roleDisplay}, 6},
		{[]sizeRole{roleHeading, roleHeadingTurn}, 6},
		{[]sizeRole{roleDisplay, roleDisplayTurn}, 7},
	} {
		h := fblock{keepNext: true, atomic: true}
		for _, r := range c.roles {
			h.segs = append(h.segs, seg{lines: []sline{{text: "h", role: r}}})
		}
		col := flow([]fblock{{segs: mkSegs("a", 2)}, h, {segs: mkSegs("b", 2)}}, fixedCap(20))[0]
		at := map[string]int{} // the baseline of each text's last line, in units
		over, y := 0, 0
		for i, ln := range col {
			if i > 0 {
				y += roleUnits(ln.role)
			}
			if ln.text == "h" && over == 0 {
				over = y - at["a2"]
			}
			at[ln.text] = y
		}
		if under := at["b1"] - at["h"]; over != c.over || under != 4 || at["b1"]%2 != 0 {
			t.Errorf("%v: %d units over, %d under, text at %d", c.roles, over, under, at["b1"])
		}
	}
}

func TestPaginate_Listing(t *testing.T) {
	// A listing a column holds stays whole, balanced or not; one that no
	// column holds, with the heading over it, splits like a paragraph.
	h := fblock{segs: []seg{{lines: []sline{{text: "h", role: roleHeading}}}}, keepNext: true, atomic: true}
	for _, c := range []struct {
		n    int
		cols string
	}{
		{17, "a1-a4|h-l17"},
		{18, "a1-l5|l6-l18"},
		{45, "a1-l12|l13-l32|l33-l39|l40-l45"},
	} {
		listing := fblock{segs: mkSegs("l", c.n), atomic: true}
		cols, err := paginate([]fblock{{segs: mkSegs("a", 4)}, h, listing}, 2, 20, 22)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, col := range cols {
			got = append(got, col[0].text+"-"+col[len(col)-1].text)
		}
		if s := strings.Join(got, "|"); s != c.cols {
			t.Errorf("listing of %d: %s, want %s", c.n, s, c.cols)
		}
	}
}

func TestPaginate_BalancesTheLastPage(t *testing.T) {
	// Paragraphs of four lines on a page and a half: the last page's two
	// columns end within a paragraph's two lines of each other.
	var blocks []fblock
	for i := range 13 {
		blocks = append(blocks, fblock{segs: mkSegs(fmt.Sprintf("p%d.", i), 4)})
	}
	cols, err := paginate(blocks, 2, 20, 22)
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 4 {
		t.Fatalf("%d columns, want 4", len(cols))
	}
	if a, b := depth(cols[2]), depth(cols[3]); a-b > 4 || b > a {
		t.Errorf("the last page's columns are %d and %d units deep", a, b)
	}
}

func TestPaginate_RefusesWhatNoColumnHolds(t *testing.T) {
	row := fblock{segs: []seg{{lines: toSlines(make([]string, 21))}}}
	if _, err := paginate([]fblock{row}, 1, 20, 22); err == nil {
		t.Error("a row taller than its column was laid out")
	}
}

func TestFlow_HalfLineSnap(t *testing.T) {
	// A table whose noted row leaves the column at an odd half-line
	// count: the next block snaps back to a whole body line via a
	// blank half-line before its separator.
	table := fblock{segs: []seg{
		{lines: []sline{{text: "h"}, {text: "--"}}},
		{lines: []sline{{text: "r1"}, {text: "n1", role: roleHalf}}},
		{lines: []sline{{text: "r2"}}},
	}, repeat: 1}
	para := fblock{segs: []seg{{lines: []sline{{text: "p1"}}}}}

	cols := flow([]fblock{table, para}, fixedCap(8))
	checkCols(t, cols, fixedCap(8))
	if len(cols) != 1 {
		t.Fatalf("expected one column, got %d", len(cols))
	}
	got := cols[0]
	wantTexts := []string{"h", "--", "r1", "n1", "r2", "", "", "p1"}
	wantHalf := []bool{false, false, false, true, false, true, false, false}
	if len(got) != len(wantTexts) {
		t.Fatalf("column = %v, want %d lines", got, len(wantTexts))
	}
	for i := range got {
		half := got[i].role == roleHalf
		if got[i].text != wantTexts[i] || half != wantHalf[i] {
			t.Fatalf("line %d = {%q half=%v}, want {%q half=%v}",
				i, got[i].text, half, wantTexts[i], wantHalf[i])
		}
	}
}

func TestFlow_NoteStaysWithRow(t *testing.T) {
	// Row segs carry their note lines, so a split can never orphan
	// a note from its row, and the header repeats above it.
	segs := []seg{{lines: []sline{{text: "h"}}}}
	for i := 1; i <= 5; i++ {
		lines := []sline{{text: fmt.Sprintf("r%d", i)}}
		if i == 2 {
			lines = append(lines, sline{text: "n2", role: roleHalf})
		}
		segs = append(segs, seg{lines: lines})
	}
	table := fblock{segs: segs, repeat: 1}

	cols := flow([]fblock{table}, fixedCap(3))
	checkCols(t, cols, fixedCap(3))
	for i, col := range cols {
		if col[0].text != "h" {
			t.Fatalf("column %d does not start with the header: %v", i, col)
		}
		for j, ln := range col {
			if ln.text != "r2" {
				continue
			}
			if j+1 >= len(col) || col[j+1].text != "n2" || col[j+1].role != roleHalf {
				t.Fatalf("n2 does not follow r2 in column %d: %v", i, col)
			}
		}
	}
}

func TestFlow_MultiLineRowsAreAtomic(t *testing.T) {
	// Rows of 2 lines each; capacity 5 fits header(1)+2 rows(4).
	rows := []seg{
		{lines: toSlines([]string{"hdr"})},
		{lines: toSlines([]string{"r1a", "r1b"})},
		{lines: toSlines([]string{"r2a", "r2b"})},
		{lines: toSlines([]string{"r3a", "r3b"})},
		{lines: toSlines([]string{"r4a", "r4b"})},
	}
	blocks := []fblock{{segs: rows, repeat: 1}}
	cols := flow(blocks, fixedCap(5))
	checkCols(t, cols, fixedCap(5))
	for i, col := range cols {
		if len(col) == 0 {
			t.Fatalf("empty column %d", i)
		}
	}
	// No column may contain an "a" line without its "b" line.
	for i, col := range cols {
		for j, ln := range col {
			if rest, ok := strings.CutSuffix(ln.text, "a"); ok {
				if j+1 >= len(col) || col[j+1].text != rest+"b" {
					t.Fatalf("column %d split row %q mid-way", i, ln.text)
				}
			}
		}
	}
}

func TestFlow_BlockTallerThanColumnForceSplits(t *testing.T) {
	blocks := []fblock{{segs: mkSegs("x", 20)}}
	cols := flow(blocks, fixedCap(6))
	flat := checkCols(t, cols, fixedCap(6))
	if len(flat) != 20 {
		t.Fatalf("lines preserved = %d, want 20", len(flat))
	}
}

// TestFlow_RepeatTallerThanColumnTerminates is the regression for a
// non-progress loop: a repeated lead-in as tall as the column used to
// make rest() reconstruct the identical block forever.
func TestFlow_RepeatTallerThanColumnTerminates(t *testing.T) {
	header := seg{lines: toSlines([]string{"h1", "h2", "h3", "h4", "h5", "h6"})}
	blocks := []fblock{{
		segs:   append([]seg{header}, mkSegs("row", 4)...),
		repeat: 1,
	}}
	// Capacity smaller than the header alone: must terminate and
	// keep every data row exactly once.
	cols := flow(blocks, fixedCap(4))
	rows := 0
	for _, col := range cols {
		for _, ln := range col {
			if strings.HasPrefix(ln.text, "row") {
				rows++
			}
		}
	}
	if rows != 4 {
		t.Fatalf("data rows survived = %d, want 4", rows)
	}
	if len(cols) > 12 {
		t.Fatalf("suspiciously many columns (%d): non-progress split?", len(cols))
	}
}
