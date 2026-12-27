package pica

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"repani.com/typeset/tbl"
)

func mustParse(t *testing.T, src string) *Doc {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}

func TestParse_TitleAndDefaults(t *testing.T) {
	d := mustParse(t, "\nWeather Limassol\n\nSome prose here.\n")
	if d.Title != "Weather Limassol" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.Trailer != defaultTrailer() {
		t.Errorf("Layout = %+v", d.Trailer)
	}
	if len(d.Blocks) != 1 || d.Blocks[0].Kind != ParaBlk {
		t.Fatalf("Blocks = %+v", d.Blocks)
	}
}

func TestParse_BlockKinds(t *testing.T) {
	src := `Title

# Forecast

Prose line one
continues here.

---

.pre
Temp   26.4 C
Wind   WNW 12
.end

.pre 1
LCRA 100550Z 29012KT
more raw
.end

.fmt 3L 4R
Day | Hi
Mon | 31
.end

.link https://example.com
`
	d := mustParse(t, src)
	kinds := []BlockKind{}
	for _, b := range d.Blocks {
		kinds = append(kinds, b.Kind)
	}
	want := []BlockKind{HeadingBlk, ParaBlk, RuleBlk, PreBlk, PreBlk, TableBlk, LinkBlk}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}

	if d.Blocks[0].Text != "Forecast" {
		t.Errorf("heading text = %q", d.Blocks[0].Text)
	}
	if d.Blocks[1].Text != "Prose line one continues here." {
		t.Errorf("para text = %q", d.Blocks[1].Text)
	}
	if got := d.Blocks[3].Lines; len(got) != 2 || !strings.Contains(got[0], "Temp") {
		t.Errorf("pre lines = %v", got)
	}
	if d.Blocks[4].Repeat != 1 || len(d.Blocks[4].Lines) != 2 {
		t.Errorf("pre block = %+v", d.Blocks[4])
	}
	if d.Blocks[6].Text != "https://example.com" {
		t.Errorf("link = %q", d.Blocks[6].Text)
	}
}

func TestParse_LayoutTrailer(t *testing.T) {
	src := "T\n\nbody\n\n.width 32\n\n.paper a5\n.cols 2\n"
	d := mustParse(t, src)
	if d.Trailer != (Trailer{Width: 32, Paper: "a5", Cols: 2, Font: "mono", Layout: "flow"}) {
		t.Errorf("Layout = %+v", d.Trailer)
	}
	if d := mustParse(t, "T\n\nbody\n\n.layout form\n"); d.Trailer.Layout != "form" {
		t.Errorf(".layout form: Kind = %q", d.Trailer.Layout)
	}
	if _, err := Parse("T\n\nbody\n\n.layout grid\n"); !errors.Is(err, ErrBadAttr) {
		t.Errorf(".layout grid: %v", err)
	}

	// Content (or wire commands) after a layout command is an error.
	for _, bad := range []string{
		"T\n\n.width 32\n\nprose\n",
		"T\n\n.width 32\n.link https://x\n",
	} {
		if _, err := Parse(bad); !errors.Is(err, ErrContentAfterTrail) {
			t.Errorf("Parse(%q) err = %v, want ErrContentAfterTrail", bad, err)
		}
	}

	if _, err := Parse("T\n\n.width 32\n.width 40\n"); !errors.Is(err, ErrDuplicateAttr) {
		t.Errorf("duplicate attr err = %v", err)
	}
	for _, bad := range []string{".width 5", ".width x", ".paper b5", ".cols 0", ".cols 9", ".font serif"} {
		if _, err := Parse("T\n\n" + bad + "\n"); !errors.Is(err, ErrBadAttr) {
			t.Errorf("Parse(%q) err = %v, want ErrBadAttr", bad, err)
		}
	}

	if d := mustParse(t, "T\n\nbody\n\n.font sans\n"); d.Trailer.Font != "sans" {
		t.Errorf("Layout.Font = %q, want sans", d.Trailer.Font)
	}
}

func TestParse_ClosedVocabulary(t *testing.T) {
	if _, err := Parse("T\n\n.witdh 40\n"); !errors.Is(err, ErrUnknownCommand) {
		t.Errorf("typo err = %v, want ErrUnknownCommand", err)
	}
	// Wire text escapes are not commands.
	d := mustParse(t, "T\n\n. leading dot space is text with more words\n\n..dots\n")
	if d.Blocks[0].Kind != ParaBlk || d.Blocks[1].Kind != ParaBlk {
		t.Errorf("escaped dot lines misparsed: %+v", d.Blocks)
	}
}

func TestParse_BlockErrors(t *testing.T) {
	if _, err := Parse("T\n\n.end\n"); !errors.Is(err, ErrStrayEnd) {
		t.Errorf("stray end err = %v", err)
	}
	if _, err := Parse("T\n\n.pre\nline\n"); !errors.Is(err, ErrUnterminatedBlock) {
		t.Errorf("unterminated err = %v", err)
	}
	if _, err := Parse("T\n\n.fmt nope\nA\n.end\n"); err == nil {
		t.Error("bad table spec accepted")
	}
	if _, err := Parse("   \n\n  \n"); !errors.Is(err, ErrEmptyDoc) {
		t.Error("empty doc accepted")
	}
}

func TestParse_TightRuns(t *testing.T) {
	// A prose label directly above a .pre block: contiguous in
	// source, so contiguous in output.
	d := mustParse(t, "T\n\nLabel line:\n.pre\nKey   Value\n.end\n\nNext para.\n")
	if len(d.Blocks) != 3 {
		t.Fatalf("blocks = %+v", d.Blocks)
	}
	if d.Blocks[0].Tight || !d.Blocks[1].Tight || d.Blocks[2].Tight {
		t.Errorf("tight flags = %v %v %v", d.Blocks[0].Tight, d.Blocks[1].Tight, d.Blocks[2].Tight)
	}
}

func TestParse_NoStructureFromSpacing(t *testing.T) {
	// The parser never infers structure from spacing: an aligned-
	// looking line without .pre is prose and gets filled like any
	// other, including double spaces after sentences.
	d := mustParse(t, "T\n\nKey   Value\nend of sentence.  Next one.\n")
	if len(d.Blocks) != 1 || d.Blocks[0].Kind != ParaBlk {
		t.Fatalf("blocks = %+v, want one Para", d.Blocks)
	}
	if d.Blocks[0].Text != "Key   Value end of sentence.  Next one." {
		t.Errorf("para text = %q", d.Blocks[0].Text)
	}
}

func TestText_EndToEnd(t *testing.T) {
	src := `Weather Limassol

# Forecast

Clear skies expected throughout the morning with temperatures rising to twenty six degrees by midday across the district.

.fmt 3L *L 4R
Day | Conditions | Temp
Mon | Sunny with a fresh westerly breeze | 25
.end

.pre
Temp   26.4 C
LCRA 100550Z 29012KT 9999 FEW020 SCT250 27/19 Q1008 NOSIG
.end

---

.link https://example.com/a/very/long/url/that/would/not/fit

.width 32
`
	d := mustParse(t, src)
	out := d.Text()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")

	if lines[0] != "Weather Limassol" {
		t.Errorf("first line = %q", lines[0])
	}
	if !strings.Contains(out, "# Forecast") {
		t.Error("heading marker lost")
	}
	if !strings.Contains(out, "---") {
		t.Error("rule lost")
	}
	if !strings.Contains(out, ".link https://example.com") {
		t.Error("link line lost")
	}
	if strings.Contains(out, ".width") || strings.Contains(out, ".pre") || strings.Contains(out, ".end") {
		t.Errorf("consumed commands leaked into output:\n%s", out)
	}
	// The table wrapped its long cell rather than truncating.
	if !strings.Contains(out, "breeze") {
		t.Errorf("table cell content lost:\n%s", out)
	}
	// Every displayed line fits .width 32 -- including the truncated
	// METAR. Only .link metadata (hidden by clients) is exempt.
	for _, ln := range lines {
		if strings.HasPrefix(ln, ".link ") {
			continue
		}
		if len([]rune(ln)) > 32 {
			t.Errorf("line exceeds width 32: %q", ln)
		}
	}
}

func TestText_TightPreservesAdjacency(t *testing.T) {
	d := mustParse(t, "T\n\nLabel:\n.pre\nKey   Value\n.end\n")
	out := d.Text()
	if !strings.Contains(out, "Label:\nKey   Value") {
		t.Errorf("tight blocks separated:\n%s", out)
	}
}

func TestParse_Link(t *testing.T) {
	d := mustParse(t, "T\n\n.link https://x.example\n"+
		".link https://x.example News\n"+
		".link https://x.example The morning news, archived\n"+
		".link https://a.example https://b.example\n")
	if len(d.Blocks) != 4 {
		t.Fatalf("blocks = %+v", d.Blocks)
	}
	// The URL is the first field, the title the rest, "" for none; a
	// URL-shaped title is still just a title.
	for i, want := range [][2]string{
		{"https://x.example", ""},
		{"https://x.example", "News"},
		{"https://x.example", "The morning news, archived"},
		{"https://a.example", "https://b.example"},
	} {
		if b := d.Blocks[i]; b.Text != want[0] || b.Label != want[1] {
			t.Errorf("link %d: url %q title %q, want %q", i, b.Text, b.Label, want)
		}
	}

	// The URL is required.
	if _, err := Parse("T\n\n.link\n"); !errors.Is(err, ErrBadAttr) {
		t.Errorf("bare .link: err = %v, want ErrBadAttr", err)
	}
}

func TestParse_TableHeaderless(t *testing.T) {
	d := mustParse(t, "T\n\n.fmt 6L 3C *R\nAPOEL | 2-1 | AEL\nAEK | 0-0 | Omonoia\n.end\n")
	out := d.Text()
	if strings.Contains(out, "---") {
		t.Errorf("headerless table grew a separator:\n%s", out)
	}
	if !strings.Contains(out, "APOEL") || !strings.Contains(out, "Omonoia") {
		t.Errorf("rows lost:\n%s", out)
	}
	// Subsections: "## " is Heading level 2; a third level is a
	// loud error, never silent structure.
	dh := mustParse(t, "T\n\n# Section\n\n## Subsection\n\nprose\n")
	if dh.Blocks[0].Level != 1 || dh.Blocks[1].Level != 2 {
		t.Errorf("heading levels = %d, %d; want 1, 2", dh.Blocks[0].Level, dh.Blocks[1].Level)
	}
	if dh.Blocks[1].Text != "Subsection" {
		t.Errorf("subsection text = %q", dh.Blocks[1].Text)
	}
	if _, err := Parse("T\n\n### Too deep\n"); err == nil {
		t.Error("expected error for ### heading")
	}

	// Note rows: ".." annotates the row above, the header included.
	dn := mustParse(t, "T\n\n.fmt 6L 5N\n^Client | Amt\n.. | eur\nAlpha | 12.50\n.. broker |\n.end\n")
	tln, err := dn.Blocks[0].Table.Layout(12)
	if err != nil {
		t.Fatal(err)
	}
	if len(tln.Header.Notes) != 1 || len(tln.Rows) != 1 || len(tln.Rows[0].Notes) != 1 {
		t.Errorf("note layout = %+v", tln)
	}

	// Width variant: ".fmt 30 SPEC", tbl's narrowing.
	d2 := mustParse(t, "T\n\n.fmt 30 6L *R\nA | 1\n.end\n")
	if d2.Blocks[0].Table.Narrow() != 30 {
		t.Errorf("fixed width lost")
	}
}

func TestParse_TableRows(t *testing.T) {
	// A header comes first; blank and rule rows, colours and links
	// are not pica's; a short row's last cell spans.
	for _, tc := range []struct {
		src  string
		want error
	}{
		{"a | b\n^h | h", ErrTableHeader},
		{"a | b\n\nc | d", ErrTableRow},
		{"a | b\n---", ErrTableRow},
		{"@https://x.example a | b", ErrTableLink},
		{"a | b | c", tbl.ErrCells},
		{".. a note first", tbl.ErrNote},
	} {
		_, err := Parse("T\n\n.fmt 4L 4L\n" + tc.src + "\n.end\n")
		if !errors.Is(err, tc.want) || !errors.Is(err, ErrBadAttr) {
			t.Errorf("%q: err = %v, want %v", tc.src, err, tc.want)
		}
	}
	// Colours parse -- a row code, a column code, a cell mark -- and
	// reach a writer that sets them through Cells.
	cd := mustParse(t, "T\n\n.fmt /y 4L 4L/b\n:r a | b\n.end\n")
	if b := cd.Blocks[0].Table.Cells()[0].Cells; b[0].FG != 1 || b[0].BG != 3 || b[1].FG != 0 || b[1].BG != 3 {
		t.Errorf("colours %+v: want a red on the row's yellow, b on yellow (the row code over the column's blue)", b)
	}
	d := mustParse(t, "T\n\n.fmt 4L 4L 4R\n^k | v | n\nspan across\n.end\n")
	tl, err := d.Blocks[0].Table.Layout(20)
	if err != nil {
		t.Fatal(err)
	}
	if got := tl.Rows[0].Lines[0]; got != "span across" {
		t.Errorf("short row %q", got)
	}
}

func TestTableFixedWidthValidated(t *testing.T) {
	for _, bad := range []string{".fmt 0 3L 4R", ".fmt -5 3L 4R"} {
		src := "T\n\n" + bad + "\nh | h\n.end\n"
		if _, err := Parse(src); !errors.Is(err, ErrBadAttr) {
			t.Errorf("Parse(%q) err = %v, want ErrBadAttr", bad, err)
		}
	}
}

func TestQuoteBlock(t *testing.T) {
	d := mustParse(t, "T\n\n.quote\nWisdom of the\nancients endures.\n.attrib Aesop\n.end\n")
	b := d.Blocks[0]
	if b.Kind != QuoteBlk || b.Text != "Wisdom of the ancients endures." || b.Attrib != "Aesop" {
		t.Fatalf("quote block = %+v", b)
	}

	for _, bad := range []string{
		".quote\n.end",                        // empty
		".quote\ntext\n.attrib A\nmore\n.end", // content after .attrib
		".quote\ntext\n.attrib\n.end",         // .attrib without text
		".quote\n.attrib A\n.end",             // attribution only
		".attrib Aesop",                       // outside .quote
	} {
		if _, err := Parse("T\n\n" + bad + "\n"); !errors.Is(err, ErrBadAttr) {
			t.Errorf("Parse(%q) err = %v, want ErrBadAttr", bad, err)
		}
	}
	if _, err := Parse("T\n\n.quote\ntext\n"); !errors.Is(err, ErrUnterminatedBlock) {
		t.Errorf("unterminated .quote err = %v, want ErrUnterminatedBlock", err)
	}
}

func TestItemBlock(t *testing.T) {
	d := mustParse(t, "T\n\n.item first thing\n.item second thing\n")
	if len(d.Blocks) != 2 || d.Blocks[0].Kind != ItemBlk || d.Blocks[1].Kind != ItemBlk {
		t.Fatalf("blocks = %+v", d.Blocks)
	}
	if d.Blocks[0].Tight || !d.Blocks[1].Tight {
		t.Error("consecutive items should be tight after the first")
	}
	if _, err := Parse("T\n\n.item\n"); !errors.Is(err, ErrBadAttr) {
		t.Errorf("bare .item err = %v, want ErrBadAttr", err)
	}
}

func TestRemInvisible(t *testing.T) {
	// A comment neither ends a paragraph nor appears in output, and
	// is valid after the layout trailer.
	d := mustParse(t, "T\n\nalpha beta\n.rem hidden note\ngamma delta\n\n.width 20\n.rem trailing comment\n")
	if len(d.Blocks) != 1 || d.Blocks[0].Text != "alpha beta gamma delta" {
		t.Fatalf("comment split the paragraph: %+v", d.Blocks)
	}
	out := d.Text()
	if strings.Contains(out, "hidden") || strings.Contains(out, "trailing") {
		t.Errorf("comment leaked into output:\n%s", out)
	}
}

func TestByDate(t *testing.T) {
	d := mustParse(t, "T\n\n.by Pavlos\n.date 24 July 2026\n\nprose here\n")
	if got := d.Byline(); got != "by Pavlos -- 24 July 2026" {
		t.Errorf("Byline() = %q", got)
	}
	if d := mustParse(t, "T\n\n.date 24 July 2026\n"); d.Byline() != "24 July 2026" {
		t.Errorf("date-only Byline() = %q", d.Byline())
	}

	if _, err := Parse("T\n\n.by A\n.by B\n"); !errors.Is(err, ErrDuplicateAttr) {
		t.Errorf("duplicate .by err = %v, want ErrDuplicateAttr", err)
	}
	if _, err := Parse("T\n\nprose\n\n.by A\n"); !errors.Is(err, ErrMetaAfterContent) {
		t.Errorf(".by after content err = %v, want ErrMetaAfterContent", err)
	}
	if _, err := Parse("T\n\n.by\n"); !errors.Is(err, ErrBadAttr) {
		t.Errorf("bare .by err = %v, want ErrBadAttr", err)
	}
	if _, err := Parse("T\n\n.width 20\n.by A\n"); !errors.Is(err, ErrContentAfterTrail) {
		t.Errorf(".by in trailer err = %v, want ErrContentAfterTrail", err)
	}
}

func TestLangRemoved(t *testing.T) {
	// .lang was removed (DESIGN.t: admitted for a hypothetical
	// future, failing the vocabulary gate's demand test). The
	// closed vocabulary makes the removal loud, never silent.
	if _, err := Parse("T\n\n.lang el\n"); err == nil {
		t.Error("expected .lang to be an unknown-command error")
	}
}

func TestRightsMeta(t *testing.T) {
	d := mustParse(t, "T\n.rights © 2026 Pica Custody Ltd\n\nprose\n")
	if d.Rights != "© 2026 Pica Custody Ltd" {
		t.Errorf("Rights = %q", d.Rights)
	}
	if _, err := Parse("T\n.rights a\n.rights b\n"); !errors.Is(err, ErrDuplicateAttr) {
		t.Errorf("duplicate .rights err = %v", err)
	}
	if _, err := Parse("T\n\nprose\n\n.rights late\n"); !errors.Is(err, ErrMetaAfterContent) {
		t.Errorf(".rights after content err = %v", err)
	}
	out := d.Text()
	if !strings.HasSuffix(out, "\n© 2026 Pica Custody Ltd\n") {
		t.Errorf("text page does not close with the rights line:\n%s", out)
	}
}

func TestItemFillsLikeProse(t *testing.T) {
	// Unmarked lines directly under .item continue its text; a
	// blank line, a marked line, or the next .item ends it. .rem
	// is transparent, as it is for paragraphs.
	src := "T\n\n" +
		".item first item wraps\nonto a second source line\n" +
		".item second item\n.rem invisible\nstill the second item\n\n" +
		"a fresh paragraph\n\n" +
		".item third\n# Heading\n"
	d := mustParse(t, src)
	want := []struct {
		kind BlockKind
		text string
	}{
		{ItemBlk, "first item wraps onto a second source line"},
		{ItemBlk, "second item still the second item"},
		{ParaBlk, "a fresh paragraph"},
		{ItemBlk, "third"},
		{HeadingBlk, "Heading"},
	}
	if len(d.Blocks) != len(want) {
		t.Fatalf("blocks = %d, want %d: %+v", len(d.Blocks), len(want), d.Blocks)
	}
	for i, w := range want {
		if d.Blocks[i].Kind != w.kind || d.Blocks[i].Text != w.text {
			t.Errorf("block %d = kind %v %q, want kind %v %q",
				i, d.Blocks[i].Kind, d.Blocks[i].Text, w.kind, w.text)
		}
	}
}

func TestTextQuoteItemByline(t *testing.T) {
	// Explicit .width 40: the content is sized to wrap at that
	// measure, independent of the language default.
	src := "T\n\n.by A. Writer\n.date Today\n\n" +
		".quote\nThe quick brown fox jumps over the lazy dog again and again and again.\n.attrib Aesop\n.end\n\n" +
		".item first item that runs long enough to wrap onto a second line for sure\n.item second\n\n.width 40\n"
	d := mustParse(t, src)
	out := d.Text()
	lines := strings.Split(out, "\n")
	if lines[1] != "by A. Writer -- Today" {
		t.Errorf("byline = %q", lines[1])
	}

	var quote, attrib, items []string
	for _, ln := range lines {
		switch {
		case strings.HasSuffix(ln, "-- Aesop"):
			attrib = append(attrib, ln)
		case strings.HasPrefix(ln, "  The") || strings.HasPrefix(ln, "  again"):
			quote = append(quote, ln)
		case strings.HasPrefix(ln, "• "):
			items = append(items, ln)
		}
	}
	if len(quote) == 0 {
		t.Errorf("no indented quote lines:\n%s", out)
	}
	for _, ln := range quote {
		if utf8.RuneCountInString(ln) > 40-QuoteIndent {
			t.Errorf("quote line exceeds inset measure: %q", ln)
		}
	}
	if len(attrib) != 1 || utf8.RuneCountInString(attrib[0]) != 40-QuoteIndent {
		t.Errorf("attrib not right-aligned to width-%d: %q", QuoteIndent, attrib)
	}
	if len(items) != 2 {
		t.Errorf("item lines = %q, want 2 bulleted", items)
	}
	// Continuation of the first item hangs under the bullet.
	found := false
	for i, ln := range lines {
		if strings.HasPrefix(ln, "• first") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  ") {
			found = true
		}
	}
	if !found {
		t.Errorf("no hanging continuation line:\n%s", out)
	}
}

func TestTitleCannotBeCommand(t *testing.T) {
	// A dot command in title position is an error, not a title
	// that silently swallows the layout.
	_, err := Parse(".width 40\n\nBody.\n")
	if !errors.Is(err, ErrEmptyDoc) {
		t.Fatalf("Parse with command as first line: err=%v, want ErrEmptyDoc", err)
	}
}

func TestParse_ErrorPrecision(t *testing.T) {
	// Each malformed line names its actual fault and wraps the
	// sentinel that classifies it.
	tests := []struct {
		name, src string
		want      error
		msg       string
	}{
		{"width without spec", "T\n\n.fmt 3\na | b\n.end\n", ErrTableRelative, "every column a width"},
		{".end in trailer", "T\n\nBody.\n\n.width 40\n.end\n", ErrStrayEnd, ".end"},
		{"empty table", "T\n\n.fmt 4L\n.end\n", ErrTableEmpty, "no rows under it"},
		{"third heading level", "T\n\n### deep\n", ErrBadAttr, "two levels"},
		{"bad layout value", "T\n\n.cols 9\n", ErrBadAttr, "want 1-6"},
		{"unterminated reports opener line", "T\n\n\n.quote\nwords\n", ErrUnterminatedBlock, "opened at line 4"},
		{"rights after content", "T\n\nBody.\n\n.rights Me\n", ErrMetaAfterContent, ".rights"},
	}
	for _, tc := range tests {
		_, err := Parse(tc.src)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%s: err = %q, want it to mention %q", tc.name, err, tc.msg)
		}
	}
	// A header-only table is content, not empty.
	if _, err := Parse("T\n\n.fmt 4L\n^a\n.end\n"); err != nil {
		t.Errorf("header-only table rejected: %v", err)
	}
}

func TestText_TableNotesAndTotalsOrder(t *testing.T) {
	// Lines() order through the text writer: header, its notes, the
	// separator, rows with their notes, and a total row under its
	// own rule.
	src := "T\n\n.fmt 6L 6N\n^Client | Amt\n.. | eur\nAlpha | 10.00\n.. prime | \nBeta | 2.50\n= Total | 12.50\n.end\n"
	out := mustParse(t, src).Text()
	want := strings.Join([]string{
		"T",
		"",
		"Client Amt",
		"       eur",
		"------ ------",
		"Alpha   10.00",
		"prime",
		"Beta     2.50",
		"------ ------",
		"Total   12.50",
	}, "\n") + "\n"
	if out != want {
		t.Errorf("Text():\n%s\nwant:\n%s", out, want)
	}
}

func TestAttribLines(t *testing.T) {
	// The attribution right-aligns to the quote's right margin on the
	// quote's measure (width - 2*QuoteIndent), turned over when it is
	// longer.
	tests := []struct {
		attrib string
		width  int
		want   string
	}{
		{"Aesop", 20, "          -- Aesop"},
		{"Somebody Very Long-Winded", 16, "   -- Somebody|          Very|   Long-Winded"},
		{"", 10, "     -- "},
	}
	for _, tc := range tests {
		if got := strings.Join(attribLines(tc.attrib, tc.width), "|"); got != tc.want {
			t.Errorf("attribLines(%q, %d) = %q, want %q", tc.attrib, tc.width, got, tc.want)
		}
	}
}

func TestTurnLines(t *testing.T) {
	// A verbatim line longer than the page turns at a space, or where
	// it is full; the rest hangs under it, two cells in from its own
	// indent.
	got := strings.Join(TurnLines([]string{
		"fits exactly 16.",
		"LCRA 100550Z 29012KT 9999",
		"  if err := f(); err != nil {",
		"0123456789abcdefghijklmnop",
		"",
	}, 16), "\n")
	want := strings.Join([]string{
		"fits exactly 16.",
		"LCRA 100550Z ⏎",
		"  29012KT 9999",
		"  if err := ⏎",
		"    f(); err ⏎",
		"    != nil {",
		"0123456789abcde⏎",
		"  fghijklmnop",
		"",
	}, "\n")
	if got != want {
		t.Errorf("TurnLines =\n%s\nwant\n%s", got, want)
	}
}

func TestItemGeometry(t *testing.T) {
	// The bullet and its space are exactly the item indent, so the
	// first line and the turnover lines start the text in the same
	// column.
	if utf8.RuneCountInString(Bullet+" ") != ItemIndent {
		t.Errorf("utf8.RuneCountInString(Bullet+\" \") = %d, want ItemIndent %d", utf8.RuneCountInString(Bullet+" "), ItemIndent)
	}
}

func TestRemMayPrecedeTitle(t *testing.T) {
	doc, err := Parse(".rem draft\n\nT\n\nBody.\n")
	if err != nil || doc.Title != "T" {
		t.Fatalf("Parse: title=%q err=%v", doc.Title, err)
	}
}

func TestCRLFSource(t *testing.T) {
	doc, err := Parse("T\r\n\r\n.pre\r\nabc\r\n.end\r\n\r\npara\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Blocks[0].Lines[0] != "abc" {
		t.Fatalf(".pre line kept CR: %q", doc.Blocks[0].Lines[0])
	}
	if doc.Blocks[1].Text != "para" {
		t.Fatalf("para = %q", doc.Blocks[1].Text)
	}
}

func TestTabAfterCommandWord(t *testing.T) {
	doc, err := Parse("T\n\n.item\tfoo\n.item  \t bar\n")
	if err != nil || len(doc.Blocks) != 2 || doc.Blocks[0].Text != "foo" || doc.Blocks[1].Text != "bar" {
		t.Fatalf("Parse: %+v err=%v", doc.Blocks, err)
	}
}

func TestTableSpecColumn(t *testing.T) {
	// A spec error names its column in the line, wherever the spec
	// starts; the old headerless "-" is such an error.
	for src, col := range map[string]string{
		"T\n\n.fmt 40 - 5L\n1\n.end\n":   "column 9",
		"T\n\n.fmt 40  -  5L\n1\n.end\n": "column 10",
		"T\n\n.fmt\t- 5L\n1\n.end\n":     "column 6",
	} {
		if _, err := Parse(src); err == nil || !strings.Contains(err.Error(), col) {
			t.Errorf("Parse(%q): %v, want %s", src, err, col)
		}
	}
}

func TestTableLayoutErrorAtParse(t *testing.T) {
	// A table that cannot fit the document width is a parse error
	// (so pica check rejects it), with the .fmt line number.
	_, err := Parse("T\n\n.fmt 50L 50L\na|b\nc|d\n.end\n")
	if err == nil || !errors.Is(err, tbl.ErrFit) || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("Parse: err=%v, want tbl.ErrFit at line 3", err)
	}
	// The same table fits once the trailer widens the page.
	if _, err := Parse("T\n\n.fmt 50L 50L\na|b\nc|d\n.end\n\n.width 120\n"); err != nil {
		t.Fatalf("Parse with .width 120: %v", err)
	}
}

func TestEmptyPreSeparatesNothing(t *testing.T) {
	doc, err := Parse("T\n\n.pre\n.end\nafter\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Blocks) != 1 || doc.Blocks[0].Tight {
		t.Fatalf("blocks=%+v", doc.Blocks)
	}
}

func TestSourceText(t *testing.T) {
	// A byte order mark is the editor's; a letter and its accent typed
	// apart are one rune, so widths and hyphenation count one.
	// Soft hyphens and zero-width spaces, pasted with text, are none.
	d := mustParse(t, "\ufeff.rem a comment\nΘεσσαλονι\u0301κη\n\nGe\u00adne\u0300\u200bve\n")
	if d.Title != "Θεσσαλονίκη" || d.Blocks[0].Text != "Genève" {
		t.Errorf("title %q, prose %q", d.Title, d.Blocks[0].Text)
	}
	if _, err := Parse("T\n\nfine\nnot \xff fine\n"); !errors.Is(err, ErrNotUTF8) || !strings.Contains(err.Error(), "line 4") {
		t.Errorf("invalid UTF-8: %v", err)
	}
}

func TestPreTabs(t *testing.T) {
	// A tab in a listing runs to the next stop of eight; elsewhere it
	// is a space between words.
	d := mustParse(t, "T\n\n.pre\n\tif err != nil {\n\t\treturn\nab\tc\n.end\n\na\tb\n")
	want := []string{"        if err != nil {", "                return", "ab      c"}
	if got := d.Blocks[0].Lines; !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
	if out := d.Text(); strings.Contains(out, "\t") {
		t.Errorf("a tab reached the page: %q", out)
	}
}

func TestHeadingMarks(t *testing.T) {
	// The mark ends at a space or a tab, as a command word does.
	d := mustParse(t, "T\n\n#\tOne\n##  Two\n#hash is prose\n")
	if b := d.Blocks; b[0].Text != "One" || b[1].Text != "Two" || b[1].Level != 2 || b[2].Kind != ParaBlk {
		t.Errorf("blocks %+v", b)
	}
	// A mark alone is an error: pica fmt would join it to the line
	// beneath and make a heading of a paragraph.
	for _, src := range []string{"T\n\n#\ntext\n", "T\n\n## \n", "T\n\n###\n"} {
		if _, err := Parse(src); !errors.Is(err, ErrBadAttr) {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestLinkSchemes(t *testing.T) {
	for _, u := range []string{"https://a.example/x:y", "HTTP://a.example", "mailto:a@b.example", "tel:+35722000000", "geo:34.7,33.0", "notes.html", "/a/b?c=d:e", "#top", "2026/a:b"} {
		mustParse(t, "T\n\n.link "+u+" Title\n")
	}
	// A URL that is code is refused, not carried into the HTML.
	for _, u := range []string{"javascript:alert(1)", "JavaScript:alert(1)", "data:text/html,x", "vbscript:x", "file:///etc/passwd"} {
		if _, err := Parse("T\n\n.link " + u + " Title\n"); !errors.Is(err, ErrBadAttr) {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestNumberedItems(t *testing.T) {
	// A number an item opens with takes the bullet's place, and the text
	// hangs under itself; the numbers of a list line up.
	var ten strings.Builder
	for n := 1; n <= 10; n++ {
		fmt.Fprintf(&ten, ".item %d. x\n", n)
	}
	src := "T\n\n.item 1. first\n.item 2. second, on\ntwo source lines\n\nbreak\n\n" + ten.String() + "\n.width 20\n"
	d := mustParse(t, src)
	want := "T\n\n1. first\n2. second, on two\n   source lines\n\nbreak\n\n 1. x\n 2. x\n 3. x\n 4. x\n 5. x\n 6. x\n 7. x\n 8. x\n 9. x\n10. x\n"
	if got := d.Text(); got != want {
		t.Errorf("text\n%s\nwant\n%s", got, want)
	}
	if h := d.HTML(); !strings.Contains(h, "<ol>\n<li value=\"1\">first</li>\n<li value=\"2\">second, on two source lines</li>\n</ol>\n<p>") ||
		!strings.Contains(h, `<li value="9">x</li>`) {
		t.Errorf("html\n%s", h)
	}
	if out, err := Format(src); err != nil || !strings.Contains(out, ".item 2. second, on two source lines\n") {
		t.Errorf("fmt: %v\n%s", err, out)
	}

	marks := func(src string) string {
		var out []string
		for _, b := range mustParse(t, "T\n\n"+src).Blocks {
			out = append(out, b.Mark())
		}
		return strings.Join(out, "|")
	}
	for src, want := range map[string]string{
		// A list begins where its first number says, blank lines and all.
		".item 9. a\n\n.item 10. b\n":                        " 9.|10.",
		".item 1. a\n.item 2. b\n\n.item 1. c\n.item 2. d\n": "1.|2.|1.|2.", // two lists
		".item 1. a\n.item b\n.item 1. c\n":                  "1.|•|1.",
		".item 2026. A year\n.item 1.5 metres\n.item 3.\n":   "•|•|•",
		".item 0. a\n.item 1. b\n":                           "0.|1.",
	} {
		if got := marks(src); got != want {
			t.Errorf("%q: marks %q, want %q", src, got, want)
		}
	}
	for src, want := range map[string]string{
		".item 1. a\n.item 3. b\n":   "item 3 follows item 1 (line 4)",
		".item 1. a\n\n.item 3. b\n": "item 3 follows item 1 (line 5)",
		".item 2. a\n.item 1. b\n":   "item 1 follows item 2 (line 4)",
	} {
		if _, err := Parse("T\n\n" + src); !errors.Is(err, ErrBadAttr) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}
}
