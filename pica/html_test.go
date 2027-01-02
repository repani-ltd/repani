package pica

import (
	"strings"
	"testing"
)

func TestHTML(t *testing.T) {
	src := strings.Join([]string{
		"The <Title>",
		".by A & B",
		".date 2026-08-20",
		".rights (c) Repani",
		"",
		"First para.",
		"",
		"# Section",
		"## Sub",
		"---",
		".item one",
		".item two",
		"",
		".pre",
		"  x < y",
		".end",
		".link https://repani.com Repani",
		".link https://example.org/a",
		".quote",
		"Said thing.",
		".attrib Who",
		".end",
		".fmt 20 10L 8N",
		"^name | amount",
		".. | eur",
		"a | 1.50",
		"= total | 1.50",
		".end",
		".fmt 8L 8L",
		"only | data",
		"wide",
		".end",
		".width 60",
	}, "\n") + "\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	out := doc.HTML()
	for _, want := range []string{
		"<article>\n<h1>The &lt;Title&gt;</h1>",
		"<p class=\"byline\">by A &amp; B\u00a0— 2026-08-20</p>",
		"<p>First para.</p>",
		"<h2>Section</h2>", "<h3>Sub</h3>", "<hr>",
		"<ul>\n<li>one</li>\n<li>two</li>\n</ul>",
		"<pre>  x &lt; y</pre>",
		`<p class="link"><a href="https://repani.com">Repani</a></p>`,
		`<p class="link"><a href="https://example.org/a">https://example.org/a</a></p>`,
		"<blockquote>\n<p>Said thing.</p>\n<p class=\"attrib\">Who</p>\n</blockquote>",
		`<table style="max-width:20ch">`,
		// The header's note stays with the header, in thead.
		"<thead>\n<tr><th>name</th><th style=\"text-align:right\">amount</th></tr>\n<tr class=\"note\"><td></td><td>eur</td></tr>\n</thead>",
		`<tr><td>a</td><td style="text-align:right">1.50</td></tr>`,
		`<tr class="total"><td>total</td><td style="text-align:right">1.50</td></tr>`,
		`<tr><td colspan="2">wide</td></tr>`,
		"<footer>(c) Repani</footer>\n</article>\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// Headerless table: no thead; no .width leak.
	i := strings.LastIndex(out, "<table>")
	if i < 0 || strings.Contains(out[i:], "<thead>") {
		t.Error("headerless table should have no thead")
	}
	if strings.Contains(out, "60") {
		t.Error("layout width leaked into output")
	}
}

func TestQuotationMarks(t *testing.T) {
	// Curled wherever prose is, a header, a note and a P column among it;
	// data, verbatim lines, addresses and the text page keep the typed.
	d := mustParse(t, "Ada's\n.by \"A\"\n\nIt's _so_.\n\n.pre\n\"v\"\n.end\n\n.link https://a.org/o'b Bob's\n\n"+
		".fmt 9L 9P\n^Who's | In\no'k | o'k\n.. n's |\n.end\n")
	html := d.HTML()
	for _, want := range []string{
		"<h1>Ada’s</h1>", "by “A”", "<p>It’s <em>so</em>.</p>", "<pre>&#34;v&#34;</pre>",
		"o&#39;b\">Bob’s</a>", "Who’s</th>", "<td>o&#39;k</td><td>o’k</td>", "n’s</td>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in\n%s", want, html)
		}
	}
	if text := d.Text(); strings.ContainsAny(text, "“”‘’") {
		t.Errorf("text page:\n%s", text)
	}
}

func TestDashes(t *testing.T) {
	// A word "--" is a dash in HTML, held to the word before it, in the
	// title and wherever prose is; a cell, a verbatim line, an option and
	// the text page keep what was typed.
	d := mustParse(t, "One -- two\n.by A -- B\n.date C\n\n# Three -- four\n\nFive _six -- seven_ -- eight, --flag.\n\n"+
		".term nine -- ten\ntext\n\n.pre\na -- b\n.end\n\n.fmt 9L\nc -- d\n.end\n")
	html := d.HTML()
	for _, want := range []string{
		"<h1>One\u00a0— two</h1>", "by A\u00a0— B\u00a0— C<", "<h2>Three\u00a0— four</h2>",
		"<p>Five <em>six\u00a0— seven</em>\u00a0— eight, --flag.</p>", "<dt>nine\u00a0— ten</dt>",
		"<pre>a -- b</pre>", "<td>c -- d</td>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in\n%s", want, html)
		}
	}
	if text := d.Text(); strings.Contains(text, "—") || !strings.HasPrefix(text, "One -- two\nby A -- B -- C\n") {
		t.Errorf("text page:\n%s", text)
	}
}
