REC — Records
.by Pavlos Christoforou
.date 2026-11-21
.rights All rights reserved © repani.com
.rem Draft, not frozen.

A .rec file declares one stream's record types: what each stored ROW row holds,
position by position, under which key, how it is held, and what must hold of it.
A program reads and writes records by name; the row stays positional, as ROW
wants it.

# 1. Grammar

A statement starts at column 0 and continues on indented lines. An indented line
starting "-" is a row of its record, one starting "check" a check of it
(sections 7 and 8). A comment is a # at a line's start or after a space, and
before a space or the line's end, outside a string.

A schema is one or more files read together, in order, as one: an app's own
file, say, and a generated file of rows beside it. A name is declared once
across them all; an error names its file and line, and every one is told. Which
stream a schema is for is the program's to say, not the file's.

.pre
file       = { typedef | record }
typedef    = name [ "(" name { [ "," ] name } ")" ] "=" type
record     = name { field } "at" key { "|" key } [ "once" | "rows" ]
             { row } { check }
row        = "-" cell { cell }
check      = "check" Name ":" expr
field      = name [ ":" type ] [ "?" ]
           | "(" alt { "|" alt } ")" [ "?" ]
alt        = field { field } | "none"
type       = term { constraint }
term       = base | name [ "(" name { [ "," ] name } ")" ]
           | "{" field { field } "}"
           | "[" field { field } "]"
           | "(" name { "|" name } ")"
base       = "str" | "int" | "dec" | "f64" | "bool" | "date" | "utc" | "time"
           | "dur" | "bin"
constraint = pattern | cmp literal | "len" lencmp literal | "bytes" lencmp literal
           | "scale" scale | "in" domain
cmp        = ">" | ">=" | "<" | "<=" | "!="
lencmp     = ">" | ">=" | "<" | "<="
scale      = an int, 0 to 15 | name "[" name "]" "." name
domain     = elem | "(" elem { elem } ")"
elem       = name [ "." name ] | literal
key        = text with at most one hole "{" name [ ":" type ] "}", at its end
.end

A statement with "=" in it is a named type; any other is a record type, which
may start with a group. A type's arguments touch its name, money(cur); after a
space, "(" starts a group.

Each constraint fits its term and is read when the file is: a pattern is a
str's, a comparison a base type's, len a row's or a list's (its items), bytes a
str's (its UTF-8) or a bin's, scale a dec's; every literal is a value of its
term's type. A named type is read so whether a field uses it or not, its
parameters standing for the fields a use gives them.

# 2. Rows of items

A record's row is its type's name (item 0), then its fields, one position each.
{...} is a nested row of fixed positions. [...] is a row of elements: with one
position, each element is that item; with several, a row of them. len counts a
row's items.

A record type's rows nest no deeper than ROW's four levels, the record itself
the first: one that does is refused as the file is read, no row being able to
hold it. A record type within itself is not followed round; how deep its records
go is for ROW to refuse.

# 3. Names

A bare name stands for name:name, in a field and in a hole: its type is the type
of that name, a base type or a named one. Inside a type a bare name is always a
name; a str literal there is quoted.

A name in a type's arguments or a scale names a field at an earlier position, of
this row or of an enclosing one, the nearest first; a nested record type starts
afresh. A hole names a field: the record's own, which must be present and which
the key must agree with, or else one the hole declares, typed by its name or by
":type". A hole's type is a base type's, and its text in a key is read as one:
under a/{n:int} the key a/5 holds n, the int 5.

# 4. Alternatives

x? is (x | none). A group (a | b) takes one or more positions. Decoding chooses
the alternative by its first item: its ROW type, or, for a record type, its item
0. Encoding chooses the alternative whose first field is present, else none. So
no alternative starts with an optional field or a group, and the alternatives of
a group differ in their first item and share no field name. A union (x | p | n)
takes one position and is of record types, told apart by item 0; alternatives of
other types are a group.

No two fields that stand side by side share a name, a list and a row have a
field at least, and a named type is not made of itself. (TestHints)

# 5. Values

A literal is a value of its term's base type, as ROW's text writes it, read by
row.ParseValue. A pattern is anchored at both ends, and one that starts with ^
or ends with $ is refused: /^s3:/ is written for a value that starts so, and
would match that start alone, where /s3:.*/ is meant; /\.csv$/ likewise, for
/.*\.csv/ (TestHints). "." matches any character, and a pattern keeps to what Go and JavaScript (with its u flag) read alike: no
lookaround, backreferences, flags or (? other than (?:, POSIX classes, \p, \b,
or \s and \S, whose spaces differ; name the spaces, [^ \t\n\r]. A character is
named by its code point as \u{2028}, which Go is given as its \x{2028}; \x{...}
and \u without braces, which the two read apart, are refused
(testdata/names.rec's visible names a set so).

A dec is held by a program as ROW's decimal, whatever its scale. "in T" is T's
key; "in T.f" the values of f in T's records. Values compare as in 8.1: numbers
by value, strings by their characters' code points. A bool and a bin have no
order, but two of one type are the same or not, a bin byte for byte.

# 6. Keys

The templates of one record type do not overlap: no prefix is a prefix of
another's. The field a hole names is of a base type. Record types may share a
template; item 0 tells them apart.

# 7. Holding and rows

once: held once; otherwise put again. Refusing a second put of a key held once
is the store's, which knows what is stored; the schema says which.

rows: the type is its rows alone, the app's: a store holds no record of it, and
a decode reads its rows whatever is stored, so nothing stored stands above a row
a later schema ships (a currency's digits under its code). It has rows, and
never changes, as a type held once never does.

A record type's rows are in every stream, beneath what is stored: a stored
record at a row's key stands in its place. Whether a stream may hold a record at
a row's key at all is the store's to say, as every key is, but for a type held
as rows, whose records are the file's. A record with rows has plain fields of
base types, and no two rows share a key. A cell is a literal of its field's
type; a str cell may be bare when it holds no space, quote or #.

So an app ships the data it needs, a stream adds its own beside it, and an
upgrade that adds a row never invalidates what a stream already stored.

# 8. Checks

A check is a record's invariant, named so that a refusal names it:

.pre
check FixedOver: sum sharers.fixed <= amount
.end

.pre
expr  = or
or    = and { "or" and }
and   = not { "and" not }
not   = "not" not | sum [ cmp sum ]
sum   = unary { ("+" | "-") unary }
unary = "-" unary | fn unary | "(" expr ")"
      | number | string | "none" | "true" | "false" | path | lookup
number = digits [ "." digits ]
fn    = "sum" | "any" | "all" | "len" | "distinct" | "unique"
path  = name { "." name }
lookup = name "[" [ expr ] "]" { "." name }
cmp   = "==" | "!=" | "<" | "<=" | ">" | ">="
.end

A literal in a check is a number or a quoted string; a date or another value is
compared through a field, not written. A check runs on the record and on a
record carried inside it (an edit's replacement), which has no key: there a
check reading a field only the key holds is skipped.

A bare name is always a field of the record, so a field may share a record
type's name. Another record is reached only by key: T[k] is the record of type T
at key k, and T[] the one record of a type whose key has no hole, as a scale
reads iso[c]. In a check on x, settle is x's own field and settle[] the trip's
settlement currency:

.pre
check SettledHome: settle == none or settle.cur == settle[].code
.end

A name that is no field is an error naming the lookup, not another meaning; so
is one further along a path, each name being followed along the types (8.2). A
lookup that finds no record is none, and so is one by a none key; a comparison
of none with an ordered value fails the check, naming why.

Along a list a path takes each element's field, none dropped. any and all read
truth (none, false, 0, "" and an empty list are false); len counts; distinct
holds when no value of a list repeats. unique f holds when no other record of
the type has the same f.

What a check reads is bounded by what it names, never a stream whole: the record
and its key, another record by key (T[k], T[], a domain in T), and at most the
records of one type (unique, a domain in T.f). A store answers each through
State, from an index: Get by a key, Each by the prefixes of one type's
templates. So checking a write, which a store does inside it, costs what the
checks name, not what the stream holds. A construct that would read more, a
stream entire or records beyond one type, is not admitted.

## 8.1 Numbers

A check adds, subtracts, sums and compares numbers, exactly, over ints and ROW's
decimals (repani.com/dec): at the larger scale, an empty sum 0, and by value
across scales (90.0 is 90.00). In between a number may outgrow ROW. It does
nothing more: a check states what must hold of what is stored, and a program's
own computations (a conversion, a share) are the program's.

In a check a sign belongs to the expression: a number there is unsigned, and 2-1
is a subtraction.

## 8.2 What is refused as the file is read

A check no record could pass, or that would fail on every one, is an error in
the file: two fields, or a field and a literal, of types that never compare (a
date and a utc; an f64 and a number), + or - on what is no number, a list's
function on a single value, and a date or a time written out, 2027-01-31 being
no subtraction. (TestHints)

So is a path with a name that is no field where it stands: one a row, or the
record looked up, does not have, or any past a value. It would read as none on
every record, and a sum along it as 0. A list of values, split:[share:dec], is
therefore named alone: sum split, not sum split.share. Of a union, a field of
any one of its records will do. (TestHints)

# 9. Checking

How a row is judged, normatively. Each rule names the test that holds it
(checking_test.go, rec_test.go, js_test.go); a change to a rule changes its test
first. A program checks a write by decoding it live against the state it lands
into, and reads what is stored by decoding it not live.

.item C1 ONE CHECK. Decode is the one check. Encode lays a record out as its row
and checks nothing: a row Encode makes may be one Decode refuses.
(TestEncodeChecksNothing)
.item C2 IN ORDER. Decode reads the positions in order, each's type and
constraints; then the key, which must agree with the record; then the checks, in
the file's order. The first failure is the answer, and a check's names the check
(CheckError, an Error's check). (TestOrder)
.item C3 NOT LIVE. Decoding not live judges the row by what never changes: its
shape and constraints, its key, and the domains and checks that read only the
record, its key, rows, and records of types held once. (TestVectors, TestLookup)
.item C4 LIVE. Decoding live judges as well what reads records of types put
again: those domains and checks, and every unique, against the state given; for
a write, the state it lands into, the write among it. (TestVectors, TestLookup)
.item C5 KEYED. A check that reads a field only the key holds runs under a key:
a record read alone, with no key, skips it. (TestKeyed)
.item C6 NESTED. A record carried inside another, an edit's replacement, runs
its own checks when the record that carries it is decoded; having no key, it
skips its keyed ones. (TestFixes)
.item C7 LOOKUPS. T[k] is the state's record of type T at key k, else T's row
there, else none (for a type held as rows, its row alone: C12); T[] the same for
a type whose key has no hole. A none key names none. A comparison of none with
an ordered value fails, naming why. (TestLookup, TestBeneath, TestFixes)
.item C8 THE STATE. Of stored bodies (Schema.State), the last under a key
stands, an empty one deletes the key, and one that does not decode, not live, is
no record. A store's own (Schema.StateOf) reads alike, through its Store: a
lookup by its key, a scan by the prefixes of one type's templates, never the
stream whole (Checks). (TestState)
.item C9 STAYS READABLE. A record accepted live when it landed reads the same,
not live, however records put again have changed since: decoding not live reads
only rows, which a schema only adds, and records held once, which a store never
changes or deletes. A scale reads only those (lint). (TestStaysReadable,
TestLint)
.item C10 TWINS. rec.js gives Go's answer to every case, error words included.
(TestJS)
.item C11 A SCHEMA ONLY GROWS. A schema's next version keeps every statement of
the one deployed (each named type, each record type with its key and its checks)
unchanged, spacing aside, and every row of it; it only adds statements and rows.
Records stored were judged by the one deployed, and a device not yet updated
reads by it: a type, a constraint or a check changed, stricter or looser or a
check dropped, would make what is stored, or what a newer device writes,
unreadable somewhere. A new rule is a new record type. Compatible (Go) says
whether two versions keep it; an app holds its schema to the copy it last
deployed. (TestCompatible)
.item C12 ROWS ALONE. A type held as rows is its rows: a decode reads them
whatever the state holds, so a record stored of it, under a row's key or
another, is none of it, and nothing stored stands above a row a later schema
ships. A type held as rows has a row at least. (TestFixes, TestLint)

## Open

.item Compatible reads text, so a change that only accepts more (a pattern
loosened, a check dropped) is refused with the rest: proving one looser is no
text's to do. Such a change is decided by hand, and the deployed copy taken up.

# 10. Data

A .data file holds records as text, for an agent, mostly, to write, a person to
read and a program to run by: configuration, seeds, reference data. The schema
is the program's own; the file says nothing of it.

.pre
# who may do what
request office_move
  makers       staff finance
  approvers_1  director
  approvers_2  none

station
  name  "Larnaca airport"
  temp  26.437      # at the tower
.end

.item D1 A RECORD starts at column 0 with its type, then, when its key has a
hole, the value the hole takes; its key is its type's first template. An
indented line is a field of the record above it. (TestData)
.item D2 A FIELD is its name, then its value; a list's field is its name, then
any number of values. Fields stand in any order, each once; the field the key
holds is stated there alone. (TestData, TestDataErrors)
.item D3 A VALUE is written as ROW's text writes it, and read as its field's
type. Spaces and tabs part values. A string stands bare unless it is empty,
holds a space, a tab or a quote, or is none or a lone #; then it is quoted. A #
alone begins a comment; blank lines are ignored. (TestData)
.item D4 EVERY FIELD IS STATED. An optional field with no value says none; a
list with none in it is its name alone. A field left out is an error, so what
was forgotten never reads as what was decided. (TestDataErrors)
.item D5 WHAT IT DOES NOT WRITE. A value, or a list of them: a field that holds
rows, a list of rows, and a record with a group of alternatives (x? aside) are
refused. So is a type held as rows, which is the schema's alone.
(TestDataErrors)
.item D6 JUDGED TOGETHER. All the files read are one set of records, each
decoded live against the state they make, whatever their order: domains, checks
and lookups all run. (TestData, TestDataErrors)
.item D7 EVERY FAULT, WHERE IT IS. Each line that does not read is told, and
each field the record lacks; then, of a record that reads, each field's failure
at its line, or, its fields sound, each check's at the record's. What fails only
because a record or a field it names is at fault is not told beside it, and
hides no other fault. (TestDataErrors)

No statement here is a schema's, so C11 does not bind a .data file: a program's
configuration changes as it likes. A program's own state, written by it and read
back, is a row.

# 11. Go and JavaScript

rec.js is the Go package's twin, served beside row.js and dec.js (Go embeds it
as JS). Both give the same answer to every case, error words included:
js_test.go has Go read each case and rec.js, in headless Chrome, match it.

.fmt 76 34L *L
^Go (JavaScript) | does
Parse (parse) | reads and checks a schema's .rec files, File{Name, Text} ({name, text})
Schema.Decode (decode) | a stored row under its key to a record, checked; live adds what reads records that can change
Schema.Encode (encode) | a record to its row; decoding is what checks it
Types Keys Hold Rows (types keys hold rows) | the record types, their keys, their holds, their rows
KeyOf (keyOf) | the key a record is stored under, by its first template and the field its hole names, which a record carries
Valid (valid) | nil (null) when a value is of a named type, else why not: one rule for a word a program reads, as its records hold it
State (a state) | the stream as it stands: Get (get) by type and key field, Each (each) by type
Schema.State (state) | the State of stored bodies, Body{Key, Body} ({key, body}), each decoded when first read
Schema.StateOf (Go only) | the State of a store's Store: Body by a key, Each by a prefix, so a server checks a write by the records its checks name; a device holds its streams whole
Schema.Data (Go only) | .data files to their records, judged together (section 10); every error, by file and line
Compatible (Go only) | whether a schema's next version keeps the one deployed (C11): a check made before a deploy
CheckError (an Error's check) | a refusal by a check, named: a program words it by the name
.end

A record is Record{Type, Fields} in Go and {type, fields} in JavaScript. Its
values are ROW's, as row and row.js hold them: a dec is a row.Decimal in both.
