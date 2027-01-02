package tbl

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
	"repani.com/typeset/raster"
)

// checkColumns reports whether every code point of s, in NFC, takes one
// column of a grid: no control characters, no combining or zero-width
// code points, no line or paragraph separators, nothing East Asian wide
// or fullwidth. A raster board holds fewer still (raster.Has), which Set
// sees to.
func checkColumns(s string) error {
	for i, c := range s {
		switch {
		case ' ' <= c && c <= '~', 0x370 <= c && c <= 0x3FF, 0x2500 <= c && c <= 0x259F:
			continue // ASCII, Greek, boxes and blocks: most of any cell, no table
		case c == utf8.RuneError:
			if _, size := utf8.DecodeRuneInString(s[i:]); size == 1 {
				return fmt.Errorf("invalid UTF-8")
			}
		case unicode.IsControl(c):
			return fmt.Errorf("control character %U", c)
		case unicode.In(c, unicode.Mn, unicode.Me, unicode.Cf):
			return fmt.Errorf("combining or zero-width code point %U", c)
		case c == '\u2028' || c == '\u2029':
			return fmt.Errorf("line or paragraph separator %U", c)
		}
		switch width.LookupRune(c).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			return fmt.Errorf("wide code point %U", c)
		}
	}
	return nil
}

// checkURI reports whether t is a URI reference as RFC 3986 writes it,
// in ASCII from its unreserved and reserved sets, anything else
// percent-encoded, and at most as long as a board's link. On an error,
// at is the byte of t where it goes wrong.
func checkURI(t string) (at int, err error) {
	if len(t) > raster.MaxTarget {
		return 0, fmt.Errorf("%d bytes, more than %d", len(t), raster.MaxTarget)
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch {
		case c == '%':
			if i+2 >= len(t) || !isHex(t[i+1]) || !isHex(t[i+2]) {
				return i, fmt.Errorf("%% not followed by two hex digits")
			}
			i += 2
		case !isURIChar(c):
			r, _ := utf8.DecodeRuneInString(t[i:])
			return i, fmt.Errorf("%q is not allowed in a URI reference; percent-encode it", r)
		}
	}
	return 0, nil
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// isURIChar reports whether c is in RFC 3986's unreserved or reserved
// sets.
func isURIChar(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		strings.IndexByte("-._~:/?#[]@!$&'()*+,;=", c) >= 0
}
