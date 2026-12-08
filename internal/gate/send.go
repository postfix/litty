package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"litty/internal/config"
	"litty/internal/rules"
	"litty/internal/tmux"
)

// Fixed values of the design's table.
const (
	TypingQuiet   = 2 * time.Second
	TypingCeiling = 30 * time.Second
	typingPoll    = 500 * time.Millisecond
)

// PostSendChecks are the times after the send at which the pane is captured again.
var PostSendChecks = []time.Duration{300 * time.Millisecond, time.Second, 2 * time.Second}

// Warner shows the person a warning. The daemon's popup queue implements it.
type Warner interface {
	Warn(d rules.Decision, result string)
}

// Result is what Send returns: the status for Engine.Record, the block it
// locked and the text it typed.
type Result struct {
	Status string
	Block  Block
	Typed  string
}

// Gate is the only code that writes to a pane. Its function fields are the
// tmux operations it uses; New sets the real ones and tests replace them.
type Gate struct {
	Eng    *rules.Engine
	Warner Warner

	Run        func(args ...string) (string, error)
	Capture    func(pane string) (tmux.Snapshot, error)
	Clients    func() ([]tmux.ClientInfo, error)
	LoadBuffer func(name, text string) error
	Command    func(panePID int, raw string) string
	Project    func(cwd string) string
	UTF8OK     func() bool
	Now        func() time.Time
	Sleep      func(time.Duration)
	// Idle is the seconds since the pane last printed; nil means the
	// decision's own value.
	Idle func(pane string) int
}

// New returns a Gate that talks to the real tmux.
func New(eng *rules.Engine, w Warner) *Gate {
	return &Gate{
		Eng: eng, Warner: w,
		Run: tmux.Run, Capture: tmux.Capture, Clients: tmux.Clients, LoadBuffer: tmux.LoadBuffer,
		Command: tmux.Command, Project: tmux.Project,
		UTF8OK: func() bool {
			sock, err := tmux.SocketPath()
			if err != nil {
				return false
			}
			_, err = os.Stat(filepath.Join(config.ServerRunDir(sock), "no-utf8"))
			return err != nil
		},
		Now: time.Now, Sleep: time.Sleep,
	}
}

var paneRe = regexp.MustCompile(`^%[0-9]+$`)

// Verdict is what a decision would result in against one capture, without
// any effect: "sent" for a send action that passes Check, "refused:<reason>"
// for one that fails it. A dry_run rule gives "would_<action>", or
// "would_refuse:<reason>" (still a would_* result, so it never hides a live rule).
func Verdict(snap tmux.Snapshot, d rules.Decision, eng *rules.Engine) (Block, string) {
	b, err := Check(snap, d, eng)
	if err != nil {
		if d.Rule.DryRun {
			return b, "would_refuse:" + err.Error()
		}
		return b, "refused:" + err.Error()
	}
	if d.Rule.DryRun {
		return b, "would_" + d.Action
	}
	return b, "sent"
}

// WarnText is the warning text for a result, or "" when it needs none.
func WarnText(d rules.Decision, result string) string {
	switch {
	case strings.HasPrefix(result, "refused:"):
		return fmt.Sprintf("litty: %s refused %s in %s: %s", d.Rule.Name, d.Action, d.Pane.ID, strings.TrimPrefix(result, "refused:"))
	case result == "uncertain":
		return fmt.Sprintf("litty: %s sent, but the prompt did not change (%s)", d.Rule.Name, d.Pane.ID)
	}
	return ""
}

// Send runs the guarded send of d: wait for the person to stop typing,
// capture and check, then one atomic tmux command that re-checks the
// conditions inside tmux and sends, then confirm the effect. The engine never
// resends; the caller records the result.
func (g *Gate) Send(d rules.Decision) Result {
	res := g.send(d)
	if g.Warner != nil && WarnText(d, res.Status) != "" {
		g.Warner.Warn(d, res.Status)
	}
	return res
}

func (g *Gate) send(d rules.Decision) Result {
	pane := d.Pane.ID
	if !paneRe.MatchString(pane) {
		return Result{Status: "refused:send_failed"}
	}
	dry := d.Rule.DryRun
	waited := false
	if !dry {
		// A program may ignore a key sent while its prompt is new.
		if wait := d.At.Add(d.Rule.MinPromptAge).Sub(g.Now()); d.Rule.MinPromptAge > 0 && !d.At.IsZero() && wait > 0 {
			g.Sleep(wait)
		}
		ok, w := g.waitForTyping(pane)
		if !ok {
			return Result{Status: "refused:typing_timeout"}
		}
		waited = w
	}
	buf, text := "", ""
	if d.Action == "type" && !dry {
		text, _ = d.Args["text"].(string)
		id := d.Episode
		if len(id) > 12 {
			id = id[:12]
		}
		if id == "" {
			id = "none"
		}
		buf = "litty-send-" + id
		// The buffer is ready before the capture, so the paste follows the
		// check without another round trip.
		if err := g.LoadBuffer(buf, text); err != nil {
			return Result{Status: "refused:send_failed"}
		}
	}
	dropBuffer := func() {
		if buf != "" {
			_, _ = g.Run("delete-buffer", "-b", buf)
		}
	}
	snap, err := g.Capture(pane)
	if err != nil {
		dropBuffer()
		return Result{Status: "refused:capture_failed"}
	}
	snap.Command = g.Command(snap.PanePID, snap.RawCommand)
	snap.Project = g.Project(snap.Path)
	snap.UTF8OK = g.UTF8OK()
	if dry {
		b, status := Verdict(snap, d, g.Eng)
		return Result{Status: status, Block: b}
	}
	// The person's typing echoes into the pane and resets its idle time: every
	// re-check of the condition reads the current value.
	if g.Idle != nil && d.Rule.UsesIdle {
		d.Pane.IdleSeconds = g.Idle(pane)
	}
	b, err := Check(snap, d, g.Eng)
	if err == nil && (waited || len(d.LLMAnswers) > 0) && d.Action != "answer" {
		// The person typed, or the model took time: the screen may have moved
		// on, so re-check the condition as an answer always does (decision 17).
		idle := d.Pane.IdleSeconds
		if g.Idle != nil {
			idle = g.Idle(pane)
		}
		err = recheckCondition(snap, d, idle)
	}
	if err != nil {
		dropBuffer()
		return Result{Status: "refused:" + err.Error()}
	}
	if status := g.atomic(d, snap, b, buf); status != "" {
		return Result{Status: status, Block: b}
	}
	res := Result{Block: b}
	if d.Action == "type" {
		res.Typed = text
	}
	res.Status = g.confirm(d, snap, b)
	return res
}

// waitForTyping blocks while a client on the pane was active within
// TypingQuiet. It reports false after TypingCeiling.
// It reports whether it may go on, and whether it had to wait.
func (g *Gate) waitForTyping(pane string) (ok, waited bool) {
	deadline := g.Now().Add(TypingCeiling)
	for {
		cs, err := g.Clients()
		if err != nil {
			return false, waited
		}
		typing := false
		now := g.Now().Unix()
		for _, c := range cs {
			// client_activity has one-second resolution, so this waits 1-3 s.
			if c.Pane == pane && now-c.Activity <= int64(TypingQuiet/time.Second) {
				typing = true
			}
		}
		if !typing {
			return true, waited
		}
		if !g.Now().Before(deadline) {
			return false, waited
		}
		waited = true
		g.Sleep(typingPoll)
	}
}

// atomic builds and runs the one if-shell invocation. It returns "" when the
// send ran, otherwise the refusal.
func (g *Gate) atomic(d rules.Decision, snap tmux.Snapshot, b Block, buf string) string {
	pane := d.Pane.ID
	var send []string
	switch d.Action {
	case "type":
		send = append(send, fmt.Sprintf("paste-buffer -b %s -d -p -t %s", buf, pane))
		if enter, _ := d.Args["enter"].(bool); enter {
			send = append(send, fmt.Sprintf("send-keys -t %s Enter", pane))
		}
	case "answer":
		if b.KeyLess {
			// No key picks an option: move the selection, then Enter always commits.
			key := "Down"
			if b.Moves < 0 {
				key = "Up"
			}
			if n := max(b.Moves, -b.Moves); n > 0 {
				send = append(send, fmt.Sprintf("send-keys -t %s %s", pane, strings.TrimSpace(strings.Repeat(key+" ", n))))
			}
			send = append(send, fmt.Sprintf("send-keys -t %s Enter", pane))
		} else {
			send = append(send, fmt.Sprintf("send-keys -t %s -l %s", pane, b.Key))
			if confirm, _ := d.Args["confirm"].(bool); confirm {
				send = append(send, fmt.Sprintf("send-keys -t %s Enter", pane))
			}
		}
	case "keys":
		keys, _ := d.Args["keys"].([]string)
		send = append(send, fmt.Sprintf("send-keys -t %s %s", pane, strings.Join(keys, " ")))
	}
	els := []string{fmt.Sprintf("set-option -p -t %s @litty_refused 1", pane)}
	if buf != "" {
		els = append(els, "delete-buffer -b "+buf)
	}
	// A flag left by an earlier send must not be mistaken for this one's refusal.
	_, _ = g.Run("set-option", "-pu", "-t", pane, "@litty_refused")
	_, err := g.Run("if-shell", "-F", "-t", pane, condition(snap, d, b), strings.Join(send, " ; "), strings.Join(els, " ; "))
	if err != nil {
		// A branch that failed to parse runs nothing and exits non-zero.
		if buf != "" {
			_, _ = g.Run("delete-buffer", "-b", buf)
		}
		return "refused:send_failed"
	}
	flag, err := g.Run("show-options", "-pqv", "-t", pane, "@litty_refused")
	if err != nil {
		return "uncertain" // the send ran or was refused: tmux cannot say
	}
	if strings.TrimSpace(flag) != "" {
		_, _ = g.Run("set-option", "-pu", "-t", pane, "@litty_refused")
		return "refused:atomic_check"
	}
	return ""
}

// condition is the format tmux evaluates against the target pane at send
// time: nested two-argument #{&&:…} over the anchor, cursor, mode and
// program terms. Everything interpolated is sanitized or an integer.
func condition(snap tmux.Snapshot, d rules.Decision, b Block) string {
	var terms []string
	if d.Action == "answer" {
		for _, a := range b.Anchors {
			terms = append(terms, fmt.Sprintf("#{==:#{C:%s},%d}", Sanitize(AnchorText(snap.Rows, a)), a+1))
		}
		if b.KeyLess {
			terms = append(terms, fmt.Sprintf("#{==:#{C:%s},%d}", Sanitize(AnchorText(snap.Rows, b.SelRow)), b.SelRow+1))
		}
	}
	terms = append(terms,
		fmt.Sprintf("#{==:#{cursor_y},%d}", snap.CursorY),
		"#{?pane_in_mode,0,1}", "#{?pane_input_off,0,1}", "#{?pane_synchronized,0,1}", "#{?@litty_paused,0,1}",
		fmt.Sprintf("#{m:%s,#{pane_current_command}}", Sanitize(snap.RawCommand)),
		fmt.Sprintf("#{m:%s,#{pane_current_path}}", Sanitize(snap.Path)),
	)
	cond := terms[len(terms)-1]
	for i := len(terms) - 2; i >= 0; i-- {
		cond = "#{&&:" + terms[i] + "," + cond + "}"
	}
	return cond
}

// confirm re-captures the pane after the send and decides sent or uncertain.
func (g *Gate) confirm(d rules.Decision, pre tmux.Snapshot, b Block) string {
	if d.Action == "keys" {
		return "sent"
	}
	var elapsed time.Duration
	for _, at := range PostSendChecks {
		g.Sleep(at - elapsed)
		elapsed = at
		now, err := g.Capture(d.Pane.ID)
		if err != nil {
			continue
		}
		switch d.Action {
		case "answer":
			if !stillShows(now, d.Rule, b, AnchorText(pre.Rows, b.Anchors[0])) {
				return "sent"
			}
		case "type":
			changed := !slices.Equal(now.Rows, pre.Rows)
			if enter, _ := d.Args["enter"].(bool); enter {
				// The submit empties the input line again; text still on the
				// cursor row means the program did not take the Enter.
				text, _ := d.Args["text"].(string)
				if changed && cursorLineOK(now, d.Rule) && !inputHolds(now, text) {
					return "sent"
				}
			} else if changed {
				return "sent"
			}
		}
	}
	return "uncertain"
}

// inputHolds reports whether the cursor row still shows the end of text. Only
// the tail is compared: a long text wraps, and the cursor row holds its end.
func inputHolds(snap tmux.Snapshot, text string) bool {
	rs := []rune(strings.TrimSpace(text))
	tail := string(rs[max(len(rs)-20, 0):])
	return tail != "" && snap.CursorY < len(snap.Rows) && strings.Contains(snap.Rows[snap.CursorY], tail)
}

// stillShows reports whether the capture shows the same block with the same
// main anchor at the same row.
func stillShows(now tmux.Snapshot, r *rules.Rule, b Block, anchor string) bool {
	nb, why := FindBlock(now.Rows, now.CursorY, r.PromptRows, r.FooterRows, r.OptionLine)
	a := b.Anchors[0]
	return why == "" && nb.First == b.First && nb.Last == b.Last && a < len(now.Rows) &&
		rules.Normalize(AnchorText(now.Rows, a)) == rules.Normalize(anchor)
}
