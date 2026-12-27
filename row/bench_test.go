package row

import (
	"fmt"
	"testing"
	"time"
)

// The benchmarks' rows: an expense as iou stores one, and an answer of
// 500 records as parea's log sends one. Run them with
// go test ./row -run X -bench . -benchmem
func benchExpense(i int) Row {
	return Row{"x", Day(20778 + i%30), "EUR", Decimal{Mantissa: 8640 + int64(i), Scale: 2}, nil,
		Row{Row{"PAV0000S", int64(1)}, Row{"BEN00000", int64(1)}, Row{"ANNA0000", int64(2)}},
		"Dinner by the harbour"}
}

func benchAnswer(b *testing.B) Row {
	at := time.Date(2026, 11, 20, 19, 45, 0, 0, time.UTC)
	r := Row{"ok"}
	for i := range 500 {
		body, err := Encode(benchExpense(i))
		if err != nil {
			b.Fatal(err)
		}
		r = append(r, Row{int64(100000 + i), at.Add(time.Duration(i) * time.Minute), "PAV0000S", "K7Q2M9XD", "iou",
			fmt.Sprintf("e/%08d", i), body})
	}
	return r
}

func benchLabeled() []Labeled {
	rows := make([]Labeled, 1000)
	for i := range rows {
		rows[i] = Labeled{Label: fmt.Sprintf("e/%08d", i), Row: benchExpense(i)}
	}
	return rows
}

func BenchmarkEncode(b *testing.B) {
	for name, r := range map[string]Row{"expense": benchExpense(0), "answer": benchAnswer(b)} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				out, err := Encode(r)
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(len(out)))
			}
		})
	}
}

func BenchmarkDecode(b *testing.B) {
	for name, r := range map[string]Row{"expense": benchExpense(0), "answer": benchAnswer(b)} {
		in, err := Encode(r)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(in)))
			for b.Loop() {
				if _, err := Decode(in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkFormatLabeled(b *testing.B) {
	rows := benchLabeled()
	b.ReportAllocs()
	for b.Loop() {
		text, err := FormatLabeled(rows)
		if err != nil {
			b.Fatal(err)
		}
		b.SetBytes(int64(len(text)))
	}
}

func BenchmarkParseLabeled(b *testing.B) {
	text, err := FormatLabeled(benchLabeled())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		if _, err := ParseLabeled(text); err != nil {
			b.Fatal(err)
		}
	}
}
