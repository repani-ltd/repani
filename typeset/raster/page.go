package raster

import "slices"

// Page is what a renderer that takes updates holds: a height and the
// rows below it, a row never written being blank. The zero Page is
// empty.
type Page struct {
	rows []Row
}

// Height returns the page's row count.
func (p *Page) Height() int { return len(p.rows) }

// Row returns row i, 0 <= i < Height.
func (p *Page) Row(i int) Row { return p.rows[i] }

// Apply checks every record, then applies them in order: a row
// writes its row, raising the height to cover it; a count sets the
// height. If any record is invalid, none is applied.
func (p *Page) Apply(recs ...Record) error {
	if err := check(recs); err != nil {
		return err
	}
	for _, rec := range recs {
		rec.applyTo(p)
	}
	return nil
}

// applyTo writes r's row, raising p's height to cover it.
func (r Row) applyTo(p *Page) {
	p.resize(max(p.Height(), r.Index+1))
	p.rows[r.Index] = r
}

// applyTo sets p's height.
func (c Count) applyTo(p *Page) { p.resize(int(c)) }

// resize removes the rows from h on, or grows the page to h with
// blank rows.
func (p *Page) resize(h int) {
	if h <= len(p.rows) {
		clear(p.rows[h:])
		p.rows = p.rows[:h]
		return
	}
	for i := len(p.rows); i < h; i++ {
		p.rows = append(p.rows, Blank(i))
	}
}

// Since returns the update that turns old into p: the rows that
// differ, then the row count if they leave the height wrong. It suits
// a renderer known to hold old; Records suits one holding anything.
func (p *Page) Since(old *Page) []Record {
	var recs []Record
	h := old.Height()
	for i, r := range p.rows {
		same := r.IsBlank() // what a row past old's height grows as
		if i < old.Height() {
			was := old.rows[i]
			same = r.Role == was.Role && slices.Equal(r.Segments, was.Segments)
		}
		if !same {
			recs = append(recs, r)
			h = max(h, i+1)
		}
	}
	if h != p.Height() {
		recs = append(recs, Count(p.Height()))
	}
	return recs
}

// Records returns the page as a whole page in its one encoding: a
// count of 0, the non-blank rows in ascending order, and the height.
// Applied to a Page in any state, it leaves that Page equal to p.
func (p *Page) Records() []Record {
	recs := []Record{Count(0)}
	for _, r := range p.rows {
		if !r.IsBlank() {
			recs = append(recs, r)
		}
	}
	return append(recs, Count(p.Height()))
}
