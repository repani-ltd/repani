// Quotation marks: the typescript's two straight marks, as a printer
// sets them. Documented in doc.go.
package pica

import (
	"strings"
	"unicode"
)

// curled is s with its straight quotation marks and apostrophes curled,
// rune for rune. A mark opens before a word and closes or elides after
// one; a single mark that nothing later closes is an apostrophe
// ("'twas"), and one after a digit with nothing open is a measure's
// (5'10"), left straight. So is every mark between two backticks, which
// hold what a reader may copy.
func curled(s string) string {
	if !strings.ContainsAny(s, `"'`) {
		return s
	}
	r := []rune(s)
	at := func(i int) rune {
		if i < 0 || i >= len(r) {
			return 0
		}
		return r[i]
	}
	word := func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }
	blank := func(c rune) bool { return c == 0 || unicode.IsSpace(c) }
	// The last backtick, and the last single mark that could close a
	// quotation: one after a printing rune and before no word.
	tick, closer := -1, -1
	for i, c := range r {
		if c == '`' {
			tick = i
		}
		if c == '\'' && !blank(at(i-1)) && !word(at(i+1)) {
			closer = i
		}
	}
	single, double := false, false // a quotation is open
	prev := rune(0)                // the rune before, but for an emphasis marker
	for i := 0; i < len(r); i++ {
		if r[i] == '`' && i < tick {
			for i++; r[i] != '`'; i++ {
			}
		}
		next := at(i + 1)
		starts := !blank(next) && (blank(prev) || unicode.In(prev, unicode.Ps, unicode.Pi, unicode.Pd))
		switch r[i] {
		case '"':
			switch {
			case double && prev == '“', !starts && double:
				r[i], double = '”', false
			case starts:
				r[i], double = '“', true
			case !unicode.IsDigit(prev):
				r[i] = '”'
			}
		case '\'':
			switch {
			case starts && !single && i+1 < closer:
				r[i], single = '‘', true
			case single || !unicode.IsDigit(prev) || unicode.IsLetter(next):
				r[i] = '’'
				single = single && word(next)
			}
		}
		if r[i] != '_' {
			prev = r[i]
		}
	}
	return string(r)
}
