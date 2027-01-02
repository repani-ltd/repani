package tbl

import (
	"errors"
	"strings"

	"repani.com/typeset/raster"
)

// Set lays table t out on board b's width and sets its rows below those
// b has (SPEC.t, Setting on a raster). role is what its rows of cells
// are on the board, which a table cannot know of itself: raster.Text, or
// raster.Title or raster.Footer for the table that opens or closes it.
// Header rows, rules and blank rows are what they are.
//
// It is how a program with values to show makes a board: it builds the
// rows from Cells, whose text is only text, so a value holding a | or
// starting with an @ is shown and never read. What the board says of
// itself, its width, language and times, are b's own fields. On an error
// b is as it was.
func Set(b *raster.Board, role raster.Role, t *Table) error {
	_, laid, err := t.Layout(int(b.Width))
	if err != nil {
		return err
	}
	had := len(b.Rows)
	for k, e := range t.entries {
		if err := set(b, role, laid[k]); err != nil {
			b.Rows = b.Rows[:had]
			return errAt(e.row.Line, 1, ErrBoard, "%v", err)
		}
	}
	return nil
}

// set sets a laid-out row: a data row's lines, or a rule or a blank row.
func set(b *raster.Board, role raster.Role, lr LaidRow) error {
	switch {
	case lr.Role == Rule:
		return b.Add(raster.Row{Role: raster.Rule})
	case lr.Role == Note:
		return errors.New("a note row, which a board has no role for")
	case lr.Role == Header && len(lr.Boxes) == 1:
		role = raster.Heading // one cell across the row labels no column
	case lr.Role == Header:
		role = raster.Labels
	}
	if len(lr.Lines) == 0 {
		return b.Add(raster.Row{}) // blank
	}
	for _, line := range lr.Lines {
		if err := b.Add(raster.Row{Role: role, Segments: segments(line, lr.BG, int(b.Width))}); err != nil {
			return err
		}
	}
	return nil
}

// segments is a line of boxes as a row's segments, what no box covers
// being spaces on ground. A no-break space, which has done its work in
// the layout, is a space.
func segments(line []Placed, ground raster.Color, width int) []raster.Segment {
	out := make([]raster.Segment, 0, 2*len(line)+1)
	col := 0
	to := func(end int) {
		if end > col {
			out = append(out, raster.Segment{Text: strings.Repeat(" ", end-col), BG: ground})
		}
	}
	for _, p := range line {
		to(p.Start)
		s := p.Segment
		s.Text = strings.ReplaceAll(s.Text, "\u00a0", " ")
		out, col = append(out, s), p.End
	}
	to(width)
	return out
}
