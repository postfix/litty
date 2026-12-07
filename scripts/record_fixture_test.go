package scripts

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"litty/internal/screen"
)

const script = "record-fixture.sh"

func runScript(t *testing.T, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"onlyagent"},
		{"bad agent", "case"},
		{"a", "c/../x"},
		{"a", "c", "120"},
		{"a", "c", "x", "y"},
		{"a", "c", "5", "5"},
	} {
		if out, code := runScript(t, []string{"LITTY_REC_ROOT=" + t.TempDir()}, args...); code != 2 {
			t.Errorf("%q: exit %d, output %q", args, code, out)
		}
	}
}

// driver plays the user: it types a dummy prompt into the pane, then presses the
// snapshot binding twice (through the exact command the key binding runs).
const driver = `
set -e
T="tmux -u -L $LITTY_REC_SOCKET"
$T list-keys -T prefix | grep -q ' F ' || { echo "no F binding"; exit 1; }
$T send-keys -t "$PANE" "printf 'Proceed?\n1. Yes\n2. No\n'; read x" Enter
for i in $(seq 50); do $T capture-pane -p -t "$PANE" | grep -q '2. No' && break; sleep 0.1; done
$T run-shell -t "$PANE" "$REC_SNAP_CMD"
$T run-shell -t "$PANE" "$REC_SNAP_CMD"
`

func TestRecordsStreamScreenAndSnapshotsOnPrivateServer(t *testing.T) {
	if os.Getenv("LITTY_TMUX_IT") == "" {
		t.Skip("set LITTY_TMUX_IT=1 to run against a private tmux server")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sock := "litty-rec-it"
	_ = exec.Command("tmux", "-L", sock, "kill-server").Run()
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", sock, "kill-server").Run() })

	out, code := runScript(t, []string{"LITTY_REC_ROOT=" + root, "LITTY_REC_SOCKET=" + sock,
		"LITTY_REC_DRIVER=" + driver, "AGENT_VERSION=1.2.3", "TMUX="}, "it", "prompt", "100", "30")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}

	bin, err := os.ReadFile(filepath.Join(root, "fixtures/streams/it-prompt.bin"))
	if err != nil || !strings.Contains(string(bin), "Proceed?") {
		t.Fatalf("stream: %v %q", err, bin)
	}
	meta, _ := os.ReadFile(filepath.Join(root, "fixtures/streams/it-prompt.json"))
	if string(meta) != `{"cols":100,"rows":30}`+"\n" && string(meta) != `{"cols":100,"rows":30}` {
		t.Fatalf("sidecar %q", meta)
	}
	want, err := os.ReadFile(filepath.Join(root, "fixtures/streams/it-prompt.txt"))
	if err != nil || strings.Count(string(want), "\n") != 30 || !strings.Contains(string(want), "1. Yes") {
		t.Fatalf("final screen: %v %q", err, want)
	}

	// The recorded stream replays to the recorded screen (the fidelity contract).
	s := screen.New(100, 30)
	defer s.Close()
	s.Feed(bin)
	trim := func(x string) string {
		l := strings.Split(strings.TrimRight(x, "\n"), "\n")
		for i := range l {
			l[i] = strings.TrimRight(l[i], " ")
		}
		return strings.TrimRight(strings.Join(l, "\n"), "\n")
	}
	if trim(s.Text()) != trim(string(want)) {
		t.Fatalf("replay differs\n--- got\n%s\n--- want\n%s", s.Text(), want)
	}

	// two snapshots, numbered 1 and 2, under the agent version
	for _, n := range []string{"1", "2"} {
		dir := filepath.Join(root, "fixtures/it/1.2.3")
		txt, err := os.ReadFile(filepath.Join(dir, "prompt-"+n+".txt"))
		if err != nil || strings.Count(string(txt), "\n") != 30 || !strings.Contains(string(txt), "2. No") {
			t.Fatalf("snapshot %s txt: %v %q", n, err, txt)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "prompt-"+n+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Cols, Rows                             int
			CursorRow, CursorCol                   int `json:"-"`
			Command, Cwd, Project, Session, Window string
			IdleSeconds                            int    `json:"idle_seconds"`
			InMode, InputOff, Synchronized         bool   `json:"-"`
			NewLines                               string `json:"new_lines"`
			Expect                                 map[string]string
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v\n%s", n, err, raw)
		}
		var all map[string]any
		json.Unmarshal(raw, &all)
		for _, k := range []string{"cursor_row", "cursor_col", "in_mode", "input_off", "synchronized"} {
			if _, ok := all[k]; !ok {
				t.Errorf("snapshot %s lacks %q: %s", n, k, raw)
			}
		}
		if m.Cols != 100 || m.Rows != 30 || m.Cwd != root || m.Project != root || m.Command == "" ||
			!strings.HasPrefix(m.Session, "$") || !strings.HasPrefix(m.Window, "@") || m.NewLines != "" ||
			m.Expect["rule"] != "-" || m.Expect["action"] != "-" || m.Expect["result"] != "-" {
			t.Errorf("snapshot %s json: %s", n, raw)
		}
	}

	if exec.Command("tmux", "-L", sock, "ls").Run() == nil {
		t.Fatal("private server still running")
	}
}

// fakeTmuxDir returns a PATH folder whose tmux answers display-message one
// format at a time, as tmux 3.5a does, with an empty command field.
func fakeTmuxDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	sh := `#!/bin/sh
for last; do :; done
case "$*" in
*display-message*) case "$last" in
  '#{pane_width}') echo 80;; '#{pane_height}') echo 4;; '#{cursor_y}') echo 1;; '#{cursor_x}') echo 2;;
  '#{pane_current_command}') echo;; '#{pane_current_path}') echo /work;;
  '#{session_id}') echo '$1';; '#{window_id}') echo @1;; esac;;
*capture-pane*) echo screen;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(sh), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSnapKeepsFieldsAlignedWhenOneIsEmpty(t *testing.T) {
	root := t.TempDir()
	out, code := runScript(t, []string{"LITTY_REC_ROOT=" + root, "PATH=" + fakeTmuxDir(t) + ":" + os.Getenv("PATH")},
		"--snap", "a", "c", "v1", "%1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	raw, err := os.ReadFile(filepath.Join(root, "fixtures/a/v1/c-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, raw)
	}
	if m["command"] != "" || m["cwd"] != "/work" || m["session"] != "$1" || m["window"] != "@1" {
		t.Fatalf("fields shifted: %v", m)
	}
}

func TestJSONEscapeHandlesControlCharacters(t *testing.T) {
	out, code := runScript(t, nil, "--escape", "a\tb\x01\"c\\d\ne")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var s string
	if err := json.Unmarshal([]byte(`"`+strings.TrimSuffix(out, "\n")+`"`), &s); err != nil || s != "a\tb\x01\"c\\d\ne" {
		t.Fatalf("escape %q round-trips to %q (%v)", out, s, err)
	}
}
