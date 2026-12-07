package run

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"litty/internal/popup"
	"litty/internal/rules"
)

// rig is a Starter with fake tmux and a fake popup queue.
type rig struct {
	t    *testing.T
	s    *Starter
	mu   sync.Mutex
	runs [][]string
	reqs []popup.Request
	fail map[string]bool // first word(s) of a tmux command that fails
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, fail: map[string]bool{}}
	r.s = New(t.TempDir(), "/opt/litty", func(q popup.Request) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.reqs = append(r.reqs, q)
		return nil
	})
	r.s.Run = func(args ...string) (string, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.runs = append(r.runs, args)
		if r.fail[args[0]] {
			return "", os.ErrNotExist
		}
		return "", nil
	}
	return r
}

// decision builds a run decision. lits says which argv elements are literals.
func decision(argv []string, lits []bool, show string) rules.Decision {
	return rules.Decision{
		Rule:   &rules.Rule{Name: "r", Action: "run", ArgvLit: lits},
		Pane:   rules.Facts{ID: "%1", Window: "@1", CWD: "/work", Project: "p"},
		Action: "run",
		Args:   map[string]any{"argv": argv, "show": show},
	}
}

func TestStartRefusesADashArgumentThatIsNotALiteral(t *testing.T) {
	for _, c := range []struct {
		name string
		argv []string
		lits []bool
		want string
	}{
		{"screen text with a dash", []string{"git", "-c"}, []bool{true, false}, "refused:dash_arg"},
		{"literal dash is the author's", []string{"git", "-c"}, []bool{true, true}, "started"},
		{"non-literal without a dash", []string{"git", "main"}, []bool{true, false}, "started"},
		{"plus command from the screen", []string{"nvim", "+!cmd"}, []bool{true, false}, "refused:option_arg"},
		{"at-file from the screen", []string{"curl", "@file"}, []bool{true, false}, "refused:option_arg"},
		{"literal plus is the author's", []string{"nvim", "+!cmd"}, []bool{true, true}, "started"},
		{"plain path", []string{"less", "/var/log/a.log"}, []bool{true, false}, "started"},
		{"inner plus and at", []string{"less", "a+b@c"}, []bool{true, false}, "started"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			if got := r.s.Start(decision(c.argv, c.lits, "popup")); got != c.want {
				t.Errorf("Start = %q, want %q", got, c.want)
			}
			files, _ := filepath.Glob(filepath.Join(r.s.Dir, "runs", "*.json"))
			if (c.want == "started") != (len(files) == 1) {
				t.Errorf("run files = %v for result %s", files, c.want)
			}
		})
	}
}

func TestStartPopupWritesTheRunFileAndQueuesARunRequest(t *testing.T) {
	r := newRig(t)
	if got := r.s.Start(decision([]string{"make", "all"}, []bool{true, true}, "popup")); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	files, _ := filepath.Glob(filepath.Join(r.s.Dir, "runs", "*.json"))
	if len(files) != 1 {
		t.Fatalf("run files = %v", files)
	}
	st, _ := os.Stat(files[0])
	if st.Mode().Perm() != 0o600 {
		t.Errorf("run file mode = %v, want 0600", st.Mode().Perm())
	}
	id, _ := strconv.ParseInt(strings.TrimSuffix(filepath.Base(files[0]), ".json"), 10, 64)
	f, err := Read(r.s.Dir, id)
	if err != nil || len(f.Argv) != 2 || f.Argv[0] != "make" || f.Cwd != "/work" || f.Show != "popup" || f.State != "starting" || f.Exit != nil {
		t.Errorf("run file = %+v, %v", f, err)
	}
	if len(r.reqs) != 1 {
		t.Fatalf("requests = %+v", r.reqs)
	}
	q := r.reqs[0]
	if q.Kind != "run" || q.Target != "last_used" || q.Payload.RunID != int(id) || q.SourcePane != "%1" || q.SourceWindow != "@1" || q.Rule != "r" || q.Project != "p" {
		t.Errorf("request = %+v", q)
	}
	if len(r.runs) != 0 {
		t.Errorf("a popup run called tmux: %v", r.runs)
	}
}

func TestStartPopupRemovesTheRunFileWhenQueueingFails(t *testing.T) {
	r := newRig(t)
	r.s.Add = func(popup.Request) error { return os.ErrPermission }
	if got := r.s.Start(decision([]string{"make"}, []bool{true}, "popup")); got != "refused:run_failed" {
		t.Errorf("Start = %q", got)
	}
	if files, _ := filepath.Glob(filepath.Join(r.s.Dir, "runs", "*.json")); len(files) != 0 {
		t.Errorf("run files left: %v", files)
	}
}

func (r *rig) lastRunFileID() string {
	files, _ := filepath.Glob(filepath.Join(r.s.Dir, "runs", "*.json"))
	if len(files) == 0 {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(files[len(files)-1]), ".json")
}

func joined(runs [][]string) []string {
	var out []string
	for _, a := range runs {
		out = append(out, strings.Join(a, " "))
	}
	return out
}

func TestStartBackgroundCreatesTheLittySessionOnFirstUse(t *testing.T) {
	r := newRig(t)
	r.fail["has-session"] = true
	d := decision([]string{"make"}, []bool{true}, "background")
	d.Pane.CWD = "/work/#(touch x)"
	if got := r.s.Start(d); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	id := r.lastRunFileID()
	want := []string{
		"has-session -t =_litty",
		"new-session -d -s _litty -n litty-" + id + " /opt/litty run-exec --window " + id,
		"set-option -t =_litty: detach-on-destroy previous",
	}
	if got := joined(r.runs); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("tmux calls:\n got %q\nwant %q", got, want)
	}
	for _, c := range joined(r.runs) {
		if strings.Contains(c, "#(") || strings.Contains(c, " -c ") {
			t.Errorf("the folder or a -c reached tmux: %s", c)
		}
	}
	if len(r.reqs) != 0 {
		t.Errorf("a background run queued a popup: %v", r.reqs)
	}
}

func TestStartBackgroundUsesNewWindowWhenTheSessionExists(t *testing.T) {
	r := newRig(t)
	if got := r.s.Start(decision([]string{"make"}, []bool{true}, "background")); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	id := r.lastRunFileID()
	want := "new-window -d -t =_litty: -n litty-" + id + " /opt/litty run-exec --window " + id
	if got := joined(r.runs); len(got) != 2 || got[1] != want {
		t.Errorf("tmux calls = %q, want second %q", got, want)
	}
}

func TestStartBackgroundFallsBackToNewWindowWhenNewSessionLosesTheRace(t *testing.T) {
	r := newRig(t)
	r.fail["has-session"], r.fail["new-session"] = true, true
	if got := r.s.Start(decision([]string{"make"}, []bool{true}, "background")); got != "started" {
		t.Fatalf("Start = %q", got)
	}
	got := joined(r.runs)
	if len(got) != 3 || !strings.HasPrefix(got[2], "new-window -d -t =_litty: -n litty-") {
		t.Errorf("tmux calls = %q", got)
	}
}

func TestStartBackgroundRemovesTheRunFileWhenTmuxFails(t *testing.T) {
	r := newRig(t)
	r.fail["new-window"] = true
	if got := r.s.Start(decision([]string{"make"}, []bool{true}, "background")); got != "refused:run_failed" {
		t.Errorf("Start = %q", got)
	}
	if id := r.lastRunFileID(); id != "" {
		t.Errorf("run file %s left", id)
	}
}

// writeRun stores a run file in dir and returns its id.
func writeRun(t *testing.T, dir string, f File) int64 {
	t.Helper()
	const id = 4242
	if err := Write(dir, id, f); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestExecRunsInTheRecordedFolderRecordsTheExitCodeAndWaitsForEnter(t *testing.T) {
	dir, work := t.TempDir(), t.TempDir()
	id := writeRun(t, dir, File{Argv: []string{"sh", "-c", "pwd; exit 3"}, Cwd: work, Show: "background", State: "starting"})
	// A real file, as the popup's tty is: the child gets the descriptor itself.
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer inR.Close()
	defer inW.Close()
	out := &syncBuf{}
	done := make(chan error, 1)
	go func() { done <- Exec(dir, id, inR, out, out) }()

	// The exit code is in the run file while the window waits for Enter.
	var f File
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		f, _ = Read(dir, id)
		if f.State == "exited" && strings.Contains(out.String(), "press Enter") {
			break
		}
	}
	if f.State != "exited" || f.Exit == nil || *f.Exit != 3 {
		t.Fatalf("run file while waiting = %+v", f)
	}
	if got := out.String(); !strings.Contains(got, work+"\n") || !strings.Contains(got, "exited 3 – press Enter") {
		t.Errorf("output = %q", got)
	}
	_, _ = inW.Write([]byte("\n"))
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(dir, id)); !os.IsNotExist(err) {
		t.Errorf("the run file was not deleted: %v", err)
	}
}

// execOnce runs a run file to completion with Enter already pending.
func execOnce(t *testing.T, f File) (string, File) {
	t.Helper()
	dir := t.TempDir()
	id := writeRun(t, dir, f)
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer inR.Close()
	_, _ = inW.Write([]byte("\n"))
	inW.Close()
	var out bytes.Buffer
	if err := Exec(dir, id, inR, &out, &out); err != nil {
		t.Fatal(err)
	}
	return out.String(), File{}
}

func TestExecRemovesTheApiKeyFromTheChildEnvironment(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "secret-key")
	t.Setenv("LITTY_KEEP", "kept")
	out, _ := execOnce(t, File{Argv: []string{"sh", "-c", `printf "[%s][%s]" "${TYPESAFE_API_KEY-unset}" "$LITTY_KEEP"`}, Cwd: t.TempDir(), Show: "popup"})
	if !strings.Contains(out, "[unset][kept]") || strings.Contains(out, "secret-key") {
		t.Errorf("output = %q", out)
	}
}

func TestExecReportsAProgramThatCannotStartAsExit127(t *testing.T) {
	out, _ := execOnce(t, File{Argv: []string{"/nonexistent/litty-prog"}, Cwd: t.TempDir(), Show: "popup"})
	if !strings.Contains(out, "cannot run /nonexistent/litty-prog") || !strings.Contains(out, "exited 127 – press Enter") {
		t.Errorf("output = %q", out)
	}
}

func TestExecReportsDeathBySignalAs128PlusSignal(t *testing.T) {
	out, _ := execOnce(t, File{Argv: []string{"sh", "-c", "kill -TERM $$"}, Cwd: t.TempDir(), Show: "popup"})
	if !strings.Contains(out, "exited 143 – press Enter") {
		t.Errorf("output = %q", out)
	}
}

func TestExecWithAMissingRunFileFails(t *testing.T) {
	if err := Exec(t.TempDir(), 9, strings.NewReader("\n"), io.Discard, io.Discard); err == nil {
		t.Error("Exec of a missing run file returned nil")
	}
}

// syncBuf is a bytes.Buffer that the test can read while Exec writes.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestExecReqMarksTheRequestStartedAndRunsTheRequestsRunFile(t *testing.T) {
	dir := t.TempDir()
	id := writeRun(t, dir, File{Argv: []string{"sh", "-c", "exit 5"}, Cwd: t.TempDir(), Show: "popup", State: "starting"})
	reqID := int64(777)
	req := popup.Request{ID: reqID, Kind: "run", Target: "last_used", Payload: popup.Payload{RunID: int(id)}}
	b, _ := json.Marshal(req)
	if err := os.MkdirAll(filepath.Join(dir, "req"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "req", "777.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ExecReq(dir, reqID, strings.NewReader("\n"), &out, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "req", "777.started")); err != nil {
		t.Errorf("no .started marker: %v", err)
	}
	if !strings.Contains(out.String(), "exited 5 – press Enter") {
		t.Errorf("output = %q", out.String())
	}
	if _, err := os.Stat(Path(dir, id)); !os.IsNotExist(err) {
		t.Errorf("run file not deleted: %v", err)
	}
}

func TestParseArgsTakesExactlyOneOfReqAndWindow(t *testing.T) {
	for _, c := range []struct {
		args        []string
		req, window int64
		ok          bool
	}{
		{[]string{"--req", "5"}, 5, 0, true},
		{[]string{"--window", "6"}, 0, 6, true},
		{nil, 0, 0, false},
		{[]string{"--req", "5", "--window", "6"}, 0, 0, false},
		{[]string{"--req", "0"}, 0, 0, false},
		{[]string{"--window", "x"}, 0, 0, false},
		{[]string{"--req", "5", "extra"}, 0, 0, false},
	} {
		req, window, err := ParseArgs(c.args)
		if (err == nil) != c.ok || req != c.req || window != c.window {
			t.Errorf("ParseArgs(%v) = %d, %d, %v", c.args, req, window, err)
		}
	}
}

func programsRig(t *testing.T) (dir string, run func(args ...string) (string, error), calls *[][]string) {
	t.Helper()
	dir = t.TempDir()
	for id, f := range map[int64]File{
		10: {Argv: []string{"sleep", "5"}, Show: "background", State: "running"},
		11: {Argv: []string{"make", "all"}, Show: "background", State: "starting"},
	} {
		if err := Write(dir, id, f); err != nil {
			t.Fatal(err)
		}
	}
	calls = new([][]string)
	run = func(args ...string) (string, error) {
		*calls = append(*calls, args)
		if args[0] == "list-windows" {
			// litty-12 has no run file and "stray" is not a litty window.
			return "litty-10\nstray\nlitty-11\nlitty-12\n", nil
		}
		return "", nil
	}
	return
}

func TestProgramsListsWindowsWithARunFileAndSwitchesToTheChosenOne(t *testing.T) {
	dir, run, calls := programsRig(t)
	var out bytes.Buffer
	if err := Programs(dir, "/dev/pts/7", run, strings.NewReader("2\n"), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"1) sleep 5 [running]", "2) make all [starting]"} {
		if !strings.Contains(got, want) {
			t.Errorf("listing lacks %q: %q", want, got)
		}
	}
	if strings.Contains(got, "stray") || strings.Contains(got, "litty-12") {
		t.Errorf("listing shows a window without a run file: %q", got)
	}
	want := "switch-client -c /dev/pts/7 -t =_litty:litty-11"
	if g := joined(*calls); len(g) != 2 || g[1] != want {
		t.Errorf("tmux calls = %q, want second %q", g, want)
	}
}

func TestProgramsQuitAndBadInputSwitchNothing(t *testing.T) {
	dir, run, calls := programsRig(t)
	var out bytes.Buffer
	if err := Programs(dir, "/dev/pts/7", run, strings.NewReader("9\nabc\nq\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Errorf("tmux calls = %q, want only list-windows", joined(*calls))
	}
	if strings.Count(out.String(), "not a number from the list") != 2 {
		t.Errorf("output = %q", out.String())
	}
}

func TestProgramsWithoutALittySessionShowsNone(t *testing.T) {
	var out bytes.Buffer
	run := func(args ...string) (string, error) { return "", os.ErrNotExist }
	if err := Programs(t.TempDir(), "/dev/pts/7", run, strings.NewReader("\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no programs") {
		t.Errorf("output = %q", out.String())
	}
}

func TestProgramsNeedsTheClientName(t *testing.T) {
	dir, run, calls := programsRig(t)
	if err := Programs(dir, "", run, strings.NewReader("1\n"), io.Discard); err == nil || len(*calls) > 1 {
		t.Errorf("err = %v, calls = %q", err, joined(*calls))
	}
}

// q and Esc close the popup at once: no Enter is needed, and the key is not
// part of a number.
func TestProgramsQAndEscQuitAtOnce(t *testing.T) {
	for _, in := range []string{"q1\n", "\x1b1\n"} {
		dir, run, calls := programsRig(t)
		var out bytes.Buffer
		if err := Programs(dir, "/dev/pts/7", run, strings.NewReader(in), &out); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 1 || strings.Contains(out.String(), "not a number") {
			t.Errorf("%q: tmux calls %q, output %q", in, joined(*calls), out.String())
		}
	}
}
