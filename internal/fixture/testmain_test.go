package fixture

import (
	"os"
	"testing"

	"litty/internal/testroot"
)

func TestMain(m *testing.M) { os.Exit(testroot.Run(m)) }
