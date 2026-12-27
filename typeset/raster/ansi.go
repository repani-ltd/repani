package raster

import (
	"fmt"
	"strings"
)

// ANSI returns the row for a terminal, to look at a page without a
// renderer: the palette is the terminal's own eight colours in the
// same order, and a link is underlined.
func (r Row) ANSI() string {
	var b strings.Builder
	for _, s := range r.Segments {
		b.WriteString("\x1b[0") // every segment from the terminal's defaults
		if c := s.FG.Drawn(); c != Default {
			fmt.Fprintf(&b, ";%d", 30+c)
		}
		if c := s.BG.Drawn(); c != Default {
			fmt.Fprintf(&b, ";%d", 40+c)
		}
		if s.IsLink() {
			b.WriteString(";4")
		}
		b.WriteString("m" + s.Text)
	}
	return b.String() + "\x1b[0m"
}
