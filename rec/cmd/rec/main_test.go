package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const schema = `entry = str /[0-9]{4}/
item    kind:str in ("approve" "ack")      at item/{id:entry}    once
verdict pass:bool                          at verdict/{item:entry} once
        check Approvable: item[item].kind == "approve"
`

const item = `"item/0001": row
"item/0001" 0: str = "item"
"item/0001" 1: str = "approve"
`

const verdict = `"verdict/0001": row
"verdict/0001" 0: str = "verdict"
"verdict/0001" 1: bool = true
`

// TestCheck: a .row file is judged against its schema and the records
// given with it, and nothing else; every error names its file and line.
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	s := put("s.rec", schema)
	cases := []struct {
		name  string
		args  []string
		code  int
		wants []string
	}{
		{"schema alone", []string{"check", s}, 0, nil},
		{"lookup found in another file", []string{"check", s, put("i.row", item), put("v.row", verdict)}, 0, nil},
		{"lookup found in the same file", []string{"check", s, put("iv.row", verdict+item)}, 0, nil},
		{"lookup finds nothing", []string{"check", s, put("v2.row", verdict)}, 1, []string{"v2.row:1: verdict/0001:", "Approvable"}},
		{"a field out of its domain", []string{"check", s, put("k.row", strings.Replace(item, "approve", "maybe", 1))}, 1, []string{"k.row:1: item/0001:"}},
		{"a row that is no ROW text", []string{"check", s, put("t.row", `"a": row`+"\n"+`"a" 0: int = x`+"\n")}, 1, []string{"t.row:2: T004"}},
		{"a schema error", []string{"check", put("b.rec", "r a:str in nope at r/{a}\n")}, 1, []string{"b.rec:1: "}},
		{".data", []string{"check", s, put("v.data", "verdict 0001\n  pass true\n"), put("i.data", "item 0001\n  kind approve\n")}, 0, nil},
		{".data at fault", []string{"check", s, put("b.data", "verdict 0001\n  pass yes\nitem 0001\n  kind maybe\n")}, 1, []string{"b.data:2: pass:", "b.data:4: item.kind: maybe"}},
		{".data beside .row", []string{"check", s, put("c.data", ""), put("c.row", item)}, 2, nil},
		{"no schema", []string{"check", put("only.row", item)}, 2, nil},
		{"no file of records", []string{"check", s, put("x.txt", "")}, 2, nil},
		{"no file", []string{"check"}, 2, nil},
	}
	for _, c := range cases {
		var out, errs strings.Builder
		code := run(c.args, &out, &errs)
		if code != c.code {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.name, code, c.code, out.String(), errs.String())
		}
		for _, w := range c.wants {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%s: output %q has no %q", c.name, out.String(), w)
			}
		}
	}
}
