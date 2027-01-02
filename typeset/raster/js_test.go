package raster

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"repani.com/chrometest"
)

// raster.js is held to the same vectors as read.go, in headless Chrome, and
// its HTML to a record of it.
func TestJS(t *testing.T) {
	if !chrometest.Available(chrometest.Options{}) {
		t.Skip("no Chrome; set CHROMETEST_CHROME to its binary to test raster.js")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<!doctype html><title>raster.js</title>")
	})
	mux.HandleFunc("/raster.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, JS())
	})
	for _, name := range []string{"vectors.json", "raster_test.js"} {
		mux.HandleFunc("/"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "testdata/"+name)
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := chrometest.Chrome(t, chrometest.Options{})
	p.Navigate(srv.URL + "/")
	var res struct {
		Fails []string
		Count int
	}
	if err := json.Unmarshal(p.Eval(`import("/raster_test.js").then(m => m.run())`), &res); err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Fails {
		t.Error(f)
	}
	if want := len(load(t).Read); res.Count != want {
		t.Errorf("raster.js ran %d cases of %d", res.Count, want)
	}

	// RASTER.t's example, with a link the page will not follow after it, a
	// heading, labels, a footer, and characters that are markup or not in
	// every font.
	b := Board{Width: 24, Language: Greek, Rows: []Row{
		{Role: Title, Segments: []Segment{{Text: "Departures", FG: White, BG: Blue}}},
		{Role: Rule},
		{Segments: []Segment{{Text: "22:50 "}, {Text: "Athens", Target: "903"}, {Text: "  "}, {Text: "Late", FG: Yellow, Bold: true}}},
		{Segments: []Segment{{Text: "x", Target: "javascript:alert(1)"}, {Text: " <b> & \" █"}}},
		{Role: Heading, Segments: []Segment{{Text: "Αύριο"}}},
		{Role: Labels}, {Role: Footer, Segments: []Segment{{Text: "€"}}},
	}}
	raw, err := b.Append(nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `<div class="board" style="--w:24" lang="el">` +
		`<h2 class="row title"><span class="f7 g4">Departures</span><span class="g4">              </span></h2>` +
		`<hr>` +
		`<div class="row">22:50 <a href="#903"><u>Athens</u></a><span class="f3 b">  Late</span>      </div>` +
		`<div class="row">x &#60;b&#62; &#38; &#34; <i>█</i>             </div>` +
		`<h3 class="row heading">Αύριο                   </h3>` +
		`<div class="row labels">                        </div>` +
		`<div class="row footer">€                       </div>` +
		`</div>`
	if got := p.Str(fmt.Sprintf(`import("/raster_test.js").then(m => m.example("%x"))`, raw)); got != want {
		t.Errorf("the HTML is\n%s\nwant\n%s", got, want)
	}
}
