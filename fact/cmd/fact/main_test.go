package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const doc = "b.y: str = \"two\"\na.x: int = 1\n"
const canonical = "a.x: int = 1\nb.y: str = \"two\"\n"

// exec runs the command in-process and returns exit code, stdout, stderr.
func exec(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"bogus"}, {"validate", "a", "b"}, {"fmt", "-nope"}} {
		if code, _, stderr := exec(t, "", args...); code != 2 || stderr == "" {
			t.Errorf("%v: exit %d, stderr %q; want 2 and a message", args, code, stderr)
		}
	}
	// -h is a served request, not a usage error.
	for _, args := range [][]string{{"fmt", "-h"}} {
		if code, _, stderr := exec(t, "", args...); code != 0 || stderr == "" {
			t.Errorf("%v: exit %d, stderr %q; want 0 and the flag usage", args, code, stderr)
		}
	}
}

func TestValidateFmtEncodeDecode(t *testing.T) {
	code, stdout, _ := exec(t, doc, "validate")
	if code != 0 || stdout != "ok: 2 facts\n" {
		t.Errorf("validate: exit %d, %q", code, stdout)
	}
	code, _, stderr := exec(t, "a.x: int = 1\na.x: int = 2\nnope\n", "validate")
	if code != 1 || !strings.Contains(stderr, "line 3: E001") || !strings.Contains(stderr, "line 2: E007") {
		t.Errorf("validate invalid: exit %d, stderr %q", code, stderr)
	}
	if code, stdout, _ := exec(t, doc, "fmt"); code != 0 || stdout != canonical {
		t.Errorf("fmt: exit %d, %q", code, stdout)
	}
	code, enc, _ := exec(t, doc, "encode")
	if code != 0 || !strings.Contains(enc, `"key": "a.x"`) {
		t.Errorf("encode: exit %d, %q", code, enc)
	}
	if code, stdout, _ := exec(t, enc, "decode"); code != 0 || stdout != canonical {
		t.Errorf("decode: exit %d, %q", code, stdout)
	}
	if code, _, stderr := exec(t, `[{"key":"a","type":"ref(p)","value":"p:q"}]`, "decode"); code != 1 || !strings.Contains(stderr, "E008") {
		t.Errorf("decode invalid: exit %d, stderr %q", code, stderr)
	}
}

// TestFmtLink: fmt -w writes the file a link names, and leaves the link.
func TestFmtLink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.fact"), filepath.Join(dir, "link.fact")
	if err := os.WriteFile(real, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.fact", link); err != nil {
		t.Skip(err)
	}
	if code, _, stderr := exec(t, "", "fmt", "-w", link); code != 0 {
		t.Fatalf("fmt -w: exit %d, %q", code, stderr)
	}
	if to, err := os.Readlink(link); err != nil || to != "real.fact" {
		t.Errorf("the link is %q, %v", to, err)
	}
	if b, _ := os.ReadFile(real); string(b) != canonical {
		t.Errorf("the file it names holds %q", b)
	}
}

func TestFmtWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.fact")
	os.WriteFile(path, []byte(doc), 0o644)
	if code, stdout, stderr := exec(t, "", "fmt", "-w", path); code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("fmt -w: exit %d, out %q, err %q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(path); string(got) != canonical {
		t.Errorf("file after fmt -w:\n%s", got)
	}
	// The file is replaced whole, keeping its mode, and nothing is left
	// beside it.
	if runtime.GOOS != "windows" {
		os.WriteFile(path, []byte(doc), 0o600)
		os.Chmod(path, 0o600)
		exec(t, "", "fmt", "-w", path)
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("mode after fmt -w: %v, %v; want 0600 kept", fi.Mode().Perm(), err)
		}
	}
	if ents, _ := os.ReadDir(filepath.Dir(path)); len(ents) != 1 {
		t.Errorf("directory after fmt -w holds %d files, want 1", len(ents))
	}
	if _, _, stderr := exec(t, "", "fmt", "-w", filepath.Join(t.TempDir(), "missing.fact")); !strings.HasPrefix(stderr, "fact: ") {
		t.Errorf("missing file: stderr %q", stderr)
	}
}

// Input-free commands must not touch stdin: a reader that blocks
// (here: one that fails loudly) proves spec/help dispatch before
// the input read. Regression for the 2026-08-20 hang.
func TestInputFreeCommandsIgnoreStdin(t *testing.T) {
	for _, args := range [][]string{{"spec"}, {"-h"}, {"help"}, {"nonsense"}} {
		var out, errb bytes.Buffer
		rc := run(args, failingReader{}, &out, &errb)
		if args[0] == "spec" || args[0] == "-h" || args[0] == "help" {
			if rc != 0 {
				t.Errorf("%v: rc=%d, stderr=%s", args, rc, errb.String())
			}
		} else if rc != 2 {
			t.Errorf("%v: rc=%d, want 2 (usage)", args, rc)
		}
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	panic("input-free command read stdin")
}
