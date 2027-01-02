// Parse: source text -> Doc, the typed block model consumed by the
// writers. The language is specified in doc.go.
package pica

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"repani.com/typeset/tbl"
	"repani.com/typeset/wrap"
)

// BlockKind classifies a Doc block.
type BlockKind int

const (
	ParaBlk    BlockKind = iota // flowing prose; writers wrap it
	HeadingBlk                  // section (#) or subsection (##) heading; see Level
	TableBlk                    // structured table
	PreBlk                      // verbatim lines; atomic for column flow
	RuleBlk                     // horizontal rule
	LinkBlk                     // .link reference: URL and optional title
	QuoteBlk                    // .quote: indented prose, optional attribution
	ItemBlk                     // .item: one bulleted or numbered list item
	TermBlk                     // .term: a labelled entry, the label run in; see Label
)

// Block is one element of a parsed document.
type Block struct {
	Kind   BlockKind
	Text   string   // Para/Quote/Item/Term: unwrapped prose. Heading: text. LinkBlk: the URL.
	Label  string   // Term: the label (never empty). LinkBlk: the title ("" = none). Item: its number, "3." ("" = a bullet)
	Attrib string   // Quote: attribution line ("" = none)
	Table  *Table   // TableBlk
	Lines  []string // Pre
	Repeat int      // Pre: leading lines a splitting writer repeats
	Level  int      // Heading: 1 (section) or 2 (subsection)
	// Tight marks a block that was contiguous with the previous one
	// in the source (no blank line between); writers preserve that.
	Tight bool
	// More marks a TableBlk that is a later grid of the .fmt block
	// before it (a full .fmt inside the block): one box with it, which
	// the form layout outlines as one. Such a block is also Tight.
	More bool
	// Line is the 1-based source line that opened the block (the
	// command line, or the first line of a paragraph); it only
	// serves error messages.
	Line int
}

// Trailer holds the document-global attributes from the layout
// trailer, with defaults applied.
type Trailer struct {
	Width  int    // characters per line/column
	Paper  string // "a4", "a5", or "letter"
	Cols   int    // pdf columns per page
	Font   string // "sans" or "mono"; proportional writers honor it
	Layout string // "flow", "report" or "form"; the PDF writer honors it
}

// The range of .width: the narrowest and widest measures a document
// may declare.
const (
	minWidth = 10
	maxWidth = 200
)

// defaultTrailer is the layout of a document with no trailer.
func defaultTrailer() Trailer {
	return Trailer{Width: 80, Paper: "a4", Cols: 1, Font: "sans", Layout: "flow"}
}

// Doc is a parsed document.
type Doc struct {
	Title   string
	By      string // .by byline ("" = none)
	Date    string // .date dateline ("" = none)
	Rights  string // .rights imprint/copyright notice ("" = none)
	Trailer Trailer
	Blocks  []Block

	typeset bool
}

// Byline renders the .by/.date header line: "by BY -- DATE" with
// whichever parts are present, "" when neither is set. Every writer
// uses it, so the header stays identical across surfaces, but for the
// dash of a Typeset document.
func (d *Doc) Byline() string {
	between := " -- "
	if d.typeset {
		between = dash
	}
	switch {
	case d.By != "" && d.Date != "":
		return "by " + d.By + between + d.Date
	case d.By != "":
		return "by " + d.By
	default:
		return d.Date
	}
}

// dash is the typescript's dash, a word "--", as a printer sets it: the
// em dash it stands for, held to the word before it so that no line
// opens with one.
const dash = "\u00a0— "

// Typeset is d with the typewriter's marks of its prose set as a printer
// sets them, its dashes (dash) and its quotation marks (curled): for
// HTML and the sans PDF. The text page and a mono PDF keep what was
// typed, and so do verbatim lines everywhere. Table cells are data and
// keep it too, but in what sets as prose -- a header, a note, a P column
// -- the quotation marks are curled, which moves nothing on the grid.
func (d *Doc) Typeset() *Doc {
	set := func(s *string) { *s = curled(strings.ReplaceAll(*s, " -- ", dash)) }
	out := *d
	out.typeset = true
	set(&out.Title)
	set(&out.By)
	set(&out.Rights)
	out.Blocks = slices.Clone(d.Blocks)
	for i := range out.Blocks {
		b := &out.Blocks[i]
		if b.Kind != LinkBlk {
			set(&b.Text)
		}
		set(&b.Label)
		set(&b.Attrib)
		if b.Table != nil {
			b.Table = &Table{tt: b.Table.tt, typeset: true}
		}
	}
	return &out
}

// Sentinel errors for Parse. ErrBadAttr covers every malformed
// line in the closed vocabulary -- a command with a bad or missing
// value, a command out of its place (.attrib outside .quote, a
// third heading level), an empty block; the wrapping message names
// the fault.
var (
	ErrNotUTF8           = errors.New("pica: the source is not UTF-8")
	ErrEmptyDoc          = errors.New("pica: document has no title line")
	ErrUnknownCommand    = errors.New("pica: unknown dot command")
	ErrUnterminatedBlock = errors.New("pica: block without .end")
	ErrStrayEnd          = errors.New("pica: .end without an open block")
	ErrContentAfterTrail = errors.New("pica: content after a layout command")
	ErrDuplicateAttr     = errors.New("pica: duplicate command")
	ErrBadAttr           = errors.New("pica: invalid command or value")
	ErrMetaAfterContent  = errors.New("pica: metadata commands (.by, .date, .rights) must precede content")
	ErrUnclosedEmph      = errors.New("pica: unclosed emphasis (opening _ without a closing _ in the same block)")
)

// isDotCommand applies the wire lexing rule: a dot followed by a
// lowercase letter opens a command; ". " and ".." begin ordinary
// text.
func isDotCommand(trimmed string) bool {
	return len(trimmed) >= 2 && trimmed[0] == '.' &&
		trimmed[1] >= 'a' && trimmed[1] <= 'z'
}

// isRule reports a horizontal rule: 3+ dashes and nothing else.
func isRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	for _, r := range trimmed {
		if r != '-' {
			return false
		}
	}
	return true
}

// parser carries the scan state.
type parser struct {
	line     int // 1-based line being parsed
	paraLine int // line that opened the accumulating paragraph
	doc      *Doc
	para     []string // accumulating prose lines
	blankRun bool     // a blank line precedes the next block
	openItem bool     // the prose is the text of the last block, an .item or .term
	attrs    map[string]bool
}

// inTrail reports whether the layout trailer has started (a layout
// command has been seen), after which only layout commands may
// follow.
func (p *parser) inTrail() bool { return len(p.attrs) > 0 }

// sourceLines splits a source into its lines. CRLF is accepted
// everywhere: the CR is line ending, never content, so .pre lines do
// not keep it. A byte order mark is an editor's, not the document's,
// and the soft hyphens and zero-width spaces that pasted text carries
// are no characters of a page. NFC makes one rune of a letter and its
// accent, which every width and every hyphenation pattern counts on.
func sourceLines(src string) []string {
	src = invisible.Replace(strings.TrimPrefix(src, "\ufeff"))
	return strings.Split(strings.TrimRight(norm.NFC.String(src), "\n"), "\n")
}

var invisible = strings.NewReplacer("\r\n", "\n", "\u00ad", "", "\u200b", "")

// Parse turns source text into a Doc.
func Parse(src string) (*Doc, error) {
	lines := sourceLines(src)
	for i, line := range lines {
		if !utf8.ValidString(line) {
			return nil, fmt.Errorf("%w (line %d)", ErrNotUTF8, i+1)
		}
	}
	p := &parser{
		doc:   &Doc{Trailer: defaultTrailer()},
		attrs: map[string]bool{},
	}

	// Title: the first non-blank line that is not a comment (.rem
	// is valid anywhere, including above the title).
	i := 0
	for i < len(lines) && (strings.TrimSpace(lines[i]) == "" || commandWord(strings.TrimSpace(lines[i])) == ".rem") {
		i++
	}
	if i == len(lines) {
		return nil, ErrEmptyDoc
	}
	if isDotCommand(strings.TrimSpace(lines[i])) {
		// Any other command in title position would be taken
		// literally as the title and silently not applied.
		return nil, fmt.Errorf("%w: line %d is a command, not a title", ErrEmptyDoc, i+1)
	}
	p.doc.Title = strings.TrimSpace(lines[i])
	p.blankRun = true
	i++

	for ; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		n := i + 1 // 1-based line number for errors
		p.line = n

		if trimmed == "" {
			p.flush()
			p.blankRun = true
			continue
		}

		if isDotCommand(trimmed) {
			var err error
			i, err = p.command(lines, i, trimmed)
			if err != nil {
				return nil, err
			}
			continue
		}

		if p.inTrail() {
			return nil, fmt.Errorf("%w (line %d)", ErrContentAfterTrail, n)
		}

		switch mark, text := splitCommand(trimmed); {
		case isRule(trimmed):
			p.flush()
			p.add(Block{Kind: RuleBlk})

		case mark == "###":
			// Two heading levels, deliberately and permanently: a
			// third would be silent structure rot, so it is loud.
			return nil, fmt.Errorf("%w: \"###\" heading: headings have two levels (line %d)", ErrBadAttr, n)

		case mark == "#" || mark == "##":
			if text == "" {
				return nil, fmt.Errorf("%w: %s wants the heading's text (line %d)", ErrBadAttr, mark, n)
			}
			p.flush()
			p.add(Block{Kind: HeadingBlk, Text: text, Level: len(mark)})

		default:
			// Everything unmarked is prose -- fill mode, as in
			// troff. Aligned or preformatted content must say .pre;
			// the parser never infers structure from spacing. An
			// unmarked line directly under an .item or .term
			// continues that block's text (flush): both fill exactly
			// as paragraphs do, so hard-wrapped source means the same
			// thing everywhere (a .term's text is entirely such
			// lines; its command line holds only the label).
			if len(p.para) == 0 {
				p.paraLine = n
			}
			p.para = append(p.para, trimmed)
		}
	}
	p.flush()
	if err := numberItems(p.doc.Blocks); err != nil {
		return nil, err
	}
	// Tables are fitted to the document width, which is known only
	// once the trailer has been read; a table that cannot fit is a
	// document error, reported here so that Parse (and therefore
	// pica check) rejects every document a writer would reject.
	for _, b := range p.doc.Blocks {
		switch b.Kind {
		case TableBlk:
			if _, err := b.Table.Columns(p.doc.Trailer.Width); err != nil {
				return nil, err
			}
		case TermBlk:
			// A label with nothing beneath it is not an entry.
			if b.Text == "" {
				return nil, fmt.Errorf("%w: .term %q wants text on the lines beneath it (line %d)", ErrBadAttr, b.Label, b.Line)
			}
			fallthrough
		case ParaBlk, QuoteBlk, ItemBlk:
			// Emphasis lives only in flowing prose, and every span
			// must close inside its block: an unclosed opener is
			// rejected here, so writers only ever see balanced text.
			if emphUnclosed(b.Text) {
				return nil, fmt.Errorf("%w (line %d)", ErrUnclosedEmph, b.Line)
			}
		}
	}
	return p.doc, nil
}

// command dispatches a dot command at lines[i] and returns the new
// scan index. The vocabulary is closed: anything unrecognized is an
// error.
func (p *parser) command(lines []string, i int, trimmed string) (int, error) {
	n := i + 1
	word, rest := splitCommand(trimmed)

	// A comment is invisible everywhere -- it neither ends a
	// paragraph nor counts as content in the trailer.
	if word == ".rem" {
		return i, nil
	}

	if handled, err := p.trailerCommand(word, rest, n); handled || err != nil {
		return i, err
	}

	// A stray .end is a stray .end wherever it sits, the trailer
	// included.
	if word == ".end" {
		return 0, fmt.Errorf("%w (line %d)", ErrStrayEnd, n)
	}

	if p.inTrail() {
		return 0, fmt.Errorf("%w (line %d)", ErrContentAfterTrail, n)
	}

	switch word {
	case ".by", ".date", ".rights":
		return i, p.meta(word, rest, n)

	case ".quote":
		p.flush()
		body, next, err := collectUntilEnd(lines, i, ".quote")
		if err != nil {
			return 0, err
		}
		blk, err := parseQuoteBlock(body, n)
		if err != nil {
			return 0, err
		}
		p.add(blk)
		return next, nil

	case ".attrib":
		return 0, fmt.Errorf("%w: .attrib outside .quote (line %d)", ErrBadAttr, n)

	case ".item":
		if rest == "" {
			return 0, fmt.Errorf("%w: .item wants text (line %d)", ErrBadAttr, n)
		}
		p.flush()
		p.add(Block{Kind: ItemBlk})
		p.openItem, p.para = true, []string{rest}
		return i, nil

	case ".term":
		// The label is the argument; the text is the unmarked
		// lines beneath, collected exactly as an item's are. An
		// entry with no text is rejected once the block closes
		// (see the Term check after the scan).
		if rest == "" {
			return 0, fmt.Errorf("%w: .term wants a label (line %d)", ErrBadAttr, n)
		}
		p.flush()
		p.add(Block{Kind: TermBlk, Label: rest})
		p.openItem = true
		return i, nil

	case ".pre":
		p.flush()
		repeat := 0
		if rest != "" {
			v, err := strconv.Atoi(rest)
			if err != nil || v < 0 {
				return 0, fmt.Errorf("%w: .pre %q: the repeat count must be a non-negative integer (line %d)", ErrBadAttr, rest, n)
			}
			repeat = v
		}
		body, next, err := collectUntilEnd(lines, i, ".pre")
		if err != nil {
			return 0, err
		}
		if len(body) == 0 {
			return next, nil // renders nothing, so it separates nothing
		}
		pre := make([]string, len(body))
		for k, line := range body {
			pre[k] = expandTabs(line)
		}
		p.add(Block{Kind: PreBlk, Lines: pre, Repeat: repeat})
		return next, nil

	case ".fmt":
		p.flush()
		_, next, err := collectUntilEnd(lines, i, ".fmt")
		if err != nil {
			return 0, err
		}
		blks, err := parseTableBlock(lines[i:next], n)
		if err != nil {
			return 0, err
		}
		for _, b := range blks {
			p.add(b) // the first as written, every later grid Tight
		}
		return next, nil

	case ".link":
		// .link URL [TITLE...]: the first field is the URL (which
		// cannot contain a literal space), everything after it is
		// the title phrase; writers that can render real links
		// show the title as the anchor text.
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return 0, fmt.Errorf("%w: .link wants URL [TITLE] (line %d)", ErrBadAttr, n)
		}
		if scheme, _, ok := strings.Cut(fields[0], ":"); ok && !strings.ContainsAny(scheme, "/?#") {
			// A URL a reader follows, or one relative to the page: a
			// javascript: or data: URL is code, and a document runs none.
			switch strings.ToLower(scheme) {
			case "http", "https", "mailto", "tel", "geo":
			default:
				return 0, fmt.Errorf("%w: .link %s: want an http, https, mailto, tel or geo URL, or a relative one (line %d)", ErrBadAttr, fields[0], n)
			}
		}
		p.flush()
		p.add(Block{Kind: LinkBlk, Text: fields[0], Label: strings.Join(fields[1:], " ")})
		return i, nil
	}

	return 0, fmt.Errorf("%w: %s (line %d)", ErrUnknownCommand, word, n)
}

// trailerCommand recognizes and applies a layout trailer command,
// owning the whole trailer mechanism (vocabulary, duplicate check,
// validation) in one place. Returns handled == false for words that
// are not layout commands.
func (p *parser) trailerCommand(word, rest string, n int) (handled bool, err error) {
	bad := func(want string) (bool, error) {
		return true, fmt.Errorf("%w: %s %q: want %s (line %d)", ErrBadAttr, word, rest, want, n)
	}
	set := func(apply func()) (bool, error) {
		p.flush()
		if p.attrs[word] {
			return true, fmt.Errorf("%w: %s (line %d)", ErrDuplicateAttr, word, n)
		}
		p.attrs[word] = true
		apply()
		return true, nil
	}

	switch word {
	case ".width":
		v, err := strconv.Atoi(rest)
		if err != nil || v < minWidth || v > maxWidth {
			return bad(fmt.Sprintf("%d-%d", minWidth, maxWidth))
		}
		return set(func() { p.doc.Trailer.Width = v })
	case ".paper":
		switch rest {
		case "a4", "a5", "letter":
			return set(func() { p.doc.Trailer.Paper = rest })
		default:
			return bad("a4, a5, or letter")
		}
	case ".cols":
		v, err := strconv.Atoi(rest)
		if err != nil || v < 1 || v > 6 {
			return bad("1-6")
		}
		return set(func() { p.doc.Trailer.Cols = v })
	case ".font":
		switch rest {
		case "mono", "sans":
			return set(func() { p.doc.Trailer.Font = rest })
		default:
			return bad("mono or sans")
		}
	case ".layout":
		switch rest {
		case "flow", "report", "form":
			return set(func() { p.doc.Trailer.Layout = rest })
		default:
			return bad("flow, report or form")
		}
	}
	return false, nil
}

// meta handles the metadata commands (.by, .date, .rights): each
// must precede all content blocks and appear at most once.
func (p *parser) meta(word, rest string, n int) error {
	if rest == "" {
		return fmt.Errorf("%w: %s wants text (line %d)", ErrBadAttr, word, n)
	}
	if len(p.doc.Blocks) > 0 || len(p.para) > 0 {
		return fmt.Errorf("%w: %s (line %d)", ErrMetaAfterContent, word, n)
	}
	field := &p.doc.By
	switch word {
	case ".date":
		field = &p.doc.Date
	case ".rights":
		field = &p.doc.Rights
	}
	if *field != "" {
		return fmt.Errorf("%w: %s (line %d)", ErrDuplicateAttr, word, n)
	}
	*field = rest
	return nil
}

// parseQuoteBlock builds a Quote from a .quote body: the non-blank
// lines fill as one paragraph; an optional final ".attrib WHO" line
// sets the attribution. Content after .attrib, a second .attrib, or
// an empty quote is an error.
func parseQuoteBlock(body []string, atLine int) (Block, error) {
	var prose []string
	attrib := ""
	for _, line := range body {
		trimmed := strings.TrimSpace(line)
		word, rest := splitCommand(trimmed)
		switch {
		case trimmed == "":

		case attrib != "":
			return Block{}, fmt.Errorf("%w: .quote content after .attrib (line %d)", ErrBadAttr, atLine)

		case word == ".attrib":
			rest = strings.TrimSpace(rest)
			if rest == "" {
				return Block{}, fmt.Errorf("%w: .attrib wants text (line %d)", ErrBadAttr, atLine)
			}
			attrib = rest

		default:
			prose = append(prose, trimmed)
		}
	}
	if len(prose) == 0 {
		return Block{}, fmt.Errorf("%w: empty .quote (line %d)", ErrBadAttr, atLine)
	}
	return Block{Kind: QuoteBlk, Text: strings.Join(prose, " "), Attrib: attrib}, nil
}

func (p *parser) add(b Block) {
	// blankRun starts true, so the first block is never Tight.
	b.Tight = !p.blankRun
	if b.Line == 0 {
		b.Line = p.line
	}
	p.doc.Blocks = append(p.doc.Blocks, b)
	p.blankRun = false
	p.openItem = false
}

// flush closes the accumulating prose: the text of the open .item or
// .term, else a paragraph (a blank line or any marked line ends both).
func (p *parser) flush() {
	if len(p.para) > 0 {
		text := strings.Join(p.para, " ")
		if p.openItem {
			p.doc.Blocks[len(p.doc.Blocks)-1].Text = text
		} else {
			p.add(Block{Kind: ParaBlk, Text: text, Line: p.paraLine})
		}
		p.para = nil
	}
	p.openItem = false
}

// numberItems moves the number an item's text opens with, "3. Drill the
// hole", into its label, right-aligned in spaces among those of its
// list: numbered items one after another, blank lines between them or
// not, but for a 1 after a blank line, which begins the next list. A
// list may begin at any number and never skips one.
func numberItems(blocks []Block) error {
	for i := 0; i < len(blocks); {
		first, last := i, 0
		for ; i < len(blocks) && blocks[i].Kind == ItemBlk; i++ {
			b := &blocks[i]
			n, text := itemNumber(b.Text)
			if n < 0 || i > first && n == 1 && !b.Tight {
				break
			}
			if i > first && n != last+1 {
				return fmt.Errorf("%w: item %d follows item %d (line %d)", ErrBadAttr, n, last, b.Line)
			}
			b.Label, b.Text, last = strconv.Itoa(n)+".", text, n
		}
		for k := first; k < i; k++ {
			blocks[k].Label = fmt.Sprintf("%*s", len(blocks[i-1].Label), blocks[k].Label)
		}
		if i == first {
			i++
		}
	}
	return nil
}

// itemNumber splits the number an item's text opens with -- three digits
// at most, a full stop and a space, so that a year is a word -- from the
// rest, or returns -1.
func itemNumber(text string) (int, string) {
	digits, rest, ok := strings.Cut(text, ". ")
	if !ok || len(digits) > 3 || strings.Trim(digits, "0123456789") != "" {
		return -1, text
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return -1, text
	}
	return n, strings.TrimSpace(rest)
}

// Mark is what stands before an item's text: its number, or a bullet.
func (b Block) Mark() string {
	if b.Label != "" {
		return b.Label
	}
	return Bullet
}

// collectUntilEnd gathers the lines after the block opener at
// lines[open] until a lone ".end", returning the body and the index
// of the .end line.
func collectUntilEnd(lines []string, open int, kind string) ([]string, int, error) {
	for j := open + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == ".end" {
			return lines[open+1 : j], j, nil
		}
	}
	return nil, 0, fmt.Errorf("%w: %s opened at line %d", ErrUnterminatedBlock, kind, open+1)
}

// parseTableBlock builds the TableBlks of a .fmt block: lines are the
// block from its opening .fmt to the line before its .end, the first
// at source line atLine. Each .fmt line is a format, tbl's: the first
// full, a later full one beginning the next grid -- a TableBlk of its
// own, Tight, so it stacks under the one before -- and a relative one
// changing the format of the rows under it. Every other line is a row
// in tbl's grammar: "^" a header, "=" a total, ".." a note. A full
// format with no rows under it is an error, like an empty .quote.
// Every refusal wraps ErrBadAttr and the error that names it, a
// *tbl.Error at its line and column.
func parseTableBlock(lines []string, atLine int) ([]Block, error) {
	bad := func(err error) ([]Block, error) { return nil, fmt.Errorf("%w: %w", ErrBadAttr, err) }
	var (
		fs   tbl.Formats
		fm   tbl.Format
		out  []Block
		t    *Table
		tAt  int
		tCol int
	)
	empty := func() error {
		return &tbl.Error{Line: tAt, Col: tCol, Err: ErrTableEmpty}
	}
	for i, line := range lines {
		n := atLine + i
		trimmed := strings.TrimSpace(line)
		if commandWord(trimmed) != ".fmt" {
			r, err := tbl.ParseRow(line, n, 1)
			if err == nil {
				err = t.add(fm, r)
			}
			if err != nil {
				return bad(err)
			}
			continue
		}
		_, rest := splitCommand(trimmed)
		col := 1
		if at := strings.LastIndex(line, rest); rest != "" && at >= 0 {
			col = utf8.RuneCountInString(line[:at]) + 1
		}
		var full bool
		var err error
		if fm, full, err = fs.Apply(rest, n, col); err != nil {
			return bad(err)
		}
		if full {
			if t != nil && t.tt.Len() == 0 {
				return bad(empty())
			}
			t, tAt, tCol = new(Table), n, col
			out = append(out, Block{Kind: TableBlk, Table: t, Line: n, More: len(out) > 0})
		}
	}
	if t.tt.Len() == 0 {
		return bad(empty())
	}
	return out, nil
}

// expandTabs sets each tab of a verbatim line as spaces to the next
// stop of eight, where a terminal shows it: no page has a tab.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	col := 0
	for _, r := range line {
		if r == '\t' {
			n := 8 - col%8
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// commandWord returns the dot command word of a trimmed line
// ("" when the line is not a command). The word ends at the first
// space or tab.
func commandWord(trimmed string) string {
	if !isDotCommand(trimmed) {
		return ""
	}
	w, _ := splitCommand(trimmed)
	return w
}

// splitCommand splits a trimmed command line into its word and
// the rest, at the spaces words are split at.
func splitCommand(trimmed string) (word, rest string) {
	i := strings.IndexFunc(trimmed, wrap.IsBreakingSpace)
	if i < 0 {
		return trimmed, ""
	}
	return trimmed[:i], strings.TrimSpace(trimmed[i:])
}
