package rec

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"repani.com/chrometest"
	"repani.com/dec"
	"repani.com/row"
)

// The twin test: Go reads every case (the vectors alone and live, the
// lookups, the rows beneath a stream, the files lint refuses) and rec.js,
// in headless Chrome, must give the same answer word for word: the same
// error, or the same record encoded back to the same bytes.

type jsDecode struct {
	Schema string                      `json:"schema"`
	What   string                      `json:"what"`
	Key    string                      `json:"key"`
	Row    string                      `json:"row"`
	State  map[string][]map[string]any `json:"state"`
	Live   bool                        `json:"live"`
	Bodies []jsBody                    `json:"bodies"` // the state, as stored bodies
	Want   string                      `json:"want"`
	Check  string                      `json:"check"` // the check that refused it
	Hex    string                      `json:"hex"`
	KeyOf  string                      `json:"keyOf"` // the decoded record's key
}

type jsBody struct {
	Key string `json:"key"`
	Hex string `json:"hex"`
}

// jsValid is a value (a one-item row's text) checked against a named type.
type jsValid struct {
	Schema string `json:"schema"`
	Type   string `json:"type"`
	Row    string `json:"row"`
	Want   string `json:"want"`
}

type jsFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

type jsParse struct {
	Files []jsFile `json:"files"`
	Want  string   `json:"want"`
}

type jsCases struct {
	Schemas  map[string][]jsFile `json:"schemas"`
	KeyField map[string]string   `json:"keyField"`
	Types    []string            `json:"types"`
	IsoRows  int                 `json:"isoRows"`
	Decode   []jsDecode          `json:"decode"`
	Parse    []jsParse           `json:"parse"`
	Valid    []jsValid           `json:"valid"`
}

// parseCase is Go's answer to a schema of files, for rec.js to match.
func parseCase(files ...File) jsParse {
	_, err := Parse(files...)
	p := jsParse{Want: errText(err)}
	for _, f := range files {
		p.Files = append(p.Files, jsFile{f.Name, f.Text})
	}
	return p
}

func plain(m mem) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for t, rs := range m {
		for _, r := range rs {
			out[t] = append(out[t], r.Fields)
		}
	}
	return out
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func goCases(t *testing.T) jsCases {
	s := schema(t)
	lk, err := Parse(File{"lookup.rec", lookupSrc})
	if err != nil {
		t.Fatal(err)
	}
	c := jsCases{
		Schemas: map[string][]jsFile{
			"trip":   {{"names.rec", read(t, "testdata/names.rec")}, {"trip.rec", read(t, "testdata/trip.rec")}, {"iso.rec", read(t, "testdata/iso.rec")}},
			"lookup": {{"lookup.rec", lookupSrc}},
		},
		KeyField: keyField,
		Types:    s.Types(),
		IsoRows:  len(s.Rows("iso")),
	}
	decode := func(sch *Schema, d jsDecode, r row.Row, st State) {
		rec, err := sch.Decode(d.Key, r, st, d.Live)
		d.Want = errText(err)
		var ce *CheckError
		if errors.As(err, &ce) {
			d.Check = ce.Check
		}
		if err == nil {
			again, err := sch.Encode(rec, st)
			if err != nil {
				t.Fatalf("%s: encode: %v", d.What, err)
			}
			d.Hex = hex.EncodeToString(enc(t, again))
			if d.Key != "" {
				k, err := sch.KeyOf(rec)
				d.KeyOf = k + errText(err)
			}
		}
		c.Decode = append(c.Decode, d)
	}
	rowText := func(r row.Row) string {
		text, err := row.Format(r)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	add := func(sch *Schema, name, what, key string, r row.Row, st mem, live bool) {
		var s State
		if st != nil {
			s = st
		}
		decode(sch, jsDecode{Schema: name, What: what, Key: key, Row: rowText(r), State: plain(st), Live: live}, r, s)
	}
	// the stream as stored bodies: State reads them in any order, the last
	// under a key standing, an empty one deleted
	var bodies []Body
	var js []jsBody
	for _, b := range []struct {
		key string
		r   row.Row
	}{
		{"cur/EUR", row.Row{"cur", "EUR", nil}}, {"settle", row.Row{"settle", "JPY", nil}},
		{"cur/USD", row.Row{"cur", "USD", nil}}, {"cur/USD", nil}, {"cur/GBP", row.Row{"cur", "GBP", "£"}},
		{"cur/GBP", row.Row{"cur", "gbp", nil}}, // the last stands, and is no record
	} {
		var body []byte
		if b.r != nil {
			body = enc(t, b.r)
		}
		bodies = append(bodies, Body{b.key, body})
		js = append(js, jsBody{b.key, hex.EncodeToString(body)})
	}
	for _, cur := range []string{"EUR", "JPY", "USD", "GBP"} {
		r := row.Row{"p", row.Day(20736), cur, row.Decimal{Mantissa: 100000, Scale: 3}, nil, "CARA0000", "BEN00000"}
		if cur == "JPY" {
			r[3] = row.Decimal{Mantissa: 100}
		}
		decode(s, jsDecode{Schema: "trip", What: "bodies " + cur, Key: "e/0123456789ABCDEF0123456789", Row: rowText(r), Bodies: js, Live: true}, r, s.State(bodies))
	}
	for _, v := range []struct{ typ, val string }{
		{"name", `"anna"`}, {"name", `"Anna"`}, {"name", `"ånna"`}, {"label", `"hong-kong"`}, {"label", `"ha long"`},
		{"person", `"CARA0000"`}, {"text", `" "`}, {"int", `1`}, {"int", `"1"`}, {"nosuch", `1`}, {"money", `1.00`},
	} {
		r, err := row.Parse("0: " + map[bool]string{true: "str", false: "int"}[strings.HasPrefix(v.val, `"`)] + " = " + v.val + "\n")
		if v.val == "1.00" {
			r, err = row.Row{row.Decimal{Mantissa: 100, Scale: 2}}, nil
		}
		if err != nil {
			t.Fatal(err)
		}
		c.Valid = append(c.Valid, jsValid{"trip", v.typ, rowText(r), errText(s.Valid(v.typ, r[0]))})
	}
	// names.rec's visible, through a name and a label: what shows nothing
	// or moves what follows it, a zero-width space, a right-to-left
	// override, a no-break space, a next line, a tag; and one seen.
	for _, typ := range []string{"name", "label", "visible"} {
		for _, v := range []string{"anna\xe2\x80\x8b", "\xe2\x80\xaeanna", "anna\xc2\xa0eve", "an\xc2\x85na", "anna\xf3\xa0\x81\x81", "ánna"} {
			r := row.Row{v}
			c.Valid = append(c.Valid, jsValid{"trip", typ, rowText(r), errText(s.Valid(typ, v))})
		}
	}
	for _, v := range vectors(t) {
		r, err := row.Parse(v.text)
		if err != nil {
			t.Fatal(err)
		}
		add(s, "trip", v.what, v.key, r, trip, false)
		add(s, "trip", v.what+" (live)", v.key, r, trip, true)
	}
	// a check of a field only the key holds (Foreign) is judged under a key
	rate := row.Row{"rate", "EUR", row.Decimal{Mantissa: 172}, "JPY"}
	add(s, "trip", "a rate read alone", "", rate, trip, false)
	add(s, "trip", "a rate under the wrong key", "rate/USD", rate, trip, false)
	for _, b := range beneathCases() {
		add(s, "trip", "beneath "+text(b.d), "e/0123456789ABCDEF0123456789", payment(b.d), b.st, true)
	}
	for _, l := range lookupCases() {
		add(lk, "lookup", "lookup "+l.cur, "a/"+l.cur, row.Row{"a", l.cur}, l.st, l.live)
	}
	for i, f := range fixCases() {
		name := fmt.Sprint("fix", i)
		sch, err := Parse(File{"fix.rec", f.src})
		if err != nil {
			t.Fatal(err)
		}
		c.Schemas[name] = []jsFile{{"fix.rec", f.src}}
		add(sch, name, f.what, f.key, f.r, f.st, false)
	}
	for i, a := range arithCases {
		name := fmt.Sprint("arith", i)
		f := File{"arith.rec", arithSrc + "  check C: " + a.check + "\n"}
		sch, err := Parse(f)
		if err != nil {
			t.Fatal(err)
		}
		c.Schemas[name] = []jsFile{{f.Name, f.Text}}
		add(sch, name, a.check, "e/1", arithRow, nil, false)
	}
	for _, l := range lintCases {
		c.Parse = append(c.Parse, parseCase(File{"test.rec", l.src}))
	}
	for _, l := range hintCases {
		c.Parse = append(c.Parse, parseCase(File{"test.rec", l.src}))
	}
	app := File{"app.rec", "a cur:str in iso amount:dec scale iso[cur].digits at a/{cur}\n"}
	iso := File{"iso.rec", "iso code:str digits:int at iso/{code} once\n  - EUR 2\n"}
	c.Parse = append(c.Parse, parseCase(app, iso), parseCase(app, iso, File{"more.rec", "\niso code:str at iso/{code}\n"}))
	return c
}

// TestJS runs rec.js against Go's answers in headless Chrome. Skips when
// there is no Chrome.
func TestJS(t *testing.T) {
	if !chrometest.Available(chrometest.Options{}) {
		t.Skip("no Chrome; set CHROMETEST_CHROME to its binary to test rec.js")
	}
	cases, err := json.Marshal(goCases(t))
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
	serve("/dec.js", "text/javascript", []byte(dec.JS()))
	serve("/rec.js", "text/javascript", []byte(JS()))
	serve("/rec_test.js", "text/javascript", []byte(read(t, "testdata/rec_test.js")))
	serve("/cases.json", "application/json", cases)
	serve("/", "text/html", []byte("<!doctype html><title>rec.js</title>"))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := chrometest.Chrome(t, chrometest.Options{})
	p.Navigate(srv.URL + "/")
	var res struct {
		Fails []string
		Count int
	}
	if err := json.Unmarshal(p.Eval(`import("/rec_test.js").then((m) => m.run())`), &res); err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Fails {
		t.Error(f)
	}
	if res.Count == 0 {
		t.Fatal("rec.js ran no cases")
	}
	t.Logf("rec.js: %d cases, %d failures", res.Count, len(res.Fails))
}
