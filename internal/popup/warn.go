package popup

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"litty/internal/config"
	"litty/internal/tmux"
)

// IgnoreKeys is the warning popup's key-ignore time: a key the person was
// typing when the popup opened must not dismiss it.
const IgnoreKeys = 500 * time.Millisecond

// Term is the terminal and tmux side of a popup body; tests replace it.
type Term struct {
	In      io.Reader
	Out     io.Writer
	MakeRaw func() (restore func(), err error)
	Run     func(args ...string) (string, error)
	Ignore  time.Duration
	Width   int // the popup's inner width in cells; 0 leaves the text unwrapped
}

var paneRe = regexp.MustCompile(`^%[0-9]+$`)

// printable replaces control characters, so request text cannot drive the
// terminal, and writes newlines as CR LF for raw mode.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString("\r\n")
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// RunWarn is `litty warn [--plain] --req <id>`: it shows the request's text,
// ignores input for t.Ignore, then closes on Esc or q (any key when plain).
// A warning then switches the client to the source pane. EOF on input ends
// the body without switching.
func RunWarn(dir string, id int64, plain bool, t Term) error {
	if err := MarkStarted(dir, id); err != nil {
		return err
	}
	r, err := Load(dir, id)
	if err != nil {
		return err
	}
	restore, err := t.MakeRaw()
	if err != nil {
		return err
	}
	defer restore()

	text := r.Payload.Text
	if t.Width > 0 { // wrap as Size assumed: the inner width less indent and right pad
		text = strings.Join(wrap(text, t.Width-indent-rightPad), "\n")
	}
	fmt.Fprintf(t.Out, "\r\n  %s\r\n\r\n  (%s)\r\n", strings.ReplaceAll(printable(text), "\r\n", "\r\n  "), hintFor(plain))

	keys := make(chan []byte)
	go func() {
		defer close(keys)
		for {
			buf := make([]byte, 64)
			n, err := t.In.Read(buf)
			if n > 0 {
				keys <- buf[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	open := time.Now().Add(t.Ignore)
	for k := range keys {
		if time.Now().Before(open) {
			continue // discarded
		}
		// A whole read of exactly Esc or q: an arrow key starts with Esc too.
		if plain || string(k) == "\x1b" || string(k) == "q" {
			if !plain && paneRe.MatchString(r.SourcePane) && r.Client != "" {
				_, _ = t.Run("switch-client", "-c", r.Client, "-t", r.SourcePane)
				_, _ = t.Run("select-pane", "-t", r.SourcePane)
			}
			return nil
		}
	}
	return nil
}

// Log appends a line to STATEDIR/daemon.log. Bodies log here and exit 0.
func Log(format string, args ...any) {
	f, err := os.OpenFile(filepath.Join(config.StateDir(), "daemon.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s litty body: %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

// BodyDir is SRUNDIR as seen from inside a popup (the popup inherits $TMUX).
func BodyDir() (string, error) {
	sock, err := tmux.SocketPath()
	if err != nil {
		return "", err
	}
	return config.ServerRunDir(sock), nil
}

// ParseReq parses `--req <id>` (and --plain when allowPlain) of a body.
func ParseReq(name string, args []string, allowPlain bool) (id int64, plain bool, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Int64Var(&id, "req", 0, "")
	if allowPlain {
		fs.BoolVar(&plain, "plain", false, "")
	}
	if err = fs.Parse(args); err == nil && (id <= 0 || fs.NArg() > 0) {
		err = fmt.Errorf("usage: litty %s --req <id>", name)
	}
	return
}

// WarnMain is the `warn` subcommand. It always returns 0 (design file 14).
func WarnMain(args []string) int {
	id, plain, err := ParseReq("warn", args, true)
	if err != nil {
		Log("warn: %v", err)
		return 0
	}
	dir, err := BodyDir()
	if err != nil {
		Log("warn: %v", err)
		return 0
	}
	width, _, _ := term.GetSize(os.Stdout.Fd())
	t := Term{
		Width: width,
		In:    os.Stdin, Out: os.Stdout, Run: tmux.Run, Ignore: IgnoreKeys,
		MakeRaw: func() (func(), error) {
			st, err := term.MakeRaw(os.Stdin.Fd())
			if err != nil {
				return nil, err
			}
			return func() { _ = term.Restore(os.Stdin.Fd(), st) }, nil
		},
	}
	if err := RunWarn(dir, id, plain, t); err != nil {
		Log("warn %d: %v", id, err)
	}
	return 0
}
