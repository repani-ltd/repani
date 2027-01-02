TBL -- THE TABLE LANGUAGE
.date 2027-01-02
.by Pavlos Christoforou
.rights All rights reserved © repani.com
.rem The technical specification of repani.com/typeset/tbl. Rationale and
.rem history live in ~/repos/_attic/board-2/DESIGN.t.

Package `repani.com/typeset/tbl` parses and lays out the table language of
pica's table blocks, written with `.fmt`, and sets the same tables on a raster
for a program that builds their rows itself. It reads FORMAT lines (a column
spec) and ROW lines, keeps the current format, and lays rows out as lines of
placed cells on a monospace grid. It imports `repani.com/typeset/wrap` with
`repani.com/typeset/wrap/hyphen` for cell line breaking,
`repani.com/typeset/raster` for the colours and for the board Set sets, and
`repani.com/typeset/format` to cut text, and nothing above them. The host --
pica, or a program that makes boards -- recognises its own directives, hands tbl
the spec text and the rows, as lines or as cells, supplies the measure, and
renders what tbl lays out.

# Conventions

.item TEXT is UTF-8. Widths and columns count code points: one code point, one
column. A cell's content is taken in NFC with each run of breaking spaces
(wrap.Fields) made one space, and every code point in it must take one column by
tbl's rule: no control, combining or zero-width code point, nothing wide. So a
cell is one width on every grid, and clipped, numeric and wrapped cells show the
same text.
.item INDEXES in the API count from zero: a grid column, a cell, a format
column. A stretch of grid columns is start to end, the end exclusive.
.item SOURCE POSITIONS in errors count from one, the column in code points:
every parse function takes the text, its source line and the column at which it
starts, and reports absolute positions. A format and a row keep their line, so
an error found when laying out carries one too; the host adds nothing.
.item SPACE means a breaking space as typeset/wrap splits words
(wrap.IsBreakingSpace: Unicode white space but the no-break spaces) wherever
tokens or cells are trimmed or split, so a cell's words are the words the
breaker sets.
.item No regular expressions: specs and rows are read by a hand-written scanner.

# Colour codes

.pre
code    = [fg] ["/" bg]          at least one of the two present
fg, bg  = d | r | g | y | b | m | c | w
.end

.fmt 12L 8R *L
^letter | index | colour
d | 0 | the theme's default
r | 1 | red
g | 2 | green
y | 3 | yellow
b | 4 | blue
m | 5 | magenta
c | 6 | cyan
w | 7 | white
.end

A code sets each of foreground and background or leaves it UNSET. `r` sets fg 1,
bg unset; `/y` sets bg 3, fg unset; `r/b` sets both; `d` sets fg 0, which is a
colour, not unset. Any other character, an empty code, a bare `/`, or a letter
repeated (`rr`) is an error.

# Format lines

A format line is the spec text a host hands over: what follows `.fmt` in pica, a
string in a program. It is a sequence of tokens separated by spaces:

.pre
spec      = [rowcode] [narrow] {column}
rowcode   = code
narrow    = digits                       a positive integer
column    = [width] align [code] ["!"]
width     = digits | "*"                 digits: a positive integer
align     = L | R | C | N | P | S | ^
.end

A token's first character decides what it is: a lower-case colour letter or `/`
begins the row code, which may only be the first token; a digit begins the
narrowing width when the token is digits alone, which may only come before any
column; otherwise a digit, `*`, `^` or an upper-case letter begins a column.
Anything else is an error.

.term align
L left, R right, C centred (the extra space on the right), N on the decimal
point (see decimal metrics under Layout), P prose (laid out as L), S span: the
column joins the column on its left, ^ continue: the column continues the box of
the row above (see Cells on the grid). Only a relative format may hold a ^
column, and it carries no code or `!`.
.term "!"
The column clips instead of wrapping.
.term code on a column
The column's colours.
.term row code
The colours of every row under the format, including the gaps between cells and
any width the format leaves unused.
.term narrow
The format's width when less than the measure the host gives; otherwise the
measure.

A FULL format has at least one column and a width on every column; a format with
no columns is therefore relative. It defines the GRID -- the number of columns,
their widths, which is auto (`*`, at most one) -- and the narrowing. It inherits
nothing. Where no full format comes before it, a format of columns without
widths is full too: a FITTED one, whose columns take their widths from the
table's cells (see fitting, under Layout).

A RELATIVE format has no width on any column and a full format before it. It may
not carry a narrowing. It is relative to the last full format, never to an
earlier relative one. It lists every column of the grid or none:

.item NO COLUMNS: every column is the full format's.
.item EVERY COLUMN: each token gives the column's alignment and its clip as
written (no `!` means wrap); its width and auto come from the full format; each
of its fg and bg is the token's if set, else the full format's.
.item THE ROW CODE: each of fg and bg is the relative format's if set, else the
full format's.

A bare format -- no tokens -- is therefore the last full format again, and an
error where there is none. A spec with widths on some columns and not others, a
relative format with a column count other than zero or the grid's, an S in the
first column or after a ^, an S or ^ column with a code or `!`, a ^ in a full
format, a second `*`, a narrowing in a relative format, and a token out of order
are errors.

The resolved format, which every row is laid out by, holds the row code (fg and
bg, each set or unset), the width, and per column: width, auto, align, clip, fg
and bg (each set or unset).

# Row lines

A row is its ROLE and its cells. One with cells is a data row; without any it is
a rule, or with no role a blank row.

A host hands tbl every line of a table that is not one of its directives.
Leading and trailing spaces of the line are ignored for classification.

.term blank row
A line that is empty or only spaces.
.term rule row
A line that is exactly `---`.
.term data row
Any other line. It may start with one ROLE PREFIX, tested in this order: `..`
NOTE, `=` TOTAL, `^` HEADER; with none the role is DATA. The rest of the line is
its cells.

CELLS are the text between `|` characters: n `|` make n + 1 cells, so `a | |` is
three cells and `a |` two. There is no escape for a literal `|`. Each cell is
trimmed of spaces at both ends, then may start with MARKS, each ending at the
next space or the end of the cell:

.term :code
The cell's colours, a code as above.
.term @target
The cell is a link to target: 1 to 255 bytes of ASCII from RFC 3986's unreserved
and reserved sets, `%` followed by two hex digits; anything else in it is an
error.

Marks come in either order, each at most once; what follows the last mark,
trimmed, is the cell's content. Content therefore cannot start with `:` or `@`,
and a data row's first cell cannot start with a role prefix; there is no escape.
Content may be empty.

A note row annotates the data row above it, so a table must have a data row
before it -- a blank or rule row does not count. Header and total rows may stand
anywhere and repeat.

# Cells on the grid

A format's columns form GROUPS: a column that is neither S nor ^ begins a group,
and each S column after it joins that group; a ^ column is in no group. Cell i
of a row fills group i. A cell's BOX runs from its group's first column's start
to its last column's end, so the gaps inside the group belong to the box.

A row with more cells than groups is an error. A row with fewer -- a SHORT ROW
-- puts its last cell across every remaining group up to the next ^ column, so
its box ends at the end of the column before it, or of the last column. A
spanning or joined cell takes the alignment, clip and colours of its box's first
column.

A row whose format has ^ columns gives them no cell: they CONTINUE the boxes of
the data row above, which become one box over both rows, and a continued box can
be continued again by the row below. The ^ columns must cover whole boxes of the
row above, and every column of the row must be in a box, its own or a continued
one. A data row above is required -- a note row is one, and may continue a box
like any other: a blank or rule row ends every continued box, and a full format
begins a new table, so its rows have none above. A continued box keeps the text,
alignment, colours and link of the cell that began it.

A cell's colours resolve per property, fg and bg each apart: the cell's mark if
set, else the format's row code if set, else the box's first column if set, else
0. Its link is its own mark or none: formats carry no links.

# Layout

`Layout` takes one TABLE -- the rows from a full format to the next full format,
each with the resolved format it is under -- and the MEASURE (a raster's 40,
pica's document width). A gap of 1 parts the columns, but see fitting. It
returns the GRID the rows are laid on -- each column's span and each N column's
decimal metrics, for a host that draws numbers itself -- and, per row, its role,
resolved row colours, lines of placed cells and its boxes. `Format.Boxes` gives
the first and last column of each cell of a row of n cells.

A table's STRUCTURE needs no measure: `Add` resolves it as each row comes, and
`Table.Boxes` gives a row's boxes in column order, the same ones `Layout` hands
out beside its lines. Per box: its first and last format column; whether it
continues a box of the row above; TOP, the row that began it, and ROWS, how many
rows it covers (1 for a box that runs down none; for a continued box, the rows
from TOP down to its own); the index of the row's cell it holds, none for a
continued box; and its settings, resolved there and nowhere else -- the
alignment and clip of its first column (a note's cells L and wrapping), its
colours (the cell's mark, else the format's row code, else the column's) and its
link. A continued box keeps the settings of the cell that began it, so a host
that sets cells itself reads them and repeats no rule. `Table.Columns` fits the
columns to a measure alone, for a host that places the boxes itself.

.term fitting
The width is the narrowing if set and less than the measure, else the measure.
The auto column takes what the other columns and the gaps leave, at least 1;
columns that cannot fit are an error. A fitted format's column has three widths,
each at least 1: TEXT, its widest cell; WORD, the longest piece of a cell that
breaks nowhere without a hyphen; NUMBER, its widest cell with a digit in an N
column, set on the point. Cells of one column weigh, a note's do not, a header's
count one more, for it sets bold; a clipped cell and a number are one piece. The
columns take the first of these that fits: their texts with gaps of 2, or of 1;
their words with gaps of 2, or of 1; their numbers with gaps of 1. What is left
over words or numbers goes first to the columns that an even share of it brings
to their text or their word, so that a date stands whole beside a sentence; the
others share the rest by how much more each would take. No column is wider than
its text, so a fitted table may be narrower than the measure. Each format's
fitting is its full format's, so every row of a table shares one grid.
.term wrapping
A cell whose box column is neither clip nor N is broken to the box's width by
`wrap.Cell` with the table's HYPHENATOR, which its host chooses: pica
`hyphen.Default`, a page read at a glance none, so that its words break only at
marks of their own (`hyphen.Own`). It is Knuth-Plass with hyphenation at the
cell penalty, a word wider than the box broken at its hyphenation points where
one fits and cut where none does, every line at most the box's width, empty text
one empty line. A clip cell is one line, cut to the box's width. A number in an
N cell is one line, aligned on the column's point; an N cell whose box is a span
or a join is aligned as R. A cell with a digit in it that is wider than its N
box is an error, "CHF 1,250.00" as much as "1,250.00": cut or broken, it would
read as another number. Words in an N cell, and a header's label, wrap when they
are wider than the box, set right. A note row's cells are L and wrap, whatever
their columns.
.term height
A data row is as many lines as its tallest cell; a shorter cell's missing lines
are empty. A box that rows below continue does not count towards the height of
the row that begins it: its lines run down the rows it covers, each row showing
the lines that fall within it, and when they are more than those rows' lines the
last row it covers grows by the difference -- box by box in the order of the row
they end on, so a table and its mirror image are as tall. The text starts at the
top of the box.
.term rules
A host that draws rules between rows draws none across a box's rows: a box
covers Top to Top + Rows - 1.
.term alignment
Each line of a cell is padded to exactly the box's width by its alignment, every
line on its own.
.term decimal metrics
A cell is a NUMBER when it has a digit and only digits, `. , + - − – ( ) %` and
currency signs (Unicode Sc); its point is the last of the column's decimal mark
in it, or its end. The mark is `.`, or `,` in a column where some number can
only be read with a comma and none only with a full stop: the last of its `.`
and `,` is that mark, and either one of the other kind stands before it
(1.500,00) or it is not followed by the three digits of a thousand (14,5). Each
N column's metrics are the widest fraction (the point onwards, a closing paren
not counted) and whether any number is an accounting negative, `(...)`, which
reserves a paren slot at the column's right for every cell. They are measured
over the table's data and total rows whose cell in that column is a single,
unjoined, unspanned box under a format where the column is N; header and note
rows are aligned with them but do not weigh in. A number is padded on its right
so its point falls one cell left of the column's widest fraction and paren slot,
then set right; text that is not a number sets right at the units position; a
fraction longer than any measured one sets flush right.
.term placed cell
start, end (grid columns), text (exactly end less start code points), fg, bg
(resolved, 0 when unset at every level), target. Every line of a row carries
every one of its boxes, with the cell's colours and link on each.
.term what is not placed
The gaps between boxes and the width beyond the last column take the row's
resolved colours; the host fills them. Blank and rule rows have no lines; the
host draws them across the width.

Every host breaks cells with the same breaker, so a cell breaks the same on a
raster and in a pica document but for the words pica hyphenates. A host that
sets a P column in a proportional face may break that cell again with
`typeset/wrap` under its own measurer; its monospace layout is still tbl's.

# Setting on a raster

`Set(board, role, table)` lays a table out on a raster board's width and sets
its rows below those the board has (`repani/typeset/raster`, RASTER.t), in
order. A program builds the rows of Cells, whose text is only text: a `|`, a `:`
or an `@` in it is shown. A cell can be bold, for which the language has no
mark. The board's width, language and times are its own, and the program states
them there.

.item A DATA ROW is as many board rows as it has lines: its placed cells at
their start columns, in their colours, bold and links, and spaces on the row's
background between them and to the width. Each has the ROLE given: text, or
title or footer for the table that opens or closes the board. A total row is
such a row too, as a board has no role of its own for it.
.item A HEADER ROW is labels, and one of ONE CELL, whose box is the whole row, a
heading: it labels no column.
.item A RULE ROW is the board's rule, and a BLANK ROW its blank row.
.item A no-break space holds its words together in the layout, and is a space on
the board.
.item A NOTE ROW is an error, as a board has no role for one, and so is a
character a board cannot hold, or a row past its 255. On an error the board is
as it was.

# What a host decides

.item Which lines are its directives, where a table starts and ends, and how a
full format starts a new table.
.item What it renders for a role, a rule row and a blank row, and which roles it
accepts: Set refuses notes; pica sets them under their row. A refusal is an
error at the row, never a silent drop.
.item Whether it renders colours and links at all.
.item The measure, and any check its medium needs on the text.

# Errors

Every error names its kind and its source line and column: the token, cell or
mark at fault, or for columns that cannot fit, the format's spec. The kinds: a
bad colour code; a token out of order or unknown; widths on some columns and not
others; a relative format with the wrong column count or with a narrowing; a
format of no columns with no full format before it; S first or after a ^, or S
with a code or `!`; a ^ in a full format, with a code or `!`, in every column of
a format, with no data row above, over part of a box above, or leaving a column
in no box; a second `*`; columns that cannot fit the width; a bad or repeated
mark; cell text a grid cannot show; a bad target; more cells than groups; a note
row with no row above; a cell with a digit in it wider than its N box; a row a
raster board cannot hold. A row built of cells has the line its program gave it.

Rationale, history and the choices weighed: `~/repos/_attic/board-2/DESIGN.t`.

.width 48
.cols 2
.font sans
