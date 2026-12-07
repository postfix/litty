package fixture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litty/internal/config"
	"litty/internal/rules"
)

const testRules = `rule "approve" [program: claude, prompt_rows: 3] { has_keyword(["Do you want to proceed?"]) } -> answer(label="Yes")
rule "dry" [program: dry, dry_run: true, prompt_rows: 3] { has_keyword(["Dry question?"]) } -> answer(label="Yes")
rule "pop" [program: pop] { has_keyword(["tell me"]) } -> popup(text="hello")
rule "runner-lit" [program: runner] { has_keyword(["run lit"]) } -> run(argv=["echo", "-n"])
rule "runner-dyn" [program: runner] { has_keyword(["run dyn"]) } -> run(argv=["echo", extract("go (\\S+)")])
rule "llmq" [program: llm, model: "m", prompt_rows: 3] { has_keyword(["Ask?"]) && llm("is it safe?") } -> answer(label="Yes")
rule "choose" [program: llm, model: "m", prompt_rows: 3] { has_keyword(["Pick?"]) && llm_choice("kind?", ["a", "b"]) == "a" } -> answer(label="Yes")
`

const prompt = "Do you want to proceed?\n❯ 1. Yes\n  2. No\n"

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func engine(t *testing.T) *rules.Engine {
	dir := t.TempDir()
	write(t, dir, "t.rules", testRules)
	eng := rules.New()
	if err := eng.Load(dir, config.Config{}); err != nil {
		t.Fatal(err)
	}
	return eng
}

const base = `"command": "claude", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2`

func run(t *testing.T, eng *rules.Engine, txt, json string) Line {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "case.txt", txt)
	write(t, dir, "case.json", "{"+json+"}")
	fx, err := Load(dir)
	if err != nil || len(fx) != 1 {
		t.Fatalf("load: %v %v", fx, err)
	}
	return Run(eng, fx[0])
}

func TestRunOutcomes(t *testing.T) {
	eng := engine(t)
	for _, c := range []struct{ name, txt, json, line string }{
		{"a passing send is sent", prompt, base, "case approve answer sent"},
		{"no rule matched", "nothing here\n", base, "case - - -"},
		{"a refusal names the reason", prompt, base + `, "in_mode": true`, "case approve answer refused:copy_mode"},
		{"paused and no_utf8 reach the gate", prompt, base + `, "paused": true`, "case approve answer refused:paused"},
		{"no_utf8", prompt, base + `, "no_utf8": true`, "case approve answer refused:no_utf8"},
		{"a dry_run rule gives would_<action>", "Dry question?\n1. Yes\n2. No\n", `"command": "dry", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2`, "case dry answer would_answer"},
		{"popup is queued", "tell me\n", `"command": "pop", "cwd": "/w", "project": "/w"`, "case pop popup queued"},
		{"run with literal argv starts", "run lit\n", `"command": "runner", "cwd": "/w", "project": "/w"`, "case runner-lit run started"},
		{"run with a dash argument from the screen is refused", "run dyn go -rf\n", `"command": "runner", "cwd": "/w", "project": "/w"`, "case runner-dyn run refused:dash_arg"},
		{"run with a plus argument from the screen is refused", "run dyn go +!cmd\n", `"command": "runner", "cwd": "/w", "project": "/w"`, "case runner-dyn run refused:option_arg"},
		{"llm answer from the fixture", "Ask?\n1. Yes\n2. No\n", `"command": "llm", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2, "llm": {"is it safe?": true}`, "case llmq answer sent"},
		{"llm false is no match", "Ask?\n1. Yes\n2. No\n", `"command": "llm", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2, "llm": {"is it safe?": false}`, "case - - -"},
		{"llm_choice answer is a string", "Pick?\n1. Yes\n2. No\n", `"command": "llm", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2, "llm": {"kind?": "a"}`, "case choose answer sent"},
		{"an unanswered question abstains", "Ask?\n1. Yes\n2. No\n", `"command": "llm", "cwd": "/w/p", "project": "/w/p", "cursor_row": 2`, "case - - -"},
		{"project comes from the fixture, not the filesystem", prompt, `"command": "claude", "cwd": "/w/p/sub", "project": "/w/p", "cursor_row": 2, "capture": {"project": "/w/other"}`, "case approve answer refused:project_changed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := run(t, eng, c.txt, c.json).String(); got != c.line {
				t.Fatalf("got %q, want %q", got, c.line)
			}
		})
	}
}

func TestCaptureScreenIsWhatTheGateSees(t *testing.T) {
	eng := engine(t)
	dir := t.TempDir()
	write(t, dir, "case.txt", prompt)
	write(t, dir, "other.txt", "Do you want to proceed?\n1. Yes\n2. No\nlive input box\n")
	write(t, dir, "case.json", `{`+base+`, "capture": {"screen_file": "other.txt", "cursor_row": 2}}`)
	fx, _ := Load(dir)
	var names []string
	for _, f := range fx {
		names = append(names, f.Name)
	}
	if got := Run(eng, fx[0]).String(); got != "case approve answer refused:not_last" {
		t.Fatalf("got %q (fixtures %v)", got, names)
	}
}

func TestExpectComparison(t *testing.T) {
	eng := engine(t)
	l := run(t, eng, prompt, base+`, "expect": {"rule": "approve", "action": "answer", "result": "sent"}`)
	if !l.OK() {
		t.Fatalf("%+v", l)
	}
	l = run(t, eng, prompt, base+`, "expect": {"rule": "approve", "action": "answer", "result": "refused:x"}`)
	if l.OK() {
		t.Fatal("a different result must not be OK")
	}
	if l = run(t, eng, prompt, base); l.OK() {
		t.Fatal("a fixture without expect must not be OK")
	}
	if l = run(t, eng, "nothing\n", base+`, "expect": {"rule": "-", "action": "-", "result": "-"}`); !l.OK() {
		t.Fatalf("no outcome expected: %+v", l)
	}
}

func TestLoadFindsFixturesRecursivelyAndToleratesNone(t *testing.T) {
	dir := t.TempDir()
	if fx, err := Load(filepath.Join(dir, "missing")); err != nil || len(fx) != 0 {
		t.Fatalf("missing dir: %v %v", fx, err)
	}
	write(t, dir, "claude/1.0/b.txt", "x\n")
	write(t, dir, "claude/1.0/b.json", "{}")
	write(t, dir, "a.txt", "x\n")
	write(t, dir, "a.json", "{}")
	fx, err := Load(dir)
	if err != nil || len(fx) != 2 || fx[0].Name != "a" || fx[1].Name != filepath.Join("claude", "1.0", "b") {
		t.Fatalf("%v %v", fx, err)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.txt", "x\n")
	write(t, dir, "a.json", `{"cursor_rw": 1}`)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "cursor_rw") {
		t.Fatalf("err %v", err)
	}
}
