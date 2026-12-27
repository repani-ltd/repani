package raster

import (
	"bytes"
	"testing"
)

// FuzzDecode checks RASTER.t's promise on any bytes: what decodes
// re-encodes to the same bytes and applies to a page, and everything
// else is an error, never a panic.
func FuzzDecode(f *testing.F) {
	b, err := Append(nil, Count(0), liveRow, bgRow, Blank(9), Count(24))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) {
		recs, err := Decode(b)
		if err != nil {
			return
		}
		if again, err := Append(nil, recs...); err != nil || !bytes.Equal(again, b) {
			t.Fatalf("re-encoded % x, %v\nwant % x", again, err, b)
		}
		var p Page
		if err := p.Apply(recs...); err != nil {
			t.Fatal(err)
		}
		for i := range p.Height() {
			r := p.Row(i)
			r.ANSI()
			r.Tap(i % Width)
		}
	})
}
