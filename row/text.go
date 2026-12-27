package row

import (
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Labeled is one row of a labelled text (ROW.t 6.2). Line is the line
// of the row's own line ("label": row) in the text ParseLabeled read,
// counted from 1, so a program that judges the row further can say
// where it stands; FormatLabeled does not read it.
type Labeled struct {
	Label string
	Row   Row
	Line  int
}

// Format returns the canonical text of r (ROW.t section 6), checking
// every value: one line per item, each ended by a newline; the empty
// row is the empty text.
func Format(r Row) (string, error) {
	b, err := appendItems(nil, "", r)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FormatLabeled returns the canonical text of rows, in their order.
func FormatLabeled(rows []Labeled) (string, error) {
	var b []byte
	seen := map[string]bool{}
	for _, l := range rows {
		if !utf8.ValidString(l.Label) {
			return "", fail("V008", "a label that is no UTF-8 string")
		}
		if seen[l.Label] {
			return "", fail("T005", "label %q twice", l.Label)
		}
		seen[l.Label] = true
		label := string(appendQuoted(nil, l.Label))
		b = append(append(b, label...), ": row\n"...)
		var err *Error
		if b, err = appendItems(b, label+" ", l.Row); err != nil {
			return "", err
		}
	}
	return string(b), nil
}

// appendItems writes a row's items, each a line that begins with label.
func appendItems(b []byte, label string, r Row) ([]byte, *Error) {
	err := walk(r, make([]int, 0, maxDepth), func(path []int, v any) {
		b = appendPath(append(b, label...), path)
		b = append(append(b, ": "...), TypeName(v)...)
		switch v.(type) {
		case nil, Row:
		default:
			b = appendValue(append(b, " = "...), v)
		}
		b = append(b, '\n')
	})
	return b, err
}

// appendValue writes a normalised value's canonical spelling (ROW.t 6.5).
func appendValue(b []byte, v any) []byte {
	switch x := v.(type) {
	case bool:
		return strconv.AppendBool(b, x)
	case int64:
		return appendGrouped(b, strconv.FormatInt(x, 10))
	case Decimal:
		return appendDecimal(b, x)
	case float64:
		return appendFloat(b, x)
	case Day:
		return time.Unix(int64(x)*86400, 0).UTC().AppendFormat(b, "2006-01-02")
	case time.Time:
		return x.UTC().AppendFormat(b, "2006-01-02T15:04:05.000Z")
	case TimeOfDay:
		return time.UnixMilli(int64(x)).UTC().AppendFormat(b, "15:04:05.000")
	case Duration:
		return appendDuration(b, int64(x))
	case string:
		return appendQuoted(b, x)
	case []byte:
		return hex.AppendEncode(append(b, "0x"...), x)
	}
	return b
}

// appendGrouped writes s, an optional minus, digits, and perhaps a point
// and more, with an underscore between every three digits of its whole
// part when that has five or more: 12345 is 12_345, 1234 stays.
func appendGrouped(b []byte, s string) []byte {
	if s[0] == '-' {
		b, s = append(b, '-'), s[1:]
	}
	whole := strings.IndexByte(s, '.')
	if whole < 0 {
		whole = len(s)
	}
	for i := range whole {
		if whole >= 5 && i > 0 && (whole-i)%3 == 0 {
			b = append(b, '_')
		}
		b = append(b, s[i])
	}
	return append(b, s[whole:]...)
}

func appendDecimal(b []byte, d Decimal) []byte {
	s := strconv.FormatInt(d.Mantissa, 10)
	if d.Scale == 0 {
		return appendGrouped(b, s)
	}
	sign := ""
	if d.Mantissa < 0 {
		sign, s = "-", s[1:]
	}
	if n := d.Scale + 1 - len(s); n > 0 {
		s = strings.Repeat("0", n) + s
	}
	point := len(s) - d.Scale
	return appendGrouped(b, sign+s[:point]+"."+s[point:])
}

// appendFloat writes the shortest digits that read back as f: plain
// when 1e-6 <= |f| < 1e21 or f is 0, else with an exponent, its plus
// sign and leading zero dropped (ROW.t 6.5).
func appendFloat(b []byte, f float64) []byte {
	if a := math.Abs(f); f == 0 || a >= 1e-6 && a < 1e21 {
		return appendGrouped(b, strconv.FormatFloat(f, 'f', -1, 64))
	}
	mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	b = append(append(b, mantissa...), 'e')
	if exp[0] == '-' {
		b = append(b, '-')
	}
	return append(b, strings.TrimLeft(exp, "+-0")...)
}

func appendDuration(b []byte, ms int64) []byte {
	if ms < 0 {
		b, ms = append(b, '-'), -ms
	}
	if h := ms / 3600000; h > 0 {
		b = append(strconv.AppendInt(b, h, 10), 'h')
	}
	if m := ms / 60000 % 60; m > 0 {
		b = append(strconv.AppendInt(b, m, 10), 'm')
	}
	if s := ms % 60000; s > 0 || ms == 0 {
		// five digits at most, so the shortest that read back are exact
		b = append(strconv.AppendFloat(b, float64(s)/1000, 'f', -1, 64), 's')
	}
	return b
}

// The one-letter escapes and what each stands for. Output writes all but
// the last, the slash, as itself.
const (
	escapes = `"\bfnrt/`
	escaped = "\"\\\b\f\n\r\t/"
)

// plain is the length of the run at the start of s that stands in quotes
// as itself: up to a quote, a backslash or a character below U+0020.
func plain(s string) int {
	for i := range len(s) {
		if c := s[i]; c < 0x20 || c == '"' || c == '\\' {
			return i
		}
	}
	return len(s)
}

// appendQuoted writes s as a canonical string.
func appendQuoted(b []byte, s string) []byte {
	b = append(b, '"')
	for {
		n := plain(s)
		b = append(b, s[:n]...)
		if n == len(s) {
			return append(b, '"')
		}
		if k := strings.IndexByte(escaped, s[n]); k >= 0 {
			b = append(b, '\\', escapes[k])
		} else {
			b = hex.AppendEncode(append(b, `\u00`...), []byte{s[n]})
		}
		s = s[n+1:]
	}
}

// Parse returns the row of an unlabelled text, its lines in any order
// and its values in any spelling their types read (ROW.t 6.3).
func Parse(text string) (Row, error) {
	rows, err := read(text, false)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return Row{}, nil
	}
	return rows[0].Row, nil
}

// ParseLabeled returns the rows of a labelled text, in the order their
// labels first appear, each with the line of its own line.
func ParseLabeled(text string) ([]Labeled, error) {
	rows, err := read(text, true)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// line is one line of a text: its number, the row it is of -- its label,
// and its place among the rows in the order their labels first appear --
// and its item. A line of type row holds an empty Row, filled from the
// lines of its items.
type line struct {
	num   int
	label string
	row   int
	path  []int
	value any
}

// read returns the rows of a text, whose lines all begin with a label or
// none does. Sorted by row and path, as a canonical text already is, a
// row's items follow its line, so one pass over the lines builds the
// rows.
func read(text string, labeled bool) ([]Labeled, *Error) {
	lines := make([]line, 0, len(text)/32) // about what a line takes
	rows := map[string]int{}
	num := 0
	for s := range strings.SplitSeq(text, "\n") {
		num++
		if s = trim(strings.TrimSuffix(s, "\r")); s == "" {
			continue
		}
		l, err := parseLine(s, labeled)
		if err != nil {
			err.Path, err.Line = l.path, num
			return nil, err
		}
		n, ok := rows[l.label]
		if !ok {
			n = len(rows)
			rows[l.label] = n
		}
		l.num, l.row = num, n
		lines = append(lines, l)
	}
	slices.SortStableFunc(lines, func(a, b line) int {
		if a.row != b.row {
			return a.row - b.row
		}
		return slices.Compare(a.path, b.path)
	})
	out := make([]Labeled, 0, len(rows))
	b := builder{lines: lines}
	for b.i < len(lines) {
		l := lines[b.i]
		if labeled {
			if l.path != nil {
				return nil, l.fail("T006", nil, "row %q has no line of its own", l.label)
			}
			b.i++
		}
		r, err := b.items(l.row, nil)
		if err != nil {
			return nil, err
		}
		if b.i < len(lines) && lines[b.i].row == l.row { // its own line again: any other is an item's
			return nil, lines[b.i].fail("T005", nil, "position given twice (also line %d)", l.num)
		}
		out = append(out, Labeled{Label: strings.Clone(l.label), Row: r, Line: l.num})
	}
	return out, nil
}

func (l line) fail(code string, path []int, format string, a ...any) *Error {
	err := fail(code, format, a...)
	err.Path, err.Line = path, l.num
	return err
}

// builder builds rows from sorted lines, of which i is the next.
type builder struct {
	lines []line
	i     int
}

// items reads the items of the row at path (ROW.t 6.1): the lines whose
// paths go on from it.
func (b *builder) items(row int, path []int) (Row, *Error) {
	r := Row{}
	k := len(path)
	for b.i < len(b.lines) {
		l := &b.lines[b.i]
		if l.row != row || len(l.path) <= k || !slices.Equal(l.path[:k], path) {
			break
		}
		switch {
		case len(l.path) > k+1:
			return nil, l.fail("T006", l.path, "its row %s has no line of type row", pathString(l.path[:len(l.path)-1]))
		case l.path[k] < len(r):
			return nil, l.fail("T005", l.path, "position given twice (also line %d)", b.lines[b.i-1].num)
		case l.path[k] > len(r):
			// at the line after the gap: a top-level row has no line of its own
			missing := append(slices.Clone(path), len(r))
			return nil, l.fail("T005", missing, "position %s missing", pathString(missing))
		}
		b.i++
		v := l.value
		if _, ok := v.(Row); ok {
			sub, err := b.items(row, l.path)
			if err != nil {
				return nil, err
			}
			v = sub
		}
		r = append(r, v)
	}
	return r, nil
}

func trim(s string) string { return strings.Trim(s, " \t") }

// parseLine reads one line, trimmed and not empty. With an error comes
// the path, if the line got so far.
func parseLine(s string, labeled bool) (line, *Error) {
	var l line
	if !utf8.ValidString(s) {
		return l, fail("V008", "the line is not valid UTF-8")
	}
	if !labeled && s[0] == '"' {
		return l, fail("T007", "a labelled line in an unlabelled text (ParseLabeled reads labelled ones)")
	}
	if labeled {
		if s[0] != '"' {
			return l, fail("T007", "an unlabelled line in a labelled text")
		}
		label, rest, msg := unquote(s)
		if msg != "" {
			return l, fail("T001", "a broken label: %s", msg)
		}
		if !utf8.ValidString(label) {
			return l, fail("V008", "a label not valid UTF-8")
		}
		l.label, s = label, rest
	}
	path, item, ok := strings.Cut(s, ":")
	if !ok {
		return l, fail("T001", "no colon")
	}
	if path = trim(path); path != "" || !labeled { // a labelled row's own line has none
		if l.path, ok = parsePath(path); !ok {
			return l, fail("T002", "%q is no path: one to four positions, digits with no leading zero, a dot between", path)
		}
	}
	item = trim(item)
	end := strings.IndexAny(item, " \t=")
	if end < 0 {
		end = len(item)
	}
	name, rest := item[:end], trim(item[end:])
	text, hasValue := strings.CutPrefix(rest, "=")
	_, known := readers[name]
	switch {
	case name == "":
		return l, fail("T001", "no type name")
	case !known:
		return l, fail("T003", "unknown type name %q", name)
	case rest != "" && !hasValue:
		return l, fail("T001", "stray text after the type")
	case l.path == nil && name != "row":
		return l, fail("T002", "a line without a path is its row's own, of type row")
	case name == "none" && !hasValue:
		return l, nil
	case name == "row" && !hasValue:
		if len(l.path) == maxDepth {
			return l, fail("R005", "rows nested deeper than four levels")
		}
		l.value = Row{}
		return l, nil
	}
	var err *Error
	l.value, err = parseValue(name, trim(text))
	return l, err
}

// parsePath reads a path (ROW.t 6.1).
func parsePath(s string) ([]int, bool) {
	path := make([]int, 0, maxDepth)
	for p := range strings.SplitSeq(s, ".") {
		n, err := strconv.ParseUint(p, 10, strconv.IntSize-1)
		if err != nil || n > maxInt || len(p) > 1 && p[0] == '0' || len(path) == maxDepth {
			return nil, false
		}
		path = append(path, int(n))
	}
	return path, true
}

// ParseValue returns the value that text spells in the type named typ
// (ROW.t 6.5): one value as it stands after the = of a line, with no
// spaces around it, in any spelling its type reads, never altered to
// fit. none and row have no value text, so naming them is T004; an
// unknown type name is T003.
func ParseValue(typ, text string) (any, error) {
	v, err := parseValue(typ, text)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// FormatValue returns the canonical text of one value (ROW.t 6.5),
// checking it first as Encode does. none and a row have no value text
// (T004): a row's text is Format's.
func FormatValue(v any) (string, error) {
	n, err := norm(v)
	if err != nil {
		return "", err
	}
	switch n.(type) {
	case nil, Row:
		return "", fail("T004", "a %s has no value text", TypeName(n))
	}
	return string(appendValue(nil, n)), nil
}

// String is the decimal's canonical text (ROW.t 6.5), its scale kept:
// 90.00.
func (d Decimal) String() string { return str(d) }

// String is the date's canonical text: 2026-11-21.
func (d Day) String() string { return str(d) }

// String is the time's canonical text: 09:30:00.000.
func (t TimeOfDay) String() string { return str(t) }

// String is the duration's canonical text: 1h30m15.25s.
func (d Duration) String() string { return str(d) }

// str is FormatValue for a String method. A value outside its type has
// no canonical text, and reads as Go writes it.
func str(v any) string {
	s, err := FormatValue(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return s
}

// readers has every type name (ROW.t 5), and what reads its values'
// text (6.5) in any spelling that is the same value; none and row have
// no text.
var readers = map[string]func(string) (any, *Error){
	"none": nil,
	"bool": readBool,
	"int":  readInt,
	"dec":  readDecimal,
	"f64":  readFloat,
	"date": readDate,
	"utc":  readDatetime,
	"time": readTime,
	"dur":  readDuration,
	"str":  readString,
	"bin":  readBytes,
	"row":  nil,
}

func parseValue(typ, text string) (any, *Error) {
	reader, known := readers[typ]
	switch {
	case !known:
		return nil, fail("T003", "unknown type name %q", typ)
	case reader == nil:
		return nil, fail("T004", "a %s has no value text", typ)
	case text == "":
		return nil, fail("T004", "no value for %s", typ)
	}
	return reader(text)
}

func readBool(s string) (any, *Error) {
	if s != "true" && s != "false" {
		return nil, fail("T004", "%q is not a bool", s)
	}
	return s == "true", nil
}

func readInt(s string) (any, *Error) {
	sign, t := cutSign(s)
	digits, rest, ok := cutDigits(t)
	if !ok || digits == "" || rest != "" {
		return nil, fail("T004", "%q is not an int", s)
	}
	n, ok := parseInt53(sign + digits)
	if !ok {
		return nil, fail("V001", "int %s outside ±(2^53-1)", s)
	}
	return n, nil
}

func readDecimal(s string) (any, *Error) {
	sign, t := cutSign(s)
	whole, frac, rest, ok := cutNumber(t)
	if !ok || rest != "" {
		return nil, fail("T004", "%q is not a decimal", s)
	}
	if len(frac) > maxScale {
		return nil, fail("V002", "decimal %s: scale %d above 15", s, len(frac))
	}
	m, ok := parseInt53(sign + whole + frac)
	if !ok {
		return nil, fail("V002", "decimal %s: mantissa outside ±(2^53-1)", s)
	}
	return Decimal{Mantissa: m, Scale: len(frac)}, nil
}

func readFloat(s string) (any, *Error) {
	sign, t := cutSign(s)
	whole, frac, rest, ok := cutNumber(t)
	exp := ""
	if ok && rest != "" && (rest[0] == 'e' || rest[0] == 'E') {
		exp, t = cutSign(rest[1:])
		var digits string
		digits, rest, ok = cutDigits(t)
		ok = ok && digits != ""
		exp = "e" + exp + digits
	}
	if !ok || rest != "" {
		return nil, fail("T004", "%q is not a float", s)
	}
	// its only error is one of range, with an infinity
	f, _ := strconv.ParseFloat(sign+whole+"."+frac+exp, 64)
	if math.IsInf(f, 0) || (f == 0 && math.Signbit(f)) {
		return nil, fail("V003", "float %s is infinite or -0", s)
	}
	return f, nil
}

func readDate(s string) (any, *Error) {
	day, rest, ok := cutDate(s)
	if !ok || rest != "" {
		return nil, fail("T004", "%q is not a date", s)
	}
	if day < minDay || day > maxDay {
		return nil, fail("V004", "date %s outside 0001-01-01 to 9999-12-31", s)
	}
	return Day(day), nil
}

func readTime(s string) (any, *Error) {
	c, rest, ok := cutClock(s)
	if !ok || rest != "" || c.sec == 60 {
		return nil, fail("T004", "%q is not a time", s)
	}
	if c.fine {
		return nil, fail("V006", "time %s finer than a millisecond", s)
	}
	return TimeOfDay(c.ms), nil
}

func readDatetime(s string) (any, *Error) {
	bad := func() (any, *Error) { return nil, fail("T004", "%q is not a datetime", s) }
	day, rest, ok := cutDate(s)
	if !ok || rest == "" || strings.IndexByte("Tt ", rest[0]) < 0 {
		return bad()
	}
	c, zone, ok := cutClock(rest[1:])
	if !ok || c.sec < 0 {
		return bad()
	}
	if c.sec == 60 {
		return nil, fail("V005", "datetime %s: a leap second", s)
	}
	t := day*86400000 + c.ms
	if zone != "Z" && zone != "z" {
		h, m := two(zone, 1), two(zone, 4)
		if len(zone) != 6 || zone[3] != ':' || h < 0 || h > 23 || m < 0 || m > 59 {
			return bad()
		}
		switch zone[0] {
		case '+':
			t -= (h*60 + m) * 60000
		case '-':
			t += (h*60 + m) * 60000
		default:
			return bad()
		}
	}
	if c.fine {
		return nil, fail("V005", "datetime %s finer than a millisecond", s)
	}
	// in range by the instant, whatever the year written: an offset can
	// carry 0000-12-31 into 0001
	if t < minDatetime || t > maxDatetime {
		return nil, fail("V005", "datetime %s outside 0001 to 9999", s)
	}
	return time.UnixMilli(t).UTC(), nil
}

// readDuration reads parts h, m, s and ms, in that order, each once,
// each a number, whose fraction must come to whole milliseconds.
func readDuration(s string) (any, *Error) {
	units := []struct {
		name string
		ms   int64
	}{{"h", 3600000}, {"m", 60000}, {"s", 1000}, {"ms", 1}}
	t, negative := strings.CutPrefix(s, "-")
	total, fine := int64(0), false
	for more := true; more; more = t != "" {
		whole, frac, rest, ok := cutNumber(t)
		t = strings.TrimLeft(rest, "hms")
		unit := rest[:len(rest)-len(t)]
		for len(units) > 0 && units[0].name != unit {
			units = units[1:]
		}
		if !ok || len(units) == 0 {
			return nil, fail("T004", "%q is not a duration", s)
		}
		ms := units[0].ms
		units = units[1:]
		n, _ := strconv.ParseInt("0"+whole, 10, 64) // the greatest int64 when past it
		total += min(n, maxInt/ms+1) * ms           // past maxInt when n is, and no further
		// An hour is 2^7 x 3^2 x 5^5 ms: seven digits hold any fraction of
		// it that is whole milliseconds, and so any of the other units.
		seven, _ := strconv.ParseInt((frac + "0000000")[:7], 10, 64)
		total += seven * ms / 1e7
		fine = fine || seven*ms%1e7 != 0 || len(strings.TrimRight(frac, "0")) > 7
	}
	if fine {
		return nil, fail("V007", "duration %s finer than a millisecond", s)
	}
	if total > maxInt {
		return nil, fail("V007", "duration %s outside ±(2^53-1) ms", s)
	}
	if negative {
		total = -total
	}
	return Duration(total), nil
}

func readString(s string) (any, *Error) {
	v, rest, msg := unquote(s)
	if msg == "" && rest != "" {
		msg = "text after the string"
	}
	if msg != "" {
		return nil, fail("T004", "%s", msg)
	}
	if !utf8.ValidString(v) {
		return nil, fail("V008", "string not valid UTF-8")
	}
	return strings.Clone(v), nil // not a part of the text, which it would keep
}

func readBytes(s string) (any, *Error) {
	if !strings.HasPrefix(s, "0x") && !strings.HasPrefix(s, "0X") {
		return nil, fail("T004", "%q does not start 0x", s)
	}
	b, err := hex.DecodeString(s[2:])
	if err != nil {
		return nil, fail("T004", "%q is not two hex digits a byte", s)
	}
	return b, nil
}

// The cut functions read something off the front of s and return it with
// what follows.

func cutSign(s string) (sign, rest string) {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return "-", rest
	}
	return "", strings.TrimPrefix(s, "+")
}

// cutDigits cuts a run of digits, perhaps none, without the underscores
// in it; ok is false if one does not stand alone between two digits.
func cutDigits(s string) (digits, rest string, ok bool) {
	i := 0
	for i < len(s) && (isDigit(s[i]) || s[i] == '_') {
		i++
	}
	digits, rest = s[:i], s[i:]
	if !strings.Contains(digits, "_") {
		return digits, rest, true
	}
	ok = digits[0] != '_' && digits[i-1] != '_' && !strings.Contains(digits, "__")
	return strings.ReplaceAll(digits, "_", ""), rest, ok
}

// cutNumber cuts digits, a point and digits: one run at least.
func cutNumber(s string) (whole, frac, rest string, ok bool) {
	whole, rest, ok = cutDigits(s)
	if ok && strings.HasPrefix(rest, ".") {
		frac, rest, ok = cutDigits(rest[1:])
	}
	return whole, frac, rest, ok && whole+frac != ""
}

// parseInt53 reads digits, perhaps a minus before them, as an integer
// within ±(2^53-1).
func parseInt53(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= -maxInt && n <= maxInt
}

// cutDate cuts YYYY-MM-DD, a year of four digits, or more with no zero
// first, and returns its day. A year past 99999 is far enough beyond a
// date's range to stand as 100000.
func cutDate(s string) (day int64, rest string, ok bool) {
	k := strings.IndexByte(s, '-')
	if k < 4 || strings.Trim(s[:k], "0123456789") != "" || k > 4 && s[0] == '0' || len(s) < k+6 || s[k+3] != '-' {
		return 0, "", false
	}
	y := 100000
	if k <= 5 {
		y, _ = strconv.Atoi(s[:k])
	}
	m, d := two(s, k+1), two(s, k+4)
	// a day or month there is none of comes back as another
	t := time.Date(y, time.Month(m), int(d), 0, 0, 0, 0, time.UTC)
	return t.Unix() / 86400, s[k+6:], int64(t.Month()) == m && int64(t.Day()) == d
}

// clock is a time of day as written: its milliseconds, its seconds or -1
// if it has none, and whether it is finer than a millisecond.
type clock struct {
	ms, sec int64
	fine    bool
}

// cutClock cuts HH:MM[:SS[.fff...]], up to the leap second 23:59:60.
func cutClock(s string) (c clock, rest string, ok bool) {
	h, m := two(s, 0), two(s, 3)
	if h < 0 || h > 23 || m < 0 || m > 59 || s[2] != ':' {
		return c, "", false
	}
	c.ms, c.sec = (h*60+m)*60000, -1
	rest = s[5:]
	if !strings.HasPrefix(rest, ":") {
		return c, rest, true
	}
	c.sec = two(rest, 1)
	if c.sec < 0 || c.sec > 60 {
		return c, "", false
	}
	c.ms += c.sec * 1000
	rest = rest[3:]
	if !strings.HasPrefix(rest, ".") {
		return c, rest, true
	}
	f := rest[1:]
	rest = strings.TrimLeft(f, "0123456789")
	f = f[:len(f)-len(rest)]
	if f == "" {
		return c, "", false
	}
	ms, _ := strconv.ParseInt((f + "00")[:3], 10, 64)
	c.ms += ms
	c.fine = len(strings.TrimRight(f, "0")) > 3
	return c, rest, true
}

// two is the two digits at s[i:], or -1.
func two(s string, i int) int64 {
	if len(s) < i+2 || !isDigit(s[i]) || !isDigit(s[i+1]) {
		return -1
	}
	return int64(s[i]-'0')*10 + int64(s[i+1]-'0')
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// unquote cuts a JSON string, and returns its value, a part of s when
// nothing in it is escaped, or what is wrong with it. A surrogate escaped
// alone is no character: it comes out as invalid UTF-8.
func unquote(s string) (v, rest, msg string) {
	if s[0] != '"' {
		return "", "", "no opening quote"
	}
	s = s[1:]
	if n := plain(s); n < len(s) && s[n] == '"' {
		return s[:n], s[n+1:], ""
	}
	var b []byte
	for {
		n := plain(s)
		b = append(b, s[:n]...)
		if n == len(s) {
			return "", "", "no closing quote"
		}
		c := s[n]
		s = s[n+1:]
		switch {
		case c == '"':
			return string(b), s, ""
		case c != '\\':
			return "", "", "a raw control character in a string"
		case s == "":
			return "", "", "a string ends in a backslash"
		}
		if k := strings.IndexByte(escapes, s[0]); k >= 0 {
			b, s = append(b, escaped[k]), s[1:]
			continue
		}
		if s[0] != 'u' {
			r, _ := utf8.DecodeRuneInString(s)
			return "", "", `an unknown escape \` + string(r)
		}
		r, ok := unit(s)
		if !ok {
			return "", "", `a broken \u escape`
		}
		s = s[5:]
		if !utf16.IsSurrogate(r) {
			b = utf8.AppendRune(b, r)
			continue
		}
		if low, ok := unit(strings.TrimPrefix(s, `\`)); ok && s[0] == '\\' {
			if p := utf16.DecodeRune(r, low); p != unicode.ReplacementChar {
				b, s = utf8.AppendRune(b, p), s[6:]
				continue
			}
		}
		b = append(b, 0xED, 0xA0, 0x80)
	}
}

// unit reads the UTF-16 unit that uXXXX at the start of s escapes.
func unit(s string) (rune, bool) {
	if len(s) < 5 || s[0] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(s[1:5], 16, 16)
	return rune(n), err == nil
}
