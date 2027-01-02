// Command pica renders pica source documents (see the pica
// package for the language) to text pages, PDFs and HTML.
//
// One generation stage, then a writer:
//
//	pica render <template> <data>   Go template + data -> source doc
//	pica text   [file|-]            source doc -> fixed-width text page
//	pica pdf    [file|-]            source doc -> PDF, in its trailer's .layout
//	pica html   [file|-]            source doc -> HTML article (-txtar: a page)
//
// Two oracles, so learning the language never requires the source:
//
//	pica spec                       print the language reference
//	pica check  [file|-]            parse and lay out a source doc, report errors
//
// And one for the source itself, gofmt's counterpart:
//
//	pica fmt    [-w] [-l] [file...] refill a source doc's prose to 80
//
// A typical pipeline:
//
//	pica render page.tmpl data.json | pica text     > page.txt
//	pica render page.tmpl data.json | pica pdf -o page.pdf
//
// Documents are self-contained: width, paper, columns, body face and
// layout come from the document's layout trailer (.width/.paper/
// .cols/.font/.layout), never from flags, so the same source always
// produces the same output -- the PDF byte-identically so.
//
// # Templates
//
// render executes a Go text/template with value-formatting helpers
// (round, decimal, amount, trunc, pad, shortTime, shortDate, dur)
// and the data-driven "table" helper (emits a .fmt table block
// from a rows slice plus field names); the template's OUTPUT is a
// pica source document -- templates contain no layout calls. A
// number from JSON that no helper formats prints as Go prints it,
// 1250000 as 1.25e+06: give amounts to amount. The output is
// parsed before it is written (repani.com/pica/desk, which owns
// the helpers and the render step), so a template bug is a loud
// error with a line number, never invalid output.
//
// Data is records (a *.data file, read by the .rec file beside it:
// page.rec for page.data; repani.com/rec), FACT (a *.fact file or
// -fact), JSON (default otherwise), or, with -txtar, a txtar archive
// pairing data with prose:
//
//	*.rec *.data  the records and their schema, all the files one of
//	              each. A record binds by its type: .now.temp for a
//	              type with one record, its key having no hole; any
//	              other type is the list of its records, in the
//	              files' order, for range and table.
//	data.fact     in their place, a FACT document (typed key: type =
//	              value lines); keys bind to template fields --
//	              dotted keys nest, kind:id instances become rows,
//	              list(ref(kind)) binds an ordered row slice for
//	              range. One or the other is required (may be empty).
//	*.txt         any other .txt member is plain content, injected
//	              verbatim as a string field named after the file
//	              ("body.txt" -> .body). Trailing whitespace
//	              trimmed. Records are data; prose is content.
//
// A .txt member whose name collides with a record type or a data.fact
// key is rejected at load time. Any other member is ignored.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"repani.com/durable"
	"repani.com/fact"

	"repani.com/pica"
	"repani.com/pica/desk"
	"repani.com/rec"
)

// The process seams, swappable by tests that drive the subcommands
// in-process.
var (
	stdin  io.Reader = os.Stdin
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "render":
		os.Exit(renderCmd(os.Args[2:]))
	case "text":
		os.Exit(textCmd(os.Args[2:]))
	case "pdf":
		os.Exit(pdfCmd(os.Args[2:]))
	case "html":
		os.Exit(htmlCmd(os.Args[2:]))
	case "spec":
		os.Exit(specCmd(os.Args[2:]))
	case "check":
		os.Exit(checkCmd(os.Args[2:]))
	case "fmt":
		os.Exit(fmtCmd(os.Args[2:]))
	case "-h", "--help", "help":
		usage()
		os.Exit(0)
	default:
		fmt.Fprintf(stderr, "pica: unknown subcommand %q\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() { fmt.Fprint(stderr, usageText()) }

func usageText() string {
	return `pica -- troff-inspired typesetting

Usage:
  pica render [-txtar|-fact] [-o FILE] <template> <data|->
  pica text [-o FILE] [file|-]
  pica pdf [-mark] [-o FILE] [file|-]
  pica html [-o FILE] [file|-]
  pica html -txtar -page NAME [-o FILE] [archive|-]
  pica spec [-o FILE]
  pica check [file|-]
  pica fmt [-w] [-l] [file...|-]

render executes a Go template over JSON, records (a .data filename,
read by the .rec file beside it), FACT (-fact, implied by a .fact
filename), or txtar (-txtar) data and emits a pica source
document, parsed before it is written so an invalid render is an
error, never output; text and pdf render a source document (default
stdin) to a fixed-width text page or a PDF in the layout its trailer
names -- flow (N columns), report (one column, page footer) or form
(ruled boxes); html renders one document to a semantic <article>
fragment, or, with -txtar, assembles a whole page from an archive:
NAME.t is the document (or NAME.t.tmpl, a text/template over the
data that emits it -- pica render inline), page.tmpl the
html/template, *.rec and *.data records and their schema (or
data.fact typed values), *.html and *.svg raw trusted
fragments (see the html subcommand's source for the data the
template sees). spec prints the language reference embedded in this
binary; check parses a document, lays out its PDF and reports the
errors of both, writing nothing, and names each verbatim line that
turns over. fmt refills a source document's prose to 80 columns, the
source measure (not .width, the page's), and changes nothing else:
paragraphs, .item, .term and .quote text, and runs of .rem lines; it
prints the result, or with -w rewrites each file that differs and
with -l lists it, and refuses a document that does not parse. Layout
(width, paper, columns, font, layout) comes from the document's
trailer (.width/.paper/.cols/.font/.layout), not from flags. -mark
paints the Repani mark top-right of page one: a publishing choice
made where the PDF is rendered, never in the document. See the pica
package documentation for the source language.

Flags may appear before, between, or after the positionals; "--"
ends flag parsing. Exit status is 1 for an input, parse, render,
or write error and 2 for a usage error.
`
}

// newFlags returns the flag set of subcommand cmd. Flag errors are
// reported (with the set's usage) on stderr and returned, never
// exited on, so every subcommand owns its exit code.
func newFlags(cmd string) *flag.FlagSet {
	fs := flag.NewFlagSet("pica "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// parseMixed parses args against fs, allowing flags before, between,
// and after positional arguments (stdlib flag stops at the first
// non-flag token, so it is re-invoked past each positional). A "--"
// token ends flag parsing: everything after it is positional, so a
// file named "-x" can be passed. Returns the positionals in order;
// a flag error (or -h) has already been reported on fs.Output().
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for i := 0; i < len(args); {
		a := args[i]
		switch {
		case a == "--":
			return append(pos, args[i+1:]...), nil
		case a == "-" || !strings.HasPrefix(a, "-"):
			pos = append(pos, a)
			i++
		default:
			// One flag: "-name=value" is a single token; "-name"
			// takes the next token as its value unless it is a bool
			// flag. Unknown names reach Parse as a single token,
			// which reports them (and -h) the standard way.
			n := 1
			name := strings.TrimLeft(a, "-")
			if f := fs.Lookup(name); f != nil && !strings.Contains(a, "=") {
				if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
					n = 2
				}
			}
			if err := fs.Parse(args[i:min(i+n, len(args))]); err != nil {
				return nil, err
			}
			i += n
		}
	}
	return pos, nil
}

// flagExit maps a flag-parsing error to an exit status: -h/-help
// is a request that was served (0), anything else a usage error (2).
func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// readInput reads the single optional positional input (default
// stdin).
func readInput(pos []string) ([]byte, error) {
	if len(pos) == 0 || pos[0] == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(pos[0])
}

// writeOutput writes data to path, or stdout when path is empty,
// reporting a failure as subcommand cmd's.
func writeOutput(cmd, path string, data []byte) int {
	var err error
	if path == "" {
		_, err = stdout.Write(data)
	} else {
		err = durable.SaveFile(path, data, 0o644) // an earlier output survives a failed write
	}
	if err != nil {
		fmt.Fprintf(stderr, "pica %s: write: %v\n", cmd, err)
		return 1
	}
	return 0
}

// loadSource is the shared prologue of the subcommands that read one
// input: parse args against fs plus the single optional input
// positional, and read it. Callers define their own flags on fs
// first. A non-zero rc is the exit code of an error already reported
// under "pica <cmd>:".
func loadSource(cmd string, fs *flag.FlagSet, args []string) (src []byte, rc int) {
	pos, err := parseMixed(fs, args)
	if err != nil {
		return nil, flagExit(err)
	}
	if len(pos) > 1 {
		fmt.Fprintf(stderr, "pica %s: at most one input file (default stdin)\n", cmd)
		return nil, 2
	}
	if src, err = readInput(pos); err != nil {
		fmt.Fprintf(stderr, "pica %s: %v\n", cmd, err)
		return nil, 1
	}
	return src, 0
}

// loadDoc is loadSource for the subcommands that consume a source
// document: it also parses it. A nil doc means the error has been
// reported and rc is the exit code.
func loadDoc(cmd string, fs *flag.FlagSet, args []string) (doc *pica.Doc, rc int) {
	src, rc := loadSource(cmd, fs, args)
	if rc != 0 {
		return nil, rc
	}
	doc, err := pica.Parse(string(src))
	if err != nil {
		fmt.Fprintf(stderr, "pica %s: %v\n", cmd, err)
		return nil, 1
	}
	return doc, 0
}

// ── text ────────────────────────────────────────────────────────────

func textCmd(args []string) int {
	fs := newFlags("text")
	out := fs.String("o", "", "output file (default stdout)")
	doc, rc := loadDoc("text", fs, args)
	if doc == nil {
		return rc
	}
	return writeOutput("text", *out, []byte(doc.Text()))
}

// ── render ──────────────────────────────────────────────────────────

func renderCmd(args []string) int {
	fs := newFlags("render")
	useTxtar := fs.Bool("txtar", false, "parse data as a txtar archive (*.rec and *.data, or data.fact, + *.txt content members)")
	useFact := fs.Bool("fact", false, "parse data as FACT (implied by a .fact data filename)")
	out := fs.String("o", "", "output file (default stdout)")
	pos, err := parseMixed(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if len(pos) != 2 {
		fmt.Fprintln(stderr, "pica render: need <template> <data>")
		return 2
	}
	tmplPath := pos[0]

	tmplBytes, err := os.ReadFile(tmplPath)
	if err != nil {
		fmt.Fprintf(stderr, "pica render: read template: %v\n", err)
		return 1
	}
	dataBytes, err := readInput(pos[1:])
	if err != nil {
		fmt.Fprintf(stderr, "pica render: read data: %v\n", err)
		return 1
	}

	var data any
	switch {
	case *useTxtar:
		data, err = parseTxtar(dataBytes)
	case *useFact || strings.HasSuffix(pos[1], ".fact"):
		data, err = bindFacts(dataBytes)
	case strings.HasSuffix(pos[1], ".data"):
		name := schemaOf(pos[1])
		var schema []byte
		if schema, err = os.ReadFile(name); err == nil {
			data, err = bindRec([]rec.File{{Name: name, Text: string(schema)}}, []rec.File{{Name: pos[1], Text: string(dataBytes)}})
		}
	default:
		err = json.Unmarshal(dataBytes, &data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "pica render: parse data: %v\n", err)
		return 1
	}

	src, err := desk.Render(tmplPath, string(tmplBytes), data, desk.Blank)
	if err != nil {
		fmt.Fprintf(stderr, "pica render: %v\n", err)
		return 1
	}
	return writeOutput("render", *out, src)
}

// bindFacts parses, validates, and binds a FACT document into
// template data. All three stages are loud: a malformed line, a bad
// value, a dangling ref, or a duplicate key fails the render. Every
// error names data.fact, once.
func bindFacts(src []byte) (map[string]any, error) {
	facts, errs := fact.Parse(src)
	errs = append(errs, fact.Validate(facts)...)
	if len(errs) > 0 {
		msgs := make([]string, len(errs))
		for i, e := range errs {
			msgs[i] = e.Error()
		}
		return nil, errors.New("data.fact: " + strings.Join(msgs, "; "))
	}
	data, err := fact.Bind(facts)
	if err != nil {
		return nil, fmt.Errorf("data.fact: %w", err)
	}
	return data, nil
}

// parseTxtar parses a txtar archive into a template data map. See
// the package comment for the member conventions: the records, or
// data.fact, are the data, and every .txt member is content injected as
// a string field named after the file.
func parseTxtar(data []byte) (map[string]any, error) {
	files := parseArchive(string(data))
	if len(files) == 0 {
		return nil, errors.New("txtar parse: empty archive")
	}

	content := map[string]string{}
	for _, f := range files {
		if key, ok := strings.CutSuffix(f.name, ".txt"); ok {
			if _, dup := content[key]; dup {
				return nil, fmt.Errorf("txtar: duplicate member %q", f.name)
			}
			content[key] = strings.TrimRight(f.data, " \t\r\n")
		}
	}
	out, err := archiveData(files)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, errors.New("txtar: no data: want .rec and .data members, or data.fact")
	}

	// Content members own their keys; the data may not also set them.
	for key, text := range content {
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("txtar: the data has %q but %s.txt is also present", key, key)
		}
		out[key] = text
	}
	return out, nil
}
