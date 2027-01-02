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

// The samples are 23 whole pages, each in its bytes (.raster) and as a
// listing of what they say (.txt), for a reader in any language to be
// held to. The bytes are never written anew: they are what the format
// was when they were made, so a change that would read or write one
// differently fails here.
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
		recs, err := Decode(b)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		var p Page
		if err := p.Apply(recs...); err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		if again, err := Append(nil, p.Records()...); err != nil || !bytes.Equal(again, b) {
			t.Errorf("%s: encodes to other bytes (%v)", path, err)
		}
		listing := strings.TrimSuffix(path, ".raster") + ".txt"
		if *update {
			return os.WriteFile(listing, []byte(list(&p)), 0o644)
		}
		want, err := os.ReadFile(listing)
		if err != nil {
			return err
		}
		if got := list(&p); got != string(want) {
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

// list says what a page holds: for each row its number, its role and
// its text between bars, then a line for each segment, its start and
// end, its colours and its target if it is a link.
func list(p *Page) string {
	var b strings.Builder
	for i := range p.Height() {
		r := p.Row(i)
		fmt.Fprintf(&b, "%d %s |%s|\n", i, r.Role, r.Text())
		for _, s := range r.Segments {
			fmt.Fprintf(&b, "  %d %d %s on %s", s.Start, s.End, s.FG, s.BG)
			if s.IsLink() {
				b.WriteString(" " + s.Target)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
