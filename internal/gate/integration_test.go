package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litty/internal/rules"
	"litty/internal/tmux"
)

// The integration test runs only with LITTY_TMUX_IT=1 and a private tmux
// socket (LITTY_TMUX_SOCKET='-L litty-it-gate'): it starts and kills its own
// server and never touches the person's.

const itPrompt = `#!/bin/bash
echo "Proceed with the thing?"
echo "1. Yes"
echo "2. No"
read -r line
echo "GOT:$line" >> "$OUT"
printf '\033c'
sleep 30
`

// itKeyPrompt commits on one key press, as the agents' menus do.
const itKeyPrompt = `#!/bin/bash
echo "Proceed with the thing?"
echo "1. Yes"
echo "2. No"
read -r -n1 line
echo "GOT:$line" >> "$OUT"
printf '\033c'
sleep 30
`

const itTypeScript = `#!/bin/bash
echo "Type something please"
read -r -p '$ ' line
echo "GOT:$line" >> "$OUT"
printf '$ '
sleep 30
`

const (
	itAnswerRule  = `rule "it" [program: bash, prompt_rows: 2] { has_keyword(["Proceed with the thing?"]) } -> answer(label="Yes")`
	itConfirmRule = `rule "it" [program: bash, prompt_rows: 2] { has_keyword(["Proceed with the thing?"]) } -> answer(label="Yes", confirm=true)`
	itBadTypeRule = `rule "it" [program: bash, cursor_line: "^\\$ ?$"] { has_keyword(["Proceed with the thing?"]) } -> type(text="hello there")`
	itTypeRule    = `rule "it" [program: bash, cursor_line: "^\\$ ?$"] { has_keyword(["Type something please"]) } -> type(text="hello there")`
)

type itEnv struct {
	t      *testing.T
	work   string
	active string
}

func newItEnv(t *testing.T) *itEnv {
	t.Helper()
	if os.Getenv("LITTY_TMUX_IT") == "" {
		t.Skip("set LITTY_TMUX_IT=1 to run against a private tmux server")
	}
	if !strings.Contains(os.Getenv("LITTY_TMUX_SOCKET"), "litty-it") {
		t.Fatal("LITTY_TMUX_SOCKET must name a private server such as '-L litty-it-gate'")
	}
	if os.Getenv("LITTY_TEST_ROOT") == "" {
		t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	}
	e := &itEnv{t: t, work: filepath.Join(t.TempDir(), "work")}
	if err := os.MkdirAll(filepath.Join(e.work, ".git"), 0o755); err != nil { // makes the folder a project root
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.work, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = tmux.Run("kill-server")
	t.Cleanup(func() { _, _ = tmux.Run("kill-server") })
	activeOut := filepath.Join(e.work, "active.out")
	if _, err := tmux.Run("new-session", "-d", "-s", "it", "-x", "80", "-y", "24", "-c", e.work, "cat > "+activeOut); err != nil {
		t.Fatal(err)
	}
	out, err := tmux.Run("display-message", "-p", "-t", "it:", "#{pane_id}")
	if err != nil {
		t.Fatal(err)
	}
	e.active = strings.TrimSpace(out)
	return e
}

// target starts script in a second, inactive pane and returns its ID and the
// file the script appends what it read to.
func (e *itEnv) target(script string) (pane, outFile string) {
	e.t.Helper()
	outFile = filepath.Join(e.work, strings.ReplaceAll(e.t.Name(), "/", "_")+".out")
	sp := filepath.Join(e.work, "target.sh")
	if err := os.WriteFile(sp, []byte(script), 0o755); err != nil {
		e.t.Fatal(err)
	}
	out, err := tmux.Run("split-window", "-d", "-P", "-F", "#{pane_id}", "-t", "it:", "-c", e.work, "-e", "OUT="+outFile, "bash "+sp)
	if err != nil {
		e.t.Fatal(err)
	}
	pane = strings.TrimSpace(out)
	if a, _ := tmux.Run("display-message", "-p", "-t", pane, "#{pane_active}"); strings.TrimSpace(a) != "0" {
		e.t.Fatalf("target pane %s is active", pane)
	}
	return pane, outFile
}

// waitScreen polls until the pane's capture contains want.
func (e *itEnv) waitScreen(pane, want string) tmux.Snapshot {
	e.t.Helper()
	for range 100 {
		if s, err := tmux.Capture(pane); err == nil && strings.Contains(strings.Join(s.Rows, "\n"), want) {
			return s
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("pane %s never showed %q", pane, want)
	return tmux.Snapshot{}
}

// decision runs the real engine over the pane's current screen.
func (e *itEnv) decision(eng *rules.Engine, pane string, snap tmux.Snapshot) rules.Decision {
	e.t.Helper()
	f, err := tmux.PaneFacts(pane)
	if err != nil {
		e.t.Fatal(err)
	}
	text := strings.Join(snap.Rows, "\n")
	ev := rules.Event{
		Pane: rules.Facts{ID: pane, Session: f.SessionID, Window: f.WindowID,
			Command: tmux.Command(f.PID, f.Command), CWD: f.Path, Project: tmux.Project(f.Path)},
		NewLines: text, Screen: text, Rows: snap.Rows, CursorRow: snap.CursorY,
	}
	var got []rules.Decision
	eng.Eval(ev, nil, func(d rules.Decision) bool { got = append(got, d); return true })
	if len(got) != 1 {
		e.t.Fatalf("%d decisions over\n%s", len(got), text)
	}
	return got[0]
}

func itEngine(t *testing.T, src string) *rules.Engine {
	eng, _ := engineWith(t, src) // the rules file lives in a different folder than the pane's project
	return eng
}

func (e *itEnv) outLines(file string) []string {
	b, _ := os.ReadFile(file)
	return strings.Fields(strings.ReplaceAll(string(b), " ", "_"))
}

func (e *itEnv) waitOut(file string, n int) []string {
	e.t.Helper()
	for range 100 {
		if l := e.outLines(file); len(l) >= n {
			return l
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("%s never reached %d lines: %v", file, n, e.outLines(file))
	return nil
}

func TestIntegrationSendAnswerReachesOnlyTheTarget(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itAnswerRule)
	pane, out := e.target(itKeyPrompt)
	d := e.decision(eng, pane, e.waitScreen(pane, "2. No"))
	if r := New(eng, nil).Send(d); r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	// Exactly one key arrived at the target, and nothing at the active pane.
	if got := e.waitOut(out, 1); len(got) != 1 || got[0] != "GOT:1" {
		t.Fatalf("script read %v", got)
	}
	time.Sleep(200 * time.Millisecond)
	if got := e.outLines(out); len(got) != 1 {
		t.Fatalf("script read %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(e.work, "active.out")); len(b) != 0 {
		t.Fatalf("the active pane received %q", b)
	}
}

func TestIntegrationConfirmDeliversDigitAndNewline(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itConfirmRule)
	pane, out := e.target(itPrompt)
	d := e.decision(eng, pane, e.waitScreen(pane, "2. No"))
	if r := New(eng, nil).Send(d); r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	if got := e.waitOut(out, 1); len(got) != 1 || got[0] != "GOT:1" {
		t.Fatalf("script read %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(e.work, "active.out")); len(b) != 0 {
		t.Fatalf("the active pane received %q", b)
	}
}

func TestIntegrationRefusedAfterThePromptIsGone(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itAnswerRule)
	pane, out := e.target(itPrompt)
	snap := e.waitScreen(pane, "2. No")
	d := e.decision(eng, pane, snap)
	if _, err := tmux.Run("send-keys", "-t", pane, "Enter"); err != nil { // the script reads, then clears
		t.Fatal(err)
	}
	e.waitOut(out, 1)
	for range 100 {
		if s, _ := tmux.Capture(pane); !strings.Contains(strings.Join(s.Rows, "\n"), "Proceed") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if r := New(eng, nil).Send(d); !strings.HasPrefix(r.Status, "refused:") {
		t.Fatalf("status %q", r.Status)
	}
}

func TestIntegrationAtomicConditionRefusesAStaleCapture(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itAnswerRule)
	pane, out := e.target(itPrompt)
	snap := e.waitScreen(pane, "2. No")
	d := e.decision(eng, pane, snap)
	if _, err := tmux.Run("send-keys", "-t", pane, "Enter"); err != nil {
		t.Fatal(err)
	}
	e.waitOut(out, 1)
	for range 100 {
		if s, _ := tmux.Capture(pane); !strings.Contains(strings.Join(s.Rows, "\n"), "Proceed") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	g := New(eng, nil)
	g.Capture = func(string) (tmux.Snapshot, error) { return snap, nil } // the screen as it was
	if r := g.Send(d); r.Status != "refused:atomic_check" {
		t.Fatalf("status %q", r.Status)
	}
	if v, _ := tmux.Run("show-options", "-pqv", "-t", pane, "@litty_refused"); strings.TrimSpace(v) != "" {
		t.Fatalf("@litty_refused left set: %q", v)
	}
}

func TestIntegrationRefusedWithSynchronizePanes(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itAnswerRule)
	pane, _ := e.target(itPrompt)
	d := e.decision(eng, pane, e.waitScreen(pane, "2. No"))
	if _, err := tmux.Run("set-option", "-w", "-t", "it:", "synchronize-panes", "on"); err != nil {
		t.Fatal(err)
	}
	if r := New(eng, nil).Send(d); r.Status != "refused:synchronized" {
		t.Fatalf("status %q", r.Status)
	}
	// And the atomic check catches it when the capture predates the option.
	if _, err := tmux.Run("set-option", "-w", "-t", "it:", "synchronize-panes", "off"); err != nil {
		t.Fatal(err)
	}
	stale, _ := tmux.Capture(pane)
	if _, err := tmux.Run("set-option", "-w", "-t", "it:", "synchronize-panes", "on"); err != nil {
		t.Fatal(err)
	}
	g := New(eng, nil)
	g.Capture = func(string) (tmux.Snapshot, error) { return stale, nil }
	if r := g.Send(d); r.Status != "refused:atomic_check" {
		t.Fatalf("status %q", r.Status)
	}
	if b, _ := os.ReadFile(filepath.Join(e.work, "active.out")); len(b) != 0 {
		t.Fatalf("the active pane received %q", b)
	}
}

func buffers(t *testing.T) string {
	out, err := tmux.Run("list-buffers", "-F", "#{buffer_name}")
	if err != nil {
		return ""
	}
	return out
}

func TestIntegrationRefusedTypeLeavesNoBuffer(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itBadTypeRule)
	pane, _ := e.target(itPrompt)
	d := e.decision(eng, pane, e.waitScreen(pane, "2. No"))
	if r := New(eng, nil).Send(d); r.Status != "refused:input_not_empty" && r.Status != "refused:menu_open" {
		t.Fatalf("status %q", r.Status)
	}
	if b := buffers(t); strings.Contains(b, "litty-send-") {
		t.Fatalf("buffer left behind: %q", b)
	}
}

func TestIntegrationTypePastesTextAndEnter(t *testing.T) {
	e := newItEnv(t)
	eng := itEngine(t, itTypeRule)
	pane, out := e.target(itTypeScript)
	d := e.decision(eng, pane, e.waitScreen(pane, "something please"))
	if r := New(eng, nil).Send(d); r.Status != "sent" || r.Typed != "hello there" {
		t.Fatalf("%+v", r)
	}
	if got := e.waitOut(out, 1); len(got) != 1 || got[0] != "GOT:hello_there" {
		t.Fatalf("script read %v", got)
	}
	if b := buffers(t); strings.Contains(b, "litty-send-") {
		t.Fatalf("buffer left behind: %q", b)
	}
}
