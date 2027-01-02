package dec

import _ "embed"

//go:embed dec.js
var js string

// JS returns dec.js, the JavaScript twin, embedded at build time so a server
// ships the code its Go side was built beside. It is an ES module that
// imports /row.js: serve both as text/javascript.
func JS() string { return js }
