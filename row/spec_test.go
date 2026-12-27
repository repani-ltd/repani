package row

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestSpec: the reference row spec prints has every section an author
// needs, and the codes and type names it lists are the ones ROW.t tables.
func TestSpec(t *testing.T) {
	s := Spec()
	for _, h := range []string{"# Rows", "# Tags", "# Text", "# Errors", "# Go and JavaScript", "# CLI"} {
		if !strings.Contains(s, "\n"+h+"\n") {
			t.Errorf("spec has no %q section", h)
		}
	}
	std, err := os.ReadFile("ROW.t")
	if err != nil {
		t.Fatal(err)
	}
	table := func(re, in string) []string {
		var out []string
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(in, -1) {
			out = append(out, m[1])
		}
		slices.Sort(out)
		return out
	}
	if got, want := table(`(?m)^\t([RTVS]\d{3})  `, s), table(`(?m)^([RTVS]\d{3}) \|`, string(std)); len(want) < 24 || !slices.Equal(got, want) {
		t.Errorf("spec lists the codes %v, ROW.t %v", got, want)
	}
	if got, want := slices.Sorted(maps.Keys(readers)), table(`(?m)^(\w+) \| [^|\n]+ \| [^|\n]+$`, section(t, string(std), "## 6.5 Values")); !slices.Equal(got, want) {
		t.Errorf("the types read are %v, ROW.t's %v", got, want)
	}
	if strings.Contains(s, "lz4s") || strings.Contains(s, "compressed") {
		t.Error("spec still speaks of compression")
	}
}

// section is a section of a pica document, from its heading to the next.
func section(t *testing.T, doc, heading string) string {
	t.Helper()
	_, s, ok := strings.Cut(doc, "\n"+heading+"\n")
	if !ok {
		t.Fatalf("no section %q", heading)
	}
	s, _, _ = strings.Cut(s, "\n#")
	return s
}
