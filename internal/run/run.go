// Package run starts the programs that rules ask for. The daemon writes a run
// file (argv, folder, mode) and starts `litty run-exec` in a popup or in a
// window of the hidden _litty session; run-exec reads the file and runs the
// program. The argv never passes through a shell or a tmux command string.
package run

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"litty/internal/popup"
	"litty/internal/rules"
	"litty/internal/tmux"
)

// LittySession is the name of the engine's hidden session.
const LittySession = "_litty"

// File is the run file SRUNDIR/runs/<id>.json.
type File struct {
	Argv  []string `json:"argv"`
	Cwd   string   `json:"cwd"`
	Show  string   `json:"show"`  // popup | background
	State string   `json:"state"` // starting | running | exited
	Exit  *int     `json:"exit"`
}

// Starter is the daemon's program starter. Its function fields are the
// operations it uses; New sets the real ones and tests replace them.
type Starter struct {
	Dir string // SRUNDIR
	Bin string // the daemon's own path, substituted for @LITTY@
	Add func(popup.Request) error
	Run func(args ...string) (string, error)
	Now func() time.Time

	mu   sync.Mutex // serializes the _litty steps and id assignment
	last int64
}

// New returns a Starter that uses the real tmux; add queues popup requests.
func New(dir, bin string, add func(popup.Request) error) *Starter {
	return &Starter{Dir: dir, Bin: bin, Add: add, Run: tmux.Run, Now: time.Now}
}

func (s *Starter) runsDir() string { return filepath.Join(s.Dir, "runs") }

// Path is the run file of id under SRUNDIR dir.
func Path(dir string, id int64) string {
	return filepath.Join(dir, "runs", strconv.FormatInt(id, 10)+".json")
}

// Write replaces the run file of id atomically (new file, then rename).
func Write(dir string, id int64, f File) error {
	if err := os.MkdirAll(filepath.Join(dir, "runs"), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Join(dir, "runs"), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), Path(dir, id))
}

// Read loads the run file of id.
func Read(dir string, id int64) (File, error) {
	var f File
	b, err := os.ReadFile(Path(dir, id))
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	return f, err
}

// nextID is unix nanoseconds, made unique within one clock tick.
func (s *Starter) nextID() int64 {
	id := s.Now().UnixNano()
	if id <= s.last {
		id = s.last + 1
	}
	s.last = id
	return id
}

// startWindow runs the program in a window of the _litty session, creating
// the session on first use. One mutex serializes the steps. Only the fixed
// body words and the decimal ID reach the command; there is never a -c.
func (s *Starter) startWindow(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := "litty-" + strconv.FormatInt(id, 10)
	body := s.Bin + " run-exec --window " + strconv.FormatInt(id, 10)
	if _, err := s.Run("has-session", "-t", "="+LittySession); err != nil {
		if _, err := s.Run("new-session", "-d", "-s", LittySession, "-n", name, body); err == nil {
			// Closing its last window returns the person's client to the
			// previous session instead of detaching it.
			_, _ = s.Run("set-option", "-t", "="+LittySession+":", "detach-on-destroy", "previous")
			return nil
		}
		// new-session failed: the session may exist now; try a window.
	}
	_, err := s.Run("new-window", "-d", "-t", "="+LittySession+":", "-n", name, body)
	return err
}

// RefuseArgs is the check shared by the daemon and `litty test`: an argv
// element that is not a literal holds screen text, so one that starts with
// "-" could become an option (refused:dash_arg), and one that starts with "+"
// or "@" could carry a command or a file to programs such as nvim, less and
// curl (refused:option_arg). It returns "" when argv may start.
func RefuseArgs(argv []string, lits []bool) string {
	for i, a := range argv {
		if i < len(lits) && lits[i] {
			continue // written by the rule's author
		}
		switch {
		case strings.HasPrefix(a, "-"):
			return "refused:dash_arg"
		case strings.HasPrefix(a, "+"), strings.HasPrefix(a, "@"):
			return "refused:option_arg"
		}
	}
	return ""
}

// Start starts the program of a run decision and returns the audit result:
// started, refused:dash_arg, refused:option_arg or refused:run_failed (see
// RefuseArgs).
func (s *Starter) Start(d rules.Decision) string {
	argv, _ := d.Args["argv"].([]string)
	show, _ := d.Args["show"].(string)
	if len(argv) == 0 {
		return "refused:run_failed"
	}
	if why := RefuseArgs(argv, d.Rule.ArgvLit); why != "" {
		return why
	}
	s.mu.Lock()
	id := s.nextID()
	s.mu.Unlock()
	if err := Write(s.Dir, id, File{Argv: argv, Cwd: d.Pane.CWD, Show: show, State: "starting"}); err != nil {
		return "refused:run_failed"
	}
	var err error
	if show == "background" {
		err = s.startWindow(id)
	} else {
		err = s.Add(popup.Request{Kind: "run", Target: "last_used", SourceWindow: d.Pane.Window, SourcePane: d.Pane.ID,
			Payload: popup.Payload{RunID: int(id)}, Rule: d.Rule.Name, Project: d.Pane.Project})
	}
	if err != nil {
		_ = os.Remove(Path(s.Dir, id))
		return "refused:run_failed"
	}
	return "started"
}

// Exec is the body of `litty run-exec`: it runs the program of run file id
// in the recorded folder, records the exit code, prints
// "exited <code> – press Enter", waits for Enter on in, and deletes the run
// file. The program's stdin, stdout and stderr are in, out and errw.
// TYPESAFE_API_KEY is removed from its environment. A start failure counts as
// exit 127, a death by signal as 128+signal.
func Exec(dir string, id int64, in io.Reader, out, errw io.Writer) error {
	f, err := Read(dir, id)
	if err != nil {
		return err
	}
	f.State = "running"
	if err := Write(dir, id, f); err != nil {
		return err
	}
	if len(f.Argv) == 0 {
		return errors.New("run file has no argv")
	}
	cmd := exec.Command(f.Argv[0], f.Argv[1:]...)
	cmd.Dir = f.Cwd // never passed to tmux, so #(...) in it is inert
	cmd.Env = withoutKey(os.Environ(), "TYPESAFE_API_KEY")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errw
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		switch {
		case errors.As(err, &ee) && ee.ExitCode() >= 0:
			code = ee.ExitCode()
		case errors.As(err, &ee):
			code = 128 + int(ee.Sys().(syscall.WaitStatus).Signal())
		default:
			fmt.Fprintf(errw, "litty: cannot run %s: %v\r\n", f.Argv[0], err)
			code = 127
		}
	}
	f.State, f.Exit = "exited", &code
	if err := Write(dir, id, f); err != nil {
		return err
	}
	fmt.Fprintf(out, "exited %d – press Enter\r\n", code)
	_, _ = bufio.NewReader(in).ReadString('\n') // EOF also ends the wait
	return os.Remove(Path(dir, id))
}

// withoutKey drops NAME=... entries from an environment.
func withoutKey(env []string, name string) []string {
	var out []string
	for _, e := range env {
		if !strings.HasPrefix(e, name+"=") {
			out = append(out, e)
		}
	}
	return out
}

// ExecReq is the popup body: it creates the request's .started marker first
// (file 14), then runs the run file named by the request's run_id.
func ExecReq(dir string, reqID int64, in io.Reader, out, errw io.Writer) error {
	if err := popup.MarkStarted(dir, reqID); err != nil {
		return err
	}
	r, err := popup.Load(dir, reqID)
	if err != nil {
		return err
	}
	return Exec(dir, int64(r.Payload.RunID), in, out, errw)
}

// ParseArgs parses `run-exec --req <id>` or `run-exec --window <id>`.
func ParseArgs(args []string) (req, window int64, err error) {
	fs := flag.NewFlagSet("run-exec", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Int64Var(&req, "req", 0, "")
	fs.Int64Var(&window, "window", 0, "")
	if err = fs.Parse(args); err == nil && (fs.NArg() > 0 || (req > 0) == (window > 0) || req < 0 || window < 0) {
		err = errors.New("usage: litty run-exec --req <id> | --window <id>")
	}
	if err != nil {
		return 0, 0, err
	}
	return req, window, nil
}

// Main is `litty run-exec`: a popup or window body, so it always returns 0
// and logs its errors (design file 14).
func Main(args []string) int {
	req, window, err := ParseArgs(args)
	if err == nil {
		var dir string
		if dir, err = popup.BodyDir(); err == nil {
			if req > 0 {
				err = ExecReq(dir, req, os.Stdin, os.Stdout, os.Stderr)
			} else {
				err = Exec(dir, window, os.Stdin, os.Stdout, os.Stderr)
			}
		}
	}
	if err != nil {
		popup.Log("run-exec: %v", err)
	}
	return 0
}

// Programs is `litty programs`: it lists the _litty windows named
// litty-<id> that have a run file (other windows are ignored), reads a number
// from in and switches client to that window, which closes the popup. "q" or
// the end of input quits.
func Programs(dir, client string, run func(args ...string) (string, error), in io.Reader, out io.Writer) error {
	if client == "" {
		return errors.New("LITTY_CLIENT is not set: start it from the litty key table")
	}
	type prog struct {
		name string
		f    File
	}
	var progs []prog
	if names, err := run("list-windows", "-t", "="+LittySession, "-F", "#{window_name}"); err == nil {
		for _, name := range strings.Split(strings.TrimSuffix(names, "\n"), "\n") {
			id, err := strconv.ParseInt(strings.TrimPrefix(name, "litty-"), 10, 64)
			if f, rerr := Read(dir, id); strings.HasPrefix(name, "litty-") && err == nil && rerr == nil {
				progs = append(progs, prog{name, f})
			}
		}
	}
	if len(progs) == 0 {
		fmt.Fprintln(out, "no programs")
		return nil
	}
	for i, p := range progs {
		fmt.Fprintf(out, "%d) %s [%s]\n", i+1, strings.Join(p.f.Argv, " "), p.f.State)
	}
	// Keys are read one at a time: the popup's terminal is in raw mode, so q
	// and Esc close it at once and the digits are echoed here.
	br := bufio.NewReader(in)
	var num strings.Builder
	bad := false
	fmt.Fprint(out, "number (q quits): ")
	for {
		c, err := br.ReadByte()
		switch {
		case err != nil, c == 'q', c == 0x1b, c == 0x03, c == 0x04:
			return nil
		case c >= '0' && c <= '9':
			num.WriteByte(c)
			fmt.Fprintf(out, "%c", c)
		case c == 0x7f || c == '\b':
			if s := num.String(); s != "" {
				num.Reset()
				num.WriteString(s[:len(s)-1])
				fmt.Fprint(out, "\b \b")
			}
		case c == '\n' || c == '\r':
			fmt.Fprintln(out)
			n, err := strconv.Atoi(num.String())
			if bad || err != nil || n < 1 || n > len(progs) {
				fmt.Fprintln(out, "not a number from the list")
				num.Reset()
				bad = false
				fmt.Fprint(out, "number (q quits): ")
				continue
			}
			_, err = run("switch-client", "-c", client, "-t", "="+LittySession+":"+progs[n-1].name)
			return err
		default:
			bad = true
		}
	}
}

// crlf writes "\n" as "\r\n": a raw-mode terminal does not return the cursor itself.
type crlf struct{ w io.Writer }

func (c crlf) Write(p []byte) (int, error) {
	_, err := c.w.Write(bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n")))
	return len(p), err
}

// ProgramsMain is the `programs` subcommand; the key binding passes the
// client in LITTY_CLIENT (file 20). An error stays on screen until Enter.
func ProgramsMain(args []string) int {
	dir, err := popup.BodyDir()
	if err == nil && len(args) > 0 {
		err = errors.New("usage: litty programs")
	}
	if err == nil {
		err = func() error {
			out := io.Writer(os.Stdout)
			if st, merr := term.MakeRaw(os.Stdin.Fd()); merr == nil {
				defer func() { _ = term.Restore(os.Stdin.Fd(), st) }() // before "press Enter" below
				out = crlf{os.Stdout}
			}
			return Programs(dir, os.Getenv("LITTY_CLIENT"), tmux.Run, os.Stdin, out)
		}()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "litty programs:", err)
		fmt.Fprint(os.Stderr, "press Enter")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		return 1
	}
	return 0
}
