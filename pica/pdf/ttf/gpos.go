// GPOS 'kern' feature parsing: pair-positioning XAdvance adjustments
// (lookup type 2, both subtable formats, plus type 9 extension
// wrappers). Kerning is applied at measurement and content-stream
// time as TJ adjustments, so the GPOS table itself never needs to
// reach the PDF viewer.
package ttf

import (
	"math"
	"math/bits"
)

// kernSub is one PairPos subtable. Exactly one of pairs (format 1)
// or matrix (format 2) is set. Values are XAdvance in font units.
type kernSub struct {
	coverage []uint16 // per glyph, its coverage index plus one, 0 for none

	pairs []map[uint16]int16 // fmt 1: coverage index -> second glyph -> adv

	class1, class2 []uint16 // fmt 2: class per glyph
	class2Count    int
	matrix         []int16 // class1Count x class2Count advances
}

// kernLookup is one GPOS lookup: within it the first subtable whose
// coverage and pair match wins; values accumulate across lookups. from
// is, per first glyph, the first subtable that covers it.
type kernLookup struct {
	subs []kernSub
	from []int
}

// Kern returns the kerning adjustment between codepoints a and b in
// PDF units (thousandths of an em), or 0 when the pair does not
// kern. Values are negative when the pair tightens.
func (f *TTFont) Kern(a, b rune) int {
	ga, gb := f.gid(a), f.gid(b)
	total := 0
	for _, lk := range f.kern {
		for i := lk.from[ga]; i < len(lk.subs); i++ {
			if adv, ok := lk.subs[i].adjust(ga, gb); ok {
				total += adv
				break
			}
		}
	}
	if total == 0 {
		return 0
	}
	return int(math.Round(float64(total) * 1000 / float64(f.UnitsPerEm)))
}

// adjust returns the subtable's XAdvance for the glyph pair and
// whether the pair matched (a matched pair with value 0 still stops
// the lookup's subtable chain).
func (s *kernSub) adjust(a, b uint16) (int, bool) {
	ci := s.coverage[a]
	if ci == 0 {
		return 0, false
	}
	if s.pairs != nil {
		v, ok := s.pairs[ci-1][b]
		return int(v), ok
	}
	c1 := int(s.class1[a])
	c2 := int(s.class2[b])
	return int(s.matrix[c1*s.class2Count+c2]), true
}

// parseKern extracts the lookups referenced by any 'kern' feature.
// GPOS layout is offset-chained binary; a malformed table degrades
// to no kerning rather than failing the font parse.
func parseKern(g []byte, numGlyphs int) (lookups []kernLookup) {
	defer func() {
		if recover() != nil {
			lookups = nil
		}
	}()
	for _, lo := range featureLookups(g, "kern") {
		lk := kernLookup{from: make([]int, numGlyphs)}
		for _, so := range lookupSubtables(g, lo, 2, 9) {
			lk.subs = append(lk.subs, parsePairPos(g, so, numGlyphs))
		}
		for a := range lk.from {
			for lk.from[a] < len(lk.subs) && lk.subs[lk.from[a]].coverage[a] == 0 {
				lk.from[a]++
			}
		}
		lookups = append(lookups, lk)
	}
	return lookups
}

// vrSize is the byte size of a ValueRecord for the given value format.
func vrSize(vf uint16) int { return bits.OnesCount16(vf) * 2 }

// vrXAdvance extracts the XAdvance field (bit 0x0004) of the
// ValueRecord at off, or 0 when the format does not carry one.
func vrXAdvance(g []byte, off int, vf uint16) int16 {
	if vf&0x0004 == 0 {
		return 0
	}
	return readI16(g, off+bits.OnesCount16(vf&0x0003)*2)
}

// parsePairPos parses one PairPos subtable at offset so.
func parsePairPos(g []byte, so, numGlyphs int) kernSub {
	sub := kernSub{coverage: parseCoverage(g, so+int(readU16(g, so+2)), numGlyphs)}
	vf1 := readU16(g, so+4)
	vf2 := readU16(g, so+6)
	switch readU16(g, so) {
	case 1:
		n := int(readU16(g, so+8))
		rec := 2 + vrSize(vf1) + vrSize(vf2)
		sub.pairs = make([]map[uint16]int16, n)
		for i := range n {
			pso := so + int(readU16(g, so+10+i*2))
			cnt := int(readU16(g, pso))
			m := make(map[uint16]int16, cnt)
			for p := range cnt {
				r := pso + 2 + p*rec
				m[readU16(g, r)] = vrXAdvance(g, r+2, vf1)
			}
			sub.pairs[i] = m
		}
	case 2:
		sub.class1 = parseClassDef(g, so+int(readU16(g, so+8)), numGlyphs)
		sub.class2 = parseClassDef(g, so+int(readU16(g, so+10)), numGlyphs)
		c1n := int(readU16(g, so+12))
		c2n := int(readU16(g, so+14))
		rec := vrSize(vf1) + vrSize(vf2)
		sub.class2Count = c2n
		sub.matrix = make([]int16, c1n*c2n)
		for i := range sub.matrix {
			sub.matrix[i] = vrXAdvance(g, so+16+i*rec, vf1)
		}
	}
	return sub
}

// parseCoverage returns, per glyph, its coverage index plus one, 0 for
// a glyph not covered, from either format.
func parseCoverage(g []byte, off, numGlyphs int) []uint16 {
	cov := make([]uint16, numGlyphs)
	switch readU16(g, off) {
	case 1:
		for i := range int(readU16(g, off+2)) {
			cov[readU16(g, off+4+i*2)] = uint16(i + 1)
		}
	case 2:
		for i := range int(readU16(g, off+2)) {
			r := off + 4 + i*6
			start, end, sci := int(readU16(g, r)), int(readU16(g, r+2)), int(readU16(g, r+4))
			for gid := start; gid <= end; gid++ {
				cov[gid] = uint16(sci + gid - start + 1)
			}
		}
	}
	return cov
}

// parseClassDef returns the class of every glyph, 0 by default.
func parseClassDef(g []byte, off, numGlyphs int) []uint16 {
	cd := make([]uint16, numGlyphs)
	switch readU16(g, off) {
	case 1:
		start := int(readU16(g, off+2))
		for i := range int(readU16(g, off+4)) {
			cd[start+i] = readU16(g, off+6+i*2)
		}
	case 2:
		for i := range int(readU16(g, off+2)) {
			r := off + 4 + i*6
			for gid := int(readU16(g, r)); gid <= int(readU16(g, r+2)); gid++ {
				cd[gid] = readU16(g, r+4)
			}
		}
	}
	return cd
}
