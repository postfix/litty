// Package audit appends one JSON line per engine action to
// STATEDIR/audit.jsonl. An entry carries hashes, never screen text.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"litty/internal/config"
)

// Entry is one audit line. Result is one of sent, uncertain, refused:<reason>,
// popup, started, expired, dropped, stale, would_<action> or an llm result.
// Model, RequestSHA256 and LatencyMS are set only for llm entries.
type Entry struct {
	Time          time.Time `json:"time"`
	Rule          string    `json:"rule"`
	Pane          string    `json:"pane"`
	Project       string    `json:"project"`
	Action        string    `json:"action"`
	Result        string    `json:"result"`
	ScreenSHA256  string    `json:"screen_sha256,omitempty"`
	Model         string    `json:"model,omitempty"`
	RequestSHA256 string    `json:"request_sha256,omitempty"`
	LatencyMS     int64     `json:"latency_ms,omitempty"`
}

// SHA256Hex is the hex SHA-256 of s: how screens and requests enter an Entry.
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

var mu sync.Mutex

// Write appends e as one line, synchronously, to STATEDIR/audit.jsonl (opened
// O_APPEND, mode 0600). A zero Time becomes the current time. There is no
// rotation; the README documents logrotate.
func Write(e Entry) error {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	f, err := os.OpenFile(filepath.Join(config.StateDir(), "audit.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	// One write call per line, so a line is never torn.
	_, err = f.Write(append(line, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
