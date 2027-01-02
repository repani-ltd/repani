Design notes: pica as a troff successor

Status: what this document records is built, unless its section says parked or
not implemented. Sections stand in the order of their decisions, and a later one
overrides an earlier. doc.go is the reference for the language and the code says
how; this says why. What it told of packages that are gone or were never built
was cut on 2026-12-27, down to the rules that still hold; git has the rest. Read
CLAUDE.md first. References below name functions and files; locate them with go
doc -u -short and grep.

# 1. The thesis

pica grows into a troff-like typesetting system that keeps troff's temperament —
imperative streaming galley model, line-oriented plain-text source, terse
dot-commands, pipeline-friendliness — but has no macro language at all.
Extension happens in Go, against a typed API. The .table command is the
precedent and the pattern.

## Why no macro language

Troff's brittleness has four root causes, and every macro language shares some
of them:

.item 1. Rescanning. Macro bodies are captured text re-read through the input
machinery, so escape evaluation time is encoded in backslash count (\n vs \\n vs
\\\\n). This is ~70% of troff's fragility. TeX has the same disease via token
rewriting.
.item 2. Stringly-typed global state. Registers/strings/macros share one flat
namespace; packages collide by construction; dimensions and booleans are all "a
number register".
.item 3. Diversions are macros. Captured output is stored as replayable input,
so measuring a box means diverting and reading side-channel registers, and
replay may behave differently in a new context.
.item 4. Silence on error. Unknown request = line silently dropped.

Historically macro languages existed because users couldn't recompile the
formatter. With agents writing extension code, that rationale is gone. Go gives
the extension layer a type system, tests, debugger, and package management for
free; compile errors + tests give an agent a feedback loop no macro language
ever had.

## The architecture

.item Document layer: fully declarative, zero programmability. Content lines
+ .command lines. A document is inert data — this is also the security boundary
(rendering an untrusted document never executes code).
.item Every dot-command is a registered Go handler receiving a parsed region and
a capability-scoped context. A "macro package" is a Go package that registers
commands (an -ms equivalent is import "pica/ms").
.item The one in-band definition facility is .alias (not yet designed in
detail): single-pass substitution of parsed content, positional interpolation
only, no recursion, no conditionals. Deliberately crippled so it cannot grow
into a macro language. Anything needing logic graduates to Go.
.item Distribution: the shipped pica binary is batteries-included (rendering
plain documents never needs a Go toolchain). Extenders treat their document repo
as a Go module: a ten-line main.go imports pica commands + their handlers; go
run . renders; go.mod pins the document↔package version coupling (a problem
troff never solved). Go plugin is explicitly rejected (platform-limited,
version-locked). An xcaddy-style builder is a later option if third-party users
appear.
.item API discipline (critical): handlers must NOT receive a *Formatter or any
grab-bag of mutable engine state — that recreates troff's global register soup
in Go. Each hook point gets a parameter object exposing only what that hook may
do (e.g. a page handle with Remaining() / Reserve() but no galley writer). The
contract is enforced by what is unreachable, not by documentation.

## Known costs, accepted

.item Documents are no longer self-contained single files; the repo/module is
the distribution unit.
.item Macro changes add a go build to the edit-render loop (~1–2 s warm).
.item The two-line one-off (.de-style shortcut) is covered only by .alias.

## No intermediate output language (decided 2026-07-22)

There is deliberately NO ditroff-style device-independent output format. Each
output device is a Go backend consuming post-layout values (composed lines /
flowed columns) in-process, with full Go available. Rationale: the interchange
format is Go types — type-checked, compiler-versioned, no parser, no x X-style
escape hatch (capabilities are typed fields, e.g. sline.href). Same reasoning
that killed the macro language.

Discipline that replaces the format:

.item The shared core owns measurement, wrapping, and flow; backends own only
drawing. Layout decisions must never be re-implemented per-backend (guard
against text/PDF drift; today both go through pica wrapping and the
source-declared .width — keep it that way).
.item fblock/sline stay unexported inside cmd/pica until a second real backend
forces promotion to a shared package; that promotion is a design event (it makes
them the load-bearing contract ditroff's format was). (Refined 2026-08-29: the
address is now pica/press (§10) -- a relocation, not the promotion; fblock/sline
remain unexported there and the event above is still pending.)
.item A debug backend that dumps composed values as text is fine for inspection
but must never become a contract.

Refined 2026-07-31: the display list (§5) reifies the draw boundary as Go values
— still no serialized format, no parser. The discipline above stands unchanged;
what §5 settles is the shape of the values backends consume once a second
backend exists.

## Semantic markers, never style commands (decided 2026-08-05)

The document layer contains zero presentational instructions, and that is a
rule, not an accident: authors state what things ARE (# heading, .quote, = total
row, .. note, N numeric column); writers own how everything looks. Bold is a
rendering some writers give some constructs — never something a document can ask
for. Two enforcing arguments:

.item Every construct must render in every writer, including the fixed-width
text page. Semantic constructs degrade gracefully (a total row becomes a dash
rule, a heading stays a marked line); "bold" has no monospace-text rendering at
all — a style command would be the first construct a first-class writer must
silently drop.
.item Presentation-free documents are what keep "same source, N writers" true —
and volume document fleets uniform, since authors cannot restyle statement
#4,017 differently from #4,016. \fB is how troff documents rotted; the writer
owning emphasis is the same principle as the writer owning widths.

Headings and totals both render bold; they share presentation, not meaning — and
meaning is the interface. sline.style is the shared rendering channel inside the
engine and stays unreachable from the document.

When emphasis-in-prose demand fires, the addition is another semantic marker
specific to the need (a lead-in construct, not "bold"), with its text rendering
defined at birth. Note the deeper boundary waiting there: inline anything would
be the language's first in-content syntax — content is escape-free verbatim text
by design — so that step needs its own recorded decision, never a side effect of
wanting emphasis. (2026-08-24: the demand fired and the decision is recorded,
§9. 2026-09-02: the lead-in construct itself entered as .term, §11.)

2026-08-05: =, .., and N are KEPT as permanent language surface regardless of
how the bank-report demand develops — all three are semantic (a total, an
attachment, a column data type), each with a text-writer rendering; none is a
style command.

## Items fill like prose (decided 2026-08-10)

The .item text was the one place an author had to manage source line length: its
TEXT ended at the command's line, so hard-wrapping an item — legal and idiomatic
for every paragraph — silently split it into an item plus an orphan paragraph. A
real document (qcrf's SPEC.t, agent-authored with uniformly hard-wrapped source)
hit exactly this, and pica check had nothing to say: silent structural
corruption, the language's own named enemy. Now an item's text fills exactly as
a paragraph does — the command's line plus following unmarked lines, ended by a
blank line or any marked line (.rem transparent, as for paragraphs). The
asymmetry is gone: hard-wrapped source means the same thing everywhere. Cost
accepted: a paragraph can no longer directly follow an item without a blank line
— an ambiguous pattern no real document used.

Same day, presentation-side: a tight item run in which any item turns over gains
half-line gaps between items in the PDF writers — conditional like the table
row-pitch policy, quantized to the half-line, the spacer glued into each item's
last seg so a split can never strand a gap at a column top. The text page stays
tight (no half-line in the medium).

## The command-existence test (decided 2026-08-07)

A dot-command earns core existence when all three hold:

.item 1. it carries meaning no other construct carries;
.item 2. every writer has an honest rendering of it; and
.item 3. the meaning is universal to documents, not to a domain.

Corollaries, each closing a tempting wrong door:

.item No layout-position commands (.subheader and kin): they name where
something renders, not what it is — the style-command sin one level up. Erased
meaning is unrecoverable downstream: .date can feed /CreationDate, future PDF/A
XMP, a pipeline sort key; a "subheader" string can only ever be drawn.
.item No per-presentation command sets. Presentations are writers; writers
consume shared semantics and never own vocabulary (broadsheet and report render
the same .by/.date differently with zero presentation syntax). The §1
extension-package layer is for semantic DOMAINS (a financial package registering
financial constructs — passes tests 1–2, fails 3 for core), not for
presentations. Presentation-specific commands are presentation leaking into
documents.
.item No generic .meta key value escape hatch: a flat stringly-typed namespace
replacing typed fields is the register soup in miniature.

Reviewed under the test, 2026-08-07: .by and .date are KEPT as core commands —
authorship and date are the most universal document metadata there is (Dublin
Core creator/date, -ms .AU/.DA), every writer renders them, and their typed
meaning is load-bearing for future PDF metadata.

Admitted under the test, 2026-08-10: .rights — imprint/copyright metadata
(Dublin Core rights/publisher; -mm's .PF ancestry for the rendering). The PDF
writers join it to the page number in one small gray centered footer line on
every page (a left/right split was tried first and rejected for symmetry;
centered-combined also survives the thin newspaper margin, where a stacked
second line would fall inside printers' unprintable zone); the text page closes
with it as a final line (no per-page footer in the medium — the honest form,
like the total row's dash rule). The name .footer was rejected first: it names
where, not what — the layout-position corollary's first live test. Once, before
content, like .by; the semantic field can feed XMP dc:rights when the PDF/A
trigger fires.

## Naming and the DESIGN.t sufficiency check (2026-08-07)

The language and tool are both called pica for now — three names (typeset, pica,
plus a language name) confuse more than they distinguish at this stage. If the
tool ever serves external users and needs a formal language spec, naming happens
then ("galley" was the leading candidate: set matter before page makeup, which
is exactly what a document here is).

Dogfooding DESIGN.t against the language found one real gap and two
confirmations. Added: ## heading — a second heading level, capped at two
permanently (### errors; man's .SH/.SS ran fifty years on two). Both levels pass
the command-existence test, and the presentation side was independently
anticipated by §7's parked heading roles — need arriving from both sides at once
is the strongest build-trigger there is. (Both levels rendered body-size bold
for two days; heading roles landed 2026-08-07 — see §7.) Confirmed rather than
added: no inline markup (identifiers read fine bare, and mono presentations show
no distinction anyway) and no nested items (nesting is where markdown's
complexity lives).

# 2. The footnote design (decided 2026-07-22, not implemented)

Of troff's three stress cases two are values that flow already handles. A keep
is an fblock, a measured box that splits or does not (atomic, keepNext, repeat);
columns are a capacity handed to flow, which is a pure function, so a last page
is balanced by running it again. That is the house idiom: lay out again with a
pure function, never through mutation hooks.

Footnotes are the third, and nothing expresses them today: a note takes room
from the page its reference lands on, and no channel leads from what was placed
back to how much fits. The design, for the document that demands them (§4):

.item A composed line may carry composed blocks, the bodies of its notes. Floats
and margin notes would ride the same way.
.item A note at the foot of its own column only looks forward: a line is placed
if its note fits the column too, else both move on.
.item Notes across the page are a fixpoint: flow the page, add up the notes that
landed on it, flow it again with that much less. One monotone rule keeps it from
oscillating: a reference once pushed off a page stays off it.
.item An extension writes composers only, block to fblock; the fixpoint lives
once, in flow.

# 3. Variable-width fonts (stages 1–3 and 5 DONE 2026-07-22)

Implemented: Measurer interface + Line type in wrap.go (monospace is the Mono
measurer; all golden tests unchanged), WrapLines/JustifyLines as the measured
structured primitives, Fira Sans Regular+Bold embedded (pdf.Sans/pdf.SansBold),
pdf.Measure (milli-em widths), pdf.AvgAdvance, Page.Words (TJ-array
justification — note: PDF's Tw word-spacing operator does NOT apply to 2-byte
Identity-H text, so gaps are TJ position adjustments in integer thousandths of
an em), the .font mono|sans layout attribute, and the broadsheet sans path (typo
struct; prose/headings/links measured, pre+tables stay mono at the size
where .width runes fill the column). .width now means "average lowercase
advances per line" under sans — same visual density contract.

Stage 4 (proportional table cells) is REJECTED (2026-07-28) — tables and
verbatim blocks stay monospace in both modes as deliberate typography: mono
tables in a sans page read as set data, the stage is the most invasive remaining
item (formatCell's pad-with-spaces dies, Layout returns structured cells), and
no document wants it. This is a settled decision, not pending work. Amended
2026-07-31: the bank-report document class fired a real-document trigger; stage
4 is reopened narrowly — numeric columns only, where statically-applied tabular
figures preserve the character-grid model (§6). The rejection of proportional
text cells stands.

The breaker was unit-agnostic and flow counts lines, so neither changed; what
broke was that a line stopped being a string and became words with gaps. Widths
are integers throughout, because the breaker compares costs and the PDF is
byte-identical. Pairs are kerned (GPOS); shaping and ligatures are out of scope.

# 4. Parked work and its triggers (reframed 2026-07-28)

Variable-width fonts are done (stages 1–3, 5; stage 4 rejected — see §3).
Nothing below is scheduled; every consumer today is first-party, in one repo,
feeding one binary, and building extension machinery ahead of that demand is the
register-soup essay's own sin. Each item instead has a trigger, not a date:

.item Footnotes — parked. The design is settled (§2: attachments + transactional
per-column placement first, page-spanning via the reflow fixpoint with the
monotone-eviction rule); its value today is as a written-down decision. Build
when a real document demands notes.
.item Composer registry — wait for the second real backend or the first external
extender. compose's switch is the right implementation at N=1.
.item .alias + doc-repo-as-module — design only when repeated authoring pain
appears in real documents; the packaging story rides with the registry.
.item .lang — REMOVED 2026-08-09, the command audit's one cut. By doc.go's own
admission it existed "for when sets sharing a script are added" — a command
admitted for a hypothetical future, which the vocabulary gate's demand test
forbids. The embedded sets (en, el) are script-disjoint, so the merged all-sets
hyphenator is correct for every expressible document; removal also deleted
Layout.Lang and the lang parameter from all three exported wrap primitives.
Re-admit when either trigger fires, designed for whichever demand arrives: (a) a
same-script pattern set lands (the original rationale), or (b) PDF /Lang or
PDF/A metadata needs a document language — in which case the right command is
BCP 47 metadata, not a pattern selector.
.item Images — parked; no image block exists. If a real document forces one, the
boundary is settled (2026-07-31): block-level only, height snapped to whole
multiples of the leading, no floats, no inline images, no text runaround.
Block-level keeps the breaker's measure constant per paragraph, so wrap/justify
never learn images exist; grid-snapping keeps flow's integer line-count model
intact — an image is just an atomic fblock of whole-line height (caption =
ordinary gray block via keepNext) — and preserves the cross-column baseline
grid, a broadsheet virtue in itself. Everything past this line (runaround,
floats, inline placement) is where the second 90% of the complexity hides, and
none of it is needed for a broadsheet. Grayscale-at-ingest is the leaning: a
stance, not a limitation.

# 5. The display list (decided 2026-07-31, not implemented)

The first backend that is not a PDF, a viewer on a screen, turns the draw calls
into values: a retained list of positioned operations that the compositor
returns and every backend runs through. It refines §1's rule against an
intermediate language and does not reverse it: Go values in one process, no
serialized form, no parser. Trigger: that backend, or the start of a viewer.
Until then drawColumn's calls to pdf.Page are right for one.

.item VALUES, NOT A RENDERER INTERFACE. A viewer lays out once per reflow and
draws every frame, so it iterates a list and does not call the producer again;
and a test compares values.
.item FOUR OPERATIONS, each whole, no state between them: a run of text, a rule,
a link, the page. No paths, transforms or clips, and colour in table cells only
(§25).
.item A RUN IS ONE COMPOSED LINE: origin, face, size, gray, and each word's
advance from its start in em-thousandths, so that a backend needs no metrics. It
is never clipped to its column, for the hanging hyphen protrudes on purpose.
.item INTEGERS THROUGHOUT, the origin at the top left and y the baseline. PDF
alone counts upwards, and turns the page over at its own boundary.
.item AFTER FLOW, and thrown away when the layout changes. The archival format
is the source.
.item CHROME IS OPERATIONS LIKE THE REST -- masthead, gutter rules, page numbers
-- which the presentation emits and a backend cannot tell from content.

# 6. Financial tables (decided 2026-07-31)

Driver: bank-style reports — the first real document class pressing on tables.
Two needs: sub-line annotations (a note under a table title, or under a value in
a cell) and numbers that align in proportional type. Both resolve without
touching flow's outer contract, the display list (§5), or the language's
tightness.

## Half-line notes (the size quantum)

.item Sizes are roles, quantized to the grid — a note line occupies exactly half
the body leading. Not free point sizes: the closed-set stance extended from
faces to sizes. Not a block type either — a .notes block may come later; nothing
here precludes it. (Originally "two sizes only: full and half"; the set grew to
{display, heading, full, half} on 2026-08-07 per §7's heading roles — still
closed, still whole half-units.)
.item Flow counts half-lines: a mechanical ×2 on seg heights, capacity, and
minKeep; block totals snap to whole body lines at placement (the §4 grid-snap
principle again), so prose never learns half-lines exist and the cross-column
baseline grid survives.
.item In mono, a half-size note line holds exactly 2×.width runes — the
arithmetic stays character counting.
.item Note lines join their row's seg, so a note can never orphan from its value
at a split; a note row after the header rides in the repeat segs and reappears
when a table carries over — the header-replay feature composing at zero cost.
.item Half of 12pt leading puts glyphs near 5pt, legal-disclosure small.
(2026-12-27: too small to read. A sans document's notes set at 0.7 of the
table's size on the same half-line, §28.)

## .table grammar extensions

Spec today: "3L *L 4R!" — width (or *), align L/R/C, optional ! clips. Two
extensions:

.item N align class (tbl heritage — troff tbl's n aligned on the units digit):
align on the decimal separator; column width = widest integer part + separator +
widest fraction. Ships in mono first — pure character counting, no font work —
and becomes digit-unit arithmetic under tabular figures with no grammar change.
Detail to settle at implementation: accounting negatives (1,234.56) reserve a
trailing paren slot when any cell in the column uses them.
.item Note rows: a row prefixed .. renders half-line under the previous row,
cells aligned to the same columns; an empty cell means no note there. A note row
directly after the header row is the table-title explanation — one mechanism for
both uses. (Marker syntax provisional; settle with the first implementation.)

(2026-08-05: N, .., and the later = total row are kept as permanent language
surface — see §1's semantic-markers rule.)

## Tabular figures (probe facts, tmp/digitcheck, 2026-07-31)

Embedded Fira Sans advances in milli-ems:

.item Default figures are proportional (1=433, 0=558, 8=551): sans numbers do
not align today — which is what the §3 stage-4 rejection was protecting.
.item Figure space U+2007 = 560 in Regular AND Bold: the tabular variants exist
behind GSUB tnum (unparsed — pdf/ttf reads GPOS only), and matching advances
across weights would mean a bold totals row aligns digit-for-digit with regular
body rows. Verify post-remap.

Decision: apply tnum statically at embed time. Parse GSUB SingleSubst (lookup
type 1 — simpler than the PairPos machinery gpos.go already has, same coverage
tables) and remap the ten digit codepoints in CharToGID to their tabular
variants. No shaping engine, no runtime feature toggles: "figures are tabular"
is a house decision like the four faces. Consequence: digits and figure space
share one advance, so formatCell's padding model survives for numeric columns in
sans — pad with U+2007 and the character grid is exact.

## Order of work (1–4 DONE 2026-08-04)

.item 1. N class in mono — done.
.item 2. Half-line note rows — done.
.item 3. Static tnum remap in pdf/ttf — done; verified: all ten digits and the
figure space share one 560 milli-em advance in BOTH Fira Sans weights (bold
totals align with regular rows), and Fira's tnum coverage brings minus and
currency signs along for free.
.item 4. Numeric sans columns — done, via separator anchoring rather than
figure-space padding: numeric cells lift off the mono grid into sans spans drawn
against the column's fixed decimal cell (integer part right-anchored, fraction
tail left-anchored), so alignment is exact by construction whatever the glyph
widths. Text cells stay mono, the deliberate look.
.item 5. Proportional text cells: stay parked per §3's amended rejection;
trigger — a real report that cannot live with mono or clipped text cells.

# 7. The report presentation (decided 2026-08-05)

The broadsheet output judged as a client report reads "internal tool", and the
diagnosis is §5's chrome principle in action: almost the whole gap is
presentation, not engine. Broadsheet is a newspaper identity; reports need a
sibling presentation sharing compose/flow wholesale. pica report is that writer
— same source document, third writer alongside text and pdf, chosen at render
time like the others.

The identity, v1:

.item Geometry: one wide column, generous margins, no gutter rules.
.item Title block, left-aligned: title, gray byline/dateline, rule — no masthead
scaling.
.item Footer: "Page N of M", centered, gray. Page totals are known after flow;
nothing new in the engine.
.item Real rules in tables. The dashed separator row is the text writer's
necessity leaking into the PDF and is the loudest internal-tool signal on the
page. Table separators and total-row rules render as hairlines via styleRule
slines carrying a rune width (rules span the table, not the column); the dash
form remains the text writer's and broadsheet's rendering. The knob is
presentation-owned (typo), not document-owned. Amended 2026-08-09: hairlines are
now universal in the PDF writers — agents choosing report over pdf specifically
for the hairlines were this decision's real-document verdict, real newspapers
rule with hairlines too, and the typo.tableRules knob is deleted. The dash row
is the text writer's alone. In the same change the language defaults moved
to .cols 1 and .width 80: the attribute-free document is now a plain
single-column page, and the newspaper is the presentation you opt into
with .cols 2-6 — report stays the client-statement identity (title block,
footer, margins) and stops being advertised as the generic single-column path.
2026-08-10: the broadsheet margin now derives from .cols the way point size
derives from .width — .cols 1 takes the report's book margin (54pt; pica's two
single-column outputs share one geometry), .cols 2-6 the newspaper's thin 40pt.
Not a knob: geometry stays writer-owned, computed from what the document
declares. A .margin attribute was considered and rejected as the first "render
me in this style" trailer attribute — the slope to .fontsize. 2026-08-10, same
pattern a third time: leading derives from the measure (leadingFor) — 1.25 ems
up to 50 characters per line, 1.35 beyond — the classic rule that longer lines
need more air, and the fix for long-measure pages reading dense ("too bold"):
perceived blackness is page color, and leading is half of page color. Parked
second lever if density still reads dark: swap the sans body weight from Fira
Sans Regular (a sturdy screen-first weight) to Fira Sans Book (the family's
continuous-reading weight; same OFL release, TTF must be added to pdf/fonts).
Note it reflows every sans document — Book's advances differ — so judge on the
leading first.
.item Total rows (core, small): a .table row prefixed = sets bold with a rule
above, kept atomic with its rule. The plain-text writer renders the rule as a
dash row. This is the one language addition; banks close every table with one.

Parked, with triggers (the §4 discipline):

.item Heading size roles — DONE 2026-08-07. The trigger fired on the language's
own design document (11 report pages of flat hierarchy). The closed size set
grew exactly as sketched: sizeRole = {display 4 units/1.5x for #, heading 3
units/1.2x for ##, full 2/1x, half 1/0.5x}; the half bool generalized into the
role, flow needed nothing (units were already the grid), wrap measures shrink by
the glyph scale (2/3 and 5/6 of units). (2026-12-27: both levels open on 4 units
and turn over on 3 and 2, §28.)
.item Row shading (zebra) — needs a filled-rect primitive in pdf/ (gray fill;
the grayscale stance holds). Trivial when wanted; wanted only with a designer's
eye on a real document.
.item Logo chrome — rides the earlier Form-XObject plan; report's title block is
where it lands. Trigger: a real brand asset.
.item Sans text cells — DONE 2026-08-10, narrowed once more: the P column class
declares a prose column (tbl's T{...T} blocks are the ancestor). Mono documents
and the text page lay P out exactly as L; in sans documents the PDF writers wrap
the cell under the real measurer at the column's mono measure and draw the lines
as positioned sans spans at the column's grid offset — the numSpan lift-off
pattern generalized, with row heights correct by construction because
LayoutMeasured owns them. The full proportional grid (columns in points, no mono
skeleton) remains rejected with the original §3 rationale. Follow-up, same day:
the "headers stay mono (a label is data)" call was reversed on review of real
output — a label is NOT data, it is the table's own furniture, read as a phrase
rather than scanned as a grid. The header row is now bold in the body face
(SansBold / Mono Bold), each label honoring its column's alignment (a numeric
column's label right-aligns over its numbers), and the separator rule draws as
one hairline segment per column — restoring the column structure the text
writer's dash runs always carried and the single hairline had flattened.

# 8. Open questions

Open only when their triggers fire; resolved ones removed (fixed-point units
landed as abstract integer measurer units — milli-ems at the PDF layer; .width
under sans is average lowercase advances, §3).

.item Note placement default: per-column vs page-spanning (per-column is cheaper
and cleaner; page-spanning matches the broadsheet identity).
.item .alias exact syntax and interpolation rules.
.item Registry shape: global Register("table", handler) vs a Renderer struct
holding its command set (leaning the latter — global registries are the
register-soup smell in miniature).

# 9. Emphasis, the single inline concept (decided 2026-08-24)

The step §"Semantic markers" reserved for its own recorded decision: emphasis
entered the language as _..._, the first and only in-content syntax. The demand
was long-form prose (blog-form documents mapped onto pica lacked exactly one
thing), and the concept passed the semantic gate that "bold" never can: emphasis
is contrastive stress -- it changes the reading of the sentence -- where bold,
small caps and the rest are stylings a writer already owns. One concept,
deliberately: the document says _stressed_, never italic; each writer renders
the meaning in its own voice (doc.go, Emphasis).

Why the old non-goal fell: it read "the monospace wire cannot express it", and
the chosen marker dissolves that objection instead of overriding it.
Underscore-wrapping is the typescript convention -- typewriter manuscripts
underlined what the typesetter set italic, and plain-text prose has carried
_this_ ever since -- so the text page renders emphasis by KEEPING the markers
verbatim: the marker is its own monospace rendering, the wire carries it
unchanged, and admission test 2 (meaningful in every writer) is passed by the
same fact that had blocked the concept. The mono PDF strokes the underline in
exactly the marker cells it blanks, so the text/mono-PDF identity survives to
the cell; the sans PDF sets Fira Sans Italic measured with its own metrics; HTML
says <em>.

Why no escape, again: the word-boundary gates (doc.go) make interior underscores
literal, so snake_case never matches, and the residue -- prose needing a literal
underscore at a marker position -- goes to .pre, the same answer as literal "|",
"=" and ".." in tables. An unclosed opener is a loud parse error, never a silent
literal.

Bounds set at birth: emphasis is whole-token in the proportional faces (attached
punctuation sets with the word, the compositor's rule); it lives only in flowing
prose (Para, .quote, .item, and since §11 the text of .term) -- headings,
cells, .pre and arguments keep underscores as characters; spans never nest and
never cross a block; and there is no second inline concept. The italic face
exists for this one meaning; a document cannot reach it any other way.

# 11. The labelled entry: .term (decided 2026-09-02)

The lead-in construct §"Semantic markers" reserved in 2026-08-05 ("a lead-in
construct, not bold") entered as .term LABEL with the entry's text on the lines
beneath, the .item shape: a glossary term, a command and what it does, a
facility and its hours. Its troff ancestor is .TP, the tagged paragraph; HTML's
is dl/dt/dd.

The demand that admitted it was found in the language's own documentation: the
command reference in pica spec is a tagged-paragraph list hand-aligned inside
verbatim text, the exact structure the construct names, forced into .pre because
nothing else could hold it. A second family was the first tessera pages
(repani/tessera/examples, 2026-09-02): run-in labels on a notice board (FUEL,
WATER, PORT POLICE), which color had been carrying. Weighed and refused for
those pages first: a headerless two-column table (columnar where the original is
run-in, and emphasis is barred from cells, so a writer cannot single the label
out), and .item with an emphasized label (the bullet and the marker cells cost
rows on a 34-column panel, and the document would be saying stressed where it
means labelled).

Bounds set at birth. The label is a command argument, so it is verbatim (an
underscore in it is a character) and the entry's text is flowing prose (emphasis
lives there). An entry with no text is an error: a label alone is not an entry.
Geometry is the item's without the bullet, so the two lists share one shape: the
label, TermGap (2) spaces, the text run in on the same line, and turnovers
hanging ItemIndent (2). One rule decides run-in versus standing: a label that
leaves the text less than half the width stands on its own line and the text
starts beneath it -- troff's .TP rule for an over-long tag, made deterministic
so every writer counts the same lines (pica.TermRunIn). The text page renders
the run-in structure and nothing else: that structure is the monospace
rendering, which is how the construct passes admission test 2 with no new glyph.
The PDFs set the label in the bold face, the one rendering that bold was always
reserved for (§"Semantic markers": bold is what writers give some constructs,
never what a document asks for); the sans page measures the label with the bold
metrics so the run-in line justifies exactly. The breaker grew a first-line
measure for it (WrapLinesRunIn and kin): the first line of a paragraph sets on
what the lead leaves of it, every later line on the full measure -- the DP
already knew which line was first, since it is the one that starts at word 0, so
the change is a two-line branch in each cost pass.

Refused alongside, with the tests that would readmit them: a severity or alarm
mark on rows and headings (the other thing color carried on the tessera pages --
caution and alert rows, warning headings). It is notice-board vocabulary that no
ordinary document in the corpus uses, where every other command appears in
design documents, reports and prose alike; a marked row says in its data cell
what the mark would say again. Readmission test: a pica-to-tessera writer exists
and its first real page cannot say what it needs with a heading, a .term and the
data in the cell. Also refused: an "ok" degree (normal is the unmarked state),
any mark inside .pre, and any inline mark (emphasis stays the single inline
concept, §9).

# 10. The library packages: press and desk (decided 2026-08-29)

Driver: zine (the broadcast hypertext app over quietcast slots) will embed pica
-- its station generates bulletin pages from data and its PDF button prints them
-- and the compositor lived only in cmd/pica. The command graduated its two
library-shaped layers; what remains in cmd is flag surface, the html page
assembler, and the oracles.

.item pica/press: the compositor (compose, flow, the paged driver, draw) behind
two presentations. press.PDF is the default -- the document rendered as itself,
named by what it produces because the unmarked case carries no genre name (the
old "broadsheet" over-specified: at .cols 1 the same function sets a book page).
press.Report is the marked case, named by what makes it deviate; it is held
loosely (doc.go says so) and may move if house stationery grows weight. The
presentation seam stays unexported so §5 can reify it freely; §5's trigger and
content stand unchanged, only the address moved. The mark and its stream moved
with the driver: an imprint is policy passed where the PDF is made, and both
presentations take it as the one option.
.item pica/desk: the copy desk -- Funcs, the value-formatting vocabulary
(admission rule unchanged: layout belongs to writers, never to templates), and
Render, which executes a template and PARSES the output before returning it, so
a bulletin generator cannot air an invalid page. Data arrives already bound;
loading, the txtar convention, and scheduling stay with callers (the CLI keeps
its loaders; a station keeps its carousel). pica render now validates through
desk -- the one behavioural change, deliberate.
.item Package pica itself imports no font, so that wire clients parse without
one: the typeset primitives (§16 to §18) and golang.org/x/text's normalizer
(§28) are all it needs beyond the standard library. pdf stays primitives. The
naming account: the desk writes copy, the press prints it, pica is the language
between them.
.item The minimal txtar parser was to be duplicated rather than shared (two
consumers of three lines of grammar do not seat a package) -- and then desk's
bound-data contract removed its need entirely, so the one copy stays in cmd. A
second consumer duplicates; a third is the trigger to revisit.

# 12. The grid was a primitive: tab (decided 2026-09-03, retired 2026-10-05)

Layout lives in one place (§1), so what a table does before a cell wraps moved
below pica, into typeset/tab. typeset/tbl took it over with the rest of the
table language (§18), and tab is gone (§19). Its rule stands: a package below
the languages holds no document and no font, and its tests are its contract.

# 13. The typeset family (decided 2026-09-03)

The typesetting libraries share one directory, repani.com/typeset, one package
per member and never one package: a single namespace would land a template
engine, or the hyphenation patterns, on every importer of a column. Every member
is under the primitive rule. One question decides what moves into it: does a
helper's output hold a language's syntax, or only runes? Runes are shared;
syntax stays with its language.

# Admission tests and non-goals (moved from doc.go, 2026-08-20)

These two sections lived in the package comment (so pica spec printed them);
they are maintainer doctrine, not authoring reference, so they moved here. The
spec stays what an agent needs to write documents and run the tool; this
document holds why.

# Growing the vocabulary

The vocabulary stays closed by policy, not accident. A new command enters the
registry only if it passes five tests:

.item 1. It is expressible as a block with a deterministic line count under the
monospace measurer -- the flow arithmetic every keep and split rule relies on
(document metadata like .by lives in the title zone, outside block flow, and
passes by not flowing).
.item 2. It renders meaningfully in EVERY writer, the plain-text page included.
Uniformly invisible (.rem) is meaningful; ignored by one writer but not another
is not.
.item 3. It states content semantics, never geometry: what something IS (a
quotation, an item), not where it goes. Page and column control stay
writer-owned.
.item 4. It has a troff or TeX ancestor to point to (.quote is ms's .QP, .item
is .IP, .rem is troff's comment): four decades of typesetting have already named
most things worth naming.
.item 5. A real document is already waiting to use it: demand precedes entry, so
every command ships together with its first user. A command admitted for a
hypothetical future is a permanent promise made on no evidence -- the other four
tests measure quality, this one measures need.

# Non-goals

No SECOND inline concept (emphasis, admitted 2026-08-24 as the single one,
retired the older "no inline emphasis" entry -- §9 records why its rationale
dissolved), no third heading level (two, permanently), no block nesting, no
page-control commands in content, and no round-tripping: rendered output is a
final artifact, not re-parseable source.

# 14. format and desk (decided 2026-09-05)

The stylebook, §13's first member after tab, was split by that question and
retired. The value functions are repani.com/typeset/format, plain Go that knows
no language; the template vocabulary over them, the table helper and Render are
pica's desk. A writer that wants no templates imports format and nothing of
pica. Loading data stays with the CLI (§10): the loaders depend on rec and fact,
products, which no primitive may import.

# 15. One mono face, every glyph (decided 2026-09-05)

A writer that set pica documents as raster pages, pica/cell, was built that week
and retired on 2026-10-04 with the first raster it wrote to
(`~/repos/_attic/pica-cell`); one for the raster that replaced it,
typeset/raster, came on 2027-01-02 (§30). What it left is the face.

A glyph that a face lacks comes from another, whose advance differs by a hair,
and every such glyph moves the rest of its row. Eight open monospace families
were measured against raster's 197 printing glyphs: JuliaMono and DejaVu Sans
Mono hold every one, and of the two only JuliaMono's advance is 0.6em exactly, a
whole pixel at 15px and 20px. So pica/pdf embeds JuliaMono Regular and Bold in
place of Fira Mono, cut to Fira Mono's coverage and that repertoire (about 300K
a face against 3M), and a mono PDF and a raster page set the same letterforms.
JuliaMono has no proportional companion: a sans document is a mix, Fira Sans
prose with JuliaMono tables and code, judged acceptable on the page.

# 16. The breaker is a primitive: wrap (decided 2026-10-04)

Driver: the table language moved below pica into repani.com/typeset/tbl, shared
with board (now `~/repos/_attic/board-2`, DESIGN.t), and a cell must break the
same in both; tbl cannot import pica, which imports it. So the breaker moved
where §12 put the grid: wrap.go and hyphen.go, with the embedded pattern sets,
are repani.com/typeset/wrap, under the primitive rule (stdlib only, no document
or font). It holds the Measurer and Line, the ragged and justified Knuth-Plass
breakers, the cell breaker with its hard cut, and Token for callers that style
words. What stayed is what is pica's syntax: _emphasis_, tokenized in pica and
handed over as Tokens. Pica keeps every exported name -- Measurer, Line and Mono
as aliases, WrapLines, JustifyLines and the rest as one-line delegates -- so the
press, the cell writer and the PDF writer are unchanged. The breaker's tests and
benchmarks moved with it. Verified by rendering every .t document under ~/repos
in text, pdf, html and report before and after: 255 outputs, byte for byte the
same.

# 17. Hyphenation apart, and the breaker cuts (decided 2026-10-04)

Driver: simple programs need the breaker -- optimal ragged-right breaks --
without hyphenation, and without paying for it: every importer of typeset/wrap
compiled the 5,511 pattern lines at start-up (1.9 ms, 1.2 MB, 11,111
allocations, measured) and linked them, hyphenating or not.

.item The hyphenator is repani.com/typeset/wrap/hyphen: the patterns, compiled
on first use, behind wrap.Hyphenator. wrap imports nothing of it, and a test
fails the day it does. Every breaker takes a Hyphenator or none: Ragged none,
Hyphenated and HyphenatedRunIn one with its penalty, the justified breakers and
Cell one or nil. Pica passes hyphen.Default everywhere, so its breaks are its
own as before.
.item Every line fits. A word wider than the measure was left to overflow
(prose) or cut after breaking (cells). Now the breaker splits it: at the
rightmost hyphenation point whose prefix fits, else CUT at the longest prefix
that fits, with no hyphen, one rune at the least. Pieces after the first break
at the word's own points, shifted -- a word is hyphenated once, as TeX does --
and the last piece takes the word's place, so it may share a line with the words
after it. Truncating stays the caller's (tbl's clip).
.item Linear in the word. Splitting re-hyphenated and re-measured each
remainder, every piece: a hyphenatable word of 10,400 runes at 6 took 17 s,
growing faster than the square. The split measures only prefixes near a line's
width, and points are found once: 10 ms. Prefix widths are measured only up to
twice the measure.

Verified as §16 was: 255 outputs, one changed -- a corpus table cell,
`headerless` in four columns, once `head` / `erle` / `ss`, is now `head` / `er-`
/ `less`.

# 18. Tables are tbl's (decided 2026-10-04)

Driver: one table language for pica and board (repani.com/typeset/tbl, its
SPEC.t). Pica parses a .table with tbl's full format and row grammar and lays it
out with tbl's Layout and Grid; what stays here is what tbl leaves to a host.

.item THE LANGUAGE CHANGES IN THREE PLACES. The header is marked, "^", and must
be the first row; the "-" headerless marker is gone (a table without "^" is
headerless). A short row's last cell spans the remaining columns, where it once
left them blank; a row with more cells than columns is an error, where its
extras were dropped. And the S column joins its left neighbour. The leading
width is tbl's narrowing, the same rule as before.
.item WHAT PICA REFUSES, as errors at the row: colours and links (a row code, a
column code, a ":" or "@" mark) -- pica sets neither; blank lines and "---" rule
rows inside a table, which it once skipped silently; a header after the first
row; and, from tbl, a note with no row above it.
.item WHAT STAYS PICA'S: the header rule and the total rule; note rows on the
half-size grid, re-wrapped in their boxes (a box's half-grid span is its
full-grid span doubled); prose cells and header labels measured in a
proportional face, now per box -- TableLayout's RowProse and HeaderProse are
ProseCells, each with its box and alignment, and ProseCols is gone; HTML, which
now writes a colspan for a box over several columns.
.item Every refusal wraps ErrBadAttr and the error that names it, tbl's with the
column in its line.

Migrated mechanically: 172 tables in 34 documents gained "^" on their header
row; the generators that write .table (desk's table helper, hosa's eval report,
a qcrun test and the templates in quietcasting-editors and football_manager)
likewise. The pica-forth experiment is left as it was: its corpus is the old
pica's, regenerated from an oracle binary. Verified by rendering every document
before and after: of 263 outputs, the changes are the pica-forth ones and two
documents -- gist's one-cell notes now span the table instead of wrapping in its
first column, and one table whose spec had an unused auto column was given four
columns for its four cells.

# 19. One grid, one row (decided 2026-10-05)

Driver: a review of pica and typeset found the table stack built twice over
after §18. typeset/tab parsed a second, drifted copy of tbl's spec ("+6L" passed
one, failed the other) for one consumer, desk's cells helper, which no template
used; pica kept every row in its own builder and in tbl, fitted and measured the
grid twice per layout, laid notes out twice, and handed the writers flat strings
that the PDF compositor sliced by column to find numbers -- reading a span's
digits as a number in an N column it crossed.

.item typeset/tab is gone, and desk's cells with it. Its fitting, decimal
metrics and number setting are tbl's grid (grid.go): one Span, one fit, one pad;
cutting is format.Trunc.
.item tbl.Table.Layout returns the grid it laid the rows on; notes are laid L
and wrapping, as pica sets them, so pica only re-wraps them for the half-size
grid.
.item Pica's Table is the format and tbl's table: no builder (it had no caller
outside tests, which now build tables by parsing), no copy of the rows. The
narrowing width is tbl's alone: Block.Width and TableWidth are gone, HTML reads
Table.Narrow.
.item TableLayout is a header and rows, each a TableRow -- lines, total,
measured prose cells, notes at both sizes, and the numbers of its single N
boxes, split at the point with the column of the point -- in place of eight
parallel slices. The compositor lifts those numbers instead of re-reading
columns of text; header and row prose share one positioning function.

Verified: every document renders byte for byte as before.

# 20. One breaker, one geometry (decided 2026-10-05)

Driver: the same review, on the breaker and the writers.

.item THE BREAKER is one dynamic program under a cost model (typeset/wrap):
ragged and justified differ in a line's cost, the last line's, the hyphen
penalty, the hang, the shrink and whether a fitting word is tried for a hyphen
-- no longer in two copies of the search. Its entry points are Ragged (no
hyphenation, the light path), Hyphenated and Justify, each with the first line's
measure apart, JustifyMono, Cell, and Gaps, which spreads a justified line's
slack for every writer (the PDF compositor's spread was a copy).
HyphenatedRunIn, JustifyTokens, JustifyParagraph and its run-in twin,
JustifyLine and HangHyphen are gone; pica keeps WrapLines, JustifyLines
(emphasis-aware) and JustifyText, its policy and nothing else.
.item A word is hyphenated once: a suffix after a break keeps the word's points,
shifted (none two runes or fewer from its start), as §17 already said and the
code did not.
.item THE GEOMETRY of quotes, items and terms on a monospace grid is LayProse,
once, for the text page and the mono PDF (both ragged since 2026-12-27, on the
same lines, §28). The sans PDF's prose loop is one function.
.item Fixed on the way: the justified breaker split a line's first word that
fit; a number wider than its N box printed cut, now an error; clipped and
wrapped cells disagreed on spaces, and a cell could hold text no grid can set,
now refused; the mono PDF read emphasis line by line and lost it at a hyphen; a
spanning cell's digits were read as a number; a long sans .term label
overflowed; desk tables let data choose a row's role.

Left as they are, with reasons: the two last-line rules (ragged: a line shorter
than half the measure; justified: an orphan under five characters) and the
monospace gap cost (whole spaces, not a continuous spread) are each behaviour,
not duplication.

Template expansion is one function, desk.Render. pica html had grown its own
copy for the repani.com site, whose pages are text/templates over data.fact
inside one archive, built in one command so the archive a visitor fetches
reproduces the pages; its one difference, a missing key an error so a page never
states a fact the data does not hold, is now Render's parameter: desk.Refuse for
html, desk.Blank for pica render, whose feed templates test optional keys with
"if". Both site pages render byte for byte as served.

Verified at each step by rendering every document: byte for byte, but for the
PDFs once every stream became compressed.

# 21. Links show on paper (decided 2026-10-26)

A link in the PDFs was its title in 45% gray and nothing else: gray alone reads
as muted text (the report footer is 40% gray), and a titled link printed without
its address, which no reader of the paper could recover. Both PDF writers now
mark and carry it:

.item The title line leads with "↗ ", the external-link arrow, present in the
mono and the sans face. Underline was the obvious mark and is unavailable: the
mono PDF draws emphasis with it, and two meanings for one stroke is the
confusion being removed.
.item A titled link adds its URL, scheme stripped, on its own line under the
title, aligned past the mark; each turns over where it is long (§28), every line
carries the annotation and the block stays atomic. An untitled link is its URL
already.

The text writer is untouched (its .link line is the wire markup) and so is the
HTML writer (a real <a>; how it looks is the page's CSS). No language change:
this is how a writer sets a block it already had.

# 22. pica fmt: the source has its own measure (decided 2026-10-29)

Source drifted: hard-wrapped prose, edited a clause at a time, kept lines past
any measure (a TASKS.t entry had one of 107 runes), and the house measure was
only a habit (70, an editor's default). pica fmt is the language's gofmt:
pica.Format refills prose and changes nothing else, so the formatted document
parses to the one it was given.

.item The measure is a constant, 80, not .width. .width is the page's measure
and often far narrower (48 in most documents here, 32 in some); filling source
to it would let a rendering choice reshape the text an author edits. No flag:
one measure leaves nothing to argue about.
.item Refilled: paragraphs, .item and .term text, .quote bodies, and runs of
.rem lines, which refill as a group (each line its own .rem, a bare .rem the
group's break) -- a comment run is one paragraph to its author. Untouched: the
title, headings, command lines, .pre and .table bodies, blank lines.
.item Greedy and ragged, breaking only at spaces: hyphenating source would
insert content. A word that would make its line structure if it began one (a dot
command, a heading mark, a rule) stays on the line before; the test is the
strictest context's, so .attrib and .end are held back everywhere.
.item A document that does not parse is refused, never formatted.

The test is the corpus: every document in the module keeps its blocks word for
word and its text page byte for byte, and formats to itself a second time. Every
pica document under ~/repos was checked the same way when this landed, and
gohook runs pica fmt -w on each .t file saved under ~/repos, as advice only --
the research corpora keep invalid documents on purpose.

# 23. One table word, and boxes down rows (decided 2026-11-10)

Driver: the investor analysis cover sheet, a bank's one-page form kept as
fourteen spreadsheets, to be generated from data. A prototype in today's pica
(~/repos/tmp/coversheet) set it as separate tables and could not match it: the
sheet's sections are boxes whose bands change shape (a label beside a name, the
name's identifiers beneath it in three cells) and whose cells run down several
rows (the label, the key, the comment beside the points to address). Both have
troff tbl ancestors.

.item .FMT IS THE ONE TABLE WORD. .table SPEC and a leading .fmt SPEC said the
same thing -- tbl's model is a full format and the rows after it -- so .table is
gone and pica writes tables as board does: the first .fmt opens a block, a
relative .fmt changes the format of the rows under it (troff's .T&), a later
full .fmt begins a new grid stacked under the last with no gap, .end returns to
prose. The refusal of formats changed mid-table (section 18) falls with it. A
block is a TableBlk per grid, the later ones Tight, so every writer's spacing
rule already stacks them. Weighed: keeping .table to open and .fmt to change (no
migration, reads better) -- refused as two words for one idea. Migrated
mechanically: the module's documents, the generators that write tables (desk's
table helper, hosa's eval report, the quietcasting-editors templates and a qcrun
test, the greatest-xi report template, the site), and every document under
~/repos but the research corpora and scratch; every migrated document renders
byte for byte as before, text and PDF. Desk's data guard now refuses a first
cell that lexes as a dot command, which inside a block would read as a .fmt line
or as the block's end.
.item ^ CONTINUES A BOX. In tbl (SPEC.t), so board has it too: a ^ column in a
relative format takes no cell and continues the box of the data row above;
troff's ^. Whole boxes only, every column in a box, a data row above required (a
note, blank or rule row, or a full format, ends every span). The text starts at
the top of the box and runs down its rows; when it needs more lines than they
have, the last row grows -- the line count stays deterministic (admission test
1). Top, not troff's centre: centring is a form-only nicety, and the text page
would show a blank line above a short label; revisit with the form writer's
first sample. Writers: the text page shows the text on the first lines and
blanks below; HTML writes rowspan (a header box continued into the body gets an
empty cell, since rowspan cannot leave thead); press keeps a continuing row in
its row's segment, so a split never falls inside a span. A spanned box stays on
the mono grid in sans documents for now -- its lines run down rows, which
measured drawing does not; the form writer is where it gets measured.

Next: the form layout, chosen in the trailer (.layout form) and made a command
only if its logic turns out to be a different writer.

# 24. The form layout (first sample 2026-11-10, not ratified)

Driver: the same cover sheet. .layout flow|form in the trailer (default flow)
selects it; both PDF commands render it, the text page and HTML ignore it. It is
its own driver, press/form.go, entered by one test at the top of PDF and Report:
a form's rows are measured in points, not the flowing presentations' line units,
so it shares fonts, measurers and the breaker and nothing of flow; the prose
between its tables is composed as every layout's is (2026-12-27: its own copy
had lost attributions, emphasis and links). If more layout-specific branches
gather than that one, it becomes its own command (the condition set when it was
chosen).

.item Geometry: half-inch margins; .width cells across the grid plus half a cell
each side for the outer rules, so the body size is the cell width over the mono
advance (9pt at .width 96 on A4). Each box's rules sit in the gaps, half a cell
outside its text.
.item Every box ruled (0.4pt, gray); each .fmt block outlined at 1pt, per page
it falls on. Rows as tall as their measured text at 1.2em leading with 0.15em
padding; header and total rows bold, header rows shaded at 0.9 gray under their
rules -- pdf.Page.Fill, the filled rectangle parked since the zebra entry, gray
as every pica ink is.
.item Cells are measured in the body face (pica.Table.Grid hands the writer each
row's boxes, text, alignment and continuations) and broken by the cell breaker;
N and R right, C centred, clip and N one line.
.item A box running down rows (^) sets its text from its top at the leading;
when it needs more than its rows, its last row grows, in points. The rows it
runs down are one unit of the page.
.item A small centred bold title; the rights with "Page N of M" in the footer.

Open, to judge on the sample: vertical centring in a spanned box (§23 chose top,
kept as the easier until the output is reviewed); the breaker's ragged lines in
wide prose boxes, which stop well short of the box -- the cell breaker's choice,
shared with every pica table.

# 25. Small notes and colour in tables (decided 2026-11-10)

Driver: the cover sheet in the form layout, judged on the page: without the
spreadsheet's typographic variation it did not read as the sheet. What that
variation tells a reader was weighed apart: small type says secondary, red says
look here, the yellow and blue fills say typed and looked up (Excel workflow,
whose worth on paper is recognition), italics nothing much.

.item NOTE ROWS CONTINUE BOXES. A note row (..) may continue a box (^) and be
continued, like any row; only a blank or rule row ends a span now (tbl SPEC.t).
The form sets a note row at 0.8 of the body size in gray on a leading scaled to
match: the sheet's identifier lines sit small beside their label. The flowing
PDFs' small notes carry the note's own cells, not a span's text running through
it.
.item COLOUR IN TABLES. Pica stops refusing tbl's colour codes (a cell's :code,
a column's code, a format's row code; links stay refused). The form and HTML set
them in a print palette, pica.Ink and pica.Tint: dark inks text can be read in,
pale fills text stays legible on, index 0 black ink and no fill; the yellow and
blue tints are the spreadsheet's. A filled box covers every row it runs down; a
header row without a fill keeps its gray. pdf.Page.RGB is the one RGB operator,
for these cells.
.item The doctrine it reverses, knowingly: the grayscale stance and the display
list's "no RGB" (§ display list) yield for table cells only; admission test 2
holds by a rule, not a renderer -- a colour must only repeat what the cell's
text says (a red Required, a yellow input), because the text page and the
flowing PDFs ignore it. Those flowing PDFs are parked in TASKS.t until a flowing
document wants colour.

# 26. One word per idea, layout in the trailer (decided 2026-11-22)

Driver: a review of §23 to §25 for inconsistency, duplication and needless code.

.item THE LAYOUT IS THE TRAILER'S. pica report is gone; .layout takes flow,
report or form, and pica pdf sets a document in the layout it names. Layout was
already the trailer's (width, paper, columns, face), and a report is a layout,
not a publishing choice: §7's report stays, chosen in the document. -mark stays
a flag, since the mark is publishing policy. The statement example says .layout
report.
.item THE TRAILER STRUCT IS TRAILER. Doc.Layout became Doc.Trailer, so every
field is named after its command -- Width, Paper, Cols, Font and Layout -- where
the layout command had mapped to Layout.Kind.
.item EVERY BLOCK KIND ENDS IN BLK. Para, Heading, Pre, Quote, Item and Term
became ParaBlk ... TermBlk, beside TableBlk, RuleBlk and LinkBlk, which needed
the suffix because their plain words name other things.
.item ^ CONTINUES; S SPANS. "Span" already named tbl.Span, a stretch of grid
columns, and the S alignment; the box running down rows is a continuation or a
run in code and prose: ErrContinue, tbl's run, continue_test.go.
.item NAMES KEPT, ON PURPOSE. pica fmt stays the source formatter, as gofmt is
Go's; .fmt the table word; typeset/tbl the table language; pica/tbl.go its host
in pica, whose tests now hold the .fmt block tests too.
.item ONE ANSWER TO "WHAT CONTINUES WHAT". tbl knew it and four places worked it
out again. LaidRow now carries Boxes, parallel to every line: each box's format
columns, whether it continues the box above, the row it began on and how many
rows it covers. pica's layout, its box view, the form and HTML read it; HTML is
now built on the box view (laid at the widest measure, since it wants boxes, not
lines), so its rowspans and colours are tbl's and not its own. One cell breaker,
pica.CellLines, for pica and the form; one PDF set-up, one centred line and one
"Page N of M" for every layout.
.item THREE LAYERS, ONE NAME EACH. typeset/tbl is the table language and
tbl.Grid its fitted columns; pica.Table is one grid of a .fmt block with pica's
rules, and offers two views: Layout, the lines the text page and the flow and
report PDFs set, and Boxes (BoxRow, Box), the boxes the form and HTML draw --
once Grid, GridRow and GridBox, which put a second meaning on tbl's word.
pica.Table no longer copies each row's format: tbl.Table hands it out (Format,
with Len, both additions).

Open: how a document states a box's vertical alignment (top, centre, bottom),
parked in TASKS.t; the form sets top.

# 27. What an adversarial review found (decided 2026-11-22)

Driver: a fresh reviewer, given the code and the rules and not this ledger's
reasoning, broke §23 to §26 at the edges where boxes running down rows meet
pica's other row kinds. Every finding reproduced; each fix carries its repro as
a test.

.item THE STRUCTURE IS RESOLVED ONCE, AT ADD. A box's columns, continuation, Top
and Rows, the cell it holds, and its settings -- alignment and clip (a note's L
and wrapping), colours, link -- need no measure, so tbl resolves them when a row
is added (tbl.RowBox, Table.Boxes; LaidBox is gone) and every writer reads them.
The form had copied the note rule and lost half of it: a note in a clip column
was clipped there only. HTML needs no layout now (the widest-measure lay-out and
its panic are gone), and the form asks only where the columns fall
(Table.Columns). Pica's view is Cells (CellRow, Cell): the reviewer counted
three Box types chained, and §26's Box was the third.
.item NO RULE CROSSES A BOX. A header's or total's rule leaves out the columns
of a box running across its line, in the text page and the PDFs alike; tbl's
contract said so and its main host did not.
.item A NOTE A BOX RUNS THROUGH IS A ROW where notes are half-size (flow,
report): the half-size grid re-wrapped the note apart from the box's lines and
duplicated or dropped text. The half-line pad no longer opens inside such a box.
.item TALLER THAN A PAGE IS AN ERROR. Rows a box runs down are never split; in
the form and in the flow and report columns, ones taller than the page or column
are refused with the size, where they had been drawn below the page.
.item RUNS GROW IN THE ORDER OF THE ROW THEY END ON, in tbl and the form, so a
table and its mirror image are as tall.
.item A LATER GRID IS MORE, NOT TIGHT. Block.More marks a full .fmt inside a
block; the form had read Tight, which only means no blank line, and left a table
under a paragraph line unframed. The frame now steps between grids of different
widths.
.item The form aligns N cells on the decimal point, measured in its face; HTML
sets them right, and the spec says so. HTML keeps a header's notes in thead. A
format of ^ columns alone is refused where it is written.

Kept, weighed: ^ as both the header prefix of a row and continue in a format
(troff has the same double use, and the two never meet on one line).

# 28. What two reviewers found on the pages (decided 2026-12-27)

Driver: a typesetter and a Go library engineer, agents both, read all 100 pages
this module's 17 documents print, and all of pica and typeset. They agreed that
the centre holds -- one breaker, table structure resolved once, a parser loud
about structure -- and that the edges lost content and said nothing. Every fault
was reproduced and each fix carries its test.

.item NOTHING IS CUT. 550 characters of nine documents never reached the paper,
the last digits of trudge's test vectors among them. A verbatim line longer than
the page turns over, marked "⏎", the rest hung under it; titles, bylines,
headings, labels, attributions and links turn over; only the footer, which has
one line, sets smaller. Refusing the long line in Parse was weighed and refused:
six documents here would have stopped, and so would a bulletin in the hour its
METAR runs long. pica check names the line instead.
.item EVERY CHARACTER IS DRAWN. What Fira Sans lacks (box drawing, blocks,
marks) sets in JuliaMono at its own advance, and what neither face has is an
error that names it. Each had printed as the same empty box.
.item ONE DOOR. Parse takes UTF-8 and nothing else, reads NFC
(golang.org/x/text/unicode/norm, which tbl imports for its cells), and drops a
byte order mark, soft hyphens and zero-width spaces; a link's scheme is one that
runs no code. Decided there, no writer has to.
.item ONLY WORDS ARE HYPHENATED. The patterns ran over paths and identifiers and
printed a hyphen into fifty of them. What is no plain word breaks at a separator
of its own, with nothing added. A justified line whose gaps would open past
three spaces sets short, since a short line reads and a gaping one does not. A
dearer cost for loose lines was measured and refused: 3 fewer of them for 56
more hyphens.
.item ONE BASELINE. Every column hangs from the same first line, so the lines of
two columns meet even when one opens with a heading; the heading then stands
some 3pt above the text beside it. At both levels a heading stands three lines
below what it follows and two above what it introduces. The last page is
balanced whatever the document's length. A listing splits only when no column
holds it, and balancing never splits one.
.item THE FORM KEEPS WHAT FLOW KEEPS: a heading with what follows it, a listing
whole, two lines of a paragraph on either side of a page, a table's header with
its first row. Its prose is compose's.
.item THE AUTHOR TYPES THE NUMBER of a numbered item (".item 3. Text"). §8 had
left the numbers to the writer, with a command of their own, until a document
read worse without them; three did, 55 times. Prose cites the number, one list
in fact/SPEC.t begins at 7, and a listing between two steps would have started a
count again. The cost is that a writer reads the first word of an item, the one
thing pica infers from content; Parse refuses a list that skips a number, so a
step lost in an edit is found.
.item A FIRST .FMT WITHOUT WIDTHS FITS THE CELLS, as troff's tbl does
(typeset/tbl, SPEC.t). An author, and an agent above all, counted characters for
a page neither could see. Widths stay for a table whose shape must not follow
its data, a form's.
.item A WORD "--" IS A DASH in HTML and the sans PDF, by §9's argument: the
typescript's mark stands for what a typesetter sets. The text page and the mono
PDF keep it, and so do cells and verbatim lines, which are data.
.item " AND ' ARE CURLED there too (2027-01-02), and in the cells that set as
prose: headers, notes, P columns. Rune for rune, so no grid moves. Backticks
hold what a reader may copy, as the documents here already used them.
.item A HYPHEN UNDER ANOTHER COSTS TWICE, and a full stop or a comma hangs as a
hyphen does (2027-01-02). Over the documents here, pairs of hyphens fell from 56
to 25 with no more gaping lines; a higher cost bought the rest with looser ones.
.item SANS IS THE DEFAULT FACE. 15 of the 17 documents asked for it, and the
other two are prose as well. .font mono is the text page printed: the same
lines, ragged, for whole spaces are no way to justify.
.item THE TEXT PAGE IS MARKUP, so no line of its prose but a paragraph's first
opens with what the wire reads as structure, by the test pica fmt has used for
source lines since §22.
.item A PDF SAYS WHERE ITS READER IS: the headings are its bookmarks, and every
page after the first carries the title in its top margin. Nothing in the source.
.item CHECK LAYS OUT THE PDF and throws it away. Whoever writes by agent sees no
page, and type too small or a row too tall was found only by pica pdf.
.item FONTS ARE PARSED ON FIRST USE and embedded without the tables no viewer
reads: check takes less time than its parse alone did, and the 17 PDFs fell from
3.9 MB to 1.2.
.item TYPESET CHANGED IN PLACE, against its append-only rule and knowingly.
Every change repairs a fault -- a hang, a hyphen inside a name, an amount cut
short -- or accepts what was an error; a second package beside each would have
left the fault in the first.

Weighed and left: landscape paper and the writer's own words in a document's
language (both in TASKS.t, with their triggers); a label row ("^") below a
table's first; a wider gutter where numbers meet text; counted headings and
cross-references, for typed ones can be found with grep.

# 29. Data is records (decided 2027-01-02)

rec's .data files take FACT's place: a schema stands apart from the data, so a
wrong name, type or reference is told at its line. The CLI takes them wherever
it took data.fact, and data.fact still, until the pages made from it have moved;
one input holds one or the other. A record type binds under its name: the record
itself when its key has no hole, else the list of its records in the order
written, which is what list(ref(kind)) had to be spelled out for.

# 30. A document on a raster (built 2027-01-02)

Driver: a web site read on phones wants recipes, lists of places and the like as
raster boards. So the writer §15 tells of exists again, as Doc.Raster
(raster.go), anew for the new format. Pavlos asked for the writer, with the
language as it is and the width the document's own. The choices below are
Claude's, for Pavlos to look at; raster itself is at a candidate state, and they
may move with it.

.item IT IS IN THE ROOT, beside Text and HTML. The root imported typeset/raster
already, through tbl, and the writer needs the line breaks and the table no
other package sees.
.item IT SETS WHAT THE MARKS MEAN, as HTML does, since a board is no markup:
dashes and quotation marks are set, a heading has no "#" and emphasis no
underscores. Its lines are the text page's in all else.
.item TWO HEADINGS, ONE ROLE. Raster has one role for a heading, so a section's
is cyan and bold and a subsection's cyan.
.item A TABLE'S LABELS ARE CYAN WITH NO RULE UNDER THEM, for their role says
what they are. A total is bold under a rule, which is the board's and runs its
whole width; where a box runs down through it there is none. A note is a row of
text.
.item NOT TBL.SET, which refuses a note. Its layout is used and its rules for a
header are kept, so a table looks the same made either way.
.item THE TITLE is as typed, not in capitals: a Greek word in capitals drops its
accents, which is an author's to do. The byline stands under the bar.
.item A LONG VERBATIM LINE turns over at "→", as raster's list has no "⏎".
.item WHAT A BOARD CANNOT HOLD IS AN ERROR that says where: a character, a URL
over 255 bytes, a 256th row. There is none for the width, as Parse takes none
over 200.
.item LANGUAGE AND TIMES are left unstated, for the program that has the
document to fill in.

.width 48
.cols 2
.font sans
