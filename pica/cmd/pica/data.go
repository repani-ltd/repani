package main

import (
	"errors"
	"path/filepath"
	"strings"

	"repani.com/dec"
	"repani.com/rec"
	"repani.com/row"
)

// bindRec reads .data files by their .rec files, one schema, and binds
// the records to template data by record type: a type whose key has no
// hole is its one record's fields, {{.now.temp}}, and absent when there
// is none; any other is the list of its records, in the files' order, for
// range and table, and empty when there are none. The rows a schema ships
// come before the files' records, but for those they replace. Every error
// names its file and line.
func bindRec(schema, data []rec.File) (map[string]any, error) {
	if len(schema) == 0 {
		return nil, errors.New("records need their schema, a .rec file")
	}
	s, err := rec.Parse(schema...)
	if err != nil {
		return nil, err
	}
	recs, err := s.Data(data...)
	if err != nil {
		return nil, err
	}
	given := map[string]bool{}
	for _, r := range recs {
		given[r.Key] = true
	}
	out := map[string]any{}
	add := func(r *rec.Record) {
		if s.Keys(r.Type)[0].Hole == "" {
			out[r.Type] = bindFields(r)
			return
		}
		rows, _ := out[r.Type].([]any)
		out[r.Type] = append(rows, bindFields(r))
	}
	for _, t := range s.Types() {
		if s.Keys(t)[0].Hole != "" {
			out[t] = []any{}
		}
		for _, r := range s.Rows(t) {
			if !given[r.Key] {
				add(r.Rec)
			}
		}
	}
	for _, r := range recs {
		add(r.Rec)
	}
	return out, nil
}

func bindFields(r *rec.Record) map[string]any {
	m := make(map[string]any, len(r.Fields))
	for name, v := range r.Fields {
		m[name] = bindValue(v)
	}
	return m
}

// bindValue is a value as a template takes it: strings, bools and numbers
// as they are (a dec a dec.Big, which prints its own digits), none
// nil, and a date, a time or a duration its text as ROW writes it, which
// shortDate, shortTime and dur read.
func bindValue(v any) any {
	switch v := v.(type) {
	case nil, string, bool, int64, float64:
		return v
	case row.Decimal:
		return dec.Of(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = bindValue(x)
		}
		return out
	}
	text, err := row.FormatValue(v)
	if err != nil { // the value was read from its text
		panic(err)
	}
	return text
}

// archiveData is the data of a txtar archive: its .rec and .data members,
// or a data.fact, never both; nil when it has none.
func archiveData(files []txtarFile) (map[string]any, error) {
	var schema, data []rec.File
	var facts *string
	for _, f := range files {
		switch {
		case f.name == "data.fact":
			facts = &f.data
		case strings.HasSuffix(f.name, ".rec"):
			schema = append(schema, rec.File{Name: f.name, Text: f.data})
		case strings.HasSuffix(f.name, ".data"):
			data = append(data, rec.File{Name: f.name, Text: f.data})
		}
	}
	switch {
	case schema == nil && data == nil && facts == nil:
		return nil, nil
	case schema == nil && data == nil:
		return bindFacts([]byte(*facts))
	case facts != nil:
		return nil, errors.New("txtar: data.fact beside .rec or .data members: the data is one or the other")
	}
	return bindRec(schema, data)
}

// schemaOf is the name of the .rec file a .data file is read by: the one
// beside it, page.rec for page.data.
func schemaOf(data string) string {
	return strings.TrimSuffix(data, filepath.Ext(data)) + ".rec"
}
