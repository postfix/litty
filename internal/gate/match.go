package gate

import (
	"regexp"
	"strings"
	"unicode/utf8"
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
// "not_last". Option rows below L belong to the menu too. Option rows are
// contiguous when only blank rows or rows indented deeper than the option (its
// description), at most promptRows of them, lie between. The block runs from
// promptRows above the first row of the menu that ends at L, to L.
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
	for {
		n := nextOption(rows, last, +1, promptRows, optionLines)
		if n < 0 {
			break
		}
		last = n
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
	for {
		n := nextOption(rows, first, -1, promptRows, optionLines)
		if n < 0 {
			break
		}
		first = n
	}
	b := Block{Top: max(0, first-promptRows), First: first, Last: last}
	b.Rows = append([]string(nil), rows[b.Top:last+1]...)
	for i := first; i <= last; i++ {
		b.Options = append(b.Options, opts(i)...)
	}
	return b, ""
}

// optionCol is the rune column where the first option on row starts (its key,
// else its label), or -1 when the row holds no option.
func optionCol(row string, pats []*regexp.Regexp) int {
	col := -1
	for _, re := range pats {
		ki, li := re.SubexpIndex("key"), re.SubexpIndex("label")
		m := re.FindStringSubmatchIndex(row)
		if m == nil {
			continue
		}
		start := -1
		for _, g := range []int{ki, li} {
			if g >= 0 && m[2*g] >= 0 && (start < 0 || m[2*g] < start) {
				start = m[2*g]
			}
		}
		if start >= 0 {
			if c := utf8.RuneCountInString(row[:start]); col < 0 || c < col {
				col = c
			}
		}
	}
	return col
}

// nextOption returns the nearest option row after (dir +1) or before (dir -1)
// row i. Between the two rows may lie at most gap rows that are blank or
// indented deeper than the option (a description under it); any other row
// ends the menu. It returns -1 when there is no such row.
func nextOption(rows []string, i, dir, gap int, pats []*regexp.Regexp) int {
	col := optionCol(rows[i], pats)
	for j, n := i+dir, 0; j >= 0 && j < len(rows) && n <= gap; j, n = j+dir, n+1 {
		if len(optionsOf(rows[j], j, pats)) > 0 {
			return j
		}
		indent := len(rows[j]) - len(strings.TrimLeft(rows[j], " \t"))
		if strings.TrimSpace(rows[j]) != "" && utf8.RuneCountInString(rows[j][:indent]) <= col {
			return -1
		}
	}
	return -1
}
