package raster

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

// Reader holds a board and applies inputs to it. The zero Reader has no
// board until a header comes.
type Reader struct {
	board *Board
}

// Board returns the board as the last input left it, or nil if there has
// been no header. Later inputs do not change it. Its rows are as they
// were sent, not cut to the width (see Shown), but for a role or a
// language not in the format, which is 0, a character not in it, which
// is □, and a rule's segments, which are left out.
func (r *Reader) Board() *Board { return r.board }

// Read applies an input. If it is malformed nothing of it is applied,
// and the error says at which byte.
func (r *Reader) Read(input []byte) error {
	board := r.board
	if board != nil {
		held := *board
		held.Rows = slices.Clone(held.Rows)
		board = &held
	}
	d := decoder{b: input}
	for d.err == nil && d.off < len(d.b) {
		number := int(d.byte())
		if number == 0 {
			h := d.header()
			if board != nil {
				h.Rows = append(h.Rows[:0], board.Rows[:min(len(board.Rows), len(h.Rows))]...)[:len(h.Rows)]
			}
			board = &h
			continue
		}
		row := d.row()
		if board != nil && number <= len(board.Rows) {
			board.Rows[number-1] = row
		}
	}
	if d.err != nil {
		return fmt.Errorf("raster: byte %d: %w", d.off, d.err)
	}
	r.board = board
	return nil
}

var errShort = errors.New("the input ends inside a record")

// decoder reads fields, holding the first error and the byte it is at.
type decoder struct {
	b   []byte
	off int
	err error
}

// header reads a header after its 00, as a board whose rows are blank.
func (d *decoder) header() Board {
	n := d.byte()
	if d.err == nil && n < headerLen {
		d.off--
		d.err = fmt.Errorf("a header of %d bytes, under %d", n, headerLen)
	}
	h := d.bytes(int(n))
	if d.err != nil {
		return Board{}
	}
	return Board{
		Rows:     make([]Row, h[0]),
		Width:    h[1],
		Language: known(Language(h[2]), Italian),
		AsOf:     binary.LittleEndian.Uint32(h[3:]),
		ValidFor: binary.LittleEndian.Uint16(h[7:]),
	}
}

// row reads a row after its number.
func (d *decoder) row() Row {
	r := Row{Role: known(Role(d.byte()), Rule)}
	columns := 0
	for {
		at := d.off
		n := int(d.byte())
		if n == 0 || d.err != nil {
			break
		}
		if columns += n; columns > 255 {
			d.off, d.err = at, errors.New("a row of more than 255 columns")
			break
		}
		style := d.byte()
		s := Segment{FG: Color(style & 7), BG: Color(style >> 3 & 7), Bold: style&boldBit != 0}
		if style&linkBit != 0 {
			s.Target = d.target()
		}
		s.Text = d.text(n)
		r.Segments = append(r.Segments, s)
	}
	if r.Role == Rule {
		r.Segments = nil
	}
	return r
}

// known returns v, or 0 if it is past last, the last the format has.
func known[T ~uint8](v, last T) T {
	if v > last {
		return 0
	}
	return v
}

func (d *decoder) byte() byte {
	if b := d.bytes(1); b != nil {
		return b[0]
	}
	return 0
}

func (d *decoder) bytes(n int) []byte {
	switch {
	case d.err != nil:
		return nil
	case d.off+n > len(d.b):
		d.off, d.err = len(d.b), errShort
		return nil
	}
	d.off += n
	return d.b[d.off-n : d.off]
}

func (d *decoder) target() string {
	n := d.byte()
	if d.err == nil && n == 0 {
		d.off--
		d.err = errors.New("a link with no target")
	}
	t := d.bytes(int(n))
	if i := slices.IndexFunc(t, func(c byte) bool { return !inTarget(c) }); i >= 0 {
		d.off += i - len(t)
		d.err = fmt.Errorf("%02X in a target", t[i])
	}
	return string(t)
}

// text reads n code points, with □ for one a board cannot hold.
func (d *decoder) text(n int) string {
	if d.err != nil {
		return ""
	}
	from, other := d.off, false
	for range n {
		c, size := utf8.DecodeRune(d.b[d.off:])
		if size <= 1 && c == utf8.RuneError {
			if d.err = errors.New("text that is not UTF-8"); !utf8.FullRune(d.b[d.off:]) {
				d.off, d.err = len(d.b), errShort
			}
			return ""
		}
		other = other || !Has(c)
		d.off += size
	}
	text := string(d.b[from:d.off])
	if !other {
		return text
	}
	rs := []rune(text)
	for i, c := range rs {
		if !Has(c) {
			rs[i] = '□'
		}
	}
	return string(rs)
}
