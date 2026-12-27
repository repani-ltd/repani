// The spec and check subcommands: the two oracles that make
// reading the pica source unnecessary. spec prints the language
// reference embedded in this binary (pica.Spec — doc.go's
// package comment, so it cannot drift from the parser); check
// parses a document, lays out its PDF and reports the errors of
// both, writing nothing.
package main

import (
	"fmt"
	"unicode/utf8"

	"repani.com/pica"
	"repani.com/pica/press"
)

func specCmd(args []string) int {
	fs := newFlags("spec")
	out := fs.String("o", "", "output file (default stdout)")
	pos, err := parseMixed(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if len(pos) > 0 {
		fmt.Fprintln(stderr, "pica spec: takes no input (the spec ships in the binary)")
		return 2
	}
	// The spec teaches the format; the same command teaches the
	// tool: append the CLI usage, from the same string -h prints,
	// so neither can drift from the binary that serves them.
	return writeOutput("spec", *out, []byte(pica.Spec()+"\n# The pica CLI\n\n"+usageText()))
}

func checkCmd(args []string) int {
	doc, rc := loadDoc("check", newFlags("check"), args)
	if doc == nil {
		return rc
	}
	// A verbatim line longer than the page is no error, for it turns
	// over, but its author may rather break it.
	for _, b := range doc.Blocks {
		for i, ln := range b.Lines {
			if n := utf8.RuneCountInString(ln); n > doc.Trailer.Width {
				fmt.Fprintf(stderr, "pica check: line %d: a verbatim line of %d characters turns over at .width %d\n",
					b.Line+1+i, n, doc.Trailer.Width)
			}
		}
	}
	if err := press.Check(doc); err != nil {
		fmt.Fprintf(stderr, "pica check: as a PDF: %v\n", err)
		return 1
	}
	return 0
}
