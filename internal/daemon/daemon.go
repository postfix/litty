// Package daemon is the engine's long-running process: it holds one control
// client per tmux session, rebuilds each pane's screen from the output
// stream, arms panes once they are quiet, evaluates the rules on settled
// events and sends each decision through the gate, the popup queue or the
// program starter.
//
// Lock order: Daemon.mu, then pane.mu. A pane worker never takes Daemon.mu
// while it holds its pane lock.
package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"litty/internal/audit"
	"litty/internal/config"
	"litty/internal/gate"
	"litty/internal/jev"
	"litty/internal/popup"
	"litty/internal/rules"
	"litty/internal/run"
	"litty/internal/tmux"
)

// Fixed values of the design's table.
const (
	Settle      = 100 * time.Millisecond // quiet time after the last output
	SettleCap   = time.Second            // the longest an event waits for output to settle
	Tick        = 5 * time.Second        // idle tick
	ArmQuiet    = 5 * time.Second        // quiet time before a pane is armed
	ArmMax      = 15 * time.Second       // arm this long after the disarm, whatever the rows above do
	LockRetries = 5                      // daemon lock attempts
	LockGap     = 200 * time.Millisecond // between lock attempts
	SessionPoll = time.Second            // list-sessions poll while no control client is open
	ReopenGap   = 200 * time.Millisecond // least time between two session reconciliations
)

// litty is the name of the engine's own, ignored session.
const littySession = "_litty"

// paneListFormat is the one list-panes -a format of the start: the pane ID,
// the session name, and the subscription's five fields.
const paneListFormat = "#{pane_id}\t#{session_name}\t#{pane_pid}\t#{session_id}\t#{window_id}\t#{s/[^ -~]/?/:pane_current_command}\t#{s/[^ -~]/?/:pane_current_path}"

// Conn is one control-mode connection; *tmux.Client implements it.
type Conn interface {
	Send(cmd string, lines func() int) <-chan tmux.Block
	IgnoreBell(pane string)
	Session() string
	Done() <-chan struct{}
	Close()
}

// Sender runs a send decision through the gate; *gate.Gate implements it.
type Sender interface {
	Send(d rules.Decision) gate.Result
}

// Starter starts the program of a run decision and returns the audit result
// (started, refused:dash_arg, refused:option_arg, refused:run_failed); *run.Starter implements it.
type Starter interface {
	Start(d rules.Decision) string
}

// Daemon is one engine instance for one tmux server. New sets the real tmux
// operations and the fixed timings; tests replace them.
type Daemon struct {
	Bin      string // the daemon's own path, substituted for @LITTY@
	Socket   string // the tmux server's socket path
	SRunDir  string // SRUNDIR
	RulesDir string

	Eng     *rules.Engine
	Sender  Sender
	Queue   *popup.Queue
	Starter Starter   // starts the programs of `run` decisions
	Ask     rules.LLM // the model backend: Jev.LLM, set by wireJev
	Jev     *jev.Client
	Audit   func(audit.Entry)
	Log     func(string)

	Open      func(sessionID string, h tmux.Handler) (Conn, error)
	Run       func(args ...string) (string, error)
	PaneFacts func(pane string) (tmux.Facts, error)
	Clients   func() ([]tmux.ClientInfo, error)
	TPGID     func(pid int) int
	Command   func(pid int, raw string) string
	Project   func(cwd string) string
	Getenv    func(string) string
	Now       func() time.Time

	SettleTime, SettleCapTime, TickTime, ArmQuietTime, ArmMaxTime, PollTime, ReopenTime time.Duration

	mu      sync.Mutex // guards clients, panes, windows, started, stopped
	clients map[string]*client
	panes   map[string]*pane
	windows map[string]map[string]bool // window id -> pane ids
	started bool                       // the initial list-panes is done
	stopped bool
	ctx     context.Context
	cancel  context.CancelFunc
	recon   chan struct{}
	rmu     sync.Mutex // one reconcile at a time
	gone    chan struct{}
	goneOne sync.Once
	wg      sync.WaitGroup
}

// client is one control connection of the daemon.
type client struct {
	d       *Daemon
	session string
	ignored bool // the _litty session's client: attached, never read
	ready   chan struct{}
	conn    Conn // set before ready is closed
}

func (d *Daemon) logf(format string, args ...any) {
	if d.Log != nil {
		d.Log(fmt.Sprintf(format, args...))
	}
}

// Done is closed when the tmux server is gone.
func (d *Daemon) Done() <-chan struct{} { return d.gone }

type sessionInfo struct{ id, name string }

func (d *Daemon) listSessions() ([]sessionInfo, error) {
	out, err := d.Run("list-sessions", "-F", "#{session_id}\t#{session_name}")
	if err != nil {
		return nil, err
	}
	var res []sessionInfo
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		id, name, ok := strings.Cut(line, "\t")
		if ok && id != "" {
			res = append(res, sessionInfo{id, name})
		}
	}
	return res, nil
}

// Start runs the startup steps and returns when the daemon is watching: it
// clears the marks of a crashed predecessor, learns the panes, attaches a
// control client to every session and starts the session loop.
func (d *Daemon) Start() error {
	d.mu.Lock()
	d.clients, d.panes, d.windows = map[string]*client{}, map[string]*pane{}, map[string]map[string]bool{}
	d.recon = make(chan struct{}, 1)
	d.gone = make(chan struct{})
	d.ctx, d.cancel = context.WithCancel(context.Background())
	d.mu.Unlock()

	sessions, err := d.listSessions()
	if err != nil {
		d.serverGone() // no session list: the server is gone, which ends the daemon
		return nil
	}
	for _, s := range sessions {
		// A crash leaves the marks behind: clear them (file 19).
		_, _ = d.Run("set-option", "-t", s.id, "-u", "@litty_cc")
	}
	d.cleanup()
	d.checkUTF8()
	// A server without sessions (the snippet runs during config load) has no
	// panes yet, and list-panes -a fails there with "no current target": the
	// session loop attaches the first session once it appears.
	out := ""
	if len(sessions) > 0 {
		var err error
		if out, err = d.Run("list-panes", "-a", "-F", paneListFormat); err != nil {
			if _, gone := d.listSessions(); gone != nil {
				d.serverGone()
				return nil
			}
			return err
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 7 || f[1] == littySession {
			continue
		}
		d.addPane(f[0], f[4], false)
	}
	d.mu.Lock()
	d.started = true
	d.mu.Unlock()
	d.reconcile()
	d.wg.Add(2)
	go d.sessionLoop()
	go d.tickLoop()
	return nil
}

// Stop shuts the daemon down: it clears @litty_cc, closes the control
// clients and frees the panes. It is safe to call twice or without Start.
func (d *Daemon) Stop() {
	d.mu.Lock()
	if d.stopped || d.cancel == nil {
		d.stopped = true
		d.mu.Unlock()
		return
	}
	d.stopped = true
	d.cancel()
	clients := d.clients
	panes := d.panes
	d.clients, d.panes = map[string]*client{}, map[string]*pane{}
	d.mu.Unlock()
	for id := range clients {
		_, _ = d.Run("set-option", "-t", id, "-u", "@litty_cc")
	}
	for _, c := range clients {
		if conn := c.get(); conn != nil {
			conn.Close()
		}
	}
	d.wg.Wait()
	for _, p := range panes {
		p.free("daemon stopped")
	}
}

// tickLoop posts the idle tick to every armed pane and delivers popups.
func (d *Daemon) tickLoop() {
	defer d.wg.Done()
	t := time.NewTicker(d.TickTime)
	defer t.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return
		case <-t.C:
		}
		d.mu.Lock()
		panes := make([]*pane, 0, len(d.panes))
		for _, p := range d.panes {
			panes = append(panes, p)
		}
		d.mu.Unlock()
		for _, p := range panes {
			p.postTick()
		}
		d.checkUTF8()
		if d.Queue != nil {
			go d.Queue.Deliver()
		}
	}
}

// serverGone is called when list-sessions fails: the tmux server is gone.
func (d *Daemon) serverGone() {
	d.goneOne.Do(func() { close(d.gone) })
}

// get waits for the connection to be set.
func (c *client) get() Conn {
	select {
	case <-c.ready:
		return c.conn
	case <-time.After(5 * time.Second):
		return nil
	}
}

func (d *Daemon) requestReconcile() {
	select {
	case d.recon <- struct{}{}:
	default:
	}
}

// sessionLoop reconciles the control clients with the sessions: when asked
// (a notification, or a client that ended), and by polling while it has no
// client at all.
func (d *Daemon) sessionLoop() {
	defer d.wg.Done()
	for {
		d.mu.Lock()
		none := len(d.clients) == 0
		d.mu.Unlock()
		var poll <-chan time.Time
		if none {
			poll = time.After(d.PollTime)
		}
		select {
		case <-d.ctx.Done():
			return
		case <-d.recon:
		case <-poll:
		}
		d.reconcile()
		select {
		case <-d.ctx.Done():
			return
		case <-time.After(d.ReopenTime):
		}
	}
}

// reconcile opens a control client for each session that has none and drops
// the clients of sessions that are gone. A failing list-sessions means the
// tmux server is gone.
func (d *Daemon) reconcile() {
	d.rmu.Lock()
	defer d.rmu.Unlock()
	sessions, err := d.listSessions()
	if err != nil {
		d.serverGone()
		return
	}
	live := map[string]string{}
	for _, s := range sessions {
		live[s.id] = s.name
	}
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		return
	}
	var drop []*client
	for id, c := range d.clients {
		if _, ok := live[id]; !ok {
			drop = append(drop, c)
			delete(d.clients, id)
		}
	}
	var open []sessionInfo
	for _, s := range sessions {
		if d.clients[s.id] == nil {
			open = append(open, s)
		}
	}
	d.mu.Unlock()
	for _, c := range drop {
		if conn := c.get(); conn != nil {
			conn.Close()
		}
	}
	for _, s := range open {
		cl := &client{d: d, session: s.id, ignored: s.name == littySession, ready: make(chan struct{})}
		conn, err := d.Open(s.id, d.handler(cl))
		if err != nil {
			d.logf("attach to %s: %v", s.id, err)
			continue
		}
		cl.conn = conn
		close(cl.ready)
		d.mu.Lock()
		if d.stopped {
			d.mu.Unlock()
			conn.Close()
			return
		}
		d.clients[s.id] = cl
		d.mu.Unlock()
		_, _ = d.Run("set-option", "-t", s.id, "@litty_cc", "1")
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			<-conn.Done()
			d.clientDone(cl)
		}()
	}
}

// clientDone runs when a control connection ends: its panes pass to another
// client that reports them, and the session loop is asked to reopen it.
func (d *Daemon) clientDone(cl *client) {
	d.mu.Lock()
	if d.clients[cl.session] == cl {
		delete(d.clients, cl.session)
	}
	stopped := d.stopped
	panes := make([]*pane, 0, len(d.panes))
	for _, p := range d.panes {
		panes = append(panes, p)
	}
	d.mu.Unlock()
	if stopped {
		return
	}
	for _, p := range panes {
		p.dropClient(cl)
	}
	d.requestReconcile()
}

// handler returns the reader callbacks of one client. They run on its reader
// goroutine and so only take locks and set flags.
func (d *Daemon) handler(cl *client) tmux.Handler {
	return tmux.Handler{
		Output: func(id string, data []byte) {
			if cl.ignored {
				return
			}
			if p := d.pane(id); p != nil {
				p.output(cl, data)
			}
		},
		Event: func(e tmux.Event) { d.event(cl, e) },
	}
}

func (d *Daemon) pane(id string) *pane {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.panes[id]
}

// event handles one notification of a client's reader.
func (d *Daemon) event(cl *client, e tmux.Event) {
	switch e.Name {
	case "sessions-changed":
		d.requestReconcile()
		return
	case "session-changed":
		// Something ran switch-client on this client (tmux-resurrect does):
		// close it, and the session loop opens a new one to its own session.
		if len(e.Args) > 0 && e.Args[0] != cl.session {
			go func() {
				if conn := cl.get(); conn != nil {
					conn.Close()
				}
			}()
		}
		return
	case "session-window-changed", "client-session-changed":
		if d.Queue != nil {
			go d.Queue.Deliver()
		}
		return
	}
	if cl.ignored {
		return
	}
	switch e.Name {
	case "layout-change":
		d.layoutChange(cl, e)
	case "window-close":
		if len(e.Args) > 0 {
			d.windowClose(e.Args[0])
		}
	case "unlinked-window-close":
		// kill-session sends this, not %window-close. The window may still be
		// linked into another session, so ask tmux before freeing its panes.
		if len(e.Args) > 0 {
			go d.windowUnlinked(e.Args[0])
		}
	case "pane-facts", "pane-facts-invalid":
		d.paneFacts(cl, e)
	case "pause":
		if len(e.Args) > 0 {
			if p := d.pane(e.Args[0]); p != nil {
				p.requestSeed(cl)
			}
		}
	}
}

// addPane returns the pane with this ID, creating it if it is new. fresh
// marks a pane first seen after the initial list-panes: a program change this
// daemon saw.
func (d *Daemon) addPane(id, window string, fresh bool) *pane {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.addPaneLocked(id, window, fresh)
}

func (d *Daemon) addPaneLocked(id, window string, fresh bool) *pane {
	if d.windows[window] == nil {
		d.windows[window] = map[string]bool{}
	}
	d.windows[window][id] = true
	p := d.panes[id]
	if p == nil {
		p = newPane(d, id, fresh)
		d.panes[id] = p
	}
	p.mu.Lock()
	p.windows[window] = true
	p.mu.Unlock()
	return p
}

// layoutChange applies a %layout-change: panes of the window layout (the
// hidden panes of a zoom included) are kept or created, panes missing from it
// are freed, and sizes come from the visible layout.
func (d *Daemon) layoutChange(cl *client, e tmux.Event) {
	if len(e.Args) < 3 {
		return
	}
	win := e.Args[0]
	all, err := parseLayout(e.Args[1])
	if err != nil {
		d.logf("layout of %s: %v", win, err)
		return
	}
	visible, err := parseLayout(e.Args[2])
	if err != nil {
		d.logf("visible layout of %s: %v", win, err)
		return
	}
	d.mu.Lock()
	now := map[string]bool{}
	var touched []*pane
	for _, l := range all {
		now[l.pane] = true
		touched = append(touched, d.addPaneLocked(l.pane, win, d.started))
	}
	var freed []*pane
	for id := range d.windows[win] {
		if !now[id] {
			if p := d.panes[id]; p != nil && p.leaveWindow(win) {
				delete(d.panes, id)
				freed = append(freed, p)
			}
		}
	}
	d.windows[win] = now
	d.mu.Unlock()
	for _, p := range touched {
		p.report(cl)
	}
	for _, l := range visible {
		if p := d.pane(l.pane); p != nil {
			p.layoutSize(l.w, l.h)
		}
	}
	for _, p := range freed {
		p.free("left its window layout")
	}
}

// windowClose frees the panes that were only in the closed window.
func (d *Daemon) windowClose(win string) {
	d.mu.Lock()
	var freed []*pane
	for id := range d.windows[win] {
		if p := d.panes[id]; p != nil && p.leaveWindow(win) {
			delete(d.panes, id)
			freed = append(freed, p)
		}
	}
	delete(d.windows, win)
	d.mu.Unlock()
	for _, p := range freed {
		p.free("window closed")
	}
}

// paneFacts handles a subscription report. A pane seen here for the first
// time (the panes of a session that was attached after the start) gets state.
func (d *Daemon) paneFacts(cl *client, e tmux.Event) {
	p := d.pane(e.Pane)
	if p == nil {
		if e.WindowID == "" {
			return
		}
		p = d.addPane(e.Pane, e.WindowID, true)
	}
	p.report(cl)
	p.mu.Lock()
	p.factsDirty = true
	p.signal()
	p.mu.Unlock()
}

// armed reports whether a pane is armed.
func (d *Daemon) armed(id string) bool {
	p := d.pane(id)
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.armed
}

// wireJev makes the Jev client the model backend. The key is read from the
// config at each call, so a changed key file applies without a restart. Audit
// lines and the outage warning go through the daemon's own paths.
func (d *Daemon) wireJev() {
	d.Jev = jev.New(func() (string, error) {
		cfg, err := config.Load()
		if err != nil {
			return "", err
		}
		return cfg.JevKey()
	}, d.audit, d.warnOutage)
	d.Ask = d.Jev.LLM
}

// warnOutage queues a warning for the last-used client. It names no pane and
// flags no window: the outage belongs to no rule.
func (d *Daemon) warnOutage(text string) {
	if d.Queue == nil {
		return
	}
	if err := d.Queue.Add(popup.Request{Kind: "warn", Target: "last_used", Payload: popup.Payload{Text: text}}); err != nil {
		d.logf("queueing the Jev outage warning: %v", err)
	}
}

// ask is the model backend handed to the rules.
func (d *Daemon) ask(rule, pane, model, question string, options []string, screen string, hits []string, threshold, margin float64) (any, error) {
	if d.Ask == nil {
		return nil, errors.New("llm is not built: the model abstains")
	}
	return d.Ask(rule, pane, model, question, options, screen, hits, threshold, margin)
}

func (d *Daemon) audit(e audit.Entry) {
	if d.Audit != nil {
		e.Time = d.Now()
		d.Audit(e)
	}
}

// known reports whether a pane has state.
func (d *Daemon) known(id string) bool { return d.pane(id) != nil }

// ownerSession reports the session ID of the client that owns a pane.
func (d *Daemon) ownerSession(id string) string {
	p := d.pane(id)
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner == nil {
		return ""
	}
	return p.owner.session
}

// Warner returns the popup-backed warner for the gate.
func (d *Daemon) Warner() gate.Warner { return warner{d} }

type warner struct{ d *Daemon }

// Warn queues a warning popup for the last-used client and flags the source
// window.
func (w warner) Warn(dec rules.Decision, result string) {
	if text := gate.WarnText(dec, result); text != "" {
		w.d.warn(dec.Rule.Name, dec.Pane, text)
	}
}

func (d *Daemon) warn(rule string, f rules.Facts, text string) {
	if d.Queue == nil {
		return
	}
	err := d.Queue.Add(popup.Request{Kind: "warn", Target: "last_used", SourceWindow: f.Window, SourcePane: f.ID,
		Flag: true, Payload: popup.Payload{Text: text}, Rule: rule, Project: f.Project})
	if err != nil {
		d.logf("queueing a warning for %s: %v", f.ID, err)
	}
}

// Reload runs config.Load and Engine.Load and writes ok or the errors to
// SRUNDIR/reload.result. On an error the old rule set stays.
func (d *Daemon) Reload() error {
	cfg, err := config.Load()
	if err == nil {
		err = d.Eng.Load(d.RulesDir, cfg)
	}
	result := "ok\n"
	if err != nil {
		result = err.Error() + "\n"
		d.logf("reload: %v", err)
	}
	if werr := d.writeFile("reload.result", result); werr != nil {
		d.logf("reload.result: %v", werr)
	}
	return err
}

// writeFile replaces a file of SRUNDIR atomically.
func (d *Daemon) writeFile(name, content string) error {
	if err := os.MkdirAll(d.SRunDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d.SRunDir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op after the rename
	_, err = tmp.WriteString(content)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(d.SRunDir, name))
}

var utf8Locale = regexp.MustCompile(`(?i)utf-?8`)

// checkUTF8 creates SRUNDIR/no-utf8 unless some client reports UTF-8 or the
// locale variables say so, and removes it when the check passes. While it
// exists every send is refused with no_utf8.
func (d *Daemon) checkUTF8() {
	ok := false
	for _, v := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if utf8Locale.MatchString(d.Getenv(v)) {
			ok = true
		}
	}
	if cs, err := d.Clients(); err == nil {
		for _, c := range cs {
			ok = ok || c.UTF8
		}
	}
	marker := filepath.Join(d.SRunDir, "no-utf8")
	if ok {
		_ = os.Remove(marker)
	} else if err := d.writeFile("no-utf8", ""); err != nil {
		d.logf("no-utf8: %v", err)
	}
}

// cleanup deletes the files a crashed daemon left: request files, background
// run files whose _litty window is gone or is a plain shell, and the _litty
// windows that have no run file. Run files of popups stay with their run-exec.
func (d *Daemon) cleanup() {
	reqs, _ := filepath.Glob(filepath.Join(d.SRunDir, "req", "*"))
	for _, f := range reqs {
		_ = os.Remove(f)
	}
	type window struct{ id, name, cmd string }
	var wins []window
	if out, err := d.Run("list-windows", "-t", "="+littySession, "-F", "#{window_id}\t#{window_name}\t#{pane_start_command}"); err == nil {
		for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if f := strings.SplitN(line, "\t", 3); len(f) == 3 {
				wins = append(wins, window{f[0], f[1], f[2]})
			}
		}
	}
	runs, _ := filepath.Glob(filepath.Join(d.SRunDir, "runs", "*.json"))
	hasRun := map[string]bool{}
	for _, f := range runs {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		b, err := os.ReadFile(f)
		var r struct {
			Show string `json:"show"`
		}
		if err != nil || json.Unmarshal(b, &r) != nil {
			_ = os.Remove(f) // unreadable: nothing can run from it
			continue
		}
		alive := r.Show != "background"
		for _, w := range wins {
			if w.name == "litty-"+id && strings.Contains(w.cmd, "run-exec --window "+id) {
				alive = true
			}
		}
		if alive {
			hasRun[id] = true
		} else {
			_ = os.Remove(f)
		}
	}
	for _, w := range wins {
		if id, ok := strings.CutPrefix(w.name, "litty-"); !ok || !hasRun[id] {
			_, _ = d.Run("kill-window", "-t", w.id)
		}
	}
}

// ErrLocked is returned by Lock when another process holds the lock.
var ErrLocked = errors.New("daemon: another daemon holds the lock")

// Lock opens the lock file without truncating it and takes a non-blocking
// exclusive flock, retrying retries times, gap apart. When another process
// holds it, the file is left untouched and Lock returns ErrLocked. Otherwise
// the file is truncated and holds this process's PID; closing it releases the lock.
func Lock(path string, retries int, gap time.Duration) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, err
		}
		if i+1 >= retries {
			f.Close()
			return nil, ErrLocked
		}
		time.Sleep(gap)
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return nil, err
	}
	if _, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// binRe is the characters allowed in the daemon's own path: it is placed
// unquoted inside tmux shell-command strings.
var binRe = regexp.MustCompile(`^/[A-Za-z0-9/._-]*$`)

func checkBin(path string) error {
	if !binRe.MatchString(path) {
		return fmt.Errorf("the path %q of this program contains a character outside [A-Za-z0-9/._-]", path)
	}
	return nil
}

// New returns a daemon wired to the real tmux, the real gate and the popup
// queue, with the fixed timings of the design.
func New(bin, socket string) *Daemon {
	d := &Daemon{
		Bin: bin, Socket: socket, SRunDir: config.ServerRunDir(socket), RulesDir: config.RulesDir(),
		Eng: rules.New(),
		Open: func(id string, h tmux.Handler) (Conn, error) {
			c, err := tmux.Open(id, h)
			if err != nil {
				return nil, err
			}
			return c, nil
		},
		Run: tmux.Run, PaneFacts: tmux.PaneFacts, Clients: tmux.Clients,
		TPGID: tmux.TPGID, Command: tmux.Command, Project: tmux.Project,
		Getenv: os.Getenv, Now: time.Now,
		Audit:      func(e audit.Entry) { _ = audit.Write(e) },
		SettleTime: Settle, SettleCapTime: SettleCap, TickTime: Tick, ArmQuietTime: ArmQuiet, ArmMaxTime: ArmMax, PollTime: SessionPoll, ReopenTime: ReopenGap,
	}
	d.Log = d.fileLog
	d.Eng.Log = d.Log
	d.Queue = popup.New(d.SRunDir, bin)
	d.Queue.IgnoreBell = d.ignoreBell
	d.Queue.Cleanup = func(r popup.Request) {
		if r.Kind == "run" {
			_ = os.Remove(filepath.Join(d.SRunDir, "runs", strconv.Itoa(r.Payload.RunID)+".json"))
		}
	}
	d.Starter = run.New(d.SRunDir, bin, d.Queue.Add)
	g := gate.New(d.Eng, d.Warner())
	g.Idle = d.idleSeconds
	d.Sender = g
	d.wireJev()
	return d
}

// fileLog appends a line to STATEDIR/daemon.log.
func (d *Daemon) fileLog(msg string) {
	f, err := os.OpenFile(filepath.Join(config.StateDir(), "daemon.log"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s litty daemon: %s\n", time.Now().Format(time.RFC3339), msg)
}

// ignoreBell tells the pane's owning control client that the engine is about
// to write a BEL to it.
func (d *Daemon) ignoreBell(id string) {
	p := d.pane(id)
	if p == nil {
		return
	}
	p.mu.Lock()
	cl := p.owner
	p.mu.Unlock()
	if cl != nil {
		if conn := cl.get(); conn != nil {
			conn.IgnoreBell(id)
		}
	}
}

// Serve starts the daemon and returns when ctx is cancelled or the tmux server
// is gone. It shuts down before returning.
func (d *Daemon) Serve(ctx context.Context) error {
	if err := d.Start(); err != nil {
		d.Stop()
		return err
	}
	select {
	case <-ctx.Done():
	case <-d.Done():
	}
	d.Stop()
	return nil
}

// Main is `litty daemon`: it takes the lock (exit 0 when another daemon holds
// it), loads the rules, runs until SIGTERM or until the tmux server is gone,
// and writes nothing to stdout. bin is the daemon's own absolute path.
func Main(args []string, bin string) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return 2
	}
	logf := func(format string, a ...any) { (&Daemon{}).fileLog(fmt.Sprintf(format, a...)) }
	if err := checkBin(bin); err != nil {
		logf("refusing to start: %v", err)
		return 1
	}
	socket, err := tmux.SocketPath()
	if err != nil {
		logf("no tmux server: %v", err)
		return 1
	}
	lock, err := Lock(config.LockPath(socket), LockRetries, LockGap)
	if errors.Is(err, ErrLocked) {
		return 0 // another daemon serves this server
	}
	if err != nil {
		logf("lock: %v", err)
		return 1
	}
	defer lock.Close()
	d := New(bin, socket)
	_ = d.Reload() // a bad rule set is reported in reload.result and the log: the daemon runs with none
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		for range hup {
			_ = d.Reload()
		}
	}()
	if err := d.Serve(ctx); err != nil {
		d.logf("stopped: %v", err)
		return 1
	}
	return 0
}

// windowUnlinked frees the panes of a window that no session has any more.
func (d *Daemon) windowUnlinked(win string) {
	out, err := d.Run("list-windows", "-a", "-F", "#{window_id}")
	if err != nil {
		return // keep the panes: the session loop notices a dead server
	}
	for _, id := range strings.Fields(out) {
		if id == win {
			return
		}
	}
	d.windowClose(win)
}

// idleSeconds is the seconds since the pane last printed, 0 for an unknown pane.
func (d *Daemon) idleSeconds(id string) int {
	p := d.pane(id)
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return int(d.Now().Sub(p.lastOut) / time.Second)
}
