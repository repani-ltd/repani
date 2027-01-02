package dec

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"repani.com/chrometest"
	"repani.com/row"
)

// The twin test: Go answers every operation over a grid of operands, each
// result narrowed to a ROW decimal too, and dec.js, in headless Chrome,
// must give the same text and the same errors.

type jsCase struct {
	Op   string   `json:"op"`
	A    [2]int64 `json:"a"`
	B    [2]int64 `json:"b"`
	S    int      `json:"s"`
	Want string   `json:"want"`
}

func answer(b Big, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	n, err := b.Decimal()
	if err != nil {
		return b.String() + " | " + err.Error()
	}
	return b.String() + " | " + Of(n).String()
}

func goCases() []jsCase {
	ops := [][2]int64{{0, 0}, {1, 0}, {-1, 0}, {25, 1}, {-25, 1}, {125, 3}, {-125, 3}, {9000, 2}, {1725, 1},
		{58, 4}, {1<<53 - 1, 0}, {-(1<<53 - 1), 0}, {1, 15}, {7, 0}, {3, 0}, {100000000, 0}}
	b := func(o [2]int64) Big { return Of(row.Decimal{Mantissa: o[0], Scale: int(o[1])}) }
	var cs []jsCase
	for _, x := range ops {
		for _, y := range ops {
			cs = append(cs,
				jsCase{"add", x, y, 0, answer(b(x).Add(b(y)), nil)},
				jsCase{"sub", x, y, 0, answer(b(x).Sub(b(y)), nil)},
				jsCase{"mul", x, y, 0, answer(b(x).Mul(b(y)), nil)},
				jsCase{"cmp", x, y, 0, fmt.Sprint(b(x).Cmp(b(y)))})
			for _, s := range []int{0, 2, 4} {
				q, err := b(x).Div(b(y), s)
				cs = append(cs, jsCase{"div", x, y, s, answer(q, err)})
			}
		}
		for _, s := range []int{0, 1, 2, 3, 16} {
			cs = append(cs, jsCase{"round", x, [2]int64{}, s, answer(b(x).Round(s), nil)})
		}
	}
	return cs
}

func TestJS(t *testing.T) {
	if !chrometest.Available(chrometest.Options{}) {
		t.Skip("no Chrome; set CHROMETEST_CHROME to its binary to test dec.js")
	}
	cases, err := json.Marshal(goCases())
	if err != nil {
		t.Fatal(err)
	}
	testJS, err := os.ReadFile("testdata/dec_test.js")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	serve := func(path, ctype string, body []byte) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ctype)
			w.Write(body)
		})
	}
	serve("/row.js", "text/javascript", []byte(row.JS()))
	serve("/dec.js", "text/javascript", []byte(JS()))
	serve("/dec_test.js", "text/javascript", testJS)
	serve("/cases.json", "application/json", cases)
	serve("/", "text/html", []byte("<!doctype html><title>dec.js</title>"))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := chrometest.Chrome(t, chrometest.Options{})
	p.Navigate(srv.URL + "/")
	var res struct {
		Fails []string
		Count int
	}
	if err := json.Unmarshal(p.Eval(`import("/dec_test.js").then((m) => m.run())`), &res); err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Fails {
		t.Error(f)
	}
	if res.Count == 0 {
		t.Fatal("dec.js ran no cases")
	}
	t.Logf("dec.js: %d cases, %d failures", res.Count, len(res.Fails))
}
