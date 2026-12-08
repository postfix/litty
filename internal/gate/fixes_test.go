package gate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litty/internal/config"
	"litty/internal/fixture"
	"litty/internal/rules"
)

// fixtureResult runs the named recorded screen through a one-rule engine and
// returns the outcome of its first decision.
func fixtureResult(t *testing.T, dir, name, rule string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "t.rules")
	if err := os.WriteFile(p, []byte(rule), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := rules.New()
	if err := eng.LoadFiles([]string{p}, config.Config{}); err != nil {
		t.Fatal(err)
	}
	fx, err := fixture.Load(filepath.Join("..", "..", "fixtures", dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fx {
		if f.Name == name {
			ls := fixture.Lines(eng, f)
			if len(ls) == 0 {
				return "-"
			}
			return ls[0].Result
		}
	}
	t.Fatalf("no fixture %s in %s", name, dir)
	return ""
}

// Claude 2.1.337 echoes the command ("⎿  $ touch …") above its approval
// dialog: a rule narrowed by the command text must still be answerable.
func TestAnchorEchoAboveBlockIsIgnored(t *testing.T) {
	const head = `rule "r" [program: claude, prompt_rows: 9, footer_rows: 2, dry_run: true] {`
	for _, c := range []struct{ name, cond, want string }{
		{"keyword and command text", `has_keyword(["Do you want to proceed?"]) && matches("touch litty-probe")`, "would_answer"},
		{"extract of the command", `has_keyword(["Do you want to proceed?"]) && extract("(?m)^ (touch litty-probe[^\\n]*)$").trim() == "touch litty-probe.txt"`, "would_answer"},
		{"only the echoed text", `matches("touch litty-probe")`, "would_refuse:anchor_not_first"},
	} {
		got := fixtureResult(t, "claude/2.1.337", "approval-1", head+"\n  "+c.cond+"\n} -> answer(label=\"Yes\")\n")
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Claude's AskUserQuestion menu has a description row under each option: every
// option up to the separator belongs to the menu, so option 2 is answerable.
func TestOptionsWithDescriptionRows(t *testing.T) {
	const rule = `rule "r" [program: claude, prompt_rows: 3, footer_rows: 3, dry_run: true] {
  has_keyword(["Which file should I edit"])
} -> answer(label="LABEL")
`
	for _, c := range []struct{ label, want string }{
		{"1. README.md", "would_answer"},
		{"2. notes.txt", "would_answer"},
		{"Type something.", "would_answer"},
		{"Chat about this", "would_refuse:label_not_found"}, // behind the separator
	} {
		got := fixtureResult(t, "claude/2.1.337", "question-1", strings.Replace(rule, "LABEL", c.label, 1))
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
	// agy's menu has no description rows and keeps working.
	const agy = `rule "r" [program: agy, prompt_rows: 3, footer_rows: 3, dry_run: true] {
  has_keyword(["Which file would you like to edit"])
} -> answer(label="notes.txt")
`
	if got := fixtureResult(t, "agy/1.5.25", "question-1", agy); got != "would_answer" {
		t.Errorf("agy: got %q, want would_answer", got)
	}
}

// A type or keys condition that hits a row below the cursor used to panic in
// Check (slice bounds); it is refused instead. Claude's question dialog has
// "Chat about this" below the cursor row.
func TestKeysHitBelowCursorIsRefusedNotPanic(t *testing.T) {
	const r = `rule "r" [program: claude, dry_run: true] { has_keyword(["Chat about this"]) } -> keys(keys=["Escape"])`
	if got := fixtureResult(t, "claude", "2.1.337/question-1", r); got != "would_refuse:hit_below_cursor" {
		t.Errorf("got %q", got)
	}
	const ok = `rule "r" [program: claude, dry_run: true] { has_keyword(["Which file should I edit"]) } -> keys(keys=["Escape"])`
	if got := fixtureResult(t, "claude", "2.1.337/question-1", ok); got != "would_keys" {
		t.Errorf("hit above the cursor: got %q", got)
	}
}
