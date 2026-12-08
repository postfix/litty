package rules

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litty/internal/config"
	"litty/internal/screen"
)

func mustParse(t *testing.T, src string) []RuleSrc {
	t.Helper()
	rs, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return rs
}

// The author's example rule from concepts_brief.md, with the action name
// mapped as the design says (tmux_send_keys -> keys).
func TestParseAuthorExample(t *testing.T) {
	rs := mustParse(t, `
# comment line
rule "ci-build-stuck" [priority: 50, cooldown: 90s, stop: false, program: cargo] {
  pane.command in ["cargo", "npm", "go", "docker"]
  && !has_keyword(["Successfully built", "PASS"])
  && (pane.idle_seconds > 300 || llm("Is this build hung waiting for an interactive prompt?"))
} -> keys(keys=["C-c"])
`)
	if len(rs) != 1 {
		t.Fatalf("got %d rules", len(rs))
	}
	r := rs[0]
	if r.Name != "ci-build-stuck" || r.Action != "keys" || r.Line != 3 {
		t.Fatalf("bad rule: %+v", r)
	}
	if o := r.Options["priority"]; o.Val.Kind != KindNumber || o.Val.Num != 50 {
		t.Errorf("priority = %+v", o)
	}
	if o := r.Options["cooldown"]; o.Val.Kind != KindDuration || o.Val.Dur != 90*time.Second {
		t.Errorf("cooldown = %+v", o)
	}
	if o := r.Options["stop"]; o.Val.Kind != KindBool || o.Val.Bool {
		t.Errorf("stop = %+v", o)
	}
	if o := r.Options["program"]; o.Val.Kind != KindName || o.Val.Str != "cargo" {
		t.Errorf("program = %+v", o)
	}
	if !strings.Contains(r.Cond, `llm("Is this build hung`) {
		t.Errorf("cond = %q", r.Cond)
	}
	if len(r.Args) != 1 || r.Args[0].Name != "keys" || r.Args[0].Expr != `["C-c"]` {
		t.Errorf("args = %+v", r.Args)
	}
}

func TestParseRegexQuantifierInBody(t *testing.T) {
	rs := mustParse(t, `rule "r" { matches("\\d{3}") && screen.contains('}') } -> popup(text="x")`)
	if want := `matches("\\d{3}") && screen.contains('}')`; strings.TrimSpace(rs[0].Cond) != want {
		t.Fatalf("cond = %q, want %q", rs[0].Cond, want)
	}
}

func TestParseBraceInCommentAndString(t *testing.T) {
	rs := mustParse(t, "rule \"r\" {\n  has_keyword([\"}\"]) // a } in a comment\n  && r\"}\" != screen\n} -> popup(text=\"}\")")
	if len(rs) != 1 || !strings.Contains(rs[0].Cond, "&& r\"}\" != screen") {
		t.Fatalf("rules = %+v", rs)
	}
	if rs[0].Args[0].Expr != `"}"` {
		t.Fatalf("arg = %q", rs[0].Args[0].Expr)
	}
}

func TestParseArgWithLLMChoiceCommas(t *testing.T) {
	rs := mustParse(t, `rule "r" { true } -> popup(text=llm_choice("q", ["a","b"]), target="last_used")`)
	a := rs[0].Args
	if len(a) != 2 || a[0].Expr != `llm_choice("q", ["a","b"])` || a[1].Name != "target" || a[1].Expr != `"last_used"` {
		t.Fatalf("args = %+v", a)
	}
}

func TestParseErrorsCarryLineAndColumn(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"unknown option", "\n\nrule \"r\" [bogus: 1] { true } -> popup(text=\"x\")", "3:11:"},
		{"unknown action", "rule \"r\" { true } -> explode()", "1:22:"},
		{"view was removed", "rule \"r\" { true } -> view(path=\"x\")", "1:22: unknown action \"view\""},
		{"unknown arg", "# c\nrule \"r\" { true } -> popup(nope=\"x\")", "2:28:"},
		{"unterminated body", "rule \"r\" {\n true &&\n", "1:11:"},
		{"unterminated string in body", "rule \"r\" { \"abc }\n-> popup(text=\"x\")", "1:12:"},
		{"missing arrow", "rule \"r\" { true } popup(text=\"x\")", "1:19:"},
		{"bad option type", "rule \"r\" [priority: \"high\"] { true } -> popup(text=\"x\")", "1:21:"},
		{"duplicate option", "rule \"r\" [stop: true, stop: false] { true } -> popup(text=\"x\")", "1:23:"},
		{"mismatched bracket", "rule \"r\" { (1] } -> popup(text=\"x\")", "1:14:"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.src))
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want prefix %q", c.name, err, c.want)
		}
	}
}

func compileOne(src string, cfg config.Config) (*Rule, error) {
	rs, err := Parse([]byte(src))
	if err != nil {
		return nil, err
	}
	return Compile(rs[0], cfg)
}

func TestCompileRejectsInvalidRules(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"idle-only type needs cooldown", `rule "r" [program: x, cursor_line: "^> $"] { pane.idle_seconds > 15 } -> type(text="hello")`, "idle-only type/keys rule needs a cooldown"},
		{"idle-only keys needs cooldown", `rule "r" [program: x] { pane.idle_seconds > 15 } -> keys(keys=["C-c"])`, "idle-only type/keys rule needs a cooldown"},
		{"keys needs program", `rule "r" { true } -> keys(keys=["C-c"])`, "program"},
		{"type needs program", `rule "r" [cursor_line: "^> $"] { true } -> type(text="hello")`, "program"},
		{"answer needs program", `rule "r" { true } -> answer(label="Yes")`, "program"},
		{"type needs cursor_line", `rule "r" [program: x] { true } -> type(text="hello")`, "cursor_line"},
		{"keys Enter", `rule "r" [program: x] { true } -> keys(keys=["Enter"])`, "Enter"},
		{"keys -R", `rule "r" [program: x] { true } -> keys(keys=["-R"])`, "-R"},
		{"keys not literal", `rule "r" [program: x] { true } -> keys(keys=[screen])`, "literal"},
		{"answer key ~", `rule "r" [program: x] { true } -> answer(label="x", key="~")`, "key"},
		{"answer key long", `rule "r" [program: x] { true } -> answer(label="x", key="12")`, "key"},
		{"llm in action arg", `rule "r" { true } -> popup(text=llm_choice("q", ["a","b"]))`, "action"},
		{"llm no model", `rule "r" { llm("q") } -> popup(text="x")`, "model"},
		{"llm question not literal", `rule "r" [model: "m"] { llm(screen) } -> popup(text="x")`, "literal"},
		{"llm_choice options not literal", `rule "r" [model: "m"] { llm_choice("q", [screen]) == "a" } -> popup(text="x")`, "literal"},
		{"condition not bool", `rule "r" { "a" + "b" } -> popup(text="x")`, "bool"},
		{"argument type", `rule "r" { true } -> popup(text=1)`, "text"},
		{"missing required arg", `rule "r" { true } -> popup()`, "text"},
		{"bad option_line regex", `rule "r" [program: x, option_line: "("] { true } -> answer(label="a")`, "option_line"},
		{"option_line without key group", `rule "r" [program: x, option_line: "(?P<label>x)"] { true } -> answer(label="a")`, "key"},
		{"option_line with sel but no label", `rule "r" [program: x, option_line: "(?P<sel>x)"] { true } -> answer(label="a")`, "label"},
		{"bad cursor_line regex", `rule "r" [program: x, cursor_line: "("] { true } -> keys(keys=["C-c"])`, "cursor_line"},
		{"argv[0] not literal", `rule "r" { true } -> run(argv=[screen, "-x"])`, "argv"},
		{"argv empty", `rule "r" { true } -> run(argv=[])`, "argv"},
		{"reserved name", `rule "r" { __llm_0 } -> popup(text="x")`, "__"},
		{"bad target literal", `rule "r" { true } -> popup(text="x", target="nowhere")`, "target"},
		{"undefined variable", `rule "r" { nosuch == 1 } -> popup(text="x")`, "nosuch"},
	}
	for _, c := range cases {
		_, err := compileOne(c.src, config.Config{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestCompileAcceptsValidRules(t *testing.T) {
	cases := []struct{ name, src string }{
		{"condition functions", `rule "r" { has_keyword(["a"]) && matches("x+") && extract("(y)").trim() == "y" && pane.idle_seconds > 3 } -> popup(text="x")`},
		{"llm with config model", `rule "r" { llm("q") } -> popup(text="x")`},
		{"llm with rule model", `rule "r" [model: "m"] { llm_choice("q", ["a", "b"]) == "a" } -> popup(text="x")`},
		{"answer", `rule "r" [program: claude, footer_rows: 1] { true } -> answer(label="Yes")`},
		{"run", `rule "r" { true } -> run(argv=["echo", pane.project], show="background")`},
		{"keyless menu", `rule "r" [program: x, option_line: "^(?P<sel>>)? (?P<label>\\w+)$"] { true } -> answer(label="Yes")`},
	}
	for _, c := range cases {
		src := c.src
		cfg := config.Config{}
		if c.name == "llm with config model" {
			cfg.JevModel = "m"
		}
		r, err := compileOne(src, cfg)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if r.Name != "r" {
			t.Errorf("%s: name = %q", c.name, r.Name)
		}
	}
}

func TestCompileRecordsQuestionsAndLiterals(t *testing.T) {
	cfg := config.Config{JevModel: "m"}
	r, err := compileOne(`rule "r" { llm("first?") && llm_choice("second?", ["a", "b"]) == "a" } -> run(argv=["ls", pane.cwd])`, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Questions) != 2 || r.Questions[0].Text != "first?" || r.Questions[0].Choice ||
		r.Questions[1].Text != "second?" || !r.Questions[1].Choice || len(r.Questions[1].Options) != 2 {
		t.Fatalf("questions = %+v", r.Questions)
	}
	if len(r.ArgvLit) != 2 || !r.ArgvLit[0] || r.ArgvLit[1] {
		t.Fatalf("ArgvLit = %v", r.ArgvLit)
	}
}

// --- engine helpers -----------------------------------------------------------

// writeRules writes rule files named 10.rules, 20.rules ... with mode 0600.
func writeRules(t *testing.T, dir string, texts ...string) {
	t.Helper()
	for i, txt := range texts {
		name := filepath.Join(dir, strings.Replace("N0.rules", "N", string(rune('1'+i)), 1))
		if err := os.WriteFile(name, []byte(txt), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newEngine(t *testing.T, cfg config.Config, texts ...string) *Engine {
	t.Helper()
	dir := t.TempDir()
	writeRules(t, dir, texts...)
	e := New()
	if err := e.Load(dir, cfg); err != nil {
		t.Fatalf("Load: %v", err)
	}
	return e
}

var testNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

// screenEvent builds an output event whose new_lines and screen are the rows.
func screenEvent(rows ...string) Event {
	text := strings.Join(rows, "\n")
	m := make([]int, len(rows))
	for i := range m {
		m[i] = i
	}
	return Event{
		Pane:     Facts{ID: "%1", Session: "$1", Window: "@1", Command: "claude", CWD: "/p", Project: "/p"},
		NewLines: text, RowMap: m, Screen: text, ScreenMap: m, Rows: rows, CursorRow: len(rows) - 1,
	}
}

// run evaluates ev and returns the emitted decisions. Each decision is
// recorded with result, as the daemon's dispatch does; stopOn decides stop.
func run(e *Engine, ev Event, ask LLM, result string) []Decision {
	var out []Decision
	e.Eval(ev, ask, func(d Decision) bool {
		out = append(out, d)
		e.Record(d, result, "", nil)
		return d.Rule != nil && d.Rule.StopsAfter(result)
	})
	return out
}

func names(ds []Decision) string {
	var n []string
	for _, d := range ds {
		n = append(n, d.Rule.Name)
	}
	return strings.Join(n, ",")
}

// --- conditions and llm -----------------------------------------------------

func TestHasKeywordMatchesPhraseEndingInPunctuation(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { has_keyword(["Do you want to proceed?"]) } -> popup(text="x")`)
	if got := run(e, screenEvent("Do you want to proceed?\n"), nil, "popup"); len(got) != 1 {
		t.Fatalf("decisions = %d, want 1", len(got))
	}
}

func TestHasKeywordNeedsWordBoundaryAndIgnoresCase(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { has_keyword(["pass"]) } -> popup(text="x")`)
	if got := run(e, screenEvent("bypassing"), nil, "popup"); len(got) != 0 {
		t.Fatalf("matched inside a word")
	}
	if got := run(e, screenEvent("tests PASS."), nil, "popup"); len(got) != 1 {
		t.Fatalf("did not match PASS.")
	}
}

func TestLLMNotAskedWhenOrIsDecided(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `rule "r" { has_keyword(["go"]) || llm("q?") } -> popup(text="x")`)
	asked := 0
	ask := func(string, string, string, string, []string, string, []string, float64, float64) (any, error) {
		asked++
		return true, nil
	}
	if got := run(e, screenEvent("go"), ask, "popup"); len(got) != 1 || asked != 0 {
		t.Fatalf("decisions=%d asked=%d", len(got), asked)
	}
}

func TestLLMNotAskedWhenAndIsDecided(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `rule "r" { has_keyword(["go"]) && llm("q?") } -> popup(text="x")`)
	asked := 0
	ask := func(string, string, string, string, []string, string, []string, float64, float64) (any, error) {
		asked++
		return true, nil
	}
	if got := run(e, screenEvent("stop"), ask, "popup"); len(got) != 0 || asked != 0 {
		t.Fatalf("decisions=%d asked=%d", len(got), asked)
	}
}

func TestLLMAskedOnlyForQuestionsStillNeeded(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `rule "r" [threshold: 0.8] { llm("first?") && llm("second?") } -> popup(text="x")`)
	var qs []string
	var thr float64
	ask := func(rule, pane, model, q string, opts []string, screen string, hit []string, threshold, margin float64) (any, error) {
		qs = append(qs, q+"@"+pane+"/"+model+"/"+rule)
		thr = threshold
		return false, nil
	}
	if got := run(e, screenEvent("x"), ask, "popup"); len(got) != 0 {
		t.Fatalf("matched")
	}
	if strings.Join(qs, "|") != "first?@%1/m/r" || thr != 0.8 {
		t.Fatalf("asked %v threshold %v: the second question must not be asked once the first is false", qs, thr)
	}
}

func TestLLMChoiceBindsAnswer(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `rule "r" { llm_choice("kind?", ["tool approval", "question"]) == "tool approval" } -> popup(text="x")`)
	answer := "tool approval"
	var gotOpts []string
	var margin float64
	ask := func(_, _, _, _ string, opts []string, _ string, _ []string, th, mg float64) (any, error) {
		gotOpts, margin = opts, mg
		if th != DefaultChoiceThreshold {
			t.Errorf("threshold = %v", th)
		}
		return answer, nil
	}
	got := run(e, screenEvent("x"), ask, "popup")
	if len(got) != 1 || got[0].LLMAnswers[0] != "tool approval" || strings.Join(gotOpts, ",") != "tool approval,question" || margin != ChoiceMargin {
		t.Fatalf("got %+v opts=%v margin=%v", got, gotOpts, margin)
	}
	answer = "question"
	if got := run(e, screenEvent("y"), ask, "popup"); len(got) != 0 {
		t.Fatalf("matched with the other answer")
	}
}

func TestLLMErrorOrWrongTypeOrNoAskerIsNoMatch(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `rule "r" { llm("q?") } -> popup(text="x")`)
	fail := func(string, string, string, string, []string, string, []string, float64, float64) (any, error) {
		return nil, errors.New("busy")
	}
	wrong := func(string, string, string, string, []string, string, []string, float64, float64) (any, error) {
		return "yes", nil
	}
	for name, ask := range map[string]LLM{"error": fail, "wrong type": wrong, "nil": nil} {
		if got := run(e, screenEvent("x"), ask, "popup"); len(got) != 0 {
			t.Errorf("%s: matched", name)
		}
	}
}

func TestProgramScopesRules(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [program: codex] { true } -> popup(text="x")`)
	ev := screenEvent("x")
	if got := run(e, ev, nil, "popup"); len(got) != 0 {
		t.Fatalf("fired for claude")
	}
	ev.Pane.Command = "codex"
	if got := run(e, ev, nil, "popup"); len(got) != 1 {
		t.Fatalf("did not fire for codex")
	}
}

func TestIdleTickRunsOnlyRulesReadingIdleSeconds(t *testing.T) {
	e := newEngine(t, config.Config{}, `
rule "idle" { pane.idle_seconds > 300 } -> popup(text="x")
rule "plain" { true } -> popup(text="y")`)
	ev := screenEvent("x")
	ev.NewLines, ev.IdleTick = "", true
	ev.Pane.IdleSeconds = 301
	if got := run(e, ev, nil, "popup"); names(got) != "idle" {
		t.Fatalf("tick fired %q", names(got))
	}
}

func TestStopsAfter(t *testing.T) {
	r := &Rule{Stop: true}
	for _, res := range []string{"sent", "uncertain", "refused:copy_mode", "popup", "started"} {
		if !r.StopsAfter(res) {
			t.Errorf("%s did not stop", res)
		}
	}
	for _, res := range []string{"would_answer", "stale", "queued"} {
		if r.StopsAfter(res) {
			t.Errorf("%s stopped", res)
		}
	}
	if (&Rule{Stop: false}).StopsAfter("sent") {
		t.Errorf("stop:false stopped")
	}
}

func TestPriorityIsGlobalAcrossFilesTiesInFileOrder(t *testing.T) {
	e := newEngine(t, config.Config{},
		`rule "a1" [priority: 1] { true } -> popup(text="x")
rule "a2" { true } -> popup(text="x")`,
		`rule "b1" [priority: 5] { true } -> popup(text="x")
rule "b2" [priority: 1] { true } -> popup(text="x")`)
	// Every rule gets its own event so that stop (the default) is irrelevant.
	var order []string
	e.Eval(screenEvent("x"), nil, func(d Decision) bool { order = append(order, d.Rule.Name); return false })
	if got := strings.Join(order, ","); got != "b1,a1,b2,a2" {
		t.Fatalf("order = %s", got)
	}
}

func TestStopSkipsLowerRulesAndTheirQuestions(t *testing.T) {
	e := newEngine(t, config.Config{JevModel: "m"}, `
rule "high" [priority: 9] { has_keyword(["go"]) } -> popup(text="x")
rule "low" { llm("q?") } -> popup(text="y")`)
	asked := 0
	ask := func(string, string, string, string, []string, string, []string, float64, float64) (any, error) {
		asked++
		return true, nil
	}
	for _, res := range []string{"sent", "uncertain", "refused:atomic_check"} {
		asked = 0
		ev := screenEvent("go " + res)
		got := run(e, ev, ask, res)
		if names(got) != "high" || asked != 0 {
			t.Errorf("%s: fired %q asked %d", res, names(got), asked)
		}
	}
}

func TestLoadRefusesUnsafeFilesAndKeepsOldSetOnError(t *testing.T) {
	dir := t.TempDir()
	writeRules(t, dir, `rule "ok" { true } -> popup(text="x")`)
	e := New()
	if err := e.Load(dir, config.Config{}); err != nil {
		t.Fatal(err)
	}
	// A compile error elsewhere keeps the old set.
	writeRules(t, dir, `rule "ok" { true } -> popup(text="x")`, `rule "bad" { nosuch } -> popup(text="x")`)
	if err := e.Load(dir, config.Config{}); err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("Load error = %v", err)
	}
	if got := run(e, screenEvent("x"), nil, "popup"); names(got) != "ok" {
		t.Fatalf("old set lost: %q", names(got))
	}
	// A group-writable file is refused.
	if err := os.Remove(filepath.Join(dir, "20.rules")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "10.rules"), 0o660); err != nil {
		t.Fatal(err)
	}
	if err := e.Load(dir, config.Config{}); err == nil || !strings.Contains(err.Error(), "writable") {
		t.Fatalf("Load error = %v", err)
	}
	// A missing directory is an empty set, not an error.
	if err := e.Load(filepath.Join(dir, "nope"), config.Config{}); err != nil {
		t.Fatalf("missing dir: %v", err)
	}
	if got := run(e, screenEvent("x"), nil, "popup"); len(got) != 0 {
		t.Fatalf("rules left after loading an empty set")
	}
}

func TestLoadRecordsRealPathAndRejectsDuplicateNames(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "real.rules")
	if err := os.WriteFile(target, []byte(`rule "r" { true } -> popup(text="x")`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "10.rules")); err != nil {
		t.Fatal(err)
	}
	e := New()
	if err := e.Load(dir, config.Config{}); err != nil {
		t.Fatal(err)
	}
	var file string
	e.Eval(screenEvent("x"), nil, func(d Decision) bool { file = d.Rule.File; return false })
	want, _ := filepath.EvalSymlinks(target)
	if file != want {
		t.Fatalf("File = %q, want %q", file, want)
	}
	writeRules(t, dir, `rule "r" { true } -> popup(text="x")`)
	os.Remove(filepath.Join(dir, "10.rules"))
	writeRules(t, dir, `rule "r" { true } -> popup(text="x")
rule "r" { true } -> popup(text="y")`)
	if err := e.Load(dir, config.Config{}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("Load error = %v", err)
	}
}

// --- episodes, locks, caps ---------------------------------------------------

var approval = []string{"Bash command", "  git status", "", "Do you want to proceed?", "❯ 1. Yes", "  2. No"}

const approveRule = `rule "approve" [program: claude, priority: 2] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")`

func clocked(e *Engine) *time.Time {
	now := testNow
	e.Now = func() time.Time { return now }
	return &now
}

func TestEpisodeFiresOncePerOccurrence(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 1 {
		t.Fatalf("first occurrence: %d decisions", len(got))
	}
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 0 {
		t.Fatalf("redraw fired again")
	}
	// The anchor leaves the screen: the episode closes ...
	if got := run(e, screenEvent("$ ls", "a b c"), nil, "sent"); len(got) != 0 {
		t.Fatalf("fired without the prompt")
	}
	// ... so a new occurrence fires again.
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 1 {
		t.Fatalf("new occurrence did not fire")
	}
}

func TestRefusedEpisodeDoesNotRefire(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	if got := run(e, screenEvent(approval...), nil, "refused:copy_mode"); len(got) != 1 {
		t.Fatal("did not fire")
	}
	if got := run(e, screenEvent(approval...), nil, "refused:copy_mode"); len(got) != 0 {
		t.Fatal("refused episode fired again")
	}
}

func TestSecondSendRuleOnSameAnchorDoesNotFireAfterFirstSends(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule+`
rule "approve2" [program: claude, priority: 1, stop: false] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")`)
	var ds []Decision
	e.Eval(screenEvent(approval...), nil, func(d Decision) bool {
		ds = append(ds, d)
		e.Record(d, "sent", "", approval)
		return false // both rules are evaluated on this event
	})
	// approve's send locks the prompt, so approve2 never fires on it.
	if names(ds) != "approve" {
		t.Fatalf("event 1 fired %q", names(ds))
	}
	// approve2 was never consumed; a redraw must still fire neither.
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 0 {
		t.Fatalf("redraw fired %q", names(got))
	}
}

func TestLockCoversOtherRulesHittingTheSameBlock(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule+`
rule "waiting" [priority: 1, program: claude] { has_keyword(["Bash command"]) } -> popup(text="approval waiting")`)
	var first []Decision
	e.Eval(screenEvent(approval...), nil, func(d Decision) bool {
		first = append(first, d)
		e.Record(d, "refused:not_unique", "", approval)
		return false
	})
	// The refusal took the lock over the whole block, so the rule that hits
	// another row of the same block ("Bash command") does not fire either.
	if names(first) != "approve" {
		t.Fatalf("event 1 fired %q", names(first))
	}
	// On the redraw the approve episode is consumed and the lock still holds
	// the block's rows, so the "approval waiting" rule stays silent.
	if got := run(e, screenEvent(approval...), nil, "popup"); len(got) != 0 {
		t.Fatalf("waiting fired after the refusal: %q", names(got))
	}
}

func TestLockReleasedWhenPromptLeaves(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule+`
rule "waiting" [priority: 1, program: claude] { has_keyword(["Bash command"]) } -> popup(text="w")`)
	e.Eval(screenEvent(approval...), nil, func(d Decision) bool {
		if d.Rule.Name == "approve" {
			e.Record(d, "sent", "", approval)
		}
		return false
	})
	run(e, screenEvent("$ clear"), nil, "popup")
	if got := run(e, screenEvent(approval...), nil, "popup"); names(got) != "approve" {
		t.Fatalf("after the prompt left, fired %q", names(got))
	}
}

func TestPromptRedrawnAtNewWidthAfterUncertainGetsNoSecondSend(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	narrow := []string{"╭────────────────────╮", "│ Do you want to proceed? │", "│ ❯ 1. Yes │", "│   2. No  │"}
	wide := []string{"╭──────────────────────────────╮", "│ Do you want to proceed?            │", "│ ❯ 1. Yes                           │", "│   2. No                            │"}
	if got := run(e, screenEvent(narrow...), nil, "uncertain"); len(got) != 1 {
		t.Fatal("did not fire")
	}
	if got := run(e, screenEvent(wide...), nil, "sent"); len(got) != 0 {
		t.Fatalf("redraw at a new width fired %q", names(got))
	}
}

func TestNoHitMatchFiresOnceUntilConditionWasFalse(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [program: claude] { !has_keyword(["done"]) } -> popup(text="x")`)
	var anchors []string
	e.Eval(screenEvent("working"), nil, func(d Decision) bool {
		anchors = append(anchors, d.AnchorKind+":"+d.Anchor)
		e.Record(d, "popup", "", nil)
		return false
	})
	if strings.Join(anchors, ",") != "cond:cond" {
		t.Fatalf("anchors = %v", anchors)
	}
	if got := run(e, screenEvent("still working"), nil, "popup"); len(got) != 0 {
		t.Fatal("fired again while the condition stayed true")
	}
	if got := run(e, screenEvent("all done"), nil, "popup"); len(got) != 0 {
		t.Fatal("fired while false")
	}
	if got := run(e, screenEvent("next job"), nil, "popup"); len(got) != 1 {
		t.Fatal("did not fire after the condition was false in between")
	}
}

func TestIdleEpisodeClosesOnNextOutput(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { pane.idle_seconds > 300 } -> popup(text="x")`)
	tick := func(idle int) Event {
		ev := screenEvent("x")
		ev.NewLines, ev.IdleTick, ev.Pane.IdleSeconds = "", true, idle
		return ev
	}
	if got := run(e, tick(301), nil, "popup"); len(got) != 1 || got[0].AnchorKind != "idle" {
		t.Fatalf("tick 1: %+v", got)
	}
	if got := run(e, tick(306), nil, "popup"); len(got) != 0 {
		t.Fatal("tick 2 fired again")
	}
	run(e, screenEvent("output"), nil, "popup")
	if got := run(e, tick(301), nil, "popup"); len(got) != 1 {
		t.Fatal("did not fire after new output")
	}
}

func TestScrolledOffHitGivesCondAnchor(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { has_keyword(["gone"]) } -> popup(text="x")`)
	ev := screenEvent("fresh")
	ev.NewLines, ev.RowMap = "gone\nfresh", []int{-1, 0}
	got := run(e, ev, nil, "popup")
	if len(got) != 1 || got[0].AnchorKind != "cond" || got[0].AnchorRow != -1 {
		t.Fatalf("got %+v", got)
	}
}

func TestSuppressedRowsNeverTriggerButLiveRegionDoes(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	rows := append([]string{"old"}, approval...)
	// Whole screen suppressed (empty live region): nothing fires.
	e.Arm("%1", rows, 0, -1)
	if got := run(e, screenEvent(rows...), nil, "sent"); len(got) != 0 {
		t.Fatalf("suppressed row fired")
	}
	// The anchor is in the live region: it is not suppressed.
	e.Arm("%1", rows, 3, 6)
	if got := run(e, screenEvent(rows...), nil, "sent"); len(got) != 1 {
		t.Fatalf("live-region row did not fire")
	}
}

func TestSuppressionEndsWhenRowLeavesTheScreen(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	e.Arm("%1", approval, 0, -1)
	run(e, screenEvent("$ clear"), nil, "sent")
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 1 {
		t.Fatalf("a new occurrence stayed suppressed")
	}
}

func TestWouldResultDoesNotStopOrLock(t *testing.T) {
	e := newEngine(t, config.Config{}, `
rule "dry" [program: claude, priority: 2, dry_run: true] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")
rule "live" [program: claude, priority: 1] { has_keyword(["Bash command"]) } -> answer(label="Yes")`)
	var ds []Decision
	e.Eval(screenEvent(approval...), nil, func(d Decision) bool {
		ds = append(ds, d)
		res := "sent"
		if d.Rule.DryRun {
			res = "would_answer"
		}
		e.Record(d, res, "", approval)
		return d.Rule.StopsAfter(res)
	})
	// The would_ result neither stopped "live" nor locked the block it hits.
	if names(ds) != "dry,live" {
		t.Fatalf("fired %q", names(ds))
	}
}

func TestWouldResultDoesNotConsumeEpisode(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "dry" [program: claude, dry_run: true] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")`)
	for i := 0; i < 2; i++ {
		if got := run(e, screenEvent(approval...), nil, "would_answer"); len(got) != 1 {
			t.Fatalf("redraw %d: fired %d times", i, len(got))
		}
	}
}

func TestCooldownDelaysSameRule(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [cooldown: 60s] { has_keyword(["tick"]) } -> popup(text="x")`)
	now := clocked(e)
	if got := run(e, screenEvent("tick 1"), nil, "popup"); len(got) != 1 {
		t.Fatal("first did not fire")
	}
	*now = now.Add(30 * time.Second)
	if got := run(e, screenEvent("tick 2"), nil, "popup"); len(got) != 0 {
		t.Fatal("fired inside the cooldown")
	}
	*now = now.Add(31 * time.Second)
	if got := run(e, screenEvent("tick 3"), nil, "popup"); len(got) != 1 {
		t.Fatal("did not fire after the cooldown")
	}
}

func TestRateCapPausesRuleAndWarnsOnce(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [stop: false] { has_keyword(["tick"]) } -> popup(text="x")`)
	now := clocked(e)
	for i := 1; i <= 6; i++ {
		*now = now.Add(time.Second)
		if got := run(e, screenEvent("tick "+string(rune('0'+i))), nil, "popup"); len(got) != 1 || got[0].Warning {
			t.Fatalf("action %d: %+v", i, got)
		}
	}
	*now = now.Add(time.Second)
	got := run(e, screenEvent("tick 7"), nil, "popup")
	if len(got) != 1 || !got[0].Warning || !strings.Contains(got[0].Args["text"].(string), "paused for 10 min (rate cap)") ||
		got[0].Args["target"] != "last_used" {
		t.Fatalf("7th: %+v", got)
	}
	*now = now.Add(time.Second)
	if got := run(e, screenEvent("tick 8"), nil, "popup"); len(got) != 0 {
		t.Fatalf("paused rule fired: %+v", got)
	}
	*now = now.Add(10 * time.Minute)
	if got := run(e, screenEvent("tick 9"), nil, "popup"); len(got) != 1 || got[0].Warning {
		t.Fatalf("after the pause: %+v", got)
	}
}

func TestOverallRateCap(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 6; i++ {
		src.WriteString(`rule "r` + string(rune('a'+i)) + `" [stop: false] { has_keyword(["tick` + string(rune('a'+i)) + `"]) } -> popup(text="x")` + "\n")
	}
	e := newEngine(t, config.Config{}, src.String())
	now := clocked(e)
	fired := 0
	for round := 0; round < 6; round++ {
		for i := 0; i < 6; i++ {
			ev := screenEvent("tick" + string(rune('a'+i)) + " " + string(rune('0'+round)))
			ev.Pane.ID = "%" + string(rune('1'+i))
			for _, d := range run(e, ev, nil, "popup") {
				if !d.Warning {
					fired++
				}
			}
		}
		*now = now.Add(time.Second)
	}
	if fired != 30 {
		t.Fatalf("fired %d actions in a minute, want the cap of 30", fired)
	}
}

func TestEchoedTypedTextIsIgnoredForFiveSeconds(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { has_keyword(["secret phrase"]) } -> popup(text="x")`)
	now := clocked(e)
	e.Record(Decision{Pane: Facts{ID: "%1"}, Rule: &Rule{}, Episode: "e0"}, "sent", "my secret phrase", nil)
	if got := run(e, screenEvent("> my secret phrase"), nil, "popup"); len(got) != 0 {
		t.Fatal("echo triggered a rule")
	}
	*now = now.Add(6 * time.Second)
	if got := run(e, screenEvent("> my secret phrase!"), nil, "popup"); len(got) != 1 {
		t.Fatal("echo memory did not expire")
	}
}

func TestForgetFreesPaneState(t *testing.T) {
	e := newEngine(t, config.Config{}, approveRule)
	run(e, screenEvent(approval...), nil, "sent")
	e.Forget("%1")
	if got := run(e, screenEvent(approval...), nil, "sent"); len(got) != 1 {
		t.Fatal("state survived Forget")
	}
}

func TestEpisodeMemoryKeeps256PerPane(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [stop: false] { has_keyword(["row"]) } -> popup(text="x")`)
	now := clocked(e)
	var rows []string
	fire := func(i int) []Decision {
		*now = now.Add(time.Minute) // stay under the rate caps
		if i >= len(rows) {
			rows = append(rows, "row "+strings.Repeat("x", i))
		}
		ev := screenEvent(rows...)
		ev.NewLines, ev.RowMap = rows[i], []int{i}
		return run(e, ev, nil, "popup")
	}
	for i := 0; i < 257; i++ {
		if len(fire(i)) != 1 {
			t.Fatalf("row %d did not fire", i)
		}
	}
	if len(fire(1)) != 0 {
		t.Fatal("a retained episode fired again")
	}
	if len(fire(0)) != 1 {
		t.Fatal("the oldest episode was not dropped")
	}
}

func TestEvaluationErrorLoggedOncePerRuleAndPane(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { 1 / pane.idle_seconds == 1 } -> popup(text="x")`)
	var logs []string
	e.Log = func(s string) { logs = append(logs, s) }
	for i := 0; i < 3; i++ {
		if got := run(e, screenEvent("x"), nil, "popup"); len(got) != 0 {
			t.Fatal("an erroring rule matched")
		}
	}
	if len(logs) != 1 {
		t.Fatalf("logged %d times: %v", len(logs), logs)
	}
}

// --- arguments, gate re-evaluation, real screens -------------------------------

func TestDecisionArgsAreEvaluatedWithDefaults(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "codex-artifacts" [priority: 5, program: codex] {
  matches("(?m)^\\W{0,4}/artifacts \\S+$")
} -> popup(text=extract("(?m)^\\W{0,4}/artifacts (\\S+)$"))`)
	ev := screenEvent("thinking", "• /artifacts docs/plan.md")
	ev.Pane.Command = "codex"
	got := run(e, ev, nil, "queued")
	if len(got) != 1 || got[0].Args["text"] != "docs/plan.md" || got[0].Args["target"] != "source" || got[0].Action != "popup" {
		t.Fatalf("got %+v", got)
	}
	if got[0].AnchorRow != 1 || got[0].Anchor != "• /artifacts docs/plan.md" {
		t.Fatalf("anchor = %d %q", got[0].AnchorRow, got[0].Anchor)
	}
}

func TestGitStatusExampleRule(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "litty-git-status" [priority: 10, program: claude, footer_rows: 2, prompt_rows: 10] {
  pane.project == "/p"
  && has_keyword(["Do you want to proceed?"])
  && extract("(?s)Bash command[\\s│]*\\n[\\s│]*(.*?)[\\s│]*\\n[\\s│]*\\n").trim() == "git status"
} -> answer(label="Yes")`)
	ok := []string{"│ Bash command │", "│   git status │", "│              │", "│ Do you want to proceed? │", "│ ❯ 1. Yes │", "│   2. No │"}
	if got := run(e, screenEvent(ok...), nil, "sent"); len(got) != 1 || got[0].Args["label"] != "Yes" {
		t.Fatalf("git status prompt: %+v", got)
	}
	other := strings.Replace(strings.Join(ok, "\n"), "git status", "git status; rm -rf ~", 1)
	if got := run(e, screenEvent(strings.Split(other, "\n")...), nil, "sent"); len(got) != 0 {
		t.Fatalf("a different command matched")
	}
}

func TestRuleEvalBindsGivenAnswersForTheGate(t *testing.T) {
	r, err := compileOne(`rule "r" { has_keyword(["go"]) && llm("q?") } -> popup(text="x")`, config.Config{JevModel: "m"})
	if err != nil {
		t.Fatal(err)
	}
	ce := CondEnv{Pane: Facts{ID: "%1"}, Input: "go", Rows: []string{"go"}}
	ok, hits, err := r.Eval(ce, map[int]any{0: true})
	if err != nil || !ok || len(hits) != 1 || hits[0].Row != 0 {
		t.Fatalf("Eval = %v %v %v", ok, hits, err)
	}
	if ok, _, _ := r.Eval(ce, map[int]any{0: false}); ok {
		t.Fatal("matched with a false answer")
	}
	if _, _, err := r.Eval(ce, nil); err == nil {
		t.Fatal("no error for a missing answer")
	}
}

func TestRowScrolledOffAfterReadDoesNotComeBackInNewLines(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { has_keyword(["marker"]) } -> popup(text="x")`)
	s := screen.New(20, 3)
	defer s.Close()
	build := func() Event {
		text, rm := s.TakeChanged()
		screenText, sm := s.JoinedText()
		rows := strings.Split(s.Text(), "\n")
		return Event{Pane: Facts{ID: "%1", Command: "claude"}, NewLines: text, RowMap: rm, Screen: screenText, ScreenMap: sm, Rows: rows}
	}
	s.Feed([]byte("marker one\r\nsecond\r\nthird"))
	if got := run(e, build(), nil, "popup"); len(got) != 1 {
		t.Fatalf("first read fired %d times", len(got))
	}
	s.Feed([]byte("\r\nfourth\r\nfifth")) // "marker one" scrolls off the top
	ev := build()
	if strings.Contains(ev.NewLines, "marker") {
		t.Fatalf("new_lines = %q: the scrolled-off row came back", ev.NewLines)
	}
	if got := run(e, ev, nil, "popup"); len(got) != 0 {
		t.Fatal("rule fired on a row that was already read")
	}
}

func TestExtractHitIsTheCaptureGroupRow(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { extract("(?m)^name: (\\w+)$") == "foo" } -> popup(text="x")`)
	got := run(e, screenEvent("header", "name: foo", "tail"), nil, "popup")
	if len(got) != 1 || got[0].AnchorRow != 1 || got[0].Anchor != "name: foo" {
		t.Fatalf("got %+v", got)
	}
}

func TestMinPromptAgeOption(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" [program: claude, min_prompt_age: 2.5] { has_keyword(["x"]) } -> answer(label="Yes")`)
	if got := e.Rules()[0].MinPromptAge; got != 2500*time.Millisecond {
		t.Fatalf("MinPromptAge = %v", got)
	}
	for _, v := range []string{"-1", "31"} {
		if _, err := Parse([]byte(`rule "r" [min_prompt_age: ` + v + `] { has_keyword(["x"]) } -> popup(text="x")`)); err == nil {
			t.Errorf("min_prompt_age %s accepted", v)
		}
	}
}

func TestIdleOnlySendRuleWithCooldownOrHitCompiles(t *testing.T) {
	for _, src := range []string{
		`rule "r" [program: x, cursor_line: "^> $", cooldown: 2m] { pane.idle_seconds > 15 } -> type(text="hello")`,
		`rule "r" [program: x] { pane.idle_seconds > 15 && has_keyword(["stuck"]) } -> keys(keys=["C-c"])`,
		`rule "r" { pane.idle_seconds > 15 } -> popup(text="x")`,
	} {
		if _, err := compileOne(src, config.Config{}); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestIdleEpisodeSurvivesRedrawThatLeavesTheTextUnchanged(t *testing.T) {
	e := newEngine(t, config.Config{}, `rule "r" { pane.idle_seconds > 300 } -> popup(text="x")`)
	tick := func(idle int) Event {
		ev := screenEvent("x", "  y")
		ev.NewLines, ev.IdleTick, ev.Pane.IdleSeconds = "", true, idle
		return ev
	}
	if got := run(e, tick(301), nil, "popup"); len(got) != 1 {
		t.Fatalf("tick 1: %+v", got)
	}
	// A resize repaints the same text (other padding and a border glyph).
	run(e, screenEvent("x", "y"), nil, "popup")
	run(e, screenEvent("x", "\u2502 y"), nil, "popup")
	if got := run(e, tick(310), nil, "popup"); len(got) != 0 {
		t.Fatal("a redraw with unchanged text re-armed the idle rule")
	}
}
