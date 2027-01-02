# repani

The public Repani Limited Go module, `repani.com`. Each top-level
directory is one project; its import path is `repani.com/<dir>/...`.

- `pica/`  -- the pica typesetting language and `pica` CLI
             (`go install repani.com/pica/cmd/pica@latest`)
- `fact/`  -- the FACT format, Go projections and `fact` CLI
             (`go install repani.com/fact/cmd/fact@latest`)
- `row/`   -- ROW typed rows: positional typed values as bytes, in
             Go and JavaScript, and the `row` CLI
             (`go install repani.com/row/cmd/row@latest`)
- `rec/`   -- REC, records: a stream's or a file's record types as text,
             rows and `.data` files read and checked by them, in Go and
             JavaScript (`REC.t`), and the `rec` CLI
             (`go install repani.com/rec/cmd/rec@latest`)
- `dec/`   -- exact decimal arithmetic over ROW's decimals, in Go and
             JavaScript
- `krypta/` -- every cryptographic construction used under
             repani.com, in Go and JavaScript: hashes and derived
             keys, authenticated encryption, on Ascon (NIST SP
             800-232); and Trudge, a memory-hard function of a
             passphrase (`DESIGN.t` says which are a standard and
             which our own)
- `golay/` -- extended Golay(24,12): corrects 3, detects 4
- `typeset/` -- the typesetting family, one package per member:
             `typeset/format`, values as the house writes them
             (a number rounded or to places, a string cut or padded
             in runes, a time as HH:MM, a date as "Mon 02", a
             duration in its largest unit);
             `typeset/wrap`, line breaking: Knuth-Plass, and
             `typeset/wrap/hyphen`, its optional Knuth-Liang
             hyphenation, English and Greek;
             `typeset/tbl`, pica's table language and its
             monospace grid: columns fitted to a measure, cells
             aligned left, right, centred or on the decimal
             point, for a document or set on a raster
             (`SPEC.t`); `typeset/raster`, rows of forty
             columns, each row a record of segments -- stretches
             in one foreground, one background and a link target
             or none -- and a role, plus a row count, applied in
             order to a page (`RASTER.t`; a terminal view, other
             renderers to come)

krypta, golay and every member of typeset are primitive packages: stdlib, other
primitives and well-known external packages only (raster uses
golang.org/x/text), no protocol knowledge, append-only (see
CLAUDE.md).

Build and test everything: `go build ./... && go test ./...`.

## Releases

Prebuilt `pica` and `fact` binaries for linux, macOS and Windows
(amd64, arm64), with `checksums.txt`, are published on every version
tag: https://github.com/repani-ltd/repani/releases.
Built by GoReleaser in CI (`.goreleaser.yaml`,
`.github/workflows/release.yaml`); it is not a dependency of any
package here. `go install ...@latest` remains the source route.

## Licence

Apache License 2.0 (LICENSE); third-party notices in NOTICE.
