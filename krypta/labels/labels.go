// Package labels reads which krypta labels a module's source uses, for
// tests: a module's specification lists its labels, and Check holds the
// two to each other. No program links it.
package labels

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// path is krypta's import path.
const path = "repani.com/krypta"

// adds are the purposes a call takes besides those it is given: krypta's
// own, for its two encryptions.
var adds = map[string][]string{
	"seal": {"nonc", "encr"}, "open": {"nonc", "encr"},
	"sealsiv": {"auth", "strm"}, "opensiv": {"auth", "strm"},
	"derive": nil,
}

// jsCall is a call of krypta.js, which is imported as krypta.
var jsCall = regexp.MustCompile(`\bkrypta\.(derive|seal|open|sealSIV|openSIV)\(\s*([^,)]*)(?:,\s*([^,)]*))?`)

// In answers the labels the Go and JavaScript under dir use, sorted, each
// once. Tests are not read, nor a directory named testdata or starting
// with a dot. A label must be written in its call, as two string
// literals; one that is not is an error.
func In(dir string) ([]string, error) {
	found := map[string]bool{}
	add := func(at, call, protocol, purpose string) error {
		p, err := strconv.Unquote(protocol)
		if err != nil {
			return fmt.Errorf("%s: the protocol is not written in the call", at)
		}
		call = strings.ToLower(call)
		for _, u := range adds[call] {
			found[p+"-"+u] = true
		}
		if call == "derive" {
			u, err := strconv.Unquote(purpose)
			if err != nil {
				return fmt.Errorf("%s: the purpose is not written in the call", at)
			}
			found[p+"-"+u] = true
		}
		return nil
	}
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		name := d.Name()
		switch {
		case err != nil:
			return err
		case d.IsDir():
			if file != dir && (name == "testdata" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
		case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"):
			return inGo(file, add)
		case strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, "_test.js"):
			b, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for _, m := range jsCall.FindAllStringSubmatch(string(b), -1) {
				if err := add(file, m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[3])); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var all []string
	for l := range found {
		all = append(all, l)
	}
	slices.Sort(all)
	return all, nil
}

func inGo(file string, add func(at, call, protocol, purpose string) error) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		return err
	}
	name := ""
	for _, im := range f.Imports {
		if im.Path.Value == strconv.Quote(path) {
			name = "krypta"
			if im.Name != nil {
				name = im.Name.Name
			}
		}
	}
	if name == "" {
		return nil
	}
	literal := func(args []ast.Expr, i int) string {
		if i < len(args) {
			if l, ok := args[i].(*ast.BasicLit); ok && l.Kind == token.STRING {
				return l.Value
			}
		}
		return ""
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || err != nil {
			return err == nil
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != name {
			return true
		}
		if _, ok := adds[strings.ToLower(sel.Sel.Name)]; ok {
			err = add(fset.Position(call.Pos()).String(), sel.Sel.Name, literal(call.Args, 0), literal(call.Args, 1))
		}
		return true
	})
	return err
}

// Check fails t unless the labels used under dir are those doc names: of
// every protocol the code uses, exactly the same ones.
func Check(t testing.TB, dir, doc string) {
	t.Helper()
	used, err := In(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(used) == 0 {
		t.Fatalf("no krypta label under %s", dir)
	}
	b, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, l := range regexp.MustCompile(`\b[a-z0-9]{4}-[a-z0-9]{4}\b`).FindAllString(string(b), -1) {
		if slices.ContainsFunc(used, func(u string) bool { return u[:5] == l[:5] }) {
			listed = append(listed, l)
		}
	}
	slices.Sort(listed)
	listed = slices.Compact(listed)
	if !slices.Equal(used, listed) {
		t.Errorf("the code uses the labels %q; %s lists %q", used, doc, listed)
	}
}
