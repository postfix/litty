package gate_test

import (
	"path/filepath"
	"testing"

	"litty/internal/config"
	"litty/internal/fixture"
	"litty/internal/rules"
)

// TestGateFixtures runs every case of fixtures/_gate (file 13) through the
// engine and the gate's checks.
func TestGateFixtures(t *testing.T) {
	dir := filepath.Join("..", "..", "fixtures", "_gate")
	eng := rules.New()
	eng.SkipFileChecks = true // a git checkout is often mode 0664
	if err := eng.LoadFiles([]string{filepath.Join(dir, "_gate.rules")}, config.Config{}); err != nil {
		t.Fatal(err)
	}
	fx, err := fixture.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx) < 30 {
		t.Fatalf("only %d gate fixtures found in %s", len(fx), dir)
	}
	for _, f := range fx {
		t.Run(f.Name, func(t *testing.T) {
			if l := fixture.Run(eng, f); !l.OK() {
				t.Fatalf("got %q, want %+v", l, *f.Meta.Expect)
			}
		})
	}
}
