/*
Package rec implements REC: records as text, held to a schema. A .rec
file is a schema: the types of record there are, the fields of each,
and what must hold of them. A .data file holds records, written by
hand for a program to read: a configuration, settings, reference data.
A schema may also describe the rows a program stores (Stored rows).

This comment is the reference, printed by rec spec, and all it takes to
write either file. REC.t, beside the code, is the standard it follows.

# A schema and its data

shop.rec:

	# named types: a name, =, a type and its rules
	code   = str /[a-z]+/
	money  = dec >= 0 scale 2

	# record types: a name, its fields, then at and its key
	shop   name:str != "" currency:str in ("EUR" "USD")
	       opens:time closes:time shut:[day:date] phone:str?
	                                              at shop
	       check Hours: opens < closes

	maker  name:str country:str?                  at maker/{code}

	item   name:str maker:code in maker price:money stock:int >= 0
	       tags:[tag:str] until:date?             at item/{id:str}
	       check OneName: unique name

shop.data:

	shop
	  name      "The corner shop"
	  currency  EUR
	  opens     08:30
	  closes    19:00
	  shut      2027-01-01 2027-12-25
	  phone     none

	maker acme
	  name     Acme
	  country  CY

	item lamp-2                 # its id, so no id line below
	  name   "Desk lamp"
	  maker  acme
	  price  24.90
	  stock  12
	  tags                      # an empty list
	  until  none

"rec check shop.rec shop.data" prints nothing when both are right, and
otherwise each fault by its line, with what to write instead.

# Data files

A record starts at column 0 with its type, then its key's value, or
the type alone where the key takes none. That first line states the
field the key holds: item lamp-2 has said the id, and no id line
follows. Every other field has an indented line of its own, in any
order: its name, then its value.

An optional field with no value still has its line, which says none; no
other field may. A list's values stand on its one line, and an empty
list is the field's name alone. Spaces or tabs are all that parts one
thing from the next: no colon or = after a name, no comma or bracket in
a list, no dash before a line. Nothing goes on to a second line. A
comment is a # and a space, at a line's start or after a value, and
runs to the line's end; blank lines mean nothing.

A value is read as its field's type, whatever it looks like: 5 is a
string where the field is a str. A string stands bare, marks and all
(https://example.org/?a=b,c), unless it is empty, holds a space, a tab
or a ", or is none or a lone #; then it is quoted, with JSON's escapes:
"say \"hi\"".

Files read together are one set of records, in any order: a record may
name one that comes later. A file does not say what its schema is; the
program that reads it knows.

# Values

The base types are ROW's ten. A value is written the same in a .data
file and in a schema, but that a str in a schema's rule is always
quoted:

	type  what it is          written                          in Go
	str   text                Larnaca  "Larnaca airport"  ""   string
	int   a whole number      12  -7  0  12_000                int64
	dec   an exact decimal    24.90  0.0025  -3                row.Decimal
	f64   a measurement       26.437  -0.5  1e-7               float64
	bool  yes or no           true  false                      bool
	date  a day               2027-01-31                       row.Day
	utc   an instant          2027-01-31T06:30:00Z             time.Time
	time  a time of day       06:30  06:30:15                  row.TimeOfDay
	dur   a length of time    1h30m  45s  250ms  48h  0s       row.Duration
	bin   bytes               0x0aff  0x                       []byte

Money, and whatever is exact, is a dec, which keeps the digits it is
written with. An int lies within ±(2^53-1). A utc ends in Z, or in its
offset, +02:00. A dur is of h, m, s and ms, in that order; it has no
days, and two are 48h. Nothing is finer than a millisecond.

# Schemas

A schema is one or more .rec files read together as one: an app's own
file beside the files it builds on (shared types, a generated table of
rows). Its statements stand in any order, and a name is declared once
across them all.

A statement starts at column 0 and goes on over indented lines. One
with = in it names a type. Any other is a record type: its name, its
fields, at and its key, then an indented line for each check. A
comment is a # at a line's start or after a space, and before a space
or the line's end, outside a string.

A name is lowercase letters, digits and _, and starts with no digit.
These words of the language name no field: at in len bytes scale none
true false and or not sum any all distinct unique.

	stock:int          a field and its type
	phone:str?         one that may be none
	tags:[tag:str]     a list, whose item has a name too
	code               code:code, of the type of that name

Rules follow a type, and every one must hold; the ? comes last:

	str /[A-Z]{3}/         the pattern matches the whole of it
	str != ""              anything but this
	int >= 1 <= 65535      its bounds: any type's, but a bool's and a bin's
	f64 >= -90 <= 90
	date >= 2027-01-01
	dec scale 2            exactly two digits after the point: 24.90
	str in ("a" "b")       one of these
	code in maker          what a maker's key holds: acme, of maker/acme
	str in item.name       the name of some item record
	code in (maker "any")  a list may mix the three
	str bytes <= 80        its length, in bytes of UTF-8
	[n:int > 0] len > 0    how many items; a rule on each stands inside

A length with two bounds says its word with each: bytes >= 2 bytes <= 80.

A pattern matches the whole value, so none starts with ^ or ends with $:
a str that starts with s3: and goes on is /s3:.+/, one that ends with
.csv is /.*\.csv/.

A pattern keeps to what Go and JavaScript read alike: no lookaround,
backreferences, flags, (? other than (?:, POSIX classes, \p, \b, \s or
\S (name the spaces: [^ \t\n\r]). A / in it is written \/, and a code
point \u{2028}.

A named type may take arguments, fields that stand before the one it
types. They touch its name, and a scale may be looked up by one:

	price_in(cur) = dec scale iso[cur].digits

	fare  cur:str in iso price:price_in(cur)      at fare/{id:str}

# Keys

	at shop            one record, whose first line is its type alone
	at maker/{code}    one for each code
	at item/{id:str}   one for each id, a field declared here

A key is text with no space, by habit the type's name and a /, with one
hole at most, at its end. The hole names a field: one of the record's
own, or else one it declares, typed by its name ({code} is code:code)
or after a colon. That type is a name alone, a base type's or one given
here to a base type and its rules, as code is.

No two records have one key. What two fields identify together has an
id of its own, made of both as a line's is below: nothing else holds
two fields unique together.

# Parts of a record

A field of a .data file holds a value or a list of values. A thing with
parts is two types of record, each part naming what it belongs to:

	order  placed:date                            at order/{n:int}
	line   order:int in order item:str in item count:int > 0
	                                              at line/{id:str}

and its data:

	order 1001
	  placed  2027-01-31

	line 1001-1
	  order  1001
	  item   lamp-2
	  count  2

# Checks

A check is what must hold of a record, by itself or beside others. Its
name, a word of letters, digits and _, is what a refusal gives. Some,
each of a record that has the fields it reads:

	check Hours: opens < closes
	check Until: until == none or since <= until
	check Priced: price > 0 or stock == 0
	check Once: distinct tags
	check Whole: sum shares == 1
	check OneName: unique name
	check OneWeb: web == none or unique web
	check Local: maker[maker].country == "CY"
	check Cheap: shop[].currency == "EUR" or price + fee < 100

A bare name is always a field of the record. Another record is reached
only by key: T[k] is the record of type T at key k, T[] the one record
of a type whose key has no hole. A lookup that finds nothing is none.

A none compares by == and !=, and by itself is false; <, + or len of
one fails the check. So a field that may be none is asked about first,
as Until does: an or reads no further than a side that holds.

A literal is a number, a quoted string, true, false or none. Numbers
are ints and decs, added, subtracted and compared exactly. A field of
any other type compares with fields of that type, a date with a date;
bools and bins by == and != alone. No day or time is written in a
check, and no f64 compared with a number: their bounds are rules on the
field.

Of a list, len counts, sum adds, distinct holds when no value repeats,
and any and all read truth (none, false, 0, "" and [] are false). The
list is named alone: sum shares, of shares:[share:dec]. Only where its
elements are rows (Stored rows) does a path go on into them, as sum
lines.amount, which leaves out nones. unique f holds when no other
record of the type has the same f; two nones are the same.

A check is made of each record there is. Nothing says that a record must
be there: a program that needs the shop's looks for it itself.

# Records in the schema

A record type's own rows may stand beneath it, a value for each field
in order, the key's among them:

	iso  code:str /[A-Z]{3}/ digits:int >= 0 name:str  at iso/{code} rows
	     - EUR 2 Euro
	     - JPY 0 "Yen"

Other records name them as they name any: cur:str in iso. With the word
rows after the key they are all there are: no .data file holds another,
nor does a store. Without it either may, and a record with a row's key
stands in the row's place. The fields are plain, of base types, and a
str stands bare when it holds no space, quote or #.

# Stored rows

The rest is for records a program stores as ROW rows (row spec), and a
.data file has none of it. The program reads and writes them by name;
the row is positional: its type's name (item 0), then its fields, one
position each.

	entry     = str /[0-9A-HJKMNP-TV-Z]{26}/
	money(c)  = dec > 0 scale iso[c].digits

	paid   on:date cur:str in iso amount:money(cur) place:{x:f64 y:f64}?
	       sharers:[who:str (parts:int >= 1 | fixed:money(cur))] len > 0
	                              at e/{id:entry}                 once
	       check Fixed: sum sharers.fixed <= amount
	lent   on:date cur:str in iso amount:money(cur) to:str
	                              at e/{id:entry} | lent/{id:entry}  once
	edit   (id:entry now:(paid | lent) | none)
	                              at edit/{was:entry}             once
	rate   per_eur:dec > 0        at rate/{cur:str}

{...} is a nested row of fixed positions. [...] is a row of elements:
with one field, each element is that item; with several, a row of them.
len counts a row's items. Rows nest to ROW's four levels, the record
itself the first.

x? is (x | none). A group (a | b) takes one or more positions; decoding
chooses the alternative by its first item, so no alternative starts
with an optional field or a group, and the alternatives differ in their
first item and share no field name. After a space "(" starts a group;
touching a name, its arguments. An argument names a field at an earlier
position, of this row or an enclosing one, nearest first.

A record type's name is a type too, now:paid, one position that holds a
whole paid record. A union (paid | lent) holds one of several types,
told apart by item 0.

A key may be one of several templates. Those of one record type do not
overlap; record types may share one, told apart by item 0. A record is
put again, a later put under its key replacing it, unless once follows
the key: then it is held once, never changed or deleted.

Such a schema only grows: its next version keeps every statement and
row of the deployed one unchanged, spacing aside, and only adds. A new
rule is a new record type. A schema that only .data files are held to
changes as it likes, and they with it.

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

	expr   = or
	or     = and { "or" and }
	and    = not { "and" not }
	not    = "not" not | sum [ rel sum ]
	sum    = unary { ("+" | "-") unary }
	unary  = "-" unary | fn unary | "(" expr ")"
	       | number | string | "none" | "true" | "false" | path | lookup
	fn     = "sum" | "any" | "all" | "len" | "distinct" | "unique"
	path   = name { "." name }
	lookup = name "[" [ expr ] "]" { "." name }
	rel    = "==" | "!=" | "<" | "<=" | ">" | ">="

Each constraint fits its term: a pattern a str's, != any base type's,
the other comparisons any but a bool's or a bin's, len a row's or a
list's, bytes a str's or a bin's, scale a dec's. Its literal is a value
of the term's type, written as in Values, a str quoted; a cell may
leave a str bare.

# The rec CLI

	rec check FILE...   check .rec files as one schema, and .data files
	                    against it, as one set of records; or .row files
	                    (labelled ROW text, a row per record, labelled
	                    by its key), but not both kinds in one run
	rec spec            this reference
	rec help            usage

The records given are judged together, every check and domain run,
lookups reading them and the schema's own. A lookup that finds nothing
finds none, so files whose records name each other are checked in one
run. Errors print as file:line: message, one per line; a record's
checks run once its fields are right. Exit 0 valid, 1 invalid, 2 usage.

# Go and JavaScript

A program imports repani.com/rec and repani.com/row, embeds its schema,
and reads a .data file by it:

	schema, err := rec.Parse(rec.File{Name: "shop.rec", Text: shopRec})
	if err != nil {
		return err
	}
	records, err := schema.Data(rec.File{Name: "shop.data", Text: string(b)})
	if err != nil {
		return err // a line for each fault: shop.data:7: ...
	}
	for _, r := range records { // in the file's order
		f := r.Rec.Fields
		switch r.Rec.Type {
		case "shop":
			if phone, ok := f["phone"].(string); ok { // none is nil
				fmt.Println(phone)
			}
			fmt.Println(time.Duration(f["opens"].(row.TimeOfDay)) * time.Millisecond)
			for _, v := range f["shut"].([]any) {
				fmt.Println(time.Unix(int64(v.(row.Day))*86400, 0).UTC())
			}
		case "item": // r.Key is "item/lamp-2"
			id, price := f["id"].(string), f["price"].(row.Decimal)
			fmt.Println(id, price, price.Mantissa, price.Scale) // lamp-2 24.90 2490 2
		}
	}

Fields has every field by name, the key's among them, each of the Go
type that Values gives; a list is a []any, and a nested row a *Record.
A row.Day counts days from 1970-01-01, a row.TimeOfDay and a
row.Duration milliseconds; the String of each, and of a row.Decimal, is
its text.

For stored rows, Schema.Decode reads a row under its key to a record,
checked against a State (Get by key, Each by type), live adding what
reads records that can change; Schema.Encode lays a record out as its
row and checks nothing; Schema.State makes a State of stored bodies;
Compatible says whether a next version keeps the deployed one. rec.js,
embedded as JS, is the twin, giving Go's answer to every case; Data,
StateOf and Compatible are Go's alone.
*/
package rec
