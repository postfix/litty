package popup

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litty/internal/config"
	"litty/internal/tmux"
)

// rig is a private tmux server with one client attached on a pty.
type rig struct {
	t     *testing.T
	keys  io.WriteCloser
	q     *Queue
	bin   string
	sock  string
	scrip *exec.Cmd
}

func tm(t *testing.T, args ...string) string {
	t.Helper()
	out, err := tmux.Run(args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

// newRig needs LITTY_TMUX_IT=1, LITTY_TMUX_SOCKET='-L <name>' and
// LITTY_TEST_ROOT=<scratch folder>; it never touches another tmux server.
func newRig(t *testing.T) *rig {
	t.Helper()
	if os.Getenv("LITTY_TMUX_IT") != "1" || len(tmux.Socket) != 2 || tmux.Socket[0] != "-L" {
		t.Skip("set LITTY_TMUX_IT=1 and LITTY_TMUX_SOCKET='-L litty-it-popup'")
	}
	root := os.Getenv("LITTY_TEST_ROOT")
	if root == "" {
		t.Skip("set LITTY_TEST_ROOT to a scratch folder")
	}
	r := &rig{t: t}
	r.bin = filepath.Join(root, "bin-"+t.Name(), "litty")
	_ = os.MkdirAll(filepath.Dir(r.bin), 0o700)
	build := exec.Command("go", "build", "-o", r.bin, "litty/cmd/litty")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	// A clean server: popup bodies inherit LITTY_TEST_ROOT from it.
	_ = exec.Command("tmux", append(append([]string{}, tmux.Socket...), "kill-server")...).Run()
	tm(t, "-f", "/dev/null", "new-session", "-d", "-s", "main", "-x", "100", "-y", "30")
	t.Cleanup(func() {
		_ = exec.Command("tmux", append(append([]string{}, tmux.Socket...), "kill-server")...).Run()
	})
	r.sock = tm(t, "display-message", "-p", "#{socket_path}")
	r.q = New(config.ServerRunDir(r.sock), r.bin)

	r.scrip = exec.Command("script", "-qfc", "tmux "+strings.Join(tmux.Socket, " ")+" attach -t main", "/dev/null")
	in, err := r.scrip.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	r.keys = in
	r.scrip.Stdout = io.Discard
	if err := r.scrip.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.keys.Close(); _ = r.scrip.Process.Kill(); _ = r.scrip.Wait() })
	r.eventually("a client attaches", func() bool { cs, _ := tmux.Clients(); return len(cs) == 1 })
	return r
}

func (r *rig) eventually(what string, f func() bool) {
	r.t.Helper()
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	r.t.Fatalf("timed out waiting for: %s", what)
}

func (r *rig) hasFile(name string) bool {
	_, err := os.Stat(filepath.Join(r.q.Dir, "req", name))
	return err == nil
}

func (r *rig) anyStarted() bool {
	m, _ := filepath.Glob(filepath.Join(r.q.Dir, "req", "*.started"))
	return len(m) > 0
}

func TestIntegrationPopupOpensRunsAndFinishes(t *testing.T) {
	r := newRig(t)
	if err := r.q.Add(Request{Kind: "popup", Target: "last_used", Payload: Payload{Text: "hello"}}); err != nil {
		t.Fatal(err)
	}
	r.eventually("the body creates .started", r.anyStarted)
	time.Sleep(700 * time.Millisecond) // past the key-ignore time
	_, _ = r.keys.Write([]byte("q"))   // any key closes a plain popup
	r.eventually("the request is finished and its files deleted", func() bool {
		m, _ := filepath.Glob(filepath.Join(r.q.Dir, "req", "*"))
		return len(m) == 0 && r.q.Pending() == 0
	})
	r.q.Wait()
}

// A client that already shows a popup: display-popup returns 0 at once and
// runs nothing; only the missing marker reveals it.
func TestIntegrationRequestWaitsOutAnotherPopup(t *testing.T) {
	r := newRig(t)
	cs, _ := tmux.Clients()
	foreign := exec.Command("tmux", append(append([]string{"-u"}, tmux.Socket...), "display-popup", "-c", cs[0].Name, "-E", "sleep 2")...)
	if err := foreign.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond) // let it open
	_ = r.q.Add(Request{Kind: "popup", Target: "last_used", Payload: Payload{Text: "later"}})
	time.Sleep(300 * time.Millisecond)
	if r.anyStarted() || r.q.Pending() != 1 {
		t.Fatalf("request not held back: started=%v pending=%d", r.anyStarted(), r.q.Pending())
	}
	_ = foreign.Wait()
	r.q.Deliver()
	r.eventually("the request is shown after the foreign popup closed", r.anyStarted)
	time.Sleep(700 * time.Millisecond)
	_, _ = r.keys.Write([]byte("q"))
	r.eventually("finished", func() bool { return r.q.Pending() == 0 && !r.anyStarted() })
	r.q.Wait()
}

func TestIntegrationWarnIgnoresEarlyKeyThenSwitchesToSourcePane(t *testing.T) {
	r := newRig(t)
	pane := tm(t, "new-session", "-d", "-s", "other", "-P", "-F", "#{pane_id}")
	if sess := tm(t, "display-message", "-p", "-t", "main", "#{session_name}"); sess != "main" {
		t.Fatal(sess)
	}
	win := tm(t, "display-message", "-p", "-t", pane, "#{window_id}")
	_ = r.q.Add(Request{Kind: "warn", Target: "last_used", SourcePane: pane, SourceWindow: win, Payload: Payload{Text: "litty: x refused answer in " + pane + ": no_match"}})
	r.eventually("warn body started", r.anyStarted)
	time.Sleep(100 * time.Millisecond)
	_, _ = r.keys.Write([]byte("q")) // inside the 500 ms window: ignored
	time.Sleep(200 * time.Millisecond)
	if !r.anyStarted() {
		t.Fatal("warning closed on an early key")
	}
	time.Sleep(600 * time.Millisecond)
	_, _ = r.keys.Write([]byte("q"))
	r.eventually("the client switched to the source pane's session", func() bool {
		cs, _ := tmux.Clients()
		return len(cs) == 1 && cs[0].Session == "other" && cs[0].Pane == pane
	})
	r.q.Wait()
}
