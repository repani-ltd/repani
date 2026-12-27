package press

import (
	"strings"
	"testing"

	"repani.com/pica"
	"repani.com/pica/pdf"
)

func TestComposeLinkMono(t *testing.T) {
	// A titled link sets the mark and title, then the URL (scheme
	// stripped) indented under the title, both lines clickable; an
	// untitled link is its URL after the mark, one line.
	src := "T\n\n.link https://repani.com/pica The pica reference\n.link http://example.com/bare\n\n.width 30\n"
	doc, err := pica.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := compose(doc, typo{ps: 9, psMono: 9, lineH: 11})
	if err != nil {
		t.Fatal(err)
	}
	titled := blocks[0].segs[0].lines
	if len(titled) != 2 || titled[0].text != "↗ The pica reference" || titled[1].text != "  repani.com/pica" {
		t.Errorf("titled link = %+v", titled)
	}
	for _, ln := range titled {
		if ln.href != "https://repani.com/pica" {
			t.Errorf("href = %q", ln.href)
		}
	}
	if bare := blocks[1].segs[0].lines; len(bare) != 1 || bare[0].text != "↗ http://example.com/bare" {
		t.Errorf("untitled link = %+v", bare)
	}
}

func TestComposeLinkTurns(t *testing.T) {
	// A title or a URL longer than the measure turns over under the
	// title's first letter: the URL at its slashes, nothing added.
	const url = "example.com/a/very/long/path/that/cannot/possibly/fit/the/measure/at/all"
	const title = "A title that is itself longer than the line it is given"
	doc, err := pica.Parse("T\n\n.link https://" + url + " " + title + "\n\n.width 30\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []typo{
		{ps: 9, psMono: 9, lineH: 11},
		{ps: 9, psMono: 9, lineH: 11, sans: true, units: 30 * 500},
	} {
		blocks, err := compose(doc, typ)
		if err != nil {
			t.Fatal(err)
		}
		units, m := 30, pica.Mono
		if typ.sans {
			units, m = typ.units, pdf.Measure(pdf.Sans)
		}
		var words []string
		addr := ""
		for i, ln := range blocks[0].segs[0].lines {
			text := ln.text + strings.Join(ln.words, " ")
			if ln.indent+m.Width(text) > units || ln.href != "https://"+url {
				t.Errorf("sans=%v: line %d = %+v", typ.sans, i, ln)
			}
			if i > 0 && typ.sans && ln.indent != m.Width(linkMark) {
				t.Errorf("line %d starts at %d", i, ln.indent)
			}
			if text = strings.TrimSpace(text); strings.Contains(text, "/") {
				addr += text
			} else {
				words = append(words, strings.TrimPrefix(text, linkMark))
			}
		}
		if got := strings.Join(words, " "); got != title || addr != url {
			t.Errorf("sans=%v: title %q, address %q", typ.sans, got, addr)
		}
	}
}
