// Page content-stream builder: text blocks, positioned text, lines,
// grayscale, and the rune-usage tracking that drives font subsetting.
package pdf

import (
	"fmt"
	"strconv"
	"strings"

	"repani.com/pica/pdf/ttf"
)

// Page builds one PDF page content stream. Get pages into a document
// with Doc.Add. The zero value is an empty page; call SetFont before
// the first text operation.
type Page struct {
	buf     strings.Builder
	font    Font
	size    float64
	used    map[Font]map[rune]bool
	missing []rune // drawn, though no face has a glyph for them
	annots  []linkAnnot
	marks   []bookmark
}

// bookmark is a heading in the document's outline, and the place a
// viewer goes to for it.
type bookmark struct {
	page, level int
	x, y        float64
	text        string
}

// Bookmark lists a heading of level 1 or 2 in the outline a viewer shows
// beside the pages, pointing at (x, y). It draws nothing.
func (p *Page) Bookmark(level int, x, y float64, text string) {
	p.marks = append(p.marks, bookmark{level: level, x: x, y: y, text: text})
}

// linkAnnot is a clickable URI region on the page.
type linkAnnot struct {
	x0, y0, x1, y1 float64
	url            string
}

// Link makes the rectangle (x0,y0)-(x1,y1) a clickable link to url.
// It draws nothing; pair it with Text for the visible anchor.
func (p *Page) Link(x0, y0, x1, y1 float64, url string) {
	p.annots = append(p.annots, linkAnnot{x0, y0, x1, y1, url})
}

// SetFont selects the font and size for subsequent text operations.
func (p *Page) SetFont(font Font, size float64) {
	p.font = font
	p.size = size
}

// Text draws s at (x, y) in the current font.
func (p *Page) Text(x, y float64, s string) {
	p.buf.WriteString("BT\n")
	fmt.Fprintf(&p.buf, "/%s %s Tf\n", string(p.font), ff(p.size))
	fmt.Fprintf(&p.buf, "%s %s Td\n", ff(x), ff(y))
	p.show(s)
	p.buf.WriteString("ET\n")
}

// show emits s as a TJ array of hex-encoded Identity-H runs
// (codepoint as CID) split by kerning adjustments, and records rune
// usage for subsetting.
func (p *Page) show(s string) {
	p.buf.WriteString("[ ")
	p.tjRuns(s)
	p.buf.WriteString(" ] TJ\n")
}

// tjRuns writes the TJ elements for s: hex runs split wherever a
// kerning pair applies or the face changes (faceFor). TJ subtracts its
// numbers from the advance, so a kern of k (negative tightens) is
// emitted as -k.
func (p *Page) tjRuns(s string) {
	f := fontByID(p.font)
	face, prev, start := p.font, rune(-1), 0
	turn := func(to Font) {
		fmt.Fprintf(&p.buf, " ] TJ\n/%s %s Tf\n[ ", string(to), ff(p.size))
		face = to
	}
	for i, r := range s {
		if to := faceFor(p.font, r); to != face {
			p.hexString(s[start:i], face)
			turn(to)
			start, prev = i, -1
		}
		if face != p.font {
			continue
		}
		if prev >= 0 {
			if k := f.Kern(prev, r); k != 0 {
				p.hexString(s[start:i], face)
				fmt.Fprintf(&p.buf, " %d ", -k)
				start = i
			}
		}
		prev = r
	}
	p.hexString(s[start:], face)
	if face != p.font {
		turn(p.font)
	}
}

// standIn is the mono face that draws, in its own advance, what a
// proportional face has no glyph for: box drawing, blocks, marks.
var standIn = map[Font]Font{Sans: Regular, SansBold: Bold, SansItalic: Regular}

// faceFor is the face that draws r where font is asked for: font itself
// unless only its stand-in has the glyph.
func faceFor(font Font, r rune) Font {
	if !fontByID(font).Has(r) {
		if alt, ok := standIn[font]; ok && fontByID(alt).Has(r) {
			return alt
		}
	}
	return font
}

// hexString writes s as an Identity-H hex string, recording the runes
// used in face for subsetting.
func (p *Page) hexString(s string, face Font) {
	f := fontByID(face)
	p.buf.WriteByte('<')
	for _, r := range s {
		if !f.Has(r) {
			p.missing = append(p.missing, r)
		}
		r = bmp(r)
		p.buf.WriteByte(hexDigits[r>>12&0xF])
		p.buf.WriteByte(hexDigits[r>>8&0xF])
		p.buf.WriteByte(hexDigits[r>>4&0xF])
		p.buf.WriteByte(hexDigits[r&0xF])
		p.recordRune(r, face)
	}
	p.buf.WriteByte('>')
}

const hexDigits = "0123456789ABCDEF"

// bmp folds r into the Basic Multilingual Plane: Identity-H CIDs are
// two bytes, so a rune above U+FFFF, which no face has, draws as
// U+FFFD.
func bmp(r rune) rune {
	if r > 0xFFFF {
		return 0xFFFD
	}
	return r
}

// Words draws words on one line starting at (x, y) in the current
// font, advancing gaps[i] thousandths of an em between words[i] and
// words[i+1] (so len(gaps) == len(words)-1). Identity-H text ignores
// the Tw word-spacing operator, so justification is expressed as TJ
// position adjustments -- integers, keeping output deterministic.
func (p *Page) Words(x, y float64, words []string, gaps []int) {
	if len(words) == 0 {
		return
	}
	p.buf.WriteString("BT\n")
	fmt.Fprintf(&p.buf, "/%s %s Tf\n", string(p.font), ff(p.size))
	fmt.Fprintf(&p.buf, "%s %s Td\n", ff(x), ff(y))
	p.buf.WriteString("[ ")
	for i, w := range words {
		if i > 0 {
			// TJ subtracts the number from the advance; negative
			// values move right by gap/1000 em.
			fmt.Fprintf(&p.buf, " %d ", -gaps[i-1])
		}
		p.tjRuns(w)
	}
	p.buf.WriteString(" ] TJ\nET\n")
}

func (p *Page) recordRune(r rune, face Font) {
	if p.used == nil {
		p.used = make(map[Font]map[rune]bool)
	}
	if p.used[face] == nil {
		p.used[face] = make(map[rune]bool)
	}
	p.used[face][r] = true
}

// Line strokes a line from (x1, y1) to (x2, y2).
func (p *Page) Line(x1, y1, x2, y2, width float64) {
	fmt.Fprintf(&p.buf, "%s w\n", ff(width))
	fmt.Fprintf(&p.buf, "%s %s m %s %s l S\n", ff(x1), ff(y1), ff(x2), ff(y2))
}

// RGB sets the non-stroking (text and fill) colour, each component
// from 0 to 1: the colours of table cells in the form layout, the one
// place pica sets colour; everything else is gray.
func (p *Page) RGB(r, g, b float64) {
	fmt.Fprintf(&p.buf, "%s %s %s rg\n", ff(r), ff(g), ff(b))
}

// Fill paints the rectangle with its lower-left corner at (x, y), w
// wide and h high, in the non-stroking colour (Gray or RGB).
func (p *Page) Fill(x, y, w, h float64) {
	fmt.Fprintf(&p.buf, "%s %s %s %s re f\n", ff(x), ff(y), ff(w), ff(h))
}

// Form draws the document form registered under name (Doc.AddForm)
// with its origin at (x, y), scaled by scale: a form w x h units
// high covers w*scale x h*scale points.
func (p *Page) Form(name string, x, y, scale float64) {
	fmt.Fprintf(&p.buf, "q %s 0 0 %s %s %s cm /%s Do Q\n", ff(scale), ff(scale), ff(x), ff(y), name)
}

// Gray sets the non-stroking (text) gray level: 0 black, 1 white.
func (p *Page) Gray(level float64) {
	fmt.Fprintf(&p.buf, "%s g\n", ff(level))
}

// StrokeGray sets the stroking (line) gray level.
func (p *Page) StrokeGray(level float64) {
	fmt.Fprintf(&p.buf, "%s G\n", ff(level))
}

// content finalizes and returns the content stream.
func (p *Page) content() []byte {
	return []byte(p.buf.String())
}

// EmWidth returns the font's default advance in ems (0.6 for
// JuliaMono). Monospace layout math belongs on this number, not on a
// caller-side constant, so geometry follows the embedded font.
func EmWidth(font Font) float64 {
	return float64(fontByID(font).DefaultWidth) / 1000.0
}

// Width returns the rendered width of s in points for the given
// font and size, matching what Text draws.
func Width(s string, font Font, size float64) float64 {
	return float64(Measure(font).Width(s)) * size / 1000.0
}

// Measurer reports text widths for one font in thousandths of an
// em, independent of point size. It satisfies pica.Measurer
// structurally, connecting the line breakers to real font metrics.
type Measurer struct {
	font Font
	f    *ttf.TTFont
}

// Measure returns the Measurer for an embedded font.
func Measure(font Font) Measurer { return Measurer{font, fontByID(font)} }

// Width returns the advance width of s in thousandths of an em: the
// advances of its runes, each in the face that draws it, plus kerning
// between neighbours in the font. This is the measurement that TJ
// rendering reproduces exactly.
func (m Measurer) Width(s string) int {
	total := 0
	prev := rune(-1)
	for _, r := range s {
		if !m.f.Has(r) {
			total += fontByID(faceFor(m.font, r)).Advance(r)
			prev = -1
			continue
		}
		total += m.f.Advance(r)
		if prev >= 0 {
			total += m.f.Kern(prev, r)
		}
		prev = r
	}
	return total
}

// Space returns the interword space advance in thousandths of an em
// (ttf.Parse sets DefaultWidth from U+0020).
func (m Measurer) Space() int { return m.f.DefaultWidth }

// AvgAdvance returns the font's average lowercase a-z advance in
// thousandths of an em: the "characters per line" unit that lets a
// proportional layout honor a rune-count .width. For a monospace
// font this equals the uniform advance.
func AvgAdvance(font Font) int {
	f := fontByID(font)
	total := 0
	for r := 'a'; r <= 'z'; r++ {
		total += f.Advance(r)
	}
	return total / 26
}

// ff formats a float for PDF output (up to 4 decimals, trimmed).
func ff(v float64) string {
	var buf [24]byte
	s := string(strconv.AppendFloat(buf[:0], v, 'f', 4, 64))
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}
