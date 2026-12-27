// The default presentation: the document rendered as itself, with
// a masthead page-one header and the column count the trailer
// declares. Geometry comes entirely from the document's layout
// trailer (self-contained: same source, same PDF bytes); the body
// point size is derived from column width and .width.

package press

import (
	"fmt"

	"repani.com/pica"
	"repani.com/pica/pdf"
)

// mastRuleGap is the extra white on each side of the masthead rule.
const mastRuleGap = 4.0

// PDF renders a parsed document in the layout its trailer names:
// flow, the default (this file: a masthead, .cols columns), report
// (report.go) or form (form.go). mark paints the Repani mark top-right
// of page one: publishing policy, chosen where the PDF is made, never
// in the document.
func PDF(doc *pica.Doc, mark bool) ([]byte, error) {
	if doc.Trailer.Font == "sans" {
		doc = doc.Dashed()
	}
	switch doc.Trailer.Layout {
	case "report":
		return report(doc, mark)
	case "form":
		return formPDF(doc, mark)
	}
	ncols := doc.Trailer.Cols
	return paged(doc, presentation{
		ncols:  ncols,
		mark:   mark,
		what:   fmt.Sprintf("%d columns", ncols),
		header: masthead,
		footer: func(s *sheet, p *pdf.Page, pg, _ int) {
			// Bottom margin line, centered: the page number alone,
			// or joined to the rights notice in one combined footer.
			num := fmt.Sprintf("- %d -", pg+1)
			if s.doc.Rights != "" {
				num = fmt.Sprintf("%s · page %d", s.doc.Rights, pg+1)
			}
			oneLine(p, s.pageW, s.pageW-2*s.margin, s.margin/2-2, s.t.ps*0.9, s.bodyFont, 0.4, num)
		},
	})
}

// masthead lays out the page-one masthead band: the title sized to
// fill the measure, a centered gray dateline when the document has a
// byline, and a rule under both.
func masthead(s *sheet) (float64, func(p *pdf.Page)) {
	// The masthead stays centred on the page; with the mark on it
	// is measured against the width that keeps it clear of the mark
	// on both sides.
	usableW := 2 * (s.headerRight() - s.pageW/2)
	ps, mastPt := s.t.ps, s.titleSize(30, usableW)
	title := folded(s.doc.Title, s.titleFont, mastPt, usableW)
	mastBottom := s.topY - mastPt*(1.35+float64(len(title)-1)*titleLead)
	headerBottom := mastBottom
	var byline []string
	if b := s.doc.Byline(); b != "" {
		byline = folded(b, s.bodyFont, ps, usableW)
		headerBottom -= ps * (1.5 + float64(len(byline)-1)*titleLead)
	}
	ruleY := headerBottom - mastRuleGap
	colTop := ruleY - mastRuleGap - s.t.lineH*0.6
	return colTop, func(p *pdf.Page) {
		centered(p, s.pageW, s.topY-mastPt, mastPt, s.titleFont, 0, title...)
		centered(p, s.pageW, mastBottom-ps, ps, s.bodyFont, 0.4, byline...)
		p.StrokeGray(0)
		p.Line(s.margin, ruleY, s.pageW-s.margin, ruleY, 1.0)
	}
}
