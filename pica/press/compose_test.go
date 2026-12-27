package press

import (
	"strings"
	"testing"

	"repani.com/pica"
	"repani.com/pica/pdf"
)

func TestLiftNums(t *testing.T) {
	// "Alpha      1,234.56 ": the N box at [10,20), its point at 16.
	// The number lifts into a span anchored there and the mono text is
	// blanked behind it; a line with no numbers is untouched.
	num := pica.NumCell{Box: pica.Span{Start: 10, End: 20}, Sep: 16, Int: "1,234", Tail: ".56"}
	ln := liftNums(sline{text: "Alpha       1,234.56"}, []pica.NumCell{num})
	if len(ln.nums) != 1 || ln.nums[0] != (numSpan{sep: 16, intPart: "1,234", tail: ".56"}) {
		t.Errorf("nums = %+v", ln.nums)
	}
	if ln.text != "Alpha" {
		t.Errorf("blanked text = %q, want %q", ln.text, "Alpha")
	}
	if got := liftNums(sline{text: "Epsilon    n/a"}, nil); got.text != "Epsilon    n/a" || got.nums != nil {
		t.Errorf("no numbers: %+v", got)
	}
}

func TestCompose_EvenRowPitch(t *testing.T) {
	// All notes fit one half-line: every data row is padded to the
	// same 3-unit pitch; the total row stays unpadded under its
	// rule.
	src := "T\n\n.fmt 6L 5N\n^Client | Amt\nAlpha | 1.00\n.. custody |\nBeta | 2.00\n= Total | 3.00\n.end\n\n.width 30\n"
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := compose(doc, typo{ps: 9, psMono: 9, lineH: 11})
	if err != nil {
		t.Fatal(err)
	}
	segs := blocks[0].segs
	// header(2 lines)=4, Alpha+note=3, Beta+pad=3, rule+Total=4.
	want := []int{4, 3, 3, 4}
	for i, s := range segs {
		if s.height() != want[i] {
			t.Errorf("seg %d height = %d, want %d (%+v)", i, s.height(), want[i], s.lines)
		}
	}

	// A wrapping note switches the table back to variable heights:
	// no padding anywhere.
	src = "T\n\n.fmt 6L 5N\n^Client | Amt\nAlpha | 1.00\n.. a very long custody annotation that wraps |\nBeta | 2.00\n.end\n\n.width 30\n"
	doc, err = pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err = compose(doc, typo{ps: 9, psMono: 9, lineH: 11})
	if err != nil {
		t.Fatal(err)
	}
	segs = blocks[0].segs
	if n := segs[1].height(); n <= 4 {
		t.Errorf("wrapped note seg height = %d, want > 4", n)
	}
	if n := segs[2].height(); n != 2 {
		t.Errorf("plain row seg height = %d, want 2 (no pad)", n)
	}
}

func TestCompose_LongTermLabelFits(t *testing.T) {
	// A label too long to run in stands on its own line, cut to the
	// measure in the bold face that draws it.
	src := "T\n\n.term " + strings.Repeat("label ", 12) + "\nthe text\n\n.width 30\n.font sans\n"
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	units := 30 * pdf.AvgAdvance(pdf.Sans)
	blocks, err := compose(doc, typo{sans: true, ps: 9, psMono: 9, lineH: 11, units: units})
	if err != nil {
		t.Fatal(err)
	}
	lead := blocks[0].segs[0].lines[0].lead
	if w := pdf.Measure(pdf.SansBold).Width(lead); lead == "" || w > units {
		t.Errorf("label %q is %d wide in %d", lead, w, units)
	}
}

func TestCompose_ProseCells(t *testing.T) {
	// In a sans document a P cell's measured lines attach to the
	// row's slines as positioned spans at the column's grid offset,
	// and the mono text reserves the space blank.
	src := "T\n\n.fmt 6L *P\n^key | meaning\nem | the point size squared, the unit of horizontal measure\n.end\n\n.width 30\n.font sans\n"
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	units := 30 * pdf.AvgAdvance(pdf.Sans)
	blocks, err := compose(doc, typo{sans: true, ps: 9, psMono: 9, lineH: 11, units: units})
	if err != nil {
		t.Fatal(err)
	}
	segs := blocks[0].segs
	row := segs[1].lines // header seg first, then the row
	found := 0
	for _, ln := range row {
		for _, sp := range ln.prose {
			if sp.off != 7*runeUnits {
				t.Errorf("prose span off = %d, want %d", sp.off, 7*runeUnits)
			}
			if len(sp.words) == 0 {
				t.Error("empty prose span")
			}
			found++
		}
		if strings.Contains(ln.text, "point") {
			t.Errorf("prose content leaked into mono text: %q", ln.text)
		}
	}
	// The header row is labels: bold, blanked on the grid, drawn as
	// spans, over a per-column segmented rule.
	head := segs[0].lines
	if head[0].style != styleBold || len(head[0].prose) != 2 {
		t.Errorf("header line: style=%v spans=%d, want bold with 2 spans", head[0].style, len(head[0].prose))
	}
	last := head[len(head)-1]
	if last.style != styleRule || len(last.ruleSegs) != 2 {
		t.Errorf("header rule: style=%v segs=%v, want rule with 2 segments", last.style, last.ruleSegs)
	}
	if found == 0 {
		t.Fatal("no prose spans attached")
	}
}

func TestCompose_ItemRunGaps(t *testing.T) {
	// A tight run containing a turnover gets a half-line gap after
	// every item but the last, glued into each item's final seg; an
	// all single-line run stays tight.
	src := "T\n\n.item alpha\n.item a rather long item that certainly wraps here\n.item omega\n\n.item one\n.item two\n\n.width 20\n"
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := compose(doc, typo{ps: 9, psMono: 9, lineH: 11})
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 5 {
		t.Fatalf("blocks = %d, want 5", len(blocks))
	}
	endsHalf := func(fb fblock) bool {
		s := fb.segs[len(fb.segs)-1]
		return s.lines[len(s.lines)-1].role == roleHalf
	}
	for i, want := range []bool{true, true, false, false, false} {
		if got := endsHalf(blocks[i]); got != want {
			t.Errorf("block %d trailing half spacer = %v, want %v", i, got, want)
		}
	}
	if blocks[1].segs[0].height() != 2 || blocks[0].height() != 3 {
		t.Errorf("unexpected heights: first item %d units, wrapped item first seg %d",
			blocks[0].height(), blocks[1].segs[0].height())
	}
}

// TestDeriveTypo_FloorGuardsMonoSize: in a sans document the mono
// size (tables, verbatim) is the smaller of the two derived sizes;
// the readability floor must catch it even when the body size passes.
func TestDeriveTypo_FloorGuardsMonoSize(t *testing.T) {
	doc, err := pica.Parse("T\n\nbody\n\n.width 40\n.font sans\n")
	if err != nil {
		t.Fatal(err)
	}
	// A column where the mono size lands just under the floor.
	colW := emWidth * 40 * (minPs - 0.1)
	sansPs := colW * 1000 / float64(40*pdf.AvgAdvance(pdf.Sans))
	if sansPs < minPs {
		t.Fatalf("premise: sans body size %.2f must clear the floor %.1f", sansPs, minPs)
	}
	if _, err := deriveTypo(doc, colW); err == nil {
		t.Fatal("expected floor error for the mono size")
	}
	doc.Trailer.Font = "mono"
	if _, err := deriveTypo(doc, colW); err == nil {
		t.Fatal("expected floor error in mono mode too")
	}
}

func TestCompose_NumberedItems(t *testing.T) {
	// The numbers of a list end on one column, a figure space for a
	// missing digit, and every line of its text begins on another.
	long := strings.Repeat("words that turn over ", 4)
	doc, err := pica.Parse("T\n\n.item 9. " + long + "\n.item 10. " + long + "\n\n.width 30\n")
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := compose(doc, typo{sans: true, ps: 9, psMono: 9, lineH: 11, units: 30 * pdf.AvgAdvance(pdf.Sans)})
	if err != nil {
		t.Fatal(err)
	}
	m := pdf.Measure(pdf.Sans)
	for i, mark := range []string{"\u20079.", "10."} {
		first, second := blocks[i].segs[0].lines[0], blocks[i].segs[1].lines[0]
		if first.words[0] != mark || first.indent != 0 || second.indent != m.Width("10.")+m.Space() {
			t.Errorf("item %d: %q at %d, turnover at %d", i, first.words[0], first.indent, second.indent)
		}
	}
}

func TestCompose_Notes(t *testing.T) {
	// A note sets on a half-line slot in either face: on the half-size
	// grid in a mono document, in the body face and larger in a sans
	// one, there under its column's numbers.
	doc, err := pica.Parse("T\n\n.fmt 10P 9N\nAlpha | 1.50\n.. | restated\n.end\n\n.width 30\n")
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := compose(doc, typo{ps: 9, psMono: 9, lineH: 11})
	if err != nil {
		t.Fatal(err)
	}
	if n := blocks[0].segs[0].lines[1]; n.role != roleHalf || n.text != strings.Repeat(" ", 22)+"restated" {
		t.Errorf("mono note %+v", n)
	}
	blocks, err = compose(doc, typo{sans: true, ps: 9, psMono: 9, lineH: 11, units: 30 * pdf.AvgAdvance(pdf.Sans)})
	if err != nil {
		t.Fatal(err)
	}
	n := blocks[0].segs[0].lines[1]
	if n.role != roleNote || n.text != "" || len(n.prose) != 1 {
		t.Fatalf("sans note %+v", n)
	}
	// It ends where the box does: 20 cells of the table's size.
	size := roleScale(roleNote)
	end := float64(n.prose[0].off+pdf.Measure(pdf.Sans).Width("restated")) * size
	if want := 20 * emWidth * 1000; end < want-5 || end > want+5 {
		t.Errorf("sans note ends at %.0f, its box at %.0f", end, want)
	}
}

func TestCompose_Headings(t *testing.T) {
	// Both levels open on a slot of two body lines and turn over on a
	// closer one, in both font modes: whole words, none lost, none
	// hyphenated.
	const long = "A considerably longer heading that cannot fit on one line"
	doc, err := pica.Parse("T\n\n# " + long + "\n\n## " + long + "\n\nprose\n\n.width 30\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []typo{
		{ps: 9, psMono: 9, lineH: 11},
		{sans: true, ps: 9, psMono: 9, lineH: 11, units: 30 * pdf.AvgAdvance(pdf.Sans)},
	} {
		blocks, err := compose(doc, typ)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []struct {
			first, turn sizeRole
			units       int
			measure     int
		}{
			{roleDisplay, roleDisplayTurn, 3, 20},
			{roleHeading, roleHeadingTurn, 2, 25},
		} {
			h := blocks[i]
			if len(h.segs) < 2 {
				t.Fatalf("sans=%v: heading composed as %d line(s), want a wrap", typ.sans, len(h.segs))
			}
			if got := h.height(); got != 4+want.units*(len(h.segs)-1) {
				t.Errorf("sans=%v: level %d heading of %d lines is %d units", typ.sans, i+1, len(h.segs), got)
			}
			var words []string
			for k, sg := range h.segs {
				ln, role := sg.lines[0], want.turn
				if k == 0 {
					role = want.first
				}
				if ln.role != role || ln.style != styleBold {
					t.Errorf("sans=%v: level %d line %d: role %v style %v", typ.sans, i+1, k, ln.role, ln.style)
				}
				if n := len([]rune(ln.text)); n > want.measure {
					t.Errorf("mono heading line %q is %d runes, budget %d", ln.text, n, want.measure)
				}
				words = append(append(words, ln.words...), strings.Fields(ln.text)...)
			}
			if got := strings.Join(words, " "); got != long {
				t.Errorf("sans=%v: heading text %q, want %q", typ.sans, got, long)
			}
		}
	}
}
