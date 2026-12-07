package gate

import (
	"regexp"
	"strings"
)

// Sanitize makes s safe to place inside a tmux format string: every rune
// outside [A-Za-z0-9 ./_-] becomes "?", an fnmatch single-character wildcard.
// Nothing sanitized ever needs tmux quoting.
func Sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' || r == '.' || r == '/' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// Fnmatch reports whether pattern matches s with fnmatch(…, 0) semantics
// restricted to the wildcards a sanitized pattern can hold: "*" and "?" both
// also match "/". "?" matches one character; glibc also accepts a match that
// reads s as raw bytes, so either reading matching is a match. The two
// readings are never mixed within one pattern.
func Fnmatch(pattern, s string) bool {
	if wild([]rune(pattern), []rune(s)) {
		return true
	}
	return wild(bytesAsRunes(pattern), bytesAsRunes(s))
}

func bytesAsRunes(s string) []rune {
	r := make([]rune, len(s))
	for i := range len(s) {
		r[i] = rune(s[i])
	}
	return r
}

// wild matches p against s with "*" and "?" wildcards (iterative, linear
// backtracking over the last star).
func wild(p, s []rune) bool {
	pi, si, star, mark := 0, 0, -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case star >= 0:
			mark++
			pi, si = star+1, mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// Option is one selectable answer in a prompt block.
type Option struct {
	Row        int
	Key, Label string
	Selected   bool // the sel group matched: the menu's selection is on this option
}

// Block is the prompt block found at a pane's cursor.
type Block struct {
	Top, First, Last int // screen rows: block start, first and last option row
	Rows             []string
	Options          []Option
	// Filled by Check for an answer: the anchor rows, topmost (the main
	// anchor) first, and the key to send.
	Anchors []int
	Key     string
	// Filled by Check for an answer in a menu without option keys (no key
	// group in option_line): the row of the selected option and how many
	// presses of Down (positive) or Up (negative) reach the chosen one.
	KeyLess bool
	SelRow  int
	Moves   int
}

// optionsOf returns the options on one row: each regex match of each pattern
// is one option, with its key and label groups (label defaults to key). A
// pattern with no key group is a menu without keys: its sel group marks the
// selected option and its label group is required.
func optionsOf(row string, rowIdx int, pats []*regexp.Regexp) []Option {
	var out []Option
	for _, re := range pats {
		ki, li, si := re.SubexpIndex("key"), re.SubexpIndex("label"), re.SubexpIndex("sel")
		if ki < 0 && (si < 0 || li < 0) {
			continue
		}
		for _, m := range re.FindAllStringSubmatch(row, -1) {
			o := Option{Row: rowIdx}
			if ki >= 0 {
				o.Key, o.Label = m[ki], m[ki]
			}
			if li >= 0 && m[li] != "" {
				o.Label = m[li]
			}
			o.Selected = si >= 0 && m[si] != ""
			out = append(out, o)
		}
	}
	return out
}

// FindBlock is the prompt-block finder shared by Check and by arming. An
// option row is a row on which an option_line pattern matches at least once.
// L is the last option row at or above cursorRow; more than footerRows
// non-blank rows between L and the cursor, plus below the cursor, is
// "not_last". Option rows directly below L belong to the menu too. The block runs from promptRows above the first row of the
// contiguous option rows that end at L, to L.
func FindBlock(rows []string, cursorRow, promptRows, footerRows int, optionLines ...*regexp.Regexp) (Block, string) {
	opts := func(i int) []Option { return optionsOf(rows[i], i, optionLines) }
	last := -1
	for i := min(cursorRow, len(rows)-1); i >= 0; i-- {
		if len(opts(i)) > 0 {
			last = i
			break
		}
	}
	if last < 0 {
		return Block{}, "no_prompt"
	}
	// A program may park the cursor on the selected option instead of below
	// the menu: the menu goes on below the cursor row.
	for last+1 < len(rows) && len(opts(last+1)) > 0 {
		last++
	}
	extra := 0
	for i := last + 1; i < len(rows); i++ {
		if i != cursorRow && strings.TrimSpace(rows[i]) != "" {
			extra++
		}
	}
	if extra > footerRows {
		return Block{}, "not_last"
	}
	first := last
	for first > 0 && len(opts(first-1)) > 0 {
		first--
	}
	b := Block{Top: max(0, first-promptRows), First: first, Last: last}
	b.Rows = append([]string(nil), rows[b.Top:last+1]...)
	for i := first; i <= last; i++ {
		b.Options = append(b.Options, opts(i)...)
	}
	return b, ""
}
