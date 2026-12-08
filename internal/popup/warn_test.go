package popup

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type warnRig struct {
	dir      string
	in       *io.PipeWriter
	out      bytes.Buffer
	mu       sync.Mutex
	runs     []string
	raw      int
	restored int
	done     chan error
}

func startWarn(t *testing.T, plain bool, req Request) *warnRig {
	t.Helper()
	return startWarnWidth(t, plain, req, 0)
}

func startWarnWidth(t *testing.T, plain bool, req Request, width int) *warnRig {
	t.Helper()
	w := &warnRig{dir: t.TempDir(), done: make(chan error, 1)}
	q := New(w.dir, "/opt/litty")
	req.ID = 77
	if err := q.writeRequest(req); err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	w.in = pw
	term := Term{
		In: pr, Out: &w.out, Width: width, Ignore: 150 * time.Millisecond,
		MakeRaw: func() (func(), error) { w.raw++; return func() { w.restored++ }, nil },
		Run: func(args ...string) (string, error) {
			w.mu.Lock()
			w.runs = append(w.runs, strings.Join(args, " "))
			w.mu.Unlock()
			return "", nil
		},
	}
	go func() { w.done <- RunWarn(w.dir, 77, plain, term) }()
	return w
}

func (w *warnRig) closed(d time.Duration) bool {
	select {
	case <-w.done:
		return true
	case <-time.After(d):
		return false
	}
}

func TestWarnIgnoresKeysThenClosesOnQAndSwitches(t *testing.T) {
	w := startWarn(t, false, Request{Kind: "warn", Client: "/dev/pts/9", SourcePane: "%7", Payload: Payload{Text: "litty: r refused answer in %7: no_match"}})
	time.Sleep(30 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(w.dir, "req", "77.started")); err != nil {
		t.Fatalf("no started marker: %v", err)
	}
	_, _ = w.in.Write([]byte("q")) // inside the ignore window
	if w.closed(80 * time.Millisecond) {
		t.Fatal("closed on a key inside the 500 ms window")
	}
	time.Sleep(150 * time.Millisecond)
	_, _ = w.in.Write([]byte("x"))
	if w.closed(80 * time.Millisecond) {
		t.Fatal("closed on a key other than Esc or q")
	}
	_, _ = w.in.Write([]byte("\x1b[A")) // an arrow key is not Esc
	if w.closed(80 * time.Millisecond) {
		t.Fatal("closed on an arrow key")
	}
	_, _ = w.in.Write([]byte("q"))
	if !w.closed(2 * time.Second) {
		t.Fatal("did not close on q")
	}
	if !strings.Contains(w.out.String(), "litty: r refused answer in %7: no_match") {
		t.Errorf("text not shown: %q", w.out.String())
	}
	want := []string{"switch-client -c /dev/pts/9 -t %7", "select-pane -t %7"}
	if strings.Join(w.runs, "|") != strings.Join(want, "|") {
		t.Errorf("tmux calls: %q, want %q", w.runs, want)
	}
	if w.raw != 1 || w.restored != 1 {
		t.Errorf("raw mode set %d restored %d", w.raw, w.restored)
	}
}

func TestWarnClosesOnEsc(t *testing.T) {
	w := startWarn(t, false, Request{Kind: "warn", Client: "c", SourcePane: "%1", Payload: Payload{Text: "t"}})
	time.Sleep(200 * time.Millisecond)
	_, _ = w.in.Write([]byte("\x1b"))
	if !w.closed(2 * time.Second) {
		t.Fatal("did not close on Esc")
	}
}

func TestPlainClosesOnAnyKeyAfterWindowWithoutSwitching(t *testing.T) {
	w := startWarn(t, true, Request{Kind: "popup", Client: "c", SourcePane: "%1", Payload: Payload{Text: "hello"}})
	_, _ = w.in.Write([]byte("z"))
	if w.closed(80 * time.Millisecond) {
		t.Fatal("plain popup closed inside the window")
	}
	time.Sleep(150 * time.Millisecond)
	_, _ = w.in.Write([]byte("z"))
	if !w.closed(2 * time.Second) {
		t.Fatal("plain popup did not close on a key")
	}
	if len(w.runs) != 0 {
		t.Errorf("plain popup switched: %q", w.runs)
	}
}

func TestWarnRefusesBadPaneAndClosesOnEOF(t *testing.T) {
	w := startWarn(t, false, Request{Kind: "warn", Client: "c", SourcePane: "%1; kill-server", Payload: Payload{Text: "t"}})
	time.Sleep(200 * time.Millisecond)
	_ = w.in.Close() // EOF ends the body too
	if !w.closed(2 * time.Second) {
		t.Fatal("did not end on EOF")
	}
	// EOF is not a confirmation: no switch either way, and a bad pane never reaches tmux.
	if len(w.runs) != 0 {
		t.Errorf("tmux calls: %q", w.runs)
	}
}
