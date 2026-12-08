// Package examples checks the rule files in this folder: each one loads, is
// safe to copy (a send is a dry run), is narrowed to the placeholder project,
// and gives the outcome that each of its fixtures under fixtures/<name>/
// expects. Model answers for llm() and llm_choice() come from the fixtures.
package examples

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"litty/internal/config"
	"litty/internal/fixture"
	"litty/internal/rules"
	"litty/internal/testroot"
)

func TestMain(m *testing.M) { os.Exit(testroot.Run(m)) }

// placeholder is the project every example is narrowed to; the fixtures'
// pane.project is the same path.
const placeholder = "/home/me/WorkSpace/my-project"

func exampleFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.rules")
	if err != nil || len(files) < 10 {
		t.Fatalf("example rule files: %v %v, want at least 10", files, err)
	}
	return files
}

func load(t *testing.T, file string) *rules.Engine {
	t.Helper()
	eng := rules.New()
	eng.SkipFileChecks = true // a git checkout is often mode 0664
	if err := eng.LoadFiles([]string{file}, config.Config{JevModel: "fixture"}); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return eng
}

// Every example gives, over each of its fixtures, the outcome the fixture
// expects, and every rule of the file fires on at least one fixture.
func TestExamplesGiveTheExpectedOutcomeOnTheirFixtures(t *testing.T) {
	for _, file := range exampleFiles(t) {
		stem := strings.TrimSuffix(file, ".rules")
		t.Run(stem, func(t *testing.T) {
			eng := load(t, file)
			fx, err := fixture.Load(filepath.Join("fixtures", stem))
			if err != nil || len(fx) < 2 {
				t.Fatalf("fixtures of %s: %d %v, want a firing and a silent case", stem, len(fx), err)
			}
			fired := map[string]bool{}
			for _, f := range fx {
				if l := fixture.Run(eng, f); !l.OK() {
					t.Errorf("%s: got %q, want %+v", f.Name, l, l.Want)
				}
				for _, l := range fixture.Lines(eng, f) {
					fired[l.Rule] = true
				}
			}
			for _, r := range eng.Rules() {
				if !fired[r.Name] {
					t.Errorf("rule %q fires on no fixture", r.Name)
				}
			}
		})
	}
}

// An example is safe to copy: a send is a dry run, and the rule is narrowed
// to the placeholder project so it does nothing until its owner edits the path.
func TestExamplesAreDryRunNarrowedAndDocumented(t *testing.T) {
	for _, file := range exampleFiles(t) {
		t.Run(file, func(t *testing.T) {
			for _, r := range load(t, file).Rules() {
				if slices.Contains([]string{"answer", "type", "keys"}, r.Action) && !r.DryRun {
					t.Errorf("rule %q sends and is not dry_run", r.Name)
				}
			}
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			src := string(b)
			if !strings.Contains(src, "# Scope: every pane") &&
				strings.Count(src, `pane.project == "`+placeholder+`"`) < strings.Count(src, "\nrule ") {
				t.Errorf("a rule is not narrowed with pane.project == %q", placeholder)
			}
			for _, h := range []string{"# What it does", "# Agent", "# Install", "# Test"} {
				if !strings.Contains(src, h) {
					t.Errorf("header lacks %q", h)
				}
			}
			if strings.Contains(src, ".litty-agents-scratch") {
				t.Error("recorded scratch path in file")
			}
		})
	}
}

// Every fixture folder belongs to an example.
func TestEveryFixtureFolderHasAnExample(t *testing.T) {
	dirs, _ := filepath.Glob("fixtures/*")
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Base(d) + ".rules"); err != nil {
			t.Errorf("%s has no example rule file", d)
		}
	}
}
