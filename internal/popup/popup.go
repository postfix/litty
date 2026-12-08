// Package popup is the daemon's popup queue and the bodies that run inside a
// popup. A request is a file in SRUNDIR/req; the daemon shows the oldest
// fitting request on a client with `display-popup`, and the body (`litty warn` or
// `litty run-exec`) creates <id>.started as its first action, which is the
// only reliable sign that the popup opened.
package popup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"litty/internal/audit"
	"litty/internal/tmux"
)

// Fixed values of the design's table.
const (
	MaxQueue = 50
	Expiry   = 30 * time.Minute
)

// bodies maps a request kind to the fixed body words of the popup command.
var bodies = map[string]string{"warn": "warn", "popup": "warn --plain", "run": "run-exec"}

// Payload is the kind-specific part of a request.
type Payload struct {
	Text  string `json:"text,omitempty"`
	RunID int    `json:"run_id,omitempty"`
}

// Request is the request file. Rule and Project are additions to the design's
// JSON: the audit lines of a dropped or expired request name them.
type Request struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"` // warn | popup | run
	Created      time.Time `json:"created"`
	Target       string    `json:"target"` // last_used | source
	SourceWindow string    `json:"source_window"`
	SourcePane   string    `json:"source_pane"`
	Flag         bool      `json:"flag"`
	Client       string    `json:"client"`
	Payload      Payload   `json:"payload"`
	Rule         string    `json:"rule,omitempty"`
	Project      string    `json:"project,omitempty"`
}

// Queue is the in-memory popup queue of one daemon. Its function fields are
// the tmux operations it uses; New sets the real ones and tests replace them.
type Queue struct {
	Dir string // SRUNDIR
	Bin string // the daemon's own path, substituted for @LITTY@

	Clients func() ([]tmux.ClientInfo, error)
	// Popup opens a popup of w x h cells (0, 0: the full client).
	Popup      func(client, cmd string, w, h int) (wait func() error, err error)
	Run        func(args ...string) (string, error)
	Facts      func(pane string) (tmux.Facts, error)
	IgnoreBell func(pane string) // the pane's owning control client; may be nil
	Audit      func(audit.Entry)
	// Cleanup is called for each request dropped or expired, so the daemon
	// can delete a run request's run file (file 16).
	Cleanup func(Request)
	Now     func() time.Time

	dmu     sync.Mutex // one deliver at a time
	mu      sync.Mutex // guards the fields below
	pending []Request  // oldest first
	showing map[string]Request
	skipped map[string]bool
	flagged map[string]bool // windows whose @litty_attention this queue set
	lastID  int64
	wg      sync.WaitGroup
}

// New returns a Queue that uses the real tmux.
func New(dir, bin string) *Queue {
	return &Queue{
		Dir: dir, Bin: bin,
		Clients: tmux.Clients,
		Popup: func(client, cmd string, w, h int) (func() error, error) {
			c, err := tmux.Popup(client, cmd, w, h)
			if err != nil {
				return nil, err
			}
			return c.Wait, nil
		},
		Run:     tmux.Run,
		Facts:   tmux.PaneFacts,
		Audit:   func(e audit.Entry) { _ = audit.Write(e) },
		Now:     time.Now,
		showing: map[string]Request{}, skipped: map[string]bool{}, flagged: map[string]bool{},
	}
}

func (q *Queue) reqDir() string { return filepath.Join(q.Dir, "req") }

func (q *Queue) file(id int64, ext string) string {
	return filepath.Join(q.reqDir(), strconv.FormatInt(id, 10)+ext)
}

// writeRequest writes the request file atomically (new file, then rename).
func (q *Queue) writeRequest(r Request) error {
	if err := os.MkdirAll(q.reqDir(), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(q.reqDir(), ".new-*")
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
	return os.Rename(tmp.Name(), q.file(r.ID, ".json"))
}

func (q *Queue) removeFiles(id int64) {
	_ = os.Remove(q.file(id, ".json"))
	_ = os.Remove(q.file(id, ".started"))
}

func (q *Queue) audit(r Request, result string) {
	if q.Audit != nil {
		q.Audit(audit.Entry{Time: q.Now(), Rule: r.Rule, Pane: r.SourcePane, Project: r.Project, Action: r.Kind, Result: result})
	}
}

// discard removes a request that will not be shown.
func (q *Queue) discard(r Request, result string) {
	q.removeFiles(r.ID)
	q.audit(r, result)
	if q.Cleanup != nil {
		q.Cleanup(r)
	}
}

// Add queues a request: it assigns ID and Created, writes the request file,
// drops the oldest request when the queue is full, raises the attention flag
// when r.Flag is set, and delivers.
func (q *Queue) Add(r Request) error {
	if _, ok := bodies[r.Kind]; !ok {
		return fmt.Errorf("popup: unknown kind %q", r.Kind)
	}
	if r.Target != "last_used" && r.Target != "source" {
		return fmt.Errorf("popup: unknown target %q", r.Target)
	}
	now := q.Now()
	q.mu.Lock()
	r.ID = now.UnixNano()
	if r.ID <= q.lastID {
		r.ID = q.lastID + 1 // ids are unique even within one clock tick
	}
	q.lastID = r.ID
	r.Created = now
	r.Client = ""
	if err := q.writeRequest(r); err != nil {
		q.mu.Unlock()
		return err
	}
	var dropped []Request
	q.pending = append(q.pending, r)
	for len(q.pending) > MaxQueue {
		dropped = append(dropped, q.pending[0])
		q.pending = q.pending[1:]
	}
	if r.Flag && r.SourceWindow != "" {
		q.flagged[r.SourceWindow] = true
	}
	q.mu.Unlock()
	for _, d := range dropped {
		q.discard(d, "dropped")
	}
	if r.Flag {
		q.raiseFlag(r)
	}
	q.deliver(false)
	return nil
}

// raiseFlag marks the source window and rings the bell on the source pane,
// telling the owning control client first so it does not mistake the BEL for
// program output. The bell sets window_bell_flag only for a window that is
// not its session's current window (spike 8).
func (q *Queue) raiseFlag(r Request) {
	if r.SourceWindow != "" {
		_, _ = q.Run("set-option", "-w", "-t", r.SourceWindow, "@litty_attention", "1")
	}
	if r.SourcePane == "" {
		return
	}
	f, err := q.Facts(r.SourcePane)
	if err != nil {
		return
	}
	if q.IgnoreBell != nil {
		q.IgnoreBell(r.SourcePane)
	}
	// Write-only, and never becoming this process's controlling terminal.
	tty, err := os.OpenFile(f.TTY, os.O_WRONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	_, _ = tty.Write([]byte{7})
	tty.Close()
}

// Deliver is called on a tick and on %session-window-changed and
// %client-session-changed: it forgets which clients showed nothing, then
// delivers. (Delivery after Add and after a popup ends keeps that memory, so
// a client that showed nothing is not retried in a loop.)
func (q *Queue) Deliver() { q.deliver(true) }

func (q *Queue) deliver(clearSkips bool) {
	q.dmu.Lock()
	defer q.dmu.Unlock()
	q.mu.Lock()
	if clearSkips {
		q.skipped = map[string]bool{}
	}
	var expired []Request
	kept := q.pending[:0:0]
	for _, r := range q.pending {
		if q.Now().Sub(r.Created) > Expiry {
			expired = append(expired, r)
		} else {
			kept = append(kept, r)
		}
	}
	q.pending = kept
	q.mu.Unlock()
	for _, r := range expired {
		q.discard(r, "expired")
	}

	if clients, err := q.Clients(); err == nil && len(clients) > 0 {
		q.assign(clients)
	}
	q.clearAttention()
}

// assign shows one request on each free client, per design file 14 step 2.
func (q *Queue) assign(clients []tmux.ClientInfo) {
	var best *tmux.ClientInfo // the client with the largest client_activity
	for i := range clients {
		c := &clients[i]
		if c.Session == "_litty" {
			continue
		}
		if best == nil || c.Activity > best.Activity {
			best = c
		}
	}
	for _, c := range clients {
		if c.Session == "_litty" {
			continue
		}
		q.mu.Lock()
		_, busy := q.showing[c.Name]
		if busy || q.skipped[c.Name] {
			q.mu.Unlock()
			continue
		}
		idx := -1
		for i, r := range q.pending {
			if r.Target == "source" && r.SourceWindow == c.Window {
				idx = i
				break
			}
		}
		if idx < 0 && best != nil && best.Name == c.Name {
			for i, r := range q.pending {
				if r.Target == "last_used" {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			q.mu.Unlock()
			continue
		}
		r := q.pending[idx]
		q.pending = append(q.pending[:idx:idx], q.pending[idx+1:]...)
		q.showing[c.Name] = r
		q.mu.Unlock()
		q.show(c, r)
	}
}

// show names the client in the request file, starts the popup and waits for
// it in a goroutine.
func (q *Queue) show(c tmux.ClientInfo, r Request) {
	client := c.Name
	r.Client = client
	err := q.writeRequest(r)
	var wait func() error
	if err == nil {
		// Only the fixed body words and the decimal ID reach the command.
		// A warn or popup is sized to its text; a run keeps the full client.
		w, h := 0, 0
		if r.Kind != "run" {
			w, h = Size(r.Payload.Text, r.Kind == "popup", c.Width, c.Height)
		}
		wait, err = q.Popup(client, fmt.Sprintf("%s %s --req %d", q.Bin, bodies[r.Kind], r.ID), w, h)
	}
	if err != nil {
		q.requeue(client, r, false)
		return
	}
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		_ = wait() // exit 129 (client detached) and 0 both end the popup
		_, serr := os.Stat(q.file(r.ID, ".started"))
		q.requeue(client, r, serr == nil)
		q.deliver(false)
	}()
}

// requeue ends a client's popup: a request whose body ran is finished and its
// files deleted; otherwise the popup never opened (the client already had an
// overlay, or it detached) and the request returns to the front of the queue
// while that client is skipped.
func (q *Queue) requeue(client string, r Request, ran bool) {
	q.mu.Lock()
	delete(q.showing, client)
	if !ran {
		q.pending = append([]Request{r}, q.pending...)
		q.skipped[client] = true
	}
	q.mu.Unlock()
	if ran {
		q.removeFiles(r.ID)
	}
}

// clearAttention unsets @litty_attention on each window this queue flagged
// that has no queued or showing request.
func (q *Queue) clearAttention() {
	q.mu.Lock()
	var clear []string
	for w := range q.flagged {
		used := false
		for _, r := range q.pending {
			used = used || r.SourceWindow == w
		}
		for _, r := range q.showing {
			used = used || r.SourceWindow == w
		}
		if !used {
			clear = append(clear, w)
			delete(q.flagged, w)
		}
	}
	q.mu.Unlock()
	for _, w := range clear {
		_, _ = q.Run("set-option", "-wu", "-t", w, "@litty_attention")
	}
}

// Wait blocks until every popup this queue started has ended (tests, shutdown).
func (q *Queue) Wait() { q.wg.Wait() }

// Pending is the number of requests waiting to be shown.
func (q *Queue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending)
}

// ---- bodies ---------------------------------------------------------------

// Load reads request id from SRUNDIR dir.
func Load(dir string, id int64) (Request, error) {
	var r Request
	b, err := os.ReadFile(filepath.Join(dir, "req", strconv.FormatInt(id, 10)+".json"))
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	return r, err
}

// MarkStarted creates <id>.started: the first action of every body.
func MarkStarted(dir string, id int64) error {
	if err := os.MkdirAll(filepath.Join(dir, "req"), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "req", strconv.FormatInt(id, 10)+".started"), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}
