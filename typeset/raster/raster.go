package raster

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxRows is the most rows a board can have.
const MaxRows = 255

// MaxTarget is the longest link target, in bytes.
const MaxTarget = 255

// Color is one of the eight colours. Default is the theme's text
// colour as a foreground and the board's background as a ground.
type Color uint8

const (
	Default Color = iota
	Red
	Green
	Yellow
	Blue
	Magenta
	Cyan
	White
)

var colorNames = [...]string{"default", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

func (c Color) String() string { return name(colorNames[:], "Color", uint8(c)) }

// Role says what a row is.
type Role uint8

const (
	Text    Role = iota // an ordinary row
	Title               // the board's title
	Heading             // the title of a section
	Labels              // the names of the columns below
	Footer              // the board's closing row
	Rule                // a line across the board; it has no segments
)

var roleNames = [...]string{"text", "title", "heading", "labels", "footer", "rule"}

func (r Role) String() string { return name(roleNames[:], "Role", uint8(r)) }

// Language is the language a board is in.
type Language uint8

const (
	NotStated Language = iota
	English
	Greek
	Italian
)

var languageNames = [...]string{"not stated", "English", "Greek", "Italian"}

func (l Language) String() string { return name(languageNames[:], "Language", uint8(l)) }

func name(names []string, kind string, i uint8) string {
	if int(i) < len(names) {
		return names[i]
	}
	return fmt.Sprintf("%s(%d)", kind, i)
}

// Segment is a piece of a row in one style, and a link unless Target
// is "". BG is its ground.
type Segment struct {
	Text   string
	FG, BG Color
	Bold   bool
	Target string
}

// Len is the number of columns s takes, one a code point.
func (s Segment) Len() int { return utf8.RuneCountInString(s.Text) }

// Row is a row of a board: its role, and its segments from column 0.
type Row struct {
	Role     Role
	Segments []Segment
}

// Board is what a header states, and the rows from the top: row 1 of
// the format is Rows[0]. The height is the number of rows.
type Board struct {
	Width    uint8
	Language Language
	AsOf     uint32 // Unix time the data is from; 0 not stated
	ValidFor uint16 // minutes from AsOf; 0 not stated
	Rows     []Row
}

// Add puts a row below the others, in the one form a writer sends. What
// a writer may not send is an error, and adds nothing.
func (b *Board) Add(r Row) error {
	if len(b.Rows) == MaxRows {
		return fmt.Errorf("raster: more than %d rows", MaxRows)
	}
	r, err := r.form(int(b.Width))
	if err != nil {
		return fmt.Errorf("raster: row %d: %w", len(b.Rows)+1, err)
	}
	b.Rows = append(b.Rows, r)
	return nil
}

// Shown returns what a screen shows of Rows[i]: segments that fill the
// width exactly, the last one cut where the row is longer, and spaces on
// its ground after it where the row is shorter. A rule has none.
func (b *Board) Shown(i int) []Segment {
	r, left := b.Rows[i], int(b.Width)
	if r.Role == Rule {
		return nil
	}
	var out []Segment
	var ground Color
	for _, s := range r.Segments {
		if left == 0 {
			return out
		}
		s.Text = first(s.Text, left)
		left -= s.Len()
		out, ground = append(out, s), s.BG
	}
	if left > 0 {
		out = append(out, Segment{Text: strings.Repeat(" ", left), BG: ground})
	}
	return out
}

// Line returns the text Shown has, for a log or a test.
func (b *Board) Line(i int) string {
	var s strings.Builder
	for _, g := range b.Shown(i) {
		s.WriteString(g.Text)
	}
	return s.String()
}

// ANSI returns the board for a terminal, to look at one without a
// renderer: the colours are the terminal's own eight, and a link is
// underlined.
func (b *Board) ANSI() string {
	var out strings.Builder
	for i, r := range b.Rows {
		if r.Role == Rule {
			out.WriteString(strings.Repeat("─", int(b.Width)))
		}
		for _, s := range b.Shown(i) {
			out.WriteString("\x1b[0") // every segment from the terminal's defaults
			if s.Bold {
				out.WriteString(";1")
			}
			if s.Target != "" {
				out.WriteString(";4")
			}
			if s.FG != Default {
				fmt.Fprintf(&out, ";%d", 30+s.FG)
			}
			if s.BG != Default {
				fmt.Fprintf(&out, ";%d", 40+s.BG)
			}
			out.WriteString("m" + s.Text + "\x1b[0m")
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// first returns the first n code points of s, or s if it has fewer.
func first(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
