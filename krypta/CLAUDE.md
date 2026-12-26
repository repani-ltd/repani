# krypta

Every cryptographic construction under repani.com, in Go (`krypta.go`,
`trudge.go`) and JavaScript (`krypta.js`). A primitive package by the
root CLAUDE.md's rules. `DESIGN.t` is why, and its Constructions are
normative to the byte; `TRUDGE.t` is Trudge's document. Change either
with the code.

- Nothing outside krypta does cryptography: no `crypto/*`, no
  WebCrypto, no hash of one's own. The exceptions are DESIGN.t's list,
  and `~/bin/gohook` holds every edit to it. A new need is a function
  here, or a line in that list, on Pavlos's word.
- Standard first. A construction that is not a published standard is
  marked OUR OWN in the table of DESIGN.t, in the package comment and at
  the function, with its reason. A review of krypta, or of a protocol on
  it, begins with that table.
- `internal/ascon` is SP 800-232 and nothing else. Do not add to it.
- Vectors: `testdata/krypta.json` is made by `testdata/reference.py` on
  the Ascon designers' Python (`testdata/SOURCE.t`), never by this code.
  To change a construction: DESIGN.t, then reference.py from it, then
  the vectors, then the two implementations.
- `labels/` is for tests: `labels.Check` holds a module's list of
  labels to its code. So a label is written in the call, as literals.
- `krypta.js` exports what js_test.go lists and nothing of Ascon.
- `go test ./krypta/...` runs all of it, Chrome included; Trudge takes
  about 20 seconds, `-short` skips it.
