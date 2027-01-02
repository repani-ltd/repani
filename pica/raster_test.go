package pica

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"repani.com/typeset/raster"
)

var update = flag.Bool("update", false, "write the boards' listings in testdata/raster anew")

// mustRaster sets a document and holds its board to what every board
// owes: it is written, read back the same, and no row passes the width.
func mustRaster(t *testing.T, d *Doc) *raster.Board {
	t.Helper()
	b, err := d.Raster()
	if err != nil {
		t.Fatalf("Raster: %v", err)
	}
	checkBoard(t, d, b)
	return b
}

func checkBoard(t *testing.T, d *Doc, b *raster.Board) {
	t.Helper()
	if int(b.Width) != d.Trailer.Width {
		t.Errorf("width %d, want %d", b.Width, d.Trailer.Width)
	}
	bytes, err := b.Append(nil)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	var r raster.Reader
	if err := r.Read(bytes); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !reflect.DeepEqual(r.Board(), b) {
		t.Errorf("read back as\n%s\nwant\n%s", listing(r.Board()), listing(b))
	}
	for i, row := range b.Rows {
		n := 0
		for _, s := range row.Segments {
			n += s.Len()
		}
		if n > d.Trailer.Width {
			t.Errorf("row %d is %d columns of %d", i+1, n, d.Trailer.Width)
		}
	}
	// Every letter and digit of the text page is there, in order; its
	// .link lines are its own.
	words := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, s)
	}
	if slices.ContainsFunc(d.Blocks, func(b Block) bool { return b.Kind == LinkBlk }) {
		return
	}
	var all strings.Builder
	for i := range b.Rows {
		all.WriteString(b.Line(i))
	}
	if got, want := words(all.String()), words(d.Text()); got != want {
		t.Errorf("says\n%s\nwant\n%s", got, want)
	}
}

// listing is a board to read: each row's role and text, and under it its
// segments in any style but the plain one.
func listing(b *raster.Board) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%d rows of %d\n", len(b.Rows), b.Width)
	for i, r := range b.Rows {
		fmt.Fprintf(&out, "%-7s |%s|\n", r.Role, b.Line(i))
		col := 0
		for _, s := range r.Segments {
			from := col
			if col += s.Len(); s == (raster.Segment{Text: s.Text}) {
				continue
			}
			fmt.Fprintf(&out, "        %d-%d %s on %s", from, col, s.FG, s.BG)
			if s.Bold {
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

// The documents of testdata/raster, at 20, 40, 60 and 80 columns, as
// their boards are listed.
func TestRasterGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/raster/*.t")
	if len(files) != 5 {
		t.Errorf("%d documents, want 5", len(files))
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			got := listing(mustRaster(t, mustParse(t, string(src))))
			golden := strings.TrimSuffix(f, ".t") + ".txt"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("sets as\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// Where the page has no marks of its own, a board is the text page, line
// for line, at any width.
func TestRasterAgreesWithText(t *testing.T) {
	const src = `Η προκυμαία and the harbour behind it
.by A Person of the Harbour Office
.rights All of it invented

The quay was rebuilt in stone after the great storm, and its lamps are lit at
dusk by whoever passes first. Τα φώτα ανάβουν μόλις πέσει ο ήλιος.

.item Counterclockwise currents run along the breakwater
.item Ropes, νερό, ice
.item 9. Tie the bow first
.item 10. Then the stern, loosely, for the tide is small but not nothing
.term Fuel
from six to two, at the south end
.term Opening hours of the harbour office
mornings

.quote
Nobody was ever sorry to have tied one knot more than was needed.
.end

.fmt L L N
Ioanna of the Winds | wooden, blue | 12.50
Ζέφυρος | fibreglass | 7.25
.. | both in the water
.end

.pre
a listing    kept as it is
.end
`
	for width := 24; width <= maxWidth; width++ {
		d := mustParse(t, src+fmt.Sprintf("\n.width %d\n", width))
		b := mustRaster(t, d)
		lines := make([]string, len(b.Rows))
		for i := range b.Rows {
			lines[i] = strings.TrimRight(b.Line(i), " ")
		}
		if got, want := strings.Join(lines, "\n")+"\n", strings.ReplaceAll(d.Text(), Turn, rasterTurn); got != want {
			t.Fatalf("at %d\n%s\nwant\n%s", width, got, want)
		}
	}
}

// A header of one cell labels no column, so it is a heading; a header's
// quotes are curled, and a data cell's are not; and no rule crosses a box
// that runs down into a total.
func TestRasterTable(t *testing.T) {
	d := mustParse(t, "A\n\n.fmt 4L 6L\n^Ada's\na | b's\n.end\n.fmt 4L 6L\n^a's | b\nc | d\n.fmt ^ L\n= e\n.fmt\n= f\n.end\n.width 12\n")
	_, got, _ := strings.Cut(listing(mustRaster(t, d)), "text    |            |\n")
	const want = `heading |Ada’s       |
        0-5 cyan on default
text    |a    b's    |
labels  |a’s  b      |
        0-6 cyan on default
text    |c    d      |
text    |     e      |
        0-6 default on default bold
rule    ||
text    |f           |
        0-1 default on default bold
`
	if got != want {
		t.Errorf("sets as\n%s\nwant\n%s", got, want)
	}
}

// What a board cannot hold is an error that says what and where, and what
// only looks unusual is not.
func TestRasterErrors(t *testing.T) {
	link := func(n int) string { // a URL of n bytes
		return "A\n\n.link https://example.org/" + strings.Repeat("a", n-20) + "\n"
	}
	for _, tc := range []struct {
		src  string
		want error
		says string
	}{
		{"A ☃\n", ErrRasterChar, `'☃', U+2603 (in the title)`},
		{"A\n.by B ☃\n", ErrRasterChar, `(in .by or .date)`},
		{"A\n.rights ☃\n", ErrRasterChar, `(in .rights)`},
		{"A\n\nb\n\nc\nd ☃\n", ErrRasterChar, `(line 5)`},
		{"A\n\n# ☃\n", ErrRasterChar, `(line 3)`},
		{"A\n\n.term ☃\nb\n", ErrRasterChar, `(line 3)`},
		{"A\n\n.quote\nb\n.attrib ☃\n.end\n", ErrRasterChar, `(line 3)`},
		{"A\n\n.pre\nb\n⏎\n.end\n", ErrRasterChar, `'⏎', U+23CE (line 5)`},
		{"A\n\n.fmt L\nb\n☃\n.end\n", ErrRasterChar, `(line 5)`},
		{"A\n\n.link /☃\n", ErrRasterChar, `(line 3)`},
		{"A\n\nb\x01\n", ErrRasterChar, `U+0001 (line 3)`},
		{"A\n\n.link /☃ b\n", nil, ""}, // the title shows, and the URL is encoded
		{"A\u00a0b\u2009c\n\n.pre\na\u202fb\n.end\n", nil, ""},
		{link(255), nil, ""},
		{link(256), ErrRasterTarget, `256 bytes, percent-encoded, and 255 is the most (line 3)`},
		{"A\n\n.link /" + strings.Repeat("λ", 43) + " b\n", ErrRasterTarget, `259 bytes`},
		{"A\n\n.pre\n" + strings.Repeat("b\n", 253) + ".end\n", nil, ""},
		{"A\n\n.pre\n" + strings.Repeat("b\n", 253) + ".end\n.item c\n", ErrRasterRows, `256, and the block at line 258 passes row 255`},
		{"A\n.rights c\n\n.pre\n" + strings.Repeat("b\n", 253) + ".end\n", ErrRasterRows, `257, and .rights passes row 255`},
	} {
		d := mustParse(t, tc.src)
		if tc.want == nil {
			mustRaster(t, d)
			continue
		}
		b, err := d.Raster()
		if b != nil || !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%.40q: %v, want %v ... %s", tc.src, err, tc.want, tc.says)
		}
	}
}

// Any document Parse accepts is set, or refused by a named error.
func FuzzRaster(f *testing.F) {
	files, _ := filepath.Glob("testdata/raster/*.t")
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(src))
	}
	f.Add("A\n\n.fmt 3L 4L *N!\n.fmt /r S L N\n^a\n= b | (1.50)\n.fmt ^ ^ L\n.. _c_\n.end\n.width 10\n")
	f.Add("A\n\n_a-b\u00a0c_, --- \"d\" -- 'e'_f\n\n.term _ -- _\n(_g_)--h\n.width 10\n")
	f.Fuzz(func(t *testing.T, src string) {
		d, err := Parse(src)
		if err != nil {
			return
		}
		b, err := d.Raster()
		switch {
		case err == nil:
			checkBoard(t, d, b)
		case !errors.Is(err, ErrRasterChar) && !errors.Is(err, ErrRasterTarget) && !errors.Is(err, ErrRasterRows):
			t.Errorf("no named error: %v", err)
		}
	})
}
