package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func readLines(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("LITTY_TEST_ROOT"), "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// An entry built from a screen with a secret holds the screen's hash only.
func TestEntryHoldsNoScreenText(t *testing.T) {
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	const secret = "hunter2-API-KEY-abc"
	screen := "Do you want to proceed?\nexport TOKEN=" + secret + "\n"
	err := Write(Entry{Rule: "approve", Pane: "%3", Project: "litty", Action: "answer", Result: "sent", ScreenSHA256: SHA256Hex(screen)})
	if err != nil {
		t.Fatal(err)
	}
	line := readLines(t)[0]
	for _, bad := range []string{secret, "Do you want", "TOKEN"} {
		if strings.Contains(line, bad) {
			t.Errorf("audit line contains %q: %s", bad, line)
		}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	if m["screen_sha256"] != SHA256Hex(screen) || len(SHA256Hex(screen)) != 64 {
		t.Errorf("screen_sha256 = %v", m["screen_sha256"])
	}
	for _, k := range []string{"time", "rule", "pane", "project", "action", "result"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing field %q in %s", k, line)
		}
	}
	for _, k := range []string{"model", "request_sha256", "latency_ms"} {
		if _, ok := m[k]; ok {
			t.Errorf("non-llm entry has %q", k)
		}
	}
}

func TestLLMFieldsAndTime(t *testing.T) {
	t.Setenv("LITTY_TEST_ROOT", t.TempDir())
	before := time.Now().Add(-time.Second)
	if err := Write(Entry{Rule: "r", Pane: "%1", Action: "answer", Result: "llm_yes", Model: "m1", RequestSHA256: "ab", LatencyMS: 42}); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(readLines(t)[0]), &m); err != nil {
		t.Fatal(err)
	}
	if m["model"] != "m1" || m["request_sha256"] != "ab" || m["latency_ms"] != float64(42) {
		t.Errorf("llm fields: %v", m)
	}
	ts, err := time.Parse(time.RFC3339Nano, m["time"].(string))
	if err != nil || ts.Before(before) {
		t.Errorf("time %v err %v", m["time"], err)
	}
}

// Lines are appended whole, mode 0600, also from concurrent writers.
func TestAppendModeAndConcurrency(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LITTY_TEST_ROOT", root)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Write(Entry{Rule: "r", Pane: "%1", Action: "type", Result: "sent"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	lines := readLines(t)
	if len(lines) != 20 {
		t.Fatalf("%d lines, want 20", len(lines))
	}
	for _, l := range lines {
		if !json.Valid([]byte(l)) {
			t.Errorf("torn line %q", l)
		}
	}
	st, _ := os.Stat(filepath.Join(root, "state", "audit.jsonl"))
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %o", st.Mode().Perm())
	}
}
