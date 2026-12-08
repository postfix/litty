package tmux

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Socket holds the tmux socket arguments placed before every command:
// LITTY_TMUX_SOCKET (for example "-L litty-it"), else "-S <path>" from
// $TMUX, else nothing (tmux's default socket).
var Socket = socketFrom(os.Getenv("LITTY_TMUX_SOCKET"), os.Getenv("TMUX"))

func socketFrom(littySocket, tmuxEnv string) []string {
	if f := strings.Fields(littySocket); len(f) > 0 {
		return f
	}
	if path, _, _ := strings.Cut(tmuxEnv, ","); path != "" {
		return []string{"-S", path}
	}
	return nil
}

// command builds a tmux child process. Its argv[0] is "litty-tmux", so
// tmux-continuum's process count does not see it, and it always passes -u, so
// tmux never sanitizes the output for a non-UTF-8 client.
func command(args ...string) *exec.Cmd {
	full := append(append([]string{"-u"}, Socket...), args...)
	c := exec.Command("tmux", full...)
	c.Args[0] = "litty-tmux"
	return c
}

// runTmux runs one tmux command with optional stdin and returns stdout. Tests
// replace it.
var runTmux = func(stdin string, args ...string) (string, error) {
	c := command(args...)
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("tmux %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// Run executes `tmux <Socket> <args>` (no shell) and returns its stdout.
func Run(args ...string) (string, error) { return runTmux("", args...) }

var (
	paneRe   = regexp.MustCompile(`^%[0-9]+$`)
	bufferRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	optionRe = regexp.MustCompile(`^@?[A-Za-z0-9_-]+$`)
)

// Facts are a pane's identity and program, as tmux reports them.
type Facts struct {
	PID                                     int
	SessionID, WindowID, TTY, Command, Path string
}

// PaneFacts reads one pane's facts. It refuses output that is not exactly one
// line of six tab-separated fields, so a tab or newline in a folder name
// cannot shift the fields.
func PaneFacts(pane string) (Facts, error) {
	if !paneRe.MatchString(pane) {
		return Facts{}, fmt.Errorf("tmux: %q is not a pane ID", pane)
	}
	out, err := Run("display-message", "-p", "-t", pane,
		"#{pane_pid}\t#{session_id}\t#{window_id}\t#{pane_tty}\t#{pane_current_command}\t#{pane_current_path}")
	if err != nil {
		return Facts{}, err
	}
	line, ok := strings.CutSuffix(out, "\n")
	f := strings.Split(line, "\t")
	if !ok || strings.Contains(line, "\n") || len(f) != 6 {
		return Facts{}, errors.New("tmux: pane facts are not one line of six fields")
	}
	// display-message escapes control characters as \ooo but leaves a real
	// backslash alone, so a backslash makes the value ambiguous: unknown.
	if strings.Contains(f[4]+f[5], `\`) {
		return Facts{}, errors.New("tmux: pane facts contain a backslash")
	}
	pid, err := strconv.Atoi(f[0])
	if err != nil || pid <= 0 || !isID(f[1], '$') || !isID(f[2], '@') {
		return Facts{}, errors.New("tmux: malformed pane facts")
	}
	return Facts{PID: pid, SessionID: f[1], WindowID: f[2], TTY: f[3], Command: f[4], Path: f[5]}, nil
}

// Snapshot is one fresh view of a pane, taken by a single tmux invocation.
type Snapshot struct {
	Rows                                   []string
	CursorX, CursorY                       int
	InMode, InputOff, Synchronized, Paused bool
	RawCommand, Path                       string
	PanePID                                int
	// Filled by gate.Send from fresh lookups, or by litty test from the fixture:
	Command, Project string
	UTF8OK           bool
}

// Capture reads a pane's state and visible rows in one tmux invocation, so
// both describe the same instant. It does not join wrapped rows, so text rows
// equal screen rows.
func Capture(pane string) (Snapshot, error) {
	if !paneRe.MatchString(pane) {
		return Snapshot{}, fmt.Errorf("tmux: %q is not a pane ID", pane)
	}
	out, err := Run("display-message", "-p", "-t", pane,
		"#{pane_height}\t#{cursor_x}\t#{cursor_y}\t#{pane_in_mode}\t#{pane_input_off}\t#{pane_synchronized}\t#{@litty_paused}\t#{pane_pid}\t#{pane_current_command}\t#{pane_current_path}",
		";", "capture-pane", "-p", "-t", pane)
	if err != nil {
		return Snapshot{}, err
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	f := strings.Split(lines[0], "\t")
	if len(f) != 10 {
		return Snapshot{}, errors.New("tmux: capture header is not ten fields")
	}
	if strings.Contains(f[8]+f[9], `\`) {
		return Snapshot{}, errors.New("tmux: capture header contains a backslash")
	}
	n := make([]int, 10)
	for _, i := range []int{0, 1, 2, 7} {
		v, err := strconv.Atoi(f[i])
		if err != nil {
			return Snapshot{}, fmt.Errorf("tmux: capture field %d: %w", i, err)
		}
		n[i] = v
	}
	if n[0] <= 0 || len(lines) != n[0]+1 || n[2] < 0 || n[2] >= n[0] || n[1] < 0 {
		return Snapshot{}, errors.New("tmux: capture does not have pane_height rows")
	}
	return Snapshot{
		Rows:    lines[1:],
		CursorX: n[1], CursorY: n[2],
		InMode: f[3] == "1", InputOff: f[4] == "1", Synchronized: f[5] == "1", Paused: f[6] == "1",
		PanePID: n[7], RawCommand: f[8], Path: f[9],
	}, nil
}

// ClientInfo is one attached terminal client.
type ClientInfo struct {
	Name                  string
	Activity              int64
	UTF8                  bool
	Session, Window, Pane string
	Width, Height         int // the client's size in cells
}

// Clients lists attached terminal clients, without control-mode clients and
// clients attached to the engine's own _litty session.
func Clients() ([]ClientInfo, error) {
	out, err := Run("list-clients", "-F",
		"#{client_name}\t#{client_control_mode}\t#{client_activity}\t#{client_utf8}\t#{session_name}\t#{window_id}\t#{pane_id}\t#{client_width}\t#{client_height}")
	if err != nil {
		return nil, err
	}
	var res []ClientInfo
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 9 {
			return nil, fmt.Errorf("tmux: client line has %d fields, want 9", len(f))
		}
		act, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("tmux: client activity: %w", err)
		}
		if f[1] == "1" || f[4] == "_litty" {
			continue
		}
		w, werr := strconv.Atoi(f[7])
		h, herr := strconv.Atoi(f[8])
		if werr != nil || herr != nil {
			return nil, fmt.Errorf("tmux: client size %q x %q", f[7], f[8])
		}
		res = append(res, ClientInfo{Name: f[0], Activity: act, UTF8: f[3] == "1", Session: f[4], Window: f[5], Pane: f[6], Width: w, Height: h})
	}
	return res, nil
}

// LoadBuffer loads text into the named paste buffer through stdin.
func LoadBuffer(name, text string) error {
	if !bufferRe.MatchString(name) {
		return fmt.Errorf("tmux: bad buffer name %q", name)
	}
	_, err := runTmux(text, "load-buffer", "-b", name, "-")
	return err
}

// SetOption sets a global tmux option.
func SetOption(name, value string) error {
	if !optionRe.MatchString(name) {
		return fmt.Errorf("tmux: bad option name %q", name)
	}
	_, err := Run("set-option", "-g", name, value)
	return err
}

// UnsetOption unsets a global tmux option.
func UnsetOption(name string) error {
	if !optionRe.MatchString(name) {
		return fmt.Errorf("tmux: bad option name %q", name)
	}
	_, err := Run("set-option", "-gu", name)
	return err
}

// ShowOption returns a global option's value ("" when unset).
func ShowOption(name string) (string, error) {
	if !optionRe.MatchString(name) {
		return "", fmt.Errorf("tmux: bad option name %q", name)
	}
	out, err := Run("show-options", "-gqv", name)
	return strings.TrimSuffix(out, "\n"), err
}

// SocketPath returns the running server's socket path (an error when there
// is no server).
func SocketPath() (string, error) {
	out, err := Run("display-message", "-p", "#{socket_path}")
	if err != nil {
		return "", err
	}
	p := strings.TrimSuffix(out, "\n")
	if p == "" {
		return "", errors.New("tmux: empty socket path")
	}
	return p, nil
}

// popupCommand builds display-popup. w and h are cell counts, so the command
// line holds only fixed words and decimals; 0 means the full client.
func popupCommand(client, fixedCmd string, w, h int) *exec.Cmd {
	ws, hs := "100%", "100%"
	if w > 0 && h > 0 {
		ws, hs = strconv.Itoa(w), strconv.Itoa(h)
	}
	return command("display-popup", "-c", client, "-w", ws, "-h", hs, "-E", fixedCmd)
}

// Popup starts display-popup on a client and returns the running process, so
// the caller can wait for it to exit. fixedCmd must hold only fixed words and
// decimal IDs: never screen text.
// w and h are the popup size in cells (0 for the full client).
func Popup(client, fixedCmd string, w, h int) (*exec.Cmd, error) {
	c := popupCommand(client, fixedCmd, w, h)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c, nil
}
