package gate

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"litty/internal/config"
	"litty/internal/rules"
	"litty/internal/tmux"
)

// Refusal is the reason a check refused a send. Its text is the reason code
// that follows "refused:" in a result.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// maxAnchors is the most anchor rows one answer may pin: each becomes a
// #{C:} term of the atomic condition.
const maxAnchors = 8

var (
	dontAsk = regexp.MustCompile(`(?i)don.?t ask|always|this session`)
	keyRe   = regexp.MustCompile(`^[A-Za-z0-9]$`)
)

// Check is the pure pre-send check over a Snapshot whose Command, Project
// and UTF8OK are already filled. It returns the prompt block and anchors (for
// an answer) or a Refusal naming the first failed check.
func Check(snap tmux.Snapshot, d rules.Decision, eng *rules.Engine) (Block, error) {
	r := d.Rule
	switch {
	case snap.InMode:
		return Block{}, Refusal("copy_mode")
	case snap.InputOff:
		return Block{}, Refusal("input_off")
	case snap.Synchronized:
		return Block{}, Refusal("synchronized")
	case snap.Paused:
		return Block{}, Refusal("paused")
	case !snap.UTF8OK:
		return Block{}, Refusal("no_utf8")
	case snap.Project == "" || snap.Path == "":
		// inside() cannot tell where an unknown project's folder is, so the
		// rules_in_project check below would pass for any rules file.
		return Block{}, Refusal("unknown_project")
	case snap.Command != r.Program:
		return Block{}, Refusal("program_changed")
	case snap.Project != d.Pane.Project:
		return Block{}, Refusal("project_changed")
	case inside(r.File, snap.Project):
		return Block{}, Refusal("rules_in_project")
	}
	if d.Action == "type" {
		text, _ := d.Args["text"].(string)
		if strings.IndexFunc(text, func(c rune) bool { return c < 0x20 || c == 0x7f }) >= 0 {
			return Block{}, Refusal("control_chars")
		}
		if shortReply(text) {
			return Block{}, Refusal("short_reply")
		}
	}
	switch d.Action {
	case "answer":
		b, err := checkAnswer(snap, d)
		if err == nil && touchesLittyConfig(b.Rows) {
			return Block{}, Refusal("litty_config")
		}
		return b, err
	case "type":
		if !cursorLineOK(snap, r) {
			return Block{}, Refusal("input_not_empty")
		}
		// No rule can switch this check off with its own options: it uses
		// every loaded rule's option_line and the largest prompt and footer rows.
		var pats []*regexp.Regexp
		pr, fr := r.PromptRows, r.FooterRows
		for _, x := range append(eng.Rules(), r) {
			pats = append(pats, x.OptionLine)
			pr, fr = max(pr, x.PromptRows), max(fr, x.FooterRows)
		}
		if _, why := FindBlock(snap.Rows, snap.CursorY, pr, fr, pats...); why == "" {
			return Block{}, Refusal("menu_open")
		}
		if text, _ := d.Args["text"].(string); strings.TrimSpace(text) == "" {
			return Block{}, Refusal("empty_text")
		}
	case "keys":
		if r.CursorLine != nil && !cursorLineOK(snap, r) {
			return Block{}, Refusal("input_not_empty")
		}
		keys, _ := d.Args["keys"].([]string)
		if len(keys) == 0 || slices.ContainsFunc(keys, func(k string) bool { return !slices.Contains(rules.AllowedKeys, k) }) {
			return Block{}, Refusal("bad_key")
		}
	default:
		return Block{}, Refusal("not_a_send")
	}
	// A model answer is valid only for the text it saw.
	if len(d.LLMAnswers) > 0 && rules.Digest(snap.Rows, d.AnchorRow, snap.CursorY) != d.LLMDigest {
		return Block{}, Refusal("llm_stale")
	}
	// type and keys have no prompt block: look from the topmost matched row
	// (or the anchor, else the screen top) down to the cursor.
	top := len(snap.Rows)
	for _, h := range d.Hits {
		if h.Row > snap.CursorY {
			// The send reads the rows down to the cursor only; a hit below it
			// lies outside what the check can vouch for.
			return Block{}, Refusal("hit_below_cursor")
		}
		top = min(top, h.Row)
	}
	if top == len(snap.Rows) {
		top = max(d.AnchorRow, 0)
	}
	if lo, hi := max(top, 0), min(snap.CursorY+1, len(snap.Rows)); lo > hi {
		return Block{}, Refusal("hit_below_cursor") // an anchor row below the cursor
	} else if top < len(snap.Rows) && touchesLittyConfig(snap.Rows[lo:hi]) {
		return Block{}, Refusal("litty_config")
	}
	if d.Action == "type" {
		// The prompt lock covers the cursor row (cursorLineOK checked it exists).
		return Block{Rows: []string{snap.Rows[snap.CursorY]}}, nil
	}
	return Block{}, nil
}

// touchesLittyConfig reports whether rows name litty's own configuration: a
// prompt that approves a write there could change the rules that approve it.
// This is a cheap block, not a proof: a path built at run time still passes.
func touchesLittyConfig(rows []string) bool {
	text := strings.Join(rows, "\n")
	for _, w := range []string{config.ConfigPath(), config.RulesPath(), "~/.config/litty", "$HOME/.config/litty", "${HOME}/.config/litty", "litty reload"} {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// inside reports whether file lies inside folder.
func inside(file, folder string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// shortReply is text of one or two letters or digits: such replies answer
// prompts, so they must go through answer with an option_line.
func shortReply(text string) bool {
	t := strings.TrimSpace(text)
	n := 0
	for _, c := range t {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			return false
		}
		n++
	}
	return n == 1 || n == 2
}

func cursorLineOK(snap tmux.Snapshot, r *rules.Rule) bool {
	return r.CursorLine != nil && snap.CursorY < len(snap.Rows) && r.CursorLine.MatchString(snap.Rows[snap.CursorY])
}

func checkAnswer(snap tmux.Snapshot, d rules.Decision) (Block, error) {
	r := d.Rule
	b, why := FindBlock(snap.Rows, snap.CursorY, r.PromptRows, r.FooterRows, r.OptionLine)
	if why != "" {
		return Block{}, Refusal(why)
	}

	// Re-check the condition over the block alone.
	rowMap := make([]int, len(b.Rows))
	for i := range rowMap {
		rowMap[i] = b.Top + i
	}
	text := strings.Join(b.Rows, "\n")
	ok, hits, err := r.Eval(rules.CondEnv{
		Pane: rules.Facts{ID: d.Pane.ID, Session: d.Pane.Session, Window: d.Pane.Window,
			Command: snap.Command, CWD: snap.Path, Project: d.Pane.Project, IdleSeconds: d.Pane.IdleSeconds},
		NewLines: text, Screen: strings.Join(snap.Rows, "\n"),
		Input: text, RowMap: rowMap, Rows: snap.Rows,
	}, d.LLMAnswers)
	if err != nil || !ok {
		return Block{}, Refusal("condition_changed")
	}

	// Anchors: every hit row inside the block, topmost first.
	for _, h := range hits {
		if h.Row >= b.Top && h.Row <= b.Last && !slices.Contains(b.Anchors, h.Row) {
			b.Anchors = append(b.Anchors, h.Row)
		}
	}
	slices.Sort(b.Anchors)
	switch {
	case len(b.Anchors) == 0:
		return Block{}, Refusal("no_anchor")
	case len(b.Anchors) > maxAnchors:
		return Block{}, Refusal("too_many_anchors")
	}

	// tmux's #{C:} returns the first matching row, so no row above an anchor
	// may match it. A match above the prompt block is an echo (Claude shows
	// "⎿ $ <command>" above its dialog): that hit is not an anchor, as long as
	// another one lies in the block and stays first. A row inside the block
	// above the anchor still refuses.
	kept := b.Anchors[:0:0]
	for _, a := range b.Anchors {
		pat := "*" + Sanitize(AnchorText(snap.Rows, a)) + "*"
		for _, inBlock := range snap.Rows[b.Top:a] {
			if Fnmatch(pat, inBlock) {
				return Block{}, Refusal("anchor_not_first")
			}
		}
		if !slices.ContainsFunc(snap.Rows[:b.Top], func(above string) bool { return Fnmatch(pat, above) }) {
			kept = append(kept, a)
		}
	}
	if len(kept) == 0 {
		return Block{}, Refusal("anchor_not_first")
	}
	b.Anchors = kept

	// The block must not occur again on the screen.
	norm := make([]string, len(snap.Rows))
	for i, row := range snap.Rows {
		norm[i] = rules.Normalize(row)
	}
	for j := 0; j+len(b.Rows) <= len(norm); j++ {
		if j != b.Top && slices.Equal(norm[j:j+len(b.Rows)], norm[b.Top:b.Top+len(b.Rows)]) {
			return Block{}, Refusal("not_unique")
		}
	}

	// The option.
	label, _ := d.Args["label"].(string)
	var chosen []Option
	for _, o := range b.Options {
		if strings.EqualFold(strings.TrimSpace(o.Label), strings.TrimSpace(label)) {
			chosen = append(chosen, o)
		}
	}
	switch {
	case len(chosen) == 0:
		return Block{}, Refusal("label_not_found")
	case len(chosen) > 1:
		return Block{}, Refusal("label_ambiguous")
	}
	if r.OptionLine.SubexpIndex("key") < 0 {
		if err := chooseByMoves(snap, d, &b, chosen[0]); err != nil {
			return Block{}, err
		}
	} else {
		b.Key = chosen[0].Key
		if k, _ := d.Args["key"].(string); k != "" {
			b.Key = k
		}
		if !keyRe.MatchString(b.Key) {
			return Block{}, Refusal("bad_key")
		}
	}

	// A model answer is valid only for the text it saw.
	if len(d.LLMAnswers) > 0 && rules.Digest(snap.Rows, b.Anchors[0], snap.CursorY) != d.LLMDigest {
		return Block{}, Refusal("llm_stale")
	}
	if dontAsk.MatchString(chosen[0].Label) && !r.AllowDontAsk {
		return Block{}, Refusal("dont_ask_option")
	}
	return b, nil
}

// chooseByMoves prepares an answer in a menu with no option keys: it counts
// the Down or Up presses from the one selected option to the chosen one, and
// pins the selected row like an anchor (no earlier row may match it), so the
// atomic command can check the selection has not moved.
func chooseByMoves(snap tmux.Snapshot, d rules.Decision, b *Block, chosen Option) error {
	if k, _ := d.Args["key"].(string); k != "" {
		return Refusal("bad_key") // there is no key to send
	}
	from, to := -1, -1
	for i, o := range b.Options {
		if o.Selected {
			if from >= 0 {
				return Refusal("no_selection")
			}
			from = i
		}
		if o == chosen {
			to = i
		}
	}
	if from < 0 {
		return Refusal("no_selection")
	}
	b.KeyLess, b.SelRow, b.Moves = true, b.Options[from].Row, to-from
	pat := "*" + Sanitize(AnchorText(snap.Rows, b.SelRow)) + "*"
	for _, above := range snap.Rows[:b.SelRow] {
		if Fnmatch(pat, above) {
			return Refusal("anchor_not_first")
		}
	}
	return nil
}

// AnchorText is the text of screen row i without trailing spaces.
func AnchorText(rows []string, i int) string { return strings.TrimRight(rows[i], " ") }

// recheckCondition re-evaluates the rule's condition over the whole fresh
// capture, for the send actions that have no prompt block. The person's typing
// echoes into the pane, which resets the idle time, so idle is the pane's
// current idle_seconds, not the decision's.
func recheckCondition(snap tmux.Snapshot, d rules.Decision, idle int) error {
	text := strings.Join(snap.Rows, "\n")
	ok, _, err := d.Rule.Eval(rules.CondEnv{
		Pane: rules.Facts{ID: d.Pane.ID, Session: d.Pane.Session, Window: d.Pane.Window,
			Command: snap.Command, CWD: snap.Path, Project: d.Pane.Project, IdleSeconds: idle},
		NewLines: text, Screen: text, Input: text, Rows: snap.Rows,
	}, d.LLMAnswers)
	if err != nil || !ok {
		return Refusal("condition_changed")
	}
	return nil
}
