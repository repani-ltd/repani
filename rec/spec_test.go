package rec

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"repani.com/row"
)

// The reference is all an author reads, so what it shows is what the
// code does: each test here takes its examples from the text itself.

// TestSpec: the reference rec spec prints has every section an author
// needs, and nothing that explains the design.
func TestSpec(t *testing.T) {
	s := Spec()
	for _, h := range []string{"A schema and its data", "Data files", "Values", "Schemas", "Keys", "Parts of a record", "Checks",
		"Records in the schema", "Stored rows", "Grammar", "The rec CLI", "Go and JavaScript"} {
		if !strings.Contains(s, "\n# "+h+"\n") {
			t.Errorf("spec has no %q section", h)
		}
	}
	for _, w := range []string{"C11", "Open", "A SCHEMA ONLY GROWS"} {
		if strings.Contains(s, w) {
			t.Errorf("spec speaks of %q, which is REC.t's", w)
		}
	}
}

// example is the one in the reference that begins with first, as a file
// would hold it: its lines up to the prose after it.
func example(t *testing.T, first string) string {
	t.Helper()
	_, rest, ok := strings.Cut(Spec(), "\n\t"+first)
	if !ok {
		t.Fatalf("spec has no example that begins %q", first)
	}
	var out []string
	for i, l := range strings.Split(first+rest, "\n") {
		if i > 0 && l != "" && l[0] != '\t' {
			break
		}
		out = append(out, strings.TrimPrefix(l, "\t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

// schemaOf is the schema that some text is, as the reference says.
func schemaOf(t *testing.T, parts ...string) *Schema {
	t.Helper()
	s, err := Parse(File{Name: "spec.rec", Text: strings.Join(parts, "\n")})
	if err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(parts, "\n"))
	}
	return s
}

func TestSpecExamples(t *testing.T) {
	shop, data := example(t, "# named types"), example(t, "shop\n")
	recs, err := schemaOf(t, shop).Data(File{Name: "shop.data", Text: data})
	if err != nil || len(recs) != 3 {
		t.Fatalf("shop.data: %d records, %v", len(recs), err)
	}
	if f := recs[2].Rec.Fields; recs[2].Key != "item/lamp-2" || f["id"] != "lamp-2" || !reflect.DeepEqual(f["tags"], []any{}) {
		t.Errorf("%s: %#v", recs[2].Key, f)
	}
	// the Go that reads them is compiled and run, word for word
	src, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if code := example(t, "schema, err := rec.Parse"); !strings.Contains(strings.ReplaceAll(string(src), "\n\t", "\n"), code) {
		t.Errorf("example_test.go does not hold the Go it shows:\n%s", code)
	}

	parts := example(t, "order 1001")
	if recs, err := schemaOf(t, shop, example(t, "order  placed")).Data(File{Name: "shop.data", Text: data}, File{Name: "orders.data", Text: parts}); err != nil || len(recs) != 5 {
		t.Errorf("orders.data: %d records, %v", len(recs), err)
	}
	iso := example(t, "iso  code")
	schemaOf(t, iso, example(t, "price_in(cur)"))
	schemaOf(t, iso, example(t, "entry "))
	schemaOf(t, shop, "t  opens:time closes:time since:date until:date? price:dec stock:int fee:int tags:[tag:str] shares:[share:dec] name:str web:str? maker:code in maker  at t/{id:str}",
		"  "+strings.ReplaceAll(example(t, "check Hours: opens < closes\n\tcheck Until"), "\n", "\n  "))

	// each field, rule and key it lists, up to what it says of them
	for first, as := range map[string]string{"stock:int ": "t  %s  at t", "str /[A-Z]{3}/ ": "t  f:%s  at t", "at shop ": "t  n:int  %s"} {
		for l := range strings.Lines(example(t, first)) {
			what, _, _ := strings.Cut(strings.TrimSpace(l), "  ")
			schemaOf(t, shop, fmt.Sprintf(as, what))
		}
	}
}

// TestSpecValues: the table of values has every base type, and what it
// writes reads, as ROW's own reader has it, to the Go type it names. A
// schema takes the same text: after != of any type, and as a bound of the
// types that have them.
func TestSpecValues(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(example(t, "type  what it is")), "\n")
	written, inGo := strings.Index(lines[0], "written"), strings.Index(lines[0], "in Go")
	seen := map[string]bool{}
	for _, l := range lines[1:] {
		typ, _, _ := strings.Cut(l, " ")
		seen[typ] = true
		s := schemaOf(t, "t  f:"+typ+"  at t")
		for _, v := range strings.Split(strings.TrimSpace(l[written:inGo]), "  ") {
			recs, err := s.Data(File{Name: "t.data", Text: "t\n  f " + v})
			if err != nil {
				t.Error(err)
				continue
			}
			got := recs[0].Rec.Fields["f"]
			if name := strings.ReplaceAll(fmt.Sprintf("%T", got), "uint8", "byte"); name != l[inGo:] {
				t.Errorf("%s %s is a %s in Go, not a %s", typ, v, name, l[inGo:])
			}
			lit := v
			if typ == "str" && v[0] != '"' {
				lit = `"` + v + `"`
			}
			if same, err := row.ParseValue(typ, lit); err != nil || !reflect.DeepEqual(got, same) {
				t.Errorf("%s %s: %v, and by ROW %v %v", typ, v, got, same, err)
			}
			_, err = schemaOf(t, "t  f:"+typ+" >= "+lit+" <= "+lit+"  at t").Data(File{Name: "t.data", Text: "t\n  f " + v})
			if bounded := typ != "bool" && typ != "bin"; bounded != (err == nil) {
				t.Errorf("%s has bounds, %t: %v", typ, bounded, err)
			}
			_, err = schemaOf(t, "t  f:"+typ+" != "+lit+"  at t").Data(File{Name: "t.data", Text: "t\n  f " + v})
			if !strings.Contains(errText(err), " is not != ") {
				t.Errorf("%s != %s, of %s itself: %v", typ, lit, v, err)
			}
		}
	}
	if !maps.Equal(seen, bases) {
		t.Errorf("the table has %v, and the base types are %v", seen, bases)
	}
}
