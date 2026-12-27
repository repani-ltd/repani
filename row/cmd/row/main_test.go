package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runText(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errs strings.Builder
	code := run(args, strings.NewReader(stdin), &out, &errs)
	return code, out.String(), errs.String()
}

func TestEncodeDecode(t *testing.T) {
	code, out, errs := runText(t, "0: str = \"EUR\"\n1: dec = 90.00\n", "encode")
	// 90.00 is mantissa 9000, zigzag 18000: past 16511, so three varint
	// bytes, 80 8b 50 (((0+1)*128 + 11 + 1)*128 + 0x50 = 18000).
	if code != 0 || out != "0203455552d2808b50\n" {
		t.Fatalf("encode = %d %q %q", code, out, errs)
	}
	code, out, errs = runText(t, out, "decode")
	if code != 0 || out != "0: str = \"EUR\"\n1: dec = 90.00\n" {
		t.Errorf("decode = %d %q %q", code, out, errs)
	}
	if code, _, errs := runText(t, "0: int = abc\n", "encode"); code != 1 || !strings.HasPrefix(errs, "stdin:1: T004 at 0") {
		t.Errorf("bad encode = %d %q", code, errs)
	}
}

// TestDecodeLines: hex in lines, as xxd -p prints a long row's.
func TestDecodeLines(t *testing.T) {
	if code, out, errs := runText(t, "0203455552\nd2808b50\n", "decode"); code != 0 || out != "0: str = \"EUR\"\n1: dec = 90.00\n" {
		t.Errorf("decode = %d %q %q", code, out, errs)
	}
}

// TestFiles: check and fmt take several files, and stdin for none or -,
// going on past a bad one; -w is for files alone.
func TestFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	good, bad := write("good.row", "0: int = 1\n"), write("bad.row", "0: int = x\n")
	crlf := write("crlf.row", "\r\n\"k\": row\r\n\"k\" 0: int = 2\r\n")
	code, out, errs := runText(t, "", "check", bad, filepath.Join(dir, "none.row"), crlf, good)
	want := bad + ":1: T004 at 0: \"x\" is not an int\n" + crlf + ": valid, not canonical (row fmt -w " + crlf + ")\n"
	if code != 1 || out != want || !strings.Contains(errs, "none.row") {
		t.Errorf("check = %d\n%s%s\nwant\n%s", code, out, errs, want)
	}
	if code, out, errs := runText(t, "0: int = +3\n", "fmt", good, "-", bad); code != 1 || out != "0: int = 1\n0: int = 3\n" || !strings.HasPrefix(errs, bad+":1: T004") {
		t.Errorf("fmt = %d %q %q", code, out, errs)
	}
	if code, out, _ := runText(t, "0: int = +3\n", "check"); code != 0 || out != "stdin: valid, not canonical (row fmt)\n" {
		t.Errorf("check of stdin = %d %q", code, out)
	}
	if code, _, errs := runText(t, "", "fmt", "-w", good, crlf); code != 0 || errs != "" {
		t.Errorf("fmt -w = %d %q", code, errs)
	}
	if b, _ := os.ReadFile(crlf); string(b) != "\"k\": row\n\"k\" 0: int = 2\n" {
		t.Errorf("fmt -w wrote %q", b)
	}
	for _, args := range [][]string{{"fmt", "-w"}, {"fmt", "-w", good, "-"}, {"fmt", "-l", good}, {"check", "-w", good}} {
		if code, out, errs := runText(t, "0: int = 1\n", args...); code != 2 || out != "" || errs == "" {
			t.Errorf("%v = %d %q %q, want 2", args, code, out, errs)
		}
	}
}

// TestFmtLink: fmt -w writes the file a link names, and leaves the link.
func TestFmtLink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.row"), filepath.Join(dir, "link.row")
	if err := os.WriteFile(real, []byte("0: int = +4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.row", link); err != nil {
		t.Skip(err)
	}
	if code, _, errs := runText(t, "", "fmt", "-w", link); code != 0 || errs != "" {
		t.Errorf("fmt -w of a link = %d %q", code, errs)
	}
	if to, err := os.Readlink(link); err != nil || to != "real.row" {
		t.Errorf("fmt -w made the link %q, %v", to, err)
	}
	if b, _ := os.ReadFile(real); string(b) != "0: int = 4\n" {
		t.Errorf("fmt -w left the file a link names as %q", b)
	}
}

func TestCheckAndFmt(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x.row")
	os.WriteFile(f, []byte("1: int = +7\n0: str = \"a\"\n"), 0o644)
	if code, out, _ := runText(t, "", "check", f); code != 0 || !strings.Contains(out, "not canonical") {
		t.Errorf("check = %d %q", code, out)
	}
	if code, out, _ := runText(t, "", "fmt", f); code != 0 || out != "0: str = \"a\"\n1: int = 7\n" {
		t.Errorf("fmt = %d %q", code, out)
	}
	if code, _, errs := runText(t, "", "fmt", "-w", f); code != 0 || errs != "" {
		t.Fatalf("fmt -w = %d %q", code, errs)
	}
	if code, out, _ := runText(t, "", "check", f); code != 0 || out != "" {
		t.Errorf("check after fmt -w = %d %q", code, out)
	}
	os.WriteFile(f, []byte("\"k\" 0: int = 1\n0: int = 2\n"), 0o644)
	if code, out, _ := runText(t, "", "check", f); code != 1 || !strings.Contains(out, ":2: T007") {
		t.Errorf("check mixed = %d %q", code, out)
	}
}
