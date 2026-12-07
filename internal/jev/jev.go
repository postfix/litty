// Package jev is the backend of the rules' llm() and llm_choice(): it asks
// TypeSafe's Jev model one closed question about a redacted excerpt of a
// pane's screen. Request and response shapes follow
// https://docs.typesafe.ai/primitives/noul.md and .../choice.md.
package jev

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"litty/internal/audit"
)

// The design's fixed values (file 17).
const (
	Endpoint    = "https://api.typesafe.ai/v1/systemone"
	Timeout     = 5 * time.Second
	MaxExcerpt  = 16 << 10
	maxResponse = 1 << 20
	CacheTTL    = 10 * time.Minute
	CapWindow   = 10 * time.Minute
	CallCap     = 6 // calls per pane and question within CapWindow
	MaxInflight = 2 // overall; one per pane
	questionID  = "q"
	auditAction = "llm"
)

// Client asks Jev. Its zero state is not usable; use New.
type Client struct {
	URL  string // Endpoint unless a test replaces it
	HTTP *http.Client
	// Key returns the API key at call time, so a reload of the config applies.
	Key func() (string, error)
	// Audit receives one entry per call; Warn receives the outage text.
	Audit func(audit.Entry)
	Warn  func(text string)
	Now   func() time.Time

	mu       sync.Mutex
	down     bool // an outage is in progress and has been warned about
	cache    map[string]cached
	calls    map[string][]time.Time // request times per pane and question
	inflight map[string]bool        // panes with a request in flight
	total    int
}

// OutageWarning is the text queued once per outage.
const OutageWarning = "litty: Jev unavailable; llm() rules abstain"

// New returns a Client for the real endpoint.
func New(key func() (string, error), auditFn func(audit.Entry), warn func(text string)) *Client {
	return &Client{URL: Endpoint, HTTP: &http.Client{Timeout: Timeout}, Key: key, Audit: auditFn, Warn: warn, Now: time.Now,
		cache: map[string]cached{}, calls: map[string][]time.Time{}, inflight: map[string]bool{}}
}

// wire is the part of a response this package reads.
type wire struct {
	Model   string `json:"model"`
	Answers map[string]struct {
		Noul          *float64           `json:"noul"`
		Choice        *string            `json:"choice"`
		Probabilities map[string]float64 `json:"probabilities"`
	} `json:"answers"`
}

// Ask asks the yes/no question. The answer is true if the model's probability
// of yes reaches threshold.
func (c *Client) Ask(pane, model, question, screen string, hits []string, threshold float64) (bool, error) {
	return c.ask("", pane, model, question, screen, hits, threshold)
}

func (c *Client) ask(rule, pane, model, question, screen string, hits []string, threshold float64) (bool, error) {
	a, err := c.call(rule, pane, model, question, nil, screen, hits)
	if err != nil {
		return false, err
	}
	yes := *a.w.Noul >= threshold
	c.audit(rule, pane, model, a, map[bool]string{true: "yes", false: "no"}[yes])
	return yes, nil
}

// AskChoice asks which option fits. The result is "" unless the chosen option
// reaches threshold and leads the runner-up by at least margin.
func (c *Client) AskChoice(pane, model, question string, options []string, screen string, hits []string, threshold, margin float64) (string, error) {
	return c.askChoice("", pane, model, question, options, screen, hits, threshold, margin)
}

func (c *Client) askChoice(rule, pane, model, question string, options []string, screen string, hits []string, threshold, margin float64) (string, error) {
	a, err := c.call(rule, pane, model, question, options, screen, hits)
	if err != nil {
		return "", err
	}
	top := a.w.Probabilities[*a.w.Choice]
	runnerUp := 0.0
	for o, p := range a.w.Probabilities {
		if o != *a.w.Choice && p > runnerUp {
			runnerUp = p
		}
	}
	if top < threshold || top-runnerUp < margin-epsilon {
		c.audit(rule, pane, model, a, "abstain:uncertain")
		return "", nil
	}
	c.audit(rule, pane, model, a, *a.w.Choice)
	return *a.w.Choice, nil
}

// epsilon absorbs float rounding in the margin comparison.
const epsilon = 1e-9

// answerOf is a validated answer, kept in the cache without the caller's
// thresholds.
type answerOf struct {
	Model         string // the version that answered, from the response
	Noul          *float64
	Choice        *string
	Probabilities map[string]float64
}

type cached struct {
	w       answerOf
	expires time.Time
}

type result struct {
	w       answerOf
	reqSHA  string
	latency time.Duration
}

func (c *Client) audit(rule, pane, model string, a *result, res string) {
	if a.w.Model != "" {
		model = a.w.Model // an alias such as jev-latest names no version
	}
	if c.Audit != nil {
		c.Audit(audit.Entry{Time: c.Now(), Rule: rule, Pane: pane, Action: auditAction, Result: res, Model: model,
			RequestSHA256: a.reqSHA, LatencyMS: a.latency.Milliseconds()})
	}
}

// AbstainError says the model was not asked, or its answer must not be used,
// for a reason that is not an outage: redaction, busy, rate.
type AbstainError struct{ Reason string }

func (e *AbstainError) Error() string { return "jev: abstain:" + e.Reason }

// abstain audits an abstention and returns it as an error.
func (c *Client) abstain(rule, pane, model, reason, reqSHA string) error {
	c.audit(rule, pane, model, &result{reqSHA: reqSHA}, "abstain:"+reason)
	return &AbstainError{reason}
}

// secretPatterns are the design's redaction patterns (file 17), widened for
// quoted keys, hyphenated and prefixed names, Basic credentials and Stripe
// keys. The private key pattern also takes everything after an unterminated
// BEGIN line.
var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`[sr]k_(?:live|test)_[A-Za-z0-9]{8,}`),
	regexp.MustCompile(`xox[abprs]-\S+`),
	regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`),
	regexp.MustCompile(`glpat-\S+`),
	regexp.MustCompile(`eyJ[\w-]+\.[\w-]+\.[\w-]+`),
	regexp.MustCompile(`(?i)authorization:\s*(?:bearer|basic)\s+\S+`),
	regexp.MustCompile(`\w+://[^/\s:]+:[^@\s]+@`),
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----(.*?-----END [A-Z ]*PRIVATE KEY-----|.*)`),
	// name (any prefix or suffix, "-" or "_"), optional closing quote, : or =,
	// then a quoted value (spaces allowed) or a bare word.
	regexp.MustCompile(`(?i)[\w-]*(?:password|passwd|secret|token|api[-_]?key|access[-_]?key|private[-_]?key)[\w-]*["']?[ \t]*[:=][ \t]*(?:"[^"\n]*"|'[^'\n]*'|\S+)`),
}

// Entropy rule: a run of at least 32 characters from [A-Za-z0-9+_=-] that has
// both a letter and a digit and more than 4.2 bits of Shannon entropy per
// character is treated as a credential. Random base64 or alphanumeric tokens
// score about 4.8 to 5.2; hex digests (at most 4.0), UUIDs, words, camelCase
// identifiers (no digit) and paths (no "/" in the run) do not reach it.
const (
	entropyMinLen  = 32
	entropyMinBits = 4.2
)

var entropyRun = regexp.MustCompile(`[A-Za-z0-9+_=-]{32,}`)

func highEntropy(tok string) bool {
	var letter, digit bool
	freq := map[rune]float64{}
	for _, r := range tok {
		freq[r]++
		letter = letter || (r|0x20 >= 'a' && r|0x20 <= 'z')
		digit = digit || (r >= '0' && r <= '9')
	}
	if !letter || !digit {
		return false
	}
	h, n := 0.0, float64(len(tok))
	for _, c := range freq {
		h -= c / n * math.Log2(c/n)
	}
	return h > entropyMinBits
}

// borderRune reports a space or a box-drawing border that a TUI puts around
// wrapped text.
func borderRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || (r >= 0x2500 && r <= 0x257f) || r == '|'
}

func tokenRune(r rune) bool {
	return r < 0x80 && (r == '_' || r == '-' || r == '+' || r == '=' || r == '.' || r == '/' ||
		(r >= '0' && r <= '9') || (r|0x20 >= 'a' && r|0x20 <= 'z'))
}

// joined returns s with the row breaks inside a wrapped token removed, and the
// original offset of each byte of the result. A break is removed, with the
// padding and borders around it, only when the row ends in at least 16 token
// characters and the next row starts with one: that is how a TUI wraps a long
// token, and it keeps ordinary rows apart.
func joined(s string) (string, []int) {
	lines := strings.Split(s, "\n")
	var sb strings.Builder
	var idx []int
	off, joinPrev := 0, false
	for i, line := range lines {
		cs, ce := 0, len(line)
		if joinPrev {
			for cs < ce {
				r, w := utf8.DecodeRuneInString(line[cs:ce])
				if !borderRune(r) {
					break
				}
				cs += w
			}
		}
		tail := ce
		for tail > cs {
			r, w := utf8.DecodeLastRuneInString(line[cs:tail])
			if !borderRune(r) {
				break
			}
			tail -= w
		}
		joinNext := false
		if i+1 < len(lines) {
			run := 0
			for k := tail; k > cs && tokenRune(rune(line[k-1])); k-- {
				run++
			}
			next := strings.TrimLeftFunc(lines[i+1], borderRune)
			joinNext = run >= 16 && next != "" && tokenRune(rune(next[0]))
		}
		if joinNext {
			ce = tail
		}
		for k := cs; k < ce; k++ {
			sb.WriteByte(line[k])
			idx = append(idx, off+k)
		}
		if i+1 < len(lines) && !joinNext {
			sb.WriteByte('\n')
			idx = append(idx, off+len(line))
		}
		off += len(line) + 1
		joinPrev = joinNext
	}
	return sb.String(), idx
}

// redact replaces every secret in s with [REDACTED]. Patterns run on s and on
// its joined view; a match in the joined view redacts the original bytes from
// its first to its last byte, so the wrapped pieces and the borders between
// them go too. When a secret ends a row, the first word of the next row may
// be taken with it: a wrapped continuation cannot be told from a following
// row, and the safe side is to redact.
func redact(s string) string {
	v, idx := joined(s)
	type span struct{ a, b int }
	var spans []span
	find := func(text string, orig func(a, b int) span) {
		for _, re := range secretPatterns {
			for _, m := range re.FindAllStringIndex(text, -1) {
				spans = append(spans, orig(m[0], m[1]))
			}
		}
		for _, m := range entropyRun.FindAllStringIndex(text, -1) {
			if highEntropy(text[m[0]:m[1]]) {
				spans = append(spans, orig(m[0], m[1]))
			}
		}
	}
	find(s, func(a, b int) span { return span{a, b} })
	if v != s {
		find(v, func(a, b int) span { return span{idx[a], idx[b-1] + 1} })
	}
	if len(spans) == 0 {
		return s
	}
	slices.SortFunc(spans, func(x, y span) int { return x.a - y.a })
	// Merge overlapping spans so each secret becomes one marker.
	var out strings.Builder
	pos := 0
	for i := 0; i < len(spans); {
		a, end := spans[i].a, spans[i].b
		for i++; i < len(spans) && spans[i].a <= end; i++ {
			end = max(end, spans[i].b)
		}
		out.WriteString(s[pos:a])
		out.WriteString("[REDACTED]")
		pos = end
	}
	out.WriteString(s[pos:])
	return out.String()
}

// excerpt is the redacted screen limited to its last MaxExcerpt bytes. ok is
// false if redaction changed or removed a row in hits. Redacting before
// cutting keeps a secret that straddles the cut from leaving a tail behind.
func excerpt(screen string, hits []string, key string) (state string, ok bool) {
	scrub := func(s string) string {
		if key != "" {
			s = strings.ReplaceAll(s, key, "[REDACTED]")
		}
		return redact(s)
	}
	state = scrub(screen)
	for _, h := range hits {
		if scrub(h) != h || (strings.Contains(screen, h) && !strings.Contains(state, h)) {
			return "", false
		}
	}
	if len(state) > MaxExcerpt {
		state = state[len(state)-MaxExcerpt:]
		for !utf8.RuneStart(state[0]) { // do not start inside a rune
			state = state[1:]
		}
	}
	return state, true
}

// validateChoice applies the design's answer checks to a choice answer.
func validateChoice(options []string, choice *string, probs map[string]float64) error {
	if choice == nil || len(probs) != len(options) {
		return errors.New("jev: choice answer has the wrong shape")
	}
	sum, best := 0.0, -1.0
	for _, o := range options {
		p, ok := probs[o]
		if !ok || p < 0 || p > 1 {
			return fmt.Errorf("jev: option %q has no probability between 0 and 1", o)
		}
		sum += p
		best = max(best, p)
	}
	if math.Abs(sum-1) > 0.01 {
		return fmt.Errorf("jev: probabilities sum to %g", sum)
	}
	if p, ok := probs[*choice]; !ok || p != best {
		return fmt.Errorf("jev: choice %q is not the top option", *choice)
	}
	return nil
}

// call sends one question and returns the validated answer. Order: redaction
// abstain, cache, per-question call cap, in-flight limits, request. A failed
// request is an outage: audited as "error" and warned about once until a
// success. Abstentions are not outages.
func (c *Client) call(rule, pane, model, question string, options []string, screen string, hits []string) (*result, error) {
	if model == "" {
		return nil, errors.New("jev: no model: set jev_model in the config or model: in the rule")
	}
	key, kerr := c.Key()
	state, ok := excerpt(screen, hits, key)
	if !ok {
		return nil, c.abstain(rule, pane, model, "redaction", "")
	}
	spec := map[string]any{"type": "noul", "instructions": question}
	if len(options) > 0 {
		crit := make(map[string]string, len(options))
		for _, o := range options {
			crit[o] = o
		}
		spec = map[string]any{"type": "choice", "instructions": question, "criteria": crit}
	}
	body, err := json.Marshal(map[string]any{"model": model, "state": state, "questions": map[string]any{questionID: spec}})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	reqSHA := hex.EncodeToString(sum[:])
	// The body holds the model, question, options and redacted excerpt, so its
	// hash is the design's cache key.
	capKey := pane + "\x00" + question + "\x00" + strings.Join(options, "\x00")

	c.mu.Lock()
	now := c.Now()
	if hit, ok := c.cache[reqSHA]; ok && now.Before(hit.expires) {
		c.mu.Unlock()
		return &result{w: hit.w, reqSHA: reqSHA}, nil
	}
	c.calls[capKey] = slices.DeleteFunc(c.calls[capKey], func(t time.Time) bool { return now.Sub(t) >= CapWindow })
	reason := ""
	switch {
	case len(c.calls[capKey]) >= CallCap:
		reason = "rate"
	case c.inflight[pane] || c.total >= MaxInflight:
		reason = "busy"
	}
	if reason != "" {
		c.mu.Unlock()
		return nil, c.abstain(rule, pane, model, reason, reqSHA)
	}
	c.calls[capKey] = append(c.calls[capKey], now)
	c.inflight[pane] = true
	c.total++
	c.mu.Unlock()

	var res *result
	err = kerr
	if err != nil {
		res = &result{}
	} else {
		res, err = c.send(body, key, options)
	}
	res.reqSHA = reqSHA

	c.mu.Lock()
	delete(c.inflight, pane)
	c.total--
	warn := err != nil && !c.down
	c.down = err != nil
	if err == nil {
		c.cache[reqSHA] = cached{w: res.w, expires: c.Now().Add(CacheTTL)}
	}
	c.mu.Unlock()
	if err != nil {
		c.audit(rule, pane, model, res, "error")
		if warn && c.Warn != nil {
			c.Warn(OutageWarning)
		}
		return nil, err
	}
	return res, nil
}

// send posts body and validates the response. The result is never nil: on an
// error it still carries the latency.
func (c *Client) send(body []byte, key string, options []string) (*result, error) {
	res := &result{}
	start := time.Now()
	defer func() { res.latency = time.Since(start) }()
	req, err := http.NewRequest(http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return res, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return res, err
	}
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("jev: HTTP %d", resp.StatusCode)
	}
	var out wire
	if err := json.Unmarshal(raw, &out); err != nil {
		return res, fmt.Errorf("jev: malformed response: %w", err)
	}
	a, ok := out.Answers[questionID]
	if !ok {
		return res, errors.New("jev: response has no answer")
	}
	res.w = answerOf{Model: out.Model, Noul: a.Noul, Choice: a.Choice, Probabilities: a.Probabilities}
	if len(options) == 0 {
		if a.Noul == nil || *a.Noul < 0 || *a.Noul > 1 {
			return res, errors.New("jev: no noul answer between 0 and 1")
		}
	} else if err := validateChoice(options, a.Choice, a.Probabilities); err != nil {
		return res, err
	}
	return res, nil
}

// LLM is the rules.LLM callback: a bool for llm (no options) and a string for
// llm_choice. An abstention or outage is an error, which the engine counts as
// no match.
func (c *Client) LLM(rule, pane, model, question string, options []string, screen string, hitRows []string, threshold, margin float64) (any, error) {
	if len(options) == 0 {
		yes, err := c.ask(rule, pane, model, question, screen, hitRows, threshold)
		if err != nil {
			return nil, err
		}
		return yes, nil
	}
	choice, err := c.askChoice(rule, pane, model, question, options, screen, hitRows, threshold, margin)
	if err != nil {
		return nil, err
	}
	return choice, nil
}
