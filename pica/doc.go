/*
Package pica parses a minimal, troff-inspired source language
into a typed document and renders it through width-disciplined
writers: a plain-text writer (Doc.Text) for fixed-width monospace
pages, an HTML writer (Doc.HTML) for one semantic <article>
fragment the browser lays out, a raster writer (Doc.Raster) for a
board of coloured text on a screen (repani.com/typeset/raster),
and -- via the block model -- richer writers such as the pica
PDFs, their prose proportional by default and monospace with .font
mono.

The language inherits troff's principles, not its vocabulary:
fill mode is the default (the writer owns wrapping, justification,
and width; authors never state widths in content), commands are
line-oriented dot requests, and layout parameters live in the
document itself, so a document is self-contained: the same source
always produces the same output.

# The language

A document is UTF-8 text (anything else is an error), structured by
line. A byte order mark, soft hyphens and zero-width spaces are
ignored, and a letter and an accent typed apart are read as one
character (NFC).

	TITLE            the first non-blank line is the title, no prefix
	                 (only .rem comments may precede it; any other
	                 command in title position is an error, never a
	                 title)
	prose            consecutive plain lines form one paragraph;
	                 a blank line ends it; the writer wraps it.
	                 EVERY unmarked line is prose (fill mode, as in
	                 troff): structure is never inferred from
	                 spacing, so aligned content must use .pre
	# heading        a section heading; "## heading" is a
	## heading       subsection; a mark with no text is an error.
	                 Two levels, deliberately and permanently
	                 ("###" is an error): two served man pages for
	                 fifty years, and unbounded depth is where
	                 document structure rots
	---              a horizontal rule (3+ dashes, nothing else)
	.fmt [W] SPEC    a table block: rows follow, cells separated by
	  ^a | b | c     "|"; ends with .end. SPEC is a letter a
	  a | b | c      column (L N P), the columns as wide as their
	.fmt SPEC        cells ask, or a width with each (12L 9N *P).
	  d | e          W (optional) narrows the table to W runes when
	.end             smaller than the document width. Further .fmt
	                 lines change the format of the rows under them
	                 -- see the Tables section. Rows may be marked:
	                 "^" the header, which comes first; "=" a total
	                 row; ".." a note row. A full format with no
	                 rows is an error
	.pre [N]         a verbatim block, never refilled; ends with
	  lines...       .end. A line longer than the page turns over:
	.end             each piece but the last ends in "⏎", and the
	                 rest hangs two characters in from the line's
	                 own indent. Tabs run to stops of eight. N
	                 (optional) is the number of leading lines a
	                 column-splitting writer repeats after a split.
	.link URL [T]    a link reference: the first field is the URL
	                 (a URL cannot contain a literal space), and
	                 everything after it is the optional title
	                 phrase T -- even if it looks like another
	                 URL. The URL is http, https, mailto, tel or
	                 geo, or relative to the page: a javascript: or
	                 data: URL is code, and an error. Writers whose
	                 medium supports links
	                 render a real one with T (or the URL) as the
	                 anchor text
	.quote           a quotation: the body's non-blank lines fill
	  prose...       as ONE paragraph, inset 2 characters on both
	  .attrib WHO    sides; ends with .end. An optional final
	.end             ".attrib WHO" line sets the attribution,
	                 rendered "-- WHO" right-aligned to the
	                 quote's right margin. An empty quote, a
	                 second .attrib, or content after .attrib is
	                 an error
	.item TEXT       one bulleted list item: a bullet (U+2022),
	                 then TEXT, rendered with turnover lines
	                 hanging 2 characters. TEXT fills like a
	                 paragraph: unmarked lines directly under the
	                 command continue the item's text, and a blank
	                 line or any marked line ends it — hard-wrapped
	                 source means the same thing everywhere.
	                 Consecutive .item lines set tight (no blank
	                 line between); items do not nest
	.item N. TEXT    one numbered item, a step of a procedure: the
	                 number takes the bullet's place, right-aligned
	                 with those of its list, and turnovers hang
	                 under TEXT. The author types the number (up to
	                 three digits, a full stop, a space), since
	                 prose refers to it; a list may begin at any,
	                 and one that skips a number is an error
	.term LABEL      one labelled entry (a glossary term, a
	  text...        command and what it does, a facility and
	                 its hours): LABEL is the argument, and the
	                 unmarked lines beneath are the entry's text,
	                 which fills like a paragraph and ends as an
	                 item's does. An entry with no text is an
	                 error. Rendered run in: the label, two
	                 spaces, then the text on the same line,
	                 turnovers hanging 2 characters; a label that
	                 leaves the text less than half the width
	                 stands alone on its line and the text starts
	                 beneath it. Consecutive .term lines set tight,
	                 like items; a run of terms is the labelled
	                 list (troff's .TP, HTML's dl)
	.by TEXT         byline and dateline metadata: rendered under
	.date TEXT       the title as "by TEXT -- DATE" (whichever
	                 parts are present; see Doc.Byline). Each may
	                 appear once, and only before the first
	                 content block
	.rights TEXT     imprint/copyright metadata (publisher name,
	                 rights notice). The PDF writers join it to
	                 the page number in one small gray centered
	                 footer line on every page; the text page
	                 closes with it as a final line. Once, before
	                 the first content block, like .by
	.rem TEXT        a comment: dropped from every output, valid
	                 anywhere -- it does not end a paragraph and
	                 may follow the layout trailer. ONE LINE ONLY:
	                 a comment does not wrap. The line after a
	                 .rem is an ordinary line (unmarked text is
	                 prose and will be rendered), so a long comment
	                 is several lines each beginning with .rem.
	                 Inside .pre, .fmt, or .quote bodies it is
	                 content, not a comment

The dot-command vocabulary is CLOSED: a line that lexes as a dot
command (dot followed by a lowercase letter; ". " and ".." begin
ordinary text) but is not in the registry is a parse error. The
lexing rule matches the wire's, with one authoring-side tolerance:
leading whitespace is ignored here, while the wire lexes at
column 0. The command word ends at the first space or tab, and
runs of either separate it from its argument. Line endings may
be LF or CRLF; the CR is never content, not even inside .pre.

Parse also fits every table to the document width, so a table
whose columns cannot fit is a parse error (with its line): a
document Parse accepts, every writer renders, but for what its
medium cannot hold (a character, a row past a raster's last).

Every command is part of the typesetting language: Parse types each
into a Doc block, and each writer decides that block's rendering in
its own output format. The text writer's target format is the
quietcasting wire markup, so it serializes Heading as "# text" and
LinkBlk as a ".link" meta line (which wire clients render as a
proper link); the pdf writer renders headings bold and lists them as
the file's bookmarks, sets the title again, small, at the head of
every page after the first, renders links as gray anchor text after
a "↗" mark, carrying a clickable annotation (a titled link adds its
URL, scheme stripped, on a line of its own under the title, so a
printout keeps the address), and sets a .term label in the bold
face; the HTML writer emits the element that carries the meaning
(h2/h3, ul/li, dl/dt/dd, table with thead, blockquote, a real <a>)
and lets the browser wrap, so layout commands and widths are
consumed, not rendered. No writer cuts anything: a title, byline,
heading, label, attribution or link longer than its line turns over
between words, with no hyphen, and only the footer, which has one
line, sets smaller. A consumer that wants the data rather than a
rendering walks Doc.Blocks directly. Line breaks are deterministic
in every writer, and a text page and a mono PDF column share one
grid: prose, set ragged, verbatim blocks, tables and rules are the
same cells on both. Because the text page is markup, no line of its
prose but a paragraph's first begins as a dot command, a heading or
a rule would. Two things trade more of the grid away: the sans face
trades it for proportional prose (line breaks measured, not
counted), and the PDF writers' size roles trade it for hierarchy and
density (a heading occupies a taller slot at a larger scale; a table
note row sets small on half the leading, where the text page renders
it as an ordinary full-size row; a tight item run in which any item
turns over gains half-line gaps between items, where the text page
stays tight). Structural commands (.fmt, .pre, .end) and the layout
trailer never appear in any output.

A raster board is .width columns wide and a row for each line, its
lines broken as the text page's. The title is a bar, white on blue;
headings and a table's labels are cyan, a section's heading bold; a
.term label and a total row are bold; a .link is a link, showing T or
the URL; a long verbatim line turns over at "→". A board holds 255 rows
at the most, a URL of 255 bytes once every character outside ASCII is
percent-encoded, and only the characters RASTER.t lists: Latin, Greek
and Cyrillic letters, the common marks, arrows, box lines and blocks,
no emoji. A document with more is an error of this writer, naming the
line, and not of pica check.

A word "--" is the typescript's dash. HTML, a raster and the sans PDF
set it as the em dash it stands for, held to the word before it so
that no line opens with one, in the title, the byline and wherever
prose, a heading or a label is. The text page and a mono PDF keep it
as typed, and so do table cells and verbatim lines everywhere.

The marks " and ' are the typescript's quotation marks and
apostrophe. Where a dash is set they are curled, and in a table's
headers, notes and P columns too. A mark opens before a word and
closes after one. A single mark that nothing later in the block
closes is an apostrophe ('90s, 'twas), and one after a digit, with
no quotation open, is a measure's and stays straight (5'10").
Between two backticks every mark stays as typed: write there what a
reader may copy. A mark typed curly is kept.

# Emphasis

_emphasis_ is the language's single inline concept: prose wrapped
in underscores at word boundaries is stress-emphasized -- the
typescript convention (typewriter manuscripts underlined the words
the typesetter was to set in italic) read as markup. The gates
make an escape unnecessary:

  - An underscore OPENS emphasis only at a word's start: preceded
    by nothing, whitespace, an opening bracket or quote, or a
    dash, and followed by a printing rune. It CLOSES emphasis
    only at a word's end: preceded by a printing rune and
    followed by nothing, whitespace, or punctuation -- broader on
    the close side, so "_word_," works, narrower on the open side,
    so joined names ("repos/_attic") stay literal. Interior
    underscores (snake_case) never match, and "__" is always
    literal.
  - Emphasis lives only in flowing prose: paragraphs, .quote
    bodies, .item text, and .term text. In the title, headings,
    table cells, .pre bodies, and command arguments (a .term
    label included) an underscore is a character.
  - Every span must close inside its own block: an opening
    underscore with no closing one is a parse error. Prose that
    needs a literal underscore at a marker position (an
    identifier like _foo) belongs in .pre, like every other
    construct with no escape.

Each writer renders the one meaning in its own voice. The text
page keeps the underscores verbatim -- the convention self-renders
in plain text, so the wire carries them too. The HTML writer emits
<em>. A raster, which has no italic, sets the span bold. The sans
PDF sets it in the italic face, measured with the italic metrics so
justification stays exact; emphasis there is whole-token, so
punctuation attached to an emphasized word sets with it (the
compositor's rule). The mono PDF blanks the two marker glyphs and
strokes one continuous rule from the opening cell to the closing cell
-- the typescript underline, occupying exactly the cells the text page
gives to the underscores, so emphasis never moves a cell.

# Layout trailer

Layout commands are document-global and must appear after all
content -- content following a layout command is an error. Each
has a default, so an attribute-free document is fully determined:

	.width N    characters per line/column     (default 80, 10-200)
	.paper P    pdf paper: a4, a5, or letter   (default a4)
	.cols N     pdf columns per page           (default 1, 1-6)
	.font F     pdf body face: sans or mono    (default sans)
	.layout L   pdf layout: flow, report, form (default flow)

Values outside the given ranges are parse errors. pica pdf sets a
document in the layout its trailer names. FLOW is the default: a
masthead over .cols columns. REPORT is a single-column client
report: generous margins, a left-aligned title block, hairline
table rules, "Page N of M" in the footer (.cols does not apply).
FORM sets the document as a ruled form, for sheets built of
tables: every cell boxed, a heavier rule round each .fmt block,
rows as tall as their text, cells set in the body face and
measured in it, a small centred title and narrow margins; .width
is then the characters across the grid (.cols does not apply).
The text page and HTML ignore .layout. Hyphenation
always uses every embedded pattern set: the embedded scripts are
disjoint, so the merged set hyphenates English and Greek prose
correctly side by side. (A .lang selector existed and was removed
-- it only earns existence when sets sharing a script are added,
where mixed patterns would mis-hyphenate.)

There is no font-size attribute: the PDF body size is derived so a
column holds exactly .width characters -- runes for the mono face
(columnWidth / (0.6em x .width)), average lowercase advances for
the sans face -- and both writers compose at the same character
density, so a text page stays typographically one column of the
PDF. Note the direction: the writer owns the page margins, derived
from the layout (a single-column page takes a book margin,
multi-column pages the newspaper's thin one), and the paper fixes
the page, so a LARGER .width means SMALLER type (more characters
across the same fixed measure) and a smaller .width means larger
type. In the sans face prose and headings set proportionally with
measured justification, while verbatim blocks and tables keep their
monospace layout; .font mono sets the whole page on the text page's
grid (the text writer ignores .font entirely).

# Tables

Tables are the table language pica shares with board
(repani.com/typeset/tbl), less what pica does not set: links, and
blank and "---" rows. A table block opens with a .fmt line and
closes with .end. Each .fmt line is a FORMAT, one token a column.
The block's first is FULL: it defines the grid. Given alignments
alone, as ".fmt L N P", it fits the columns to their cells: each as
wide as its widest where the table fits the page, else as wide as
its longest word and a share of what is left. Given a width on every
column, as ".fmt 12L 9N *P", it sets them so. A later format with
widths is full too and begins a new grid, stacked under the one
before with no gap -- one block, several grids. A later one without
is RELATIVE: it lists every column of the last full format's grid
(or none, for that format again), and changes only alignments and
clips for the rows under it. A full format may open with a narrowing
width; then come space-separated [width]<align>[!] tokens:

	width   integer rune count, or "*" to auto-fill the remainder
	        (at most one auto column)
	align   L = left, R = right, C = center, S = span: the column
	        joins the one on its left, so cells there fill both,
	        ^ = continue (relative formats only): the column
	        continues the box of the row above -- see below,
	        N = numeric: numbers
	        align on the decimal point, a full stop, or a comma
	        in a column where some number can only be read so
	        (14,5 or 1.500,00) and none only the other way;
	        accounting negatives "(1.23)" reserve a trailing
	        paren slot for the whole column. A cell with a digit
	        in it that is wider than its column is an error, never
	        cut; words (a header, "n/a") set right at the units
	        position, and wrap when they are too wide. HTML sets
	        the column right: a browser aligns no decimal point.
	        P = prose: the cell holds running prose. In mono
	        documents and the text page it lays out exactly as L;
	        in a sans document the PDF writers set the cell in the
	        body face, ragged, wrapped at the column's measure —
	        code columns stay mono, prose columns read as prose

Cells WRAP by default: overflow continues on following lines, other
cells padded blank, and such a multi-line row is an atomic unit for
column-splitting writers. Append "!" to a token to clip that column
instead ("5L! 4R!"). Columns are joined by a single space, those of
a fitted table by two where there is room. "|" always separates
cells (there is no escape for a literal one). A row with more cells
than its format has cells to fill -- columns, less those S joins to
their left and ^ continues -- is an error; a row with fewer is a
SHORT ROW, whose last cell spans every remaining column, up to the
next ^ column. A cell may not start with "@", the link mark pica
does not set.

COLOURS are tbl's codes: a letter for the text (d r g y b m c w:
default, red, green, yellow, blue, magenta, cyan, white), "/" and
a letter for the fill -- on a cell as a leading ":code" mark
(":r REQUIRED"), on a column after its alignment ("20L/y"), or for
every row under a format as its first token ("/b 10L 5R"); a
cell's mark wins over the row code, the row code over the column.
The form layout and HTML set them in a print palette, dark inks
and pale fills, and a raster in its own eight colours; the text
page and the flowing PDF layouts ignore them, so a colour must only
repeat what the cell's text already says (a red REQUIRED, a yellow
input).

A ^ column takes no cell: the row's cells fill its other columns,
and each run of ^ columns continues a box of the data row above,
which becomes one box down both rows (a box can run down any number
of rows). The ^ columns must cover whole boxes of the row above,
every column of the row must end up in a box, and a format of ^
columns alone is an error. The text of the cell that began the box
starts at its top and runs down the rows it covers; when it needs
more lines than those rows have, the last row it covers grows. A
note row may continue a box like any row; one that a box runs
through is set as an ordinary full-size row by the flow and report
layouts, for smaller type would part it from the box's text (the
form sets it small beside the box). No rule crosses a box: the
header's and a total's rules leave out its columns. A row continuing
a box is atomic with the row above at a column split -- but for a
box of the header, which repeats after a split and may part from its
continuation. A row, and rows a box runs down, are never split, so
one taller than a column or page is an error in every PDF layout.
For example, a label beside two rows, the second split into three
cells:

	.fmt 10L 5L 5L *L
	.fmt L L S S
	Investor | Example Pension Fund
	.fmt ^ L L L
	RM# | N/A | 1953
	.end

A row starting with "^" is the HEADER: the table's first row, and
its labels. The PDF writers set it bold, in the body face,
honoring each cell's alignment, over a separator rule drawn as one
hairline segment per column (the text page keeps mono headers and
its dash row, whose dash runs are the same segments). A table
without one is headerless.

A row starting with "=" is a TOTAL ROW: formatted like a data row
(its numbers weigh into N-column metrics) but set bold under a
rule — a dash row in plain text, a hairline in writers whose
medium draws real rules.

A row starting with ".." is a NOTE ROW: an annotation attached to
the row above it, the header included; a note with no row above is
an error. The flow and report layouts set a note small, on half
the leading: a sans document in the body face at seven tenths of
the table's size, each cell aligned as its column is, a mono one
at half size on the grid, with twice the runes to a line. The text
page sets it as an ordinary full-size row. A note never separates
from its row at a column split, and a note row after the header
travels with it when a table's header repeats. There is no escape
for a leading "^", "=" or "..".

# Wrapping

Paragraph filling is Knuth-Plass optimal line breaking with
Knuth-Liang hyphenation (embedded TeX patterns for English and
Greek). Justification uses a gap-aware cost model that prefers
hyphenation over wide inter-word gaps. All widths flow through a
Measurer: the monospace measurer counts one unit per rune, and its
prose sets ragged, for whole spaces are no way to justify;
proportional writers supply font-metric measurers (thousandths of an
em) and spread slack continuously across the gaps. Justified gaps
may also shrink up to a third of a space, and a hyphen, a full stop
or a comma that ends a line hangs 70% of its width into the right
margin so the flush edge stays optically straight. A hyphen on the
line under another costs twice. A line whose gaps would open past three spaces
sets short, at natural spacing. A word wider than the measure is
hyphenated at the last point that fits, and where none fits it is
cut at the measure, with no hyphen: every line fits, but a single
character wider than the measure. Two letters at the least stay
before a hyphen and three follow it (two in Greek), an apostrophe
being none. An explicit hyphen in a compound is a break point after
the hyphen (after the last of a run), never before it, and never
leaving fewer than two letters on either side. Only words are
hyphenated. A path, an address, an identifier or anything else with
a digit, a mark or an inner capital in it is a name: a hyphen added
inside it would read as its own, so it breaks after a separator of
its own (/ _ - : = & and their like) or before a full stop, with
nothing added, and otherwise stays whole. Words break at spaces; a
no-break space (U+00A0, also U+2007 and U+202F) is not a break
point, so "Open sig" stays on one line. WrapLines (ragged) and
JustifyLines (justified, emphasis-aware) are the measured
primitives. Each takes the first line's measure apart, for a run-in
.term label; all document structure goes through Parse. Every
primitive hyphenates with every embedded pattern set.

Widths count runes, not display cells: double-width (CJK) glyphs
misalign. The package targets scripts where one rune is one
monospace cell.
*/
package pica
