package raster

import (
	"fmt"
	"unicode/utf8"
)

// Append appends the encoding of each record to b, checking every
// one first; on an error it returns b as it was.
func Append(b []byte, recs ...Record) ([]byte, error) {
	if err := check(recs); err != nil {
		return b, err
	}
	for _, rec := range recs {
		b = rec.appendTo(b)
	}
	return b, nil
}

// check returns the first record's error, if any has one.
func check(recs []Record) error {
	for _, rec := range recs {
		if err := rec.Check(); err != nil {
			return err
		}
	}
	return nil
}

// appendTo writes FF N.
func (c Count) appendTo(b []byte) []byte { return append(b, countKind, byte(c)) }

// appendTo writes row role k (end fg bg tlen target)×k text.
func (r Row) appendTo(b []byte) []byte {
	b = append(b, byte(r.Index), byte(r.Role), byte(len(r.Segments)))
	for _, s := range r.Segments {
		b = append(b, byte(s.End), byte(s.FG), byte(s.BG), byte(len(s.Target)))
		b = append(b, s.Target...)
	}
	for _, s := range r.Segments {
		b = append(b, s.Text...)
	}
	return b
}

// Decode decodes a sequence of records, checking each as Append
// does, so that what decodes is canonical and re-encodes to the same
// bytes. Every byte offset in an error counts from the start of b.
func Decode(b []byte) ([]Record, error) {
	var recs []Record
	for off := 0; off < len(b); {
		rec, next, err := decodeRecord(b, off)
		if err != nil {
			return recs, fmt.Errorf("raster: record at byte %d: %w", off, err)
		}
		recs = append(recs, rec)
		off = next
	}
	return recs, nil
}

// decodeRecord decodes the record at byte off of b and returns the
// offset after it.
func decodeRecord(b []byte, off int) (Record, int, error) {
	d := decoder{b: b, off: off}
	kind := d.byte()
	if kind == countKind {
		c := Count(d.byte())
		return c, d.off, d.err
	}
	r := Row{Index: int(kind), Role: Role(d.byte())}
	r.Segments = make([]Segment, d.byte())
	start := 0
	for i := range r.Segments {
		s := &r.Segments[i]
		s.Start, s.End = start, int(d.byte())
		s.FG, s.BG = Color(d.byte()), Color(d.byte())
		s.Target = string(d.bytes(int(d.byte())))
		start = s.End
	}
	text := d.text()
	if d.err != nil {
		return nil, 0, d.err
	}
	setText(r.Segments, text)
	if err := r.check(); err != nil {
		return nil, 0, fmt.Errorf("row %d: %w", r.Index, err)
	}
	return r, d.off, nil
}

// decoder reads fields from a record, holding the first error.
type decoder struct {
	b   []byte
	off int
	err error
}

func (d *decoder) byte() byte {
	if d.err != nil {
		return 0
	}
	if d.off >= len(d.b) {
		d.err = fmt.Errorf("truncated at byte %d", d.off)
		return 0
	}
	d.off++
	return d.b[d.off-1]
}

func (d *decoder) bytes(n int) []byte {
	if d.err != nil {
		return nil
	}
	if d.off+n > len(d.b) {
		d.err = fmt.Errorf("truncated at byte %d", len(d.b))
		return nil
	}
	d.off += n
	return d.b[d.off-n : d.off]
}

// text reads a row's Width code points. A byte that is not UTF-8
// counts as one, for the row's check to refuse.
func (d *decoder) text() string {
	if d.err != nil {
		return ""
	}
	start := d.off
	for range Width {
		_, size := utf8.DecodeRune(d.b[d.off:])
		if size == 0 {
			d.err = fmt.Errorf("text truncated at byte %d", d.off)
			return ""
		}
		d.off += size
	}
	return string(d.b[start:d.off])
}
