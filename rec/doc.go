/*
Package rec implements REC, the records dialect: a stream's record
types written as text -- what each stored ROW row holds, position by
position, under which key, how it is held, and what must hold of it.
A program reads and writes records by name; the row stays positional.
This comment is the authoring reference (printed by rec spec); the
normative standard is REC.t in this directory.

# Files

A schema is one or more .rec files read together, in order, as one:
an app's own file beside the files it builds on (shared types, a
generated table of rows). A name is declared once across them all;
an error names its file and line.

A statement starts at column 0 and continues on indented lines. An
indented line starting "-" is a row of its record, one starting
"check" a check. A comment is a # at a line's start or after a
space, and before a space or the line's end, outside a string.

	# named types: a statement with "=" in it
	person   = str /[0-9A-HJKMNP-TV-Z]{8}/
	entry    = str /[0-9A-HJKMNP-TV-Z]{26}/
	note     = str bytes <= 280
	rolename = str in ("editor" "reviewer" "owner")

	# record types: fields, then "at" and the key
	role     holder:person                     at role/{name:rolename}
	item     kind:str in ("approve" "ack") what:note
	                                           at item/{id:entry}    once
	verdict  pass:bool why:note escalate:bool  at verdict/{item:entry} once
	         check Approvable: item[item].kind == "approve"

# Grammar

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
	base       = str int dec f64 bool date utc time dur bin
	constraint = pattern | cmp literal | "len" lencmp literal
	           | "bytes" lencmp literal | "scale" scale | "in" domain
	cmp        = ">" | ">=" | "<" | "<=" | "!="
	lencmp     = ">" | ">=" | "<" | "<="
	scale      = an int, 0 to 15 | name "[" name "]" "." name
	domain     = elem | "(" elem { elem } ")"
	elem       = name [ "." name ] | literal
	key        = text with at most one hole "{" name [ ":" type ] "}",
	             at its end

A type's arguments touch its name, money(cur); after a space, "("
starts a group.

# Types and constraints

The base types are ROW's (row spec). Each constraint fits its term:
a pattern a str's, a comparison a base type's, len a row's or a
list's (its items), bytes a str's (its UTF-8) or a bin's, scale a
dec's. Every literal is a value of its term's type, written as ROW's
text writes it; a str literal is quoted.

A pattern is anchored at both ends and keeps to what Go and
JavaScript read alike: no lookaround, backreferences, flags, (?
other than (?:, POSIX classes, \p, \b, \s or \S (name the spaces:
[^ \t\n\r]). A code point is written \u{2028}.

"in T" is the keys of T's records; "in T.f" the values of field f
in T's records; "in (a b c)" the listed literals or fields.

# Rows of items

A record's row is its type's name (item 0), then its fields, one
position each. {...} is a nested row of fixed positions. [...] is a
row of elements: with one field, each element is that item; with
several, a row of them. len counts a row's items. Rows nest to
ROW's four levels, the record itself the first.

# Names

A bare name stands for name:name, in a field and in a hole: its type
is the type of that name, base or named. A name in a type's
arguments or a scale names a field at an earlier position, of this
row or an enclosing one, nearest first.

# Alternatives

x? is (x | none). A group (a | b) takes one or more positions;
decoding chooses the alternative by its first item, so no
alternative starts with an optional field or a group, and the
alternatives differ in their first item and share no field name. A
union (x | p | n) takes one position and is of record types, told
apart by item 0.

# Keys

	at e/{id:entry}             the record's own field, or one the
	                            hole declares, typed by its name or :type
	at settle                   no hole: one record of the type
	at e/{id:entry} | pay/{id:entry}   several templates

A hole's type is a base type's, and its text in a key is read as
one. The templates of one record type do not overlap; record types
may share a template, told apart by item 0.

# Holding

	(none)  put again: a later put under the key replaces it
	once    held once; never changed or deleted
	rows    the type is its rows alone, shipped in the schema; a
	        store holds no record of it

	iso  code:str /[A-Z]{3}/ digits:int >= 0 name:str  at iso/{code} rows
	     - EUR 2 Euro
	     - JPY 0 "Yen"

A record type's rows lie beneath every stream. A cell is a literal
of its field's type; a str cell may be bare when it holds no space,
quote or #. A record with rows has plain fields of base types.

# Checks

A check is a record's invariant, named so a refusal names it:

	check FixedOver: sum sharers.fixed <= amount
	check SettledHome: settle == none or settle.cur == settle[].code

	expr   = or
	or     = and { "or" and }
	and    = not { "and" not }
	not    = "not" not | sum [ cmp sum ]
	sum    = unary { ("+" | "-") unary }
	unary  = "-" unary | fn unary | "(" expr ")"
	       | number | string | "none" | "true" | "false" | path | lookup
	fn     = "sum" | "any" | "all" | "len" | "distinct" | "unique"
	path   = name { "." name }
	lookup = name "[" [ expr ] "]" { "." name }
	cmp    = "==" | "!=" | "<" | "<=" | ">" | ">="

A bare name is always a field of the record. Another record is
reached only by key: T[k] is the record of type T at key k, T[] the
one record of a type whose key has no hole. A lookup that finds
nothing is none; comparing none with an ordered value fails the
check. Along a list a path takes each element's field, none dropped.
any and all read truth (none, false, 0, "" and [] are false); len
counts; distinct holds when no value of a list repeats; unique f
holds when no other record of the type has the same f. Numbers are
ints and decimals, exact; a literal is a number or a quoted string.

# Growth

A schema only grows: its next version keeps every statement and row
of the deployed one unchanged, spacing aside, and only adds. A new
rule is a new record type.

# Data files

Records as text, for an agent or a person to write and a program
to read against its schema. A record starts at column 0 with its type,
then the value its key's hole takes; each field is an indented
line, its name and its value, a list's values parted by spaces:

	# who may do what
	request office_move
	  makers       staff finance
	  approvers_1  director
	  approvers_2  none

	station
	  name  "Larnaca airport"
	  temp  26.437      # at the tower

read by

	request  makers:[role:str] approvers_1:[role:str]? approvers_2:[role:str]?
	                                           at request/{id:str}
	station  name:str temp:f64                 at station

Values are written as ROW's text writes them. A string stands bare
unless it is empty, holds a space, a tab or a quote, or is none or
a lone #; then it is quoted. Every field is stated, in any order,
once; the field the key holds is stated there alone. An optional
field with no value says none; an empty list is its name alone.
Comments are a # alone, to the line's end. A value or a list of
values is all a field holds here: no nested rows, no groups.

# The rec CLI

	rec check FILE...   check .rec files as one schema, and .data files
	                    against it, as one set of records; or .row files
	                    (labelled ROW text, a row per record, labelled
	                    by its key), but not both kinds in one run
	rec spec            this reference
	rec help            usage

The records given are judged together, every check and domain
run, lookups reading them and the schema's rows. A lookup that finds nothing finds none: check records that
refer to each other in one run. Errors print as file:line: message,
one per line. Exit 0 valid, 1 invalid, 2 usage.

# Go and JavaScript

Parse reads a schema's files; Schema.Decode reads a stored row under
its key to a record, checked against a State (Get by key, Each by
type), live adding what reads records that can change;
Schema.Encode lays a record out as its row and checks nothing;
Schema.State makes a State of stored bodies; Compatible says whether
a next version keeps the deployed one; Schema.Data reads .data
files to their records. rec.js, embedded as JS, is the twin,
giving Go's answer to every case; Data, StateOf and Compatible
are Go's alone.
*/
package rec
