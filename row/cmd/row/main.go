// Command row checks, formats, encodes and decodes ROW typed rows;
// row spec prints the reference (package repani.com/row).
//
//	row check [FILE...]      validate texts, labelled or not; warn if not canonical
//	row fmt [-w] [FILE...]   print the canonical texts (-w: rewrite the files)
//	row encode               a one-row text on stdin to hex
//	row decode               hex on stdin to the canonical text
//	row spec                 the reference
//
// check and fmt read stdin when no FILE is named, or for a FILE of -.
//
// Exit codes: 0 ok, 1 invalid input, 2 usage.
package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"repani.com/durable"
	"repani.com/row"
)

const usage = `usage: row check [FILE...]      validate texts, labelled or not; warn if not canonical
       row fmt [-w] [FILE...]   print the canonical texts (-w: rewrite the files)
       row encode               a one-row text on stdin to hex
       row decode               hex on stdin to the canonical text
       row spec                 the reference
       row help                 this text
check and fmt read stdin when no FILE is named, or for a FILE of -.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	misused := func() int {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) == 0 {
		return misused()
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "check", "fmt":
		write := cmd == "fmt" && len(args) > 0 && args[0] == "-w"
		if write {
			args = args[1:]
		}
		if len(args) == 0 {
			args = []string{"-"}
		}
		if slices.ContainsFunc(args, func(a string) bool { return a != "-" && strings.HasPrefix(a, "-") }) {
			return misused()
		}
		if write && slices.Contains(args, "-") {
			fmt.Fprintln(stderr, "row fmt: -w wants files, not stdin")
			return 2
		}
		code := 0
		for _, name := range args {
			text, err := read(name, stdin)
			switch {
			case err != nil:
				fmt.Fprintln(stderr, "row:", err)
				code = 1
			case cmd == "check":
				code = max(code, check(name, text, stdout))
			default:
				code = max(code, format(name, text, write, stdout, stderr))
			}
		}
		return code
	case "encode":
		text, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, "row:", err)
			return 1
		}
		r, err := row.Parse(string(text))
		if err == nil {
			var b []byte
			if b, err = row.Encode(r); err == nil {
				fmt.Fprintln(stdout, hex.EncodeToString(b))
				return 0
			}
		}
		report(stderr, "-", err)
		return 1
	case "decode":
		in, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, "row:", err)
			return 1
		}
		// a long row's hex comes in lines (xxd -p)
		b, err := hex.DecodeString(strings.Join(strings.Fields(string(in)), ""))
		if err != nil {
			fmt.Fprintln(stderr, "row: stdin is not hex:", err)
			return 1
		}
		r, err := row.Decode(b)
		if err == nil {
			var s string
			if s, err = row.Format(r); err == nil {
				fmt.Fprint(stdout, s)
				return 0
			}
		}
		report(stderr, "-", err)
		return 1
	case "spec":
		fmt.Fprint(stdout, row.Spec())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "row: unknown command %q\n\n%s", cmd, usage)
	return 2
}

// read is the text of the file named, or for - stdin's.
func read(name string, stdin io.Reader) (string, error) {
	if name == "-" {
		b, err := io.ReadAll(stdin)
		return string(b), err
	}
	b, err := os.ReadFile(name)
	return string(b), err
}

// canonical parses text, labelled when its first line is, and returns
// its canonical text.
func canonical(text string) (string, error) {
	if strings.HasPrefix(strings.TrimLeft(text, " \t\r\n"), `"`) {
		rows, err := row.ParseLabeled(text)
		if err != nil {
			return "", err
		}
		return row.FormatLabeled(rows)
	}
	r, err := row.Parse(text)
	if err != nil {
		return "", err
	}
	return row.Format(r)
}

func check(name, text string, w io.Writer) int {
	c, err := canonical(text)
	if err != nil {
		report(w, name, err)
		return 1
	}
	switch {
	case c == text:
	case name == "-":
		fmt.Fprintln(w, "stdin: valid, not canonical (row fmt)")
	default:
		fmt.Fprintf(w, "%s: valid, not canonical (row fmt -w %s)\n", name, name)
	}
	return 0
}

func format(name, text string, write bool, stdout, stderr io.Writer) int {
	c, err := canonical(text)
	if err != nil {
		report(stderr, name, err)
		return 1
	}
	if !write {
		fmt.Fprint(stdout, c)
		return 0
	}
	if c == text {
		return 0
	}
	info, err := os.Stat(name)
	if err == nil {
		err = durable.SaveFile(name, []byte(c), info.Mode().Perm())
	}
	if err != nil {
		fmt.Fprintln(stderr, "row:", err)
		return 1
	}
	return 0
}

// report writes an error as NAME:LINE: CODE message (NAME: for one
// with no line).
func report(w io.Writer, name string, err error) {
	if name == "-" {
		name = "stdin"
	}
	var e *row.Error
	if errors.As(err, &e) && e.Line > 0 {
		name = fmt.Sprintf("%s:%d", name, e.Line)
		said := *e // the line is said once
		said.Line = 0
		err = &said
	}
	fmt.Fprintf(w, "%s: %s\n", name, strings.TrimPrefix(err.Error(), "row: "))
}
