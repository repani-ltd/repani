package raster

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The cases of testdata/vectors.json, in the form RASTER.t gives.
type vectors struct {
	Write []struct {
		Name  string
		Board json.RawMessage
		Hex   string
		Error bool
	}
	Read []struct {
		Name    string
		Inputs  []string
		Refused []int
		Shown   *shownBoard
	}
}

type writeBoard struct {
	Width    uint8
	Language Language
	AsOf     uint32 `json:"as_of"`
	ValidFor uint16 `json:"valid_for"`
	Rows     []struct {
		Role     Role
		Segments []struct {
			Text   string
			FG     Color
			Ground Color
			Bold   bool
			Target string
		}
	}
}

type shownBoard struct {
	Height   int
	Width    uint8
	Language Language
	AsOf     uint32 `json:"as_of"`
	ValidFor uint16 `json:"valid_for"`
	Rows     []shownRow
}

type shownRow struct {
	Role                   Role
	Text, FG, Ground, Bold string
	Links                  [][3]any
}

func load(t *testing.T) (v vectors) {
	t.Helper()
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Write) < 67 || len(v.Read) < 74 {
		t.Fatalf("%d and %d cases", len(v.Write), len(v.Read))
	}
	return v
}

func TestWriteVectors(t *testing.T) {
	for _, c := range load(t).Write {
		t.Run(c.Name, func(t *testing.T) {
			var w writeBoard
			err := json.Unmarshal(c.Board, &w) // a number too large for its field is its error
			var got []byte
			if err == nil {
				b := Board{Width: w.Width, Language: w.Language, AsOf: w.AsOf, ValidFor: w.ValidFor}
				for _, r := range w.Rows {
					row := Row{Role: r.Role}
					for _, s := range r.Segments {
						row.Segments = append(row.Segments, Segment{s.Text, s.FG, s.Ground, s.Bold, s.Target})
					}
					b.Rows = append(b.Rows, row)
				}
				got, err = b.Append(nil)
				added := Board{Width: b.Width}
				var adding error
				for _, r := range b.Rows {
					if adding == nil {
						adding = added.Add(r)
					}
				}
				// Add says the same of the rows, and does not look at the language.
				if b.Language <= Italian && (adding == nil) != (err == nil) {
					t.Errorf("Append says %v, and Add %v", err, adding)
				}
			}
			if c.Error != (err != nil) || hex.EncodeToString(got) != c.Hex {
				t.Errorf("%x, %v\nwant %s, error %v", got, err, c.Hex, c.Error)
			}
		})
	}
}

func TestReadVectors(t *testing.T) {
	for _, c := range load(t).Read {
		t.Run(c.Name, func(t *testing.T) {
			var r Reader
			var refused []int
			for i, in := range c.Inputs {
				b, err := hex.DecodeString(in)
				if err != nil {
					t.Fatal(err)
				}
				if r.Read(b) != nil {
					refused = append(refused, i)
				}
			}
			if !reflect.DeepEqual(refused, c.Refused) {
				t.Errorf("refused %v, want %v", refused, c.Refused)
			}
			if got := show(r.Board()); !reflect.DeepEqual(got, c.Shown) {
				t.Errorf("shown\n%+v\nwant\n%+v", got, c.Shown)
			}
		})
	}
}

// show says what a board shows, column by column.
func show(b *Board) *shownBoard {
	if b == nil {
		return nil
	}
	out := &shownBoard{Height: len(b.Rows), Width: b.Width, Language: b.Language, AsOf: b.AsOf, ValidFor: b.ValidFor, Rows: []shownRow{}}
	for i, r := range b.Rows {
		s := shownRow{Role: r.Role}
		if r.Role != Rule {
			s.Links = [][3]any{}
		}
		col := 0
		for _, g := range b.Shown(i) {
			n := g.Len()
			s.Text += g.Text
			s.FG += strings.Repeat(string('0'+rune(g.FG)), n)
			s.Ground += strings.Repeat(string('0'+rune(g.BG)), n)
			s.Bold += strings.Repeat(map[bool]string{true: "b", false: "."}[g.Bold], n)
			if g.Target != "" {
				s.Links = append(s.Links, [3]any{float64(col), float64(col + n), g.Target})
			}
			col += n
		}
		out.Rows = append(out.Rows, s)
	}
	return out
}

// The list in the code is the one in RASTER.t.
func TestCharacters(t *testing.T) {
	doc, err := os.ReadFile("RASTER.t")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(doc), "\n# The characters\n")
	_, after, _ = strings.Cut(after, "\n.pre\n")
	list, _, _ := strings.Cut(after, "\n.end\n")
	want := map[rune]bool{}
	for _, f := range strings.Fields(list) {
		lo, hi, two := strings.Cut(f, "-")
		if !two {
			hi = lo
		}
		a, err1 := hex.DecodeString(lo)
		b, err2 := hex.DecodeString(hi)
		if err1 != nil || err2 != nil {
			t.Fatalf("%q in the list", f)
		}
		for c := rune(a[0])<<8 | rune(a[1]); c <= rune(b[0])<<8|rune(b[1]); c++ {
			want[c] = true
		}
	}
	if len(want) != 596 {
		t.Errorf("RASTER.t lists %d characters, and says 596", len(want))
	}
	for c := rune(-1); c <= 0x110000; c++ {
		if Has(c) != want[c] {
			t.Fatalf("Has(%U) is %v", c, Has(c))
		}
	}
}

// RASTER.t's example, its bytes as the text there has them.
func TestExample(t *testing.T) {
	b := Board{Width: 24, Language: English, AsOf: 1798891200, ValidFor: 60}
	for _, r := range []Row{
		{Title, []Segment{{Text: "Departures", FG: White, BG: Blue}}},
		{Role: Rule},
		{Text, []Segment{{Text: "22:50 "}, {Text: "Athens", Target: "903"}, {Text: "  Late", FG: Yellow, Bold: true}}},
	} {
		if err := b.Add(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := b.Append(nil)
	want := "\x00\x09\x03\x18\x01\xc0\xe6\x38\x6b\x3c\x00" +
		"\x01\x01\x0a\x27Departures\x00" +
		"\x02\x05\x00" +
		"\x03\x00\x06\x0022:50 \x06\x80\x03903Athens\x06\x43  Late\x00"
	if err != nil || !bytes.Equal(got, []byte(want)) || len(got) != 60 {
		t.Errorf("% x, %v", got, err)
	}
}
