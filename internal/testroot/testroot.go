// Package testroot gives a test binary a private LITTY_TEST_ROOT, so code that
// reaches internal/config never creates folders in the real home. Each package
// whose tests can reach config calls Run from its TestMain.
package testroot

import (
	"os"
	"testing"
)

// Run sets LITTY_TEST_ROOT to a fresh folder under TMPDIR when it is unset,
// runs the tests, removes the folder and returns the exit code.
func Run(m *testing.M) int {
	if os.Getenv("LITTY_TEST_ROOT") == "" {
		dir, err := os.MkdirTemp("", "litty-test-root-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		os.Setenv("LITTY_TEST_ROOT", dir)
	}
	return m.Run()
}
