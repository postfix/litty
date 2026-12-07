package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"litty/internal/config"
	"litty/internal/fixture"
	"litty/internal/rules"
)

// cmdTest runs rules against recorded screens: `litty test <rules> <dir>`.
// <rules> is a rules file or a folder of *.rules files. It prints one line
// per fixture and exits 1 if any result differs from the fixture's expect;
// with --no-expect it ignores expect and exits 1 only if a rule fails to load.
func cmdTest(args []string, stdout, stderr io.Writer) int {
	noExpect := slices.Contains(args, "--no-expect")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--no-expect" })
	if len(args) != 2 {
		fmt.Fprint(stderr, "usage: litty test [--no-expect] <rules file or folder> <fixture folder>\n")
		return exitUsage
	}
	// The model is never called: fixtures carry the answers. A model name is
	// needed only so rules that use llm compile.
	cfg, _ := config.Load()
	if cfg.JevModel == "" {
		cfg.JevModel = "fixture"
	}
	eng := rules.New()
	eng.SkipFileChecks = true
	st, err := os.Stat(args[0])
	if err == nil && st.IsDir() {
		err = eng.Load(args[0], cfg)
	} else if err == nil {
		err = eng.LoadFiles([]string{args[0]}, cfg)
	}
	if err != nil {
		fmt.Fprintln(stderr, "litty test:", err)
		return exitError
	}
	fixtures, err := fixture.Load(args[1])
	if err != nil {
		fmt.Fprintln(stderr, "litty test:", err)
		return exitError
	}
	if len(fixtures) == 0 {
		fmt.Fprintf(stderr, "litty test: no fixtures in %s\n", args[1])
		return exitOK
	}
	code := exitOK
	for _, f := range fixtures {
		l := fixture.Run(eng, f)
		fmt.Fprintln(stdout, l)
		if !noExpect && !l.OK() {
			code = exitError
			if l.Want == nil {
				fmt.Fprintf(stderr, "litty test: %s has no expect\n", l.Fixture)
			} else {
				fmt.Fprintf(stderr, "litty test: %s: want %s %s %s\n", l.Fixture, l.Want.Rule, l.Want.Action, l.Want.Result)
			}
		}
	}
	return code
}
