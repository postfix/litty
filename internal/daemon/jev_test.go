package daemon

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"litty/internal/jev"
)

// The daemon's model backend is the Jev client; an outage queues one warning
// popup for the last-used client that flags no window, and the call is audited.
func TestJevIsTheModelBackendAndItsOutageIsAnUnflaggedWarning(t *testing.T) {
	h := newHarness(t)
	q := h.withQueue()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusInternalServerError) }))
	t.Cleanup(srv.Close)
	h.d.wireJev()
	if h.d.Jev == nil || h.d.Ask == nil {
		t.Fatal("wireJev set no backend")
	}
	h.d.Jev.URL = srv.URL
	h.d.Jev.Key = func() (string, error) { return "k", nil }

	if got, err := h.d.ask("r1", "%1", "m", "q one", nil, "screen", nil, 0.95, 0.2); err == nil || got != nil {
		t.Fatalf("ask during an outage = %v, %v; want nil and an error", got, err)
	}
	if _, err := h.d.ask("r1", "%1", "m", "q two", nil, "screen", nil, 0.95, 0.2); err == nil {
		t.Fatal("second ask succeeded")
	}
	if q.Pending() != 1 {
		t.Fatalf("pending = %d, want one warning per outage", q.Pending())
	}
	if r := h.request(t); r.Kind != "warn" || r.Target != "last_used" || r.Flag || r.SourceWindow != "" || r.Payload.Text != jev.OutageWarning {
		t.Errorf("outage request = %+v", r)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.audits); n != 2 || h.audits[0].Action != "llm" || h.audits[0].Result != "error" || h.audits[0].Model != "m" || h.audits[0].Pane != "%1" || h.audits[0].Rule != "r1" || h.audits[0].Time.IsZero() {
		t.Errorf("audits = %+v", h.audits)
	}
}
