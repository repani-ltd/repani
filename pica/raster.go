// The raster writer: sets a Doc on a raster board (typeset/raster,
// RASTER.t), for a screen. Like HTML and unlike the text page it is no
// markup, so it sets what the marks mean: roles, colours, bold and
// links.
package pica

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"repani.com/typeset/raster"
	"repani.com/typeset/tbl"
	"repani.com/typeset/wrap"
	"repani.com/typeset/wrap/hyphen"
)

// What a board cannot hold of a document Parse accepts.
var (
	ErrRasterChar   = errors.New("pica: a character no raster has")
	ErrRasterTarget = errors.New("pica: a link's URL is too long for a raster")
	ErrRasterRows   = errors.New("pica: more rows than a raster has")
)

// Every width Parse accepts is one a board can have.
const _ = uint8(maxWidth)

// rasterTurn ends a piece of a verbatim line that goes on beneath it, as
// Turn does on a page: Turn is not one of a board's characters.
const rasterTurn = "→"

// Raster sets the document on a board of its own Trailer.Width, one row a
// line, its lines broken as the text page's are. The title is a bar,
// white on blue; a heading is cyan, a section's bold; a term's label,
// emphasis and a total row are bold; a table's labels are cyan, and its
// colours are its own; a .link is a link; the rights notice is the
// footer. Dashes and quotation marks are set as HTML has them (Typeset).
//
// The board's language and times are left unstated, as the document says
// nothing of them: they are the caller's to fill in. A character that is
// not one of a board's, a URL over its 255 bytes, and a document over its
// 255 rows are errors: ErrRasterChar, ErrRasterTarget, ErrRasterRows.
func (d *Doc) Raster() (*raster.Board, error) {
	d = d.Typeset()
	if err := d.rasterFault(); err != nil {
		return nil, err
	}
	width := d.Trailer.Width
	rows := rasterLines(raster.Title, foldText(d.Title, width), raster.Segment{FG: raster.White, BG: raster.Blue})
	if bl := d.Byline(); bl != "" {
		rows = append(rows, rasterLines(raster.Text, foldText(bl, width), raster.Segment{})...)
	}
	over := "" // where the first row past a board's last is
	for _, b := range d.Blocks {
		if !b.Tight {
			rows = append(rows, raster.Row{})
		}
		set, err := rasterBlock(b, width)
		if err != nil {
			return nil, err
		}
		if rows = append(rows, set...); over == "" && len(rows) > raster.MaxRows {
			over = fmt.Sprintf("the block at line %d", b.Line)
		}
	}
	if d.Rights != "" {
		rows = append(append(rows, raster.Row{}), rasterLines(raster.Footer, foldText(d.Rights, width), raster.Segment{})...)
	}
	if len(rows) > raster.MaxRows {
		if over == "" {
			over = ".rights"
		}
		return nil, fmt.Errorf("%w: %d, and %s passes row %d", ErrRasterRows, len(rows), over, raster.MaxRows)
	}
	board := &raster.Board{Width: uint8(width)}
	for _, r := range rows {
		for i := range r.Segments {
			r.Segments[i].Text = strings.Map(rasterSpace, r.Segments[i].Text)
		}
		if err := board.Add(r); err != nil {
			return nil, fmt.Errorf("pica: %w", err)
		}
	}
	return board, nil
}

// rasterSpace is r, or a space for any other kind of one: a no-break
// space has done its work once the lines are broken.
func rasterSpace(r rune) rune {
	if unicode.IsSpace(r) {
		return ' '
	}
	return r
}

// rasterFault finds what of the document no board can hold, where its
// source has it: a character, or a link's URL.
func (d *Doc) rasterFault() error {
	var fault error // the first
	check := func(where, s string) {
		for _, c := range s {
			if fault == nil && !raster.Has(rasterSpace(c)) {
				fault = fmt.Errorf("%w: %q, %U (%s)", ErrRasterChar, c, c, where)
			}
		}
	}
	check("in the title", d.Title)
	check("in .by or .date", d.Byline())
	check("in .rights", d.Rights)
	for _, b := range d.Blocks {
		at := fmt.Sprintf("line %d", b.Line)
		switch b.Kind {
		case LinkBlk:
			check(at, linkText(b))
			if n := len(rasterTarget(b.Text)); fault == nil && n > raster.MaxTarget {
				fault = fmt.Errorf("%w: %d bytes, percent-encoded, and %d is the most (%s)", ErrRasterTarget, n, raster.MaxTarget, at)
			}
		case PreBlk:
			for i, s := range b.Lines {
				check(fmt.Sprintf("line %d", b.Line+1+i), s)
			}
		case TableBlk:
			for _, r := range b.Table.tt.Rows() {
				for _, c := range r.Cells {
					check(fmt.Sprintf("line %d", r.Line), c.Text)
				}
			}
		default:
			check(at, b.Text+b.Label+b.Attrib)
		}
	}
	return fault
}

// rasterLines is lines as rows of a role, each one segment of style.
func rasterLines(role raster.Role, lines []string, style raster.Segment) []raster.Row {
	rows := make([]raster.Row, len(lines))
	for i, ln := range lines {
		style.Text = ln
		rows[i] = raster.Row{Role: role, Segments: []raster.Segment{style}}
	}
	return rows
}

// rasterBlock is one block's rows.
func rasterBlock(b Block, width int) ([]raster.Row, error) {
	switch b.Kind {
	case HeadingBlk:
		return rasterLines(raster.Heading, foldText(b.Text, width), raster.Segment{FG: raster.Cyan, Bold: b.Level == 1}), nil

	case ParaBlk, QuoteBlk, ItemBlk, TermBlk:
		return rasterProse(b, width), nil

	case RuleBlk:
		return []raster.Row{{Role: raster.Rule}}, nil

	case LinkBlk:
		return rasterLines(raster.Text, foldText(linkText(b), width), raster.Segment{Target: rasterTarget(b.Text)}), nil

	case TableBlk:
		return b.Table.raster(width)

	case PreBlk:
		// rasterFault has refused a Turn of the source's own.
		lines := TurnLines(b.Lines, width)
		for i, ln := range lines {
			lines[i] = strings.Replace(ln, Turn, rasterTurn, 1)
		}
		return rasterLines(raster.Text, lines, raster.Segment{}), nil

	default:
		panic(fmt.Sprintf("pica: unknown block kind %d", b.Kind))
	}
}

// linkText is what a .link shows: its title, or its URL.
func linkText(b Block) string {
	if b.Label != "" {
		return b.Label
	}
	return b.Text
}

// rasterTarget is a URL as a board's link holds it: every byte but the
// printing ones of ASCII percent-encoded.
func rasterTarget(url string) string {
	var b strings.Builder
	for i := range len(url) {
		if c := url[i]; '!' <= c && c <= '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// rasterProse is a prose block's rows, laid as LayProse lays it, but that
// the marks of its emphasis take no columns.
func rasterProse(b Block, width int) []raster.Row {
	marked := emphSegments(b.Text)
	// The glyphs in order, as the lines will have them, and which are
	// emphasized.
	var glyphs []rune
	var strong []bool
	b.Text = ""
	for _, sg := range marked {
		b.Text += sg.Text
		for _, r := range sg.Text {
			if !wrap.IsBreakingSpace(r) {
				glyphs, strong = append(glyphs, r), append(strong, sg.Emph)
			}
		}
	}
	lp := LayProse(b, width)
	rows := rasterLines(raster.Text, lp.Head, raster.Segment{Bold: true})
	p, bold := 0, false
	for i, ln := range lp.Lines {
		label := b.Kind == TermBlk && i == 0 && lp.Head == nil
		segs := []raster.Segment{{Text: lp.Prefix[i], Bold: label}}
		from := 0
		for k, r := range ln {
			// What is not the next glyph is a space or a hyphen of the
			// breaker's, and goes with what stands before it.
			if p < len(glyphs) && glyphs[p] == r {
				if strong[p] != bold {
					segs = append(segs, raster.Segment{Text: ln[from:k], Bold: bold})
					from, bold = k, strong[p]
				}
				p++
			}
		}
		segs = append(segs, raster.Segment{Text: ln[from:], Bold: bold})
		rows = append(rows, raster.Row{Segments: segs})
	}
	for i, ln := range lp.Tail {
		if i == 0 { // the typescript's dash, its columns kept
			ln = strings.Replace(ln, "--", " —", 1)
		}
		rows = append(rows, raster.Row{Segments: []raster.Segment{{Text: ln}}})
	}
	return rows
}

// raster is a table's rows on a board. It is tbl.Set but for what pica
// has and a board has no role for: a note, which is a row of text, and a
// total, which is bold under a rule -- one the whole width across, so none
// where a box runs down through it. A header's role needs no rule.
func (t *Table) raster(width int) ([]raster.Row, error) {
	tt := tbl.Table{Hyphenator: hyphen.Default}
	for i, row := range t.tt.Rows() {
		cells := slices.Clone(row.Cells)
		for _, b := range t.tt.Boxes(i) {
			if b.Cont {
				continue
			}
			c := &cells[b.Cell]
			c.Text, c.Bold = t.text(row, b), row.Role == tbl.Total
			if row.Role == tbl.Header && b.FG == raster.Default && b.BG == raster.Default {
				c.Code = tbl.Code{FG: raster.Cyan, HasFG: true}
			}
		}
		row.Cells = cells
		if err := tt.Add(t.tt.Format(i), row); err != nil {
			return nil, fmt.Errorf("pica: %w", err)
		}
	}
	_, laid, err := tt.Layout(width)
	if err != nil {
		return nil, fmt.Errorf("pica: %w", err)
	}
	var rows []raster.Row
	for _, lr := range laid {
		role := raster.Text
		switch {
		case lr.Role == tbl.Header && len(lr.Boxes) == 1:
			role = raster.Heading // one cell across the row labels no column
		case lr.Role == tbl.Header:
			role = raster.Labels
		case lr.Role == tbl.Total && !slices.ContainsFunc(lr.Boxes, func(b tbl.RowBox) bool { return b.Cont }):
			rows = append(rows, raster.Row{Role: raster.Rule})
		}
		for _, line := range lr.Lines {
			var segs []raster.Segment
			col := 0
			ground := func(end int) { // what no box covers
				segs = append(segs, raster.Segment{Text: strings.Repeat(" ", end-col), BG: lr.BG})
			}
			for _, p := range line {
				ground(p.Start)
				segs, col = append(segs, p.Segment), p.End
			}
			ground(width)
			rows = append(rows, raster.Row{Role: role, Segments: segs})
		}
	}
	return rows, nil
}
