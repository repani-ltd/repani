package pica

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The breaker's tests -- hyphenation, ragged and justified wrapping,
// measured slack -- live with it, in typeset/wrap.

// wideMeasurer is a proportional caricature with a wide space: ten
// units a rune, nine a space.
type wideMeasurer struct{}

func (wideMeasurer) Width(s string) int { return 10 * utf8.RuneCountInString(s) }
func (wideMeasurer) Space() int         { return 9 }

func TestSpecEmbedsLanguageReference(t *testing.T) {
	// Spec is doc.go's comment body: the language sections must be
	// present and the Go comment/package furniture stripped.
	s := Spec()
	for _, want := range []string{"# The language", "# Emphasis", "# Layout trailer", "# Tables", "# Wrapping"} {
		if !strings.Contains(s, want) {
			t.Errorf("Spec() missing section %q", want)
		}
	}
	// Maintainer doctrine lives in DESIGN.t, not the spec.
	for _, gone := range []string{"# Growing the vocabulary", "# Non-goals"} {
		if strings.Contains(s, gone) {
			t.Errorf("Spec() carries maintainer section %q", gone)
		}
	}
	if strings.Contains(s, "package pica") || strings.Contains(s, "/*") {
		t.Error("Spec() leaks source furniture")
	}
}

func TestTextLinesOpenNoStructure(t *testing.T) {
	// The text page is wire markup: no line of prose but a paragraph's
	// first begins as a dot command, a heading or a rule would, and no
	// word of it is lost or changed.
	const para = "The commands .by and .date stand first, .fmt, .pre and .end later; a # or ## heads " +
		"a section, --- is a rule, and typeset.example.documentation.org or main.go is a name."
	for width := 34; width <= 100; width++ {
		lines := wrapText(para, width, width)
		for i, ln := range lines[1:] {
			if first, _, _ := strings.Cut(ln, " "); isDotCommand(ln) || strings.Trim(first, "#") == "" || isRule(ln) {
				t.Errorf("width %d: line %d is %q", width, i+2, ln)
			}
		}
		if got := strings.Join(lines, " "); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(para, " ", "") {
			t.Errorf("width %d: %q", width, got)
		}
	}
	// A title that turns over holds them too.
	if got := foldText("What is meant by .by and by .date", 20); strings.Join(got, "|") != "What is meant by .by|and by .date" {
		t.Errorf("title %q", got)
	}
}
