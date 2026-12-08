package popup

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	minW, minH = 30, 5
	indent     = 2 // the body indents text and hint by two cells
	rightPad   = 2
)

func hintFor(plain bool) string {
	if plain {
		return "any key closes"
	}
	return "Esc or q closes and goes to the pane"
}

// wrap breaks text into lines of at most width cells, at spaces where it can
// and inside a word that is wider than the line. Embedded newlines are kept.
// width <= 0 disables wrapping.
func wrap(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		if width <= 0 {
			out = append(out, para)
			continue
		}
		line, lw := "", 0
		flush := func() { out = append(out, line); line, lw = "", 0 }
		for _, word := range strings.Fields(para) {
			ww := ansi.StringWidth(word)
			if lw > 0 && lw+1+ww <= width {
				line, lw = line+" "+word, lw+1+ww
				continue
			}
			if lw > 0 {
				flush()
			}
			for ww > width { // hard-break a word wider than the line
				cut, cw := 0, 0
				for i, r := range word {
					rw := ansi.StringWidth(string(r))
					if cw+rw > width {
						break
					}
					cw += rw
					cut = i + len(string(r))
				}
				if cut == 0 { // a single cell wider than the line
					cut = len(string([]rune(word)[0]))
					cw = ansi.StringWidth(word[:cut])
				}
				out = append(out, word[:cut])
				word, ww = word[cut:], ww-cw
			}
			line, lw = word, ww
		}
		flush()
	}
	return out
}

// Size is the outer popup size, in cells, for the warn body showing text on a
// client of cw x ch cells; it is 0, 0 (full client) when the client's size is
// unknown. Width: the widest line or the hint, plus indent and right padding,
// plus the border; text wraps at 80% of the client. Height: the body's blank
// line, text, blank line, hint and final newline, plus the border.
func Size(text string, plain bool, cw, ch int) (w, h int) {
	if cw <= 0 || ch <= 0 {
		return 0, 0
	}
	hintW := indent + ansi.StringWidth(hintFor(plain)) + 2 + rightPad // "(hint)"
	lines := wrap(text, cw*8/10-2-indent-rightPad)
	need := hintW
	for _, l := range lines {
		need = max(need, indent+ansi.StringWidth(l)+rightPad)
	}
	// Wrap again at the final inner width, as the body will.
	lines = wrap(text, need-indent-rightPad)
	w = min(max(need+2, minW), cw)
	h = min(max(len(lines)+4+2, minH), ch)
	return w, h
}
