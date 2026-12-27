package row

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Row is a row's items in order. Decode and Parse fill it with the Go
// values of ROW.t section 8: nil, bool, int64, Decimal, float64, Day,
// time.Time (UTC), TimeOfDay, Duration, string, []byte and Row.
type Row []any

// Decimal is the exact number Mantissa x 10^-Scale. The scale is part
// of the value: 90.00 is {9000, 2}, 90.0 is {900, 1}.
type Decimal struct {
	Mantissa int64
	Scale    int
}

// Day is a date: days since 1970-01-01, proleptic Gregorian.
type Day int64

// TimeOfDay is a time of day: milliseconds after midnight, no zone.
type TimeOfDay int64

// Duration is a duration in milliseconds. Not time.Duration: that
// counts nanoseconds in an int64 and so ends at about 292 years, where
// a row's durations reach ±(2^53-1) ms. Encode takes a time.Duration
// of whole milliseconds too.
type Duration int64

// Error is a failure with its ROW.t code (R, T or V; S from Scan), the
// path of the item at fault (nil when there is none), and where it was
// found: Offset in bytes (-1 when not in bytes), Line in text (0 when
// not in text).
type Error struct {
	Code   string
	Path   []int
	Offset int
	Line   int
	Msg    string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("row: ")
	b.WriteString(e.Code)
	if e.Path != nil {
		b.WriteString(" at ")
		b.WriteString(pathString(e.Path))
	}
	if e.Line > 0 {
		b.WriteString(", line ")
		b.WriteString(strconv.Itoa(e.Line))
	} else if e.Offset >= 0 {
		b.WriteString(", byte ")
		b.WriteString(strconv.Itoa(e.Offset))
	}
	b.WriteString(": ")
	b.WriteString(e.Msg)
	return b.String()
}

// fail is an error with no place yet. What finds a fault says what is
// wrong; whoever knows where it stands -- Decode, walk, read -- adds the
// path, and the offset or the line, once.
func fail(code, format string, a ...any) *Error {
	return &Error{Code: code, Offset: -1, Msg: fmt.Sprintf(format, a...)}
}

func pathString(p []int) string { return string(appendPath(nil, p)) }

func appendPath(b []byte, p []int) []byte {
	for i, n := range p {
		if i > 0 {
			b = append(b, '.')
		}
		b = strconv.AppendInt(b, int64(n), 10)
	}
	return b
}

// The tags (ROW.t sections 3 and 5).
const (
	maxShortString = 127
	tagShortBytes  = 0x80
	maxShortBytes  = 63
	tagNone        = 0xC0
	tagFalse       = 0xC1
	tagTrue        = 0xC2
	tagInt         = 0xC3
	tagFloat       = 0xC4
	tagDate        = 0xC5
	tagDatetime    = 0xC6
	tagTime        = 0xC7
	tagDuration    = 0xC8
	tagLongString  = 0xC9
	tagLongBytes   = 0xCA
	tagLongRow     = 0xCB
	tagDecimal     = 0xD0 // to 0xDF, the scale in the low nibble
	tagShortRow    = 0xE0 // to 0xEF, the count in the low nibble
	maxShortRow    = 15
)

// The ranges (ROW.t sections 4 and 5).
const (
	maxInt      = 1<<53 - 1
	maxScale    = 15
	minDay      = -719162
	maxDay      = 2932896
	minDatetime = -62135596800000
	maxDatetime = 253402300799999
	maxTime     = 86399999
	maxVarint   = 8
	maxDepth    = 4
)

// TypeName returns the type name (ROW.t 5's text column) of a value
// Decode gives or Encode takes, "" for one with no ROW type. It names
// the type only: whether the value is in range is Encode's check.
func TypeName(v any) string {
	switch v.(type) {
	case nil:
		return "none"
	case bool:
		return "bool"
	case int64, int, int8, int16, int32, uint, uint8, uint16, uint32, uint64:
		return "int"
	case Decimal:
		return "dec"
	case float64, float32:
		return "f64"
	case Day:
		return "date"
	case time.Time:
		return "utc"
	case TimeOfDay:
		return "time"
	case Duration, time.Duration:
		return "dur"
	case string:
		return "str"
	case []byte:
		return "bin"
	case Row, []any:
		return "row"
	}
	return ""
}

// norm is the one check of a value against its type, a program's or a
// decoded one. It returns the value with the accepted variants (any
// integer type, float32, time.Duration, []any) as the types they stand
// for. A row's items are not looked at: they are walk's, one by one.
func norm(v any) (any, *Error) {
	switch x := v.(type) {
	case nil, bool, []byte, Row:
		return v, nil
	case []any:
		return Row(x), nil
	case int64:
		if x < -maxInt || x > maxInt {
			return nil, fail("V001", "int %d outside ±(2^53-1)", x)
		}
		return v, nil
	case int:
		return norm(int64(x))
	case int8:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case uint8:
		return int64(x), nil
	case uint16:
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint:
		return norm(uint64(x))
	case uint64:
		if x > maxInt {
			return nil, fail("V001", "int %d outside ±(2^53-1)", x)
		}
		return int64(x), nil
	case Decimal:
		if x.Scale < 0 || x.Scale > maxScale {
			return nil, fail("V002", "decimal scale %d outside 0 to 15", x.Scale)
		}
		if x.Mantissa < -maxInt || x.Mantissa > maxInt {
			return nil, fail("V002", "decimal mantissa %d outside ±(2^53-1)", x.Mantissa)
		}
		return v, nil
	case float32:
		return norm(float64(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || (x == 0 && math.Signbit(x)) {
			return nil, fail("V003", "float %v: NaN, infinite or -0", x)
		}
		return v, nil
	case Day:
		if x < minDay || x > maxDay {
			return nil, fail("V004", "date %d days outside 0001-01-01 to 9999-12-31", x)
		}
		return v, nil
	case time.Time:
		// by its seconds: the milliseconds of a time far enough out wrap
		// around, into the range too
		if s := x.Unix(); s < minDatetime/1000 || s > maxDatetime/1000 {
			return nil, fail("V005", "datetime outside 0001 to 9999")
		}
		if x.Nanosecond()%int(time.Millisecond) != 0 {
			return nil, fail("V005", "datetime finer than a millisecond")
		}
		return v, nil
	case TimeOfDay:
		if x < 0 || x > maxTime {
			return nil, fail("V006", "time %d ms outside one day", x)
		}
		return v, nil
	case Duration:
		if x < -maxInt || x > maxInt {
			return nil, fail("V007", "duration %d ms outside ±(2^53-1)", x)
		}
		return v, nil
	case time.Duration:
		if x%time.Millisecond != 0 {
			return nil, fail("V007", "duration finer than a millisecond")
		}
		return Duration(x / time.Millisecond), nil
	case string:
		if !utf8.ValidString(x) {
			return nil, fail("V008", "string not valid UTF-8")
		}
		return v, nil
	}
	return nil, fail("V009", "%T has no ROW type", v)
}

// walk checks a row's items and calls f with each, normalised, a row
// before the items it holds: the one pass Encode and Format make. path
// is the row's, empty for the value row; f must not keep the one it is
// given.
func walk(r Row, path []int, f func(path []int, v any)) *Error {
	k := len(path)
	path = append(path, 0)
	for i, v := range r {
		path[k] = i
		v, err := norm(v)
		sub, nested := v.(Row)
		if nested && len(path) == maxDepth {
			err = fail("R005", "rows nested deeper than four levels")
		}
		if err != nil {
			err.Path = append([]int(nil), path...)
			return err
		}
		f(path, v)
		if nested {
			if err := walk(sub, path, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// Encode returns the bytes of r (ROW.t sections 2 to 5), checking
// every value.
func Encode(r Row) ([]byte, error) {
	b := appendVarint(make([]byte, 0, 128), uint64(len(r))) // most rows fit
	err := walk(r, make([]int, 0, maxDepth), func(_ []int, v any) { b = appendItem(b, v) })
	if err != nil {
		return nil, err
	}
	return b, nil
}

func appendVarint(b []byte, v uint64) []byte {
	var buf [10]byte
	i := len(buf) - 1
	buf[i] = byte(v & 0x7F)
	for v >>= 7; v != 0; v >>= 7 {
		v--
		i--
		buf[i] = 0x80 | byte(v&0x7F)
	}
	return append(b, buf[i:]...)
}

func zigzag(n int64) uint64   { return uint64(n<<1) ^ uint64(n>>63) }
func unzigzag(u uint64) int64 { return int64(u>>1) ^ -int64(u&1) }

// appendItem writes a normalised value; of a row, its tag and count, its
// items being values of their own.
func appendItem(b []byte, v any) []byte {
	switch x := v.(type) {
	case nil:
		return append(b, tagNone)
	case bool:
		if x {
			return append(b, tagTrue)
		}
		return append(b, tagFalse)
	case int64:
		return appendVarint(append(b, tagInt), zigzag(x))
	case Decimal:
		return appendVarint(append(b, tagDecimal|byte(x.Scale)), zigzag(x.Mantissa))
	case float64:
		return binary.LittleEndian.AppendUint64(append(b, tagFloat), math.Float64bits(x))
	case Day:
		return appendVarint(append(b, tagDate), zigzag(int64(x)))
	case time.Time:
		return appendVarint(append(b, tagDatetime), zigzag(x.UnixMilli()))
	case TimeOfDay:
		return appendVarint(append(b, tagTime), uint64(x))
	case Duration:
		return appendVarint(append(b, tagDuration), zigzag(int64(x)))
	case string:
		return append(appendHead(b, len(x), 0, maxShortString, tagLongString), x...)
	case []byte:
		return append(appendHead(b, len(x), tagShortBytes, maxShortBytes, tagLongBytes), x...)
	case Row:
		return appendHead(b, len(x), tagShortRow, maxShortRow, tagLongRow)
	}
	panic(fmt.Sprintf("row: appendItem of unnormalised %T", v))
}

// appendHead writes the tag of a value of length or count n: the short
// form holds n in its tag, up to most; the long one counts from there.
func appendHead(b []byte, n int, short byte, most int, long byte) []byte {
	if n <= most {
		return append(b, short|byte(n))
	}
	return appendVarint(append(b, long), uint64(n-most-1))
}

// Decode returns the row b holds; an error if b breaks ROW.t, or holds
// bytes after its row (R002).
func Decode(b []byte) (Row, error) {
	d := decoder{b: b, path: make([]int, 0, maxDepth)}
	r, err := d.value()
	if err != nil {
		// d stands where it stopped
		err.Path, err.Offset = append([]int(nil), d.path...), d.at
		return nil, err
	}
	return r, nil
}

// decoder reads b from i. path and at are the item being read, and the
// offset it starts at.
type decoder struct {
	b    []byte
	i    int
	path []int
	at   int
}

// value reads the value row, and nothing after it.
func (d *decoder) value() (Row, *Error) {
	n, err := d.varint()
	if err != nil {
		return nil, err
	}
	r, err := d.row(n)
	if err != nil {
		return nil, err
	}
	if d.at = d.i; d.i < len(d.b) {
		return nil, fail("R002", "%d bytes after the row", len(d.b)-d.i)
	}
	return r, nil
}

func (d *decoder) varint() (uint64, *Error) {
	var v uint64
	for n := 0; ; n++ {
		if d.i >= len(d.b) {
			return 0, fail("R001", "the bytes end inside a varint")
		}
		if n == maxVarint {
			return 0, fail("R003", "a varint longer than 8 bytes")
		}
		c := d.b[d.i]
		d.i++
		v = v<<7 | uint64(c&0x7F)
		if c&0x80 == 0 {
			return v, nil
		}
		v++
	}
}

// take returns the next n bytes, still b's.
func (d *decoder) take(n uint64) ([]byte, *Error) {
	if n > uint64(len(d.b)-d.i) {
		return nil, fail("R001", "the bytes end inside a payload of %d", n)
	}
	s := d.b[d.i : d.i+int(n)]
	d.i += int(n)
	return s, nil
}

// row reads the n items of a row.
func (d *decoder) row(n uint64) (Row, *Error) {
	k := len(d.path)
	if k == maxDepth {
		return nil, fail("R005", "rows nested deeper than four levels")
	}
	// Every item takes a byte at least, so the bytes left bound what a
	// count may allocate; a count past them fails at its first missing
	// item, before r ends.
	r := make(Row, min(n, uint64(len(d.b)-d.i)))
	d.path = append(d.path, 0)
	for i := range n {
		d.path[k], d.at = int(i), d.i
		v, err := d.item()
		if err != nil {
			return nil, err
		}
		r[i] = v
	}
	d.path = d.path[:k]
	return r, nil
}

func (d *decoder) item() (any, *Error) {
	if d.i >= len(d.b) {
		return nil, fail("R001", "the bytes end before the item")
	}
	t := d.b[d.i]
	d.i++
	switch {
	case t <= maxShortString:
		return d.str(uint64(t))
	case t < tagNone:
		return d.bytes(uint64(t - tagShortBytes))
	case t == tagNone:
		return nil, nil
	case t == tagFalse, t == tagTrue:
		return t == tagTrue, nil
	case t == tagFloat:
		s, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return norm(math.Float64frombits(binary.LittleEndian.Uint64(s)))
	case t&0xF0 == tagShortRow:
		r, err := d.row(uint64(t & 0x0F))
		return r, err
	case t > tagLongRow && t < tagDecimal, t >= 0xF0:
		return nil, fail("R004", "reserved tag 0x%02X", t)
	}
	// Every other payload begins with a varint, whose 8 bytes at most fit
	// an int64.
	u, err := d.varint()
	if err != nil {
		return nil, err
	}
	switch t {
	case tagInt:
		return norm(unzigzag(u))
	case tagDate:
		return norm(Day(unzigzag(u)))
	case tagDatetime:
		return norm(time.UnixMilli(unzigzag(u)).UTC())
	case tagTime:
		return norm(TimeOfDay(u))
	case tagDuration:
		return norm(Duration(unzigzag(u)))
	case tagLongString:
		return d.str(u + maxShortString + 1)
	case tagLongBytes:
		return d.bytes(u + maxShortBytes + 1)
	case tagLongRow:
		r, err := d.row(u + maxShortRow + 1)
		return r, err
	}
	return norm(Decimal{Mantissa: unzigzag(u), Scale: int(t & 0x0F)})
}

func (d *decoder) str(n uint64) (any, *Error) {
	s, err := d.take(n)
	if err != nil {
		return nil, err
	}
	return norm(string(s))
}

func (d *decoder) bytes(n uint64) (any, *Error) {
	s, err := d.take(n)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(s), nil
}
