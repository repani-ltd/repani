// The form layout (.layout form, DESIGN.t §24 and §25): a document of tables
// set as a ruled form. Every box is ruled, each .fmt block gets a
// heavier outline, rows are as tall as their measured text, and the
// page is the narrow-margined sheet a form wants. Its rows are measured
// in points, not the flowing layouts' line units, so it flows on its
// own; the prose between the tables is composed as theirs is.

package press

import (
	"fmt"
	"slices"

	"repani.com/pica"
	"repani.com/pica/pdf"
	"repani.com/typeset/tbl"
	"repani.com/typeset/wrap"
)

// Form geometry, in points or ems of the body size: the press's
// typography, not document attributes.
const (
	formMargin   = 36.0 // half an inch on every side
	formLeading  = 1.2  // line pitch in ems
	formPad      = 0.15 // a box's padding above and below its text, in ems
	formGap      = 0.6  // space between blocks, in ems
	formTitle    = 1.35 // the title's size, in ems
	formByline   = 1.4  // the byline's drop under the title, in ems
	formRule     = 0.4  // inner rules
	formFrame    = 1.0  // the outline of a .fmt block
	formGray     = 0.35 // inner rule gray
	formShade    = 0.9  // a header row's fill
	formNote     = 0.8  // a note row's size, of the body's
	formNoteGray = 0.3  // a note row's ink
)

// formSheet is one rendering's geometry and faces.
type formSheet struct {
	doc          *pica.Doc
	pageW, pageH float64
	cw, ps, lead float64 // grid cell width, body size, line pitch
	body, bold   pdf.Font
	mb, mbold    pdf.Measurer
}

// x is the left edge of grid column c's text; a box's rules sit half
// a cell outside its text, in the gaps.
func (s *formSheet) x(c int) float64 { return formMargin + s.cw/2 + float64(c)*s.cw }

// item is one unit of the form's flow: atomic, h points tall, drawn
// with its top at y. A table's rows carry the block they belong to,
// so the page can frame each block's part on it.
type item struct {
	h      float64
	gap    float64 // space above it, dropped at the top of a page
	keep   bool    // it stays on the page of the item after it
	block  int     // the .fmt block, or -1
	line   int     // the block's source line (table rows)
	x0, x1 float64 // its outline's left and right edges (table rows)
	draw   func(p *pdf.Page, y float64)
}

func formPDF(doc *pica.Doc, mark bool) ([]byte, error) {
	size := paperSize(doc.Trailer.Paper)
	pageW, pageH := size.Dimensions()
	// The grid is .width cells plus the half cell each side that
	// holds the outer rules.
	cw := (pageW - 2*formMargin) / float64(doc.Trailer.Width+1)
	ps := cw / emWidth
	if ps < minPs {
		return nil, fmt.Errorf("derived body size %.1fpt is below %.1fpt: .width %d on %s leaves the form too narrow",
			ps, minPs, doc.Trailer.Width, doc.Trailer.Paper)
	}
	s := &formSheet{doc: doc, pageW: pageW, pageH: pageH, cw: cw, ps: ps, lead: ps * formLeading,
		body: pdf.Regular, bold: pdf.Bold}
	if doc.Trailer.Font == "sans" {
		s.body, s.bold = pdf.Sans, pdf.SansBold
	}
	s.mb, s.mbold = pdf.Measure(s.body), pdf.Measure(s.bold)

	items, err := s.compose()
	if err != nil {
		return nil, err
	}

	// Pages: items in order, a new page when the next does not fit
	// above the footer, or it and those it keeps with, if page one
	// holds as many. The title sits on page one. An item is never
	// split, so one taller than a page -- rows a box runs down, or one
	// long cell -- is an error, never drawn off the page.
	top := pageH - formMargin
	bottom := formMargin
	first, drawTitle := s.title(top, mark)
	var pages [][]placed
	y, cur := first, []placed(nil)
	fits := func(gap, h float64) bool {
		if len(cur) == 0 {
			gap = 0
		}
		return y-gap-h >= bottom
	}
	turn := func() {
		pages = append(pages, cur)
		cur, y = nil, top
	}
	for i := 0; i < len(items); {
		end, run := i+1, items[i].h
		for ; end < len(items) && items[end-1].keep; end++ {
			run += items[end].gap + items[end].h
		}
		if !fits(items[i].gap, run) && first-run >= bottom {
			turn()
		}
		for ; i < end; i++ {
			it := items[i]
			// A new page when the item does not fit -- even before
			// anything is on page one, under the title, if it fits a
			// page of its own.
			if !fits(it.gap, it.h) && (len(cur) > 0 || (len(pages) == 0 && top-it.h >= bottom)) {
				turn()
			}
			if !fits(it.gap, it.h) {
				return nil, fmt.Errorf("the table at line %d has a row, or rows a box runs down, taller than a page (%.0fpt of %.0fpt): shorten or split it",
					it.line, it.h, y-bottom)
			}
			if len(cur) > 0 {
				y -= it.gap
			}
			cur = append(cur, placed{it, y})
			y -= it.h
		}
	}
	pages = append(pages, cur)

	pdoc := newDoc(doc, size, mark)
	for pg, items := range pages {
		var p pdf.Page
		if pg == 0 {
			drawTitle(&p)
			if mark {
				drawMark(&p, pageW-formMargin, top)
			}
		} else {
			running(&p, doc.Title, pageW, pageH, formMargin, ps, s.body)
		}
		for _, pl := range items {
			pl.draw(&p, pl.y)
		}
		s.frames(&p, items)
		oneLine(&p, pageW, pageW-2*formMargin, formMargin/2, ps*0.8, s.body, 0.5, pageOf(doc, pg, len(pages)))
		pdoc.Add(&p)
	}
	return finish(pdoc)
}

type placed struct {
	item
	y float64
}

// frames draws the heavier outline round each .fmt block's part on
// a page: its rows' outer edges, the top of its first row there, the
// bottom of its last, and the step between two grids of the block
// that differ in width.
func (s *formSheet) frames(p *pdf.Page, items []placed) {
	p.StrokeGray(0)
	for i, pl := range items {
		if pl.block < 0 {
			continue
		}
		p.Line(pl.x0, pl.y, pl.x0, pl.y-pl.h, formFrame)
		p.Line(pl.x1, pl.y, pl.x1, pl.y-pl.h, formFrame)
		if i == 0 || items[i-1].block != pl.block {
			p.Line(pl.x0-formFrame/2, pl.y, pl.x1+formFrame/2, pl.y, formFrame)
		} else if prev := items[i-1]; prev.x0 != pl.x0 || prev.x1 != pl.x1 {
			p.Line(min(prev.x0, pl.x0)-formFrame/2, pl.y, max(prev.x0, pl.x0)+formFrame/2, pl.y, formFrame)
			p.Line(min(prev.x1, pl.x1)-formFrame/2, pl.y, max(prev.x1, pl.x1)+formFrame/2, pl.y, formFrame)
		}
		if i == len(items)-1 || items[i+1].block != pl.block {
			b := pl.y - pl.h
			p.Line(pl.x0-formFrame/2, b, pl.x1+formFrame/2, b, formFrame)
		}
	}
}

// title lays out the title, centred in bold, and the byline under it,
// each turned over when it is longer than the page is wide between the
// margins, or between the mark and as much on the other side. It
// returns where the form starts under them, and the call that draws
// them.
func (s *formSheet) title(top float64, mark bool) (float64, func(p *pdf.Page)) {
	measure := s.pageW - 2*formMargin
	if mark {
		measure -= 2 * (markWidth() + markGap)
	}
	pt, bylinePt := s.ps*formTitle, s.ps*0.9
	title := folded(s.doc.Title, s.bold, pt, measure)
	y := top - pt*(1+float64(len(title)-1)*titleLead)
	bylineY := y - s.ps*formByline
	var byline []string
	if b := s.doc.Byline(); b != "" {
		byline = folded(b, s.body, bylinePt, measure)
		y = bylineY - float64(len(byline)-1)*bylinePt*titleLead
	}
	return y - s.ps*formGap, func(p *pdf.Page) {
		centered(p, s.pageW, top-pt, pt, s.bold, 0, title...)
		centered(p, s.pageW, bylineY, bylinePt, s.body, 0.4, byline...)
	}
}

// compose turns the blocks into items: each table row, or rows a box
// runs down, one item; everything else set as the flowing layouts set
// it (compose), across the grid at the cells' size, each unsplittable
// run of its lines one item. What flow keeps together a page does: a
// heading and what follows it, a listing whole, two lines of a
// paragraph -- and a table's header row and the row under it.
func (s *formSheet) compose() ([]item, error) {
	colW := float64(s.doc.Trailer.Width) * s.cw
	t := typo{sans: s.body == pdf.Sans, ps: s.ps, psMono: s.ps, lineH: s.lead, units: int(colW * 1000 / s.ps)}
	var out []item
	gap := s.ps * formGap
	block := -1
	for i := 0; i < len(s.doc.Blocks); {
		b := s.doc.Blocks[i]
		if b.Kind == pica.TableBlk {
			// A later grid of a .fmt block stacks under the one before,
			// in one outline; any other table begins a block of its own.
			g := gap
			if b.More {
				g = 0
			} else {
				block++
			}
			rows, err := s.table(b.Table, block, b.Line)
			if err != nil {
				return nil, err
			}
			rows[0].gap = g
			out = append(out, rows...)
			i++
			continue
		}
		prose := *s.doc
		start := i
		for i < len(s.doc.Blocks) && s.doc.Blocks[i].Kind != pica.TableBlk {
			i++
		}
		prose.Blocks = s.doc.Blocks[start:i]
		blocks, err := compose(&prose, t)
		if err != nil {
			return nil, err
		}
		for _, fb := range blocks {
			last := len(fb.segs) - 1
			for k, sg := range fb.segs {
				it := item{h: float64(sg.height()) * s.lead / 2, block: -1, line: b.Line,
					keep: fb.keepNext || k < last && (fb.atomic || k == 0 || k == last-1)}
				if k == 0 && !fb.tight {
					it.gap = gap
				}
				// A slot taller than a body line is air over the line.
				air := float64(roleUnits(sg.lines[0].role)-2) * s.lead / 2
				it.draw = func(p *pdf.Page, y float64) { drawColumn(p, sg.lines, s.x(0), y-max(0, air), colW, t) }
				out = append(out, it)
			}
		}
	}
	return out, nil
}

// baseline is the baseline of line i of text set at sc times the body
// size, whose box top is at top, padded by pad: the text centred in its
// line pitch, lifted 0.22em for the descenders.
func (s *formSheet) baseline(top, pad float64, i int, sc float64) float64 {
	lead, ps := s.lead*sc, s.ps*sc
	return top - pad - float64(i)*lead - lead + (lead-ps)/2 + ps*0.22
}

// cell is one measured cell of a row: what tbl resolved for it, its
// grid columns (start to end, exclusive), its face and size (sc times
// the body's: a note row's is smaller), and its lines -- for a box
// that runs down rows, all of them, set from its first row.
type cell struct {
	pica.Cell
	start, end int
	bold       bool
	sc         float64
	lines      []string
}

// table measures a grid's rows and returns them as items, the rows a
// box runs down joined into one; line is the block's source line, for
// the error when such rows are taller than a page.
func (s *formSheet) table(t *pica.Table, block, line int) ([]item, error) {
	grid, err := t.Columns(s.doc.Trailer.Width)
	if err != nil {
		return nil, err
	}
	spans, rows := grid.Spans(), t.Cells()
	// Boxes share the rule between them, which stands in a gap of one
	// cell: a wider gap, a fitted table's, goes to the box on its left.
	for i := range spans[1:] {
		spans[i].End = spans[i+1].Start - 1
	}
	cells := make([][]cell, len(rows))
	for i, r := range rows {
		for _, b := range r.Cells {
			c := cell{Cell: b, start: spans[b.First].Start, end: spans[b.Last].End, bold: r.Header || r.Total, sc: 1}
			if r.Note {
				c.sc = formNote
			}
			c.lines = s.cellLines(c)
			cells[i] = append(cells[i], c)
		}
	}
	// Heights in points: a row is as tall as the lines of its boxes
	// that run down no rows, padded. A box that runs down rows sets its
	// lines at the leading from the top of its first row, and when they
	// need more than its rows give, its last row grows by the
	// difference -- in the order of the row they end on, as tbl does.
	pad := s.ps * formPad
	tall := func(n int, sc float64) float64 { return float64(max(n, 1))*s.lead*sc + 2*pad }
	hp := make([]float64, len(rows))
	var runs []cell
	for i := range cells {
		sc := 1.0
		if rows[i].Note {
			sc = formNote
		}
		hp[i] = tall(1, sc)
		for _, c := range cells[i] {
			switch {
			case c.Rows == 1:
				hp[i] = max(hp[i], tall(len(c.lines), c.sc))
			case !c.Cont:
				runs = append(runs, c)
			}
		}
	}
	// down is the height of n rows from row i.
	down := func(i, n int) float64 {
		h := 0.0
		for _, x := range hp[i : i+n] {
			h += x
		}
		return h
	}
	slices.SortStableFunc(runs, func(a, b cell) int { return (a.Top + a.Rows) - (b.Top + b.Rows) })
	for _, c := range runs {
		if need := tall(len(c.lines), c.sc) - down(c.Top, c.Rows); need > 0 {
			hp[c.Top+c.Rows-1] += need
		}
	}
	nums := s.numCols(grid.Nums(), cells)

	var out []item
	for i := 0; i < len(rows); {
		// The rows a box runs down are one item, and so are rows whose
		// boxes overlap theirs.
		first, last := i, i
		for k := first; k <= last; k++ {
			for _, c := range cells[k] {
				last = max(last, c.Top+c.Rows-1)
			}
		}
		height := down(first, last-first+1)
		x0 := s.x(cells[first][0].start) - s.cw/2
		x1 := s.x(cells[first][len(cells[first])-1].end) + s.cw/2
		out = append(out, item{h: height, keep: rows[last].Header, block: block, line: line, x0: x0, x1: x1, draw: func(p *pdf.Page, y float64) {
			// Fills first, under every rule and letter: a box with a
			// background colour takes its tint, a header row's box
			// without one the header gray, each over its whole height
			// -- every row it runs down.
			top := y
			for k := first; k <= last; k++ {
				for _, c := range cells[k] {
					if c.Cont || (c.BG == 0 && !rows[k].Header) {
						continue
					}
					h := down(k, c.Rows)
					if c.BG != 0 {
						p.RGB(pica.Tint(uint8(c.BG)))
					} else {
						p.Gray(formShade)
					}
					l, r := s.x(c.start)-s.cw/2, s.x(c.end)+s.cw/2
					p.Fill(l, top-h, r-l, h)
				}
				top -= hp[k]
			}
			p.Gray(0)
			top = y
			for k := first; k <= last; k++ {
				s.drawRow(p, cells[k], top, hp[k], pad, rows[k].Note, nums)
				// The bottom of every box that ends on this row.
				p.StrokeGray(formGray)
				for _, c := range cells[k] {
					if k == c.Top+c.Rows-1 {
						p.Line(s.x(c.start)-s.cw/2, top-hp[k], s.x(c.end)+s.cw/2, top-hp[k], formRule)
					}
				}
				top -= hp[k]
			}
		}})
		i = last + 1
	}
	return out, nil
}

// numCol is an N column as the form sets it: tbl's geometry, and the
// width in points of the widest fraction its numbers set in the body
// face, the point onwards -- what tbl's metrics are on the mono grid,
// measured.
type numCol struct {
	tbl.Num
	frac float64
}

// numCols measures a table's N columns over the cells that stand in one
// alone, keyed by the grid column each starts at. A number sets with
// its point frac from the box's right edge; text that is no number sets
// right at the units position.
func (s *formSheet) numCols(nums []tbl.Num, cells [][]cell) map[int]numCol {
	out := map[int]numCol{}
	for _, n := range nums {
		out[n.Start] = numCol{Num: n}
	}
	for _, row := range cells {
		for _, c := range row {
			if c.Cont || c.Align != 'N' || !c.Single() {
				continue
			}
			n := out[c.start]
			if _, tail, ok := n.Split(c.Text); ok {
				n.frac = max(n.frac, pdf.Width(tail, s.face(c), s.ps*c.sc))
				out[c.start] = n
			}
		}
	}
	return out
}

// face is the face a cell sets in.
func (s *formSheet) face(c cell) pdf.Font {
	if c.bold {
		return s.bold
	}
	return s.body
}

// drawRow draws one row's text and its boxes' top and side rules; a
// continuing box draws no top and no text, since the row that began
// it set all of its lines from the box's top.
func (s *formSheet) drawRow(p *pdf.Page, cells []cell, top, height, pad float64, note bool, nums map[int]numCol) {
	p.StrokeGray(formGray)
	for _, c := range cells {
		l, r := s.x(c.start)-s.cw/2, s.x(c.end)+s.cw/2
		if !c.Cont {
			p.Line(l, top, r, top, formRule)
		}
		p.Line(l, top, l, top-height, formRule)
		p.Line(r, top, r, top-height, formRule)
	}
	for _, c := range cells {
		if c.Cont {
			continue
		}
		f, pt := s.face(c), s.ps*c.sc
		switch {
		case c.FG != 0:
			p.RGB(pica.Ink(uint8(c.FG)))
		case note:
			p.Gray(formNoteGray)
		}
		p.SetFont(f, pt)
		w := float64(c.end-c.start) * s.cw
		for n, t := range c.lines {
			x := s.x(c.start)
			switch tw := pdf.Width(t, f, pt); c.Align {
			case 'N':
				if c.Single() && len(c.lines) == 1 {
					// On the point: the integer part, or a word, ends
					// where the column's widest fraction begins, as
					// far as the box has room. Words that wrap set
					// right.
					n, whole := nums[c.start], t
					if in, tail, ok := n.Split(t); ok && tail != "" {
						whole = in
					}
					x += max(0, w-n.frac-pdf.Width(whole, f, pt))
					break
				}
				x += w - tw
			case 'R':
				x += w - tw
			case 'C':
				x += (w - tw) / 2
			}
			p.Text(x, s.baseline(top, pad, n, c.sc), t)
		}
		p.Gray(0)
	}
}

// cellLines breaks a cell's text at its box's width in the face and
// size it sets in, with pica's cell breaker: one line for a clip box,
// and for a number in an N box, which never breaks.
func (s *formSheet) cellLines(c cell) []string {
	if c.Text == "" {
		return nil
	}
	if _, _, num := tbl.SplitNumeric(c.Text); num && c.Align == 'N' {
		return []string{c.Text}
	}
	m := s.mb
	if c.bold {
		m = s.mbold
	}
	units := int(float64(c.end-c.start) * s.cw * 1000 / (s.ps * c.sc))
	return wrap.Flatten(pica.CellLines(c.Text, units, m, c.Clip))
}
