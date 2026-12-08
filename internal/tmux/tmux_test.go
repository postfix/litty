package tmux

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- control-mode parser harness -------------------------------------------

type outMsg struct {
	pane string
	data string
}

type fakeServer struct {
	t     *testing.T
	toCli io.WriteCloser // what tmux says
	fromC *bufio.Reader  // what the client wrote
	outs  chan outMsg
	evs   chan Event
	cli   *Client
	clock *fakeClock
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newFake(t *testing.T) *fakeServer {
	t.Helper()
	cr, sw := io.Pipe()      // server -> client
	sr, cw, err := os.Pipe() // client -> server; buffered so Send never blocks the test
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeServer{t: t, toCli: sw, fromC: bufio.NewReader(sr),
		outs: make(chan outMsg, 32), evs: make(chan Event, 32),
		clock: &fakeClock{t: time.Unix(1000, 0)}}
	f.cli = newClient(cr, cw, "$1", Handler{
		Output: func(p string, b []byte) { f.outs <- outMsg{p, string(b)} },
		Event:  func(e Event) { f.evs <- e },
	}, f.clock.Now)
	t.Cleanup(func() { sw.Close(); cw.Close() })
	return f
}

func (f *fakeServer) say(lines ...string) {
	f.t.Helper()
	if _, err := io.WriteString(f.toCli, strings.Join(lines, "\n")+"\n"); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeServer) ready() {
	f.say("%begin 1 1 1", "litty-ready", "%end 1 1 1")
	select {
	case <-f.cli.Ready():
	case <-time.After(2 * time.Second):
		f.t.Fatal("client never became ready")
	}
}

func (f *fakeServer) out() outMsg {
	f.t.Helper()
	select {
	case o := <-f.outs:
		return o
	case <-time.After(2 * time.Second):
		f.t.Fatal("no output delivered")
	}
	return outMsg{}
}

func (f *fakeServer) noOut() {
	f.t.Helper()
	// A sentinel output after the suspect line proves the suspect was processed.
	f.say("%output %9 sentinel")
	o := f.out()
	if o.pane != "%9" {
		f.t.Fatalf("unexpected output delivered before sentinel: %+v", o)
	}
}

func (f *fakeServer) ev() Event {
	f.t.Helper()
	select {
	case e := <-f.evs:
		return e
	case <-time.After(2 * time.Second):
		f.t.Fatal("no event delivered")
	}
	return Event{}
}

func (f *fakeServer) cmd() string {
	f.t.Helper()
	s, err := f.fromC.ReadString('\n')
	if err != nil {
		f.t.Fatal(err)
	}
	return strings.TrimSuffix(s, "\n")
}

func recv(t *testing.T, ch <-chan Block) Block {
	t.Helper()
	select {
	case b := <-ch:
		return b
	case <-time.After(2 * time.Second):
		t.Fatal("no block delivered")
	}
	return Block{}
}

// ---- control parser: output ------------------------------------------------

func TestOutputOctalUnescape(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.say(`%output %3 a\033[1mb\134c\012d é`)
	got := f.out()
	if got.pane != "%3" || got.data != "a\x1b[1mb\\c\nd é" {
		t.Fatalf("got %+v", got)
	}
}

func TestExtendedOutputPayloadAfterSeparator(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.say(`%extended-output %4 250 future : x : y\015`)
	got := f.out()
	if got.pane != "%4" || got.data != "x : y\r" {
		t.Fatalf("got %+v", got)
	}
}

func TestPaneTextThatLooksLikeEndStaysOutput(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.say(`%output %3 %end 1 2 0\012`)
	if got := f.out(); got.data != "%end 1 2 0\n" {
		t.Fatalf("got %q", got.data)
	}
	// and the reader is not confused: a normal block still works.
	ch := f.cli.Send("display-message -p x", nil)
	f.cmd()
	f.say("%begin 5 2 1", "x", "%end 5 2 1")
	if b := recv(t, ch); b.Err != nil || len(b.Lines) != 1 || b.Lines[0] != "x" {
		t.Fatalf("block %+v", b)
	}
}

// ---- control parser: replies ----------------------------------------------

func TestBlocksBeforeReadyAreIgnored(t *testing.T) {
	f := newFake(t)
	ch := f.cli.Send("display-message -p a", nil) // queued before ready
	f.cmd()
	// the attach itself produced a block; it must not answer our command
	f.say("%begin 1 0 1", "attach-noise", "%end 1 0 1")
	f.ready()
	select {
	case b := <-ch:
		t.Fatalf("pre-ready block answered a command: %+v", b)
	case <-time.After(50 * time.Millisecond):
	}
	f.say("%begin 2 5 1", "answer", "%end 2 5 1")
	if b := recv(t, ch); b.Err != nil || b.Lines[0] != "answer" {
		t.Fatalf("got %+v", b)
	}
}

func TestBackToBackCommandsFIFOWithErrorFirst(t *testing.T) {
	f := newFake(t)
	f.ready()
	a := f.cli.Send("bad-cmd", nil)
	b := f.cli.Send("display-message -p ok", nil)
	if f.cmd() != "bad-cmd" || f.cmd() != "display-message -p ok" {
		t.Fatal("commands not written in order on separate lines")
	}
	f.say("%begin 3 6 1", "unknown command: bad-cmd", "%error 3 6 1", "%begin 3 7 1", "ok", "%end 3 7 1")
	ra, rb := recv(t, a), recv(t, b)
	if ra.Err == nil || !strings.Contains(ra.Err.Error(), "unknown command") {
		t.Fatalf("first: %+v", ra)
	}
	if rb.Err != nil || rb.Lines[0] != "ok" {
		t.Fatalf("second: %+v", rb)
	}
}

func TestBlockWithLinesTakesDataEvenIfItLooksLikeEnd(t *testing.T) {
	f := newFake(t)
	f.ready()
	ch := f.cli.Send("capture-pane -p -t %3", func() int { return 3 })
	f.cmd()
	f.say("%begin 4 8 1", "row0", "%end 1 2 0", "%error 9 9 9", "%end 4 8 1")
	b := recv(t, ch)
	if b.Err != nil || len(b.Lines) != 3 || b.Lines[1] != "%end 1 2 0" || b.Lines[2] != "%error 9 9 9" {
		t.Fatalf("got %+v", b)
	}
}

func TestSendRefusesNewlineInCommand(t *testing.T) {
	f := newFake(t)
	f.ready()
	if b := recv(t, f.cli.Send("a\nb", nil)); b.Err == nil {
		t.Fatal("newline command accepted")
	}
}

// ---- control parser: notifications -----------------------------------------

func TestNotifications(t *testing.T) {
	f := newFake(t)
	f.ready()
	cases := []struct {
		line string
		want Event
	}{
		{"%pause %3", Event{Name: "pause", Args: []string{"%3"}}},
		{"%continue %3", Event{Name: "continue", Args: []string{"%3"}}},
		// visible layout (third field) is the one reported
		{"%layout-change @1 full,80x24,0,0,3 vis,80x24,0,0,3 *", Event{Name: "layout-change", Args: []string{"@1", "full,80x24,0,0,3", "vis,80x24,0,0,3"}}},
		{"%window-add @2", Event{Name: "window-add", Args: []string{"@2"}}},
		{"%window-close @2", Event{Name: "window-close", Args: []string{"@2"}}},
		// kill-session tells the other clients this, never %window-close
		{"%unlinked-window-close @2", Event{Name: "unlinked-window-close", Args: []string{"@2"}}},
		{"%sessions-changed", Event{Name: "sessions-changed"}},
		{"%session-window-changed $1 @2", Event{Name: "session-window-changed", Args: []string{"$1", "@2"}}},
		{"%client-session-changed c1 $2 name", Event{Name: "client-session-changed", Args: []string{"c1", "$2", "name"}}},
		{"%session-changed $2 name", Event{Name: "session-changed", Args: []string{"$2", "name"}}},
		{"%exit server exited", Event{Name: "exit", Args: []string{"server", "exited"}}},
	}
	for _, c := range cases {
		f.say(c.line)
		got := f.ev()
		if got.Name != c.want.Name || strings.Join(got.Args, "|") != strings.Join(c.want.Args, "|") {
			t.Errorf("%q: got %+v want %+v", c.line, got, c.want)
		}
	}
}

func TestSubscriptionChanged(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.say("%subscription-changed litty-pane $1 @1 0 %3 : 4242\t$1\t@1\tbash\t/home/x")
	e := f.ev()
	if e.Name != "pane-facts" || e.Pane != "%3" || e.PID != 4242 || e.SessionID != "$1" || e.WindowID != "@1" || e.Command != "bash" || e.Path != "/home/x" {
		t.Fatalf("got %+v", e)
	}
	// four fields, a non-numeric pid and a bad id are all discarded and ask for a re-read
	for _, v := range []string{"4242\t$1\t@1\tbash", "x\t$1\t@1\tbash\t/p", "4242\t1\t@1\tbash\t/p", "4242\t$1\tw\tbash\t/p", "4242\t$1\t@1\ta\tb\tc"} {
		f.say("%subscription-changed litty-pane $1 @1 0 %3 : " + v)
		if e := f.ev(); e.Name != "pane-facts-invalid" || e.Pane != "%3" {
			t.Errorf("value %q: got %+v", v, e)
		}
	}
}

// ---- engine bell -----------------------------------------------------------

func TestIgnoreBellDropsOnlyBelOnlyPayloadWithinOneSecond(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.cli.IgnoreBell("%3")
	f.clock.Add(900 * time.Millisecond)
	f.say(`%output %3 \007`)
	f.say(`%output %3 \007x`) // not exactly BEL: fed
	if got := f.out(); got.data != "\ax" {
		t.Fatalf("got %q", got.data)
	}
	f.say(`%output %4 \007`) // other pane: fed
	if got := f.out(); got.pane != "%4" {
		t.Fatalf("got %+v", got)
	}
	f.clock.Add(200 * time.Millisecond) // now 1.1 s after IgnoreBell
	f.say(`%output %3 \007`)
	if got := f.out(); got.data != "\a" {
		t.Fatalf("late BEL not fed: %+v", got)
	}
}

func TestBlockFramingMismatchFailsCommandAndClosesConnection(t *testing.T) {
	f := newFake(t)
	f.ready()
	ch := f.cli.Send("capture-pane -p -t %3", func() int { return 2 })
	f.cmd()
	f.say("%begin 4 8 1", "r0", "r1", "surprise", "%end 4 8 1")
	if b := recv(t, ch); b.Err == nil {
		t.Fatalf("framing mismatch not reported: %+v", b)
	}
	select {
	case <-f.cli.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("connection not closed after framing mismatch")
	}
}

func TestFramingErrorEndsTheTmuxProcessByClosingItsInput(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.cli.Send("capture-pane -p -t %3", func() int { return 1 })
	f.cmd()
	f.say("%begin 4 8 1", "r0", "surprise", "%end 4 8 1")
	// The process behind a real client exits when its stdin is closed.
	done := make(chan error, 1)
	go func() { _, err := f.fromC.ReadString('\n'); done <- err }()
	select {
	case err := <-done:
		if err != io.EOF {
			t.Fatalf("read after framing error = %v, want EOF (input closed)", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the client's input stayed open after a framing error")
	}
}

func TestEndOfStreamInsideABlockAnswersTheCommand(t *testing.T) {
	f := newFake(t)
	f.ready()
	ch := f.cli.Send("display-message -p x", nil)
	f.cmd()
	f.say("%begin 4 8 1", "half")
	f.toCli.Close()
	if b := recv(t, ch); b.Err == nil {
		t.Fatalf("command popped by a block cut short got no error: %+v", b)
	}
}

func TestSendAfterTheConnectionEndedFailsAtOnce(t *testing.T) {
	f := newFake(t)
	f.ready()
	f.toCli.Close()
	select {
	case <-f.cli.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("connection did not end")
	}
	if b := recv(t, f.cli.Send("display-message -p x", nil)); b.Err == nil {
		t.Fatalf("Send after the end succeeded: %+v", b)
	}
}

// ---- one-shot commands ------------------------------------------------------

// TestMain lets the test binary stand in for tmux: when LITTY_FAKE_TMUX is set
// it prints its own argv (so a test can see argv[0]) and stdin, then exits.
func TestMain(m *testing.M) {
	if os.Getenv("LITTY_FAKE_TMUX") != "" {
		in, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%s\x1f%s", strings.Join(os.Args, "\x1e"), in)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeTmuxOnPath puts a `tmux` that is the test binary first on PATH.
func fakeTmuxOnPath(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(dir, "tmux")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LITTY_FAKE_TMUX", "1")
}

func TestEveryTmuxChildHasArgv0LittyTmuxAndDashU(t *testing.T) {
	fakeTmuxOnPath(t)
	old := Socket
	Socket = []string{"-L", "x"}
	t.Cleanup(func() { Socket = old })

	out, err := Run("list-sessions")
	if err != nil {
		t.Fatal(err)
	}
	argv, _, _ := strings.Cut(out, "\x1f")
	if got := strings.Split(argv, "\x1e"); strings.Join(got, " ") != "litty-tmux -u -L x list-sessions" {
		t.Fatalf("Run argv: %q", got)
	}
	for name, cmd := range map[string]*exec.Cmd{
		"open":  openCommand("$1"),
		"popup": popupCommand("client0", "/bin/litty warn --req 1", 0, 0),
	} {
		if cmd.Args[0] != "litty-tmux" || cmd.Args[1] != "-u" {
			t.Errorf("%s argv: %q", name, cmd.Args)
		}
		if filepath.Base(cmd.Path) != "tmux" {
			t.Errorf("%s path: %q", name, cmd.Path)
		}
	}
}

func TestSocketSelection(t *testing.T) {
	cases := []struct {
		litty, tmuxEnv string
		want           string
	}{
		{"-L litty-it", "/tmp/tmux-1/default,123,0", "-L litty-it"},
		{"", "/tmp/tmux-1/default,123,0", "-S /tmp/tmux-1/default"},
		{"", "", ""},
	}
	for _, c := range cases {
		got := strings.Join(socketFrom(c.litty, c.tmuxEnv), " ")
		if got != c.want {
			t.Errorf("(%q,%q): got %q want %q", c.litty, c.tmuxEnv, got, c.want)
		}
	}
}

// stubRun replaces the tmux runner for one test and records the calls.
func stubRun(t *testing.T, reply func(stdin string, args []string) (string, error)) *[][]string {
	t.Helper()
	var calls [][]string
	old := runTmux
	runTmux = func(stdin string, args ...string) (string, error) {
		calls = append(calls, append([]string{stdin}, args...))
		return reply(stdin, args)
	}
	t.Cleanup(func() { runTmux = old })
	return &calls
}

func TestPaneFacts(t *testing.T) {
	calls := stubRun(t, func(string, []string) (string, error) {
		return "4242\t$1\t@2\t/dev/pts/7\tbash\t/home/x\n", nil
	})
	f, err := PaneFacts("%3")
	if err != nil || f != (Facts{PID: 4242, SessionID: "$1", WindowID: "@2", TTY: "/dev/pts/7", Command: "bash", Path: "/home/x"}) {
		t.Fatalf("got %+v, %v", f, err)
	}
	want := []string{"", "display-message", "-p", "-t", "%3", "#{pane_pid}\t#{session_id}\t#{window_id}\t#{pane_tty}\t#{pane_current_command}\t#{pane_current_path}"}
	if fmt.Sprint((*calls)[0]) != fmt.Sprint(want) {
		t.Fatalf("args %q", (*calls)[0])
	}
}

func TestPaneFactsRefusesAmbiguousOutput(t *testing.T) {
	for name, out := range map[string]string{
		"newline in path": "4242\t$1\t@2\t/dev/pts/7\tbash\t/home/a\nb\n",
		"tab in path":     "4242\t$1\t@2\t/dev/pts/7\tbash\t/home/a\tb\n",
		"five fields":     "4242\t$1\t@2\t/dev/pts/7\tbash\n",
		"bad pid":         "x\t$1\t@2\t/dev/pts/7\tbash\t/p\n",
		"empty":           "",
	} {
		stubRun(t, func(string, []string) (string, error) { return out, nil })
		if f, err := PaneFacts("%3"); err == nil {
			t.Errorf("%s: accepted %+v", name, f)
		}
	}
	if _, err := PaneFacts("%3; kill-server"); err == nil {
		t.Error("non-ID pane accepted")
	}
}

func captureOutput(height int, first string) string {
	var b strings.Builder
	b.WriteString(first + "\n")
	for i := 0; i < height; i++ {
		fmt.Fprintf(&b, "row%d\n", i)
	}
	return b.String()
}

func TestCapture(t *testing.T) {
	calls := stubRun(t, func(string, []string) (string, error) {
		return captureOutput(3, "3\t5\t1\t0\t1\t0\t1\t99\tclaude\t/p"), nil
	})
	s, err := Capture("%7")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 3 || s.Rows[2] != "row2" || s.CursorX != 5 || s.CursorY != 1 || s.InMode || !s.InputOff || s.Synchronized || !s.Paused ||
		s.PanePID != 99 || s.RawCommand != "claude" || s.Path != "/p" {
		t.Fatalf("got %+v", s)
	}
	args := (*calls)[0][1:]
	if strings.Join(args[:4], " ") != "display-message -p -t %7" || args[5] != ";" || strings.Join(args[6:], " ") != "capture-pane -p -t %7" {
		t.Fatalf("args %q", args)
	}
	for _, a := range args {
		if a == "-J" {
			t.Fatal("capture must not join wrapped rows")
		}
	}
}

func TestCaptureRefusesBadShape(t *testing.T) {
	good := "3\t5\t1\t0\t0\t0\t\t99\tclaude\t/p"
	for name, out := range map[string]string{
		"nine fields":        captureOutput(3, "3\t5\t1\t0\t0\t0\t\t99\tclaude"),
		"too few rows":       "3\t5\t1\t0\t0\t0\t\t99\tclaude\t/p\nrow0\nrow1\n",
		"too many rows":      captureOutput(4, good),
		"newline in path":    captureOutput(3, "3\t5\t1\t0\t0\t0\t\t99\tclaude\t/a\nb"),
		"bad height":         captureOutput(3, "x\t5\t1\t0\t0\t0\t\t99\tclaude\t/p"),
		"cursor out of rows": captureOutput(3, "3\t5\t7\t0\t0\t0\t\t99\tclaude\t/p"),
	} {
		stubRun(t, func(string, []string) (string, error) { return out, nil })
		if s, err := Capture("%7"); err == nil {
			t.Errorf("%s: accepted %+v", name, s)
		}
	}
}

func TestClientsDropsControlAndLittySession(t *testing.T) {
	calls := stubRun(t, func(string, []string) (string, error) {
		return "/dev/pts/1\t0\t1700\t1\twork\t@1\t%1\t200\t50\n" +
			"litty-ctl\t1\t1800\t1\twork\t@1\t%1\t80\t24\n" +
			"/dev/pts/2\t0\t1900\t0\t_litty\t@9\t%9\t80\t24\n" +
			"/dev/pts/3\t0\t1600\t0\tother\t@2\t%2\t120\t40\n", nil
	})
	got, err := Clients()
	if err != nil {
		t.Fatal(err)
	}
	want := []ClientInfo{
		{Name: "/dev/pts/1", Activity: 1700, UTF8: true, Session: "work", Window: "@1", Pane: "%1", Width: 200, Height: 50},
		{Name: "/dev/pts/3", Activity: 1600, UTF8: false, Session: "other", Window: "@2", Pane: "%2", Width: 120, Height: 40},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %+v", got)
	}
	if (*calls)[0][1] != "list-clients" || (*calls)[0][2] != "-F" {
		t.Fatalf("args %q", (*calls)[0])
	}
}

func TestLoadBufferPassesTextOnStdin(t *testing.T) {
	calls := stubRun(t, func(string, []string) (string, error) { return "", nil })
	if err := LoadBuffer("litty-send-abc123", "hello\nworld"); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint((*calls)[0]) != fmt.Sprint([]string{"hello\nworld", "load-buffer", "-b", "litty-send-abc123", "-"}) {
		t.Fatalf("call %q", (*calls)[0])
	}
	if err := LoadBuffer("bad name;", "x"); err == nil {
		t.Fatal("bad buffer name accepted")
	}
}

func TestSetOption(t *testing.T) {
	calls := stubRun(t, func(string, []string) (string, error) { return "", nil })
	if err := SetOption("@litty_paused", "1"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetOption("@litty_paused"); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint((*calls)[0][1:]) != "[set-option -g @litty_paused 1]" || fmt.Sprint((*calls)[1][1:]) != "[set-option -gu @litty_paused]" {
		t.Fatalf("calls %q", *calls)
	}
}

// ---- program and project resolution ----------------------------------------

// fakeProc builds a /proc tree and points procRoot at it.
type fakeProc struct{ root string }

func newFakeProc(t *testing.T) *fakeProc {
	t.Helper()
	p := &fakeProc{root: t.TempDir()}
	old := procRoot
	procRoot = p.root
	t.Cleanup(func() { procRoot = old })
	return p
}

// add records process pid with the given comm, tpgid and argv.
func (p *fakeProc) add(t *testing.T, pid int, comm string, tpgid int, argv ...string) {
	t.Helper()
	dir := filepath.Join(p.root, strconv.Itoa(pid))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stat := fmt.Sprintf("%d (%s) S 1 %d 1 34816 %d 4194560 0 0", pid, comm, pid, tpgid)
	os.WriteFile(filepath.Join(dir, "stat"), []byte(stat+"\n"), 0o644)
	if argv != nil {
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(argv, "\x00")+"\x00"), 0o644)
	}
}

func TestTPGIDParsesAfterLastParen(t *testing.T) {
	p := newFakeProc(t)
	p.add(t, 100, "we ird) (name", 4321, "x")
	if got := TPGID(100); got != 4321 {
		t.Fatalf("got %d", got)
	}
	if got := TPGID(999); got != 0 {
		t.Fatalf("unknown pid: %d", got)
	}
}

func TestTPGIDOnMacUsesPs(t *testing.T) {
	oldOS, oldPS := goos, psOutput
	goos = "darwin"
	psOutput = func(args ...string) (string, error) {
		if strings.Join(args, " ") != "-o tpgid= -p 100" {
			t.Errorf("ps args %q", args)
		}
		return "  777\n", nil
	}
	t.Cleanup(func() { goos, psOutput = oldOS, oldPS })
	if got := TPGID(100); got != 777 {
		t.Fatalf("got %d", got)
	}
}

func TestCommandIsForegroundGroupLeader(t *testing.T) {
	p := newFakeProc(t)
	// bash is the pane process; claude leads the foreground group and has MCP children.
	p.add(t, 100, "bash", 200, "-bash")
	p.add(t, 200, "claude", 200, "/home/x/.local/bin/claude", "--resume")
	p.add(t, 201, "node", 200, "node", "mcp-server.js")
	p.add(t, 202, "uv", 200, "uv", "run", "x")
	if got := Command(100, "bash"); got != "claude" {
		t.Fatalf("claude: %q", got)
	}
	// cargo group running rustc: still cargo.
	p.add(t, 110, "bash", 300, "-bash")
	p.add(t, 300, "cargo", 300, "cargo", "build")
	p.add(t, 301, "rustc", 300, "rustc", "--crate-name", "x")
	if got := Command(110, "bash"); got != "cargo" {
		t.Fatalf("cargo: %q", got)
	}
	// idle login shell: the leading dash of a login shell is dropped.
	p.add(t, 120, "bash", 120, "-bash")
	if got := Command(120, "bash"); got != "bash" {
		t.Fatalf("shell: %q", got)
	}
}

func TestCommandFallsBackToPaneCurrentCommand(t *testing.T) {
	p := newFakeProc(t)
	p.add(t, 100, "bash", 0, "-bash")  // tpgid 0
	p.add(t, 101, "bash", 555, "bash") // leader 555 has no cmdline
	if got := Command(100, "tmuxsays"); got != "tmuxsays" {
		t.Fatalf("tpgid 0: %q", got)
	}
	if got := Command(101, "tmuxsays"); got != "tmuxsays" {
		t.Fatalf("unreadable leader: %q", got)
	}
	if got := Command(4242, "tmuxsays"); got != "tmuxsays" {
		t.Fatalf("no such pid: %q", got)
	}
}

func TestCommandLaunchers(t *testing.T) {
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"node", "/usr/lib/node_modules/@openai/codex/bin/codex.js"}, "codex"},
		{[]string{"node", "/usr/lib/node_modules/oh-my-pi/cli.js", "--x"}, "oh-my-pi"},
		{[]string{"node", "--require", "x", "app.js"}, "app.js"},
		{[]string{"node", "-r", "x", "--import", "y", "/srv/app/main.mjs"}, "main.mjs"},
		{[]string{"node", "--require=x", "app.js"}, "app.js"},
		{[]string{"node", "-e", "console.log(1)"}, "node"},
		{[]string{"python3", "-W", "ignore", "tool.py"}, "tool.py"},
		{[]string{"python", "-m", "http.server", "8000"}, "http.server"},
		{[]string{"python3", "-X", "dev", "-m", "pytest"}, "pytest"},
		{[]string{"bun", "run", "/a/b/agent.ts"}, "agent.ts"},
		{[]string{"deno", "run", "--allow-all", "/a/cli.ts"}, "cli.ts"},
		{[]string{"uv", "tool", "run", "ruff"}, "ruff"},
		{[]string{"uv", "run", "script.py"}, "script.py"},
		{[]string{"npx", "-p", "pkg", "cmd"}, "cmd"},
		{[]string{"npx", "--package", "pkg", "cmd"}, "cmd"},
		{[]string{"/usr/bin/node"}, "node"},
	}
	for _, c := range cases {
		p := newFakeProc(t)
		p.add(t, 100, "bash", 200, "-bash")
		p.add(t, 200, "x", 200, c.argv...)
		if got := Command(100, "node"); got != c.want {
			t.Errorf("%q: got %q want %q", c.argv, got, c.want)
		}
	}
}

func TestCommandOnMacUsesPsArgs(t *testing.T) {
	oldOS, oldPS := goos, psOutput
	goos = "darwin"
	psOutput = func(args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "-o tpgid= -p 100":
			return "200\n", nil
		case "-o args= -p 200":
			return "/usr/local/bin/claude --resume\n", nil
		}
		return "", fmt.Errorf("unexpected ps %q", args)
	}
	t.Cleanup(func() { goos, psOutput = oldOS, oldPS })
	if got := Command(100, "bash"); got != "claude" {
		t.Fatalf("got %q", got)
	}
}

func TestProject(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: x\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "a/b"), 0o755)
	wt := filepath.Join(root, "worktree")
	os.MkdirAll(filepath.Join(wt, "sub"), 0o755)
	os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /x\n"), 0o644)
	none := filepath.Join(root, "plain/dir")
	os.MkdirAll(none, 0o755)

	// The temp folder may live inside a git-tracked home: only look under root.
	oldHas := hasGit
	hasGit = func(dir string) bool { return strings.HasPrefix(dir, root+"/") && oldHas(dir) }
	t.Cleanup(func() { hasGit = oldHas })
	cases := map[string]string{
		filepath.Join(repo, "a/b"):  repo, // .git folder
		repo:                        repo,
		filepath.Join(wt, "sub"):    wt, // .git file (worktree)
		none:                        none,
		filepath.Join(root, "gone"): filepath.Join(root, "gone"), // missing folder: itself
	}
	for in, want := range cases {
		if got := Project(in); got != want {
			t.Errorf("Project(%q) = %q want %q", in, got, want)
		}
	}
}

// ---- integration (private tmux server) --------------------------------------

func TestIntegrationControlClientOnPrivateServer(t *testing.T) {
	if os.Getenv("LITTY_TMUX_IT") == "" {
		t.Skip("set LITTY_TMUX_IT=1 to run against a private tmux server")
	}
	old := Socket
	Socket = []string{"-L", "litty-it-tmux"}
	t.Cleanup(func() { Run("kill-server"); Socket = old })
	Run("kill-server") // stale server from an aborted run, private socket only

	if _, err := Run("new-session", "-d", "-s", "it", "-x", "80", "-y", "24", "sh"); err != nil {
		t.Fatal(err)
	}
	ids, err := Run("display-message", "-p", "-t", "it", "#{session_id}\t#{pane_id}")
	if err != nil {
		t.Fatal(err)
	}
	sid, pane, _ := strings.Cut(strings.TrimSpace(ids), "\t")

	var mu sync.Mutex
	var seen strings.Builder
	evs := make(chan Event, 64)
	c, err := Open(sid, Handler{
		Output: func(p string, b []byte) {
			mu.Lock()
			if p == pane {
				seen.Write(b)
			}
			mu.Unlock()
		},
		Event: func(e Event) {
			select {
			case evs <- e:
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// live output reaches the handler, octal-decoded
	if _, err := Run("send-keys", "-t", pane, "echo litty-$((40+2))", "Enter"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return strings.Contains(seen.String(), "litty-42") })

	// a command through the control connection gets its own block
	b := recv(t, c.Send("display-message -p -t "+pane+" '#{pane_height}'", nil))
	if b.Err != nil || len(b.Lines) != 1 || b.Lines[0] != "24" {
		t.Fatalf("block %+v", b)
	}
	// open question 4: capture-pane -p prints exactly pane_height lines
	cb := recv(t, c.Send("capture-pane -p -t "+pane, func() int { return 24 }))
	if cb.Err != nil || len(cb.Lines) != 24 {
		t.Fatalf("capture: %d lines, err %v", len(cb.Lines), cb.Err)
	}

	// real facts and a real snapshot through separate processes
	f, err := PaneFacts(pane)
	if err != nil || f.SessionID != sid || f.PID <= 0 {
		t.Fatalf("facts %+v, %v", f, err)
	}
	snap, err := Capture(pane)
	if err != nil || len(snap.Rows) != 24 {
		t.Fatalf("snapshot %d rows, %v", len(snap.Rows), err)
	}
	found := false
	for _, r := range snap.Rows {
		found = found || strings.Contains(r, "litty-42")
	}
	if !found {
		t.Fatal("capture rows lack the echoed text")
	}

	// the litty-pane subscription fires when the program changes
	if _, err := Run("send-keys", "-t", pane, "exec sleep 30", "Enter"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-evs:
			if e.Name == "pane-facts" && e.Pane == pane && e.Command == "sleep" {
				return
			}
		case <-deadline:
			t.Fatal("no pane-facts event for the new program")
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("condition not met in 5s")
}

func TestFlagsZeroBlocksAreSkipped(t *testing.T) {
	f := newFake(t)
	f.say("%begin 1 0 0", "%end 1 0 0") // the empty block attach produces
	f.ready()
	ch := f.cli.Send("display-message -p a", nil)
	f.cmd()
	f.say("%begin 2 3 0", "server-made", "%end 2 3 0")
	select {
	case b := <-ch:
		t.Fatalf("flags-0 block answered a command: %+v", b)
	case <-time.After(50 * time.Millisecond):
	}
	f.say("%begin 2 4 1", "answer", "%end 2 4 1")
	if b := recv(t, ch); b.Lines[0] != "answer" {
		t.Fatalf("got %+v", b)
	}
}

func TestBackslashInFactsIsUnknown(t *testing.T) {
	stubRun(t, func(string, []string) (string, error) {
		return "4242\t$1\t@2\t/dev/pts/7\tbash\t/home/a\\b\n", nil
	})
	if f, err := PaneFacts("%3"); err == nil {
		t.Fatalf("backslash path accepted: %+v", f)
	}
	stubRun(t, func(string, []string) (string, error) {
		return captureOutput(3, "3\t5\t1\t0\t0\t0\t\t99\tclaude\t/a\\b"), nil
	})
	if s, err := Capture("%7"); err == nil {
		t.Fatalf("backslash path accepted: %+v", s)
	}
}

func TestGitRootRequiresRealGitEntry(t *testing.T) {
	root := t.TempDir()
	mk := func(name string, setup func(dir string)) string {
		d := filepath.Join(root, name)
		os.MkdirAll(d, 0o755)
		setup(d)
		return d
	}
	stray := mk("stray", func(d string) { os.MkdirAll(filepath.Join(d, ".git", "worktrees"), 0o755) })
	withHead := mk("head", func(d string) {
		os.MkdirAll(filepath.Join(d, ".git"), 0o755)
		os.WriteFile(filepath.Join(d, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	})
	pointer := mk("pointer", func(d string) { os.WriteFile(filepath.Join(d, ".git"), []byte("gitdir: /x/.git/worktrees/w\n"), 0o644) })
	junkFile := mk("junk", func(d string) { os.WriteFile(filepath.Join(d, ".git"), []byte("hello\n"), 0o644) })
	none := mk("none", func(string) {})
	for dir, want := range map[string]bool{stray: false, withHead: true, pointer: true, junkFile: false, none: false} {
		if got := gitRoot(dir); got != want {
			t.Errorf("gitRoot(%s) = %v want %v", filepath.Base(dir), got, want)
		}
	}
}

func TestProjectSkipsStrayGitFolder(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: x\n"), 0o644)
	stray := filepath.Join(repo, "sub")
	os.MkdirAll(filepath.Join(stray, ".git", "worktrees"), 0o755)
	oldHas := hasGit
	hasGit = func(dir string) bool { return strings.HasPrefix(dir, root+"/") && oldHas(dir) }
	t.Cleanup(func() { hasGit = oldHas })
	if got := Project(filepath.Join(stray, "deep")); got != repo {
		t.Fatalf("got %q want %q", got, repo)
	}
}

func TestPopupCommandSizes(t *testing.T) {
	join := func(c *exec.Cmd) string { // from the subcommand on: the socket flags vary
		a := strings.Join(c.Args, " ")
		return a[strings.Index(a, "display-popup"):]
	}
	if got, want := join(popupCommand("c0", "/bin/litty warn --req 1", 52, 9)), "display-popup -c c0 -w 52 -h 9 -E /bin/litty warn --req 1"; got != want {
		t.Errorf("sized: %q want %q", got, want)
	}
	if got := join(popupCommand("c0", "/bin/litty run-exec --req 1", 0, 0)); !strings.Contains(got, "-w 100% -h 100%") {
		t.Errorf("unsized must stay full screen: %q", got)
	}
}
