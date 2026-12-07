package tmux

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Block is the reply to one control-mode command.
type Block struct {
	Lines []string
	Err   error // non-nil for %error blocks and when the connection closed first
}

// Event is a control-mode notification other than pane output.
//
// Names are the tmux notification names, plus two derived from
// %subscription-changed of the litty-pane subscription: "pane-facts" (Pane,
// PID, SessionID, WindowID, Command and Path are set) and "pane-facts-invalid"
// (the value was malformed: only Pane is set, and the caller re-reads the
// facts with PaneFacts). A "layout-change" carries Args [window-id,
// window-layout, visible-layout].
type Event struct {
	Name string   // notification name without the leading %
	Args []string // whitespace-separated arguments

	Pane, SessionID, WindowID, Command, Path string
	PID                                      int
}

// bellWindow is how long after IgnoreBell a BEL-only payload is dropped.
const bellWindow = time.Second

// Handler receives what the reader goroutine parses. Both callbacks run on
// the reader goroutine, so they must not block on anything slow.
type Handler struct {
	Output func(pane string, data []byte)
	Event  func(Event)
}

// Client is one control-mode connection.
type Client struct {
	session string
	h       Handler
	now     func() time.Time
	w       io.WriteCloser
	proc    *exec.Cmd

	mu      sync.Mutex // guards pending, closed and writes, so FIFO order matches write order
	closed  bool       // the reader ended: no reply can arrive any more
	pending []pendingCmd
	bells   map[string]time.Time // pane -> when the engine wrote its BEL

	ready chan struct{}
	done  chan struct{}
}

type pendingCmd struct {
	ch    chan Block
	lines func() int
}

func newClient(r io.Reader, w io.WriteCloser, session string, h Handler, now func() time.Time) *Client {
	c := &Client{session: session, h: h, now: now, w: w,
		bells: map[string]time.Time{}, ready: make(chan struct{}), done: make(chan struct{})}
	go c.read(bufio.NewReader(r))
	return c
}

// Ready is closed once the litty-ready reply has arrived.
func (c *Client) Ready() <-chan struct{} { return c.ready }

// Done is closed when the connection ends.
func (c *Client) Done() <-chan struct{} { return c.done }

// IgnoreBell records that the engine just wrote a BEL to the pane: a payload
// of exactly one BEL arriving within bellWindow is dropped, not fed.
func (c *Client) IgnoreBell(pane string) {
	c.mu.Lock()
	c.bells[pane] = c.now()
	c.mu.Unlock()
}

// Send writes one command and returns its reply block. If lines is not nil,
// the reader calls it when the block's %begin arrives and takes exactly that
// many lines as data, whatever they contain, so a pane row cannot forge an
// %end.
func (c *Client) Send(cmd string, lines func() int) <-chan Block {
	ch := make(chan Block, 1)
	if strings.ContainsAny(cmd, "\n\r") {
		ch <- Block{Err: errors.New("tmux: command contains a line break")}
		return ch
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		ch <- Block{Err: io.EOF}
		return ch
	}
	c.pending = append(c.pending, pendingCmd{ch, lines})
	if _, err := io.WriteString(c.w, cmd+"\n"); err != nil {
		c.pending = c.pending[:len(c.pending)-1]
		ch <- Block{Err: err}
	}
	return ch
}

func (c *Client) popPending() (pendingCmd, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return pendingCmd{}, false
	}
	p := c.pending[0]
	c.pending = c.pending[1:]
	return p, true
}

func (c *Client) read(r *bufio.Reader) {
	defer close(c.done)
	defer c.failPending(io.EOF)
	// However the reader ends (EOF, or a framing error that left the stream
	// untrustworthy), closing our input makes the tmux process behind it exit
	// instead of staying attached.
	defer c.w.Close()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "%begin "):
			if !c.readBlock(r, strings.HasSuffix(line, " 0")) {
				return
			}
		case strings.HasPrefix(line, "%output "):
			rest := line[len("%output "):]
			pane, data, ok := strings.Cut(rest, " ")
			if ok {
				c.output(pane, data)
			}
		case strings.HasPrefix(line, "%extended-output "):
			rest := line[len("%extended-output "):]
			pane, _, _ := strings.Cut(rest, " ")
			if _, data, ok := strings.Cut(rest, " : "); ok {
				c.output(pane, data)
			}
		case strings.HasPrefix(line, "%"):
			c.notify(line)
		}
	}
}

func (c *Client) failPending(err error) {
	c.mu.Lock()
	c.closed = true
	p := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, x := range p {
		x.ch <- Block{Err: err}
	}
}

func (c *Client) output(pane, escaped string) {
	data := unescape(escaped)
	if len(data) == 1 && data[0] == '\a' {
		c.mu.Lock()
		t, ok := c.bells[pane]
		if ok && c.now().Sub(t) <= bellWindow {
			c.mu.Unlock()
			return
		}
		delete(c.bells, pane)
		c.mu.Unlock()
	}
	if c.h.Output != nil {
		c.h.Output(pane, data)
	}
}

func (c *Client) emit(e Event) {
	if c.h.Event != nil {
		c.h.Event(e)
	}
}

// notify parses a non-output notification line.
func (c *Client) notify(line string) {
	if strings.HasPrefix(line, "%subscription-changed ") {
		c.subscription(line[len("%subscription-changed "):])
		return
	}
	f := strings.Fields(line)
	name, args := f[0][1:], f[1:]
	switch name {
	case "layout-change":
		// %layout-change window-id window-layout visible-layout flags
		if len(args) < 3 {
			return
		}
		args = args[:3]
	case "pause", "continue", "window-add", "window-close", "unlinked-window-close", "sessions-changed",
		"session-window-changed", "client-session-changed", "session-changed", "exit":
	default:
		return
	}
	c.emit(Event{Name: name, Args: args})
}

// subscription handles %subscription-changed name session window index pane ... : value.
func (c *Client) subscription(rest string) {
	head, value, ok := strings.Cut(rest, " : ")
	f := strings.Fields(head)
	if !ok || len(f) < 5 || f[0] != "litty-pane" {
		return
	}
	pane := f[4]
	v := strings.Split(value, "\t")
	pid, err := strconv.Atoi(v[0])
	if len(v) != 5 || err != nil || pid <= 0 || !isID(v[1], '$') || !isID(v[2], '@') {
		c.emit(Event{Name: "pane-facts-invalid", Pane: pane})
		return
	}
	c.emit(Event{Name: "pane-facts", Pane: pane, PID: pid, SessionID: v[1], WindowID: v[2], Command: v[3], Path: v[4]})
}

// isID reports whether s is a tmux ID: prefix followed by digits.
func isID(s string, prefix byte) bool {
	if len(s) < 2 || s[0] != prefix {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// readBlock reads the data of one %begin block (the %begin line is consumed)
// and delivers it. It returns false at EOF.
func (c *Client) readBlock(r *bufio.Reader, serverMade bool) bool {
	var p pendingCmd
	matched := false
	select {
	case <-c.ready:
		// Blocks with flags 0 were not produced by a command of ours (the
		// attach itself sends one): they answer nothing.
		if !serverMade {
			p, matched = c.popPending()
		}
	default: // before litty-ready the block belongs to the attach
	}
	// A block cut short by the end of the stream still answers its command.
	answered := false
	defer func() {
		if matched && !answered {
			p.ch <- Block{Err: io.EOF}
		}
	}()
	var data []string
	counted := matched && p.lines != nil
	if counted {
		for n := p.lines(); n > 0; n-- {
			line, err := r.ReadString('\n')
			if err != nil {
				return false
			}
			data = append(data, strings.TrimRight(line, "\r\n"))
		}
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return false
		}
		line = strings.TrimRight(line, "\r\n")
		isEnd := strings.HasPrefix(line, "%end ")
		isErr := strings.HasPrefix(line, "%error ")
		if counted && !isEnd && !isErr {
			// More lines than announced: the framing is lost, so the
			// connection cannot be trusted any more. The caller reconnects.
			answered = true
			p.ch <- Block{Err: errFraming}
			return false
		}
		if !isEnd && !isErr {
			data = append(data, line)
			continue
		}
		var berr error
		if isErr {
			berr = errors.New(strings.Join(data, "\n"))
		}
		if matched {
			answered = true
			p.ch <- Block{Lines: data, Err: berr}
		} else if !serverMade && berr == nil && len(data) == 1 && data[0] == "litty-ready" {
			close(c.ready)
		}
		return true
	}
}

var errFraming = errors.New("tmux: control block longer than announced")

// unescape decodes tmux's octal escapes (\ooo).
func unescape(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOct(s[i+1]) && isOct(s[i+2]) && isOct(s[i+3]) {
			out = append(out, (s[i+1]-'0')<<6|(s[i+2]-'0')<<3|(s[i+3]-'0'))
			i += 3
			continue
		}
		out = append(out, s[i])
	}
	return out
}

func isOct(b byte) bool { return b >= '0' && b <= '7' }

var sessionRe = regexp.MustCompile(`^\$[0-9]+$`)

func openCommand(session string) *exec.Cmd {
	// -E: attaching must not apply update-environment, which would rewrite the
	// session's DISPLAY, SSH_AUTH_SOCK and similar variables from our own.
	return command("-C", "attach", "-E", "-f", "ignore-size,pause-after=10", "-t", session)
}

// paneSubscription is the refresh-client -B argument: pid, session, window and
// two sanitized text fields, tab separated. The text fields only detect
// changes; exact values come from PaneFacts.
const paneSubscription = "litty-pane:%*:#{pane_pid}\t#{session_id}\t#{window_id}\t#{s/[^ -~]/?/:pane_current_command}\t#{s/[^ -~]/?/:pane_current_path}"

// Open starts a control client attached to one session ("$N") and subscribes
// to pane facts. It returns once tmux has answered litty-ready.
func Open(sessionID string, h Handler) (*Client, error) {
	if !sessionRe.MatchString(sessionID) {
		return nil, fmt.Errorf("tmux: %q is not a session ID", sessionID)
	}
	cmd := openCommand(sessionID)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := newClient(out, in, sessionID, h, time.Now)
	c.proc = cmd
	// Wait only after the reader has seen EOF: Wait closes the stdout pipe.
	go func() { <-c.done; _ = cmd.Wait() }()
	if _, err := io.WriteString(in, "display-message -p litty-ready\n"); err != nil {
		c.Close()
		return nil, err
	}
	select {
	case <-c.ready:
	case <-c.done:
		return nil, errors.New("tmux: control client exited before it was ready")
	case <-time.After(5 * time.Second):
		c.Close()
		return nil, errors.New("tmux: control client not ready after 5s")
	}
	if b := <-c.Send("refresh-client -B '"+paneSubscription+"'", nil); b.Err != nil {
		c.Close()
		return nil, b.Err
	}
	return c, nil
}

// Session is the session ID this client was opened for.
func (c *Client) Session() string { return c.session }

// Close ends the connection: tmux sees EOF on stdin and exits.
func (c *Client) Close() {
	_ = c.w.Close()
	if c.proc != nil {
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			_ = c.proc.Process.Kill()
		}
	}
}
