package rec

import (
	"strings"
	"testing"
)

// TestSpec: the reference rec spec prints has every section an author
// needs, and its examples are a schema Parse reads.
func TestSpec(t *testing.T) {
	s := Spec()
	for _, h := range []string{"# Files", "# Grammar", "# Types and constraints", "# Keys", "# Holding", "# Checks", "# Data files", "# The rec CLI"} {
		if !strings.Contains(s, "\n"+h+"\n") {
			t.Errorf("spec has no %q section", h)
		}
	}
	// the two schemas it shows, from their first line to a blank one
	for _, first := range []string{"\t# named types", "\tiso  "} {
		i := strings.Index(s, "\n"+first)
		if i < 0 {
			t.Errorf("spec has no example starting %q", first)
			continue
		}
		block, _, _ := strings.Cut(s[i+1:], "\n\n")
		var text strings.Builder
		for _, l := range strings.Split(block, "\n") {
			text.WriteString(strings.TrimPrefix(l, "\t") + "\n")
		}
		if _, err := Parse(File{Name: "spec", Text: text.String()}); err != nil {
			t.Errorf("the example starting %q: %v", first, err)
		}
	}
	// the .data file it shows reads by the schema shown beneath it
	shown := func(first string) string {
		i := strings.Index(s, "\n\t"+first)
		if i < 0 {
			t.Fatalf("spec has no example starting %q", first)
		}
		j := strings.Index(s[i:], "\n\n"+map[bool]string{true: "read by", false: "Values"}[first[0] == '#'])
		return strings.ReplaceAll(s[i+1:i+j], "\t", "")
	}
	if sch, err := Parse(File{Name: "spec", Text: shown("request  makers")}); err != nil {
		t.Error(err)
	} else if recs, err := sch.Data(File{Name: "spec", Text: shown("# who may")}); err != nil || len(recs) != 2 {
		t.Errorf("the .data example: %d records, %v", len(recs), err)
	}
	// what explains the design stays in REC.t
	for _, w := range []string{"C11", "Open", "A SCHEMA ONLY GROWS"} {
		if strings.Contains(s, w) {
			t.Errorf("spec speaks of %q, which is REC.t's", w)
		}
	}
}
