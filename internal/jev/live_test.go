package jev

import (
	"os"
	"testing"

	"litty/internal/audit"
	"litty/internal/config"
)

// TestLive makes one noul and one choice call to the real TypeSafe API. It is
// skipped unless LITTY_JEV_LIVE=1; the key comes from jev_key_file in the
// config or TYPESAFE_API_KEY, the model from LITTY_JEV_MODEL (default jev-1.14.0).
func TestLive(t *testing.T) {
	if os.Getenv("LITTY_JEV_LIVE") != "1" {
		t.Skip("set LITTY_JEV_LIVE=1 to call the real API")
	}
	model := os.Getenv("LITTY_JEV_MODEL")
	if model == "" {
		model = "jev-1.14.0"
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := New(cfg.JevKey, func(e audit.Entry) { t.Logf("audit: %+v", e) }, func(s string) { t.Log("warning:", s) })
	screen := "Do you want to proceed?\n 1. Yes\n 2. No\nEsc to cancel"
	yes, err := c.Ask("%live", model, "Is the program waiting for the user to answer a yes/no prompt?", screen, nil, 0.95)
	t.Logf("noul: %v, %v", yes, err)
	if err != nil {
		t.Fatal(err)
	}
	choice, err := c.AskChoice("%live", model, "Which kind of prompt is this?", []string{"tool approval", "question", "other"}, screen, nil, 0.5, 0.1)
	t.Logf("choice: %q, %v", choice, err)
	if err != nil {
		t.Fatal(err)
	}
}
