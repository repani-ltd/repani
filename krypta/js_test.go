package krypta

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"repani.com/chrometest"
)

// TestJS runs krypta.js in headless Chrome against the vectors the Go
// package is held to: krypta's own, and the official ones on its Ascon,
// which it does not export, so that they run on a copy served with an
// export added. Skips when there is no Chrome.
func TestJS(t *testing.T) {
	if !chrometest.Available(chrometest.Options{}) {
		t.Skip("no Chrome; set CHROMETEST_CHROME to its binary to test krypta.js")
	}
	src, err := JS.ReadFile("krypta.js")
	if err != nil {
		t.Fatal(err)
	}
	script := func(body []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			w.Write(body)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/krypta.js", script(src))
	mux.HandleFunc("/opened.js", script(append(src[:len(src):len(src)], "\nexport { cxof, aeadSeal, aeadOpen };\n"...)))
	mux.Handle("/testdata/", http.StripPrefix("/testdata/", http.FileServer(http.Dir("testdata"))))
	mux.Handle("/kat/", http.StripPrefix("/kat/", http.FileServer(http.Dir("internal/ascon/testdata"))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<!doctype html><title>krypta.js</title>"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := chrometest.Chrome(t, chrometest.Options{})
	p.Navigate(srv.URL + "/")
	var res struct {
		Fails   []string
		Count   int
		Exports []string
	}
	if err := json.Unmarshal(p.Eval(`import("/testdata/krypta_test.js").then((m) => m.run())`), &res); err != nil {
		t.Fatal(err)
	}
	for i, f := range res.Fails {
		if i == 20 {
			t.Errorf("and %d more", len(res.Fails)-i)
			break
		}
		t.Error(f)
	}
	// 1089 CXOF vectors; 1089 AEAD, each sealed, opened and forged; 208
	// derived; 195 of each seal, sealed, opened and forged; 58 more.
	if want := 1089 + 3*1089 + 208 + 2*3*195 + 58; res.Count != want {
		t.Errorf("krypta.js ran %d checks, want %d", res.Count, want)
	}
	const exports = `["KEY_SIZE","derive","equal","open","openSIV","random","seal","sealSIV"]`
	if got, _ := json.Marshal(res.Exports); string(got) != exports {
		t.Errorf("krypta.js exports %s, want %s", got, exports)
	}
}
