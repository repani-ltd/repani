package pica

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCurled(t *testing.T) {
	for s, want := range map[string]string{
		`Last year's honey, o'clock.`:        `Last year’s honey, o’clock.`,
		`She said "no" and "not 'yes'".`:     `She said “no” and “not ‘yes’”.`,
		`("quoted"), _"stressed"_, "_x_"`:    `(“quoted”), _“stressed”_, “_x_”`,
		`the '90s and 'twas the dogs`:        `the ’90s and ’twas the dogs`,
		`the dogs' bowls`:                    `the dogs’ bowls`,
		`5'10" tall, a 27" screen`:           `5'10" tall, a 27" screen`,
		`padded ("10" after "9"), v1's`:      `padded (“10” after “9”), v1’s`,
		"`str = \"x\"` is \"x\", it's `a'b`": "`str = \"x\"` is “x”, it’s `a'b`",
		"a lone ` and \"so\"":                "a lone ` and “so”",
		`"" is a label`:                      `“” is a label`,
		`"one paragraph of a speech`:         `“one paragraph of a speech`,
		`a—"b" -- "c"`:                       `a—“b” -- “c”`,
		`Είπε "ναι"`:                         `Είπε “ναι”`,
		`“typed” as ’tis`:                    `“typed” as ’tis`,
		`" ' "`:                              `” ’ ”`,
	} {
		if got := curled(s); got != want {
			t.Errorf("curled(%q)\n got %q\nwant %q", s, got, want)
		}
	}
}

func FuzzCurled(f *testing.F) {
	for _, s := range []string{`a "b" 'c'`, "`'` '", `_"x"_ 5'`, `"_a_"_b_`} {
		f.Add(s)
	}
	straight := strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'")
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) || straight.Replace(s) != s {
			t.Skip()
		}
		got := curled(s)
		if straight.Replace(got) != s {
			t.Errorf("curled(%q) = %q: more than the marks changed", s, got)
		}
		// The emphasis of the typed text is the emphasis of the curled.
		a, b := emphSegments(s), emphSegments(got)
		if len(a) != len(b) {
			t.Fatalf("%q: %d runs, curled %d", s, len(a), len(b))
		}
		for i := range a {
			if a[i].Emph != b[i].Emph {
				t.Errorf("%q: run %d changed its face", s, i)
			}
		}
	})
}
