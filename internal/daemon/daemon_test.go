package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"litty/internal/audit"
	"litty/internal/config"
	"litty/internal/gate"
	"litty/internal/popup"
	"litty/internal/rules"
	"litty/internal/run"
	"litty/internal/tmux"
)

func TestParseLayout(t *testing.T) {
	cases := []struct {
		name, in string
		want     []leaf
	}{
		{"single", "d33e,80x24,0,0,5", []leaf{{"%5", 80, 24}}},
		{"nested", "e1a0,159x48,0,0{79x48,0,0,1,79x48,80,0[79x24,80,0,2,79x23,80,25,3]}",
			[]leaf{{"%1", 79, 48}, {"%2", 79, 24}, {"%3", 79, 23}}},
		{"stacked", "0000,80x24,0,0[80x12,0,0,7,80x11,0,13,8]", []leaf{{"%7", 80, 12}, {"%8", 80, 11}}},
	}
	for _, c := range cases {
		got, err := parseLayout(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: parseLayout(%q) = %v, %v; want %v", c.name, c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "d33e", "d33e,80x24,0,0", "d33e,80x24,0,0,5x", "d33e,80x24,0,0{80x24,0,0,5", "d33e,80x24,0,0,5,6", "d33e,80x24,0,0[80x12,0,0,7}"} {
		if got, err := parseLayout(bad); err == nil {
			t.Errorf("parseLayout(%q) = %v, nil; want an error", bad, got)
		}
	}
}

// ---- harness: a daemon whose tmux, processes and gate are fakes ----

// Short timings for tests. A pane arms after testArm of quiet rows.
const (
	testSettle = 5 * time.Millisecond
	testCap    = 40 * time.Millisecond
	testTick   = 80 * time.Millisecond
	testArm    = 150 * time.Millisecond
	testArmMax = 450 * time.Millisecond
)

type fakePane struct {
	id, session, window string
	name                string // session name
	w, h                int
	rows                []string // what capture-pane prints
	cx, cy              int
	alt                 bool
	pid                 int
	cmd, path           string
	tpgid               int
}

type sessInfo struct{ id, name string }

type harness struct {
	t *testing.T
	d *Daemon

	mu       sync.Mutex
	sessions []sessInfo
	panes    map[string]*fakePane
	conns    []*fakeConn
	runs     [][]string
	sends    []rules.Decision
	sendFn   func(rules.Decision) gate.Result
	audits   []audit.Entry
	logs     []string
	noSub    bool // do not auto-report pane facts after Open
	openErr  map[string]error
	listErr  error
	// capture hooks, see fakeConn.Send
	beforeBegin, afterBegin func(c *fakeConn, pane string)
	askFn                   func(question string) (any, error)
	windowsOut              string // what list-windows of _litty prints
	allWindows              string // what list-windows -a prints
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	t.Setenv("LITTY_TEST_ROOT", root)
	h := &harness{t: t, panes: map[string]*fakePane{}, openErr: map[string]error{}}
	h.sendFn = func(rules.Decision) gate.Result { return gate.Result{Status: "sent"} }
	d := &Daemon{
		Bin: "/opt/litty", Socket: "/tmp/fake-sock", SRunDir: filepath.Join(root, "srun"), RulesDir: filepath.Join(root, "rules"),
		Eng:  rules.New(),
		Open: func(sid string, hd tmux.Handler) (Conn, error) { return h.open(sid, hd) },
		Run:  h.run,
		PaneFacts: func(id string) (tmux.Facts, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			p := h.panes[id]
			if p == nil {
				return tmux.Facts{}, fmt.Errorf("no pane %s", id)
			}
			return tmux.Facts{PID: p.pid, SessionID: p.session, WindowID: p.window, TTY: "/dev/null", Command: p.cmd, Path: p.path}, nil
		},
		Clients: func() ([]tmux.ClientInfo, error) { return nil, nil },
		TPGID: func(pid int) int {
			h.mu.Lock()
			defer h.mu.Unlock()
			for _, p := range h.panes {
				if p.pid == pid {
					return p.tpgid
				}
			}
			return 0
		},
		Command:    func(pid int, raw string) string { return raw },
		Project:    func(cwd string) string { return cwd },
		Getenv:     func(string) string { return "en_US.UTF-8" },
		Now:        time.Now,
		Audit:      func(e audit.Entry) { h.mu.Lock(); h.audits = append(h.audits, e); h.mu.Unlock() },
		Log:        func(s string) { t.Log("daemon log:", s); h.mu.Lock(); h.logs = append(h.logs, s); h.mu.Unlock() },
		SettleTime: testSettle, SettleCapTime: testCap, TickTime: testTick, ArmQuietTime: testArm, ArmMaxTime: testArmMax,
		PollTime: 20 * time.Millisecond, ReopenTime: 10 * time.Millisecond,
	}
	d.Sender = senderFunc(func(dc rules.Decision) gate.Result {
		h.mu.Lock()
		h.sends = append(h.sends, dc)
		fn := h.sendFn
		h.mu.Unlock()
		return fn(dc)
	})
	d.Ask = func(rule, pane, model, q string, opts []string, screen string, hits []string, thr, margin float64) (any, error) {
		h.mu.Lock()
		fn := h.askFn
		h.mu.Unlock()
		if fn == nil {
			return nil, fmt.Errorf("no model")
		}
		return fn(q)
	}
	h.d = d
	t.Cleanup(d.Stop)
	return h
}

type senderFunc func(rules.Decision) gate.Result

func (f senderFunc) Send(d rules.Decision) gate.Result { return f(d) }

// addPane registers a pane of a session. The screen is h rows of text; the
// cursor goes after the last non-empty row.
func (h *harness) addPane(id, session, window string, rows ...string) *fakePane {
	h.mu.Lock()
	defer h.mu.Unlock()
	name := "s" + session[1:]
	for _, s := range h.sessions {
		if s.id == session {
			name = s.name
		}
	}
	p := &fakePane{id: id, session: session, window: window, name: name, w: 40, h: 8, pid: 1000 + len(h.panes), cmd: "bash", path: "/work", tpgid: 1}
	p.rows = make([]string, p.h)
	copy(p.rows, rows)
	p.cy = min(len(rows), p.h-1)
	h.panes[id] = p
	return p
}

func (h *harness) addSession(id, name string) {
	h.mu.Lock()
	h.sessions = append(h.sessions, sessInfo{id, name})
	h.mu.Unlock()
}

func (h *harness) run(args ...string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.runs = append(h.runs, append([]string(nil), args...))
	switch args[0] {
	case "list-sessions":
		if h.listErr != nil {
			return "", h.listErr
		}
		var b strings.Builder
		for _, s := range h.sessions {
			fmt.Fprintf(&b, "%s\t%s\n", s.id, s.name)
		}
		return b.String(), nil
	case "list-windows":
		if len(args) > 1 && args[1] == "-a" {
			return h.allWindows, nil
		}
		if h.windowsOut == "" {
			return "", fmt.Errorf("can't find session: _litty")
		}
		return h.windowsOut, nil
	case "list-panes":
		if len(h.sessions) == 0 { // real tmux: "no current target" on a server without sessions
			return "", fmt.Errorf("no current target")
		}
		var b strings.Builder
		ids := make([]string, 0, len(h.panes))
		for id := range h.panes {
			ids = append(ids, id)
		}
		sortStrings(ids)
		for _, id := range ids {
			p := h.panes[id]
			fmt.Fprintf(&b, "%s\t%s\t%d\t%s\t%s\t%s\t%s\n", p.id, p.name, p.pid, p.session, p.window, p.cmd, p.path)
		}
		return b.String(), nil
	}
	return "", nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// ranWith returns the recorded tmux runs that start with the given words.
func (h *harness) ranWith(words ...string) [][]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out [][]string
	for _, r := range h.runs {
		if len(r) >= len(words) && reflect.DeepEqual(r[:len(words)], words) {
			out = append(out, r)
		}
	}
	return out
}

func (h *harness) open(sid string, hd tmux.Handler) (Conn, error) {
	h.mu.Lock()
	if err := h.openErr[sid]; err != nil {
		h.mu.Unlock()
		return nil, err
	}
	c := &fakeConn{h: h, hd: hd, session: sid, done: make(chan struct{})}
	h.conns = append(h.conns, c)
	noSub := h.noSub
	var mine []*fakePane
	for _, p := range h.panes {
		if p.session == sid {
			mine = append(mine, p)
		}
	}
	h.mu.Unlock()
	if !noSub && hd.Event != nil {
		// tmux reports each pane of the session through the subscription.
		go func() {
			for _, p := range mine {
				hd.Event(tmux.Event{Name: "pane-facts", Pane: p.id, PID: p.pid, SessionID: p.session, WindowID: p.window, Command: p.cmd, Path: p.path})
			}
		}()
	}
	return c, nil
}

// connsFor lists the connections ever opened to a session, oldest first.
func (h *harness) connsFor(sid string) []*fakeConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []*fakeConn
	for _, c := range h.conns {
		if c.session == sid {
			out = append(out, c)
		}
	}
	return out
}

func (h *harness) liveConn(sid string) *fakeConn {
	for _, c := range h.connsFor(sid) {
		select {
		case <-c.done:
		default:
			return c
		}
	}
	return nil
}

type fakeConn struct {
	h       *harness
	hd      tmux.Handler
	session string
	done    chan struct{}
	once    sync.Once

	mu    sync.Mutex
	sent  []string
	bells []string
}

func (c *fakeConn) Session() string       { return c.session }
func (c *fakeConn) Done() <-chan struct{} { return c.done }
func (c *fakeConn) IgnoreBell(pane string) {
	c.mu.Lock()
	c.bells = append(c.bells, pane)
	c.mu.Unlock()
}
func (c *fakeConn) Close() { c.once.Do(func() { close(c.done) }) }

func (c *fakeConn) commands() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.sent...)
}

var paneArg = regexp.MustCompile(`-t (%[0-9]+)`)

// Send answers the seed commands the way tmux would. The reader of the real
// client calls lines when a block begins; the fake does the same, with the
// test's hooks running before and after that point.
func (c *fakeConn) Send(cmd string, lines func() int) <-chan tmux.Block {
	c.mu.Lock()
	c.sent = append(c.sent, cmd)
	c.mu.Unlock()
	ch := make(chan tmux.Block, 1)
	m := paneArg.FindStringSubmatch(cmd)
	var p *fakePane
	if m != nil {
		c.h.mu.Lock()
		p = c.h.panes[m[1]]
		c.h.mu.Unlock()
	}
	switch {
	case strings.HasPrefix(cmd, "display-message -p -t"):
		if p == nil {
			ch <- tmux.Block{Err: fmt.Errorf("can't find pane")}
			break
		}
		c.h.mu.Lock()
		alt := 0
		if p.alt {
			alt = 1
		}
		ch <- tmux.Block{Lines: []string{fmt.Sprintf("%d\t%d\t%d\t%d\t%d", p.h, p.w, p.cx, p.cy, alt)}}
		c.h.mu.Unlock()
	case strings.HasPrefix(cmd, "capture-pane -p -e -t"):
		c.h.mu.Lock()
		before, after := c.h.beforeBegin, c.h.afterBegin
		c.h.mu.Unlock()
		if before != nil {
			before(c, m[1])
		}
		n := lines()
		c.h.mu.Lock()
		rows := append([]string(nil), p.rows...)
		c.h.mu.Unlock()
		if after != nil {
			after(c, m[1])
		}
		if n != len(rows) {
			ch <- tmux.Block{Err: fmt.Errorf("framing: %d lines announced, %d given", n, len(rows))}
		} else {
			ch <- tmux.Block{Lines: rows}
		}
	default:
		ch <- tmux.Block{}
	}
	return ch
}

func (c *fakeConn) output(pane, s string) { c.hd.Output(pane, []byte(s)) }
func (c *fakeConn) event(e tmux.Event)    { c.hd.Event(e) }
func (c *fakeConn) captures(pane string) int {
	n := 0
	for _, s := range c.commands() {
		if s == "capture-pane -p -e -t "+pane {
			n++
		}
	}
	return n
}

// eventually polls cond until it holds or two seconds pass.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// never asserts cond stays false for d.
func never(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			t.Fatalf("%s happened", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// paneText reads a pane's emulator text under its lock.
func (h *harness) paneText(id string) string {
	h.d.mu.Lock()
	p := h.d.panes[id]
	h.d.mu.Unlock()
	if p == nil {
		return "<unknown pane>"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.scr == nil {
		return "<unseeded>"
	}
	return p.scr.Text()
}

func (h *harness) start() {
	h.t.Helper()
	if err := h.d.Start(); err != nil {
		h.t.Fatal(err)
	}
}

// layoutOf builds a window layout holding the panes, stacked.
func layoutOf(ids ...string) string {
	if len(ids) == 1 {
		return "0000,40x8,0,0," + ids[0][1:]
	}
	var cells []string
	for i, id := range ids {
		cells = append(cells, "40x"+strconv.Itoa(8/len(ids))+",0,"+strconv.Itoa(i*(8/len(ids)))+","+id[1:])
	}
	return "0000,40x8,0,0[" + strings.Join(cells, ",") + "]"
}

func writeRules(t *testing.T, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "t.rules")
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// ---- cycle: seeding, ownership and the pane lifecycle ----

func TestStartSeedsInitialPanesAndSkipsLitty(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addSession("$2", "_litty")
	h.addPane("%1", "$1", "@1", "hello world", "second row")
	h.addPane("%9", "$2", "@9", "background")
	h.start()
	eventually(t, "%1 seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "hello world\nsecond row") })
	if h.d.known("%9") {
		t.Error("a pane of _litty has state")
	}
	if h.liveConn("$2") == nil {
		t.Error("no control client was attached to _litty")
	}
	cmds := h.liveConn("$1").commands()
	wantSeed := []string{"refresh-client -A %1:continue", "display-message -p -t %1 '#{pane_height}\t#{pane_width}\t#{cursor_x}\t#{cursor_y}\t#{alternate_on}'", "capture-pane -p -e -t %1"}
	if !reflect.DeepEqual(cmds, wantSeed) {
		t.Errorf("seed commands = %q, want %q", cmds, wantSeed)
	}
	if h.d.armed("%1") {
		t.Error("a freshly seeded pane is armed")
	}
}

func TestSeedDiscardsOutputBeforeCaptureAndKeepsOutputAfter(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "old row")
	h.mu.Lock()
	h.beforeBegin = func(c *fakeConn, pane string) { c.output(pane, "\r\nSTALE-BEFORE") }
	h.afterBegin = func(c *fakeConn, pane string) { c.output(pane, "\r\nFRESH-AFTER") }
	h.mu.Unlock()
	h.start()
	eventually(t, "seed with replay", func() bool { return strings.Contains(h.paneText("%1"), "FRESH-AFTER") })
	got := h.paneText("%1")
	if strings.Contains(got, "STALE-BEFORE") {
		t.Errorf("output sent before the capture was kept:\n%s", got)
	}
	if !strings.HasPrefix(got, "old row\n") {
		t.Errorf("seeded rows lost:\n%s", got)
	}
	// The seed drained the change set: nothing seeded is reported as new.
	h.d.mu.Lock()
	p := h.d.panes["%1"]
	h.d.mu.Unlock()
	p.mu.Lock()
	text, _ := p.scr.TakeChanged()
	p.mu.Unlock()
	if text != "" {
		t.Errorf("TakeChanged after a seed = %q, want empty", text)
	}
}

func TestOutputFromASecondClientIsIgnored(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.addSession("$2", "two")
	h.addPane("%1", "$1", "@1", "row")
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "row") })
	c1 := h.liveConn("$1")
	c2 := h.liveConn("$2")
	// The pane is also visible in session two (a linked window).
	c2.event(tmux.Event{Name: "pane-facts", Pane: "%1", PID: 1000, SessionID: "$2", WindowID: "@1", Command: "bash", Path: "/work"})
	c2.output("%1", "\r\nDUP")
	c1.output("%1", "\r\nONCE")
	eventually(t, "owner output fed", func() bool { return strings.Contains(h.paneText("%1"), "ONCE") })
	if txt := h.paneText("%1"); strings.Contains(txt, "DUP") {
		t.Errorf("duplicate output from the second client was fed:\n%s", txt)
	}
	if got := h.d.ownerSession("%1"); got != "$1" {
		t.Errorf("owner = %s, want $1 (the first client to report)", got)
	}
}

func TestOwnershipPassesWhenTheOwnerExits(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.addSession("$2", "two")
	h.addPane("%1", "$1", "@1", "row")
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "row") })
	c1, c2 := h.liveConn("$1"), h.liveConn("$2")
	c2.event(tmux.Event{Name: "pane-facts", Pane: "%1", PID: 1000, SessionID: "$2", WindowID: "@1", Command: "bash", Path: "/work"})
	h.mu.Lock()
	h.panes["%1"].rows[1] = "after takeover"
	h.mu.Unlock()
	c1.Close()
	eventually(t, "second client owns and reseeded", func() bool {
		return h.d.ownerSession("%1") == "$2" && c2.captures("%1") == 1 && strings.Contains(h.paneText("%1"), "after takeover")
	})
}

func TestLayoutLifecycleZoomAndClose(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "one")
	h.addPane("%2", "$1", "@1", "two")
	h.start()
	eventually(t, "both seeded", func() bool {
		return strings.HasPrefix(h.paneText("%1"), "one") && strings.HasPrefix(h.paneText("%2"), "two")
	})
	c := h.liveConn("$1")
	// Zoomed: the visible layout lacks %2, the window layout still has it.
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2"), layoutOf("%1")}})
	time.Sleep(30 * time.Millisecond)
	if !h.d.known("%2") {
		t.Error("a pane hidden by a zoom was freed")
	}
	// A pane first seen in a layout after the start gets state and is seeded.
	h.addPane("%3", "$1", "@1", "three")
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2", "%3"), layoutOf("%1", "%2", "%3")}})
	eventually(t, "new pane seeded", func() bool { return strings.HasPrefix(h.paneText("%3"), "three") })
	// A pane that left the window layout is freed.
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2"), layoutOf("%1", "%2")}})
	eventually(t, "%3 freed", func() bool { return !h.d.known("%3") })
	// A closed window frees its panes.
	c.event(tmux.Event{Name: "window-close", Args: []string{"@1"}})
	eventually(t, "window panes freed", func() bool { return !h.d.known("%1") && !h.d.known("%2") })
}

// ---- cycle: settling, arming, program changes and events ----

func (h *harness) loadRules(src string) {
	h.t.Helper()
	if err := h.d.Eng.LoadFiles([]string{writeRules(h.t, src)}, config.Config{JevModel: "m"}); err != nil {
		h.t.Fatal(err)
	}
}

// owner returns the connection that owns a pane.
func (h *harness) owner(pane string) *fakeConn {
	h.t.Helper()
	sid := h.d.ownerSession(pane)
	c := h.liveConn(sid)
	if c == nil {
		h.t.Fatalf("pane %s has no live owner (%q)", pane, sid)
	}
	return c
}

// feed sends output of a pane through its owning connection.
func (h *harness) feed(pane, text string) { h.owner(pane).output(pane, text) }

// changeProgram makes the pane run another program and reports it the way
// the subscription does.
func (h *harness) changeProgram(pane, cmd string) {
	h.mu.Lock()
	p := h.panes[pane]
	p.cmd = cmd
	p.tpgid++
	h.mu.Unlock()
	h.owner(pane).event(tmux.Event{Name: "pane-facts", Pane: pane, PID: p.pid, SessionID: p.session, WindowID: p.window, Command: cmd, Path: p.path})
}

func (h *harness) sendCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.sends)
}

func (h *harness) sendsFor(rule string) []rules.Decision {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []rules.Decision
	for _, d := range h.sends {
		if d.Rule.Name == rule {
			out = append(out, d)
		}
	}
	return out
}

// fill makes the given row texts the pane's captured screen (cursor on the
// row after the last text).
func (h *harness) fill(pane string, rows ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.panes[pane]
	p.rows = make([]string, p.h)
	copy(p.rows, rows)
	p.cy = min(len(rows), p.h-1)
}

const keysRule = `rule "art" [program: claude, prompt_rows: 1] { has_keyword(["/artifacts new"]) } -> keys(keys=["C-c"])
rule "ok" [program: claude, prompt_rows: 1] { has_keyword(["Proceed?"]) } -> keys(keys=["C-c"])`

func TestNewPaneStaysDisarmedUntilQuiet(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "a", "b")
	h.start()
	eventually(t, "initial pane seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "a\nb") })
	c := h.liveConn("$1")
	h.addPane("%2", "$1", "@1", "1", "2", "3", "4", "5", "6", "7", "8")
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2"), layoutOf("%1", "%2")}})
	eventually(t, "new pane seeded", func() bool { return strings.HasPrefix(h.paneText("%2"), "1\n2") })
	// Rows above the live region keep scrolling, so the pane must not arm.
	stop := time.Now().Add(2 * testArm)
	for n := 0; time.Now().Before(stop); n++ {
		h.feed("%2", fmt.Sprintf("\r\nscrolling line %d", n))
		if h.d.armed("%2") {
			t.Fatal("armed while rows above the live region still changed")
		}
		time.Sleep(testArm / 10)
	}
	eventually(t, "armed after quiet", func() bool { return h.d.armed("%2") })
}

func TestProgramChangeHistoryRedrawThenQuietGivesNoActions(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(keysRule)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	h.changeProgram("%1", "claude")
	eventually(t, "disarmed by the program change", func() bool { return !h.d.armed("%1") })
	// The restored agent redraws its history: an old prompt and an
	// /artifacts line above a live input box.
	h.feed("%1", "\r\nProceed?\r\n/artifacts new\r\nmore history\r\n> ")
	eventually(t, "re-armed after quiet", func() bool { return h.d.armed("%1") })
	time.Sleep(3 * testSettle)
	if n := h.sendCount(); n != 0 {
		t.Fatalf("%d sends from replayed history, want none", n)
	}
	// A new line after arming does trigger, so the rule itself works.
	h.feed("%1", "x\r\n/artifacts new again")
	eventually(t, "a new artifacts line acts", func() bool { return len(h.sendsFor("art")) == 1 })
}

const ynRule = `rule "yn" [program: apt, prompt_rows: 1, option_line: "\\[(?P<key>[Yy])/[Nn]\\]"] { has_keyword(["Do you want to continue?"]) } -> answer(label="Y")`

func TestProgramStoppingAtPromptIsArmedWithItInTheLiveRegion(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(ynRule)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	h.changeProgram("%1", "apt")
	h.feed("%1", "\r\nDo you want to continue? [Y/n] ")
	start := time.Now()
	eventually(t, "the rule answers the prompt", func() bool { return len(h.sendsFor("yn")) == 1 })
	if wait := time.Since(start); wait < testArm-testArm/5 {
		t.Errorf("the rule fired after %v, before the pane had been quiet for %v", wait, testArm)
	}
	if !h.d.armed("%1") {
		t.Error("the pane is not armed after the live-region event")
	}
	never(t, "a second send", 3*testArm/2, func() bool { return len(h.sendsFor("yn")) > 1 })
}

func TestPromptShowingWhenTheDaemonStartsGetsNoAction(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "Do you want to continue? [Y/n] ")
	h.mu.Lock()
	h.panes["%1"].cmd = "apt"
	h.panes["%1"].cy = 0
	h.panes["%1"].cx = 31
	h.mu.Unlock()
	h.loadRules(ynRule)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	never(t, "an action on the prompt already on screen", 3*testArm/2, func() bool { return h.sendCount() > 0 })
}

func TestAnimatedTimerInTheLiveRegionArmsAfterQuietAndPostsTheLiveRegion(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(`rule "menu" [program: agent, prompt_rows: 1, option_line: "^\\s*(?P<key>[0-9])\\. (?P<label>\\w+)"] { has_keyword(["Proceed?"]) } -> answer(label="Yes")`)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	h.changeProgram("%1", "agent")
	h.feed("%1", "\x1b[2J\x1b[H") // clear, so the menu sits at the top
	h.feed("%1", "Proceed?\r\n1. Yes\r\n2. No\r\ntimer 0s")
	stop := time.Now().Add(2 * testArm)
	for n := 1; time.Now().Before(stop) && len(h.sendsFor("menu")) == 0; n++ {
		h.feed("%1", fmt.Sprintf("\rtimer %ds", n)) // the spinner row is the cursor row
		time.Sleep(testArm / 15)
	}
	if got := len(h.sendsFor("menu")); got != 1 {
		t.Fatalf("menu rule sends = %d, want 1 (armed with the timer still animating)", got)
	}
	d := h.sendsFor("menu")[0]
	if d.AnchorRow != 0 || d.Anchor != "Proceed?" {
		t.Errorf("anchor = %d %q, want row 0 \"Proceed?\"", d.AnchorRow, d.Anchor)
	}
}

func TestResizeReseedsAndReflowedRowsGiveNoActions(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(keysRule)
	h.changeProgramAtStart("%1", "claude")
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	c := h.owner("%1")
	before := c.captures("%1")
	// The pane gets narrower; the capture shows the reflowed prompt.
	h.mu.Lock()
	h.panes["%1"].w = 20
	h.mu.Unlock()
	h.fill("%1", "history", "Proceed?")
	h.mu.Lock()
	h.panes["%1"].cy, h.panes["%1"].cx = 1, 8 // the prompt is at the cursor, inside the live region
	h.mu.Unlock()
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", "0000,20x8,0,0,1", "0000,20x8,0,0,1"}})
	eventually(t, "reseeded", func() bool { return c.captures("%1") == before+1 })
	eventually(t, "disarmed by the reseed", func() bool { return !h.d.armed("%1") })
	eventually(t, "re-armed", func() bool { return h.d.armed("%1") })
	// The program draws the same prompt text on another row: the text is
	// suppressed, although the prompt sat in the live region when the pane re-armed.
	h.feed("%1", "\x1b[3;1HProceed?")
	never(t, "an action on a reflowed row", 4*testSettle+testArm/3, func() bool { return h.sendCount() > 0 })
	// A genuinely new line still acts.
	h.feed("%1", "\x1b[3;1H/artifacts new")
	eventually(t, "a new line acts", func() bool { return len(h.sendsFor("art")) == 1 })
}

// changeProgramAtStart sets the pane's program before the daemon starts.
func (h *harness) changeProgramAtStart(pane, cmd string) {
	h.mu.Lock()
	h.panes[pane].cmd = cmd
	h.mu.Unlock()
}

func TestProgramChangeFoundByTPGIDDisarmsBeforeAnyRuleRuns(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.changeProgramAtStart("%1", "claude")
	h.loadRules(keysRule)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	// The foreground group changes with no subscription report yet.
	h.mu.Lock()
	h.panes["%1"].cmd = "other"
	h.panes["%1"].tpgid = 99
	h.mu.Unlock()
	h.feed("%1", "\r\n/artifacts new")
	eventually(t, "disarmed", func() bool { return !h.d.armed("%1") })
	never(t, "a rule run on the event that found the change", 3*testSettle, func() bool { return h.sendCount() > 0 })
}

func TestIdleTickReachesOnlyArmedPanes(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(`rule "idle" [program: bash, cooldown: 2m] { pane.idle_seconds >= 0 } -> keys(keys=["C-c"])`)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	c := h.liveConn("$1")
	// A second pane keeps scrolling, so it never arms.
	h.addPane("%2", "$1", "@1", "1", "2", "3", "4", "5", "6", "7", "8")
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2"), layoutOf("%1", "%2")}})
	eventually(t, "second pane seeded", func() bool { return strings.HasPrefix(h.paneText("%2"), "1\n2") })
	stop := time.Now().Add(3 * testTick)
	for n := 0; time.Now().Before(stop); n++ {
		h.feed("%2", fmt.Sprintf("\r\nline %d", n))
		time.Sleep(testSettle * 2)
	}
	eventually(t, "idle send on the armed pane", func() bool {
		for _, d := range h.sendsFor("idle") {
			if d.Pane.ID == "%1" {
				return true
			}
		}
		return false
	})
	for _, d := range h.sendsFor("idle") {
		if d.Pane.ID == "%2" {
			t.Errorf("the idle tick reached the disarmed pane %%2")
		}
	}
}

func TestSettleCapForcesAnEventDuringContinuousOutput(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.changeProgramAtStart("%1", "claude")
	h.loadRules(keysRule)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
	stop := time.Now().Add(10 * testCap)
	h.feed("%1", "\r\n/artifacts new")
	for time.Now().Before(stop) && len(h.sendsFor("art")) == 0 {
		h.feed("%1", ".") // output every 1 ms never lets the 5 ms settle time pass
		time.Sleep(time.Millisecond)
	}
	if len(h.sendsFor("art")) == 0 {
		t.Fatalf("no event within %v of continuous output", 10*testCap)
	}
}

// ---- cycle: dispatch ----

// withQueue gives the daemon a popup queue with no client attached, so
// requests wait in it.
func (h *harness) withQueue() *popup.Queue {
	q := popup.New(h.d.SRunDir, h.d.Bin)
	q.Clients = func() ([]tmux.ClientInfo, error) { return nil, nil }
	q.Run = func(args ...string) (string, error) { return "", nil }
	q.Facts = func(string) (tmux.Facts, error) { return tmux.Facts{}, fmt.Errorf("no tty in tests") }
	q.Audit = h.d.Audit
	h.d.Queue = q
	st := run.New(h.d.SRunDir, h.d.Bin, q.Add)
	st.Run = h.run
	h.d.Starter = st
	return q
}

func (h *harness) auditFor(rule string) []audit.Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []audit.Entry
	for _, e := range h.audits {
		if e.Rule == rule {
			out = append(out, e)
		}
	}
	return out
}

// request reads the only request file of the queue.
func (h *harness) request(t *testing.T) popup.Request {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(h.d.SRunDir, "req", "*.json"))
	if len(files) != 1 {
		t.Fatalf("request files = %v, want exactly one", files)
	}
	id, _ := strconv.ParseInt(strings.TrimSuffix(filepath.Base(files[0]), ".json"), 10, 64)
	r, err := popup.Load(h.d.SRunDir, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func armedPane(t *testing.T, h *harness, rulesSrc string) {
	t.Helper()
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.loadRules(rulesSrc)
	h.start()
	eventually(t, "armed", func() bool { return h.d.armed("%1") })
}

func TestSendResultIsRecordedAuditedAndConsumesTheEpisode(t *testing.T) {
	h := newHarness(t)
	armedPane(t, h, `rule "art" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-c"])`)
	h.feed("%1", "\r\nsecret screen text go now")
	eventually(t, "sent", func() bool { return len(h.sendsFor("art")) == 1 })
	eventually(t, "audited", func() bool { return len(h.auditFor("art")) == 1 })
	e := h.auditFor("art")[0]
	if e.Result != "sent" || e.Action != "keys" || e.Pane != "%1" || e.ScreenSHA256 == "" {
		t.Errorf("audit entry = %+v", e)
	}
	if strings.Contains(fmt.Sprintf("%+v", e), "secret screen text") {
		t.Errorf("audit entry holds screen text: %+v", e)
	}
	// The same prompt redrawn is the same episode: no second send.
	h.feed("%1", "\r\n")
	h.feed("%1", "\x1b[Hredraw")
	never(t, "a second send", 4*testSettle+testTick, func() bool { return len(h.sendsFor("art")) > 1 })
}

func TestRefusedResultStopsLowerRules(t *testing.T) {
	h := newHarness(t)
	h.mu.Lock()
	h.sendFn = func(rules.Decision) gate.Result { return gate.Result{Status: "refused:copy_mode"} }
	h.mu.Unlock()
	armedPane(t, h, `rule "first" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-c"])
rule "second" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-d"])`)
	h.feed("%1", "\r\ngo now")
	eventually(t, "first refused", func() bool { return len(h.sendsFor("first")) == 1 })
	never(t, "the lower rule", 6*testSettle, func() bool { return len(h.sendsFor("second")) > 0 })
}

func TestStaleAnswerWhenTheAnchorLeftDuringAskSendsNothing(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	asked := make(chan struct{}, 4)
	h.mu.Lock()
	first := true
	h.askFn = func(q string) (any, error) {
		h.mu.Lock()
		slow := first
		first = false
		h.mu.Unlock()
		if !slow {
			return false, nil // later questions get a plain no
		}
		asked <- struct{}{}
		<-release
		return true, nil
	}
	h.mu.Unlock()
	armedPane(t, h, `rule "m" [program: bash, prompt_rows: 1] { has_keyword(["Proceed?"]) && llm("really?") } -> keys(keys=["C-c"])`)
	h.feed("%1", "\r\nProceed?")
	<-asked
	h.feed("%1", "\x1b[3;1H\x1b[2Kgone") // the prompt's row is overwritten during the slow ask
	time.Sleep(3 * testSettle)
	close(release)
	eventually(t, "a stale audit entry", func() bool {
		for _, e := range h.auditFor("m") {
			if e.Result == "stale" {
				return true
			}
		}
		return false
	})
	if n := h.sendCount(); n != 0 {
		t.Errorf("%d sends after a stale answer, want none", n)
	}
}

func TestStaleIdleAnswerWhenOutputArrivedDuringAsk(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	asked := make(chan struct{}, 4)
	h.mu.Lock()
	first := true
	h.askFn = func(q string) (any, error) {
		h.mu.Lock()
		slow := first
		first = false
		h.mu.Unlock()
		if !slow {
			return false, nil // later questions get a plain no
		}
		asked <- struct{}{}
		<-release
		return true, nil
	}
	h.mu.Unlock()
	armedPane(t, h, `rule "hung" [program: bash, cooldown: 2m] { pane.idle_seconds >= 0 && llm("hung?") } -> keys(keys=["C-c"])`)
	<-asked // the idle tick asked
	h.feed("%1", "life!")
	time.Sleep(3 * testSettle)
	close(release)
	eventually(t, "a stale audit entry", func() bool {
		for _, e := range h.auditFor("hung") {
			if e.Result == "stale" {
				return true
			}
		}
		return false
	})
	if n := h.sendCount(); n != 0 {
		t.Errorf("%d sends after a stale idle answer, want none", n)
	}
}

func TestSlowAskInOnePaneDoesNotDelayAnotherNorLoseOutput(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	asked := make(chan struct{}, 4)
	h.mu.Lock()
	h.askFn = func(q string) (any, error) { asked <- struct{}{}; <-release; return false, nil }
	h.mu.Unlock()
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "$ ")
	h.addPane("%2", "$1", "@1", "$ ")
	h.loadRules(`rule "slow" [program: bash, prompt_rows: 1] { has_keyword(["ask me"]) && llm("really?") } -> keys(keys=["C-c"])
rule "quick" [program: bash, prompt_rows: 1] { has_keyword(["quick now"]) } -> keys(keys=["C-d"])`)
	h.start()
	c := h.liveConn("$1")
	c.event(tmux.Event{Name: "layout-change", Args: []string{"@1", layoutOf("%1", "%2"), layoutOf("%1", "%2")}})
	eventually(t, "both armed", func() bool { return h.d.armed("%1") && h.d.armed("%2") })
	h.feed("%1", "\r\nask me")
	<-asked
	// %1's worker is inside the slow ask; %2 is not delayed, %1's output is kept.
	h.feed("%2", "\r\nquick now")
	eventually(t, "the other pane acts while the ask is pending", func() bool { return len(h.sendsFor("quick")) == 1 })
	h.feed("%1", "\r\nkept while asking")
	eventually(t, "output of the asking pane is kept", func() bool { return strings.Contains(h.paneText("%1"), "kept while asking") })
	close(release)
}

func TestPopupAndRunDecisions(t *testing.T) {
	h := newHarness(t)
	q := h.withQueue()
	armedPane(t, h, `rule "pop" [program: bash, prompt_rows: 1] { has_keyword(["BUILD DONE"]) } -> popup(text="the build is done")
rule "rn" [program: bash, prompt_rows: 1] { has_keyword(["START IT"]) } -> run(argv=["echo", "hi"])
rule "dry" [program: bash, prompt_rows: 1, dry_run: true] { has_keyword(["DRY ONE"]) } -> popup(text="never shown")`)
	h.feed("%1", "\r\nBUILD DONE")
	eventually(t, "popup queued", func() bool { return q.Pending() == 1 })
	r := h.request(t)
	if r.Kind != "popup" || r.Target != "source" || !r.Flag || r.SourcePane != "%1" || r.SourceWindow != "@1" || r.Payload.Text != "the build is done" || r.Rule != "pop" {
		t.Errorf("popup request = %+v", r)
	}
	if got := h.auditFor("pop"); len(got) != 1 || got[0].Result != "popup" || got[0].Action != "popup" {
		t.Errorf("popup audit = %+v", got)
	}

	h.feed("%1", "\r\nSTART IT")
	eventually(t, "run started", func() bool { return len(h.auditFor("rn")) == 1 })
	if got := h.auditFor("rn")[0]; got.Result != "started" || got.Action != "run" {
		t.Errorf("run audit = %+v", got)
	}
	eventually(t, "run request queued", func() bool { return q.Pending() == 2 })
	runFiles, _ := filepath.Glob(filepath.Join(h.d.SRunDir, "runs", "*.json"))
	if len(runFiles) != 1 {
		t.Fatalf("run files = %v", runFiles)
	}
	runID, _ := strconv.ParseInt(strings.TrimSuffix(filepath.Base(runFiles[0]), ".json"), 10, 64)
	if f, err := run.Read(h.d.SRunDir, runID); err != nil || strings.Join(f.Argv, " ") != "echo hi" || f.Cwd != "/work" || f.Show != "popup" {
		t.Errorf("run file = %+v, %v", f, err)
	}
	foundRun := false
	reqFiles, _ := filepath.Glob(filepath.Join(h.d.SRunDir, "req", "*.json"))
	for _, f := range reqFiles {
		id, _ := strconv.ParseInt(strings.TrimSuffix(filepath.Base(f), ".json"), 10, 64)
		if r, err := popup.Load(h.d.SRunDir, id); err == nil && r.Kind == "run" {
			foundRun = r.Payload.RunID == int(runID) && r.Target == "last_used" && r.Rule == "rn"
		}
	}
	if !foundRun {
		t.Error("no run request naming the run file")
	}

	h.feed("%1", "\r\nDRY ONE")
	eventually(t, "dry run audited", func() bool { return len(h.auditFor("dry")) == 1 })
	if got := h.auditFor("dry")[0]; got.Result != "would_popup" {
		t.Errorf("dry_run audit = %+v", got)
	}
	if q.Pending() != 2 {
		t.Errorf("a dry_run popup was queued (pending = %d)", q.Pending())
	}
}

func TestWarnerQueuesAWarningPopupForTheLastUsedClient(t *testing.T) {
	h := newHarness(t)
	q := h.withQueue()
	armedPane(t, h, `rule "art" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-c"])`)
	h.feed("%1", "\r\ngo now")
	eventually(t, "sent", func() bool { return len(h.sendsFor("art")) == 1 })
	dec := h.sendsFor("art")[0]
	h.d.Warner().Warn(dec, "refused:control_chars")
	if q.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", q.Pending())
	}
	r := h.request(t)
	want := gate.WarnText(dec, "refused:control_chars")
	if r.Kind != "warn" || r.Target != "last_used" || !r.Flag || r.SourceWindow != "@1" || r.SourcePane != "%1" || r.Payload.Text != want {
		t.Errorf("warning request = %+v, want text %q", r, want)
	}
}

func TestRateCapWarningDecisionIsAWarningPopup(t *testing.T) {
	h := newHarness(t)
	q := h.withQueue()
	armedPane(t, h, `rule "art" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-c"])`)
	p := h.d.pane("%1")
	dec := rules.Decision{Rule: h.d.Eng.Rules()[0], Pane: rules.Facts{ID: "%1", Window: "@1"}, Action: "popup", AnchorRow: -1, Warning: true,
		Args: map[string]any{"text": "litty: art paused for 10 min (rate cap)", "target": "last_used"}}
	if p.emit(rules.Event{Pane: dec.Pane}, dec, time.Now()) {
		t.Error("a warning stopped the lower rules")
	}
	if q.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", q.Pending())
	}
	if r := h.request(t); r.Kind != "warn" || !r.Flag || r.Payload.Text != "litty: art paused for 10 min (rate cap)" {
		t.Errorf("rate-cap request = %+v", r)
	}
}

// ---- cycle: sessions, reload, utf-8, cleanup, lock ----

func TestNoControlClientPollsForANewSession(t *testing.T) {
	h := newHarness(t)
	h.start() // the server has no session yet
	if h.liveConn("$1") != nil {
		t.Fatal("a client for a session that does not exist")
	}
	h.addSession("$1", "late")
	eventually(t, "a client for the new session", func() bool { return h.liveConn("$1") != nil })
}

func TestSessionsChangedAddsAndDropsClients(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.start()
	eventually(t, "first client", func() bool { return h.liveConn("$1") != nil })
	h.addSession("$2", "two")
	h.liveConn("$1").event(tmux.Event{Name: "sessions-changed"})
	eventually(t, "second client", func() bool { return h.liveConn("$2") != nil })
	h.mu.Lock()
	h.sessions = h.sessions[1:] // $1 is gone
	h.mu.Unlock()
	h.liveConn("$2").event(tmux.Event{Name: "sessions-changed"})
	eventually(t, "the first client dropped", func() bool { return h.liveConn("$1") == nil })
	if h.liveConn("$2") == nil {
		t.Error("the live session lost its client")
	}
}

func TestLittyCCIsClearedAtStartSetOnAttachAndClearedAtShutdown(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.start()
	eventually(t, "attached", func() bool { return len(h.ranWith("set-option", "-t", "$1", "@litty_cc", "1")) == 1 })
	h.mu.Lock()
	var order []string
	for _, r := range h.runs {
		if r[0] == "set-option" {
			order = append(order, strings.Join(r, " "))
		}
	}
	h.mu.Unlock()
	if len(order) < 2 || order[0] != "set-option -t $1 -u @litty_cc" || order[1] != "set-option -t $1 @litty_cc 1" {
		t.Errorf("set-option order = %q, want the unset before the set", order)
	}
	h.d.Stop()
	if got := h.ranWith("set-option", "-t", "$1", "-u", "@litty_cc"); len(got) != 2 {
		t.Errorf("@litty_cc unsets = %d, want 2 (start and shutdown)", len(got))
	}
}

func TestClientMovedBySwitchClientIsReopenedToItsOwnSession(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.addSession("$2", "two")
	h.addPane("%1", "$1", "@1", "row")
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "row") })
	old := h.liveConn("$1")
	old.event(tmux.Event{Name: "session-changed", Args: []string{"$2", "two"}})
	eventually(t, "a new client to the session", func() bool { return len(h.connsFor("$1")) == 2 && h.liveConn("$1") != old })
	select {
	case <-old.Done():
	default:
		t.Error("the moved client was not closed")
	}
	// Its panes are reseeded through the new client.
	eventually(t, "reseeded through the new client", func() bool { return h.liveConn("$1").captures("%1") == 1 })
	// The attach's own %session-changed names the client's session: not a move.
	cur := h.liveConn("$1")
	cur.event(tmux.Event{Name: "session-changed", Args: []string{"$1", "one"}})
	never(t, "a reopen for the client's own session", 5*testSettle, func() bool { return len(h.connsFor("$1")) > 2 })
}

func TestServerGoneEndsTheDaemon(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.start()
	eventually(t, "attached", func() bool { return h.liveConn("$1") != nil })
	h.mu.Lock()
	h.listErr = fmt.Errorf("no server running")
	h.mu.Unlock()
	h.liveConn("$1").Close()
	select {
	case <-h.d.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the daemon did not notice that the server is gone")
	}
}

func TestReloadWritesTheResultAndKeepsOldRulesOnError(t *testing.T) {
	h := newHarness(t)
	if err := os.MkdirAll(h.d.RulesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	good := `rule "a" [program: bash] { true } -> keys(keys=["C-c"])`
	rf := filepath.Join(h.d.RulesDir, "a.rules")
	if err := os.WriteFile(rf, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.d.Reload(); err != nil {
		t.Fatal(err)
	}
	res := filepath.Join(h.d.SRunDir, "reload.result")
	if b, err := os.ReadFile(res); err != nil || strings.TrimSpace(string(b)) != "ok" {
		t.Fatalf("reload.result = %q, %v; want ok", b, err)
	}
	if n := len(h.d.Eng.Rules()); n != 1 {
		t.Fatalf("rules = %d, want 1", n)
	}
	if err := os.WriteFile(rf, []byte(`rule "a" [program: bash] { true } -> keys(keys=["Enter"])`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.d.Reload(); err == nil {
		t.Error("a bad rule file reloaded without an error")
	}
	if b, _ := os.ReadFile(res); strings.TrimSpace(string(b)) == "ok" || !strings.Contains(string(b), "Enter") {
		t.Errorf("reload.result = %q, want the error naming Enter", b)
	}
	if n := len(h.d.Eng.Rules()); n != 1 {
		t.Errorf("rules after a failed reload = %d, want the old set of 1", n)
	}
}

func TestUTF8CheckCreatesAndRemovesTheMarker(t *testing.T) {
	h := newHarness(t)
	marker := filepath.Join(h.d.SRunDir, "no-utf8")
	env := "C"
	h.d.Getenv = func(string) string { return env }
	var clients []tmux.ClientInfo
	h.d.Clients = func() ([]tmux.ClientInfo, error) { return clients, nil }
	exists := func() bool { _, err := os.Stat(marker); return err == nil }

	h.d.checkUTF8()
	if !exists() {
		t.Error("no client and no UTF-8 locale: marker missing")
	}
	clients = []tmux.ClientInfo{{Name: "c", UTF8: true}}
	h.d.checkUTF8()
	if exists() {
		t.Error("a UTF-8 client: marker still there")
	}
	clients = nil
	env = "en_US.utf8"
	h.d.checkUTF8()
	if exists() {
		t.Error("a UTF-8 locale: marker still there")
	}
	env = "C"
	h.d.checkUTF8()
	if !exists() {
		t.Error("marker not created again")
	}
}

func TestStartCleansLeftoverRequestAndRunFiles(t *testing.T) {
	h := newHarness(t)
	srun := h.d.SRunDir
	for _, d := range []string{"req", "runs"} {
		if err := os.MkdirAll(filepath.Join(srun, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(srun, rel), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("req/111.json", "{}")
	write("req/111.started", "")
	write("runs/10.json", `{"argv":["x"],"cwd":"/","show":"background","state":"running"}`) // window alive
	write("runs/11.json", `{"argv":["x"],"cwd":"/","show":"background","state":"running"}`) // window gone
	write("runs/12.json", `{"argv":["x"],"cwd":"/","show":"background","state":"running"}`) // window is a plain shell
	write("runs/13.json", `{"argv":["x"],"cwd":"/","show":"popup","state":"starting"}`)     // popup run: left alone
	h.mu.Lock()
	h.windowsOut = "@20\tlitty-10\t@LITTY@ run-exec --window 10\n@21\tlitty-12\t-bash\n@22\tstray\tbash\n"
	h.mu.Unlock()
	h.addSession("$1", "main")
	h.start()
	for _, gone := range []string{"req/111.json", "req/111.started", "runs/11.json", "runs/12.json"} {
		if _, err := os.Stat(filepath.Join(srun, gone)); err == nil {
			t.Errorf("%s was not removed", gone)
		}
	}
	for _, kept := range []string{"runs/10.json", "runs/13.json"} {
		if _, err := os.Stat(filepath.Join(srun, kept)); err != nil {
			t.Errorf("%s was removed: %v", kept, err)
		}
	}
	// The windows without a run file are killed: the plain shell of run 12 and the stray one.
	killed := map[string]bool{}
	for _, r := range h.ranWith("kill-window") {
		killed[r[len(r)-1]] = true
	}
	if !killed["@21"] || !killed["@22"] || killed["@20"] {
		t.Errorf("killed windows = %v, want @21 and @22 only", killed)
	}
}

func TestLockIsExclusiveAndKeepsTheHoldersPID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	f1, err := Lock(path, 2, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); strings.TrimSpace(string(b)) != strconv.Itoa(os.Getpid()) {
		t.Errorf("lock file holds %q, want this pid", b)
	}
	start := time.Now()
	f2, err := Lock(path, 3, 20*time.Millisecond)
	if err != ErrLocked || f2 != nil {
		t.Fatalf("second Lock = %v, %v; want ErrLocked", f2, err)
	}
	if time.Since(start) < 40*time.Millisecond {
		t.Errorf("gave up after %v: want 3 attempts 20ms apart", time.Since(start))
	}
	if b, _ := os.ReadFile(path); strings.TrimSpace(string(b)) != strconv.Itoa(os.Getpid()) {
		t.Errorf("a failed attempt touched the lock file: %q", b)
	}
	f1.Close()
	f3, err := Lock(path, 1, time.Millisecond)
	if err != nil {
		t.Fatalf("Lock after release: %v", err)
	}
	f3.Close()
}

func TestOwnPathMustBeShellSafe(t *testing.T) {
	for _, ok := range []string{"/opt/litty", "/home/u/.local/bin/litty", "/a_b-c/d.e"} {
		if err := checkBin(ok); err != nil {
			t.Errorf("checkBin(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"/opt/my litty", "/opt/lit$ty", "/opt/lit'ty", "/opt/lit;ty", "", "rel/litty"} {
		if err := checkBin(bad); err == nil {
			t.Errorf("checkBin(%q) = nil, want an error", bad)
		}
	}
}

func TestRunDecisionInTheBackgroundStartsALittyWindowAndScreenTextDashIsRefused(t *testing.T) {
	h := newHarness(t)
	h.withQueue()
	armedPane(t, h, `rule "bg" [program: bash, prompt_rows: 1] { has_keyword(["GO BG"]) } -> run(argv=["make", "all"], show="background")
rule "dash" [program: bash, prompt_rows: 1] { matches("(?m)^RUN (.*)$") } -> run(argv=["echo", extract("(?m)^RUN (.*)$")])`)
	h.feed("%1", "\r\nGO BG")
	eventually(t, "background run started", func() bool { return len(h.auditFor("bg")) == 1 })
	if got := h.auditFor("bg")[0]; got.Result != "started" || got.Action != "run" {
		t.Errorf("audit = %+v", got)
	}
	if got := h.ranWith("new-window", "-d", "-t", "=_litty:"); len(got) != 1 || !strings.HasSuffix(got[0][len(got[0])-1], " run-exec --window "+strings.TrimSuffix(filepath.Base(globOne(t, h.d.SRunDir, "runs")), ".json")) {
		t.Errorf("new-window calls = %v", got)
	}
	h.feed("%1", "\r\nRUN -rf")
	eventually(t, "dash refused", func() bool { return len(h.auditFor("dash")) == 1 })
	if got := h.auditFor("dash")[0]; got.Result != "refused:dash_arg" {
		t.Errorf("audit = %+v", got)
	}
	if files, _ := filepath.Glob(filepath.Join(h.d.SRunDir, "runs", "*.json")); len(files) != 1 {
		t.Errorf("run files = %v, want only the background one", files)
	}
}

// globOne returns the only file of dir/sub.
func globOne(t *testing.T, dir, sub string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, sub, "*.json"))
	if len(files) != 1 {
		t.Fatalf("%s files = %v", sub, files)
	}
	return files[0]
}

// ---- cycle: real wiring ----

func TestNewWiresTheRealParts(t *testing.T) {
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	d := New("/opt/litty", "/run/fake-sock")
	if d.Bin != "/opt/litty" || d.SRunDir != config.ServerRunDir("/run/fake-sock") || d.RulesDir != config.RulesDir() {
		t.Errorf("paths = %q %q %q", d.Bin, d.SRunDir, d.RulesDir)
	}
	g, ok := d.Sender.(*gate.Gate)
	if !ok || g.Warner == nil || g.Eng != d.Eng {
		t.Errorf("Sender = %#v, want a gate over the daemon's engine with the popup warner", d.Sender)
	}
	if g != nil && g.Idle == nil {
		t.Error("the gate has no idle-time source for its re-check")
	}
	if d.Starter == nil {
		t.Error("Starter is not set")
	}
	if d.Queue == nil || d.Queue.Bin != "/opt/litty" || d.Queue.Dir != d.SRunDir || d.Queue.IgnoreBell == nil || d.Queue.Cleanup == nil {
		t.Errorf("Queue = %+v", d.Queue)
	}
	if d.SettleTime != Settle || d.SettleCapTime != SettleCap || d.TickTime != Tick || d.ArmQuietTime != ArmQuiet || d.ArmMaxTime != ArmMax || d.PollTime != SessionPoll || d.ReopenTime != ReopenGap {
		t.Error("timings are not the design's constants")
	}
	for name, f := range map[string]bool{"Open": d.Open != nil, "Run": d.Run != nil, "PaneFacts": d.PaneFacts != nil, "Clients": d.Clients != nil,
		"TPGID": d.TPGID != nil, "Command": d.Command != nil, "Project": d.Project != nil, "Getenv": d.Getenv != nil, "Now": d.Now != nil, "Audit": d.Audit != nil, "Log": d.Log != nil} {
		if !f {
			t.Errorf("%s is not set", name)
		}
	}
	// An empty model is refused by the Jev client before any request, so this
	// proves the backend is Jev without a network call.
	if _, err := d.ask("r", "%1", "", "q", nil, "", nil, 0.9, 0.2); err == nil || !strings.Contains(err.Error(), "jev") || d.Jev == nil {
		t.Errorf("the model backend is not the Jev client: %v", err)
	}
}

func TestIgnoreBellGoesToTheOwningClient(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	h.addPane("%1", "$1", "@1", "row")
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "row") })
	h.d.ignoreBell("%1")
	h.d.ignoreBell("%77") // unknown pane: nothing happens
	c := h.liveConn("$1")
	c.mu.Lock()
	got := append([]string(nil), c.bells...)
	c.mu.Unlock()
	if !reflect.DeepEqual(got, []string{"%1"}) {
		t.Errorf("bells = %v, want [%%1]", got)
	}
}

func TestServeStopsAtServerGoneAndOnContextCancel(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "one")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.d.Serve(ctx) }()
	eventually(t, "attached", func() bool { return h.liveConn("$1") != nil })
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve = %v on cancel, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
	if got := h.ranWith("set-option", "-t", "$1", "-u", "@litty_cc"); len(got) != 2 {
		t.Errorf("shutdown did not clear @litty_cc (unsets = %d)", len(got))
	}
}

func TestStartWithTheServerAlreadyGoneIsAnOrdinaryEnd(t *testing.T) {
	h := newHarness(t)
	h.listErr = fmt.Errorf("no server running")
	if err := h.d.Serve(context.Background()); err != nil {
		t.Fatalf("Serve = %v, want nil (the server is gone: exit 0)", err)
	}
	select {
	case <-h.d.Done():
	default:
		t.Error("Done is not closed")
	}
}

// A tmux server that has no session yet (the snippet's run-shell -b runs during
// config load) is "no panes yet", not a failure: the daemon starts, and the
// first session that appears gets its control client and its panes.
func TestStartOnAServerWithoutSessionsWaitsForTheFirstSession(t *testing.T) {
	h := newHarness(t)
	if err := h.d.Start(); err != nil {
		t.Fatalf("Start on a server without sessions = %v, want nil", err)
	}
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "hello world")
	eventually(t, "the first session gets a control client", func() bool { return h.liveConn("$1") != nil })
	eventually(t, "its pane is seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "hello world") })
}

// kill-session tells the other clients %unlinked-window-close, never
// %window-close. The panes go only when the window no longer exists anywhere.
func TestUnlinkedWindowCloseFreesPanesOfAWindowThatIsGone(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "one")
	h.addPane("%2", "$1", "@2", "two")
	h.start()
	eventually(t, "seeded", func() bool {
		return strings.HasPrefix(h.paneText("%1"), "one") && strings.HasPrefix(h.paneText("%2"), "two")
	})
	c := h.liveConn("$1")
	h.mu.Lock()
	h.allWindows = "@1\n" // @2 died with its session; @1 is still linked somewhere
	h.mu.Unlock()
	c.event(tmux.Event{Name: "unlinked-window-close", Args: []string{"@1"}})
	c.event(tmux.Event{Name: "unlinked-window-close", Args: []string{"@2"}})
	eventually(t, "the pane of the dead window freed", func() bool { return !h.d.known("%2") })
	eventually(t, "the free logged with the pane and the reason", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return slices.ContainsFunc(h.logs, func(l string) bool {
			return strings.Contains(l, "%2") && strings.Contains(l, "freed") && strings.Contains(l, "window closed")
		})
	})
	if !h.d.known("%1") {
		t.Error("a pane of a window that is only unlinked from one session was freed")
	}
}

func TestIdleSecondsIsTimeSinceThePanesLastOutput(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "one")
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "one") })
	p := h.d.pane("%1")
	p.mu.Lock()
	p.lastOut = h.d.Now().Add(-90 * time.Second)
	p.mu.Unlock()
	if got := h.d.idleSeconds("%1"); got < 90 || got > 95 {
		t.Errorf("idleSeconds = %d, want about 90", got)
	}
	if got := h.d.idleSeconds("%99"); got != 0 {
		t.Errorf("idleSeconds of an unknown pane = %d, want 0", got)
	}
}

// Agents such as Claude blink a marker above their prompt for ever, so the rows
// above the live region are never still: the pane arms ArmMax after the
// disarm anyway.
func TestPaneWhoseRowsAboveNeverSettleArmsAtTheMaximum(t *testing.T) {
	h := newHarness(t)
	h.addSession("$1", "main")
	h.addPane("%1", "$1", "@1", "* busy", "", "", "", "$ ")
	h.mu.Lock()
	h.panes["%1"].cmd = "claude"
	h.mu.Unlock()
	h.loadRules(keysRule)
	h.start()
	eventually(t, "seeded", func() bool { return strings.HasPrefix(h.paneText("%1"), "* busy") })
	start := time.Now()
	stopBlink := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for on := true; ; on = !on {
			mark := "*"
			if !on {
				mark = " "
			}
			h.feed("%1", "\x1b7\x1b[1;1H"+mark+"\x1b8")
			select {
			case <-stopBlink:
				return
			case <-time.After(testArm / 6):
			}
		}
	}()
	defer func() { close(stopBlink); <-done }()
	never(t, "arming before the maximum", testArmMax-testArm/3, func() bool { return h.d.armed("%1") })
	eventually(t, "armed at the maximum", func() bool { return h.d.armed("%1") })
	if el := time.Since(start); el > 2*testArmMax {
		t.Errorf("armed after %v, want about %v", el, testArmMax)
	}
	close(stopBlink)
	<-done
	stopBlink, done = make(chan struct{}), make(chan struct{})
	close(done) // the deferred wait has nothing left to stop
	h.feed("%1", "\r\nProceed?")
	eventually(t, "a prompt drawn after the maximum arm fires", func() bool { return len(h.sendsFor("ok")) == 1 })
}

// A panic while a decision runs (here in the sender) must not kill the
// daemon: the decision is refused as internal_error and the panic is logged.
func TestPanicInADecisionIsRefusedAndLogged(t *testing.T) {
	h := newHarness(t)
	h.mu.Lock()
	h.sendFn = func(rules.Decision) gate.Result { panic("boom") }
	h.mu.Unlock()
	armedPane(t, h, `rule "art" [program: bash, prompt_rows: 1] { has_keyword(["go now"]) } -> keys(keys=["C-c"])`)
	h.feed("%1", "\r\ngo now")
	eventually(t, "refused audit", func() bool {
		a := h.auditFor("art")
		return len(a) == 1 && a[0].Result == "refused:internal_error"
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.ContainsFunc(h.logs, func(s string) bool { return strings.Contains(s, "panic") && strings.Contains(s, "boom") }) {
		t.Errorf("no panic in the log: %v", h.logs)
	}
}

// A panic inside the engine's evaluation (injected through the model backend,
// which Eval calls) must not kill the daemon: the pane worker logs it and
// the pane keeps evaluating later events.
func TestPanicInEvaluationIsLoggedAndThePaneKeepsWorking(t *testing.T) {
	h := newHarness(t)
	h.mu.Lock()
	h.askFn = func(string) (any, error) { panic("eval boom") }
	h.mu.Unlock()
	armedPane(t, h, `rule "m" [program: bash, prompt_rows: 1] { has_keyword(["ask me"]) && llm("really?") } -> keys(keys=["C-c"])
rule "plain" [program: bash, prompt_rows: 1] { has_keyword(["plain now"]) } -> keys(keys=["C-d"])`)
	h.feed("%1", "\r\nask me")
	eventually(t, "panic logged", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return slices.ContainsFunc(h.logs, func(s string) bool { return strings.Contains(s, "eval boom") })
	})
	h.feed("%1", "\r\nplain now")
	eventually(t, "later prompt still handled", func() bool { return len(h.sendsFor("plain")) == 1 })
}
