# pica (repani.com/pica)

Text typesetting library: the language, paragraphs and tables (the root
package; it imports only the primitives `typeset/tbl`, the table
language and its grid, and `typeset/wrap` with `typeset/wrap/hyphen`,
the line breaker and its hyphenation, DESIGN.t sections 16 to 18,
`typeset/raster`, the board `Doc.Raster` sets a document on, section
30, and `golang.org/x/text/unicode/norm`, which Parse reads a source
through; its writers are `text.go`, `html.go` and `raster.go`), with PDF primitives (`pdf/`, `pdf/ttf/`), the compositor
and its layouts (`press/`: `press.PDF`, which sets a document in its
trailer's `.layout` -- flow and report on the paged driver, form on
its own, `press/form.go`, DESIGN.t sections 24 to 26 -- and
`press.Check`, the same without the pages),
the copy desk (`desk/`: the template vocabulary and the validating
`Render`; values are formatted by `repani.com/typeset/format`), and
the `pica` CLI (`cmd/pica`), a thin flag surface over all of it. The
design ledger for the split is DESIGN.t section 10.
