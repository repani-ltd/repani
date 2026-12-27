package raster

import "testing"

// A tap on a link reaches it; a tap elsewhere reaches a link only when
// the row has no other.
func TestTap(t *testing.T) {
	two := mk(0, Segment{Text: "[1]", Target: "1"}, Segment{Text: " News  "}, Segment{Text: "[2]", Target: "2"}, Segment{Text: pad(" Sport")[:27]})
	for _, tc := range []struct {
		name string
		row  Row
		col  int
		want string
	}{
		{"on the one link", liveRow, 1, "888"},
		{"beside it", liveRow, 20, "888"},
		{"at the row's end", liveRow, Width - 1, "888"},
		{"on the first of two", two, 2, "1"},
		{"on the second", two, 10, "2"},
		{"between them", two, 5, ""},
		{"no link", bgRow, 1, ""},
	} {
		link, ok := tc.row.Tap(tc.col)
		if link.Target != tc.want || ok != (tc.want != "") {
			t.Errorf("%s: Tap(%d) = %+v, %v; want %q", tc.name, tc.col, link, ok, tc.want)
		}
	}
}

func TestANSI(t *testing.T) {
	r := mk(0,
		Segment{Text: "[1]", Target: "888"},
		Segment{Text: " Fog ", FG: Red},
		Segment{Text: "NOW", FG: White, BG: Blue},
		Segment{Text: "?", FG: 9, BG: 12}, // outside the palette: red on blue
		Segment{Text: pad("")[:28]},
	)
	want := "\x1b[0;4m[1]\x1b[0;31m Fog \x1b[0;37;44mNOW\x1b[0;31;44m?\x1b[0m" + pad("")[:28] + "\x1b[0m"
	if got := r.ANSI(); got != want {
		t.Errorf("ANSI\n%q\nwant\n%q", got, want)
	}
}
