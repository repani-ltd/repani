# repani (module repani.com)

One Go module. Top-level directories are either products with
their own CLAUDE.md (`pica/`, `fact/`, `row/`, `rec/`, `dec/`, `kiosk/`, `chrometest/`) or primitive
packages (`krypta/`, `durable/`, `golay/`) or the typesetting family
(`typeset/`: one directory, one package per member --
`typeset/format`, `typeset/wrap` with its optional hyphenation
`typeset/wrap/hyphen`, `typeset/tbl`, `typeset/raster`
-- every member under the primitive rule, so a
product never lives there); this file holds what is common. No
top-level directory may be named `draft`: https://repani.com/draft/
is the website's preview, and a package there would shadow it.

Primitive packages import only the standard library, other
primitive packages, and well-known, well-tested external
packages such as `golang.org/x/text` (never a product package:
pica, fact, kiosk; an external package is admitted by name in
the importing package's DESIGN.t, with what it is needed for),
carry no protocol constants or types (a primitive may
not know what a frame, slot, page or vault is), and are
append-only: a changed algorithm is a new package, not a
revision, which is what makes one primitive safe to build on
another. Each ships known-answer or round-trip tests; the tests
are the contract.

- No package but `krypta/` does cryptography: no `crypto/*`, no
  WebCrypto, no hash of one's own (krypta/DESIGN.t, with its
  exceptions). `~/bin/gohook` holds edits to it.
- Import paths are `repani.com/<dir>/...`; the module is the repo
  root, so never add a nested go.mod. Experiments and scratch work
  live outside this repo (`~/repos/research`, `~/repos/tmp`), never
  in it; retired work goes to `~/repos/_attic` with history.
- READMEs and CLAUDE.md stay Markdown (consumed by GitHub / Claude
  Code); all other documentation is pica `.t`.
- `TASKS.t` at the repo root is the task ledger: parked work and
  candidates with their triggers, one `.term` per task, removed
  when done (the resulting decision goes to the project's
  DESIGN.t). Add tasks there, not to memory or chat.
- CLIs live in `<project>/cmd/<tool>`: `pica/cmd/pica`,
  `fact/cmd/fact`, `row/cmd/row`, `rec/cmd/rec`.
- Install the post-commit hook once per clone with
  `cp fact/docs/post-commit .git/hooks/`; it rebuilds `~/bin/fact`
  and `~/bin/pica` after commits touching Go source.
- Tools explain themselves: a CLI whose format people or agents
  write by hand ships `TOOL spec` (the reference, embedded in the
  binary) and `TOOL check|validate` (errors on a file); any other
  CLI ships `help` and `version`. The full rule: "Tools explain
  themselves" in `~/repos/CLAUDE.md`.
- Build and test the whole module: `go build ./... && go test ./...`.
- Versions are annotated git tags `vMAJOR.MINOR.PATCH` on `main`,
  one series for the whole module; v0.x while the API moves (MINOR
  = API change, PATCH = fix/docs), v1.0.0 = frozen surface, and a
  breaking successor is a new module path, never `/v2`. Procedure
  and history: the private ops runbooks (located by
  `~/repos/CLAUDE.md`), "Publish a module version".
