package rec

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"repani.com/row"
)

// What to write instead: the second half of an error's message. Whoever
// wrote the file, most often an agent, corrects it from the message alone,
// so a hint gives the corrected text itself where the file shows what was
// meant, and the form wanted where it does not.

// form is how a value of each base type is written.
var form = map[string]string{
	"int":  "an int is written 12",
	"dec":  "a dec is written 12.50",
	"f64":  "an f64 is written 12.5",
	"bool": "a bool is true or false",
	"date": "a date is written 2027-01-31",
	"utc":  "a utc is written 2027-01-31T06:30:00Z",
	"time": "a time is written 06:30",
	"dur":  "a dur is written 1h30m",
	"bin":  "a bin is written 0x0aff",
}

const types = "str int dec f64 bool date utc time dur bin"

// otherNames is what the types are called elsewhere.
var otherNames = map[string]string{
	"string": "str", "text": "str", "varchar": "str", "char": "str", "url": "str", "uri": "str", "email": "str", "uuid": "str",
	"integer": "int", "number": "int", "long": "int", "i64": "int", "int64": "int", "uint": "int",
	"boolean": "bool", "decimal": "dec", "numeric": "dec", "money": "dec", "currency": "dec",
	"float": "f64", "double": "f64", "real": "f64", "float64": "f64",
	"datetime": "utc", "timestamp": "utc", "instant": "utc", "day": "date", "duration": "dur", "interval": "dur",
	"bytes": "bin", "binary": "bin", "blob": "bin",
}

// misread is why s is no value of a base type, err being ROW's answer.
func misread(base, s string, err error) string {
	var e *row.Error
	if !errors.As(err, &e) {
		return err.Error()
	}
	if e.Code == "T004" && form[base] != "" {
		return s + " is not " + article(base) + "; " + form[base]
	}
	return e.Msg
}

// near is the one of names that w seems to mean, or "".
func near(w string, names []string) string {
	best, least := "", 0
	a := []rune(strings.ToLower(w))
	for _, n := range names {
		b := []rune(strings.ToLower(n))
		if string(a) == string(b) {
			return n
		}
		most := len(a) / 3
		if len(a) == 3 || len(a) > 3 && most == 0 {
			most = 1
		}
		if d := distance(a, b); d <= most && (best == "" || d < least) {
			best, least = n, d
		}
	}
	return best
}

// distance is how many letters part a from b.
func distance(a, b []rune) int {
	was := make([]int, len(b)+1)
	for j := range was {
		was[j] = j
	}
	for i := range a {
		now := []int{i + 1}
		for j := range b {
			d := was[j]
			if a[i] != b[j] {
				d++
			}
			now = append(now, min(d, was[j+1]+1, now[j]+1))
		}
		was = now
	}
	return was[len(b)]
}

var (
	notName = regexp.MustCompile(`[^A-Za-z0-9]+`)
	camel   = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// misnamed is the hint for a word that is no name: how to spell it.
func misnamed(w string) string {
	w = strings.TrimRight(w, ",;.")
	n := strings.Trim(strings.ToLower(notName.ReplaceAllString(camel.ReplaceAllString(w, "${1}_$2"), "_")), "_")
	if n == "" || n[0] < 'a' || n[0] > 'z' {
		return "a name is lowercase letters, digits and _, a letter first"
	}
	return "a name is lowercase letters, digits and _: write " + n + ", not " + w
}

var wordEnd = regexp.MustCompile(`[ \t\n\r:?()\[\]{}|="]`)

// wordAt is the source's word from i, up to a space or punctuation.
func (p *parser) wordAt(i int) string {
	w := p.src[i:]
	if at := wordEnd.FindStringIndex(w); at != nil {
		w = w[:at[0]]
	}
	return w
}

// text is the source from token i to before token j, spacing aside.
func (p *parser) text(i, j int) string {
	if j <= i {
		return ""
	}
	return strings.Join(strings.Fields(p.src[p.t[i].i:p.t[j-1].end]), " ")
}

// ruleAhead: the next token starts a rule, not a field of that name.
func (p *parser) ruleAhead() bool {
	t, n := p.peek(), p.ahead(1)
	switch {
	case t.k == 'p':
		return t.s != ""
	case t.k == 'o':
		return cmpOK[t.s] != nil && t.s != "=="
	case t.k != 'n' || p.known[t.s] != "" || n.s == ":" && n.k == 'o':
		return false
	}
	return t.s == "in" || (t.s == "len" || t.s == "bytes") && n.k == 'o' && cmpOK[n.s] != nil || t.s == "scale" && (n.k == 'l' || n.k == 'n')
}

// rule is the text of the rule that starts at the next token.
func (p *parser) rule() string {
	t := p.peek()
	n := 2
	switch {
	case t.k == 'p':
		n = 1
	case t.s == "len" || t.s == "bytes":
		n = 3
	case t.s == "in" && p.ahead(1).k != 'n':
		return "in " + p.choice(p.i+1)
	case t.s == "in" && p.known[p.ahead(1).s] == "":
		return "in " + p.choice(p.i+1)
	}
	return p.text(p.i, min(p.i+n, len(p.t)-1))
}

// choice is the values from token i on, as in takes them: in parentheses,
// parted by spaces, a word quoted.
func (p *parser) choice(i int) string {
	var vs []string
	deep := 0
read:
	for ; i < len(p.t); i++ {
		switch t := p.t[i]; t.k {
		case 0, 'k', 'p':
			break read
		case 'n':
			if p.t[i+1].s == ":" || t.s == "at" && p.t[i+1].k == 'k' {
				break read
			}
			if t.s == "true" || t.s == "false" {
				vs = append(vs, t.s)
			} else {
				vs = append(vs, quote(t.s))
			}
		case 'l':
			if t.s[0] >= 'A' && t.s[0] <= 'Z' {
				vs = append(vs, quote(t.s))
			} else {
				vs = append(vs, t.s)
			}
		case 's':
			vs = append(vs, t.s)
		case 'o':
			switch t.s {
			case "(", "[", "{":
				deep++
			case ")", "]", "}":
				if deep--; deep <= 0 {
					break read
				}
			case "|", ",", "'", ";", "“", "”", "‘", "’":
			default:
				break read
			}
		}
	}
	if len(vs) == 0 {
		return `("a" "b")`
	}
	return "(" + strings.Join(vs, " ") + ")"
}

// item is a name for one item of the list being read, tags:[tag:str].
func (p *parser) item() string {
	n := p.at[strings.LastIndexByte(p.at, '.')+1:]
	switch {
	case strings.HasSuffix(n, "ies") && len(n) > 4:
		return n[:len(n)-3] + "y"
	case strings.HasSuffix(n, "s") && !strings.HasSuffix(n, "ss") && len(n) > 2:
		return n[:len(n)-1]
	}
	return "x"
}

// keyLike is a key as this record might have it.
func (p *parser) keyLike() string {
	n := headName.FindString(p.src)
	for i, t := range p.t[1:] {
		if t.k == 'n' && p.t[i+2].s == ":" {
			return "at " + n + "/{" + t.s + "}"
		}
	}
	return "at " + n + "/{id}, id being a field"
}

var swallows = regexp.MustCompile(` ([a-z][a-z0-9_]*:|at )`)

// swallowed is the hint when a pattern before the failure holds what looks
// like the fields after it: its closing / was left out.
func (p *parser) swallowed() string {
	for _, t := range p.t[:p.i] {
		if t.k == 'p' && swallows.MatchString(t.s) {
			w := strings.Fields(t.s)[0]
			return "the pattern /" + w + " has no closing / and runs on into what follows: write /" + w + "/"
		}
	}
	return ""
}

// headHint is for a statement that starts with no name.
func (p *parser) headHint() string {
	t := p.peek()
	switch {
	case strings.HasPrefix(p.src, "```"):
		return "a .rec file holds its statements alone: leave out the ``` lines"
	case t.k == 'p' && t.s == "" || t.k == 'o' && t.s == "#":
		return "a comment starts with # and a space"
	case t.k == 'o' && t.s == "-":
		return "a row is indented, under its record"
	case p.hasEquals() || strings.Contains(" "+strings.Join(strings.Fields(p.src), " "), " at "):
		return misnamed(p.wordAt(t.i))
	}
	return "a .rec file holds its statements alone; a comment starts with # and a space"
}

// strayHint is for what stands where a field should.
func (p *parser) strayHint() string {
	t := p.peek()
	if p.ruleAhead() {
		if prev := p.t[p.i-1]; isTok(prev, "?") && p.last > 0 {
			return "the ? goes after the rule: write " + p.text(p.last, p.i-1) + " " + p.rule() + "?"
		}
		return "a rule follows a field's name and type, as " + p.item() + ":str " + p.rule()
	}
	switch {
	case t.k == 's':
		return `a value stands only in a rule, as in ("a" "b")`
	case t.k == 'p':
		return "a comment starts with # and a space"
	case t.k == 'l' && t.s[0] >= 'A' && t.s[0] <= 'Z':
		return misnamed(p.wordAt(t.i))
	case t.k == 'l' && strings.Contains(t.s, ".."):
		a, b, _ := strings.Cut(t.s, "..")
		return "a range is two rules: write >= " + a + " <= " + strings.TrimLeft(b, ".")
	case t.k == 'l':
		return "a value stands only in a rule, as >= " + t.s + " or in (" + t.s + ")"
	case t.s == ",":
		return "a space parts fields, not a comma"
	case t.s == "?":
		return "the ? touches an optional field's type and rules, as note:str?"
	case t.s == "==" || t.s == "=":
		return "a fixed value is the one in a list: write " + "in " + p.choice(p.i+1)
	case t.s == "|" && isTok(p.ahead(1), "none"):
		return "an optional field ends in ?: write " + p.text(p.last, p.i) + "?"
	case t.s == "|":
		return `a choice of values is a rule, as str in ("a" "b")`
	case t.s == "[":
		return "a list is written [x:str], after a field's name, as tags:[tag:str]"
	case t.s == "'" || t.s == "“" || t.s == "‘":
		return `a str is in double quotes, as "a"`
	case t.s == "`":
		return "a .rec file holds its statements alone: leave out the ``` lines"
	case t.s == "#":
		return "a comment starts with # and a space"
	case t.s == ")" || t.s == "]" || t.s == "}":
		return "this " + t.s + " closes nothing"
	}
	return "a field is its name, a colon and its type, as note:str"
}

// typeHint is for what stands where a type should.
func (p *parser) typeHint() string {
	t := p.peek()
	switch w := strings.ToLower(p.wordAt(t.i)); {
	case t.k == 'l' && (bases[w] || p.known[w] != ""):
		return "write " + w
	case t.k == 'l' && otherNames[w] != "":
		return "write " + otherNames[w]
	case t.k == 's' || t.k == 'l':
		return "a choice of values is a rule on a type: write str in " + p.choice(p.i)
	}
	return "the types are " + types
}

// notTypes is what words used as types elsewhere are written as here.
func (p *parser) notTypes(w string) string {
	switch w {
	case "enum", "choice", "oneof", "literal":
		return "a choice of values is a rule on a type: write str in " + p.choice(p.i+1)
	case "list", "array", "set", "strings":
		return "a list is written [" + p.item() + ":str]"
	case "optional", "nullable", "maybe":
		return "an optional field ends in ?, as str?"
	}
	return ""
}

// untyped tells of a type's name, the next token, that names no type: it
// fails when what follows cannot be read either.
func (p *parser) untyped(t tok) {
	if bases[t.s] || p.known[t.s] != "" {
		return
	}
	if h := p.notTypes(t.s); h != "" {
		p.fail("no type "+t.s, h)
	}
	p.note(t.i, "no type "+t.s, p.noTypeHint(t.s))
}

func (p *parser) noTypeHint(w string) string {
	if o := otherNames[w]; o != "" {
		return "write " + o
	}
	if n := near(w, p.names()); n != "" {
		return "did you mean " + n + "?"
	}
	return "declare it, as " + w + " = str, or use one of " + types
}

// names is every statement's name and the base types.
func (p *parser) names() []string {
	ns := strings.Fields(types)
	return append(ns, slices.Sorted(maps.Keys(p.known))...)
}

// bare tells of a field of a name alone, name being short for name:name,
// that says no type, or to which a rule is put. over is what holds it.
func (p *parser) bare(over string, t tok) {
	typed := bases[t.s] || p.known[t.s] != ""
	if p.ruleAhead() {
		typ := "str"
		if typed {
			typ = t.s
		}
		p.at = over
		n := t.s
		if typed {
			n = p.item()
		}
		hint := "a rule follows a field's name and type: write " + n + ":" + typ + " " + p.rule()
		p.fail("want a field", hint)
	}
	if typed {
		return
	}
	prev := "k:str"
	if before := p.before(t); before != "" {
		prev = before
	}
	v := p.peek()
	val := "1"
	if v.k == 'l' {
		val = v.s
	}
	hint := ""
	switch t.s {
	case "default":
		hint = "there are no default values, every field being stated: leave it out"
	case "min", "minimum":
		hint = "a bound is a rule: write " + prev + " >= " + val
	case "max", "maximum":
		hint = "a bound is a rule: write " + prev + " <= " + val
	case "unique", "required", "primary", "key":
		n, _, _ := strings.Cut(prev, ":")
		hint = map[string]string{"unique": "write it as an indented line under the record: check Unique: unique " + n,
			"required": "every field is required unless it ends in ?: leave it out"}[t.s]
		if hint == "" {
			hint = "the key stands after at, as at x/{" + n + "}"
		}
	case "optional", "nullable":
		hint = "an optional field ends in ?: write " + prev + "?"
	}
	if hint != "" && (v.k != 'n' || v.s == "at" || p.ahead(1).s == ":" || t.s != "key") {
		p.at = over
		p.i--
		p.fail("want a field", hint)
	}
	n := t.s
	typ := "str"
	if o := otherNames[t.s]; o != "" {
		typ = o
		if p.list {
			at := p.at
			p.at = over
			n = p.item()
			p.at = at
		}
	}
	p.note(t.i, "no type "+t.s, t.s+" alone is short for "+t.s+":"+t.s+": write "+n+":"+typ+", or another type")
}

// apart is a type and its arguments, x:money (cur), a space between them
// where the next token, (, should touch: what stands in the parentheses is
// fields of this record and no type.
func (p *parser) apart() string {
	if p.i < 2 || p.t[p.i-1].k != 'n' || p.t[p.i-2].s != ":" || bases[p.t[p.i-1].s] {
		return ""
	}
	var args []string
	for i := p.i + 1; ; i++ {
		t := p.t[i]
		switch {
		case t.k == 'n' && !bases[t.s] && p.known[t.s] == "":
			args = append(args, t.s)
		case isTok(t, ")") && len(args) > 0:
			return p.t[p.i-1].s + "(" + strings.Join(args, " ") + ")"
		case !isTok(t, ","):
			return ""
		}
	}
}

// before is the text of the field before token t, or "".
func (p *parser) before(t tok) string {
	for i := p.i - 2; i > 0; i-- {
		if p.t[i].k == 'o' && p.t[i].s == ":" && p.t[i-1].k == 'n' {
			for j := i; j < len(p.t); j++ {
				if p.t[j].i == t.i {
					return p.text(i-1, j)
				}
			}
		}
	}
	return ""
}

// insideHint is for a rule after a list, the list starting at token i.
func (p *parser) insideHint(i int) string {
	in := p.text(i+1, p.i-1)
	n := 0
	for _, t := range p.t[i+1 : p.i-1] {
		if t.k == 'o' && t.s == ":" {
			n++
		}
	}
	if n > 1 {
		return "it goes inside the brackets, after the item it is on"
	}
	if n == 0 {
		in = p.item() + ":" + in
	}
	return "it goes inside the brackets: write [" + in + " " + p.rule() + "]"
}

// litHint is for what stands where a comparison's value should.
func (p *parser) litHint(op string) string {
	t := p.peek()
	f := p.at[strings.LastIndexByte(p.at, '.')+1:]
	if t.k != 'n' || t.s == "at" {
		return "a rule compares with a value, as " + op + " 1"
	}
	for i, x := range p.t {
		if x.k == 'n' && x.s == t.s && p.t[i+1].s == ":" {
			return "a rule compares with a value, and a check with a field: on an indented line under the record write check C: " + f + " " + op + " " + t.s
		}
	}
	return "a rule compares with a value written out: a str as " + quote(t.s) + ", a date as 2027-01-31"
}

// domainHint is for in and a word that names no record type, from token i.
func (p *parser) domainHint(w string, i int) string {
	if p.i == i+1 || p.t[i].s != "(" && p.i == i+3 && p.t[i+1].s == "." {
		if n := near(w, slices.Sorted(maps.Keys(p.known))); n != "" {
			return "did you mean " + n + "?"
		}
	}
	return "a value to choose is quoted: write in " + p.choice(i)
}
