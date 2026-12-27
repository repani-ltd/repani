package raster

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

// Draft is a row being written: a producer puts text at columns, in
// any order, overwriting as it likes, and Row derives the canonical
// record, so that no producer computes segments or counts link
// columns. A Draft is not part of the format; it holds a glyph,
// colours and a target per column only until Row.
//
// It is also where the text rule is kept, the one rule that needs
// Unicode's tables: every code point one column wide, in NFC. The
// tables change between Unicode versions, so a decoder does not ask
// again and a row reads the same everywhere.
type Draft struct {
	columns [Width]column
}

// column is what a Draft holds of one column.
type column struct {
	glyph  rune
	fg, bg Color
	target string
}

// NewDraft returns a row of spaces on background bg, with no links.
func NewDraft(bg Color) *Draft {
	d := new(Draft)
	for i := range d.columns {
		d.columns[i] = column{glyph: ' ', bg: bg}
	}
	return d
}

// Columns returns the columns s takes once in NFC, one per code
// point, or, if a code point does not take exactly one, an error and
// the columns before it.
func Columns(s string) (int, error) {
	_, n, err := measure(s)
	return n, err
}

// measure returns s in NFC and the columns it takes.
func measure(s string) (text string, n int, err error) {
	text = norm.NFC.String(s)
	if n, err = checkText(text); err != nil {
		return text, n, err
	}
	n = 0
	for _, c := range text {
		if err := checkColumn(c); err != nil {
			return text, n, err
		}
		n++
	}
	return text, n, nil
}

// checkColumn reports whether c, no control character, takes exactly
// one column: no combining or zero-width code points, no line or
// paragraph separators, nothing East Asian wide or fullwidth.
func checkColumn(c rune) error {
	switch {
	case ' ' <= c && c <= '~', 0x370 <= c && c <= 0x3FF, 0x2500 <= c && c <= 0x259F:
		return nil // ASCII, Greek, boxes and blocks: most of any row, no table
	case unicode.In(c, unicode.Mn, unicode.Me, unicode.Cf):
		return fmt.Errorf("combining or zero-width code point %U", c)
	case c == '\u2028' || c == '\u2029':
		return fmt.Errorf("line or paragraph separator %U", c)
	}
	switch width.LookupRune(c).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return fmt.Errorf("wide code point %U", c)
	}
	return nil
}

// Put writes s in NFC from column col in foreground fg on background
// bg, linked to target ("" for none), and returns the column after
// it. Text that would run past the row, or a code point that does
// not take one column, is an error and writes nothing.
func (d *Draft) Put(col int, s string, fg, bg Color, target string) (int, error) {
	text, n, err := measure(s)
	if err != nil {
		return col, fmt.Errorf("raster: put %q: %w", s, err)
	}
	if col < 0 || col+n > Width {
		return col, fmt.Errorf("raster: put %q at column %d: past the row", s, col)
	}
	for _, r := range text {
		d.columns[col] = column{r, fg, bg, target}
		col++
	}
	return col, nil
}

// Row derives row index's record and checks it. A change of
// background or target starts a segment at its column; a change of
// foreground starts one at the glyph that shows it, the spaces
// before it staying with the glyphs before them. A link whose glyphs
// are in more than one foreground is an error, and so are a colour
// outside the palette and text that composes across two Puts.
func (d *Draft) Row(index int) (Row, error) {
	var (
		segs []Segment
		buf  [Width * utf8.UTFMax]byte
		text = buf[:0]
		seen bool // whether the last segment holds a glyph
	)
	for col, c := range d.columns {
		i := len(segs) - 1
		glyph := c.glyph != ' '
		joins := i >= 0 && c.bg == segs[i].BG && c.target == segs[i].Target
		if joins && glyph && seen && c.fg != segs[i].FG {
			if c.target != "" {
				return Row{}, fmt.Errorf("raster: row %d: link to %s at column %d: a link is one colour, not %s and %s", index, c.target, col, segs[i].FG, c.fg)
			}
			joins = false
		}
		if !joins {
			segs = append(segs, Segment{Start: col, BG: c.bg, Target: c.target})
			i, seen = i+1, false
		}
		if glyph && !seen {
			segs[i].FG, seen = c.fg, true
		}
		segs[i].End = col + 1
		text = utf8.AppendRune(text, c.glyph)
	}
	for _, s := range segs {
		if max(s.FG, s.BG) >= numColors {
			return Row{}, fmt.Errorf("raster: row %d: column %d: %s on %s is outside the palette", index, s.Start, s.FG, s.BG)
		}
	}
	whole := string(text)
	if !norm.NFC.IsNormalString(whole) {
		return Row{}, fmt.Errorf("raster: row %d: text not in NFC", index)
	}
	setText(segs, whole)
	r := Row{Index: index, Segments: segs}
	return r, r.Check()
}
