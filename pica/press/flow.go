// Column flow: pure distribution of flowable blocks into columns,
// counted in half-line units (capacity is in body lines). Shared by
// every paged presentation.

package press

import "fmt"

// minKeep is the orphan/widow threshold: a split never leaves fewer
// than minKeep segments of a block on either side of a column break.
const minKeep = 2

// paginate flows blocks into columns, ncols to a page, first body lines
// deep on page one and rest on the pages after it, the last page's
// balanced.
func paginate(blocks []fblock, ncols, first, rest int) ([][]sline, error) {
	// A listing goes down whole, but one that no column holds, with the
	// headings over it, splits as a paragraph does.
	over := 0
	for i := range blocks {
		b := &blocks[i]
		if b.keepNext {
			over += b.height() + b.height()%2 + 2
			continue
		}
		if over+b.height() > 2*first {
			b.atomic = false
		}
		over = 0
	}
	capacity := func(col int) int {
		if col < ncols {
			return first
		}
		return rest
	}
	columns := flow(blocks, capacity)

	// flow places what it cannot split whole, so a unit taller than a
	// column -- a table row, or rows a box runs down -- would run off
	// the page: an error, never drawn there.
	if i := overfull(columns, capacity); i >= 0 {
		return nil, fmt.Errorf("something that cannot split -- a table row, or rows a box runs down -- is taller than a column (%d lines of %d): shorten or split it",
			(depth(columns[i])+1)/2, capacity(i))
	}

	// Balance the last page: the least depth of its columns that adds no
	// page, and that nothing on it is taller than. (One column already
	// holds everything; there is nothing to balance.)
	last := (len(columns) - 1) / ncols * ncols
	for lo, hi := 2*minKeep+2, capacity(last)-1; ncols > 1 && lo <= hi; {
		mid := (lo + hi) / 2
		balanced := func(col int) int {
			if col < last {
				return capacity(col)
			}
			return mid
		}
		if c := flow(blocks, balanced); len(c) <= last+ncols && overfull(c, balanced) < 0 {
			columns, hi = c, mid-1
		} else {
			lo = mid + 1
		}
	}
	return columns, nil
}

// overfull is the first column deeper than its capacity, or -1.
func overfull(columns [][]sline, capacity func(int) int) int {
	for i, col := range columns {
		if depth(col) > 2*capacity(i) {
			return i
		}
	}
	return -1
}

// flow distributes blocks into columns of capacity(i) lines each.
// Splits happen only between segments, leaving at least minKeep
// segments on both sides; the repeated lead-in (table headers,
// .pre N) is re-emitted after each split. Atomic blocks move whole:
// one taller than its column is placed there all the same, and is the
// caller's to refuse. A heading is never left at a column bottom
// without the start of what follows: all of it, or as much as the
// split rules let stand there.
//
// Capacity is in body lines; internal accounting is in half-line
// units (a body line is 2, a table note line 1). Every block starts
// on a whole body line: placement pads an odd column height with a
// blank half-line first, so half-lines stay confined inside the
// block that made them and the cross-column baseline grid holds.
func flow(blocks []fblock, capacity func(int) int) [][]sline {
	var out [][]sline
	var cur []sline
	curH := 0 // depth of cur in half-line units
	colIdx := 0

	closeCol := func() {
		out = append(out, cur)
		cur = nil
		curH = 0
		colIdx++
	}
	// space is the white over b where the column stands: what snaps it
	// back to the grid, and its gap.
	space := func(b fblock) int {
		if len(cur) == 0 {
			return 0
		}
		return curH%2 + b.gap()
	}
	place := func(b fblock, upto int) {
		n := space(b)
		if n%2 != 0 {
			cur = append(cur, sline{role: roleHalf})
		}
		for range n / 2 {
			cur = append(cur, sline{})
		}
		for _, s := range b.segs[:upto] {
			cur = append(cur, s.lines...)
		}
		curH = depth(cur)
	}

	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		for {
			colCap := 2 * capacity(colIdx)
			avail := colCap - curH - space(b)
			h := b.height()

			// Keep-with-next: headings chain -- a section heading
			// directly over a subsection heading binds through it to
			// the subsection's first content -- so the check walks the
			// run of them, down to the first ordinary block.
			if b.keepNext && len(cur) > 0 {
				end, j := curH+space(b)+h, i+1
				for ; j < len(blocks) && blocks[j].keepNext; j++ {
					end += end%2 + blocks[j].gap() + blocks[j].height()
				}
				fits := end <= colCap
				if j < len(blocks) {
					next := blocks[j]
					room := colCap - end - end%2 - next.gap()
					fits = next.height() <= room || splitSegs(next, room) > 0
				}
				if !fits {
					closeCol()
					continue
				}
			}

			if h <= avail {
				place(b, len(b.segs))
				break
			}

			k := splitSegs(b, avail)
			if k <= 0 {
				if len(cur) > 0 {
					closeCol()
					continue
				}
				// Top of an empty column and still no acceptable
				// split: force progress.
				k = forceSplit(b, avail)
			}
			place(b, k)
			b = b.rest(k)
			closeCol()
			if len(b.segs) == 0 {
				break
			}
		}
	}
	if len(cur) > 0 || len(out) == 0 {
		out = append(out, cur)
	}
	return out
}

// gap is the white over b under another block: a blank line, and over
// a heading the odd half-line of its own height, which would else fall
// under it.
func (b fblock) gap() int {
	switch {
	case b.tight:
		return 0
	case b.keepNext:
		return 2 + b.height()%2
	}
	return 2
}

// depth is a column's height in half-line units. Its first line hangs
// from the top on the baseline every column's does, so it takes a body
// line whatever its size.
func depth(lines []sline) int {
	h := 0
	for i, ln := range lines {
		n := roleUnits(ln.role)
		if i == 0 {
			n = min(n, 2)
		}
		h += n
	}
	return h
}

// fitSegs returns how many leading segments of b fit in avail
// half-line units.
func fitSegs(b fblock, avail int) int {
	k, units := 0, 0
	for k < len(b.segs) && units+b.segs[k].height() <= avail {
		units += b.segs[k].height()
		k++
	}
	return k
}

// splitSegs returns how many leading segments of b fit in avail
// half-line units under the orphan/widow rules, or 0 for "move
// whole".
func splitSegs(b fblock, avail int) int {
	if b.atomic {
		return 0
	}
	n := len(b.segs)
	// The first part must keep the repeated lead-in plus minKeep
	// content segments; the remainder keeps minKeep content segments.
	k := min(fitSegs(b, avail), n-minKeep)
	if k < b.repeat+minKeep {
		return 0
	}
	return k
}

// forceSplit fits as many segments as possible into an empty column,
// ignoring the keep rules. It always makes progress: at least one
// segment beyond the repeated lead-in goes down (otherwise rest()
// would reconstruct the identical block and flow would loop), and an
// atomic block taller than the column places whole, overflowing.
func forceSplit(b fblock, avail int) int {
	if b.atomic || len(b.segs) == 1 {
		return len(b.segs)
	}
	k := max(fitSegs(b, avail), b.repeat+1)
	return min(k, len(b.segs))
}

// rest returns the unplaced remainder after splitting at k, with the
// repeated lead-in re-attached. A block consumed to its end has no
// remainder (re-attaching the lead-in alone would loop forever).
func (b fblock) rest(k int) fblock {
	if k >= len(b.segs) {
		return fblock{}
	}
	segs := append(append([]seg{}, b.segs[:b.repeat]...), b.segs[k:]...)
	return fblock{segs: segs, repeat: b.repeat}
}
