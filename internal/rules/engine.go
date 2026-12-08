package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"litty/internal/config"
)

// LLM asks the model one closed question for the named rule. answer is a bool for llm and a
// string for llm_choice. hitRows are the texts of the rows the deterministic
// part of the condition matched, which the caller uses to check that
// redaction did not change them.
type LLM func(rule, pane, model, question string, options []string, screen string, hitRows []string, threshold, margin float64) (answer any, err error)

// Event is one settled pane event, built by the daemon.
type Event struct {
	Pane      Facts
	NewLines  string // changed rows, wrapped rows joined; "" on an idle tick
	RowMap    []int  // screen row of each NewLines line; -1: scrolled off
	Screen    string // the visible text, wrapped rows joined
	ScreenMap []int  // screen row of each Screen line
	Rows      []string
	CursorRow int
	IdleTick  bool
}

// Decision is what a matched rule asks the daemon to do.
type Decision struct {
	Rule       *Rule
	Pane       Facts
	Action     string
	Args       map[string]any
	Episode    string // hex SHA-256 episode key
	AnchorKind string // "row", "idle" or "cond"
	Anchor     string // the anchor row's text, or "idle" or "cond"
	AnchorRow  int    // screen row of the anchor, -1 if none
	Hits       []Hit
	LLMAnswers map[int]any
	LLMDigest  string
	Warning    bool      // a rate-cap warning, not a rule match
	At         time.Time // when the engine made the decision: the prompt is at most this old
}

// Engine holds the loaded rules and the per-pane episode state.
type Engine struct {
	// Now is the clock; tests replace it.
	Now func() time.Time
	// Log receives messages for the daemon log; nil discards them.
	Log func(string)
	// SkipFileChecks turns off the owner and mode check of rules files. Only
	// `litty test` sets it: it runs no rule against a pane.
	SkipFileChecks bool

	mu      sync.Mutex
	rules   []*Rule
	logged  map[string]bool
	panes   map[string]*paneState
	paused  map[string]time.Time // rule name -> paused until
	overall []time.Time          // times of recent actions of every rule and pane
}

// Fixed values of the design's table.
const (
	EchoMemory       = 5 * time.Second
	EpisodeMemory    = 256
	RulePaneRateCap  = 6
	OverallRateCap   = 30
	RateWindow       = time.Minute
	RateCapPauseTime = 10 * time.Minute
)

type episode struct{ rule, kind, anchor string }

// promptLock holds the normalized rows of a prompt that already got its one
// send (or warning): while its anchor is on screen, no rule matches them again.
type promptLock struct {
	anchor string
	rows   map[string]bool
}

type echo struct {
	text string
	at   time.Time
}

type paneState struct {
	episodes   map[string]*episode
	order      []string // episode keys, oldest first
	suppressed map[string]bool
	locks      []*promptLock
	echoes     []echo
	lastAct    map[string]time.Time   // rule -> last recorded action (cooldown)
	recent     map[string][]time.Time // rule -> recorded actions within the rate window
	screen     string                 // hash of the normalized visible text at the last output event
}

// Rules returns the loaded rules in evaluation order.
func (e *Engine) Rules() []*Rule {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.rules)
}

// New returns an engine with no rules.
func New() *Engine {
	return &Engine{Now: time.Now, logged: map[string]bool{}, panes: map[string]*paneState{}, paused: map[string]time.Time{}}
}

// pane returns the state of a pane. The caller holds e.mu.
func (e *Engine) pane(id string) *paneState {
	st := e.panes[id]
	if st == nil {
		st = &paneState{episodes: map[string]*episode{}, suppressed: map[string]bool{},
			lastAct: map[string]time.Time{}, recent: map[string][]time.Time{}}
		e.panes[id] = st
	}
	return st
}

func (e *Engine) logOnce(key, msg string) {
	e.mu.Lock()
	seen := e.logged[key]
	e.logged[key] = true
	e.mu.Unlock()
	if !seen && e.Log != nil {
		e.Log(msg)
	}
}

// StopsAfter reports whether a rule with this result stops lower rules for
// the event: only when the rule has stop and the result is sent, uncertain,
// refused:*, popup or started.
func (r *Rule) StopsAfter(result string) bool {
	if !r.Stop {
		return false
	}
	switch result {
	case "sent", "uncertain", "popup", "started":
		return true
	}
	return strings.HasPrefix(result, "refused:")
}

func ownedByUser(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Getuid()
}

// Load compiles every *.rules file of dir in lexical order. Priority is
// global across files; ties go by file order, then by position in the file. On
// any error the old set stays and the errors are returned. A missing or empty
// dir is an empty set.
func (e *Engine) Load(dir string, cfg config.Config) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var paths []string
	for _, ent := range entries {
		if !ent.IsDir() && strings.HasSuffix(ent.Name(), ".rules") {
			paths = append(paths, filepath.Join(dir, ent.Name()))
		}
	}
	return e.LoadFiles(paths, cfg)
}

// LoadFiles is Load for an explicit list of rules files, in the order given.
func (e *Engine) LoadFiles(paths []string, cfg config.Config) error {
	var rules []*Rule
	var errs []error
	seen := map[string]string{}
	for _, path := range paths {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		st, err := os.Stat(real)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !e.SkipFileChecks && !ownedByUser(st) {
			errs = append(errs, fmt.Errorf("%s: not owned by the current user", path))
			continue
		}
		if !e.SkipFileChecks && st.Mode().Perm()&0o022 != 0 {
			errs = append(errs, fmt.Errorf("%s: writable by group or others (mode %o)", path, st.Mode().Perm()))
			continue
		}
		src, err := os.ReadFile(real)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		parsed, err := Parse(src)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s:%w", path, err))
			continue
		}
		for _, rs := range parsed {
			r, err := Compile(rs, cfg)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", path, err))
				continue
			}
			if prev, dup := seen[r.Name]; dup {
				errs = append(errs, fmt.Errorf("%s: duplicate rule name %q (also in %s)", path, r.Name, prev))
				continue
			}
			seen[r.Name] = path
			r.File = real
			r.order = len(rules)
			rules = append(rules, r)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority > rules[j].Priority })
	e.mu.Lock()
	e.rules = rules
	e.mu.Unlock()
	return nil
}

// condEnv builds the condition environment of ev for rule r.
func condEnv(r *Rule, ev Event) CondEnv {
	ce := CondEnv{Pane: ev.Pane, NewLines: ev.NewLines, Screen: ev.Screen, Rows: ev.Rows}
	if r.Input == "screen" {
		ce.Input, ce.RowMap = ev.Screen, ev.ScreenMap
	} else {
		ce.Input, ce.RowMap = ev.NewLines, ev.RowMap
	}
	return ce
}

// outcome is a fully resolved condition evaluation.
type outcome struct {
	match   bool
	hits    []Hit
	answers map[int]any
	digest  string
}

// resolve evaluates r's condition, asking the model one question at a time
// for only the questions the deterministic part leaves open.
func (e *Engine) resolve(r *Rule, ev Event, ask LLM) (outcome, error) {
	ce := condEnv(r, ev)
	out := outcome{}
	answers := map[int]any{}
	for range len(r.Questions) + 1 {
		res, err := r.eval(ce, answers)
		if err != nil {
			return out, err
		}
		out.hits = sortedHits(res.hits)
		if len(res.unknown) == 0 {
			out.match = res.match
			if len(answers) > 0 {
				out.answers = answers
			}
			return out, nil
		}
		if ask == nil {
			return out, errors.New("the condition needs a model but none is configured")
		}
		n := res.unknown[0]
		q := r.Questions[n]
		thr := r.Threshold
		if thr == 0 {
			thr = DefaultLLMThreshold
			if q.Choice {
				thr = DefaultChoiceThreshold
			}
		}
		hitTexts := make([]string, len(out.hits))
		for i, h := range out.hits {
			hitTexts[i] = h.Text
		}
		ans, err := ask(r.Name, ev.Pane.ID, r.Model, q.Text, q.Options, ev.Screen, hitTexts, thr, ChoiceMargin)
		if err != nil {
			return out, nil // a busy or failed model is no match
		}
		switch a := ans.(type) {
		case bool:
			if q.Choice {
				return out, fmt.Errorf("llm_choice answer is a bool")
			}
		case string:
			if !q.Choice || (a != "" && !slices.Contains(q.Options, a)) {
				return out, fmt.Errorf("model answer %q is not valid for %q", a, q.Text)
			}
		default:
			return out, fmt.Errorf("model answer has type %T", ans)
		}
		top := 0
		for _, h := range out.hits {
			if h.Row >= 0 {
				top = h.Row
				break
			}
		}
		out.digest = Digest(ev.Rows, top, ev.CursorRow)
		answers[n] = ans
	}
	return out, errors.New("unresolved model questions")
}

func episodeKey(rule, pane, kind, anchor string) string {
	h := sha256.Sum256([]byte(rule + "\x00" + pane + "\x00" + kind + "\x00" + anchor))
	return hex.EncodeToString(h[:])
}

// trimmed is the form in which row texts enter the suppression set.
func trimmed(s string) string { return strings.TrimRight(s, " ") }

// prune drops the times older than the rate window.
func prune(ts []time.Time, now time.Time) []time.Time {
	return slices.DeleteFunc(ts, func(t time.Time) bool { return now.Sub(t) >= RateWindow })
}

// skip reports whether a match of r, anchored as given, must not fire now.
// The caller holds e.mu. The checks run in the design's order.
func (e *Engine) skip(st *paneState, r *Rule, key, kind, anchor string, hits []Hit, now time.Time) (skip bool, capHit bool) {
	if kind == "row" && st.suppressed[trimmed(anchor)] {
		return true, false
	}
	if st.episodes[key] != nil {
		return true, false
	}
	for _, h := range hits {
		n := Normalize(h.Text)
		if h.Row < 0 || n == "" {
			continue
		}
		for _, l := range st.locks {
			if l.rows[n] {
				return true, false
			}
		}
	}
	if last, ok := st.lastAct[r.Name]; ok && r.Cooldown > 0 && now.Sub(last) < r.Cooldown {
		return true, false
	}
	st.recent[r.Name] = prune(st.recent[r.Name], now)
	e.overall = prune(e.overall, now)
	if len(st.recent[r.Name]) >= RulePaneRateCap || len(e.overall) >= OverallRateCap {
		e.paused[r.Name] = now.Add(RateCapPauseTime)
		return true, true
	}
	st.echoes = slices.DeleteFunc(st.echoes, func(x echo) bool { return now.Sub(x.at) >= EchoMemory })
	for _, h := range hits {
		for _, x := range st.echoes {
			if strings.Contains(h.Text, x.text) {
				return true, false
			}
		}
	}
	return false, false
}

// anchorOf picks the episode anchor from the sorted hits.
func anchorOf(hits []Hit, tick bool) (kind, text string, row int) {
	switch {
	case len(hits) == 0 && tick:
		return "idle", "idle", -1
	case len(hits) == 0 || hits[0].Row < 0:
		return "cond", "cond", -1
	}
	return "row", hits[0].Text, hits[0].Row
}

// Eval evaluates the rules against ev in priority then file order. Each
// matching rule becomes a Decision handed to emit; when emit returns true,
// evaluation stops and lower rules (and their model calls) are skipped.
// After the event it closes the episodes, locks and suppressed rows whose
// anchors are no longer on the screen.
func (e *Engine) Eval(ev Event, ask LLM, emit func(Decision) (stop bool)) {
	e.mu.Lock()
	rules := e.rules
	st := e.pane(ev.Pane.ID)
	// Output that leaves the visible text unchanged (resize, repaint, rewrap)
	// does not end the idle period.
	sum := sha256.Sum256([]byte(Normalize(ev.Screen)))
	if h := string(sum[:]); h != st.screen {
		st.screen = h
		if !ev.IdleTick {
			e.closeEpisodes(st, func(x *episode) bool { return x.kind == "idle" })
		}
	}
	e.mu.Unlock()
	defer e.settle(ev)
	for _, r := range rules {
		if r.Program != "" && r.Program != ev.Pane.Command {
			continue
		}
		if ev.IdleTick && !r.UsesIdle {
			continue
		}
		e.mu.Lock()
		paused := e.Now().Before(e.paused[r.Name])
		e.mu.Unlock()
		if paused {
			continue
		}
		out, err := e.resolve(r, ev, ask)
		if err != nil {
			e.logOnce(r.Name+"\x00"+ev.Pane.ID, fmt.Sprintf("rule %q in %s: %v", r.Name, ev.Pane.ID, err))
			continue
		}
		if !out.match {
			e.mu.Lock()
			e.closeEpisodes(st, func(x *episode) bool { return x.kind == "cond" && x.rule == r.Name })
			e.mu.Unlock()
			continue
		}
		kind, anchor, row := anchorOf(out.hits, ev.IdleTick)
		key := episodeKey(r.Name, ev.Pane.ID, kind, anchor)
		e.mu.Lock()
		skip, capHit := e.skip(st, r, key, kind, anchor, out.hits, e.Now())
		e.mu.Unlock()
		if capHit {
			emit(Decision{Rule: r, Pane: ev.Pane, Action: "popup", AnchorRow: -1, Warning: true,
				Args: map[string]any{"text": fmt.Sprintf("litty: %s paused for 10 min (rate cap)", r.Name), "target": "last_used"}})
		}
		if skip {
			continue
		}
		args, err := r.EvalArgs(condEnv(r, ev))
		if err != nil {
			e.logOnce(r.Name+"\x00"+ev.Pane.ID, fmt.Sprintf("rule %q in %s: %v", r.Name, ev.Pane.ID, err))
			continue
		}
		d := Decision{
			Rule: r, Pane: ev.Pane, Action: r.Action, Args: args, Episode: key,
			AnchorKind: kind, Anchor: anchor, AnchorRow: row,
			Hits: out.hits, LLMAnswers: out.answers, LLMDigest: out.digest, At: e.Now(),
		}
		if emit(d) {
			return
		}
	}
}

// closeEpisodes deletes the episodes for which drop is true. The caller holds e.mu.
func (e *Engine) closeEpisodes(st *paneState, drop func(*episode) bool) {
	st.order = slices.DeleteFunc(st.order, func(k string) bool {
		if drop(st.episodes[k]) {
			delete(st.episodes, k)
			return true
		}
		return false
	})
}

// settle runs after Eval for the same settled event: a row-anchored episode
// closes when its anchor row text left the screen, a prompt lock when its
// normalized anchor did, and a suppressed row text when it did.
func (e *Engine) settle(ev Event) {
	if ev.Rows == nil {
		return
	}
	onScreen := make(map[string]bool, len(ev.Rows))
	normalized := make(map[string]bool, len(ev.Rows))
	for _, r := range ev.Rows {
		onScreen[trimmed(r)] = true
		normalized[Normalize(r)] = true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.pane(ev.Pane.ID)
	e.closeEpisodes(st, func(x *episode) bool { return x.kind == "row" && !onScreen[trimmed(x.anchor)] })
	st.locks = slices.DeleteFunc(st.locks, func(l *promptLock) bool { return !normalized[l.anchor] })
	for t := range st.suppressed {
		if !onScreen[t] {
			delete(st.suppressed, t)
		}
	}
}

func isSend(action string) bool { return action == "type" || action == "keys" || action == "answer" }

// Record is called by the daemon's dispatch with the result of every
// decision. It starts the rule's cooldown; unless the result is would_*, it
// also consumes the episode, counts the action towards the rate caps and, for
// a send action, takes the pane's prompt lock over the anchor row and the
// given prompt block rows. typed is remembered for the echo check.
func (e *Engine) Record(d Decision, result string, typed string, block []string) {
	if d.Warning {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.Now()
	st := e.pane(d.Pane.ID)
	if typed != "" {
		st.echoes = append(st.echoes, echo{typed, now})
	}
	st.lastAct[d.Rule.Name] = now
	if strings.HasPrefix(result, "would_") {
		return
	}
	st.recent[d.Rule.Name] = append(prune(st.recent[d.Rule.Name], now), now)
	e.overall = append(prune(e.overall, now), now)
	if d.Episode != "" {
		st.episodes[d.Episode] = &episode{rule: d.Rule.Name, kind: d.AnchorKind, anchor: d.Anchor}
		st.order = append(slices.DeleteFunc(st.order, func(k string) bool { return k == d.Episode }), d.Episode)
		if len(st.order) > EpisodeMemory {
			delete(st.episodes, st.order[0])
			st.order = st.order[1:]
		}
	}
	if isSend(d.Action) && d.AnchorKind == "row" {
		l := &promptLock{anchor: Normalize(d.Anchor), rows: map[string]bool{}}
		l.rows[l.anchor] = true
		for _, r := range block {
			if n := Normalize(r); n != "" {
				l.rows[n] = true
			}
		}
		if l.anchor != "" {
			st.locks = append(st.locks, l)
		}
	}
}

// Arm replaces the pane's suppression set with the texts of every row outside
// rows[liveFrom:liveTo+1], the live region, which stays answerable.
func (e *Engine) Arm(pane string, rows []string, liveFrom, liveTo int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.pane(pane)
	st.suppressed = map[string]bool{}
	for i, r := range rows {
		if t := trimmed(r); t != "" && (i < liveFrom || i > liveTo) {
			st.suppressed[t] = true
		}
	}
}

// Forget frees the pane's state: episodes, suppression set, prompt locks and
// echo memory.
func (e *Engine) Forget(pane string) {
	e.mu.Lock()
	delete(e.panes, pane)
	e.mu.Unlock()
}
