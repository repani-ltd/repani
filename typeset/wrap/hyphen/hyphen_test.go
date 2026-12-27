package hyphen

import (
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestHyphenateEnglish(t *testing.T) {
	tests := []struct {
		word   string
		expect bool
	}{
		{"hyphenation", true},
		{"thunderstorm", true},
		{"temperature", true},
		{"international", true},
		{"cat", false},
		{"the", false},
		{"wind", false},
	}

	for _, tt := range tests {
		points := Default.Hyphenate(tt.word)
		got := len(points) > 0
		if got != tt.expect {
			t.Errorf("Hyphenate(%q): got points=%v, want hasPoints=%v", tt.word, points, tt.expect)
		}
	}
}

func TestHyphenateGreek(t *testing.T) {
	tests := []struct {
		word   string
		expect bool
	}{
		{"φαρμακείο", true},
		{"θερμοκρασία", true},
		{"πληροφορίες", true},
		{"ναι", false},
	}

	for _, tt := range tests {
		points := Default.Hyphenate(tt.word)
		got := len(points) > 0
		if got != tt.expect {
			t.Errorf("Hyphenate(%q): got points=%v, want hasPoints=%v", tt.word, points, tt.expect)
		}
	}
}

func TestHyphenateAttachedPunctuation(t *testing.T) {
	// Punctuation attached to a token must not count as letters:
	// "judgment." once broke as "judgmen-" / "t.", stranding a
	// single letter, and edge punctuation shifted the pattern
	// word boundaries. Points are indices into the full token,
	// with >= 2 letters on each side of every break.
	for _, word := range []string{"judgment.", "(judgment", "judgment,»", "μέρα.", "philosophy;"} {
		runes := []rune(word)
		core := strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) })
		bare := Default.Hyphenate(core)
		start := strings.Index(word, core)
		startRunes := len([]rune(word[:max(start, 0)]))
		for _, p := range Default.Hyphenate(word) {
			letters := 0
			for _, r := range runes[p:] {
				if unicode.IsLetter(r) {
					letters++
				}
			}
			if p-startRunes < 2 || letters < 2 {
				t.Errorf("Hyphenate(%q): point %d leaves <2 letters on a side", word, p)
			}
		}
		got := Default.Hyphenate(word)
		if len(got) != len(bare) {
			t.Errorf("Hyphenate(%q): %d points, want %d (same as bare %q)", word, len(got), len(bare), core)
			continue
		}
		for i := range got {
			if got[i] != bare[i]+startRunes {
				t.Errorf("Hyphenate(%q): point %d, want bare point %d shifted by %d", word, got[i], bare[i], startRunes)
			}
		}
	}
}

func TestMergedPatternsCoverGreek(t *testing.T) {
	// The merged all-sets hyphenator must find points in Greek
	// (disjoint scripts: the sets cannot mis-hyphenate each other).
	const word = "θερμοκρασία"
	if pts := Default.Hyphenate(word); len(pts) == 0 {
		t.Error("merged pattern sets found no points in a Greek word")
	}
}

func TestHyphenateCompoundShortPrefix(t *testing.T) {
	// The explicit-hyphen break keeps the 2-letter guard on the
	// prefix: "e-mail" must not break as "e-" | "mail".
	for _, w := range []string{"e-mail", "a--bcdefghij"} {
		runes := []rune(w)
		for _, p := range Default.Hyphenate(w) {
			if p < 3 {
				t.Errorf("Hyphenate(%q): point %d strands %q", w, p, string(runes[:p]))
			}
		}
	}
}

// breaks shows a word's places as the breaker would set them: a hyphen
// where it adds one, a bar where the line ends as it stands.
func breaks(word string) string {
	r := []rune(word)
	var b strings.Builder
	at := 0
	for _, p := range Default.Hyphenate(word) {
		b.WriteString(string(r[at:p]))
		if unicode.IsLetter(r[p-1]) && unicode.IsLetter(r[p]) {
			b.WriteString("-")
		} else {
			b.WriteString("|")
		}
		at = p
	}
	return b.String() + string(r[at:])
}

func TestHyphenateNames(t *testing.T) {
	// The patterns see words alone. A path, an address or an identifier
	// takes no hyphen: it breaks at a seam of its own, or not at all.
	for word, want := range map[string]string{
		"repani.com/typeset/wrap,":    "repani|.com/|typeset/|wrap,",
		"wrap.go":                     "wrap|.go",
		"https://ctan.org/pkg/hyphen": "https://|ctan|.org/|pkg/|hyphen",
		"server.tls.enabled":          "server|.tls|.enabled",
		"annual_statement_of":         "annual_|statement_of",
		"ParagraphJustify":            "ParagraphJustify",
		"Remaining()":                 "Remaining()",
		"~/repos":                     "~/repos",
		".attrib":                     ".attrib",
		"--no-verify":                 "--no-|verify",
		"`Layout`":                    "`Layout`",
		"Decimal128":                  "Decimal128",
		"0xCC-0xCF,":                  "0xCC-|0xCF,",
		"2026-09-14T12:30:00Z":        "2026-09-14T12:30:00Z",
		"2026-12-27":                  "2026-12-27",
		// Words, whatever stands around them.
		"(repository,": "(repos-i-tory,",
		"“layout”":     "“lay-out”",
		"four-letter":  "four-|let-ter",
		"34-column":    "34-col-umn",
		"δεν-θέλω":     "δεν-|θέ-λω",
	} {
		if got := breaks(word); got != want {
			t.Errorf("%s breaks as %s, want %s", word, got, want)
		}
	}
}

func TestHyphenateTail(t *testing.T) {
	// Liang's patterns are made for three letters after the hyphen;
	// the Greek set allows two. An apostrophe is no letter, and ends the
	// word: "colum-n's" left one.
	for word, want := range map[string]string{
		"purity":       "pu-rity",
		"needed":       "needed",
		"Λεμεσό":       "Λε-με-σό",
		"column's":     "col-umn's",
		"dialect’s":    "di-alect’s",
		"l'imposition": "l'im-po-si-tion",
	} {
		if got := breaks(word); got != want {
			t.Errorf("%s breaks as %s, want %s", word, got, want)
		}
	}
}

// Own breaks a word where it is marked and nowhere else, at the places
// Default does.
func TestOwn(t *testing.T) {
	for word, want := range map[string][]int{
		"thunderstorms":      nil,
		"φαρμακείο":          nil,
		"four-line":          {5},
		"typeset/tbl/SPEC.t": {8, 12},
	} {
		if got := Own.Hyphenate(word); !slices.Equal(got, want) {
			t.Errorf("Own.Hyphenate(%q) = %v, want %v", word, got, want)
		}
	}
}
