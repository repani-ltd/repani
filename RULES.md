# Rules for every Repani repo

For agents, and people, working in any Repani repo. Each repo's
CLAUDE.md holds what is its own and points here for the rest: a rule
that holds in every repo is written here, once. This file is public,
so nothing private goes in it.

## Edit source with the Edit and Write tools

Change files with the harness's Edit and Write tools, never through
shell scripts (`sed -i`, `python3 - <<EOF`, heredocs over existing
files). This holds even when a session mode says to prefer the
shell. Two reasons, both load-bearing: the tools apply an edit only
when its anchor matches once and the file is as last read, which a
script cannot promise; and the post-edit hooks (goimports on the
file, the package's compile errors, at Stop a build check) are
bound to those tools and never fire for a shell edit, so a scripted
edit leaves the agent without its feedback. The shell is for
running, building, testing and creating scratch files outside the
repos.

Three exceptions, and they are the whole list. In each, run
gofmt (or the file's own formatter) on what you changed
afterwards, since the post-edit hooks do not see a shell edit:

- **One mechanical substitution across many files.** A rename or
  a package-clause rewrite with a single unambiguous anchor per
  file, over enough files that per-file Edit calls are round
  trips and nothing else.
- **A large contiguous block, deleted or replaced.** Edit needs
  the whole old span as its anchor, so past roughly fifty lines
  the anchor is the edit, retyped.
- **Generated or bulk data files.** Corpora, tables, generated
  `.data` -- content that is produced by a rule rather than
  written, and whose rows have no anchors a human would write.

Outside those three, use the tools.

## Go code

These rules hold for every Go module; a project's own CLAUDE.md adds
only what is specific to it.

- Build and test the whole module: `go build ./... && go test ./...`
  from the module root. On the Mac a hook, `~/bin/gohook`, runs
  goimports on each edited file and reports the package's compile
  errors after each save, runs `pica fmt -w` on a saved `.t` file,
  and at the end of a turn refuses to stop while a touched package
  does not build. Where there is no hook (a cloud session, another
  machine), do the same by hand. Neither the hook nor a compiler
  checks a `.rec` or `.data` file: run `rec check` yourself after
  every change to one.
- Navigation: `go doc -u -short ./<pkg>` lists a package's
  declarations, exported and not, signatures only; it parses without
  type-checking, so it works mid-edit. `go doc ./<pkg>.Name` gives one
  declaration with its comment. Callers and import paths: grep.
  Renames: `gopls rename`. Read source last, and only the file the
  question names. The LSP's other answers can be stale under
  agent-speed editing; trust the compiler over them.
- Formatting is goimports's; never hand-format. Generated files are
  regenerated, never edited.
- Files are replaced, never patched, and one at a time. Never rely on
  several file writes landing together: a crash between them leaves
  them disagreeing, and no filesystem makes them a transaction. State
  that must change together lives in ONE file, replaced whole with
  `repani.com/durable` (`durable.WriteFile`: a temporary file beside
  the target, synced, renamed over it, the directory synced). Never
  hand-roll that idiom or append to a file another program reads;
  append-only logs with their own recovery are the exception, and
  say so where they are defined.

## Documents in pica format (`.t` files)

Documentation is pica (`.t`, not `.md`; look for both). READMEs and
CLAUDE.md files stay Markdown, and so does this one: GitHub and Claude
Code read them as such.

To read a `.t` file, read it as plain text: the first line is the
title, `#` and `##` are headings, `.item`/`.term` are list entries,
`.pre`...`.end` is verbatim, `.fmt`...`.end` is a table (the `.fmt`
line is column widths; a `^` row is the header), `.rem` is a comment.

To write or edit one, just run `pica spec`. It has everything: the
language, `pica check`, `pica fmt`, and rendering with `pica text` and
`pica pdf`. Read no source for it. Wrap prose loosely, since `pica fmt
-w` sets the lines; where the hook runs it on save, re-read the file
before you edit it again.

## Data files in REC format (`.data`, held to a `.rec` schema)

To see how to use REC, just run `rec spec`. It has everything: both
files, `rec check`, and reading them in Go. Read no source and no
other document for it.

A file that a person or an agent writes for a program to read -- a
configuration, settings, reference data -- is a `.data` file, held
to a `.rec` schema beside the code that reads it; no new `.fact`
files. What a program writes for itself is ROW rows.

Claude Code's Read tool refuses a `.data` file as binary: see one
with `cat`; Edit and Write work on it as on any file.

If `pica` or `rec` is not on PATH, in the `repani` checkout:
`GOBIN=~/bin go install ./pica/cmd/pica ./rec/cmd/rec`.

## Tools explain themselves

This rule binds every published Repani CLI, public or private. Its
purpose is that an agent writes a tool's format correctly without
reading source, so its weight falls on CLIs whose format people or
agents write by hand (pica, rec). Any other CLI -- one whose files
only programs write -- ships `help` (its usage, and the documents
that specify what it speaks) and `version`, and nothing more.

A CLI that defines a hand-written format ships two oracles:

- `TOOL spec` prints the reference embedded in the binary: the
  format's syntax and semantics, examples, and the CLI usage. The
  text is the package's documentation comment, embedded with
  go:embed, so it is definitionally the compiled parser's spec; a
  test asserts its sections exist (and that maintainer sections do
  not leak in).
- `TOOL check FILE` (or `validate`) reports errors on a file with
  line numbers; exit 0 means valid.

Rationale -- why the design is what it is, admission tests for new
vocabulary, non-goals, decision ledgers -- lives in the project's
`.t` documents (DESIGN.t, SPEC.t), never in `spec`: the spec is
what an agent needs to author and run, nothing else. Internal
experiments are exempt until something consumes them.
