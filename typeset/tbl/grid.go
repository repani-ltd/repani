package tbl

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"repani.com/typeset/format"
)

// gap is the blank columns between two columns, and wideGap those
// between two of a fitted format, whose columns have no room of their
// own to spare.
const gap, wideGap = 1, 2

// Span is a stretch of grid columns, Start to End, the end exclusive.
type Span struct{ Start, End int }

// Num is one N column's geometry on the grid: its span, the widest
// fraction tail (the point included) in code points, whether the
// column reserves the accounting paren slot, and whether its decimal
// point is a comma. A host that sets numbers in a proportional face
// splits them with Split and anchors them on SepIndex; on the monospace
// grid the padding already aligns them.
type Num struct {
	Span
	Frac  int
	Paren bool
	Comma bool
}

// SepIndex is the grid column every decimal point in the column
// occupies (one past the units digit when the column has no
// fractions). Integer parts end there; fraction tails start there.
func (n Num) SepIndex() int {
	slot := 0
	if n.Paren {
		slot = 1
	}
	return n.End - slot - n.Frac
}

// Split splits a numeric cell at the column's decimal point: intPart
// is everything before it (an opening paren included), tail
// everything from it on (a closing paren included). ok is false for
// content that does not read as a number.
func (n Num) Split(s string) (intPart, tail string, ok bool) { return splitAt(s, n.Comma) }

// SplitNumeric is Num.Split for a column whose point is a full stop.
func SplitNumeric(s string) (intPart, tail string, ok bool) { return splitAt(s, false) }

func splitAt(s string, comma bool) (intPart, tail string, ok bool) {
	if !isNumeric(s) {
		return "", "", false
	}
	core := strings.TrimSuffix(s, ")")
	paren := ""
	if core != s {
		paren = ")"
	}
	point := "."
	if comma {
		point = ","
	}
	if i := strings.LastIndex(core, point); i >= 0 {
		return core[:i], core[i:] + paren, true
	}
	return core, paren, true
}

// decimal reports whether a cell can only be read with one mark as its
// decimal point, and whether that mark is a comma: the last of its full
// stops and commas, when one of the other kind stands before it
// ("1.500,00") or it is not followed by the three digits of a thousand
// ("14,5"). "1,500" can be read either way.
func decimal(s string) (comma, only bool) {
	i := strings.LastIndexAny(s, ".,")
	if i < 0 || !isNumeric(s) {
		return false, false
	}
	comma = s[i] == ','
	other := ","
	if comma {
		other = "."
	}
	digits := 0
	for _, r := range s[i:] {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return comma, digits != 3 || strings.Contains(s[:i], other)
}

// isNumeric reports whether a cell reads as a number: at least one
// digit and only digits, grouping and sign punctuation (a typed en dash
// is a minus), currency signs, or percent.
func isNumeric(s string) bool {
	hasDigit := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			hasDigit = true
		case strings.ContainsRune(".,+-−–()%", r) || unicode.Is(unicode.Sc, r):
		default:
			return false
		}
	}
	return hasDigit
}

// numericParts reduces splitAt to the column metrics: the code points
// of the fraction tail (the point included, the closing paren not) and
// whether the cell is an accounting negative.
func numericParts(s string, comma bool) (fracLen int, hasParen bool, ok bool) {
	_, tail, ok := splitAt(s, comma)
	if !ok {
		return 0, false, false
	}
	frac, hasParen := strings.CutSuffix(tail, ")")
	return utf8.RuneCountInString(frac), hasParen, true
}

// Grid is a table's columns fitted to a measure, with the decimal
// metrics of its N columns: the grid every row of the table is laid
// out on.
type Grid struct {
	spans []Span
	num   []bool // the column is N under some format of the table
	frac  []int
	paren []bool
	comma []bool // its decimal point is a comma
}

// Spans returns every column's span.
func (g *Grid) Spans() []Span { return append([]Span(nil), g.spans...) }

// Nums returns the N columns' geometry, left to right.
func (g *Grid) Nums() []Num {
	var out []Num
	for i, sp := range g.spans {
		if g.num[i] {
			out = append(out, Num{Span: sp, Frac: g.frac[i], Paren: g.paren[i], Comma: g.comma[i]})
		}
	}
	return out
}

// width is box b's width in grid columns, the gaps inside it included.
func (g *Grid) width(b Box) int { return g.spans[b.Last].End - g.spans[b.First].Start }

// newGrid is a grid of n columns, none placed or measured yet.
func newGrid(n int) *Grid {
	return &Grid{num: make([]bool, n), frac: make([]int, n), paren: make([]bool, n), comma: make([]bool, n)}
}

// within is the width f's columns have of a measure: the narrowing when
// it is less.
func (f Format) within(measure int) int {
	if f.Narrow > 0 {
		return min(f.Narrow, measure)
	}
	return measure
}

// fit places the columns of a format that names their widths within a
// measure, gap columns between them: the auto column takes what the
// others and the gaps leave, at least 1; columns that cannot fit are an
// error.
func fit(f Format, measure int) ([]Span, error) {
	width := f.within(measure)
	widths := make([]int, len(f.Cols))
	fixed, auto := (len(f.Cols)-1)*gap, -1
	for i, c := range f.Cols {
		if c.Auto {
			auto = i
			continue
		}
		widths[i] = c.Width
		fixed += c.Width
	}
	switch {
	case auto >= 0 && width-fixed < 1:
		return nil, errAt(f.Line, f.Col, ErrFit, "no room for the * column: %d columns need %d of %d", len(widths), fixed+1, width)
	case auto >= 0:
		widths[auto] = width - fixed
	case fixed > width:
		return nil, errAt(f.Line, f.Col, ErrFit, "%d columns need %d of %d", len(widths), fixed, width)
	}
	return place(widths, gap), nil
}

// place sets columns of widths side by side, gap between them.
func place(widths []int, gap int) []Span {
	spans, at := make([]Span, len(widths)), 0
	for i, w := range widths {
		spans[i] = Span{at, at + w}
		at += w + gap
	}
	return spans
}

// between is widths that fill room, each from its least to its most.
// What is left over the least goes first to the columns that an even
// share of it brings to their most, a date beside a sentence; the others
// share the rest by how much more each would take. It is nil when the
// least does not fit.
func between(least, most []int, room int) []int {
	over, want, open := room, 0, 0
	for i := range least {
		over -= least[i]
		want += most[i] - least[i]
		if most[i] > least[i] {
			open++
		}
	}
	if over < 0 {
		return nil
	}
	out := slices.Clone(least)
	for more := true; more; {
		more = false
		for i := range out {
			if need := most[i] - out[i]; need > 0 && need*open <= over {
				out[i], more = most[i], true
				over, want, open = over-need, want-need, open-1
			}
		}
	}
	sum := 0
	for i := range out {
		if need := most[i] - out[i]; need > 0 {
			out[i] += (sum+need)*over/want - sum*over/want
			sum += need
		}
	}
	return out
}

// measure folds a cell of N column i into the column's metrics: the
// widest fraction tail sets where the point sits, and an accounting
// negative reserves the paren slot. A cell that is not a number is
// ignored.
func (g *Grid) measure(i int, s string) {
	fracLen, hasParen, ok := numericParts(s, g.comma[i])
	if !ok {
		return
	}
	g.frac[i] = max(g.frac[i], fracLen)
	g.paren[i] = g.paren[i] || hasParen
}

// number sets s in N column i: padded on the right so that, once
// right-aligned, its decimal point falls in the column's point cell
// -- a short fraction padded out to the widest, the paren slot kept
// open on a cell that is not an accounting negative -- then cut and
// aligned to the column. Text that is not a number right-aligns at
// the units position; empty text stays empty. A fraction longer than
// any measured one cannot align on the point and sets flush.
func (g *Grid) number(i int, s string) string {
	w := g.spans[i].End - g.spans[i].Start
	if s == "" {
		return pad("", w, 'R')
	}
	slot := 0
	if g.paren[i] {
		slot = 1
	}
	fracLen, hasParen, ok := numericParts(s, g.comma[i])
	n := g.frac[i] + slot
	if ok {
		n = g.frac[i] - fracLen + slot
		if hasParen {
			n--
		}
	}
	return pad(format.Trunc(s+strings.Repeat(" ", max(n, 0)), w), w, 'R')
}
