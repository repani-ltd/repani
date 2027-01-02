// Package desk writes pica copy: a Go template plus bound data
// becomes a validated pica source document. The desk turns wire
// data into copy; the press (repani.com/pica/press) prints it; pica
// is the language between them. The values are written the house
// way (repani.com/typeset/format); what this package adds is the
// template: the vocabulary a template composes with, the helper
// that emits a .fmt table block from rows of data, and Render,
// which parses the result before returning it, so a template bug is
// an error with a line number, never an invalid document on air.
//
// Data arrives already bound (from records, fact.Bind, encoding/json,
// or plain Go values); loading and scheduling belong to the caller.
package desk

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"text/template"

	"repani.com/dec"
	"repani.com/pica"
	"repani.com/typeset/format"
)

// Funcs returns the template function set: the house formatting
// (round, decimal, amount, trunc, pad, shortTime, shortDate, dur),
// join, and table. The numeric helpers accept any numeric value,
// since JSON binds numbers as float64, FACT as int and records
// as any of int64, float64 and dec.Big. A float64
// written with none of them prints as Go prints it, 1250000 as
// 1.25e+06.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"round": func(v any) (string, error) {
			f, err := toFloat(v)
			if err != nil {
				return "", err
			}
			return format.Round(f), nil
		},
		"decimal": func(v any, n int) (string, error) {
			f, err := toFloat(v)
			if err != nil {
				return "", err
			}
			return format.Decimal(f, n), nil
		},
		"amount": func(v any, n int) (string, error) {
			f, err := toFloat(v)
			if err != nil {
				return "", err
			}
			return format.Amount(f, n), nil
		},
		"trunc":     format.Trunc,
		"pad":       format.Pad,
		"join":      strings.Join,
		"shortTime": format.ShortTime,
		"shortDate": format.ShortDate,
		"dur":       format.Duration,
		"table":     table,
	}
}

// toFloat widens any numeric template value to float64.
func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case int32:
		return float64(n), nil
	case uint:
		return float64(n), nil
	case uint64:
		return float64(n), nil
	case dec.Big:
		return strconv.ParseFloat(n.String(), 64)
	default:
		return 0, fmt.Errorf("expected a number, got %T", v)
	}
}

// Missing is what a template does with a key its map data does not
// hold.
type Missing int

const (
	// Blank renders the key as Go's zero value -- "<no value>" over
	// map data; a template that must not ship a missing fact tests it
	// with "if". pica render's rule: a feed's optional fields.
	Blank Missing = iota
	// Refuse makes it an error: copy that states a fact must find it
	// in the data. pica html's rule for a page's NAME.t.tmpl, which
	// states every fact it names.
	Refuse
)

// Render executes the template src over data with Funcs, a missing
// key as missing says, and returns the generated pica source,
// newline terminated, parsed before it is returned: an invalid
// document is an error labelled "name: rendered document:", since
// the parse position indexes the output, not the template. It is the
// one expansion of pica copy; every command that turns a template
// into a document calls it.
func Render(name, src string, data any, missing Missing) ([]byte, error) {
	opt := "missingkey=zero"
	if missing == Refuse {
		opt = "missingkey=error"
	}
	tmpl, err := template.New(name).
		Option(opt).
		Funcs(Funcs()).
		Parse(src)
	if err != nil {
		return nil, err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	doc := buf.String()
	if !strings.HasSuffix(doc, "\n") {
		doc += "\n"
	}
	if _, err := pica.Parse(doc); err != nil {
		return nil, fmt.Errorf("%s: rendered document: %w", name, err)
	}
	return []byte(doc), nil
}

// Rows extracts the named fields from a slice of objects as one
// string per cell, formatted with %v but for a float, which sets in
// plain digits and never with an exponent: the row shape the
// data-driven helpers share (JSON objects, records and FACT instances bind
// to maps).
// A missing field or a non-object row is an error, never a silently
// blank cell.
func Rows(rows any, fields ...string) ([][]string, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("no fields given")
	}
	rv := reflect.ValueOf(rows)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
		return nil, fmt.Errorf("rows is %T, want a slice", rows)
	}
	out := make([][]string, rv.Len())
	for i := range rv.Len() {
		row, ok := rv.Index(i).Interface().(map[string]any)
		if !ok {
			return nil, fmt.Errorf("row %d is %T, want an object", i, rv.Index(i).Interface())
		}
		out[i] = make([]string, len(fields))
		for j, f := range fields {
			v, ok := row[f]
			if !ok {
				return nil, fmt.Errorf("row %d has no field %q", i, f)
			}
			if n, ok := v.(float64); ok {
				// %v writes a million as 1e+06.
				out[i][j] = strconv.FormatFloat(n, 'f', -1, 64)
			} else {
				out[i][j] = fmt.Sprintf("%v", v)
			}
		}
	}
	return out, nil
}

// table renders a data-driven .fmt table block, sparing templates the
// range boilerplate when every cell is a plain field:
//
//	{{table "9L 9L 5L" "Spot | When | Level" .Tides "Spot" "When" "Kind"}}
//
// spec passes through verbatim (including a narrowing width); header
// is the header row, which the helper marks "^", or "" to emit none.
// rows must be a slice of objects; each cell is the named field
// formatted with %v (Rows). A missing field or a non-object row is an
// error -- never a silently blank cell -- and so is a value the table
// language would read as syntax rather than text (plainCell): the
// language has no escape, and data must never change a row's role.
func table(spec, header string, rows any, fields ...string) (string, error) {
	data, err := Rows(rows, fields...)
	if err != nil {
		return "", fmt.Errorf("table: %w", err)
	}
	for i, cells := range data {
		for j, c := range cells {
			if err := plainCell(c, j == 0); err != nil {
				return "", fmt.Errorf("table: row %d field %q: %w", i, fields[j], err)
			}
		}
	}
	var b strings.Builder
	b.WriteString(".fmt ")
	b.WriteString(spec)
	b.WriteString("\n")
	if header != "" {
		b.WriteString("^")
		b.WriteString(header)
		b.WriteString("\n")
	}
	for _, cells := range data {
		b.WriteString(strings.Join(cells, " | "))
		b.WriteString("\n")
	}
	b.WriteString(".end")
	return b.String(), nil
}

// plainCell refuses a value that would not read back as its own text
// in a table row: a "|", which splits cells; a leading ":" or "@", a
// colour or link mark; and in a row's first cell a leading "^", "="
// or "..", a role, the value "---", a rule, or a dot command such as
// .fmt or .end, which the block would read as a directive.
func plainCell(v string, first bool) error {
	s := strings.TrimSpace(v)
	switch {
	case strings.Contains(s, "|"):
		return fmt.Errorf("%q holds |, which splits cells", v)
	case strings.HasPrefix(s, ":") || strings.HasPrefix(s, "@"):
		return fmt.Errorf("%q begins with a colour or link mark", v)
	case first && (strings.HasPrefix(s, "^") || strings.HasPrefix(s, "=") || strings.HasPrefix(s, "..") || s == "---"):
		return fmt.Errorf("%q would mark the row", v)
	case first && len(s) > 1 && s[0] == '.' && s[1] >= 'a' && s[1] <= 'z':
		return fmt.Errorf("%q would read as a command (.fmt, .end)", v)
	}
	return nil
}
