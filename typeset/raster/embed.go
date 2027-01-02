package raster

import _ "embed"

//go:embed raster.js
var js string

// JS returns raster.js, a reader and an HTML renderer in JavaScript, so that
// a page is built with the one its Go side was built beside. It is an ES
// module with no imports.
func JS() string { return js }
