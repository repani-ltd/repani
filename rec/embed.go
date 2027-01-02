package rec

import _ "embed"

//go:embed rec.js
var js string

// JS returns rec.js, the JavaScript twin, embedded at build time so a server
// ships the code its Go side was built beside. It is an ES module that
// imports /row.js (repani.com/row's JS): serve both as text/javascript.
func JS() string { return js }
