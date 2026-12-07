package run

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litty/internal/config"
	"litty/internal/popup"
	"litty/internal/tmux"
)

// The integration tests need LITTY_TMUX_IT=1, LITTY_TMUX_SOCKET='-L litty-it-run'
// and LITTY_TEST_ROOT=<scratch folder>. They run a private tmux server and
// never touch another one.

type itRig struct {
	t    *testing.T
	s    *Starter
	q    *popup.Queue
	keys io.WriteCloser // the attached client's terminal; nil until attach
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

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func newIT(t *testing.T) *itRig {
	t.Helper()
	if os.Getenv("LITTY_TMUX_IT") != "1" || len(tmux.Socket) != 2 || tmux.Socket[0] != "-L" || !strings.Contains(tmux.Socket[1], "litty-it") {
		t.Skip("set LITTY_TMUX_IT=1 and LITTY_TMUX_SOCKET='-L litty-it-run'")
	}
	root := os.Getenv("LITTY_TEST_ROOT")
	if root == "" {
		t.Skip("set LITTY_TEST_ROOT to a scratch folder")
	}
	bin := filepath.Join(root, "bin-"+strings.ReplaceAll(t.Name(), "/", "_"), "litty")
	_ = os.MkdirAll(filepath.Dir(bin), 0o700)
	if out, err := exec.Command("go", "build", "-o", bin, "litty/cmd/litty").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	kill := func() { _ = exec.Command("tmux", append(append([]string{}, tmux.Socket...), "kill-server")...).Run() }
	kill()
	t.Cleanup(kill)
	tm(t, "-f", "/dev/null", "new-session", "-d", "-s", "main", "-x", "100", "-y", "30")
	r := &itRig{t: t, sock: tm(t, "display-message", "-p", "#{socket_path}")}
	dir := config.ServerRunDir(r.sock)
	r.q = popup.New(dir, bin)
	r.s = New(dir, bin, r.q.Add)
	return r
}

// attach connects a real client (on a pty) to session main.
func (r *itRig) attach() {
	r.t.Helper()
	c := exec.Command("script", "-qfc", "tmux "+strings.Join(tmux.Socket, " ")+" attach -t main", "/dev/null")
	in, err := c.StdinPipe()
	if err != nil {
		r.t.Fatal(err)
	}
	c.Stdout = io.Discard
	if err := c.Start(); err != nil {
		r.t.Fatal(err)
	}
	r.keys = in
	r.t.Cleanup(func() { _ = in.Close(); _ = c.Process.Kill(); _ = c.Wait() })
	eventually(r.t, "a client attaches", func() bool { cs, _ := tmux.Clients(); return len(cs) == 1 })
}

func (r *itRig) runFile() (int64, File, bool) {
	files, _ := filepath.Glob(filepath.Join(r.s.Dir, "runs", "*.json"))
	if len(files) != 1 {
		return 0, File{}, false
	}
	var id int64
	for _, c := range strings.TrimSuffix(filepath.Base(files[0]), ".json") {
		id = id*10 + int64(c-'0')
	}
	f, err := Read(r.s.Dir, id)
	return id, f, err == nil
}

func TestIntegrationBackgroundRunUsesTheLittySessionAndRunsInAFolderTmuxNeverParses(t *testing.T) {
	r := newIT(t)
	work := filepath.Join(t.TempDir(), "#(touch pwned)")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	d := decision([]string{"sh", "-c", "pwd > out.txt; exit 3"}, []bool{true, true, true}, "background")
	d.Pane.CWD = work
	if got := r.s.Start(d); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	eventually(t, "the program exited with 3", func() bool {
		_, f, ok := r.runFile()
		return ok && f.State == "exited" && f.Exit != nil && *f.Exit == 3
	})
	if got := tm(t, "show-options", "-t", "=_litty:", "-v", "detach-on-destroy"); got != "previous" {
		t.Errorf("detach-on-destroy = %q, want previous", got)
	}
	if b, _ := os.ReadFile(filepath.Join(work, "out.txt")); strings.TrimSpace(string(b)) != work {
		t.Errorf("the program ran in %q, want %q", b, work)
	}
	for _, p := range []string{filepath.Join(work, "pwned"), "pwned"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("tmux ran the folder name as a command: %s exists", p)
		}
	}
	id, _, _ := r.runFile()
	win := "=_litty:litty-" + itoa(id)
	if got := tm(t, "capture-pane", "-p", "-t", win); !strings.Contains(got, "exited 3 – press Enter") {
		t.Errorf("window shows %q", got)
	}
	tm(t, "send-keys", "-t", win, "Enter")
	eventually(t, "the run file is deleted and the window is gone", func() bool {
		_, _, ok := r.runFile()
		return !ok && exec.Command("tmux", append(append([]string{}, tmux.Socket...), "has-session", "-t", "=_litty")...).Run() != nil
	})
}

func itoa(n int64) string {
	b := []byte{}
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestIntegrationPopupRunShowsInTheClientAndProgramsSwitchesToABackgroundRun(t *testing.T) {
	r := newIT(t)
	r.attach()
	marker := filepath.Join(t.TempDir(), "ran.txt")
	d := decision([]string{"sh", "-c", "echo popup-ok > " + marker + "; exit 2"}, []bool{true, true, true}, "popup")
	d.Pane.CWD = t.TempDir()
	if got := r.s.Start(d); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	eventually(t, "the popup program ran and exited with 2", func() bool {
		_, f, ok := r.runFile()
		b, _ := os.ReadFile(marker)
		return ok && strings.TrimSpace(string(b)) == "popup-ok" && f.State == "exited" && f.Exit != nil && *f.Exit == 2
	})
	_, _ = r.keys.Write([]byte("\n")) // Enter closes the popup
	eventually(t, "the popup request and run file are finished", func() bool {
		_, _, ok := r.runFile()
		m, _ := filepath.Glob(filepath.Join(r.s.Dir, "req", "*"))
		return !ok && len(m) == 0 && r.q.Pending() == 0
	})
	r.q.Wait()

	// A background run, then `litty programs` switches the client to it.
	bg := decision([]string{"sleep", "30"}, []bool{true, true}, "background")
	bg.Pane.CWD = t.TempDir()
	if got := r.s.Start(bg); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	id, _, _ := r.runFile()
	var out strings.Builder
	cs, _ := tmux.Clients()
	if err := Programs(r.s.Dir, cs[0].Name, tmux.Run, strings.NewReader("1\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1) sleep 30 [") {
		t.Errorf("listing = %q", out.String())
	}
	eventually(t, "the client shows the litty window", func() bool {
		return strings.Contains(tm(t, "list-clients", "-F", "#{session_name}:#{window_name}"), "_litty:litty-"+itoa(id))
	})
}
