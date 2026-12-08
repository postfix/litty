package gate

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"litty/internal/rules"
	"litty/internal/tmux"
)

// fake is a scripted tmux for Send: captures are served in order (the last
// one repeats), every Run call is recorded, and time only moves on Sleep.
type fake struct {
	t        *testing.T
	caps     []tmux.Snapshot
	capErr   error
	ncap     int
	calls    [][]string
	events   []string // "capture", "loadbuffer", "run:<verb>" in order
	clients  func(now time.Time) []tmux.ClientInfo
	refused  string // what show-options @litty_refused prints
	showErr  error  // what show-options @litty_refused fails with
	ifErr    error
	now      time.Time
	slept    time.Duration
	warnings []string
}

func (f *fake) gate(eng *rules.Engine) *Gate {
	f.now = time.Unix(1_700_000_000, 0)
	return &Gate{
		Eng: eng, Warner: f,
		Run: func(a ...string) (string, error) {
			f.calls = append(f.calls, a)
			f.events = append(f.events, "run:"+a[0])
			switch a[0] {
			case "if-shell":
				return "", f.ifErr
			case "show-options":
				return f.refused, f.showErr
			}
			return "", nil
		},
		Capture: func(string) (tmux.Snapshot, error) {
			f.events = append(f.events, "capture")
			if f.capErr != nil {
				return tmux.Snapshot{}, f.capErr
			}
			i := min(f.ncap, len(f.caps)-1)
			f.ncap++
			return f.caps[i], nil
		},
		Clients: func() ([]tmux.ClientInfo, error) {
			f.events = append(f.events, "clients")
			if f.clients == nil {
				return nil, nil
			}
			return f.clients(f.now), nil
		},
		LoadBuffer: func(name, text string) error { f.events = append(f.events, "loadbuffer"); return nil },
		Command:    func(_ int, raw string) string { return raw },
		Project:    func(string) string { return "/p" },
		UTF8OK:     func() bool { return true },
		Now:        func() time.Time { return f.now },
		Sleep:      func(d time.Duration) { f.now = f.now.Add(d); f.slept += d },
	}
}

func (f *fake) Warn(d rules.Decision, result string) { f.warnings = append(f.warnings, result) }

func (f *fake) ifShell() []string {
	for _, c := range f.calls {
		if c[0] == "if-shell" {
			return c
		}
	}
	return nil
}

func (f *fake) has(verb string) bool {
	return slices.ContainsFunc(f.calls, func(c []string) bool { return c[0] == verb })
}

func snapAt(command string, rows []string, cursor int) tmux.Snapshot {
	s := snapOf(command, rows, cursor)
	s.PanePID = 77
	return s
}

func answerSetup(t *testing.T, src string) (*rules.Engine, rules.Decision, tmux.Snapshot) {
	eng, _ := engineWith(t, src)
	d := decide(t, eng, "claude", promptRows, 3)
	return eng, d, snapAt("claude", promptRows, 3)
}

func TestSendTypingTimeout(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{t: t, caps: []tmux.Snapshot{snap}}
	f.clients = func(now time.Time) []tmux.ClientInfo {
		return []tmux.ClientInfo{{Name: "c", Pane: "%3", Activity: now.Unix()}} // always typing
	}
	r := f.gate(eng).Send(d)
	if r.Status != "refused:typing_timeout" {
		t.Fatalf("status %q", r.Status)
	}
	if f.slept < TypingCeiling || f.slept > TypingCeiling+time.Second {
		t.Fatalf("waited %v, want about %v", f.slept, TypingCeiling)
	}
	if f.has("if-shell") {
		t.Fatal("sent after a typing timeout")
	}
	if len(f.warnings) != 1 || f.warnings[0] != "refused:typing_timeout" {
		t.Fatalf("warnings %v", f.warnings)
	}
}

func TestSendWaitsForTypingToStopAndIgnoresOtherPanes(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{t: t, caps: []tmux.Snapshot{snap, {}}}
	start := time.Unix(1_700_000_000, 0)
	f.clients = func(now time.Time) []tmux.ClientInfo {
		return []tmux.ClientInfo{
			{Name: "other", Pane: "%9", Activity: now.Unix()}, // another pane: ignored
			{Name: "c", Pane: "%3", Activity: start.Unix()},   // typed once at the start
		}
	}
	f.caps[1] = snapAt("claude", []string{"gone"}, 0)
	r := f.gate(eng).Send(d)
	if r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	if f.slept < time.Second || f.slept > 4*time.Second {
		t.Fatalf("waited %v for a client that was last active at the start", f.slept)
	}
}

func TestSendAtomicCommand(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{caps: []tmux.Snapshot{snap, snapAt("claude", []string{"gone"}, 0)}}
	if r := f.gate(eng).Send(d); r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	c := f.ifShell()
	if len(c) != 7 || strings.Join(c[:4], " ") != "if-shell -F -t %3" {
		t.Fatalf("argv %q", c)
	}
	cond, send, els := c[4], c[5], c[6]
	for _, want := range []string{"#{==:#{cursor_y},3}", "#{?pane_in_mode,0,1}",
		"#{?pane_input_off,0,1}", "#{?pane_synchronized,0,1}", "#{?@litty_paused,0,1}", "#{m:claude,#{pane_current_command}}", "#{m:/p,#{pane_current_path}}"} {
		if !strings.Contains(cond, want) {
			t.Errorf("cond lacks %q: %s", want, cond)
		}
	}
	if !strings.Contains(cond, "#{==:#{C:Do you want to proceed?},1}") {
		t.Errorf("anchor term is 1-based: %s", cond)
	}
	if send != "send-keys -t %3 -l 1" {
		t.Errorf("send %q", send)
	}
	if els != "set-option -p -t %3 @litty_refused 1" {
		t.Errorf("else %q", els)
	}
}

func TestSendConfirmSendsKeyThenEnterInOneIfShell(t *testing.T) {
	eng, _ := engineWith(t, strings.Replace(ruleYes, `answer(label="Yes")`, `answer(label="Yes", confirm=true)`, 1))
	d := decide(t, eng, "claude", promptRows, 3)
	f := &fake{caps: []tmux.Snapshot{snapAt("claude", promptRows, 3), snapAt("claude", []string{"gone"}, 0)}}
	f.gate(eng).Send(d)
	if got := f.ifShell()[5]; got != "send-keys -t %3 -l 1 ; send-keys -t %3 Enter" {
		t.Fatalf("send %q", got)
	}
}

func TestSendTwoHitRowsGiveTwoCTerms(t *testing.T) {
	rule := `rule "two" [program: claude, prompt_rows: 4] { has_keyword(["alpha"]) && has_keyword(["beta"]) } -> answer(label="Yes")`
	rows := []string{"alpha one", "beta two", "1. Yes", "2. No"}
	eng, _ := engineWith(t, rule)
	d := decide(t, eng, "claude", rows, 3)
	f := &fake{caps: []tmux.Snapshot{snapAt("claude", rows, 3)}}
	f.gate(eng).Send(d)
	cond := f.ifShell()[4]
	if n := strings.Count(cond, "#{C:"); n != 2 {
		t.Fatalf("%d C terms in %s", n, cond)
	}
}

func TestSendResultsOfTheRecheck(t *testing.T) {
	gone := snapAt("claude", []string{"changed"}, 0)
	for _, c := range []struct {
		name  string
		caps  func(s tmux.Snapshot) []tmux.Snapshot
		want  string
		slept time.Duration
	}{
		{"three unchanged captures", func(s tmux.Snapshot) []tmux.Snapshot { return []tmux.Snapshot{s} }, "uncertain", 2 * time.Second},
		{"changed at the second capture", func(s tmux.Snapshot) []tmux.Snapshot { return []tmux.Snapshot{s, s, gone} }, "sent", time.Second},
		{"changed at the first capture", func(s tmux.Snapshot) []tmux.Snapshot { return []tmux.Snapshot{s, gone} }, "sent", 300 * time.Millisecond},
	} {
		t.Run(c.name, func(t *testing.T) {
			eng, d, snap := answerSetup(t, ruleYes)
			f := &fake{caps: c.caps(snap)}
			r := f.gate(eng).Send(d)
			if r.Status != c.want || f.slept != c.slept {
				t.Fatalf("status %q slept %v, want %q %v", r.Status, f.slept, c.want, c.slept)
			}
			if c.want == "uncertain" && (len(f.warnings) != 1 || f.warnings[0] != "uncertain") {
				t.Fatalf("warnings %v", f.warnings)
			}
			if c.want == "sent" && len(f.warnings) != 0 {
				t.Fatalf("warned on sent: %v", f.warnings)
			}
		})
	}
}

func TestSendAtomicCheckRefusal(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{caps: []tmux.Snapshot{snap}, refused: "1\n"}
	r := f.gate(eng).Send(d)
	if r.Status != "refused:atomic_check" {
		t.Fatalf("status %q", r.Status)
	}
	if !slices.ContainsFunc(f.calls, func(c []string) bool {
		return c[0] == "set-option" && slices.Contains(c, "-pu") && slices.Contains(c, "@litty_refused")
	}) {
		t.Fatalf("the refused flag was not cleared: %v", f.calls)
	}
}

func TestSendIfShellFailureIsSendFailed(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{caps: []tmux.Snapshot{snap}, ifErr: errors.New("exit status 1")}
	if r := f.gate(eng).Send(d); r.Status != "refused:send_failed" {
		t.Fatalf("status %q", r.Status)
	}
}

func TestSendCaptureFailure(t *testing.T) {
	eng, d, _ := answerSetup(t, ruleYes)
	f := &fake{capErr: errors.New("tmux: capture does not have pane_height rows")}
	if r := f.gate(eng).Send(d); r.Status != "refused:capture_failed" || f.has("if-shell") {
		t.Fatalf("status %q", r.Status)
	}
}

func TestSendCheckRefusalIsReported(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	snap.InMode = true
	f := &fake{caps: []tmux.Snapshot{snap}}
	r := f.gate(eng).Send(d)
	if r.Status != "refused:copy_mode" || f.has("if-shell") {
		t.Fatalf("status %q", r.Status)
	}
	if len(f.warnings) != 1 {
		t.Fatalf("warnings %v", f.warnings)
	}
}

func typeSetup(t *testing.T, src string) (*rules.Engine, rules.Decision) {
	eng, _ := engineWith(t, src)
	return eng, decide(t, eng, "bash", []string{"go ahead", "$ "}, 1)
}

func TestSendTypeLoadsBufferBeforeCaptureAndPastes(t *testing.T) {
	eng, d := typeSetup(t, ruleType)
	pre := snapAt("bash", []string{"go ahead", "$ "}, 1)
	post := snapAt("bash", []string{"go ahead", "continue please", "$ "}, 2)
	f := &fake{caps: []tmux.Snapshot{pre, post}}
	r := f.gate(eng).Send(d)
	if r.Status != "sent" || r.Typed != "continue please" {
		t.Fatalf("%+v", r)
	}
	if i, j := slices.Index(f.events, "loadbuffer"), slices.Index(f.events, "capture"); i < 0 || j < 0 || i > j {
		t.Fatalf("events %v", f.events)
	}
	c := f.ifShell()
	if !strings.HasPrefix(c[5], "paste-buffer -b litty-send-") || !strings.Contains(c[5], " -d -p -t %3 ; send-keys -t %3 Enter") {
		t.Fatalf("send %q", c[5])
	}
	if !strings.Contains(c[6], "delete-buffer -b litty-send-") {
		t.Fatalf("else %q", c[6])
	}
}

func TestSendTypeUnchangedScreenIsUncertain(t *testing.T) {
	eng, d := typeSetup(t, ruleType)
	pre := snapAt("bash", []string{"go ahead", "$ "}, 1)
	f := &fake{caps: []tmux.Snapshot{pre}}
	if r := f.gate(eng).Send(d); r.Status != "uncertain" {
		t.Fatalf("status %q", r.Status)
	}
}

func TestSendTypeWithoutEnterIsSentWhenARowChanges(t *testing.T) {
	eng, _ := engineWith(t, strings.Replace(ruleType, `type(text="continue please")`, `type(text="continue please", enter=false)`, 1))
	d := decide(t, eng, "bash", []string{"go ahead", "$ "}, 1)
	f := &fake{caps: []tmux.Snapshot{snapAt("bash", []string{"go ahead", "$ "}, 1), snapAt("bash", []string{"go ahead", "$ continue please"}, 1)}}
	r := f.gate(eng).Send(d)
	if r.Status != "sent" || strings.Contains(f.ifShell()[5], "Enter") {
		t.Fatalf("%q %q", r.Status, f.ifShell()[5])
	}
}

func TestSendRefusedTypeDeletesItsBuffer(t *testing.T) {
	eng, d := typeSetup(t, ruleType)
	pre := snapAt("bash", []string{"go ahead", "$ draft"}, 1) // input not empty
	f := &fake{caps: []tmux.Snapshot{pre}}
	if r := f.gate(eng).Send(d); r.Status != "refused:input_not_empty" {
		t.Fatalf("status %q", r.Status)
	}
	if !slices.ContainsFunc(f.calls, func(c []string) bool { return c[0] == "delete-buffer" && slices.Contains(c, "-b") }) {
		t.Fatalf("no delete-buffer in %v", f.calls)
	}
}

func TestSendKeysSentWithoutRecapture(t *testing.T) {
	eng, _ := engineWith(t, ruleKeys)
	d := decide(t, eng, "bash", []string{"go ahead", "$ "}, 1)
	f := &fake{caps: []tmux.Snapshot{snapAt("bash", []string{"go ahead", "$ "}, 1)}}
	r := f.gate(eng).Send(d)
	if r.Status != "sent" || f.ncap != 1 {
		t.Fatalf("status %q after %d captures", r.Status, f.ncap)
	}
	if c := f.ifShell(); c[5] != "send-keys -t %3 C-c" || strings.Contains(c[4], "#{C:") {
		t.Fatalf("argv %q", c)
	}
}

func TestSendDryRunChecksButNeverWaitsOrWrites(t *testing.T) {
	eng, _ := engineWith(t, strings.Replace(ruleYes, "program: claude,", "program: claude, dry_run: true,", 1))
	d := decide(t, eng, "claude", promptRows, 3)
	f := &fake{caps: []tmux.Snapshot{snapAt("claude", promptRows, 3)}}
	f.clients = func(time.Time) []tmux.ClientInfo { t.Fatal("dry run waited for typing"); return nil }
	r := f.gate(eng).Send(d)
	if r.Status != "would_answer" || f.has("if-shell") || f.slept != 0 {
		t.Fatalf("status %q", r.Status)
	}
	bad := snapAt("claude", promptRows, 3)
	bad.InMode = true
	f2 := &fake{caps: []tmux.Snapshot{bad}}
	if r := f2.gate(eng).Send(d); r.Status != "would_refuse:copy_mode" {
		t.Fatalf("status %q", r.Status)
	}
	if len(f2.warnings) != 0 {
		t.Fatalf("dry run warned: %v", f2.warnings)
	}
}

func TestSendRefusesNoUTF8AndFillsFreshFacts(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{caps: []tmux.Snapshot{snap}}
	g := f.gate(eng)
	g.UTF8OK = func() bool { return false }
	if r := g.Send(d); r.Status != "refused:no_utf8" {
		t.Fatalf("status %q", r.Status)
	}
	f = &fake{caps: []tmux.Snapshot{snap}}
	g = f.gate(eng)
	g.Project = func(string) string { return "/elsewhere" }
	if r := g.Send(d); r.Status != "refused:project_changed" {
		t.Fatalf("status %q", r.Status)
	}
	f = &fake{caps: []tmux.Snapshot{snap}}
	g = f.gate(eng)
	g.Command = func(int, string) string { return "bash" }
	if r := g.Send(d); r.Status != "refused:program_changed" {
		t.Fatalf("status %q", r.Status)
	}
}

func TestSendRejectsABadPaneID(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	d.Pane.ID = "%3; kill-server"
	f := &fake{caps: []tmux.Snapshot{snap}}
	if r := f.gate(eng).Send(d); r.Status != "refused:send_failed" || len(f.calls) != 0 {
		t.Fatalf("status %q calls %v", r.Status, f.calls)
	}
}

func TestWarnText(t *testing.T) {
	_, d, _ := answerSetup(t, ruleYes)
	for _, c := range []struct{ result, want string }{
		{"refused:not_last", "litty: q refused answer in %3: not_last"},
		{"uncertain", "litty: q sent, but the prompt did not change (%3)"},
	} {
		if got := WarnText(d, c.result); got != c.want {
			t.Errorf("WarnText(%q) = %q, want %q", c.result, got, c.want)
		}
	}
	if WarnText(d, "sent") != "" {
		t.Error("sent needs no warning")
	}
}

const ruleIdleType = `rule "idle" [program: bash, cooldown: 2m, cursor_line: "^\\$ ?$"] { pane.idle_seconds > 300 } -> type(text="hello there")`

// idleDecision is what the engine emits for an idle tick of a quiet pane.
func idleDecision(t *testing.T, eng *rules.Engine, rows []string) rules.Decision {
	t.Helper()
	ev := rules.Event{
		Pane:   rules.Facts{ID: "%3", Session: "$1", Window: "@1", Command: "bash", CWD: "/p", Project: "/p", IdleSeconds: 400},
		Screen: strings.Join(rows, "\n"), Rows: rows, CursorRow: len(rows) - 1, IdleTick: true,
	}
	var got []rules.Decision
	eng.Eval(ev, nil, func(d rules.Decision) bool { got = append(got, d); return true })
	if len(got) != 1 {
		t.Fatalf("engine gave %d decisions", len(got))
	}
	return got[0]
}

// Decision 17: the engine waits until typing stops, re-checks, then acts. The
// person's typing echoes into the pane, so an idle condition no longer holds.
func TestSendRechecksTheConditionOfATypeActionAfterWaitingForTyping(t *testing.T) {
	rows := []string{"building...", "$ "}
	eng, _ := engineWith(t, ruleIdleType)
	d := idleDecision(t, eng, rows)

	typed := &fake{t: t, caps: []tmux.Snapshot{snapAt("bash", rows, 1)}}
	g := typed.gate(eng)
	g.Idle = func(string) int { return 0 } // the typing echoed into the pane
	start := typed.now.Unix()
	typed.clients = func(time.Time) []tmux.ClientInfo {
		return []tmux.ClientInfo{{Name: "c", Pane: "%3", Activity: start}}
	}
	if r := g.Send(d); r.Status != "refused:condition_changed" {
		t.Fatalf("status after the person typed = %q, want refused:condition_changed", r.Status)
	}
	if typed.has("if-shell") {
		t.Fatal("sent although the condition no longer held")
	}

	// The wait happened (a client was active) but the pane printed nothing:
	// it is still idle, so the rule still holds and the text goes out.
	still := &fake{t: t, caps: []tmux.Snapshot{snapAt("bash", rows, 1)}}
	sg := still.gate(eng)
	sg.Idle = func(string) int { return 450 }
	sstart := still.now.Unix()
	still.clients = func(time.Time) []tmux.ClientInfo {
		return []tmux.ClientInfo{{Name: "c", Pane: "%3", Activity: sstart}}
	}
	if r := sg.Send(d); strings.HasPrefix(r.Status, "refused:") || !still.has("if-shell") || still.slept == 0 {
		t.Fatalf("status with an unchanged idle pane = %q (sent %v, slept %v), want the send to go out after a wait", r.Status, still.has("if-shell"), still.slept)
	}

	quiet := &fake{t: t, caps: []tmux.Snapshot{snapAt("bash", rows, 1)}}
	if r := quiet.gate(eng).Send(d); strings.HasPrefix(r.Status, "refused:") || !quiet.has("if-shell") {
		t.Fatalf("status with nobody typing = %q (sent %v), want the send to go out", r.Status, quiet.has("if-shell"))
	}
}

func TestSendRechecksTheConditionOfAKeysActionAfterWaitingForTyping(t *testing.T) {
	rows := []string{"building...", "$ "}
	eng, _ := engineWith(t, `rule "idle" [program: bash, cooldown: 2m] { pane.idle_seconds > 300 } -> keys(keys=["C-c"])`)
	d := idleDecision(t, eng, rows)
	f := &fake{t: t, caps: []tmux.Snapshot{snapAt("bash", rows, 1)}}
	g := f.gate(eng)
	g.Idle = func(string) int { return 0 }
	start := f.now.Unix()
	f.clients = func(time.Time) []tmux.ClientInfo {
		return []tmux.ClientInfo{{Name: "c", Pane: "%3", Activity: start}}
	}
	if r := g.Send(d); r.Status != "refused:condition_changed" || f.has("if-shell") {
		t.Fatalf("status = %q, sent = %v", r.Status, f.has("if-shell"))
	}
}

func TestSendClearsTheRefusedFlagBeforeTheAtomicSend(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	f := &fake{t: t, caps: []tmux.Snapshot{snap}}
	f.gate(eng).Send(d)
	unset, ifshell := -1, -1
	for i, c := range f.calls {
		if c[0] == "set-option" && slices.Contains(c, "@litty_refused") && slices.Contains(c, "-pu") && unset < 0 {
			unset = i
		}
		if c[0] == "if-shell" && ifshell < 0 {
			ifshell = i
		}
	}
	if unset < 0 || ifshell < 0 || unset > ifshell {
		t.Fatalf("flag unset at call %d, if-shell at %d: a stale flag must be cleared before the send", unset, ifshell)
	}
}

func TestSendIsUncertainWhenTheRefusedFlagCannotBeRead(t *testing.T) {
	eng, d, snap := answerSetup(t, ruleYes)
	// The prompt is gone after the send, so an unread flag would report "sent".
	f := &fake{t: t, caps: []tmux.Snapshot{snap, snapAt("claude", []string{"all", "done"}, 1)}, showErr: errors.New("tmux: no server")}
	if r := f.gate(eng).Send(d); r.Status != "uncertain" {
		t.Fatalf("status = %q, want uncertain (the send may or may not have run)", r.Status)
	}
}

// A decision that waited for the model is re-checked on the fresh capture even
// when the person never typed.
func TestSendRechecksTheConditionOfAModelDecisionWithoutAWait(t *testing.T) {
	rows := []string{"building...", "$ "}
	eng, _ := engineWith(t, ruleIdleType)
	d := idleDecision(t, eng, rows)
	d.LLMAnswers, d.LLMDigest = map[int]any{0: true}, rules.Digest(rows, d.AnchorRow, 1)
	f := &fake{t: t, caps: []tmux.Snapshot{snapAt("bash", rows, 1)}}
	g := f.gate(eng)
	g.Idle = func(string) int { return 0 } // output arrived while the model thought
	if r := g.Send(d); r.Status != "refused:condition_changed" || f.has("if-shell") {
		t.Fatalf("status = %q, sent = %v", r.Status, f.has("if-shell"))
	}
}

// omp ignores an Enter that arrives while its approval box is new: a rule with
// min_prompt_age waits until the prompt has been on screen that long.
func TestSendWaitsForMinPromptAge(t *testing.T) {
	src := strings.Replace(ruleYes, "prompt_rows: 3", "prompt_rows: 3, min_prompt_age: 3", 1)
	eng, d, snap := answerSetup(t, src)
	f := &fake{t: t, caps: []tmux.Snapshot{snap, snapAt("claude", []string{"gone"}, 0)}}
	g := f.gate(eng)
	d.At = f.now.Add(-time.Second) // the prompt appeared 1 s ago
	if r := g.Send(d); r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	if f.slept < 2*time.Second || f.slept > 3*time.Second {
		t.Fatalf("waited %v, want the 2 s the prompt still lacked", f.slept)
	}

	old := &fake{t: t, caps: []tmux.Snapshot{snap, snapAt("claude", []string{"gone"}, 0)}}
	og := old.gate(eng)
	d.At = old.now.Add(-time.Minute)
	if r := og.Send(d); r.Status != "sent" || old.slept > time.Second {
		t.Fatalf("an old prompt: status %q, slept %v", r.Status, old.slept)
	}
}

// The re-check of an answer reads the pane's idle time now, as type and keys do.
func TestSendAnswerRechecksIdleSecondsNow(t *testing.T) {
	const rule = `rule "idleans" [program: claude, prompt_rows: 3] { has_keyword(["Do you want to proceed?"]) && pane.idle_seconds >= 5 } -> answer(label="Yes")`
	eng, _ := engineWith(t, rule)
	ev := rules.Event{
		Pane:   rules.Facts{ID: "%3", Session: "$1", Window: "@1", Command: "claude", CWD: "/p", Project: "/p", IdleSeconds: 10},
		Screen: strings.Join(promptRows, "\n"), NewLines: strings.Join(promptRows, "\n"), Rows: promptRows, CursorRow: 3,
	}
	var d rules.Decision
	eng.Eval(ev, nil, func(x rules.Decision) bool { d = x; return true })
	if d.Rule == nil {
		t.Fatal("no decision")
	}
	f := &fake{t: t, caps: []tmux.Snapshot{snapAt("claude", promptRows, 3)}}
	g := f.gate(eng)
	g.Idle = func(string) int { return 0 } // output arrived after the decision
	if r := g.Send(d); r.Status != "refused:condition_changed" || f.has("if-shell") {
		t.Fatalf("status %q, sent %v", r.Status, f.has("if-shell"))
	}
}

func TestSendTypeEnterLeavingTextInInputIsUncertain(t *testing.T) {
	// A loose cursor_line still matches the row that holds the pasted text.
	eng, d := typeSetup(t, strings.Replace(ruleType, `"^\\$ $"`, `"^\\$"`, 1))
	pre := snapAt("bash", []string{"go ahead", "$ "}, 1)
	stuck := snapAt("bash", []string{"go ahead", "$ continue please"}, 1) // pasted, Enter not taken
	f := &fake{caps: []tmux.Snapshot{pre, stuck}}
	if r := f.gate(eng).Send(d); r.Status != "uncertain" {
		t.Fatalf("status %q, want uncertain", r.Status)
	}
}
