// The report layout (.layout report, DESIGN.t §7): the same source
// document set as a single-column client report rather than under
// the default masthead — generous margins, a left-aligned title block,
// a "Page N of M" footer. .cols is ignored, a report is one wide
// column, so .width is the report's characters per line.

package press

import (
	"repani.com/pica"
	"repani.com/pica/pdf"
)

// report renders a document whose trailer reads .layout report.
func report(doc *pica.Doc, mark bool) (*pdf.Doc, error) {
	return paged(doc, presentation{
		ncols:  1,
		what:   "a report",
		mark:   mark,
		header: titleBlock,
		footer: func(s *sheet, p *pdf.Page, pg, total int) {
			oneLine(p, s.pageW, s.pageW-2*s.margin, s.margin/2-2, s.t.ps*0.85, s.bodyFont, 0.5, pageOf(s.doc, pg, total))
		},
	})
}

// titleBlock lays out the page-one title block: left-aligned
// title, gray byline, rule; content starts under the rule.
func titleBlock(s *sheet) (float64, func(p *pdf.Page)) {
	ps, measure := s.t.ps, s.headerRight()-s.margin
	titlePt := s.titleSize(max(13, min(22, ps*1.6)), measure)
	title := folded(s.doc.Title, s.titleFont, titlePt, measure)
	titleY := s.topY - titlePt
	headerBottom := titleY - float64(len(title)-1)*titlePt*titleLead
	bylineY := headerBottom - ps*1.5
	var byline []string
	if b := s.doc.Byline(); b != "" {
		byline = folded(b, s.bodyFont, ps, measure)
		headerBottom = bylineY - float64(len(byline)-1)*ps*titleLead
	}
	ruleY := headerBottom - 8
	colTop := ruleY - s.t.lineH*0.8
	return colTop, func(p *pdf.Page) {
		p.SetFont(s.titleFont, titlePt)
		for i, ln := range title {
			p.Text(s.margin, titleY-float64(i)*titlePt*titleLead, ln)
		}
		p.SetFont(s.bodyFont, ps)
		p.Gray(0.4)
		for i, ln := range byline {
			p.Text(s.margin, bylineY-float64(i)*ps*titleLead, ln)
		}
		p.Gray(0)
		p.StrokeGray(0)
		p.Line(s.margin, ruleY, s.pageW-s.margin, ruleY, 0.75)
	}
}
