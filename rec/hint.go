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
		s, _ := unanchored(t.s)
		return "/" + s + "/"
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

// past is the token after the rule that starts at token i.
func (p *parser) past(i int) int {
	switch t := p.t[i]; {
	case t.k == 'p':
		return i + 1
	case t.s == "len" || t.s == "bytes":
		i += 3
	case t.s == "in" && isTok(p.t[i+1], "("):
		if j := p.closing(i, ")"); j > 0 {
			return j + 1
		}
	case t.s == "in":
		for i++; (p.t[i].k == 'n' || p.t[i].k == 'l' || p.t[i].k == 's') && !isTok(p.t[i+1], ":"); i++ {
		}
	default:
		i += 2
	}
	return min(i, len(p.t)-1)
}

// closing is the first token s from token i on, or 0.
func (p *parser) closing(i int, s string) int {
	for ; i < len(p.t); i++ {
		if isTok(p.t[i], s) {
			return i
		}
	}
	return 0
}

// whole is the list being read as it should be written: its item, then
// what follows the brackets from token i on, a bare >= 1 being its length.
func (p *parser) whole(item string, i int) string {
	s := "[" + item + "]"
	if n := strings.LastIndexByte(p.at, '.'); n >= 0 {
		s = p.at[n+1:] + ":" + s
	}
	for ; i+1 < len(p.t); i += 2 {
		if isTok(p.t[i], "len") {
			i++
		}
		if t := p.t[i]; t.k != 'o' || cmpOK[t.s] == nil || p.t[i+1].k != 'l' {
			break
		}
		s += " len " + p.text(i, i+2)
	}
	if isTok(p.t[i], "?") {
		s += "?"
	}
	return s
}

// fieldText is the type and rules of this record's field n, or "".
func (p *parser) fieldText(n string) string {
	for i := 0; i+2 < len(p.t); i++ {
		if p.t[i].k != 'n' || p.t[i].s != n || !isTok(p.t[i+1], ":") || p.t[i+2].k != 'n' {
			continue
		}
		j := i + 3
		for p.t[j].k != 0 && !(p.t[j].k == 'n' && (isTok(p.t[j+1], ":") || p.t[j+1].k == 'k')) && !isTok(p.t[j], "]") && !isTok(p.t[j], "}") && !isTok(p.t[j], ":") {
			j++
		}
		if s := strings.TrimSuffix(p.text(i+2, j), "?"); s != n {
			return s
		}
	}
	return ""
}

// item is a name for one item of the list being read, tags:[tag:str].
func (p *parser) item() string { return itemOf(p.at[strings.LastIndexByte(p.at, '.')+1:]) }

func itemOf(n string) string {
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
			as, _ := unanchored(w)
			return "the pattern /" + w + " has no closing / and runs on into what follows: write /" + as + "/"
		}
	}
	return ""
}

var (
	counted = regexp.MustCompile(`(^|[^\\])[*+?}]$`)
	ended   = regexp.MustCompile(`(^|[^\\])(\\\\)*\$$`) // by a $ that no \ makes a dollar
)

// anchors is what a pattern says of its start and its end, "" if nothing.
func anchors(s string) string {
	switch from, to := strings.HasPrefix(s, "^"), ended.MatchString(s); {
	case from && to:
		return "starts with ^ and ends with $"
	case from:
		return "starts with ^"
	case to:
		return "ends with $"
	}
	return ""
}

// unanchored is a pattern without its ^ and $, as it is to be written: an
// end that had neither is open, .*, unless the pattern ends in a count, which
// may mean the whole: loose is then the open one.
func unanchored(s string) (pat, loose string) {
	from, to := strings.HasPrefix(s, "^"), ended.MatchString(s)
	if !from && !to {
		return s, ""
	}
	if s = strings.TrimLeft(s, "^"); to {
		s = s[:len(s)-1]
	}
	group := s
	if strings.Contains(s, "|") {
		group = "(?:" + s + ")"
	}
	switch {
	case from && to && s == "":
		return ".{0}", ""
	case from && to:
		return s, ""
	case s == "":
		return ".*", ""
	case from && (strings.HasSuffix(s, ".*") || strings.HasSuffix(s, ".+")), to && (strings.HasPrefix(s, ".*") || strings.HasPrefix(s, ".+")):
		return s, ""
	case from:
		loose = group + ".*"
	default:
		loose = ".*" + group
	}
	if counted.MatchString(s) && group == s {
		return s, loose
	}
	return loose, ""
}

// wholeHint is for a pattern that starts with ^ or ends with $: the pattern
// to write.
func wholeHint(s string) string {
	if swallows.MatchString(s) { // it may have run on past its end
		return "leave out " + strings.NewReplacer("starts with", "the", "ends with", "the").Replace(anchors(s))
	}
	pat, loose := unanchored(s)
	if loose != "" {
		more := "follow"
		if s[0] != '^' {
			more = "come before"
		}
		return "write /" + pat + "/, or /" + loose + "/ where more may " + more
	}
	return "write /" + pat + "/"
}

var inBracket = regexp.MustCompile(`^([^\s[]*[^\s[\\])\](\s|$)`)

// bracketed is a pattern that holds the ] of the list it is in, its closing
// / being put after it or left out: the pattern alone.
func bracketed(t tok) (string, bool) {
	if m := inBracket.FindStringSubmatch(t.s); m != nil && t.k == 'p' {
		s, _ := unanchored(m[1])
		return s, true
	}
	return "", false
}

var rowLike = regexp.MustCompile(`^-[ a-z0-9"]`)

// headHint is for a statement that starts with no name.
func (p *parser) headHint() string {
	t := p.peek()
	switch {
	case strings.HasPrefix(p.src, "```"):
		return "a .rec file holds its statements alone: leave out the ``` lines"
	case t.k == 'p' && t.s == "" || t.k == 'o' && t.s == "#":
		return "a comment starts with # and a space"
	case rowLike.MatchString(p.src):
		return "records go in a .data file; a row here is indented, under its record"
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
	case t.k == 's' && patterned.MatchString(t.s) && p.i > 1 && p.t[p.i-1].s == "str":
		return p.patternHint(t.s[1 : len(t.s)-1])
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
	case t.s == ":" && p.i > 2 && isTok(p.t[p.i-2], ":") && p.ahead(1).k == 'n':
		s := p.t[p.i-3].s + ":" + p.ahead(1).s
		if isTok(p.ahead(2), "?") {
			s += "?"
		}
		return "a field has one type: write " + s
	case t.s == ")" || t.s == "]" || t.s == "}":
		return "this " + t.s + " closes nothing"
	}
	return "a field is its name, a colon and its type, as note:str"
}

// patterned is a string that means a pattern, not a value.
var patterned = regexp.MustCompile(`^"(/.*|.*[*+^$\[\\].*|[^A-Za-z0-9 ])"$`)

// patternHint is for a pattern in quotes after a type.
func (p *parser) patternHint(s string) string {
	if len(s) > 2 && s[0] == '/' && s[len(s)-1] == '/' {
		s = s[1 : len(s)-1]
	}
	why := "a pattern stands between slashes, not quotes: write "
	if len(s) == 1 {
		why = "a value stands only in a rule; for a str that starts with it write "
		s = `\` + s + ".*"
	} else {
		s = strings.ReplaceAll(strings.ReplaceAll(s, `\/`, "/"), "/", `\/`)
	}
	s, _ = unanchored(s)
	s = "str /" + s + "/"
	switch over := p.t[p.i-2]; {
	case isTok(over, "["):
		i := p.closing(p.i, "]")
		if i == 0 {
			i = p.i
		}
		return why + p.whole(p.item()+":"+s, i+1)
	case isTok(over, ":") && p.i > 2:
		s = p.t[p.i-3].s + ":" + s
	}
	return why + s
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
	if s := p.fieldText(w); s != "" {
		if n := strings.LastIndexByte(p.at, '.'); n >= 0 {
			s = p.at[n+1:] + ":" + s
		}
		if isTok(p.ahead(1), "?") {
			s += "?"
		}
		return w + " is a field's name, not a type: write " + s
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
	if p.ruleAhead() && isTok(p.t[p.i-2], "[") {
		p.at = over
		r, i := p.rule(), p.past(p.i)
		if s, ok := bracketed(p.peek()); ok {
			r = "/" + s + "/"
		} else if end := p.closing(i, "]"); end > 0 {
			if end > i {
				r += " " + p.text(i, end)
			}
			i = end + 1
		}
		if typed {
			p.i--
			p.fail("a list's item has a name too", "write "+p.whole(p.item()+":"+t.s+" "+r, i))
		}
		p.fail("want a field", "a rule follows a field's name and type: write "+p.whole(t.s+":str "+r, i))
	}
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
	at := p.at
	p.at = over
	n, typ, more := t.s, "str", ", or another type"
	why := t.s + " alone is short for " + t.s + ":" + t.s + ": write "
	if s := p.fieldText(t.s); s != "" {
		typ, more = s, ""
		if p.list {
			why, more = t.s+" is a field's name, not a type: write ", " and leave out the field "+t.s
		}
	} else if o := otherNames[t.s]; o != "" {
		typ = o
		if p.list {
			n = p.item()
		}
	}
	n += ":" + typ
	if isTok(p.t[p.i-2], "[") && p.is("]") {
		n = p.whole(n, p.i+1)
	}
	p.at = at
	p.note(t.i, "no type "+t.s, why+n+more)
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

var digits = regexp.MustCompile(`^\d+$`)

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
	typ := in[strings.LastIndexByte(in, ':')+1:]
	if n == 0 {
		in = p.item() + ":" + in
		if !bases[typ] && p.known[typ] == "" {
			if in = typ + ":str"; p.fieldText(typ) != "" {
				in = typ + ":" + p.fieldText(typ)
			}
		}
	}
	if typ, _, _ = strings.Cut(typ, " "); typ != "int" && typ != "dec" && typ != "f64" && p.peek().k == 'o' && p.ahead(1).k == 'l' && digits.MatchString(p.ahead(1).s) {
		return "a list's length is len: write " + p.whole(in, p.i)
	}
	return "it goes inside the brackets: write " + p.whole(in+" "+p.rule(), p.past(p.i))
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
