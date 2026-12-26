package labels

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestIn(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.go", `package a
import k "repani.com/krypta"
func f() { k.Derive("aaaa", "name", nil, nil); k.Seal("bbbb", key, nil, nil); k.Random(b) }`)
	write(t, dir, "a_test.go", `package a
import "repani.com/krypta"
func g() { krypta.Derive("aaaa", "test", nil, nil) }`)
	write(t, dir, "other.go", `package a
import "example.com/krypta"
func h() { krypta.Derive("aaaa", "none", nil, nil) }`)
	write(t, dir, "a.js", `import * as krypta from "/krypta.js";
const x = krypta.derive("cccc", "taps", data, 16), y = krypta.sealSIV("dddd", key, h, v), z = krypta.random(8);`)
	got, err := In(dir)
	want := []string{"aaaa-name", "bbbb-encr", "bbbb-nonc", "cccc-taps", "dddd-auth", "dddd-strm"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q, %v; want %q", got, err, want)
	}
	write(t, dir, "doc.t", "aaaa-name bbbb-encr bbbb-nonc cccc-taps dddd-auth dddd-strm, and a well-made aside")
	Check(t, dir, filepath.Join(dir, "doc.t"))
}

// A label that cannot be read from its call is refused.
func TestNotWritten(t *testing.T) {
	for name, text := range map[string]string{
		"a.go": "package a\nimport \"repani.com/krypta\"\nfunc f() { krypta.Derive(protocol, \"name\", nil, nil) }",
		"b.go": "package a\nimport \"repani.com/krypta\"\nfunc f() { krypta.Derive(\"aaaa\", purpose, nil, nil) }",
		"c.js": "krypta.derive(\"aaaa\", purpose, data, 16);",
		"d.js": "krypta.seal(protocol, key, header, message);",
	} {
		dir := t.TempDir()
		write(t, dir, name, text)
		if got, err := In(dir); err == nil {
			t.Errorf("%s: read as %q", name, got)
		}
	}
}
