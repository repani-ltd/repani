package press

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"repani.com/pica"
	"repani.com/pica/pdf"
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
			var text strings.Builder
			for _, r := range drawn(t, out) {
				text.WriteString(r.text)
			}
			page := squash(text.String())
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

// run is one piece of text as a page draws it: its page, where it
// starts, how far it goes, and what it says.
type run struct {
	page    int
	x, y, w float64
	text    string
}

var runOps = regexp.MustCompile(`/(\w+) (\S+) Tf|(\S+) (\S+) Td|<([0-9A-F]*)>|(-?\d+) |(ET)`)

// drawn reads every run back from a PDF's content streams. Text is
// Identity-H with the code point as CID, so the streams spell it, and
// its width is the advances less the adjustments between them.
func drawn(t *testing.T, out []byte) []run {
	t.Helper()
	var runs []run
	for page, content := range contents(t, out) {
		var r run
		var face pdf.Font
		var size float64
		for _, m := range runOps.FindAllStringSubmatch(content, -1) {
			num := func(i int) float64 { f, _ := strconv.ParseFloat(m[i], 64); return f }
			switch {
			case m[1] != "":
				face, size = pdf.Font(m[1]), num(2)
			case m[3] != "":
				r = run{page: page, x: num(3), y: num(4)}
			case m[5] != "":
				b, _ := hex.DecodeString(m[5])
				for i := 0; i+1 < len(b); i += 2 {
					c := string(rune(b[i])<<8 | rune(b[i+1]))
					r.text += c
					r.w += pdf.Width(c, face, size)
				}
			case m[6] != "":
				r.w -= num(6) * size / 1000
			case m[7] != "":
				runs = append(runs, r)
			}
		}
	}
	return runs
}

// seq is n words, "ab01 ab02 ...", none a part of another.
func seq(prefix string, n int) string {
	words := make([]string, n)
	for i := range words {
		words[i] = fmt.Sprintf("%s%02d", prefix, i+1)
	}
	return strings.Join(words, " ")
}
