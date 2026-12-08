package daemon

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"litty/internal/config"
	"litty/internal/popup"
	"litty/internal/tmux"
)

// The integration tests run only with LITTY_TMUX_IT=1 and a private tmux
// socket (LITTY_TMUX_SOCKET='-L litty-it-daemon'). Each starts its own tmux
// server and its own `litty daemon` process, and kills both at the end. They
// never touch the person's tmux server or the real litty folders.

type itDaemon struct {
	t    *testing.T
	root string
	bin  string
	cmd  *exec.Cmd
	exit chan error
	sock string
}

func tm(t *testing.T, args ...string) string {
	t.Helper()
	out, err := tmux.Run(args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func itEventually(t *testing.T, what string, within time.Duration, f func() bool) {
	t.Helper()
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// newIT builds the binary, starts a clean private server with one session
// "main" running bash, and writes an /artifacts rule. The daemon is not started.
func newIT(t *testing.T) *itDaemon { return newITServer(t, true) }

// newITServer is newIT; with withSession false the server starts with no
// session (exit-empty off keeps it alive), as it does during config load.
func newITServer(t *testing.T, withSession bool) *itDaemon {
	t.Helper()
	if os.Getenv("LITTY_TMUX_IT") != "1" {
		t.Skip("set LITTY_TMUX_IT=1 to run against a private tmux server")
	}
	if len(tmux.Socket) != 2 || tmux.Socket[0] != "-L" || !strings.Contains(tmux.Socket[1], "litty-it") {
		t.Fatal("LITTY_TMUX_SOCKET must name a private server such as '-L litty-it-daemon'")
	}
	root := os.Getenv("LITTY_TEST_ROOT")
	if root == "" {
		root = t.TempDir()
	}
	root = filepath.Join(root, strings.ReplaceAll(t.Name(), "/", "_"))
	_ = os.RemoveAll(root)
	if err := os.MkdirAll(filepath.Join(root, "config", "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LITTY_TEST_ROOT", root)
	e := &itDaemon{t: t, root: root, bin: filepath.Join(root, "bin", "litty")}
	build := exec.Command("go", "build", "-o", e.bin, "litty/cmd/litty")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	kill := func() {
		_ = exec.Command("tmux", append(append([]string{}, tmux.Socket...), "kill-server")...).Run()
		// Wait for the old server to be gone, so the next one can bind the socket.
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if exec.Command("tmux", append(append([]string{}, tmux.Socket...), "list-sessions")...).Run() != nil {
				return
			}
		}
	}
	kill()
	t.Cleanup(kill)
	t.Cleanup(func() {
		if e.cmd != nil && e.cmd.Process != nil {
			_ = e.cmd.Process.Kill()
		}
	})
	startArgs := []string{"-f", "/dev/null", "new-session", "-d", "-s", "main", "-x", "100", "-y", "30", "bash --norc"}
	if !withSession {
		conf := filepath.Join(root, "empty.conf")
		if err := os.WriteFile(conf, []byte("set -g exit-empty off\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		startArgs = []string{"-f", conf, "start-server"}
	}
	start := exec.Command("tmux", append(append([]string{}, tmux.Socket...), startArgs...)...)
	start.Env = append(os.Environ(), "DISPLAY=:77", "PS1=$ ")
	if out, err := start.CombinedOutput(); err != nil {
		t.Fatalf("new-session: %v\n%s", err, out)
	}
	e.sock = tm(t, "display-message", "-p", "#{socket_path}")
	rule := `rule "art" [program: bash, prompt_rows: 1] { matches("(?m)^\\W{0,4}/artifacts \\S+$") } -> popup(text=extract("(?m)^\\W{0,4}/artifacts (\\S+)$"), target="last_used")` + "\n"
	if err := os.WriteFile(filepath.Join(root, "config", "rules", "it.rules"), []byte(rule), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *itDaemon) litty(args ...string) string {
	out, _ := exec.Command(e.bin, args...).Output()
	return strings.TrimSpace(string(out))
}

// start runs `litty daemon` the way the tmux snippet does, with a different
// DISPLAY in its own environment.
func (e *itDaemon) start() {
	e.t.Helper()
	e.cmd = exec.Command(e.bin, "daemon")
	e.cmd.Env = append(os.Environ(), "DISPLAY=:99")
	e.cmd.Stdout, e.cmd.Stderr = io.Discard, io.Discard
	if err := e.cmd.Start(); err != nil {
		e.t.Fatal(err)
	}
	e.exit = make(chan error, 1)
	go func() { e.exit <- e.cmd.Wait() }()
	itEventually(e.t, "litty status prints litty:on", 10*time.Second, func() bool { return e.litty("status") == "litty:on" })
}

func (e *itDaemon) reqDir() string { return filepath.Join(config.ServerRunDir(e.sock), "req") }

func TestIntegrationSeedsPaneQueuesPopupKeepsEnvAndUsesLittyTmuxArgv0(t *testing.T) {
	e := newIT(t)
	before := tm(t, "show-environment", "-t", "main", "DISPLAY")
	e.start()
	// The pane arms after ArmQuiet of quiet rows; the line printed before that
	// would be treated as history.
	time.Sleep(ArmQuiet + 1500*time.Millisecond)
	pane := tm(t, "list-panes", "-t", "main", "-F", "#{pane_id}")
	tm(t, "send-keys", "-t", pane, "echo /artifacts x", "Enter")
	var req popup.Request
	itEventually(t, "a popup request for /artifacts x", 8*time.Second, func() bool {
		files, _ := filepath.Glob(filepath.Join(e.reqDir(), "*.json"))
		for _, f := range files {
			id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(f), ".json"), 10, 64)
			if err != nil {
				continue
			}
			if r, err := popup.Load(filepath.Dir(filepath.Dir(f)), id); err == nil && r.Kind == "popup" {
				req = r
				return true
			}
		}
		return false
	})
	if req.Payload.Text != "x" || req.SourcePane != pane || req.Target != "last_used" {
		t.Errorf("popup request = %+v", req)
	}
	if after := tm(t, "show-environment", "-t", "main", "DISPLAY"); after != before {
		t.Errorf("session DISPLAY changed from %q to %q when the daemon attached", before, after)
	}
	// Every tmux child of the daemon runs as litty-tmux.
	out, err := exec.Command("ps", "-o", "command=", "--ppid", strconv.Itoa(e.cmd.Process.Pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatal("the daemon has no tmux child")
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "litty-tmux") {
			t.Errorf("child command line %q does not start with litty-tmux", l)
		}
	}
	if got := tm(t, "show-options", "-t", "main", "-qv", "@litty_cc"); got != "1" {
		t.Errorf("@litty_cc on main = %q while attached, want 1", got)
	}
}

func TestIntegrationKillNineMakesStatusOff(t *testing.T) {
	e := newIT(t)
	e.start()
	if err := e.cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	<-e.exit
	itEventually(t, "litty status prints litty:off", 5*time.Second, func() bool { return e.litty("status") == "litty:off" })
}

func TestIntegrationKillServerEndsTheDaemon(t *testing.T) {
	e := newIT(t)
	e.start()
	tm(t, "kill-server")
	select {
	case err := <-e.exit:
		if err != nil {
			t.Errorf("daemon exited with %v, want 0", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon did not exit after kill-server")
	}
}

func TestIntegrationSigtermClearsMarksAndExits(t *testing.T) {
	e := newIT(t)
	e.start()
	itEventually(t, "@litty_cc set on main", 5*time.Second, func() bool {
		return tm(t, "show-options", "-t", "main", "-qv", "@litty_cc") == "1"
	})
	_ = e.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-e.exit:
		if err != nil {
			t.Errorf("daemon exited with %v, want 0", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon did not exit on SIGTERM")
	}
	if got := tm(t, "show-options", "-t", "main", "-qv", "@litty_cc"); got != "" {
		t.Errorf("@litty_cc = %q after shutdown, want unset", got)
	}
	if e.litty("status") != "litty:off" {
		t.Error("status is not litty:off after shutdown")
	}
}

// A client moved to a _litty window returns to its previous session when the
// window's program exits, and is not detached, although the daemon has a
// control client attached to _litty.
func TestIntegrationClientLeavesLittyWindowToItsPreviousSession(t *testing.T) {
	e := newIT(t)
	e.start()
	script := exec.Command("script", "-qfc", "tmux "+strings.Join(tmux.Socket, " ")+" attach -t main", "/dev/null")
	keys, err := script.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	script.Stdout = io.Discard
	if err := script.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = keys.Close(); _ = script.Process.Kill(); _ = script.Wait() })
	var client string
	itEventually(t, "a real client", 8*time.Second, func() bool {
		cs, _ := tmux.Clients()
		if len(cs) == 1 {
			client = cs[0].Name
		}
		return client != ""
	})
	tm(t, "new-session", "-d", "-s", littySession, "-n", "litty-1", "sleep 4")
	tm(t, "set-option", "-t", "="+littySession+":", "detach-on-destroy", "previous")
	itEventually(t, "the daemon attached to _litty", 5*time.Second, func() bool {
		out := tm(t, "list-clients", "-F", "#{client_control_mode} #{session_name}")
		return strings.Contains(out, "1 "+littySession)
	})
	tm(t, "switch-client", "-c", client, "-t", "="+littySession+":litty-1")
	itEventually(t, "the client shows _litty", 3*time.Second, func() bool {
		cs, _ := tmux.Clients()
		return len(cs) == 0 // Clients hides clients attached to _litty
	})
	itEventually(t, "the client is back on main and still attached", 12*time.Second, func() bool {
		cs, _ := tmux.Clients()
		return len(cs) == 1 && cs[0].Session == "main"
	})
}

// reload, pause and resume work against the real daemon.
func TestIntegrationReloadPauseResumeAgainstTheRealDaemon(t *testing.T) {
	e := newIT(t)
	e.start()
	if got := e.litty("reload"); got != "ok" {
		t.Errorf("litty reload = %q, want ok", got)
	}
	if got := e.litty("status"); got != "litty:on" {
		t.Errorf("status = %q, want litty:on", got)
	}
	e.litty("pause")
	if got := e.litty("status"); got != "litty:paused" {
		t.Errorf("status after pause = %q", got)
	}
	e.litty("resume")
	if got := e.litty("status"); got != "litty:on" {
		t.Errorf("status after resume = %q", got)
	}
	// A bad rule file is reported, and the daemon keeps running.
	bad := filepath.Join(e.root, "config", "rules", "bad.rules")
	if err := os.WriteFile(bad, []byte("rule \"x\" [program: bash] { true } -> keys(keys=[\"Enter\"])\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := e.litty("reload"); got == "ok" || !strings.Contains(got, "Enter") {
		t.Errorf("litty reload with a bad rule = %q, want the error", got)
	}
	if got := e.litty("status"); got != "litty:on" {
		t.Errorf("status after a failed reload = %q", got)
	}
}

// A `run` rule starts a program in the hidden _litty session through
// `litty run-exec`, records its exit code, and the start is audited.
func TestIntegrationRunRuleStartsABackgroundProgram(t *testing.T) {
	e := newIT(t)
	marker := filepath.Join(e.root, "ran.txt")
	rule := `rule "go" [program: bash, prompt_rows: 1] { matches("(?m)^START-RUN \\S+$") } -> run(argv=["sh", "-c", "echo ran > ` + marker + `; exit 4"], show="background")` + "\n"
	if err := os.WriteFile(filepath.Join(e.root, "config", "rules", "run.rules"), []byte(rule), 0o600); err != nil {
		t.Fatal(err)
	}
	e.start()
	time.Sleep(ArmQuiet + 1500*time.Millisecond)
	pane := tm(t, "list-panes", "-t", "main", "-F", "#{pane_id}")
	tm(t, "send-keys", "-t", pane, "echo START-RUN x", "Enter")
	runs := filepath.Join(config.ServerRunDir(e.sock), "runs")
	itEventually(t, "the program ran and its exit code is recorded", 10*time.Second, func() bool {
		b, _ := os.ReadFile(marker)
		files, _ := filepath.Glob(filepath.Join(runs, "*.json"))
		if strings.TrimSpace(string(b)) != "ran" || len(files) != 1 {
			return false
		}
		rb, _ := os.ReadFile(files[0])
		return strings.Contains(string(rb), `"state":"exited"`) && strings.Contains(string(rb), `"exit":4`)
	})
	if got := tm(t, "list-windows", "-t", "="+littySession, "-F", "#{window_name}"); !strings.HasPrefix(got, "litty-") {
		t.Errorf("_litty windows = %q", got)
	}
	audit, _ := os.ReadFile(filepath.Join(config.StateDir(), "audit.jsonl"))
	if !strings.Contains(string(audit), `"rule":"go"`) || !strings.Contains(string(audit), `"action":"run","result":"started"`) {
		t.Errorf("audit = %s", audit)
	}
	// Enter in the finished window deletes the run file; the daemon stays up.
	tm(t, "send-keys", "-t", "="+littySession+":", "Enter")
	itEventually(t, "the run file is deleted", 5*time.Second, func() bool {
		files, _ := filepath.Glob(filepath.Join(runs, "*.json"))
		return len(files) == 0
	})
	if e.litty("status") != "litty:on" {
		t.Error("the daemon is not on after the run")
	}
}

// A daemon started on a server that has no session yet stays up and attaches
// the first session created afterwards.
func TestIntegrationDaemonStartedBeforeAnySessionAttachesTheFirstOne(t *testing.T) {
	e := newITServer(t, false)
	e.start()
	select {
	case err := <-e.exit:
		t.Fatalf("the daemon exited with %v on a server without sessions", err)
	case <-time.After(500 * time.Millisecond):
	}
	tm(t, "new-session", "-d", "-s", "first", "-x", "100", "-y", "30", "bash --norc")
	itEventually(t, "@litty_cc on the first session", 8*time.Second, func() bool {
		out, _ := tmux.Run("show-options", "-t", "first", "-qv", "@litty_cc")
		return strings.TrimSpace(out) == "1"
	})
}
