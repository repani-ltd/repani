# pica

A minimal, troff-inspired source language and typesetter.
Documents are parsed once into a typed block model and exported by
writers: a fixed-width text page (for byte-frugal transports like
Quietcasting), a PDF in the layout the document's trailer names --
an N-column flow, a single-column report or a ruled form; its prose
proportional by default, monospace with `.font mono` -- and a semantic
HTML `<article>` fragment (`pica
html`), which with `-txtar` assembles a whole page from one archive
holding the document, a Go html/template, facts and raw fragments.

The design center is the language (see `doc.go` for the spec):

- **Fill mode by default.** Plain lines are paragraphs; the writer
  owns wrapping, hyphenation (Knuth-Liang, English + Greek
  embedded), and justification (Knuth-Plass with a gap-aware cost;
  proportional text adds GPOS kerning, interword shrink, and
  hanging hyphens). Authors never state widths in content, and
  nothing they write is cut: what is too long for its line turns
  over.
- **Explicit structure, closed vocabulary.** `# heading` and
  `## subsection` (two levels, permanently), `---` rules,
  `.fmt … .end` tables (columns fitted to their cells, `.fmt L N P`,
  or given widths, `.fmt 12L 9N *P`; further `.fmt` lines change the
  format, `^` columns continue the box above; cells wrap by default,
  `!` clips, `N` columns align on the decimal point, `P` columns
  hold prose set in the body face, `=` rows are bold totals, `..`
  rows are notes, set small), `.pre [N] … .end` verbatim blocks,
  `.quote … .end` quotations with `.attrib`, `.item` lists,
  bulleted or numbered (`.item 3. …`), `.link URL [TITLE]` link
  references (clickable in the PDF), `.by`/`.date` bylines,
  `.rights` imprint/copyright (a page footer in the PDFs, a closing
  line in text), `.rem` comments. Unknown dot commands are parse
  errors, never silent passthrough; additions must pass the five
  tests of DESIGN.t, "Growing the vocabulary".
- **Self-contained documents.** Width, paper, columns, and body
  face live in a layout trailer (`.width` / `.paper` / `.cols` /
  `.font`, defaults 80/a4/1/sans -- an attribute-free document is
  a single-column page; `.font mono` sets the PDF on the text page's
  grid; hyphenation always uses every embedded pattern set).
  No formatting flags anywhere: the same source always produces the
  same output -- the PDF byte-identically (no timestamps).
- **Zero wire cost.** Every typeset command is consumed at
  typesetting time; a rendered text page carries only content plus
  the wire's own markup.

## Packages

The module splits by audience (the ledger for the split is
DESIGN.t §10):

- `pica` (root) -- the language: `Parse`, the text page, the HTML
  fragment, and a board for a screen (`Doc.Raster`,
  `repani.com/typeset/raster`). It imports the typeset primitives and no font, so wire
  clients parse without any.
- `press` -- the compositor behind `press.PDF`, which sets the
  document in its trailer's `.layout`: flow (the document rendered
  as itself), report (house stationery) or form (ruled boxes). The
  Repani mark is its one option: publishing policy, passed where
  the PDF is made.
- `desk` -- pica copy from data: the template vocabulary (the house
  formatting of `repani.com/typeset/format`, and `table`), and
  `Render`, which parses its output before returning
  it, so a generator never ships an invalid document.
- `pdf` -- PDF primitives and the embedded JuliaMono and Fira Sans.
- `cmd/pica` -- the CLI, a thin flag surface over all of it.

## pica

`cmd/pica` is the toolchain: one generation stage, then a writer.

    pica render page.tmpl page.data        # Go template -> source doc
    pica render ... | pica text            # source -> text page
    pica render ... | pica pdf -o p.pdf    # source -> PDF, in its .layout
    pica spec                              # the language reference
    pica check page.t                      # parse and lay out, report errors

`spec` and `check` are the two oracles that make reading this
repo's source unnecessary for authoring: the reference is embedded
in the binary (it is `doc.go`'s package comment, so it cannot
drift from the parser), and validation errors are loud and carry
line numbers.

`render` executes Go text/templates (via `desk`) over records
(`page.data`, read by the `page.rec` beside it; `rec spec`), FACT or
JSON, with the house
value formatters (round, decimal, amount, trunc, pad, join,
shortTime, shortDate, dur) and one structure helper, `table`, which
emits a `.fmt` table block from a rows slice plus field names
(sparing templates the range boilerplate) -- no layout functions exist, and the output is
parsed before it is written, so an invalid render is an error,
never output. The PDF writers derive their body point
size from the document geometry (columnWidth / 0.6em / `.width`;
average lowercase advances in the sans face), so a text page and
a PDF column hold the same character density. Prose is justified in
the sans face and ragged in mono, with orphan/widow control (splits
keep >= 2 lines on each side); headings are scaled by level and kept
with their story, split tables repeat their headers (notes riding
their rows), `.pre` blocks stay whole unless no column holds them,
and a last page of several columns is balanced. The headings are the
PDF's bookmarks. `.layout report` is the same engine in a
single-column identity: left title block, hairline table rules,
"Page N of M" footer. `.layout form` is its own driver, for sheets
built of tables: every box ruled, rows measured in points, boxes
running down rows, cell colours.

`example/` holds four official documents, each enforced by golden
tests:

- a complete data-driven bulletin (template + txtar): wrapped
  English and Greek prose, tables at two widths, a `.pre` METAR
  line, `.link` sources --

      pica render -txtar example/page.tmpl example/content.txtar | pica text

- `triptych.t`, the self-describing newspaper: quotations,
  bulleted refusals, a glossary table that splits with its header,
  a ledger with a repeated lead-in, and a priced table showing
  subsections, decimal-aligned N columns, small notes, and a
  bold total (`pica pdf`);
- `statement.t`, the client report: heading hierarchy, annotated
  N-column tables with totals, settlement details in `.pre`,
  disclosures as items, a `.rem` provenance line that never
  renders (`.layout report`);
- `harbour.t`, the notice board: labelled entries (`.term`) and
  emphasis, English and Greek, in one narrow column.

## pdf/

A zero-dependency PDF 1.3 writer: subset-embedded TrueType
(JuliaMono Regular and Bold; Fira Sans Regular, Bold and Italic --
SIL OFL, see `pdf/fonts/README.md` -- Latin, Greek, and Cyrillic; the
mono faces at a uniform 600/1000 em, and drawing what the sans ones
lack), GPOS pair kerning, GSUB tabular figures applied statically at
parse time (digits and the figure space share one advance in both
sans weights), ToUnicode CMaps for selectable text, positioned text,
links, bookmarks, hairlines, grayscale. Nothing else.

## Notes

- Widths count runes, not display cells: double-width (CJK) glyphs
  misalign. The package targets scripts where one rune is one
  monospace cell.
- The hyphenation patterns, in `typeset/wrap/hyphen/patterns/`,
  derive from the TeX patterns; see the README there.
