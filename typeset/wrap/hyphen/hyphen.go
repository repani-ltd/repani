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
	sets     []string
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
var Default = &Patterns{sets: []string{patternsEN, patternsEL}}

func (h *Patterns) compile() {
	h.trie, h.patterns = make([]node, 1, 9042), make([]string, 1, 5512) // the embedded sets' size
	for _, set := range h.sets {
		for line := range strings.Lines(set) {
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

// Hyphenate returns valid hyphenation points for a word as rune
// indices into the (case-preserved) original word. The returned
// indices are NOT byte offsets -- callers that slice the original
// string must convert through []rune first. Attached punctuation
// ("judgment.", "(who") is ignored: patterns and the fragment-
// length guards apply to the letter core only, so a break never
// strands punctuation with fewer than 2 letters. Returns nil for
// cores shorter than 5 runes (no break is ever placed in the
// first or last 2 characters). It is safe for concurrent use.
func (h *Patterns) Hyphenate(word string) []int {
	h.once.Do(h.compile)
	all := []rune(strings.ToLower(word))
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

	// levels[k] is the greatest digit a pattern gives the place before
	// rune k of the dotted word.
	dotted := slices.Concat([]rune("."), runes, []rune("."))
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

	var points []int
	for i := 3; i < len(levels)-2; i++ {
		if levels[i]%2 == 1 {
			pos := i - 1
			if pos > 1 && pos < len(runes)-1 {
				points = append(points, start+pos)
			}
		}
	}

	// Explicit hyphens in compounds ("four-line") are break points
	// in their own right: always break AFTER the hyphen (the line
	// reuses it -- wrap's hyphened), never before it, which
	// would strand a "-" at the head of the next line.
	out := points[:0]
	for _, p := range points {
		if all[p] == '-' || all[p-1] == '-' {
			continue // re-added below in order
		}
		out = append(out, p)
	}
	points = out
	// pos is the index after the hyphen; the prefix before the
	// hyphen must keep the 2-letter guard, as must the suffix.
	for pos := 3; pos < len(runes)-1; pos++ {
		// After a run of hyphens ("--"), break only after the
		// last one: a break inside the run would head the next
		// line with "-".
		if runes[pos-1] == '-' && runes[pos] != '-' {
			points = insertPoint(points, start+pos)
		}
	}

	return points
}

// insertPoint inserts p into the sorted points slice, ignoring
// duplicates.
func insertPoint(points []int, p int) []int {
	i := 0
	for i < len(points) && points[i] < p {
		i++
	}
	if i < len(points) && points[i] == p {
		return points
	}
	points = append(points, 0)
	copy(points[i+1:], points[i:])
	points[i] = p
	return points
}
