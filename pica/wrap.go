// Line breaking for pica: the breaker itself -- Knuth-Plass -- is
// repani.com/typeset/wrap, shared with the table language. What is
// pica's is the policy -- it always hyphenates, with
// typeset/wrap/hyphen's patterns, at the prose penalty -- and
// _emphasis_ tokenization. Every function here sets the first line
// on its own measure, first, for a paragraph opened by a run-in lead
// (a .term label); first equals width for any other.
package pica

import (
	"strings"
	"unicode/utf8"

	"repani.com/typeset/wrap"
	"repani.com/typeset/wrap/hyphen"
)

// Measurer reports advance widths in abstract integer units; see
// wrap.Measurer.
type Measurer = wrap.Measurer

// Line is one wrapped line; see wrap.Line.
type Line = wrap.Line

// Mono measures text for monospace surfaces: every rune, including
// the interword space, is one unit wide.
var Mono = wrap.Mono

// WrapLines wraps ONE paragraph ragged-right under the measurer,
// with the prose hyphen penalty.
func WrapLines(para string, first, width int, m Measurer) []Line {
	return wrap.Hyphenated(para, first, width, hyphen.Default, wrap.PenaltyProse, m)
}

// JustifyLines chooses justified line breaks for a paragraph
// carrying _..._ emphasis markers (doc.go, Emphasis) and returns
// lines at natural spacing (wrap.Justify). The markers are removed,
// each emphasized token is measured with em -- the emphasis face's
// measurer, so justification stays exact when the renderer switches
// faces -- and every returned Line carries the parallel Emph flags.
// Emphasis is whole-token: punctuation attached to an emphasized
// word sets with it, the classic compositor's rule. Interword
// spaces, and the hyphen hang, stay on the body measurer m.
func JustifyLines(para string, first, width int, m, em Measurer) []Line {
	return wrap.Justify(emphTokens(para, m, em), first, width, hyphen.Default, m)
}

// wrapText is the monospace text of WrapLines, for the text page and the
// mono PDF, which is that page printed.
func wrapText(para string, first, width int) []string {
	return released(WrapLines(held(para), first, width, Mono))
}

// foldText sets a line that is no paragraph -- a title, a heading, a
// label -- on width: as it was typed when it fits, else turned over
// between words, with no hyphen.
func foldText(s string, width int) []string {
	if utf8.RuneCountInString(s) <= width {
		return []string{s}
	}
	return released(wrap.Ragged(held(s), width, Mono))
}

// A space and a full stop that no line may part from what follows them:
// noncharacters, kept for a program's own use.
const (
	heldSpace = "\ufdd0"
	heldStop  = "\ufdd1"
)

// held keeps structure off the start of a line. The text page is wire
// markup, so a line that began with a dot command, a heading mark or a
// rule would be one there: such a word is held to the word before it, as
// pica fmt holds it (canBreak), and a name does not part before a full
// stop ("example" ".com"), though one wider than the page is still cut
// where the page ends.
func held(para string) string {
	var b strings.Builder
	prev := ""
	for i, w := range wrap.Fields(para) {
		switch {
		case i == 0:
		case canBreak(prev, w):
			b.WriteByte(' ')
		default:
			b.WriteString(heldSpace)
		}
		for k := range len(w) {
			if k > 0 && isDotCommand(w[k:]) {
				b.WriteString(heldStop)
			} else {
				b.WriteByte(w[k])
			}
		}
		prev = w
	}
	return b.String()
}

// released is the lines as they print.
func released(lines []Line) []string {
	out := wrap.Flatten(lines)
	r := strings.NewReplacer(heldSpace, " ", heldStop, ".")
	for i, ln := range out {
		out[i] = r.Replace(ln)
	}
	return out
}

// emphTokens tokenizes a marked paragraph: emphSegments strips the
// markers, words split at breaking whitespace as wrap.Fields does,
// and a word any rune of which is emphasized is measured whole
// with em.
func emphTokens(para string, m, em Measurer) []wrap.Token {
	var toks []wrap.Token
	tok := wrap.Token{M: m} // the word being read; it may cross segments
	for _, sg := range emphSegments(para) {
		for rest := sg.Text; rest != ""; {
			end := strings.IndexFunc(rest, wrap.IsBreakingSpace)
			if end < 0 {
				end = len(rest)
			}
			if tok.Text += rest[:end]; sg.Emph && end > 0 {
				tok.M, tok.Emph = em, true
			}
			if rest = rest[end:]; rest == "" {
				break
			}
			if tok.Text != "" {
				toks = append(toks, tok)
			}
			tok = wrap.Token{M: m}
			rest = strings.TrimLeftFunc(rest, wrap.IsBreakingSpace)
		}
	}
	if tok.Text != "" {
		toks = append(toks, tok)
	}
	return toks
}
