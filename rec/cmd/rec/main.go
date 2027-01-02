// Command rec checks REC schemas and records written against them; rec
// spec prints the reference (package repani.com/rec).
//
//	rec check FILE...   check .rec files as one schema, and .data files,
//	                    or .row files, against it as one set of records
//	rec spec            the reference: all it takes to write both files
//
// Exit codes: 0 valid, 1 invalid, 2 usage.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"repani.com/rec"
	"repani.com/row"
)

const usage = `usage: rec check FILE...   check .rec files as one schema, and .data files,
                          or .row files, against it as one set of records
       rec spec            the reference: all it takes to write both files
       rec help            this text
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "check":
		if len(args) < 2 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		return check(args[1:], stdout, stderr)
	case "spec":
		fmt.Fprint(stdout, rec.Spec())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "rec: unknown command %q\n\n%s", args[0], usage)
	return 2
}

// record is one row of a .row file, where it stands.
type record struct {
	file string
	row.Labeled
}

// check reads the .rec files as one schema, then judges every row of
// the .data files, or of the .row files, live against the state they make
// together.
func check(names []string, stdout, stderr io.Writer) int {
	var files, data []rec.File
	var recs []record
	rowFile, bad := "", false
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintln(stderr, "rec:", err)
			return 1
		}
		switch {
		case strings.HasSuffix(name, ".rec"):
			files = append(files, rec.File{Name: name, Text: string(b)})
		case strings.HasSuffix(name, ".data"):
			data = append(data, rec.File{Name: name, Text: string(b)})
		case strings.HasSuffix(name, ".row"):
			rowFile = name
			rows, err := row.ParseLabeled(string(b))
			if err != nil {
				if e, ok := err.(*row.Error); ok && e.Line > 0 {
					fmt.Fprintf(stdout, "%s:%d: %s %s\n", name, e.Line, e.Code, e.Msg)
				} else {
					fmt.Fprintf(stdout, "%s: %v\n", name, err)
				}
				bad = true
				continue
			}
			for _, r := range rows {
				recs = append(recs, record{name, r})
			}
		default:
			fmt.Fprintf(stderr, "rec: %s is not .rec, .data or .row\n", name)
			return 2
		}
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "rec: no .rec file: the records need their schema")
		return 2
	}
	if rowFile != "" && data != nil {
		fmt.Fprintf(stderr, "rec: %s beside a .data file: the records are all .data or all .row\n", rowFile)
		return 2
	}
	s, err := rec.Parse(files...)
	if err != nil { // its message names the file and line already
		fmt.Fprintln(stdout, strings.TrimPrefix(err.Error(), "rec: "))
		return 1
	}
	if _, err := s.Data(data...); err != nil {
		fmt.Fprintln(stdout, err)
		return 1
	}
	bodies := make([]rec.Body, 0, len(recs))
	for _, r := range recs {
		b, err := row.Encode(r.Row)
		if err != nil { // ParseLabeled has checked every value
			panic(err)
		}
		bodies = append(bodies, rec.Body{Key: r.Label, Body: b})
	}
	st := s.State(bodies)
	for _, r := range recs {
		if _, err := s.Decode(r.Label, r.Row, st, true); err != nil {
			fmt.Fprintf(stdout, "%s:%d: %s: %v\n", r.file, r.Line, r.Label, err)
			bad = true
		}
	}
	if bad {
		return 1
	}
	return 0
}
