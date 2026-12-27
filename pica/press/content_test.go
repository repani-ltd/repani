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
			// The byline's dash and the attribution's are the sans face's
			// own, and typed ones in a mono document.
			if n, want := strings.Count(page, "—"), map[string]int{"sans": 2}[font]; n != want {
				t.Errorf("%s, %s: %d dashes, want %d", layout, font, n, want)
			}
		}
	}
}

// TestPagesAfterTheFirst: in every layout a later page says whose it is,
// and the headings are the PDF's bookmarks.
func TestPagesAfterTheFirst(t *testing.T) {
	src := "Whose sheet\n\n# First section\n\n## Under it\n\n" + strings.Repeat("filler\n\n", 80) + "# Last section\n\nend\n\n.width 60\n"
	for _, layout := range []string{"flow", "report", "form"} {
		doc, err := pica.Parse(src + ".layout " + layout + "\n")
		if err != nil {
			t.Fatal(err)
		}
		out, err := PDF(doc, false)
		if err != nil {
			t.Fatal(err)
		}
		titles := map[int]int{} // per page
		pages := 0
		for _, r := range drawn(t, out) {
			pages = max(pages, r.page+1)
			if r.text == "Whose sheet" {
				titles[r.page]++
			}
		}
		if pages < 2 || len(titles) != pages {
			t.Errorf("%s: the title is on %d of %d pages", layout, len(titles), pages)
		}
		var marks []string
		for _, m := range regexp.MustCompile(`/Parent \d+ 0 R\n/Title \((.*)\)`).FindAllSubmatch(out, -1) {
			marks = append(marks, string(m[1]))
		}
		if got := strings.Join(marks, "|"); got != "First section|Under it|Last section" {
			t.Errorf("%s: bookmarks %q", layout, got)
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

// TestNothingIsCut: whatever is longer than its line -- a title, a
// byline, a rights notice, a heading, a label, an attribution, a link, a
// verbatim line -- turns over, every word of it, inside the margins.
func TestNothingIsCut(t *testing.T) {
	src := strings.Join([]string{
		seq("ti", 25), ".by " + seq("by", 25), ".rights " + seq("ri", 30), "",
		"# " + seq("ha", 20), "", "## " + seq("hb", 20), "", seq("pa", 30), "",
		".quote", seq("qu", 20), ".attrib " + seq("at", 20), ".end", "",
		".item " + seq("it", 20), "",
		".term " + seq("la", 20), seq("te", 20), "",
		".link https://example.com/" + strings.ReplaceAll(seq("ur", 20), " ", "/") + " " + seq("li", 20), "",
		".pre", seq("pr", 30), "    " + seq("in", 30), strings.ReplaceAll(seq("un", 30), " ", ""), ".end", "",
		".fmt 9L 9N *P", "^He01 | He02 | " + seq("hc", 9), "Alpha | 1,234.56 | " + seq("ce", 20), ".end", "",
		".width 40", "",
	}, "\n")
	for _, layout := range []string{"flow", "report", "form"} {
		for _, font := range []string{"mono", "sans"} {
			doc, err := pica.Parse(src + ".layout " + layout + "\n.font " + font + "\n")
			if err != nil {
				t.Fatal(err)
			}
			out, err := PDF(doc, true)
			if err != nil {
				t.Fatalf("%s, %s: %v", layout, font, err)
			}
			margin := reportMargin
			if layout == "form" {
				margin = formMargin
			}
			w, _ := pdf.PageA4.Dimensions()
			var text strings.Builder
			for _, r := range drawn(t, out) {
				// A hyphen hangs a little outside a justified line.
				if r.x < margin-0.1 || r.x+r.w > w-margin+3 || r.y < 10 {
					t.Errorf("%s, %s: %q runs from %.1f to %.1f at %.1f", layout, font, r.text, r.x, r.x+r.w, r.y)
				}
				text.WriteString(r.text)
			}
			page := strings.NewReplacer(" ", "", "⏎", "").Replace(text.String())
			for _, w := range regexp.MustCompile(`[a-z]{2}\d\d`).FindAllString(src, -1) {
				if !strings.Contains(page, w) {
					t.Errorf("%s, %s: %q is not on the page", layout, font, w)
				}
			}
		}
	}
	// The text page holds to its width too, but for the link's line,
	// which a client reads.
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	page := doc.Text()
	for _, ln := range strings.Split(page, "\n") {
		if n := len([]rune(ln)); n > 40 && !strings.HasPrefix(ln, ".link ") {
			t.Errorf("text line of %d: %q", n, ln)
		}
	}
	page = strings.NewReplacer("⏎\n", "", "\n", "", " ", "").Replace(page)
	for _, w := range regexp.MustCompile(`[a-z]{2}\d\d`).FindAllString(src, -1) {
		if !strings.Contains(page, w) {
			t.Errorf("text: %q is not on the page", w)
		}
	}
}
