package popup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"litty/internal/audit"
	"litty/internal/tmux"
)

// harness is a Queue whose tmux operations are recorded fakes.
type harness struct {
	t  *testing.T
	q  *Queue
	mu sync.Mutex

	clients []tmux.ClientInfo
	opened  []string // "<client> <command>"
	reqSeen []Request
	started bool          // fake body creates .started
	hold    chan struct{} // when set, the popup stays open until closed
	runs    []string
	sizes   [][2]int // w, h of each popup opened
	audits  []audit.Entry
	order   []string // "bell-ignore", "bell-write"
	tty     string
	cleaned []Request
	now     time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, started: true, now: time.Unix(1_800_000_000, 0), tty: filepath.Join(t.TempDir(), "tty")}
	if err := os.WriteFile(h.tty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	q := New(t.TempDir(), "/opt/litty")
	q.Clients = func() ([]tmux.ClientInfo, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		return append([]tmux.ClientInfo(nil), h.clients...), nil
	}
	q.Popup = func(client, cmd string, w, hh int) (func() error, error) {
		h.mu.Lock()
		h.opened = append(h.opened, client+" "+cmd)
		h.sizes = append(h.sizes, [2]int{w, hh})
		// The request file must already name the client.
		fields := strings.Fields(cmd)
		id := fields[len(fields)-1]
		var r Request
		b, err := os.ReadFile(filepath.Join(q.Dir, "req", id+".json"))
		if err == nil {
			err = json.Unmarshal(b, &r)
		}
		if err != nil {
			t.Errorf("request file at popup start: %v", err)
		}
		h.reqSeen = append(h.reqSeen, r)
		hold, started := h.hold, h.started
		h.mu.Unlock()
		if started {
			_ = os.WriteFile(filepath.Join(q.Dir, "req", id+".started"), nil, 0o600)
		}
		return func() error {
			if hold != nil {
				<-hold
			}
			return nil
		}, nil
	}
	q.Run = func(args ...string) (string, error) {
		h.mu.Lock()
		h.runs = append(h.runs, strings.Join(args, " "))
		h.mu.Unlock()
		return "", nil
	}
	q.Facts = func(pane string) (tmux.Facts, error) { return tmux.Facts{TTY: h.tty}, nil }
	q.IgnoreBell = func(pane string) { h.order = append(h.order, "bell-ignore "+pane) }
	q.Audit = func(e audit.Entry) {
		h.mu.Lock()
		h.audits = append(h.audits, e)
		h.mu.Unlock()
	}
	q.Cleanup = func(r Request) { h.cleaned = append(h.cleaned, r) }
	q.Now = func() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }
	h.q = q
	return h
}

func (h *harness) wait()        { h.q.wg.Wait() }
func (h *harness) nOpened() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.opened) }
func (h *harness) setClients(cs ...tmux.ClientInfo) {
	h.mu.Lock()
	h.clients = cs
	h.mu.Unlock()
}
func (h *harness) reqFiles() []string {
	m, _ := filepath.Glob(filepath.Join(h.q.Dir, "req", "*"))
	return m
}

func client(name, window string, activity int64) tmux.ClientInfo {
	return tmux.ClientInfo{Name: name, Activity: activity, Session: "work", Window: window, Pane: "%1"}
}

func TestLastUsedWaitsForAClient(t *testing.T) {
	h := newHarness(t)
	if err := h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: "a"}}); err != nil {
		t.Fatal(err)
	}
	if h.nOpened() != 0 {
		t.Fatal("popup opened with no client attached")
	}
	if len(h.reqFiles()) == 0 {
		t.Fatal("request file missing while waiting")
	}
	h.setClients(client("/dev/pts/1", "@1", 10))
	h.q.Deliver()
	h.wait()
	if h.nOpened() != 1 {
		t.Fatalf("opened %d popups, want 1", h.nOpened())
	}
	if !strings.HasPrefix(h.opened[0], "/dev/pts/1 /opt/litty warn --req ") {
		t.Errorf("command: %q", h.opened[0])
	}
	if len(h.reqFiles()) != 0 {
		t.Errorf("files left after a finished popup: %v", h.reqFiles())
	}
}

func TestSourceRequestShownAtOnceOnItsWindow(t *testing.T) {
	h := newHarness(t)
	h.setClients(client("c-other", "@9", 99), client("c-src", "@2", 5))
	_ = h.q.Add(Request{Kind: "warn", Target: "source", SourceWindow: "@2", SourcePane: "%7", Payload: Payload{Text: "x"}})
	h.wait()
	if h.nOpened() != 1 || !strings.HasPrefix(h.opened[0], "c-src /opt/litty warn --req ") {
		t.Fatalf("opened: %q", h.opened)
	}
	// A source request is never shown on a client whose window differs.
	h.setClients(client("c-other", "@9", 99))
	_ = h.q.Add(Request{Kind: "warn", Target: "source", SourceWindow: "@2", SourcePane: "%7"})
	h.wait()
	if h.nOpened() != 1 {
		t.Errorf("source request shown on the wrong window: %q", h.opened)
	}
}

func TestClientNameInRequestFileBeforePopupStarts(t *testing.T) {
	h := newHarness(t)
	h.setClients(client("c1", "@1", 1))
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"})
	h.wait()
	if len(h.reqSeen) != 1 || h.reqSeen[0].Client != "c1" {
		t.Fatalf("request at popup start: %+v", h.reqSeen)
	}
	if h.reqSeen[0].ID == 0 || h.reqSeen[0].Created.IsZero() {
		t.Errorf("id/created not set: %+v", h.reqSeen[0])
	}
}

func TestBodyNamesAreFixed(t *testing.T) {
	for kind, want := range map[string]string{"warn": "warn", "popup": "warn --plain", "run": "run-exec"} {
		h := newHarness(t)
		h.setClients(client("c1", "@1", 1))
		_ = h.q.Add(Request{Kind: kind, Target: "last_used"})
		h.wait()
		var id int64
		if len(h.reqSeen) == 1 {
			id = h.reqSeen[0].ID
		}
		if exp := fmt.Sprintf("c1 /opt/litty %s --req %d", want, id); len(h.opened) != 1 || h.opened[0] != exp {
			t.Errorf("%s: %q, want %q", kind, h.opened, exp)
		}
	}
	h := newHarness(t)
	if err := h.q.Add(Request{Kind: "bogus", Target: "last_used"}); err == nil {
		t.Error("unknown kind accepted")
	}
	if err := h.q.Add(Request{Kind: "warn", Target: "elsewhere"}); err == nil {
		t.Error("unknown target accepted")
	}
}

func TestNoMarkerReturnsRequestToFrontAndSkipsClient(t *testing.T) {
	h := newHarness(t)
	h.started = false
	h.setClients(client("c1", "@1", 1))
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: "first"}})
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: "second"}})
	h.wait()
	if h.nOpened() != 1 {
		t.Fatalf("a client that showed nothing was retried in a loop: %d opens", h.nOpened())
	}
	if len(h.reqFiles()) != 4-2 { // two .json files, no markers, nothing deleted
		t.Errorf("request files: %v", h.reqFiles())
	}
	// The next tick retries, and the first request is again the one tried.
	h.started = true
	h.q.Deliver()
	h.wait()
	if h.nOpened() < 2 || h.reqSeen[1].Payload.Text != "first" {
		t.Fatalf("front of queue not retried first: %+v", h.reqSeen)
	}
}

func TestShowingClientGetsNoSecondPopup(t *testing.T) {
	h := newHarness(t)
	h.hold = make(chan struct{})
	h.setClients(client("c1", "@1", 1))
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"})
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"})
	h.q.Deliver()
	if h.nOpened() != 1 {
		t.Fatalf("second popup on a busy client: %d", h.nOpened())
	}
	close(h.hold) // first popup ends; the goroutine delivers the second
	h.wait()
	if h.nOpened() != 2 {
		t.Errorf("queued request not delivered after the popup ended: %d", h.nOpened())
	}
}

func TestLastUsedGoesToMostActiveClientAndIgnoresLittyClients(t *testing.T) {
	h := newHarness(t)
	engine := client("c-engine", "@5", 1000)
	engine.Session = "_litty"
	h.setClients(client("c-old", "@1", 10), client("c-new", "@2", 20), engine)
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"})
	h.wait()
	if len(h.opened) != 1 || !strings.HasPrefix(h.opened[0], "c-new ") {
		t.Fatalf("opened %q, want c-new", h.opened)
	}
}

func TestSourceBeforeLastUsedAndOldestFirst(t *testing.T) {
	h := newHarness(t)
	h.hold = make(chan struct{})
	h.setClients()
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: "lu"}})
	_ = h.q.Add(Request{Kind: "warn", Target: "source", SourceWindow: "@1", Payload: Payload{Text: "s1"}})
	_ = h.q.Add(Request{Kind: "warn", Target: "source", SourceWindow: "@1", Payload: Payload{Text: "s2"}})
	h.setClients(client("c1", "@1", 1))
	h.q.Deliver()
	if len(h.reqSeen) != 1 || h.reqSeen[0].Payload.Text != "s1" {
		t.Fatalf("first shown: %+v", h.reqSeen)
	}
	close(h.hold)
	h.wait()
	if len(h.reqSeen) != 3 || h.reqSeen[1].Payload.Text != "s2" || h.reqSeen[2].Payload.Text != "lu" {
		t.Errorf("order: %+v", h.reqSeen)
	}
}

func TestExpiredRequestsAreDroppedAndAudited(t *testing.T) {
	h := newHarness(t)
	_ = h.q.Add(Request{Kind: "run", Target: "last_used", Rule: "r1", SourcePane: "%4", Payload: Payload{RunID: 3}})
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"}) // stays: it is younger
	h.mu.Lock()
	h.now = h.now.Add(31 * time.Minute)
	h.mu.Unlock()
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: "young"}})
	h.q.Deliver()
	if len(h.audits) != 2 || h.audits[0].Result != "expired" || h.audits[0].Rule != "r1" || h.audits[0].Pane != "%4" || h.audits[0].Action != "run" {
		t.Fatalf("audits: %+v", h.audits)
	}
	if len(h.cleaned) != 2 || h.cleaned[0].Kind != "run" {
		t.Errorf("cleanup hook: %+v", h.cleaned)
	}
	if n := len(h.reqFiles()); n != 1 {
		t.Errorf("%d request files left, want the 1 young one: %v", n, h.reqFiles())
	}
}

func TestQueueLimitDropsOldest(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < MaxQueue+1; i++ {
		if err := h.q.Add(Request{Kind: "warn", Target: "last_used", Payload: Payload{Text: fmt.Sprint(i)}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.audits) != 1 || h.audits[0].Result != "dropped" {
		t.Fatalf("audits: %+v", h.audits)
	}
	if n := len(h.reqFiles()); n != MaxQueue {
		t.Errorf("%d files, want %d", n, MaxQueue)
	}
	h.setClients(client("c1", "@1", 1))
	h.q.Deliver()
	h.wait()
	if h.reqSeen[0].Payload.Text != "1" {
		t.Errorf("oldest request was not the one dropped: first shown %q", h.reqSeen[0].Payload.Text)
	}
}

func TestFlagIgnoresBellBeforeWritingIt(t *testing.T) {
	h := newHarness(t)
	h.q.IgnoreBell = func(pane string) {
		b, _ := os.ReadFile(h.tty)
		h.order = append(h.order, fmt.Sprintf("ignore %s tty=%d", pane, len(b)))
	}
	_ = h.q.Add(Request{Kind: "warn", Target: "source", Flag: true, SourceWindow: "@3", SourcePane: "%8", Payload: Payload{Text: "t"}})
	b, _ := os.ReadFile(h.tty)
	if string(b) != "\a" {
		t.Errorf("tty got %q, want one BEL", b)
	}
	if len(h.order) != 1 || h.order[0] != "ignore %8 tty=0" {
		t.Errorf("IgnoreBell must run before the BEL is written: %v", h.order)
	}
	found := false
	for _, r := range h.runs {
		if r == "set-option -w -t @3 @litty_attention 1" {
			found = true
		}
	}
	if !found {
		t.Errorf("attention not set: %v", h.runs)
	}
}

func TestAttentionClearedWhenWindowHasNoRequest(t *testing.T) {
	h := newHarness(t)
	h.setClients(client("c1", "@3", 1))
	_ = h.q.Add(Request{Kind: "warn", Target: "source", Flag: true, SourceWindow: "@3", SourcePane: "%8"})
	h.wait()
	var cleared int
	for _, r := range h.runs {
		if r == "set-option -wu -t @3 @litty_attention" {
			cleared++
		}
	}
	if cleared != 1 {
		t.Errorf("attention cleared %d times: %v", cleared, h.runs)
	}
}

func TestStartedMarkerPathAndMode(t *testing.T) {
	dir := t.TempDir()
	if err := MarkStarted(dir, 42); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "req", "42.started"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("marker: %v %v", st, err)
	}
}

func TestRequestFileMode(t *testing.T) {
	h := newHarness(t)
	_ = h.q.Add(Request{Kind: "warn", Target: "last_used"})
	for _, f := range h.reqFiles() {
		if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %o", f, st.Mode().Perm())
		}
	}
	b, _ := os.ReadFile(h.reqFiles()[0])
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"id", "kind", "created", "target", "source_window", "source_pane", "flag", "client", "payload"} {
		if _, ok := m[k]; !ok {
			t.Errorf("request file lacks %q: %s", k, b)
		}
	}
}

func TestPopupSizedToTextRunStaysFullAndArgvHoldsNoText(t *testing.T) {
	secret := "SECRET sentence with spaces"
	for kind, want := range map[string][2]int{"warn": {44, 7}, "popup": {30, 7}, "run": {0, 0}} {
		h := newHarness(t)
		c := client("c1", "@1", 1)
		c.Width, c.Height = 200, 50
		h.setClients(c)
		_ = h.q.Add(Request{Kind: kind, Target: "last_used", Payload: Payload{Text: "hello world"}})
		h.wait()
		if len(h.sizes) != 1 || h.sizes[0] != want {
			t.Errorf("%s: size %v, want %v", kind, h.sizes, want)
		}
		if strings.Contains(h.opened[0], "hello") || strings.Contains(h.opened[0], secret) {
			t.Errorf("%s: text in the command: %q", kind, h.opened[0])
		}
	}
}
