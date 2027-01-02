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
  `hint.go` -- what an error says to write instead.
- An error is read by the agent that wrote the file, and is all it has
  to correct it by: it names the line and the field, what is wrong,
  then, after a `;`, the corrected text itself where the file shows
  what was meant. Every error is told in one run, and a fault is told
  once. `hint_test.go` holds the words, for `rec.js` too; a new error
  adds its case there.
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
- `doc.go` -- the reference `rec spec` prints (embedded by `spec.go`):
  all an agent reads before it writes a `.rec` or a `.data` file, so
  it sends the reader to no source and no other document. Keep it in
  step with REC.t. `spec_test.go` runs what it shows -- every example,
  rule, key and check, and each value of its table against ROW's own
  reader and the Go type it names -- so one that is untrue fails. Its
  Go is `example_test.go`'s, word for word: change both together.
  No `*/` in it: a pattern ending `.*/` closes the comment.
- `cmd/rec` -- `check FILE...` (.rec files as one schema, .data or .row files
  judged live against it and each other, nothing else) and `spec`.
  Deliberately minimal: flags come when use asks for them. Install
  after changing it: `GOBIN=~/bin go install ./rec/cmd/rec`.
- `go test ./rec/...`.
