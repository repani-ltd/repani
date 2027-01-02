# dec (repani.com/dec)

Exact decimal arithmetic over ROW's decimals (`repani.com/row`): add,
subtract, multiply, divide to a scale, round, compare, sum. The package comment in `dec.go` is the reference.
It knows no currencies and no units: a decimal is a number. `rec`'s checks
(sums, comparisons) use it. It imports `row`, whose decimals it reads, so it
is no primitive package.

- A `Big` is `M x 10^-Scale`, M of any size, for the arithmetic in
  between; `Decimal()` narrows it to a `row.Decimal` and refuses one
  beyond ROW's range. Nothing is ever rounded to fit: rounding is asked
  for, by `Round` or `Div`, half away from zero.
- `dec.js` is the JavaScript twin, word for word, embedded as `JS()`
  to be served at `/dec.js` (it imports `/row.js`).
  `js_test.go` has Go answer a grid of operations and dec.js match them
  in headless Chrome, error words included. Change both together.
- `go test ./dec`.
