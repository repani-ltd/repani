# rec (repani.com/rec)

REC, the records dialect: a stream's record types as text (what each
stored ROW row holds, under which key, how it is held, what must hold
of it), parsed and checked, and stored rows read and written by it.
**REC.t is the source of truth**; read it
before changing the grammar or the checks.

- `rec.go` -- the API (Record, State, Schema), lexer, parser, rows.
  `lint.go` -- the file's own checks (REC.t 1-9: what the grammar
  alone cannot say). `codec.go` -- Decode and Encode, constraints, the
  view that puts a .rec's rows beneath a stream's records.
  `data.go` -- .data files, records as text, read and judged by the
  schema (REC.t 10; `data_test.go`). Go only: no page reads one.
  `check.go` -- record checks: their expressions and when they run.
- Decoding is the only checker: Encode converts and Decode names the
  field at fault. Keep it so; a second checker would disagree.
- What runs on decode reads only the row, its key and records that
  never change (rows, once). Anything reading records that can
  change runs live, when a write lands. Never let a decode depend on
  a put-again record.
- REC.t's `# 9. Checking` is the normative checking semantics, C1-C10,
  each naming its test (`checking_test.go` holds the rules held
  nowhere else; `TestCheckingCited` checks every test named exists).
  A change to a rule changes its test first.
- `testdata/trip.rec` is the tests' schema, a trip's shared expenses,
  written to use every part of the language; it is read with
  `names.rec`, its ids and names, and `iso.rec`, twelve currencies.
  `testdata/vectors.txt` is stored rows under keys, each `ok`, `bad`
  (fails on decode) or `live` (fails when its write lands), read
  against the trip in `rec_test.go`. A vector that fails must fail for
  the reason its title names: `go test -v -run TestVectors` logs why.
- `rec.js` is the JavaScript twin, file for file, embedded as `JS()`
  and served beside `/row.js`. `js_test.go` has Go read every case
  (vectors alone and live, lookups, rows beneath a stream, the files
  lint refuses) and rec.js match it in headless Chrome, error words
  included. Change both sides together; a Go change the twin does not
  follow fails that test. Skips without Chrome.
- `doc.go` -- the reference `rec spec` prints (embedded by `spec.go`);
  keep it in step with REC.t. `spec_test.go` checks its sections and
  parses its example schemas, so an example the parser refuses fails.
  No `*/` in it: a pattern ending `.*/` closes the comment.
- `cmd/rec` -- `check FILE...` (.rec files as one schema, .data or .row files
  judged live against it and each other, nothing else) and `spec`.
  Deliberately minimal: flags come when use asks for them. Install
  after changing it: `GOBIN=~/bin go install ./rec/cmd/rec`.
- `go test ./rec/...`.
