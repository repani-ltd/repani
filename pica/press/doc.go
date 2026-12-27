// Package press prints parsed pica documents as PDF: the
// compositor (blocks to styled lines, column flow, the paged
// driver) and the form's own. PDF sets a document in the layout its
// trailer names -- flow, the document rendered as itself; report, one
// column under a title block; form, ruled boxes -- and every other
// parameter comes from the trailer too, so the package exposes no
// layout options by construction, and the same source always
// produces the same bytes. Check is PDF without the pages, for the
// error alone.
//
// PDF's one option is the mark, because an imprint is publishing
// policy, chosen where the PDF is made, never in the document.
//
// The presentation seam (chrome hooks over the paged driver) is
// deliberately unexported: DESIGN.t section 5 reifies it as a
// display list of positioned ops when the first non-PDF backend or
// viewer arrives, and this package is where those backends will
// live as siblings of draw.go.
package press
