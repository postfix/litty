package daemon

import (
	"fmt"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"litty/internal/audit"
	"litty/internal/gate"
	"litty/internal/popup"
	"litty/internal/rules"
	"litty/internal/screen"
	"litty/internal/tmux"
)

// Output phases of a pane around a seed.
const (
	phaseDiscard = iota // not seeded, or a seed is waiting for its capture: drop output
	phaseBuffer         // the capture was taken: keep output, replay it after the seed
	phaseLive           // feed output to the emulator
)

// pane is one watched pane. Its mutex is the pane lock of the design.
type pane struct {
	d  *Daemon
	id string

	sig  chan struct{} // one-item signal to the worker
	quit chan struct{}

	mu sync.Mutex
	// Everything below is guarded by mu.
	scr       *screen.Screen
	owner     *client
	reporters map[*client]bool
	windows   map[string]bool
	freed     bool
	phase     int
	buf       [][]byte
	needSeed  bool
	fresh     bool
	sw, sh    int // the emulator's size
	lw, lh    int // the size in the last visible layout
	lastOut   time.Time

	changed    bool // output arrived since the last settled step
	tick       bool // an idle tick is waiting
	factsDirty bool // the subscription reported a change: read the facts again
	facts      tmux.Facts
	factsOK    bool
	project    string
	cmd        string // the resolved program
	tpgid      int    // the foreground group cmd was resolved from

	armed     bool
	whole     bool // the next arming suppresses the whole screen
	sawChange bool // a program change this daemon saw: arming posts the live region
	aboveSet  bool
	aboveSig  string // the rows above the live region
	aboveFrom time.Time
	disarmed  time.Time // when the pane last became disarmed (the fallback clock)
	armT      *time.Timer
}

func newPane(d *Daemon, id string, fresh bool) *pane {
	p := &pane{d: d, id: id, sig: make(chan struct{}, 1), quit: make(chan struct{}),
		reporters: map[*client]bool{}, windows: map[string]bool{}, fresh: fresh,
		sawChange: fresh, factsDirty: true, disarmed: d.Now()}
	go p.run()
	return p
}

// signal wakes the worker; an unread signal is replaced, not queued.
func (p *pane) signal() {
	select {
	case p.sig <- struct{}{}:
	default:
	}
}

// report records that a client reports the pane. The first reporter owns it
// and the pane is seeded through it.
func (p *pane) report(cl *client) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reportLocked(cl)
}

func (p *pane) reportLocked(cl *client) {
	if p.freed {
		return
	}
	p.reporters[cl] = true
	if p.owner == nil {
		p.owner = cl
		p.needSeed = true
		p.signal()
	}
}

// requestSeed reseeds an owned pane (after %pause).
func (p *pane) requestSeed(cl *client) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner == cl {
		p.needSeed = true
		p.signal()
	}
}

// layoutSize records the pane's size in the visible layout and reseeds an
// owned pane whose emulator has another size.
func (p *pane) layoutSize(w, h int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	moved := p.lw != w || p.lh != h
	p.lw, p.lh = w, h
	if moved && p.scr != nil && p.owner != nil && (p.sw != w || p.sh != h) {
		p.needSeed = true
		p.signal()
	}
}

// leaveWindow removes a window from the pane and reports whether it is now in
// no window at all.
func (p *pane) leaveWindow(win string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.windows, win)
	return len(p.windows) == 0
}

// dropClient forgets an ended client. If it owned the pane, another client
// that reported it takes over and the pane is reseeded; with none, the next
// client to report it does.
func (p *pane) dropClient(cl *client) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.reporters, cl)
	if p.owner != cl {
		return
	}
	p.owner = nil
	p.phase = phaseDiscard
	for other := range p.reporters {
		p.owner = other
		p.needSeed = true
		p.signal()
		break
	}
}

// free releases the pane's state and stops its worker; reason goes to the log.
func (p *pane) free(reason string) {
	p.mu.Lock()
	if p.freed {
		p.mu.Unlock()
		return
	}
	p.freed = true
	close(p.quit)
	if p.scr != nil {
		p.scr.Close()
		p.scr = nil
	}
	if p.armT != nil {
		p.armT.Stop()
	}
	p.mu.Unlock()
	p.d.logf("pane %s freed: %s", p.id, reason)
	if p.d.Eng != nil {
		p.d.Eng.Forget(p.id)
	}
}

// output is called by the reader of a client with the pane's output. Only the
// owner's output counts.
func (p *pane) output(cl *client, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.freed {
		return
	}
	p.reportLocked(cl)
	if p.owner != cl {
		return
	}
	switch p.phase {
	case phaseBuffer:
		p.buf = append(p.buf, append([]byte(nil), data...))
	case phaseLive:
		p.scr.Feed(data)
		p.lastOut = p.d.Now()
		p.changed = true
		p.signal()
	}
}

// run is the pane's worker: it handles one wake-up at a time, so the actions
// for one pane are never concurrent.
func (p *pane) run() {
	for {
		select {
		case <-p.sig:
			p.safeProcess()
		case <-p.quit:
			return
		}
	}
}

// safeProcess runs one wake-up and turns a panic into a log entry, so a bug
// in one pane's evaluation cannot kill the daemon. The worker goes on with the
// next wake-up; a panic raised while p.mu was held would leave it locked.
func (p *pane) safeProcess() {
	defer func() {
		if r := recover(); r != nil {
			p.d.logf("panic in the worker of %s: %v\n%s", p.id, r, debug.Stack())
		}
	}()
	p.process()
}

// process is one wake-up of the worker: read changed facts, seed if asked,
// let output settle, then arm the pane or evaluate an event.
func (p *pane) process() {
	p.mu.Lock()
	dirty := p.factsDirty && !p.freed
	p.mu.Unlock()
	if dirty {
		p.refreshFacts()
	}
	p.mu.Lock()
	need := p.needSeed && !p.freed
	p.mu.Unlock()
	if need {
		p.seed()
	}
	p.settle()
	p.step()
}

// refreshFacts reads the pane's exact facts and resolves its program. A
// changed program disarms the pane. The pane gets no events until a read
// succeeds.
func (p *pane) refreshFacts() {
	d := p.d
	f, err := d.PaneFacts(p.id)
	p.mu.Lock()
	p.factsDirty = false
	if err != nil {
		p.factsOK = false
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	cmd := d.Command(f.PID, f.Command)
	tpgid := d.TPGID(f.PID)
	project := d.Project(f.Path)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.facts, p.factsOK, p.project, p.tpgid = f, true, project, tpgid
	if p.cmd != "" && cmd != p.cmd {
		p.programChanged()
	}
	p.cmd = cmd
}

// programChanged disarms the pane: the program this daemon saw start is
// armed again after its screen has been quiet. The caller holds the lock.
func (p *pane) programChanged() {
	p.armed = false
	p.sawChange = true
	p.whole = false
	p.aboveSet = false
	p.disarmed = p.d.Now()
	p.scheduleArm(p.d.ArmQuietTime)
}

// scheduleArm wakes the worker after d to look at arming again.
func (p *pane) scheduleArm(d time.Duration) {
	if p.freed {
		return
	}
	if p.armT == nil {
		p.armT = time.AfterFunc(d, p.signal)
	} else {
		p.armT.Reset(d)
	}
}

// settle waits until the pane's output has been quiet for the settle time,
// but never longer than the cap.
func (p *pane) settle() {
	d := p.d
	start := d.Now()
	for {
		p.mu.Lock()
		changed, last := p.changed, p.lastOut
		p.mu.Unlock()
		if !changed {
			return
		}
		wait := min(d.SettleTime-d.Now().Sub(last), d.SettleCapTime-d.Now().Sub(start))
		if wait <= 0 {
			return
		}
		select {
		case <-time.After(wait):
		case <-p.quit:
			return
		}
	}
}

// liveRegion finds the live region of the screen: the prompt block waiting
// at the cursor with the cursor row and the footer rows below it, or else the
// cursor row and up to prompt_rows rows above it.
func (d *Daemon) liveRegion(rows []string, cursor int) (from, to int) {
	pr, fr := rules.DefaultPromptRows, rules.DefaultFooterRows
	var opts []*regexp.Regexp
	if rs := d.Eng.Rules(); len(rs) > 0 {
		pr, fr = 0, 0
		for _, r := range rs {
			pr, fr = max(pr, r.PromptRows), max(fr, r.FooterRows)
			if r.OptionLine != nil {
				opts = append(opts, r.OptionLine)
			}
		}
	}
	b, why := gate.FindBlock(rows, cursor, pr, fr, opts...)
	if why != "" {
		return max(0, cursor-pr), cursor
	}
	to = max(cursor, b.Last)
	for i := cursor + 1; i < len(rows); i++ {
		if strings.TrimSpace(rows[i]) != "" {
			to = i
		}
	}
	return b.Top, to
}

// rowTexts lists the visible rows. The caller holds the lock.
func (p *pane) rowTexts() []string {
	rs := p.scr.Rows()
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Text
	}
	return out
}

// step runs after output settled or a tick or timer fired. A disarmed pane
// may arm; an armed pane builds an event and evaluates the rules.
func (p *pane) step() {
	d := p.d
	p.mu.Lock()
	if p.freed || p.phase != phaseLive || !p.factsOK || p.scr == nil {
		p.mu.Unlock()
		return
	}
	pid, cached, armed := p.facts.PID, p.tpgid, p.armed
	p.mu.Unlock()
	if armed {
		// A program change can be seen here before the subscription reports it.
		if t := d.TPGID(pid); t != cached {
			p.mu.Lock()
			p.tpgid = t
			p.mu.Unlock()
			p.refreshFacts()
			p.mu.Lock()
			still := p.armed
			p.mu.Unlock()
			if !still {
				return // the event that found the change is dropped
			}
		}
	}
	p.mu.Lock()
	if p.freed || p.phase != phaseLive {
		p.mu.Unlock()
		return
	}
	changed, tick := p.changed, p.tick
	p.changed, p.tick = false, false
	var ev rules.Event
	switch {
	case !p.armed:
		var ok bool
		if ev, ok = p.tryArm(); !ok {
			p.mu.Unlock()
			return
		}
	case changed || tick:
		ev = p.buildEvent(!changed)
	default:
		p.mu.Unlock()
		return
	}
	last := p.lastOut
	p.mu.Unlock()
	d.Eng.Eval(ev, d.ask, func(dec rules.Decision) bool { return p.emit(ev, dec, last) })
}

// buildEvent snapshots the pane for the rules. The caller holds the lock.
func (p *pane) buildEvent(idleTick bool) rules.Event {
	rows := p.rowTexts()
	cr, _ := p.scr.Cursor()
	screenText, screenMap := p.scr.JoinedText()
	ev := rules.Event{Pane: p.rulesFacts(), Screen: screenText, ScreenMap: screenMap, Rows: rows, CursorRow: cr, IdleTick: idleTick}
	if !idleTick {
		ev.NewLines, ev.RowMap = p.scr.TakeChanged()
	}
	return ev
}

func (p *pane) rulesFacts() rules.Facts {
	return rules.Facts{ID: p.id, Session: p.facts.SessionID, Window: p.facts.WindowID,
		Command: p.cmd, CWD: p.facts.Path, Project: p.project,
		IdleSeconds: int(p.d.Now().Sub(p.lastOut) / time.Second)}
}

// tryArm arms the pane once the rows above its live region have been quiet
// for the arming time. It reports an event to evaluate when the arming follows
// a program change this daemon saw. The caller holds the lock.
func (p *pane) tryArm() (rules.Event, bool) {
	d := p.d
	rows := p.rowTexts()
	cr, _ := p.scr.Cursor()
	from, to := d.liveRegion(rows, cr)
	now := d.Now()
	if sig := strings.Join(rows[:from], "\n"); !p.aboveSet || sig != p.aboveSig {
		p.aboveSet, p.aboveSig, p.aboveFrom = true, sig, now
	}
	// Arm when the rows above have been quiet, or ArmMaxTime after the disarm
	// whatever they do (some agents animate a marker above their prompt for
	// ever). Either way the arming is the normal one below.
	left := d.ArmQuietTime - now.Sub(p.aboveFrom)
	if maxLeft := d.ArmMaxTime - now.Sub(p.disarmed); left > 0 && maxLeft > 0 {
		p.scheduleArm(min(left, maxLeft))
		return rules.Event{}, false
	}
	if p.whole {
		d.Eng.Arm(p.id, rows, 0, -1) // an empty live region: everything is suppressed
	} else {
		d.Eng.Arm(p.id, rows, from, to)
	}
	p.scr.TakeChanged()
	p.armed, p.fresh, p.whole = true, false, false
	if !p.sawChange {
		return rules.Event{}, false
	}
	p.sawChange = false
	screenText, screenMap := p.scr.JoinedText()
	ev := rules.Event{Pane: p.rulesFacts(), Screen: screenText, ScreenMap: screenMap, Rows: rows, CursorRow: cr}
	ev.NewLines = strings.Join(rows[from:to+1], "\n")
	for i := from; i <= to; i++ {
		ev.RowMap = append(ev.RowMap, i)
	}
	return ev, true
}

// postTick marks an idle tick for an armed pane.
func (p *pane) postTick() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.armed && !p.freed {
		p.tick = true
		p.signal()
	}
	if !p.factsOK {
		p.factsDirty = true
		p.signal()
	}
}

// emit sends one decision where it belongs and records the result. It
// returns true when the rule stops the lower rules.
func (p *pane) emit(ev rules.Event, dec rules.Decision, builtAt time.Time) bool {
	d := p.d
	if dec.Warning {
		// A rate-cap notice is a warning, not a rule match: nothing to record.
		text, _ := dec.Args["text"].(string)
		d.warn(dec.Rule.Name, ev.Pane, text)
		d.audit(audit.Entry{Rule: dec.Rule.Name, Pane: p.id, Project: ev.Pane.Project, Action: "popup", Result: "popup"})
		return false
	}
	res := gate.Result{Status: "stale"}
	if len(dec.LLMAnswers) == 0 || !p.stale(dec, builtAt) {
		res = p.act(ev, dec)
	}
	d.Eng.Record(dec, res.Status, res.Typed, res.Block.Rows)
	d.audit(audit.Entry{Rule: dec.Rule.Name, Pane: p.id, Project: ev.Pane.Project, Action: dec.Action,
		Result: res.Status, ScreenSHA256: audit.SHA256Hex(ev.Screen)})
	return dec.Rule.StopsAfter(res.Status)
}

// stale reports whether a decision that waited for the model no longer fits
// the pane: its anchor row is gone, or an idle pane has had output since the
// event was built.
func (p *pane) stale(dec rules.Decision, builtAt time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.freed || p.scr == nil {
		return true
	}
	switch dec.AnchorKind {
	case "row":
		want := strings.TrimRight(dec.Anchor, " ")
		for _, r := range p.rowTexts() {
			if strings.TrimRight(r, " ") == want {
				return false
			}
		}
		return true
	case "idle":
		return p.lastOut.After(builtAt)
	}
	return false
}

// act runs one decision through the gate, the popup queue or the program starter.
func (p *pane) act(ev rules.Event, dec rules.Decision) (res gate.Result) {
	d := p.d
	// One bad decision must not take the daemon down: refuse it and log.
	defer func() {
		if r := recover(); r != nil {
			d.logf("panic in %s decision of rule %q on %s: %v\n%s", dec.Action, dec.Rule.Name, p.id, r, debug.Stack())
			res = gate.Result{Status: "refused:internal_error"}
		}
	}()
	switch dec.Action {
	case "type", "keys", "answer":
		return d.Sender.Send(dec)
	case "popup":
		if dec.Rule.DryRun {
			return gate.Result{Status: "would_" + dec.Action}
		}
		if d.Queue == nil {
			return gate.Result{Status: "refused:no_queue"}
		}
		target, _ := dec.Args["target"].(string)
		r := popup.Request{Kind: dec.Action, Target: target, SourceWindow: ev.Pane.Window, SourcePane: p.id,
			Rule: dec.Rule.Name, Project: ev.Pane.Project}
		r.Payload.Text, _ = dec.Args["text"].(string)
		r.Flag = target == "source" // a source popup flags its window
		if err := d.Queue.Add(r); err != nil {
			d.logf("queueing a %s for %s: %v", dec.Action, p.id, err)
			return gate.Result{Status: "refused:queue_failed"}
		}
		return gate.Result{Status: "popup"}
	case "run":
		if dec.Rule.DryRun {
			return gate.Result{Status: "would_run"}
		}
		if d.Starter == nil {
			return gate.Result{Status: "refused:no_starter"}
		}
		return gate.Result{Status: d.Starter.Start(dec)}
	}
	return gate.Result{Status: "refused:not_a_send"}
}

// geometry is the second block of a seed: the pane's size, cursor and screen mode.
type geometry struct {
	h, w, cx, cy int
	alt          bool
}

func parseGeometry(lines []string) (geometry, error) {
	if len(lines) != 1 {
		return geometry{}, fmt.Errorf("geometry is %d lines", len(lines))
	}
	f := strings.Split(lines[0], "\t")
	if len(f) != 5 {
		return geometry{}, fmt.Errorf("geometry has %d fields", len(f))
	}
	var n [5]int
	for i, s := range f {
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 {
			return geometry{}, fmt.Errorf("geometry field %d: %q", i, s)
		}
		n[i] = v
	}
	if n[0] < 1 || n[1] < 1 {
		return geometry{}, fmt.Errorf("geometry %dx%d", n[1], n[0])
	}
	return geometry{h: n[0], w: n[1], cx: n[2], cy: n[3], alt: n[4] == 1}, nil
}

// seed rebuilds the emulator from a capture taken through the owning client.
// Output that arrived before the capture is dropped, output after it is
// replayed on top of the seed.
func (p *pane) seed() {
	p.mu.Lock()
	cl := p.owner
	if cl == nil || p.freed {
		p.mu.Unlock()
		return
	}
	p.needSeed = false
	p.phase, p.buf = phaseDiscard, nil
	p.armed, p.aboveSet = false, false
	p.disarmed = p.d.Now()
	p.whole = !p.fresh // the screen as seeded never triggers anything
	lw, lh := p.lw, p.lh
	p.mu.Unlock()
	conn := cl.get()
	if conn == nil {
		return
	}
	// The three commands of the design, written back to back.
	conn.Send("refresh-client -A "+p.id+":continue", nil)
	c2 := conn.Send("display-message -p -t "+p.id+" '#{pane_height}\t#{pane_width}\t#{cursor_x}\t#{cursor_y}\t#{alternate_on}'", nil)
	var geo geometry
	var geoErr error
	c3 := conn.Send("capture-pane -p -e -t "+p.id, func() int {
		// The reader calls this when the block begins: the capture is taken
		// now, so from here on output belongs after the seed.
		b2 := <-c2
		if b2.Err != nil {
			geoErr = b2.Err
			return 0
		}
		geo, geoErr = parseGeometry(b2.Lines)
		if geoErr != nil {
			return 0
		}
		p.mu.Lock()
		if p.phase == phaseDiscard {
			p.phase = phaseBuffer
		}
		p.mu.Unlock()
		return geo.h
	})
	b3 := <-c3
	if b3.Err != nil || geoErr != nil || len(b3.Lines) != geo.h {
		p.d.logf("seed of %s failed: %v %v", p.id, b3.Err, geoErr)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.freed || p.owner != cl {
		return // another seed is already requested
	}
	if p.scr == nil {
		p.scr = screen.New(geo.w, geo.h)
	} else if p.sw != geo.w || p.sh != geo.h {
		p.scr.Resize(geo.w, geo.h)
	}
	p.sw, p.sh = geo.w, geo.h
	p.scr.Seed(b3.Lines, geo.cx, geo.cy, geo.alt)
	for _, b := range p.buf {
		p.scr.Feed(b)
	}
	p.buf = nil
	p.scr.TakeChanged()
	p.phase = phaseLive
	p.lastOut = p.d.Now()
	p.scheduleArm(p.d.ArmQuietTime)
	if (p.lw != lw || p.lh != lh) && (p.lw != p.sw || p.lh != p.sh) {
		p.needSeed = true // resized while the seed ran
		p.signal()
	}
}
