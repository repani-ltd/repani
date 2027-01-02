package raster

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The bytes of a header after its len, and a style's bits.
const (
	headerLen = 9
	boldBit   = 1 << 6
	linkBit   = 1 << 7
)

// Append appends the whole board to dst: its header and every row, each
// brought to the one form a writer sends. On an error it returns dst as
// it was.
func (b *Board) Append(dst []byte) ([]byte, error) { return b.AppendUpdate(dst, nil) }

// AppendUpdate appends what turns old into b: the rows that differ, and
// the header before them if it does. It is for a reader known to hold
// old; with old nil it is the whole board. Nothing is appended for two
// boards alike, nor on an error.
func (b *Board) AppendUpdate(dst []byte, old *Board) ([]byte, error) {
	if len(b.Rows) > MaxRows {
		return dst, fmt.Errorf("raster: %d rows, more than %d", len(b.Rows), MaxRows)
	}
	if b.Language > Italian {
		return dst, fmt.Errorf("raster: %s is no language", b.Language)
	}
	out := dst
	if h := b.appendHeader(nil); old == nil || !bytes.Equal(h, old.appendHeader(nil)) {
		out = append(out, h...)
	}
	for i, r := range b.Rows {
		r, err := r.form(int(b.Width))
		if err != nil {
			return dst, fmt.Errorf("raster: row %d: %w", i+1, err)
		}
		if old != nil {
			var was Row // what a row past old's height grows as
			if i < len(old.Rows) {
				was = old.Rows[i]
			}
			if r.Role == was.Role && slices.Equal(r.Segments, was.Segments) {
				continue
			}
		}
		out = r.append(out, i+1)
	}
	return out, nil
}

func (b *Board) appendHeader(dst []byte) []byte {
	dst = append(dst, 0, headerLen, byte(len(b.Rows)), b.Width, byte(b.Language))
	dst = binary.LittleEndian.AppendUint32(dst, b.AsOf)
	return binary.LittleEndian.AppendUint16(dst, b.ValidFor)
}

// append appends r as row number.
func (r Row) append(dst []byte, number int) []byte {
	dst = append(dst, byte(number), byte(r.Role))
	for _, s := range r.Segments {
		style := byte(s.FG) | byte(s.BG)<<3
		if s.Bold {
			style |= boldBit
		}
		if s.Target != "" {
			style |= linkBit
		}
		dst = append(dst, byte(s.Len()), style)
		if s.Target != "" {
			dst = append(dst, byte(len(s.Target)))
			dst = append(dst, s.Target...)
		}
		dst = append(dst, s.Text...)
	}
	return append(dst, 0)
}

// form returns r in the one form of RASTER.t, The writer, or why it has
// none. A change of ground or target starts a segment where it is, and a
// change of foreground or bold at the glyph that shows it, the spaces
// before it staying with the glyphs before them.
func (r Row) form(width int) (Row, error) {
	if r.Role > Rule {
		return r, fmt.Errorf("%s is no role", r.Role)
	}
	segs := make([]Segment, 0, len(r.Segments))
	seen := false // whether the last of them holds a glyph
	for _, s := range r.Segments {
		if s.FG > White || s.BG > White {
			return r, fmt.Errorf("%s on %s: no such colour", s.FG, s.BG)
		}
		if err := checkTarget(s.Target); err != nil {
			return r, err
		}
		for _, c := range s.Text {
			if !Has(c) {
				return r, fmt.Errorf("%q (%U) is not one of a board's characters", c, c)
			}
		}
		if s.Text == "" {
			continue
		}
		glyphs := strings.TrimLeft(s.Text, " ") // from the first on
		if glyphs == "" {
			s.FG, s.Bold = Default, false
		}
		if i := len(segs) - 1; i >= 0 && segs[i].Target == s.Target {
			last := &segs[i]
			restyled := glyphs != "" && seen && (last.FG != s.FG || last.Bold != s.Bold)
			switch {
			case last.BG == s.BG && !restyled:
				if !seen {
					last.FG, last.Bold, seen = s.FG, s.Bold, glyphs != ""
				}
				last.Text += s.Text
				continue
			case s.Target != "":
				return r, fmt.Errorf("a link to %s in two styles", s.Target)
			case last.BG == s.BG:
				last.Text += s.Text[:len(s.Text)-len(glyphs)]
				s.Text = glyphs
			}
		}
		segs, seen = append(segs, s), glyphs != ""
	}
	if i := len(segs) - 1; i >= 0 && segs[i].Target == "" {
		last, before := &segs[i], Default
		if i > 0 {
			before = segs[i-1].BG
		}
		last.Text = strings.TrimRight(last.Text, " ")
		switch {
		case last.Text != "":
		case last.BG != before:
			last.Text = " "
		default:
			segs = segs[:i]
		}
	}
	columns := 0
	for _, s := range segs {
		columns += s.Len()
	}
	switch {
	case columns > width:
		return r, fmt.Errorf("%d columns, on a board of %d", columns, width)
	case r.Role == Rule && columns > 0:
		return r, errors.New("a rule with text")
	case columns == 0:
		segs = nil
	}
	return Row{Role: r.Role, Segments: segs}, nil
}

// checkTarget reports whether a writer may send t, or no link for "".
func checkTarget(t string) error {
	if len(t) > MaxTarget {
		return fmt.Errorf("a target of %d bytes, more than %d", len(t), MaxTarget)
	}
	for i := range len(t) {
		if !inTarget(t[i]) {
			return fmt.Errorf("%q in a target; percent-encode it", t[i:i+1])
		}
	}
	return nil
}

// inTarget reports whether c may be a byte of a target.
func inTarget(c byte) bool { return '!' <= c && c <= '~' }
