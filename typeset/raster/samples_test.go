package raster

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the samples' listings anew from their bytes")

// The samples are 23 whole boards, each in its bytes (.raster) and as a
// listing of what they say (.txt), for a reader in any language to be
// held to. The bytes are not written anew here, so a change that would
// read or write one differently fails.
func TestSamples(t *testing.T) {
	n := 0
	err := filepath.WalkDir("testdata/samples", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".raster" {
			return err
		}
		n++
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var r Reader
		if err := r.Read(b); err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		if again, err := r.Board().Append(nil); err != nil || !bytes.Equal(again, b) {
			t.Errorf("%s: written again is other bytes (%v)", path, err)
		}
		listing := strings.TrimSuffix(path, ".raster") + ".txt"
		if *update {
			return os.WriteFile(listing, []byte(list(r.Board())), 0o644)
		}
		want, err := os.ReadFile(listing)
		if err != nil {
			return err
		}
		if got := list(r.Board()); got != string(want) {
			t.Errorf("%s reads as\n%s\nwant\n%s", path, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 23 {
		t.Errorf("%d samples, want 23", n)
	}
}

// list says what a board holds: its header, then for each row its
// number, its role and what it shows between bars, and a line for each
// segment, its start and end, its colours, bold, and its target.
func list(b *Board) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%d rows of %d, %s, as of %d, valid for %d\n", len(b.Rows), b.Width, b.Language, b.AsOf, b.ValidFor)
	for i, r := range b.Rows {
		fmt.Fprintf(&out, "%d %s", i+1, r.Role)
		if r.Role != Rule {
			fmt.Fprintf(&out, " |%s|", b.Line(i))
		}
		out.WriteByte('\n')
		col := 0
		for _, s := range r.Segments {
			fmt.Fprintf(&out, "  %d %d %s on %s", col, col+s.Len(), s.FG, s.BG)
			if col += s.Len(); s.Bold {
				out.WriteString(" bold")
			}
			if s.Target != "" {
				out.WriteString(" " + s.Target)
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}
