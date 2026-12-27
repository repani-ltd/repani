package raster

import (
	"fmt"
	"testing"
)

// benchPage is a departures page of twenty-four rows, written as a
// producer writes one: a title bar, a header, then a time, a city, a
// linked flight and a coloured status to a row, and a Greek line.
func benchPage(b *testing.B) []Record {
	b.Helper()
	type cell struct {
		col    int
		text   string
		fg     Color
		target string
	}
	recs := []Record{Count(0)}
	add := func(bg Color, role Role, cells ...cell) {
		d := NewDraft(bg)
		for _, c := range cells {
			if _, err := d.Put(c.col, c.text, c.fg, bg, c.target); err != nil {
				b.Fatal(err)
			}
		}
		r, err := d.Row(len(recs) - 1)
		if err != nil {
			b.Fatal(err)
		}
		r.Role = role
		recs = append(recs, r)
	}
	add(Blue, None, cell{0, "REPANI LIVE", White, ""}, cell{35, "22:41", White, ""})
	add(Default, Header, cell{0, "TIME", Cyan, ""}, cell{6, "DESTINATION", Cyan, ""}, cell{20, "FLIGHT", Cyan, ""}, cell{28, "STATUS", Cyan, ""})
	for i := range 21 {
		add(Default, None, cell{0, fmt.Sprintf("%02d:15", i), Default, ""}, cell{6, "Thessaloniki", Default, ""},
			cell{20, fmt.Sprint("A3 ", 900+i), Default, fmt.Sprint("flight/a3", 900+i)}, cell{28, "On time", Green, ""})
	}
	add(Default, None, cell{0, "Λάρνακα · ώρες τοπικές", Yellow, ""})
	return append(recs, Count(len(recs)-1))
}

func BenchmarkDraft(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		d := NewDraft(Default)
		d.Put(0, "22:50", Default, Default, "")
		d.Put(6, "Athens", Default, Default, "")
		d.Put(20, "A3 903", Default, Default, "flight/a3903")
		d.Put(28, "Gate closed", Red, Default, "")
		if _, err := d.Row(3); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAppend(b *testing.B) {
	recs := benchPage(b)
	var buf []byte
	b.ReportAllocs()
	for b.Loop() {
		var err error
		if buf, err = Append(buf[:0], recs...); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	buf, err := Append(nil, benchPage(b)...)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Decode(buf); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkApply(b *testing.B) {
	recs := benchPage(b)
	var p Page
	b.ReportAllocs()
	for b.Loop() {
		if err := p.Apply(recs...); err != nil {
			b.Fatal(err)
		}
	}
}
