package press

import (
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"repani.com/pica"
)

const everything = `The Title
.by Someone
.date 2 January 2026
.rights Rightsholder Limited

# Section heading

## Subsection heading

A paragraph with _stressed words_ in it and a box ┌┘ drawn.

.quote
Quoted prose.
.attrib Attributed Person
.end

.item Bulleted text with _stress_ too
.item Another entry

.term Label
labelled text
.term An uncommonly long label that stands on a line of its own
standing text

.link https://example.com/address Anchor

.pre
verbatim  line
.end

.fmt 16L 9N *P
^Header | Amount | Prose
Alpha | 1,234.56 | cell prose
.. | annotation |
= Total | (12.30) | closing
.end

.width 48
`

// TestPDFCarriesTheText: in every layout and face the page draws every
// word of the document, and no emphasis marker. Text is Identity-H with
// the code point as CID, so the content streams spell it.
func TestPDFCarriesTheText(t *testing.T) {
	squash := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || r == '-' {
				return -1
			}
			return r
		}, s)
	}
	words := strings.Fields(`The Title Someone 2 January 2026 Rightsholder Limited Section heading
		Subsection paragraph stressed words box ┌┘ Quoted prose. Attributed Person Bulleted
		text stress Another entry Label labelled uncommonly standing Anchor example.com/address
		verbatim line Header Amount Prose Alpha 1,234 .56 cell annotation Total (12 .30) closing`)
	for _, layout := range []string{"flow", "report", "form"} {
		for _, font := range []string{"mono", "sans"} {
			doc, err := pica.Parse(everything + ".layout " + layout + "\n.font " + font + "\n")
			if err != nil {
				t.Fatal(err)
			}
			out, err := PDF(doc, false)
			if err != nil {
				t.Fatal(err)
			}
			var drawn strings.Builder
			for _, m := range regexp.MustCompile(`<([0-9A-F]*)>`).FindAllSubmatch(inflate(t, out), -1) {
				b, _ := hex.DecodeString(string(m[1]))
				for i := 0; i+1 < len(b); i += 2 {
					drawn.WriteRune(rune(b[i])<<8 | rune(b[i+1]))
				}
			}
			page := squash(drawn.String())
			for _, w := range words {
				if !strings.Contains(page, squash(w)) {
					t.Errorf("%s, %s: %q is not on the page", layout, font, w)
				}
			}
			if strings.Contains(page, "_") {
				t.Errorf("%s, %s: an emphasis marker is drawn", layout, font)
			}
		}
	}
}
