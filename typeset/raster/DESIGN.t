RASTER -- WHAT IS DECIDED AND WHAT IS NOT
.date 2026-12-27
.by Pavlos Christoforou
.rights All rights reserved © repani.com
.rem The register of why RASTER.t is what it is, and what is open. RASTER.t is
.rem the format; nothing here is normative.

Raster is rows of forty columns: volatile, glanceable content painted on any
screen and tapped on a phone. This is its second design. The first -- a glyph
and an ink per cell, 1024 rows, its own authoring language -- was never frozen
and never aired, its TASKS entry asked for a second design rather than fixes,
and it is in `~/repos/_attic/raster` with its history. The second was worked out
in repani-lab/board from 2026-10-02 and replaced it in place on 2026-10-04:
"successors are new protocols" guards frozen specs, and the first was not one.
Its first producer was board, a table language written as text and compiled to
rows, retired on 2027-01-02: nobody wrote it, and a program sets its values
through the Go API (`typeset/tbl`, Set). Any producer may set any content on
rows.

# Foundations

.item FORTY COLUMNS, measured on 2026-09-17 over the limasoul corpus: of 988
rendered content lines in eight production pages, none exceeded 40. The
measurements are in the first board's DESIGN.t, `~/repos/_attic/board`. The
width may later become a field (What is open).
.item THE ROW IS THE UNIT of storage, update and transmission, as in the first
raster: a file is rows, an update is rows.
.item NO CONTENT TYPE. Tables, the class the samples are, and paragraphs set by
a producer are both rows. What a raster holds is its producer's choice; what it
means to read is its renderer's.

# The record

Settled 2026-10-02 from the nine mock boards of `bill-mock.html` (Provenance);
segments and roles 2026-10-04. What the samples use, and which part of the
record holds it:

.fmt 72 30L 28L 12L
^pattern | where | holds it
title bar, white on blue | every mock board, row 0 | segment
heading in cyan | TOP STORIES, PROVENANCE | segment
alert band, yellow on red | the weather advisory | segment
status mark and headline | News, Live, Local | segments
colour chosen by value | Departures STATUS, Economy CHG | segments
label and value in two colours | SEA and SUN on Weather | segments
several colours in a row | the key row, Help's swatches | segments
one row rewritten | Departures | row
labels over the rows | Departures, Results | role
a tap that goes somewhere | every bracketed link | link
.end

No sample sets a background on part of a row, and none uses a style other than
colour: no bold, blink, double height or underline. The marks ● and ○ are
glyphs, not styles.

.item THE TEXT is forty code points of single width, so counting code points
counts columns. Emoji and CJK are out; Greek, accented Latin, box drawing,
blocks, arrows and symbols such as ° µ € ● are in. The line and paragraph
separators are out though not controls, since they break a line. Text with no
length field: forty code points end the record.
.item THE TEXT RULE IS THE PRODUCER'S, settled 2026-12-27. Until then a decoder
applied it too, and with it Unicode's tables, which move: U+2630 and 359 other
code points are one column in Unicode 15 and wide in 17, and `golang.org/x/text`
takes its tables by the Go release, so a page that decoded in a Go 1.26 build
failed in a Go 1.27 one. A row is now valid by its bytes alone. NFC is stable,
but checking it put a table in every receiver against a fault that shifts
nothing, since the grid clips each code point to its column; and a browser has
no width table to lend a JavaScript renderer. The cost: a foreign producer that
breaks the rule shows as a wrong glyph and not as an error, which on a
broadcast, where no receiver can answer a sender, is the better failure. Put and
Columns keep the rule. Append leaves it out as Decode does, or what decodes
would not always re-encode.
.item COLOUR is a palette of eight, 0 the theme's default, so a theme decides
every colour and a dark or light screen needs no second page. The foreground
changes within a row on six of the nine mock boards. One page for both screens
holds only if a theme keeps three colours to an index, stated 2026-12-27: as
text on the page, as text on a coloured ground, and as that ground. The samples
have both pairs that force it. The title bar is white on blue, and white on a
light page has no contrast; the alert band is yellow on red, and a yellow dark
enough for a light page sinks into the red.
.item A COLOUR A RENDERER DOES NOT KNOW is kept in the bytes, as a role is, and
drawn as its low three bits, settled 2026-12-27. It was invalid before, so the
first page to use a later colour would have failed in every renderer already
shipped. Drawing the default instead was weighed and rejected: it would leave
room for a ninth colour, but the one extension worked out is bold as bit 3, and
a warning in bold red must stay red where bold is not known. The price is that 8
to 255 can carry styles and never colours. A Draft refuses one, so no producer
writes it by mistake, and a renderer looks its theme up by Drawn, never by the
byte.
.item COLOURS HAVE ONE MEANING EACH, a custom RASTER.t states and nothing
checks, settled 2026-12-27 for board and here since it went. The samples had
used yellow for a warning, a delay and the word Power, and cyan for a heading
and a cold Wednesday, so neither could be learnt.
.item A SEGMENT replaced, on 2026-10-04, three separate things -- foreground
runs, link spans, and one background per row -- each a list or a field with its
own rule, whose product every renderer computed: a renderer draws stretches of
one style, and a segment is one. The background came into the segment with them.
No sample sets a background on part of a row, but in a segment it costs one byte
and no rule of its own, it takes the row's own field away, and a status chip, an
inverse label or a highlighted match needs nothing new. No style sits at row
level: a row in one style is one segment, and a row foreground or background
beside the segments would be a second place for one property. A style added
later -- bold, say -- joins the segment.
.item ONE CANONICAL FORM, so one screen has one encoding. A space shows its
background but no foreground, so a change of background or of target shows
exactly where it is, and a change of foreground alone does not: `abc def`, red
then green on one background, looks the same with the change at any of columns 3
to 6. The rule puts the spaces with the glyphs before them and the change on the
glyph that shows it. Segments that must start and end on glyphs, spaces between
being segments of their own, were weighed and rejected: the shape replaces one
clause, but spaces between two glyphs of one style then need a clause to keep
them inside, a link padded with spaces needs an exemption, and nearly every row
gains a trailing segment. A space is U+0020 alone, since a rule over one code
point needs no table, though a no-break space's foreground is as invisible. A
decoder rejects rather than normalises, so a producer that encodes wrongly fails
loudly.
.item LINKS ARE IN THE ROW, because a link is content -- these columns of this
row lead somewhere -- and the main consumer is a phone, where a tap is the
interaction; a format without them would have every producer invent a container
to carry them. A LINK IS ONE SEGMENT, so one style: all 85 links on the nine
mock boards are in one colour. A link over several colours would be several
segments with one target, to be merged again by every renderer that reports a
tap. Reading adjacent segments with one target as one link would later admit
only what is refused now, so the door stays open at no cost. A TAP ON A ROW WITH
ONE LINK reaches it wherever it lands, settled 2026-12-27: on a phone 390 points
wide a column is under ten, so `[1]` is some 29 points by one row, against the
44 Apple asks for a finger. With several links on a row each keeps to its own
columns, as a tap between two does not say which. A link covers spaces as it
covers glyphs, so a padded value is tappable across its padding. A target is a
URI reference, so a bare page number such as 401 is one, and so are news/1,
https:, tel: and geo:.
.item A ROLE says what a row is, settled 2026-10-04 when a rule row under a
header proved to be an instruction to draw rather than a statement of what the
row is: a PDF sets a header bold over a hairline and repeats it after a column
split, HTML makes it a thead, a raster renderer can draw a hairline between rows
instead of spending one, keep the header in view while rows scroll, and let a
screen reader announce it -- none of which can be read back from colours and a
row of ─. A role is advisory and implies no colour; an unknown value reads as
none, so the registry grows without breaking old readers. Roles are closed, not
open tags: a tag no renderer knows is a side channel with no effect, and what
only a host needs belongs to its container. Pica's note row has no value: forty
fixed columns cannot set a note at half size, and a value joins the registry
when a consumer needs it. HEADING joined on 2026-12-27, and with it a header's
extent: a header kept in view while rows scroll must know where to stop, which
only the next header or a new section says. A heading is also a renderer's jump
list and a screen reader's way through the page; TOP STORIES and PROVENANCE on
the mock boards were told from rows by their cyan alone.
.item THE PAGE IS ROWS AND A ROW COUNT. An update is the rows that changed --
Departures rewrites one row at a time -- blanking the bottom rows keeps the
height, shrinking says so, and a whole page is correct against whatever the
renderer held. A height derived from the content was weighed and rejected: it
cannot tell "these rows are blank" from "the page ends here". The row count sets
rather than shrinks or clears: shrink-only would do nothing, or fail, when N is
above H, and a blank tail would still need rows sent; clearing from N would
leave the height where it was, which is the problem the record exists for. A
whole page closes with its row count, so a blank tail is stated rather than
inferred and one page has one encoding -- and the first raster's stale row, its
canonical bytes correct only against an empty raster, cannot happen. The library
finds the rows that changed (Since, 2026-12-27) by comparing them whole, exact
because one screen has one encoding: one status changed on the benchmark's
departures page is 67 bytes, the page 1571.
.item EVERYTHING ELSE ABOVE THE ROW IS OUTSIDE: which page this is, freshness
and polling, replacing a page atomically. Every transport already has a
container that says these things -- a publication's manifest and content-named
files, a carousel's slots -- and a consumer in the same process needs none. A
page header in the format would state the same facts a second time, with a
second chance to disagree. Links and the row count tested this cut: links refer
outward from the content, and the row count is a statement about the rows, as a
row's position is.

# The encoding

Byte-aligned, every field a byte, settled 2026-10-02. The counts let a reader
find where a list ends; a terminator byte would cost the same and reserve a
value. 255 rows to a page: a raster is a glance of some twenty rows, and a
listing longer is several pages.

Segments, not a colour per column. The two say the same thing -- segments are
the forty columns' styles written as the columns where they change -- so the
choice is encoding alone. A colour per column is the simpler decoder, but two
colours a column is 80 bytes on every row before its text, the first raster's
"cells cost twice text" again, and a column's colour says nothing a producer
meant: a segment is the stretch it wrote in one style.

EVERY INDEX COUNTS FROM ZERO and each position from one origin, settled
2026-10-04 so that no error mixes two counts. The one exception is outside the
format: a compiler's error in authoring source counts lines and columns from
one, as editors do.

# Rendering

Drawing characters seam and drift in arbitrary fonts: glyphs shorter than the
line height leave gaps between rows, side bearings leave gaps between columns,
and a glyph from a fallback font with another advance shifts every column after
it. The first raster answered with a fixed font and pre-drawn glyphs. This one
answers with two rules, the column grid and the drawn set, so the text stays
open and the geometry exact. The drawn set is the first raster's seventeen; half
blocks, quadrants or sextant mosaics join when a page needs them.

Tested 2026-10-02 across nine fonts, one proportional, in the first version of
`board-align.html`. The plain <pre> seamed, drifted and, with the proportional
font, broke; the two rules held in all nine. A proportional font stays aligned
but clips its wide letters, so a renderer still wants a monospace font: the
rules guarantee alignment, not looks.

The grid's whole pixels are DEVICE pixels, said so 2026-12-27. Whole CSS pixels
give a phone 390 wide nine to a column and leave thirty unused; whole device
pixels, three to one there, give nine and two thirds, and type seven per cent
larger.

THE LINE HEIGHT GROWS into an empty screen, settled 2026-12-27 on board's 23
samples drawn at a phone's size: none is taller than 23 rows, so rows of 20
points left half the screen empty. At 30 all of them still fit, and are easier
to read across and to tap. At 41, the height that fills the screen, the lines of
one wrapped cell fell apart, hence the limit. A LINK IS MARKED since the same
day: four of the samples spent a line on "Tap a number to call".

The browser renderer that came out of the test is a canvas under one transparent
text layer. Each segment of a row is placed at its first column and stretched to
exactly its columns, and links are <a> elements around their own characters.
That gives tapping, keyboard focus, screen readers, selection, copy and
find-in-page over an exact canvas, at one element per segment; a <br> per row
keeps line breaks in a copy. Columns drawn as DOM boxes work as well, but cost
an element per column and three pixel traps: boxes in whole CSS pixels, shapes
as plain boxes rather than masks or SVG, and no sub-pixel transform.

Colour is optional because an e-ink panel will paint every row in its defaults
and still be a raster renderer. Roles are optional for the same reason, and a
plain text dump does nothing with them, as it cannot add rows.

# The Go package

Rewritten on 2027-01-02 for the new format. A BOARD is what its header states,
as plain fields, and its rows; a ROW is a role and segments. There are no
records, pages or drafts in the API: a program adds rows, and Append writes the
board, or AppendUpdate what changed since another. A READER takes the bytes and
holds the board. Shown is a row as a screen has it, cut and filled to the width,
so that no renderer does that sum for itself.

Add brings a row to the one form, so a program gives its segments as they come,
spaces and all, and no producer computes segments or counts link columns. The
renderer test's own hand-counted link once clipped https://repani.com to
https://repani.c, and no check can catch that, since a shorter link is valid.

THE PACKAGE STAYS LIGHT. It is all a renderer or a program imports, so it takes
the standard library alone, and a test holds it to that: with a list of
characters, it needs none of Unicode's tables.

WHO STATES WHAT. What holds of the whole board -- width, language, as of, valid
for -- is the Board's, and a table never hears of it but for the width it is
laid on. What a table's rows are on the board -- text, title, footer -- is said
to tbl's Set with the table, which cannot know it. Labels, headings and rules it
does know. What one cell is -- colours, bold, a link -- is the Cell's. Set stays
in tbl, as laying a table out is all it does: raster cannot hold it without
taking the line breaker with it, and a package of its own would be board again,
with one user. Pica's language is untouched: a title, a footer and bold have no
mark there, and its rule for a cell's text, wider than a board's list, is tbl's.

THE SAMPLES are 23 whole boards in `testdata/samples`, each in its bytes and as
a listing of its rows, segments and links. They were board's samples, converted
to this format by a program that shares no code with the package, their text,
colours and links held to the old ones column by column. Their first rows were
made titles, their rows of ─ rules, and a last row of links to other boards a
footer; the language is stated, and no time. Their words, names and telephone
numbers are made up, but for the numbers of public services.

# To settle before the format is frozen

Notes from 2027-01-02, when thea became raster's first real user. RASTER.t, its
tests in `testdata/vectors.json`, the Go code and the samples have the new
format since the same day. What is marked AGREED Pavlos has asked for or said
yes to; the rest is Claude's proposal. The names are the new ones; the sections
above, but for The Go package, are of the format before, and have its names.

.term what RASTER.t settles that was not discussed (Claude's, for Pavlos to confirm)
Numbers are little-endian, as in ROW and krypta. A malformed input is refused
whole, as a row has no length by which to find the next. A reader does not check
the one form a writer sends: a small device then needs no code for it, where the
old decoder refused any other. A row past the height is skipped. A row is at
most 255 columns in any case, which bounds what a reader holds. A target is any
ASCII from 21 to 7E, where it was checked against RFC 3986, since raster does
not interpret it. Every box line and block joins its neighbours, where seventeen
were named, as the list now has the double lines. That a tap anywhere on a row
with one link reaches it is no longer the format's, and is a renderer's to do:
thea's page does.
.term what a colour says
Advice to who makes a board, and not the format's. RED is stop: closed,
cancelled, danger. YELLOW is take care: late, changed, a warning. GREEN is fine:
open, on time, now. CYAN is a label. A thing with a colour of its own, a flag or
a bin, may be in it. The words always say what the colour does, for a screen or
an eye without it.

.term the names (agreed)
One word for each thing, and no word for two:

.fmt 12L 20L *L
^name | until now | what it is
raster | raster | the format
board | page, raster | what is shown
header | row count record | record 0, what holds of the whole board
row | row | a numbered line of the board
segment | segment | a piece of a row in one style
as of | | when the data is from
valid for | | how long it holds
.end

.term the roles (agreed)
Six, numbered anew, as nothing is frozen and no board is stored but the samples,
which are to be encoded again:

.fmt 4R 10L *L
^no. | role | the row
0 | text | an ordinary row, until now none
1 | title | opens the board
2 | heading | opens a section, which the next heading or the footer ends
3 | labels | names the columns of a table, until now header
4 | footer | closes the board: its source, links to others
5 | rule | a line across, its look the renderer's
.end

The registry still grows by appending, and a role a renderer does not know is
still read as 0.
.term why labels
Header was the name of the first record and of this row both. Labels says what
the row holds.
.term why a title and a footer
They are the board's pair. The title had role none, so no renderer could tell it
from a row. Colour does not say it: the samples' titles are in six pairs of
colours, and three samples have another coloured bar lower down. Nor is it a
heading, which is one cell: 21 of the 23 have two, the second set right. A board
without a title has no such row.
.term total goes
It is too much a report's (Pavlos), and no sample has one. A table's own foot, a
total under a wider name, waits until something needs it: it can be appended
after the freeze, as an older renderer shows it as text. Its name would be
SUMMARY. Pica's totals are tbl's and stay; what Set makes of one is a text row.
.term why a rule
Raster has none now. Set writes a row of forty ─, 127 bytes, and a renderer can
only guess what it means. ─ stays, for boxes and for part of a row. A rule is
sent empty, and a reader that finds segments in one passes over them and draws
its line, rather than refuse the board. So a first character that gives the line
its shape (Pavlos) can be added later, and older renderers still draw a line.
.term an empty row (agreed)
A row with no segments is blank, unless it is a rule. A role blank was agreed
and dropped the same day: what a row holds already says it, and an empty bar on
a coloured ground is not blank but one space on that ground. A blank row takes 3
bytes, where it takes 47 now, forty of them spaces. It is there and counts; a
removed row is past the height.
.term a new encoding (agreed)
The header states the board's width, language and time, so that a row need not
be filled out to the width. Two records:

.pre
header  00  len  height  width  language  as of(4)  valid for(2)
row     number  role  (length style [tlen target] text)...  00
.end

The language is one byte, from a list that grows by appending, as raster will
not serve every language there is (Pavlos). Proposed: 1 English, 2 Greek, 3
Italian, which eleven of the samples are in, and others when a board needs them.

They take the place of the row record, k, and the row count record. THE HEADER
HAS NUMBER 0 and the rows 1 to 255, the top row 1, so the number of the last row
is the height. Rows count from one, then, where every index counts from zero
now; columns still do. A whole board is sent in ascending order, the header
first.
.term the header (agreed)
Its height is the row count, 0 to 255. It never clears a board: rows past the
height are removed, a greater height adds blank rows, and the rows between stay.
Height 0 blanks the screen, and is sent only to do that, never as the start of a
board or an update. Only the height adds or removes rows: at a new width they
stay, clipped if they are longer, until others come. len counts the bytes after
it, so that fields can be added at the end and an older reader passes over them.
A board's name and how often to ask for it stay with what carries it.
.term as of and valid for (agreed)
As of is when the data is from, in seconds, and valid for is how long it holds,
in minutes, up to 45 days, so that a screen can say a board is old when its
server is dead. As of is not when the board was drawn: one drawn each minute
would change each minute, and thea sends on only what changed. 0 is "not stated"
in the language, as of and valid for, as a small node may know none of them.
.term a whole board and an update (agreed)
A whole board is the header and every row, the blank ones too, so it is right on
a screen that holds anything and nothing is wiped first. An update is the rows
that changed, with the header before them when the height or as of did. A
receiver passes over rows until it has had a header, as it does not know the
width. Proposed: it passes over a row past the height too, since only the header
sets the height, where a row raises it now.
.term a row ends where its content does
A segment's length is its code points. What is left of the row has the last
segment's ground and no link, so a bar reaches the edge. Spaces that this would
give anyway are not sent, which keeps one encoding to a screen.
.term a row longer than the width (agreed)
Where a board is made it is an error: the encoder holds every row to the width
of its header. Where one is shown it is clipped at the width and nothing more:
no wrapping and no mark. Raster does nothing clever (Pavlos), and this comes
only of a producer that sends a new width without the rows laid out for it.
Weighed: … in the last column, to show the cut; refusing the board; passing over
the row.
.term the style byte (agreed)
Eight colours, bold and links, for good: no other style can come after them,
where the colour bytes now have room. The order of the bits is proposed:

.fmt 8L *L
^bits | what
0 to 2 | foreground
3 to 5 | ground
6 | bold
7 | link: tlen and target follow
.end

.term bold (agreed)
Thea needs it. It is emphasis that outlives a renderer without colour: e-ink, a
panel of one colour, an eye that does not tell red from green. Proposed: bold
shows on a glyph and not on a space, as a foreground does, so it keeps to the
foreground's rules: a segment with no glyph is not bold, and where bold alone
changes the later segment starts on the glyph that shows it. A link stays one
segment, so it is bold whole or not at all. A bold letter is as wide as any, and
a renderer with no bold face draws the plain one. Bold is the producer's and a
role the renderer's: one may still set a title bold that is not sent so.
.term what it saves
Measured on the 23 samples with an encoder and decoder that gave every one back
the same: 22,959 bytes now, 15,297 with a 12-byte header, and 87 more with the
blank rows sent, which is 33 per cent less. The header is 11 bytes since the
language is one. The rule rows alone are 5,080 of today's. Deflated it is 4 per
cent less, so what it is for is that there is less to the format. Left out: a
byte for a run of spaces, which would make it 47 per cent and the text no longer
plain.
.term width (agreed)
Any the byte holds, 0 to 255, one to a board, stated by the header. 0 has no
meaning of its own: every row is clipped to nothing. 20 is for half a phone's
screen, or a wall read from afar. Weighed: 15 to 92, two ends to remember where
the byte has its own; a short list of widths, 20 and 40 first; two bits of the
role byte, Pavlos's, or the last segment's end, both before there was a header;
the record `FE W` (variable width, below); rows of 20 on a board of 40 as large
text, set aside since a title needs its forty columns and a role can make a row
taller.
.term a taller row
The line height is one for the whole board. To let a title or a heading be
larger by its role: text rows share one height, and a renderer may make a row
taller for its role. Its letters are no wider, or the text would not fit.
.term several boards on one screen
The line height grows into the empty part of a screen, as if one board had the
screen to itself. Thea shows several.
.term a screen of one colour
It loses the title bar and the alert band. Proposed: any ground but the board's
own is drawn as inverse.
.term the characters (agreed)
A list of 596, which every renderer draws and a producer keeps to. It grows by
appending. In hexadecimal, a range with both its ends:

.pre
0020-007E 00A1-00AC 00AE-017F 0192 01FC-01FF 0218-021B 02C6-02C7
02D8-02D9 02DB-02DD 0384-0386 0388-038A 038C 038E-03A1 03A3-03CE
0401-040C 040E-044F 0451-045C 045E-045F 0490-0491 2013-2014 2018-201E
2020-2022 2026 2030 2032-2033 2039-203A 203C 203E 20AC 2116 2122
2190-2195 2206 2212 2215 2219-221A 221E 2229 2248 2260-2261 2264-2265
2302 2500 2502 250C 2510 2514 2518 251C 2524 252C 2534 253C 2550-256C
2580 2584 2588 258C 2590-2593 25A0 25B2 25BA 25BC 25C4 25CA-25CB 25CF
.end

It is what WGL4 and the two fonts below have in common, and the four Romanian
letters Ș ș Ț ț, which WGL4 lacks. 59 of WGL4's are out, such as ☺ ♀ ♫ ⅛, which
one of the fonts or both do not draw. Everything in the samples and on thea's
recorded boards is in it. Small bars and a check mark were considered and left
out (Pavlos).

The list takes the place of the rules on wide, combining and invisible code
points, and of the Unicode tables behind them. A reader draws □ for anything
else, its shape its own, as □ is not in the list. Arabic and Hebrew are out, and
with them the order of letters that run from right to left. U+00A0 is out, a
space by another number, which gave one screen two encodings; where our programs
take text in, it becomes a space.
.term the fonts (agreed)
Defaults, as raster names none. Both are under the SIL Open Font License.
JETBRAINS MONO, regular and bold, for phones and the web: some 52 KB for the two
cut to the list. Beside JuliaMono, Source Code Pro and Cousine it is as wide, so
none sets more on a phone, and it draws the clearest ● ○. TERMINUS, for small
devices: 8 by 16 pixels, 9,536 bytes a weight for the list, and 16 by 32 for a
wall. Pica stays on JuliaMono. Since real Greek takes under 10 KB, the tier that
folded Greek to Latin letters, decided 2026-12-27, is dropped. Its table is
`greeklish` in `~/repos/_attic/board-2`.
.term a screen with buttons
Links would be reached from left to right, then down.

Weighed and dropped: keeping 15 row numbers for kinds of record to come. What is
new of a row goes in its role and of a board in the header, and nothing else was
found that would need one.

# What is open

.term reference renderers
There is one: raster.js reads a board and its updates in a browser, held to the
same read cases as the Go reader, and gives the board as HTML, whose colours and
type are the page's to set. One in Go (PDF, PNG) has not come. A row can be
looked at on a terminal too (Row.ANSI).

.term PUBLISH for raster pages
PUBLISH (repani-lab/publish) names raster pages, carries a geometry line and
name lines that resolve links, and takes its packet form from qam, which is in
the attic. For this raster its packet form must be stated in its own right,
geometry goes or keeps only an optional count of screen rows, and name lines
lose their link role, which the row now carries; search and autocomplete may
keep them. A page file is a whole page, correct against any page a client holds.

.term bold
Agreed since, for thea, in the style byte (above). Until then not now: no sample
uses it. Its case is emphasis that survives a renderer without colour -- e-ink,
a monochrome panel, a reader blind to colour. Worked out on 2026-10-04 for when
one asks: bit 3 of fg, so 8 to 15 are the eight colours in bold; bold on a space
is as invisible as colour, so segments and the canonical form hold unchanged.
Its cost is a bold face in every font a renderer ships. A renderer that does not
know bold draws the colour without it (A COLOUR A RENDERER DOES NOT KNOW), so it
can join after renderers ship.

.term variable width
Fixed at forty until real use asks for more; a general row format may want any
width. Worked out on 2026-10-02 for when it does: a page record `FE W`, W from 1
to 255, that also empties the page; rows then 0 to 253; every forty becomes W; a
whole page starting `FE W`. Fitting W columns to a screen stays the renderer's.

# Provenance

.item The first raster, retired 2026-10-04: `~/repos/_attic/raster`; its only
consumer, pica's cell writer: `~/repos/_attic/pica-cell`.
.item The design's working history, and board's language and compiler:
`~/repos/_attic/board-2`, its DESIGN.t and commits from 2026-10-02.
.item The first board, with the corpus measurements behind forty columns:
`~/repos/_attic/board`.
.item The nine mock boards the record was settled from:
`~/repos/tmp/geometry/out/bill-mock.html`.
.item The renderer test: `~/repos/tmp/geometry/out/board-align.html` and
`board-align-data.js`. Serve the directory to view it; the webfonts do not load
from file://.

.width 80
.cols 1
.font sans
