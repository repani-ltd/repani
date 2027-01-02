package tbl

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"repani.com/typeset/wrap"
)

// Role is what a row is. A DATA ROW is one with cells. A row without
// any is a Rule, or with no role a blank row, so the zero Row is blank.
type Role uint8

const (
	None   Role = iota // no prefix
	Header             // ^
	Total              // =
	Note               // ..
	Rule               // ---
)

// Cell is one cell of a data row: its content, its colours from a :
// mark (each half set or unset), and its link target from an @ mark
// ("" for none). Bold is for a program that builds cells, for a board:
// the language has no mark for it. Col is the source column the cell
// starts at, after its leading spaces, for errors a host reports later.
type Cell struct {
	Text   string
	Code   Code
	Bold   bool
	Target string
	Col    int
}

// Row is a parsed row line, and the source line it was read from.
type Row struct {
	Role  Role
	Cells []Cell
	Line  int
}

// trim trims spaces -- the breaker's breaking spaces, so a cell's
// words are the words the breaker sets -- from both ends of s and
// returns the trimmed string and the code points removed from its
// start.
func trim(s string) (string, int) {
	t := strings.TrimLeftFunc(s, wrap.IsBreakingSpace)
	lead := utf8.RuneCountInString(s[:len(s)-len(t)])
	return strings.TrimRightFunc(t, wrap.IsBreakingSpace), lead
}

// ParseRow reads a row's text, from source line line and column col.
func ParseRow(text string, line, col int) (Row, error) {
	r, err := parseRow(text, col)
	r.Line = line
	return r, onLine(err, line)
}

func parseRow(line string, col int) (Row, error) {
	t, lead := trim(line)
	switch t {
	case "":
		return Row{}, nil
	case "---":
		return Row{Role: Rule}, nil
	}
	col += lead
	var r Row
	switch {
	case strings.HasPrefix(t, ".."):
		r.Role, t, col = Note, t[2:], col+2
	case strings.HasPrefix(t, "="):
		r.Role, t, col = Total, t[1:], col+1
	case strings.HasPrefix(t, "^"):
		r.Role, t, col = Header, t[1:], col+1
	}
	for {
		i := strings.IndexByte(t, '|')
		part := t
		if i >= 0 {
			part = t[:i]
		}
		c, err := parseCell(part, col)
		if err != nil {
			return Row{}, err
		}
		r.Cells = append(r.Cells, c)
		if i < 0 {
			return r, nil
		}
		col += runes(t[:i+1])
		t = t[i+1:]
	}
}

// parseCell reads one cell's marks and content, s starting at source
// column col.
func parseCell(s string, col int) (Cell, error) {
	s, lead := trim(s)
	col += lead
	c := Cell{Col: col}
	var seenCode, seenLink bool
	for s != "" && (s[0] == ':' || s[0] == '@') {
		end := strings.IndexFunc(s, wrap.IsBreakingSpace)
		if end < 0 {
			end = len(s)
		}
		mark := s[:end]
		switch mark[0] {
		case ':':
			if seenCode {
				return Cell{}, errAt(0, col, ErrMark, "a second : in one cell")
			}
			code, err := parseCode(mark[1:], col+1)
			if err != nil {
				return Cell{}, err
			}
			c.Code, seenCode = code, true
		case '@':
			if seenLink {
				return Cell{}, errAt(0, col, ErrMark, "a second @ in one cell")
			}
			if err := checkTarget(mark[1:], col+1); err != nil {
				return Cell{}, err
			}
			c.Target, seenLink = mark[1:], true
		}
		col += runes(mark)
		s = s[end:]
		var skip int
		s, skip = trim(s)
		col += skip
	}
	text, err := content(s)
	if err != nil {
		return Cell{}, errAt(0, col, ErrText, "%v", err)
	}
	c.Text = text
	return c, nil
}

// content is s as a cell holds it: in NFC, its spaces collapsed as the
// breaker splits words, so a clipped, a numeric and a wrapped cell show
// the same text; and every code point one column, so a box is as wide as
// its text.
func content(s string) (string, error) {
	if plain(s) {
		return s, nil
	}
	s = strings.Join(wrap.Fields(norm.NFC.String(s)), " ")
	return s, checkColumns(s)
}

// plain reports whether s is ASCII words with one space between them,
// which content leaves as it is.
func plain(s string) bool {
	last := byte(' ')
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' || s[i] == ' ' && last == ' ' {
			return false
		}
		last = s[i]
	}
	return last != ' '
}

// checkTarget reports whether t, starting at source column col, is a
// link target, at the column where it goes wrong.
func checkTarget(t string, col int) error {
	if t == "" {
		return errAt(0, col, ErrTarget, "@ with no target")
	}
	if at, err := checkURI(t); err != nil {
		return errAt(0, col+runes(t[:at]), ErrTarget, "%v", err)
	}
	return nil
}
