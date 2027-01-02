RASTER
.date 2027-01-02
.by Pavlos Christoforou
.rights All rights reserved © repani.com

A raster is a board of text in bytes: numbered rows of fixed-width columns, in
eight colours, bold, and links. A WRITER makes the bytes, and a READER keeps a
board and applies them to it. `testdata/vectors.json` holds the tests.

# Bytes

An input is any number of records, one after the other, each a header or a row.
A field is one byte unless a size follows it in parentheses. Numbers are
unsigned and little-endian. Bytes and code points are in hexadecimal.

.pre
header   00  len  height  width  language  as_of(4)  valid_for(2)
row      number  role  segment...  00
segment  length  style  [tlen  target(tlen)]  text
.end

# The header

.fmt 11L *L
^field | meaning
len | the bytes that follow it in the header, 9 or more. A reader skips those past the ninth; a writer sends 9
height | the rows of the board, 0 to 255
width | the columns of every row, 0 to 255
language | 0 not stated, 1 English, 2 Greek, 3 Italian. Any other is read as 0
as_of | when the data is from, in seconds since 1970-01-01 UTC; 0 not stated
valid_for | the minutes from as_of for which the data holds; 0 not stated
.end

If both times are stated, the board is old once the time is past as_of + 60 ×
valid_for, and a renderer says so.

# The row

.term number
1 to 255; row 1 is the top.
.term role
What the row is. Any value not here is read as 0.

.fmt 4R 10L *L
^role | name | the row
0 | text | an ordinary row
1 | title | the board's title
2 | heading | the title of a section
3 | labels | the names of the columns below
4 | footer | the board's closing row
5 | rule | a line across the board. A writer sends no segments; a reader skips any there are
.end

.term segments
From column 0, each starting where the one before it ends. The byte 00 in place
of a length ends the row. The columns after the last segment are spaces on its
ground, with no link; in a row without segments they are on ground 0.

# The segment

.term length
Its code points, 1 to 255, each one column. A row's lengths add up to at most
255.
.term style
Bits 0 to 2 are the foreground and 3 to 5 the ground, each a colour; bit 6 (40)
is bold; bit 7 (80) is a link.
.term tlen, target
There only for a link: 1 to 255, and that many bytes, each 21 to 7E. The target
is a URI reference; other characters are percent-encoded. Raster does not
interpret it, and a program that opens one checks it first.
.term text
As many code points as length says, in UTF-8.

The colours are 0 the theme's own, 1 red, 2 green, 3 yellow, 4 blue, 5 magenta,
6 cyan, 7 white. Colour 0 is the theme's text colour as a foreground and the
board's background as a ground.

# The characters

A writer sends only these 596, a range with both its ends. Any other character
is valid to a reader, which shows □ in its column. The list grows only by
appending.

.pre
0020-007E 00A1-00AC 00AE-017F 0192 01FC-01FF 0218-021B 02C6-02C7
02D8-02D9 02DB-02DD 0384-0386 0388-038A 038C 038E-03A1 03A3-03CE
0401-040C 040E-044F 0451-045C 045E-045F 0490-0491 2013-2014 2018-201E
2020-2022 2026 2030 2032-2033 2039-203A 203C 203E 20AC 2116 2122
2190-2195 2206 2212 2215 2219-221A 221E 2229 2248 2260-2261 2264-2265
2302 2500 2502 250C 2510 2514 2518 251C 2524 252C 2534 253C 2550-256C
2580 2584 2588 258C 2590-2593 25A0 25B2 25BA 25BC 25C4 25CA-25CB 25CF
.end

# The reader

A reader starts with no board. It checks an input whole before it applies any of
it, and a malformed input changes nothing. An input is malformed if:

.item it ends inside a record;
.item a header's len is under 9;
.item a row's lengths add up to more than 255, a rule's too;
.item a tlen is 0, or a byte of a target is not 21 to 7E;
.item a segment's text is not UTF-8: a stray or missing continuation byte, an
overlong form, a surrogate, or a code point above 10FFFF.

An input has no largest size, and a whole board alone can take 17 MB. A reader
may refuse an input it has no room for, as it does a malformed one.

An empty input is valid. Records are applied in order:

.item A header sets every field of the board. Rows past the height are removed,
and new ones are blank: role 0, no segments. The other rows stay as they are, at
a new width too.
.item A row replaces the row of its number, whole. Before any header, or past
the height, it is skipped.

A row longer than the width is kept whole and shown clipped at the width, a link
too. It is not wrapped or marked.

# The writer

A whole board is the header, then every row in ascending order, blank ones too.
An update is the rows that changed, with the header before them if it changed.
Height 0 blanks the screen and is sent only for that.

A reader cannot tell that it missed an input, or that one was cut between two
records: it then shows rows of two boards, and no error. So what carries the
bytes must deliver an input whole or not at all, and an update only to a reader
that holds the board it was made from. A reader that missed or refused an input
is sent a whole board.

A writer sends each row in one form, so that equal rows are equal bytes. A SPACE
is U+0020, and a GLYPH any other character.

.item 1. A segment without a glyph has foreground 0 and is not bold.
.item 2. Where two segments meet on one ground and neither is a link, they
differ in foreground or bold, the first holds a glyph, and the second starts
with one.
.item 3. Two links that meet have different targets.
.item 4. A last segment that is not a link ends with a glyph, unless it is one
space on a ground other than that of the segment before it, or than 0 if there
is none.

Segments given in another form are brought to this one: joined, cut and trimmed,
with every glyph's foreground and bold, and every column's ground and target,
kept. What cannot be is an error, and nothing is sent: a character outside the
list; a target outside its bounds; a role or a language not in its table; a
number too large for its field; more than 255 rows; links that meet on one
target, on two grounds or with glyphs in two foregrounds or weights; and, once
in this form, a row longer than the width or a rule with segments. A reader does
not check the form.

# The renderer

.item Every column is a box of one size, and a character stays in its own,
whatever its font's advance. Box lines and blocks (2500 to 2593) reach the edges
of their box, so that they join.
.item A link is marked, underlined where that can be done. Activating it gives
its target to the program.
.item Text, columns and links are owed. Colour, bold and the look of a role are
as the screen allows, and never change a column. A screen of one colour may show
any ground but 0 inverted.
.item A theme gives each colour three values: as text on ground 0, as text on
another ground, and as a ground.
.item Rows that do not fit the screen stay reachable.

# Example

A title, white on blue; a rule; and a row with a link to 903 and bold yellow. 24
columns, English, as of 2027-01-02 12:00:00 UTC, valid for 60 minutes: 60 bytes,
with text in quotes.

.pre
00 09 03 18 01 C0 E6 38 6B 3C 00
01 01  0A 27 "Departures"  00
02 05  00
03 00  06 00 "22:50 "  06 80 03 "903" "Athens"  06 43 "  Late"  00
.end

# The tests

`testdata/vectors.json` has two lists. Each case has a name, and a note where
the name does not say why.

.term write
A board and either hex, its bytes as a whole board, or error, true. In a segment
of the board, a fg, ground, bold or target that is left out is 0, 0, false or
none.
.term read
inputs, in hex, given in turn to a reader that starts with no board; refused,
the indexes from 0 of those that are malformed, if any; and shown, the board at
the end, null if there is none.

A case of each, without its name:

.pre
{"board": {"width": 4, "language": 0, "as_of": 0, "valid_for": 0,
  "rows": [{"role": 0, "segments": [{"text": "a", "target": "x"}]}]},
 "hex": "00090104000000000000000100018001786100"}

{"inputs": ["00", "00090104000000000000000100018001786100"],
 "refused": [0],
 "shown": {"height": 1, "width": 4, "language": 0, "as_of": 0,
  "valid_for": 0, "rows": [{"role": 0, "text": "a   ", "fg": "0000",
  "ground": "0000", "bold": "....", "links": [[0, 1, "x"]]}]}}
.end

In shown, a row is its role and, but for a rule, what is in each of its columns:
text; fg and ground, a digit a column; bold, b or a dot a column; and links, a
start, end (exclusive) and target for each link segment of which a column shows.
Roles, languages and characters are as they are read, and colours and bold as
they were sent, on spaces too. A column after the last segment has fg 0 and is
not bold.
