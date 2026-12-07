package gate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litty/internal/config"
	"litty/internal/rules"
	"litty/internal/tmux"
)

const (
	ruleYes = `rule "q" [program: claude, prompt_rows: 3] {
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes")`
	ruleGit = `rule "git" [program: claude, footer_rows: 2, prompt_rows: 10] {
  has_keyword(["Do you want to proceed?"])
  && extract("(?s)Bash command[\\s│]*\\n[\\s│]*(.*?)[\\s│]*\\n[\\s│]*\\n").trim() == "git status"
} -> answer(label="Yes")`
	ruleDontAsk = `rule "q" [program: claude, prompt_rows: 3] {
  has_keyword(["Do you want to proceed?"])
} -> answer(label="Yes, and don't ask again")`
	ruleApt = `rule "apt" [program: bash, prompt_rows: 1, option_line: "(?P<key>[Yn])[/\\]]"] {
  has_keyword(["Do you want to continue?"])
} -> answer(label="Y")`
	ruleType = `rule "typer" [program: bash, cursor_line: "^\\$ $"] {
  has_keyword(["go ahead"])
} -> type(text="continue please")`
	ruleKeys = `rule "keyer" [program: bash, cursor_line: "^\\$ $"] {
  has_keyword(["go ahead"])
} -> keys(keys=["C-c"])`
	ruleMany = `rule "many" [program: claude, prompt_rows: 20] {
  has_keyword(["spam"])
} -> answer(label="Yes")`
)

var promptRows = []string{
	"Do you want to proceed?",
	"❯ 1. Yes",
	"  2. Yes, and don't ask again",
	"  3. No",
}

// engineWith loads one rule into a fresh engine.
func engineWith(t *testing.T, src string) (*rules.Engine, *rules.Rule) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "t.rules"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := rules.New()
	if err := eng.Load(dir, config.Config{}); err != nil {
		t.Fatal(err)
	}
	return eng, eng.Rules()[0]
}

// decide runs the real engine over rows to get the Decision a send would carry.
func decide(t *testing.T, eng *rules.Engine, command string, rows []string, cursor int) rules.Decision {
	t.Helper()
	text := strings.Join(rows, "\n")
	ev := rules.Event{
		Pane:     rules.Facts{ID: "%3", Session: "$1", Window: "@1", Command: command, CWD: "/p", Project: "/p"},
		NewLines: text, Screen: text, Rows: rows, CursorRow: cursor,
	}
	var got []rules.Decision
	eng.Eval(ev, nil, func(d rules.Decision) bool { got = append(got, d); return true })
	if len(got) != 1 {
		t.Fatalf("engine gave %d decisions over %q", len(got), text)
	}
	return got[0]
}

func snapOf(command string, rows []string, cursor int) tmux.Snapshot {
	return tmux.Snapshot{Rows: rows, CursorY: cursor, RawCommand: command, Path: "/p", Command: command, Project: "/p", UTF8OK: true}
}

func TestCheck(t *testing.T) {
	type tcase struct {
		name, rule string
		dec, cap   []string // decision-time rows, capture rows (default dec)
		decCur     int      // -1: last row
		capCur     int      // -1: last row
		prog       string   // default: the rule's program
		mut        func(*tmux.Snapshot, *rules.Decision, *rules.Rule)
		want       string // reason; "" passes
	}
	two := func(a, b []string) []string { return append(append([]string(nil), a...), b...) }
	typeRows := []string{"go ahead", "$ "}
	cases := []tcase{
		{name: "answer passes", rule: ruleYes, dec: promptRows},
		{name: "copy_mode", rule: ruleYes, dec: promptRows, want: "copy_mode", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.InMode = true }},
		{name: "input_off", rule: ruleYes, dec: promptRows, want: "input_off", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.InputOff = true }},
		{name: "synchronized", rule: ruleYes, dec: promptRows, want: "synchronized", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.Synchronized = true }},
		{name: "paused", rule: ruleYes, dec: promptRows, want: "paused", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.Paused = true }},
		{name: "no_utf8", rule: ruleYes, dec: promptRows, want: "no_utf8", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.UTF8OK = false }},
		{name: "program_changed", rule: ruleYes, dec: promptRows, want: "program_changed", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.Command = "bash" }},
		{name: "project_changed", rule: ruleYes, dec: promptRows, want: "project_changed", mut: func(s *tmux.Snapshot, _ *rules.Decision, _ *rules.Rule) { s.Project = "/other" }},
		{name: "rules_in_project", rule: ruleYes, dec: promptRows, want: "rules_in_project", mut: func(s *tmux.Snapshot, d *rules.Decision, r *rules.Rule) {
			s.Project = filepath.Dir(r.File)
			d.Pane.Project = s.Project
		}},
		{name: "rules file in a sibling folder passes", rule: ruleYes, dec: promptRows, mut: func(s *tmux.Snapshot, d *rules.Decision, r *rules.Rule) {
			s.Project = r.File + "x" // a prefix of the path, but not a parent folder
			d.Pane.Project = s.Project
		}},
		{name: "no_prompt", rule: ruleYes, dec: promptRows, cap: []string{"Do you want to proceed?", "", ""}, want: "no_prompt"},
		{name: "not_last", rule: ruleYes, dec: promptRows, cap: two(promptRows, []string{"live input box"}), capCur: 3, want: "not_last"},
		{name: "condition_changed", rule: ruleGit,
			dec: []string{"Bash command", "", "  git status", "", "Do you want to proceed?", "❯ 1. Yes", "  2. No"},
			cap: []string{"Bash command", "", "  rm -rf ~", "", "Do you want to proceed?", "❯ 1. Yes", "  2. No"}, want: "condition_changed"},
		{name: "git status passes", rule: ruleGit,
			dec: []string{"Bash command", "", "  git status", "", "Do you want to proceed?", "❯ 1. Yes", "  2. No"}},
		{name: "no_anchor", rule: `rule "n" [program: claude] { !has_keyword(["nope"]) } -> answer(label="Yes")`, dec: promptRows, want: "no_anchor"},
		{name: "too_many_anchors", rule: ruleMany,
			dec: []string{"spam", "spam", "spam", "spam", "spam", "spam", "spam", "spam", "spam", "1. Yes"}, want: "too_many_anchors"},
		{name: "anchor_not_first", rule: ruleYes,
			dec: promptRows, cap: two([]string{"Do you want to proceed?", "printed above", "printed above", "printed above", "printed above"}, promptRows), want: "anchor_not_first"},
		{name: "not_unique", rule: `rule "q" [program: claude, prompt_rows: 1, footer_rows: 4] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")`,
			dec: promptRows, cap: two(promptRows, promptRows), capCur: 3, want: "not_unique"},
		{name: "label_not_found", rule: `rule "q" [program: claude, prompt_rows: 3] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Maybe")`, dec: promptRows, want: "label_not_found"},
		{name: "label_ambiguous", rule: ruleYes, dec: []string{"Do you want to proceed?", "1. Yes", "2. yes"}, want: "label_ambiguous"},
		{name: "llm_stale", rule: ruleYes, dec: promptRows, want: "llm_stale", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) {
			d.LLMAnswers, d.LLMDigest = map[int]any{0: true}, "not-the-digest"
		}},
		{name: "llm digest matches", rule: ruleYes, dec: promptRows, mut: func(s *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) {
			d.LLMAnswers, d.LLMDigest = map[int]any{0: true}, rules.Digest(s.Rows, d.AnchorRow, s.CursorY)
		}},
		{name: "dont_ask_option", rule: ruleDontAsk, dec: promptRows, want: "dont_ask_option"},
		{name: "allow_dont_ask passes", rule: strings.Replace(ruleDontAsk, "prompt_rows: 3", "prompt_rows: 3, allow_dont_ask: true", 1), dec: promptRows},
		{name: "bad_key", rule: ruleYes, dec: promptRows, want: "bad_key", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["key"] = "x;y" }},
		{name: "apt passes", rule: ruleApt, dec: []string{"Do you want to continue? [Y/n]"}, prog: "bash"},
		{name: "type passes", rule: ruleType, dec: typeRows, prog: "bash"},
		{name: "input_not_empty (type)", rule: ruleType, dec: typeRows, cap: []string{"go ahead", "$ half written"}, prog: "bash", want: "input_not_empty"},
		{name: "menu_open", rule: ruleType + "\n" + ruleYes, dec: typeRows, prog: "bash", want: "menu_open",
			cap: []string{"go ahead", "Do you want to proceed?", "1. Yes", "2. No", "$ "}},
		{name: "control_chars newline", rule: ruleType, dec: typeRows, prog: "bash", want: "control_chars", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "a\nb" }},
		{name: "control_chars ESC", rule: ruleType, dec: typeRows, prog: "bash", want: "control_chars", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "a\x1bb" }},
		{name: "short_reply", rule: ruleType, dec: typeRows, prog: "bash", want: "short_reply", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "y" }},
		{name: "short_reply two chars", rule: ruleType, dec: typeRows, prog: "bash", want: "short_reply", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "ok" }},
		{name: "three-char text passes", rule: ruleType, dec: typeRows, prog: "bash", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "yes" }},
		{name: "empty_text", rule: ruleType, dec: typeRows, prog: "bash", want: "empty_text", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["text"] = "   " }},
		{name: "keys passes", rule: ruleKeys, dec: typeRows, prog: "bash"},
		{name: "input_not_empty (keys)", rule: ruleKeys, dec: typeRows, cap: []string{"go ahead", "$ draft"}, prog: "bash", want: "input_not_empty"},
		{name: "bad_key (keys)", rule: ruleKeys, dec: typeRows, prog: "bash", want: "bad_key", mut: func(_ *tmux.Snapshot, d *rules.Decision, _ *rules.Rule) { d.Args["keys"] = []string{"Enter"} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			eng, r := engineWith(t, c.rule)
			prog := c.prog
			if prog == "" {
				prog = "claude"
			}
			decCur := len(c.dec) - 1
			if c.decCur != 0 {
				decCur = c.decCur
			}
			d := decide(t, eng, prog, c.dec, decCur)
			capRows := c.cap
			if capRows == nil {
				capRows = c.dec
			}
			capCur := len(capRows) - 1
			if c.capCur != 0 {
				capCur = c.capCur
			}
			snap := snapOf(prog, capRows, capCur)
			if c.mut != nil {
				c.mut(&snap, &d, r)
			}
			b, err := Check(snap, d, eng)
			var ref Refusal
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("want pass, got refusal %v", err)
			case c.want != "" && !errors.As(err, &ref):
				t.Fatalf("want refusal %q, got %v", c.want, err)
			case c.want != "" && string(ref) != c.want:
				t.Fatalf("refusal %q, want %q", ref, c.want)
			case c.want == "" && d.Action == "answer" && len(b.Anchors) == 0:
				t.Fatalf("passing answer returned no anchors: %+v", b)
			}
		})
	}
}

func TestCheckChoosesTheExactYes(t *testing.T) {
	eng, _ := engineWith(t, ruleYes)
	d := decide(t, eng, "claude", promptRows, 3)
	b, err := Check(snapOf("claude", promptRows, 3), d, eng)
	if err != nil || b.Key != "1" {
		t.Fatalf("key %q err %v", b.Key, err)
	}
	d.Args["key"] = "2"
	if b, err = Check(snapOf("claude", promptRows, 3), d, eng); err != nil || b.Key != "2" {
		t.Fatalf("explicit key: %q %v", b.Key, err)
	}
}

func TestCheckAptSendsY(t *testing.T) {
	eng, _ := engineWith(t, ruleApt)
	rows := []string{"Do you want to continue? [Y/n]"}
	b, err := Check(snapOf("bash", rows, 0), decide(t, eng, "bash", rows, 0), eng)
	if err != nil || b.Key != "Y" {
		t.Fatalf("key %q err %v", b.Key, err)
	}
}

func TestCheckRefusesAnActionThatIsNotASend(t *testing.T) {
	eng, _ := engineWith(t, ruleYes)
	d := decide(t, eng, "claude", promptRows, 3)
	d.Action = "popup"
	_, err := Check(snapOf("claude", promptRows, 3), d, eng)
	if err == nil || err.Error() != "not_a_send" {
		t.Fatalf("err = %v, want not_a_send", err)
	}
}

func refusalOf(err error) string {
	var ref Refusal
	if errors.As(err, &ref) {
		return string(ref)
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func TestCheckRefusesPromptsThatTouchLittysOwnConfig(t *testing.T) {
	eng, _ := engineWith(t, ruleYes)
	rulesDir := config.RulesDir()
	for _, text := range []string{
		"echo x > ~/.config/litty/rules/a.rules",
		"cp evil " + rulesDir + "/b.rules",
		"cat " + config.ConfigDir() + "/config",
		"litty reload",
	} {
		rows := []string{"Do you want to proceed?", text, "❯ 1. Yes", "  2. No"}
		d := decide(t, eng, "claude", rows, 3)
		if _, err := Check(snapOf("claude", rows, 3), d, eng); refusalOf(err) != "litty_config" {
			t.Errorf("%q: got %q, want litty_config", text, refusalOf(err))
		}
	}
	rows := []string{"Do you want to proceed?", "ls /tmp", "❯ 1. Yes", "  2. No"}
	d := decide(t, eng, "claude", rows, 3)
	if _, err := Check(snapOf("claude", rows, 3), d, eng); err != nil {
		t.Errorf("unrelated prompt refused: %v", err)
	}
}

func TestCheckRefusesTypeAndKeysWhenTheScreenShowsLittysConfig(t *testing.T) {
	for _, rule := range []string{ruleType, ruleKeys} {
		eng, _ := engineWith(t, rule)
		rows := []string{"go ahead", "edit ~/.config/litty/rules/a.rules", "$ "}
		d := decide(t, eng, "bash", rows, 2)
		if _, err := Check(snapOf("bash", rows, 2), d, eng); refusalOf(err) != "litty_config" {
			t.Errorf("%s: got %q, want litty_config", d.Action, refusalOf(err))
		}
	}
}

func TestCheckRefusesWhenTheProjectIsUnknown(t *testing.T) {
	eng, _ := engineWith(t, ruleYes)
	d := decide(t, eng, "claude", promptRows, 3)
	for name, mut := range map[string]func(*tmux.Snapshot){
		"empty project": func(s *tmux.Snapshot) { s.Project = "" },
		"empty path":    func(s *tmux.Snapshot) { s.Path = "" },
	} {
		snap := snapOf("claude", promptRows, 3)
		mut(&snap)
		d := d
		d.Pane.Project = snap.Project
		if _, err := Check(snap, d, eng); refusalOf(err) != "unknown_project" {
			t.Errorf("%s: got %q, want unknown_project", name, refusalOf(err))
		}
	}
}

func TestCheckRefusesATypeDecisionWhoseScreenChangedDuringTheModelCall(t *testing.T) {
	eng, _ := engineWith(t, ruleType)
	rows := []string{"go ahead", "$ "}
	d := decide(t, eng, "bash", rows, 1)
	d.LLMAnswers, d.LLMDigest = map[int]any{0: true}, rules.Digest(rows, d.AnchorRow, 1)
	if _, err := Check(snapOf("bash", rows, 1), d, eng); err != nil {
		t.Fatalf("unchanged screen refused: %v", err)
	}
	changed := []string{"go ahead", "rm -rf x", "$ "}
	if _, err := Check(snapOf("bash", changed, 2), d, eng); refusalOf(err) != "llm_stale" {
		t.Fatalf("changed screen: got %q, want llm_stale", refusalOf(err))
	}
}

func TestLittyConfigCheckDoesNotCreateFolders(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LITTY_TEST_ROOT", root)
	touchesLittyConfig([]string{"ls"})
	if ents, _ := os.ReadDir(root); len(ents) != 0 {
		t.Fatalf("the check created %v", ents)
	}
}

func TestLittyConfigCheckMatchesHomeVariableForms(t *testing.T) {
	for _, w := range []string{"$HOME/.config/litty/rules/a", "${HOME}/.config/litty/rules/a"} {
		if !touchesLittyConfig([]string{"cat " + w}) {
			t.Errorf("%q not matched", w)
		}
	}
}

// A type send locks the cursor row (design file 10): Check hands it back as
// the block the daemon passes to Engine.Record.
func TestCheckTypeReturnsTheCursorRowAsItsBlock(t *testing.T) {
	eng, _ := engineWith(t, ruleType)
	rows := []string{"go ahead", "$ "}
	d := decide(t, eng, "bash", rows, 1)
	b, err := Check(snapOf("bash", rows, 1), d, eng)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Rows) != 1 || b.Rows[0] != "$ " {
		t.Fatalf("block rows %q, want the cursor row", b.Rows)
	}
}
