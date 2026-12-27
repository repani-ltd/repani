package press

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"repani.com/pica"
)

const formDoc = `Cover Sheet
.rights Version 1

.fmt 10L 5L 5L *L
^Role | Entity
.fmt L L S S
Investor | Example Pension Fund
.fmt ^ L L L
RM# | N/A | 1953
.fmt 10L *P
Overview | A defined contribution scheme, compulsory for private sector employees.
.end

.fmt 10L 3L *P
Laws | REQ | The act that founded the scheme and its sponsor, with its amendments.
.fmt L L ^
Major | REQ
.end

.font sans
.width 60
.layout form
`

func TestFormRenders(t *testing.T) {
	doc, err := pica.Parse(formDoc)
	if err != nil {
		t.Fatal(err)
	}
	a, err := PDF(doc, false)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := PDF(doc, false)
	if !bytes.Equal(a, again) {
		t.Error("two renders differ")
	}
	if n := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(a, -1)); n != 1 {
		t.Errorf("%d pages, want 1", n)
	}
}

// A coloured cell sets its ink and its box's fill in RGB; a document
// without colour sets none (the form is gray otherwise).
func TestFormColour(t *testing.T) {
	render := func(src string) string {
		t.Helper()
		doc, err := pica.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := PDF(doc, false)
		if err != nil {
			t.Fatal(err)
		}
		return string(inflate(t, out))
	}
	coloured := render("T\n\n.fmt 10L 10L/y\nLaws | :r Required\n.end\n\n.width 40\n.layout form\n")
	for _, want := range []string{"0.75 0.08 0.08 rg", "1 1 0.88 rg"} {
		if !strings.Contains(coloured, want) {
			t.Errorf("content lacks %q", want)
		}
	}
	if plain := render("T\n\n.fmt 10L 10L\nLaws | Required\n.end\n\n.width 40\n.layout form\n"); strings.Contains(plain, " rg\n") {
		t.Error("a document without colour sets RGB")
	}
}

// Rows a box runs down are never split, so ones taller than a page are
// an error in every layout, never drawn off the page (the review's g.t).
func TestTooTallIsAnError(t *testing.T) {
	var b strings.Builder
	b.WriteString("T\n\n.fmt 10L 20L\nSection | row 0\n.fmt ^ L\n")
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&b, "row %d\n", i)
	}
	b.WriteString(".end\n\n")
	for _, layout := range []string{"form", "report", "flow"} {
		doc, err := pica.Parse(b.String() + ".layout " + layout + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := PDF(doc, false); err == nil || !strings.Contains(err.Error(), "taller than a") {
			t.Errorf("%s: %v, want the too-tall error", layout, err)
		}
	}
}

// A table that follows a paragraph line with no blank between still
// gets its outline: the outline is the .fmt block's, not the blank
// line's (the review's i.t).
func TestFormOutlineAfterParagraph(t *testing.T) {
	for _, src := range []string{
		"T\n\nSome para\n.fmt 5L 5L\na | b\n.end\n\n.layout form\n",
		"T\n\nSome para\n\n.fmt 5L 5L\na | b\n.end\n\n.layout form\n",
	} {
		doc, err := pica.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := PDF(doc, false)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(inflate(t, out)), "\n1 w\n"); n != 4 {
			t.Errorf("%q: %d frame strokes, want 4", src, n)
		}
	}
}

// The boxes of a fitted table, set two cells apart on a page without
// rules, share the rule between them in a form.
func TestFormFittedTable(t *testing.T) {
	doc, err := pica.Parse("T\n\n.fmt L N P\n^Item | Net | Remark\nInk | 1.50 | restated\n.end\n\n.width 60\n.layout form\n")
	if err != nil {
		t.Fatal(err)
	}
	out, err := PDF(doc, false)
	if err != nil {
		t.Fatal(err)
	}
	upright := map[string]bool{}
	for _, m := range regexp.MustCompile(`(\S+) \S+ m (\S+) \S+ l S`).FindAllStringSubmatch(string(inflate(t, out)), -1) {
		if m[1] == m[2] {
			upright[m[1]] = true
		}
	}
	if len(upright) != 4 {
		t.Errorf("three columns stand between %d rules: %v", len(upright), upright)
	}
}

func TestFormTooNarrow(t *testing.T) {
	doc, err := pica.Parse("T\n\nBody.\n\n.width 200\n.paper a5\n.layout form\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PDF(doc, false); err == nil {
		t.Error("a 200-cell form on A5 rendered below the size floor")
	}
}

// TestFormKeepsTogether: wherever the page ends, a heading stays with
// the first row under its table's header, a listing in one piece, and
// two lines of a paragraph on either side.
func TestFormKeepsTogether(t *testing.T) {
	const listing = 12
	for n := range 60 {
		src := "T\n\n" + strings.Repeat("filler\n\n", n) +
			"## " + seq("he", 1) + "\n\n.fmt 10L 10L\n^" + seq("hr", 1) + " | b\n" + seq("ro", 1) + " | d\n.end\n\n" +
			".pre\n" + strings.ReplaceAll(seq("li", listing), " ", "\n") + "\n.end\n\n" +
			seq("pa", 24) + "\n\n.width 60\n.layout form\n.font mono\n"
		doc, err := pica.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := PDF(doc, false)
		if err != nil {
			t.Fatal(err)
		}
		on := map[string]int{} // the page each word is on
		var para [2]int        // the paragraph's lines on its first page and the next
		for _, r := range drawn(t, out) {
			for _, w := range strings.Fields(r.text) {
				on[w] = r.page
			}
			if strings.HasPrefix(r.text, "pa") {
				para[r.page-on["pa01"]]++
			}
		}
		for _, w := range []string{"he01", "hr01", "ro01", "li01", "li12", "pa24"} {
			if _, ok := on[w]; !ok {
				t.Fatalf("%d fillers: %q is on no page", n, w)
			}
		}
		if on["he01"] != on["hr01"] || on["hr01"] != on["ro01"] {
			t.Errorf("%d fillers: heading on page %d, header row on %d, row on %d", n, on["he01"], on["hr01"], on["ro01"])
		}
		if on["li01"] != on["li12"] {
			t.Errorf("%d fillers: the listing runs from page %d to %d", n, on["li01"], on["li12"])
		}
		if para[0] == 1 || para[1] == 1 {
			t.Errorf("%d fillers: the paragraph splits %v", n, para)
		}
	}
}

// contents returns the content stream of every page of a PDF, in order.
func contents(t *testing.T, pdf []byte) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(pdf, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue // not a zlib stream (a font program, say)
		}
		b, err := io.ReadAll(r)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("BT\n")) {
			out = append(out, string(b))
		}
	}
	return out
}

// inflate is every page's content joined, for a test that reads its
// operators.
func inflate(t *testing.T, pdf []byte) []byte {
	return []byte(strings.Join(contents(t, pdf), ""))
}
