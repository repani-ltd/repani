package tbl

import (
	"strings"

	"repani.com/typeset/raster"
)

// Set lays table t out on raster's forty columns and sets its rows
// below page p's (SPEC.t, Setting on a raster). It is how a program
// with values to show makes a page: it builds the rows from Cells,
// whose text is only text, so a value holding a | or starting with an
// @ is shown and never read. On an error p may hold some of the rows.
func Set(p *raster.Page, t *Table) error {
	_, laid, err := t.Layout(raster.Width)
	if err != nil {
		return err
	}
	for k, e := range t.entries {
		if err := set(p, e.row.Line, laid[k]); err != nil {
			return err
		}
	}
	return nil
}

// set sets a laid-out row, from source line n: a data row's lines, or
// a rule or a blank row.
func set(p *raster.Page, n int, lr LaidRow) error {
	switch {
	case lr.Kind == Blank:
		return add(p, n, raster.Blank(p.Height()), nil)
	case lr.Kind == Rule:
		return add(p, n, raster.Row{Index: p.Height(), Segments: rule}, nil)
	case lr.Role == Note:
		return errAt(n, 1, ErrPage, "a note row, which a raster has no role for")
	}
	role := roles[lr.Role]
	if role == raster.Header && len(lr.Boxes) == 1 {
		role = raster.Heading // one cell across the row labels no column
	}
	for _, line := range lr.Lines {
		d := raster.NewDraft(lr.BG)
		for _, b := range line {
			if _, err := d.Put(b.Start, b.Text, b.FG, b.BG, b.Target); err != nil {
				return &Error{Line: n, Col: 1, Err: err}
			}
		}
		row, err := d.Row(p.Height())
		row.Role = role
		if err := add(p, n, row, err); err != nil {
			return err
		}
	}
	return nil
}

// add sets the page's next row, from source line n, unless err says
// it could not be drafted.
func add(p *raster.Page, n int, row raster.Row, err error) error {
	switch {
	case p.Height() > raster.MaxRow:
		return errAt(n, 1, ErrPage, "more than %d rows", raster.MaxRow+1)
	case err == nil:
		err = p.Apply(row)
	}
	if err != nil {
		return &Error{Line: n, Col: 1, Err: err}
	}
	return nil
}

// rule is a rule row's one segment.
var rule = []raster.Segment{{End: raster.Width, Text: strings.Repeat("─", raster.Width)}}

// roles maps a data row's role to its raster role; a note has none.
var roles = map[Role]raster.Role{None: raster.None, Header: raster.Header, Total: raster.Total}
