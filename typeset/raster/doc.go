// Package raster is the raster format (RASTER.t): a board of text in
// bytes, its rows made of segments in eight colours, bold, and links.
//
// A program builds a Board, adding rows of segments, and Append writes
// it, or AppendUpdate what changed since another. A Reader takes those
// bytes, whole boards and updates, and holds the board they leave; Shown
// is what a screen shows of each row of it. JS is the same reader for a
// browser, with a function that gives a board as HTML.
//
// The package holds no content type and imports only the standard
// library, so that a renderer stays small: tables are set on a board by
// typeset/tbl.
package raster
