// Package hyphen finds where words may be hyphenated: Knuth-Liang
// patterns, TeX's pattern files for English and Greek embedded at
// compile time. It is the heavy half of typeset/wrap, kept apart so
// that a program which breaks lines without hyphenation links
// neither the patterns nor this code: Default satisfies
// wrap.Hyphenator, and only a caller that passes it pays for it.
// The algorithm and its fragment guards are described at Hyphenate.
package hyphen

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
	"unicode"
)

//go:embed patterns/en.txt
var patternsEN string

//go:embed patterns/el.txt
var patternsEL string

// Patterns is a set of hyphenation patterns, compiled on first use
// into a trie; its node 0 is the root, and so no node's child.
type Patterns struct {
	sets     []*string // by address, so that a program without Default links none
	once     sync.Once
	trie     []node
	patterns []string // as written, digits and all; patterns[0] is ""
}

// node is one rune of a pattern: the first of the runes that may follow
// it, the next of the runes that may stand in its place, and the pattern
// that ends here -- each an index, 0 for none.
type node struct {
	r                    rune
	child, next, pattern int32
}

// Default merges every embedded pattern set. The embedded scripts
// are disjoint, so the merged set hyphenates each language
// correctly; per-language selection would only matter if sets for
// languages sharing a script were added (see pica's DESIGN.t: the
// .lang command was removed until that demand exists). Its patterns
// compile on the first Hyphenate, not when the package loads.
var Default = &Patterns{sets: []*string{&patternsEN, &patternsEL}}

// Own has no language's patterns: a word ends a line only at a mark of
// its own, after the hyphen of "four-line" or at a path's slash, and
// nothing is added to it. A program that uses it alone links no
// patterns.
var Own = &Patterns{}

func (h *Patterns) compile() {
	if len(h.sets) == 0 {
		h.trie = make([]node, 1)
		return
	}
	h.trie, h.patterns = make([]node, 1, 9042), make([]string, 1, 5512) // the embedded sets' size
	for _, set := range h.sets {
		for line := range strings.Lines(*set) {
			line = strings.TrimSpace(line)
			if line != "" && line[0] != '%' && line[0] != '#' {
				h.add(line)
			}
		}
	}
}

func (h *Patterns) add(pattern string) {
	at := int32(0)
	for _, r := range pattern {
		if r >= '0' && r <= '9' {
			continue
		}
		link := &h.trie[at].child
		for *link != 0 && h.trie[*link].r != r {
			link = &h.trie[*link].next
		}
		at = *link
		if at == 0 {
			at = int32(len(h.trie))
			*link = at
			h.trie = append(h.trie, node{r: r})
		}
	}
	h.trie[at].pattern = int32(len(h.patterns))
	h.patterns = append(h.patterns, pattern)
}

// Hyphenate returns the places where a line may end inside word, as
// ascending rune indices into it -- NOT byte offsets: a caller that
// slices the string converts it through []rune first. The breaker sets
// a hyphen at a place between two letters and adds nothing at any other
// (wrap.Hyphenator).
//
// A word of a language breaks where its patterns say, two letters at
// the least before the hyphen and three after it, as TeX has it for
// Liang's patterns (\righthyphenmin) -- two in Greek -- and after a
// hyphen of its own ("four-line"), never before one. An apostrophe is no
// letter: "column's" breaks as "column" does. Punctuation attached to a
// word ("judgment.", "(who") is ignored: patterns and guards apply to
// its letters. Fewer than five of them never break.
//
// A path, an address, an identifier or a number is no word (isWord): a
// hyphen added inside it would read as part of it. It breaks only at a
// seam of its own (seams).
//
// It is safe for concurrent use.
func (h *Patterns) Hyphenate(word string) []int {
	h.once.Do(h.compile)
	all := []rune(word)
	start, stop := 0, len(all)
	for start < stop && !unicode.IsLetter(all[start]) {
		start++
	}
	for stop > start && !unicode.IsLetter(all[stop-1]) {
		stop--
	}
	runes := all[start:stop]
	if len(runes) < 5 {
		return nil
	}
	if !isWord(all, start, stop) {
		return seams(all)
	}

	// levels[k] is the greatest digit a pattern gives the place before
	// rune k of the dotted word. An apostrophe ends a word, as its dots do.
	dotted := []rune("." + apostrophes.Replace(strings.ToLower(string(runes))) + ".")
	levels := make([]byte, len(dotted)+1)
	for i := range dotted {
		at := int32(0)
		for _, r := range dotted[i:] {
			at = h.trie[at].child
			for at != 0 && h.trie[at].r != r {
				at = h.trie[at].next
			}
			if at == 0 {
				break
			}
			k := i
			for _, d := range h.patterns[h.trie[at].pattern] {
				if d >= '0' && d <= '9' {
					levels[k] = max(levels[k], byte(d-'0'))
				} else {
					k++
				}
			}
		}
	}

	tail := 3
	if unicode.Is(unicode.Greek, runes[len(runes)-1]) {
		tail = 2
	}
	var points []int
	for p := 2; p <= len(runes)-2; p++ {
		switch {
		case runes[p-1] == '-':
			// After the last of a run of hyphens ("--"), never inside
			// it: a hyphen would head the next line.
			if runes[p] != '-' && p > 2 {
				points = append(points, start+p)
			}
		case levels[p+1]%2 == 1 && p+tail <= len(runes) && !slices.ContainsFunc(runes[p-2:p+tail], notLetter):
			points = append(points, start+p)
		}
	}
	return points
}

var apostrophes = strings.NewReplacer("'", ".", "’", ".")

func notLetter(r rune) bool { return !unicode.IsLetter(r) }

// isWord reports whether the token all, its letters running from start
// to stop, is what the patterns know: letters joined by hyphens or an
// apostrophe, in ordinary punctuation. A capital after a small letter,
// anything else among the letters, a digit against them or a mark of
// code beside them makes it a name: main.go, JuliaMono, sha256,
// Reserve(), ~/repos, .layout, --short.
func isWord(all []rune, start, stop int) bool {
	for i, r := range all {
		switch {
		case i >= start && i < stop:
			if !unicode.IsLetter(r) && r != '-' && r != '\'' && r != '’' ||
				i > start && unicode.IsUpper(r) && unicode.IsLower(all[i-1]) {
				return false
			}
		case strings.ContainsRune("/\\_~@#$&=+*`{}<>", r),
			unicode.IsDigit(r) && (i == start-1 || i == stop),
			i < start && (r == '.' || r == '-' && i == 0),
			i >= stop && r == '(':
			return false
		}
	}
	return true
}

// seams are the places where a name may break as it stands, as TeX's
// \url breaks an address: after a separator, the last of a run, or
// before a full stop between letters, three runes at the least on
// either side. A mark between two digits is part of a number: a date, a
// time and a fraction never break.
func seams(all []rune) []int {
	const separators = "/\\_:=&?@|+-–—→"
	var points []int
	for p := 3; p <= len(all)-3; p++ {
		before, after := all[p-1], all[p]
		switch {
		case after == '.':
			if unicode.IsLetter(before) && unicode.IsLetter(all[p+1]) {
				points = append(points, p)
			}
		case unicode.IsDigit(all[p-2]) && unicode.IsDigit(after):
		case strings.ContainsRune(separators, before) && !strings.ContainsRune(separators, after):
			points = append(points, p)
		}
	}
	return points
}
