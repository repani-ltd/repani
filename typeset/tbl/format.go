package tbl

import (
	"strconv"
	"strings"

	"repani.com/typeset/wrap"
)

// Column is one column of a resolved format.
type Column struct {
	Width int  // in code points; 0 for the auto column, and for every column of a fitted format
	Auto  bool // the * column, which takes what the others leave
	Align byte // L, R, C, N, P, S or ^
	Clip  bool // "!": clip instead of wrapping
	Code  Code // the column's colours, each half set or unset
}

// Format is a resolved format: what every row under it is laid out
// by. A relative format resolves to its full format with its changes
// applied, so a Format never refers to another. A full format that
// names no widths is fitted: its columns take theirs from the table's
// cells. Line and Col are where its spec was written, for the error
// when its columns do not fit.
type Format struct {
	Row       Code // the row code
	Narrow    int  // the narrowing width, 0 for none
	Cols      []Column
	Line, Col int
}

// clone returns f with its own Cols.
func (f Format) clone() Format {
	f.Cols = append([]Column(nil), f.Cols...)
	return f
}

// fitted reports whether f's columns take their widths from the cells.
func (f Format) fitted() bool { return f.Cols[0].Width == 0 && !f.Cols[0].Auto }

// Formats keeps the last full format and resolves each format line
// against it. The zero Formats has none.
type Formats struct {
	full *Format
}

// token is one space-separated token of a spec and the source column
// of its first code point.
type token struct {
	s   string
	col int
}

// tokens splits s, starting at source column col, at spaces -- the
// breaker's breaking spaces, as cells are trimmed.
func tokens(s string, col int) []token {
	var out []token
	start, startCol := -1, 0
	c := col
	for i, r := range s {
		if wrap.IsBreakingSpace(r) {
			if start >= 0 {
				out = append(out, token{s[start:i], startCol})
				start = -1
			}
		} else if start < 0 {
			start, startCol = i, c
		}
		c++
	}
	if start >= 0 {
		out = append(out, token{s[start:], startCol})
	}
	return out
}

// colToken is a column token as written.
type colToken struct {
	hasWidth bool
	width    int
	auto     bool
	align    byte
	code     Code
	clip     bool
	col      int
}

// Apply reads a format line's spec, from source line line and column
// col, and returns the format it resolves to and whether it is full.
// A full format becomes the one later relative formats resolve
// against.
func (f *Formats) Apply(spec string, line, col int) (Format, bool, error) {
	fm, full, err := f.apply(spec, col)
	fm.Line, fm.Col = line, col
	return fm, full, onLine(err, line)
}

func (f *Formats) apply(spec string, col int) (Format, bool, error) {
	var (
		row               Code
		narrow, narrowCol int
		cols              []colToken
	)
	toks := tokens(spec, col)
	for i, t := range toks {
		b := t.s[0]
		switch {
		case b == '/' || (b >= 'a' && b <= 'z'):
			if i != 0 {
				return Format{}, false, errAt(0, t.col, ErrToken, "row code %q must be the first token", t.s)
			}
			c, err := parseCode(t.s, t.col)
			if err != nil {
				return Format{}, false, err
			}
			row = c
		case isDigits(t.s):
			if narrow != 0 || len(cols) > 0 {
				return Format{}, false, errAt(0, t.col, ErrToken, "narrowing %s must come once, before the columns", t.s)
			}
			n, err := strconv.Atoi(t.s)
			if err != nil || n < 1 {
				return Format{}, false, errAt(0, t.col, ErrToken, "narrowing %s is not a positive width", t.s)
			}
			narrow, narrowCol = n, t.col
		case b == '*' || b == '^' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z'):
			ct, err := parseColumn(t)
			if err != nil {
				return Format{}, false, err
			}
			cols = append(cols, ct)
		default:
			return Format{}, false, errAt(0, t.col, ErrToken, "%s does not begin a token", quote(t.s, 0))
		}
	}

	widths := 0
	for _, c := range cols {
		if c.hasWidth {
			widths++
		}
	}
	if widths > 0 && widths < len(cols) {
		for _, c := range cols {
			if c.hasWidth != cols[0].hasWidth {
				return Format{}, false, errAt(0, c.col, ErrMixedWidths, "a full format gives every column a width, a relative one none")
			}
		}
	}
	for i, c := range cols {
		switch c.align {
		case 'S':
			switch {
			case i == 0:
				return Format{}, false, errAt(0, c.col, ErrSpan, "S joins the column on its left, and the first has none")
			case cols[i-1].align == '^':
				return Format{}, false, errAt(0, c.col, ErrSpan, "S joins the column on its left, and a ^ column is no cell of the row")
			case c.code.HasFG || c.code.HasBG || c.clip:
				return Format{}, false, errAt(0, c.col, ErrSpan, "S takes the style of the column it joins, so it carries no code or !")
			}
		case '^':
			switch {
			case c.hasWidth || f.full == nil:
				return Format{}, false, errAt(0, c.col, ErrContinue, "^ continues the box above, so it belongs in a relative format")
			case c.code.HasFG || c.code.HasBG || c.clip:
				return Format{}, false, errAt(0, c.col, ErrContinue, "^ takes the style of the box it continues, so it carries no code or !")
			}
		}
	}

	// Widths on every column make a full format, and so do columns
	// without any when there is no full format to be relative to.
	if len(cols) > 0 && (widths == len(cols) || f.full == nil) {
		fm := Format{Row: row, Narrow: narrow}
		auto := false
		for _, c := range cols {
			if c.auto {
				if auto {
					return Format{}, false, errAt(0, c.col, ErrAuto, "one column takes the rest")
				}
				auto = true
			}
			fm.Cols = append(fm.Cols, Column{Width: c.width, Auto: c.auto, Align: c.align, Clip: c.clip, Code: c.code})
		}
		full := fm.clone()
		f.full = &full
		return fm, true, nil
	}

	switch {
	case f.full == nil:
		return Format{}, false, errAt(0, col, ErrNoFull, "a format without columns is the last full format again, and none came before")
	case narrow != 0:
		return Format{}, false, errAt(0, narrowCol, ErrNarrowRelative, "the narrowing belongs to the full format")
	case len(cols) != 0 && len(cols) != len(f.full.Cols):
		return Format{}, false, errAt(0, cols[0].col, ErrColumnCount, "%d columns where the full format has %d; list every column or none", len(cols), len(f.full.Cols))
	}
	fm := f.full.clone()
	fm.Row = row.Over(f.full.Row)
	for i, c := range cols {
		fc := &fm.Cols[i]
		fc.Align, fc.Clip = c.align, c.clip
		fc.Code = c.code.Over(fc.Code)
	}
	if len(cols) > 0 && len(groups(fm)) == 0 {
		return Format{}, false, errAt(0, cols[0].col, ErrContinue, "a format of ^ columns alone leaves a row no cell")
	}
	return fm, false, nil
}

// parseColumn reads a column token: [width] align [code] ["!"].
func parseColumn(t token) (colToken, error) {
	ct := colToken{col: t.col}
	s := t.s
	i := 0
	switch {
	case s[0] == '*':
		ct.hasWidth, ct.auto = true, true
		i = 1
	case s[0] >= '0' && s[0] <= '9':
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[:i])
		if err != nil || n < 1 {
			return ct, errAt(0, t.col, ErrToken, "width %s is not a positive width", s[:i])
		}
		ct.hasWidth, ct.width = true, n
	}
	if i == len(s) || !isAlign(s[i]) {
		at := t.col + runes(s[:i])
		if i == len(s) {
			return ct, errAt(0, at, ErrToken, "%q has no alignment (L R C N P S ^)", s)
		}
		return ct, errAt(0, at, ErrToken, "%s is not an alignment (L R C N P S ^)", quote(s, i))
	}
	ct.align = s[i]
	i++
	rest := s[i:]
	if n := len(rest); n > 0 && rest[n-1] == '!' {
		ct.clip = true
		rest = rest[:n-1]
	}
	if rest != "" {
		if j := strings.IndexByte(rest, '!'); j >= 0 {
			return ct, errAt(0, t.col+runes(s[:i+j]), ErrToken, "! must end the token")
		}
		c, err := parseCode(rest, t.col+runes(s[:i]))
		if err != nil {
			return ct, err
		}
		ct.code = c
	}
	return ct, nil
}

func isAlign(b byte) bool {
	switch b {
	case 'L', 'R', 'C', 'N', 'P', 'S', '^':
		return true
	}
	return false
}

func isDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
