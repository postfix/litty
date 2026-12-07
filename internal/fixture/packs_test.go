package fixture

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"litty/internal/config"
	"litty/internal/rules"
	"litty/packs"
)

func packNames(t *testing.T) []string {
	t.Helper()
	names, err := fs.Glob(packs.FS, "*.rules")
	if err != nil || len(names) != 4 {
		t.Fatalf("packs: %v %v, want claude, codex, agy and omp", names, err)
	}
	return names
}

func engineOf(t *testing.T, src string) *rules.Engine {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.rules"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := rules.New()
	if err := eng.Load(dir, config.Config{JevModel: "fixture"}); err != nil {
		t.Fatal(err)
	}
	return eng
}

func packFixtures(t *testing.T, agent string) []Fixture {
	t.Helper()
	fx, err := Load(filepath.Join("..", "..", "fixtures", agent))
	if err != nil || len(fx) == 0 {
		t.Fatalf("fixtures of %s: %d %v", agent, len(fx), err)
	}
	return fx
}

// Every pack gives, over every recorded screen of its agent, the outcome the
// fixture expects: a pack that no longer fits the agent's wording or layout
// fails here.
func TestPacksGiveTheExpectedOutcomeOnEveryFixture(t *testing.T) {
	for _, name := range packNames(t) {
		agent := strings.TrimSuffix(name, ".rules")
		src, _ := fs.ReadFile(packs.FS, name)
		eng := engineOf(t, string(src))
		for _, f := range packFixtures(t, agent) {
			t.Run(f.Name, func(t *testing.T) {
				l := Run(eng, f)
				if l.Want == nil || !l.OK() {
					t.Fatalf("got %q, want %+v", l, l.Want)
				}
			})
		}
	}
}

// uncomment returns the example rules of a pack: the lines that start "#| ".
func uncomment(src string) string {
	var b strings.Builder
	for _, ln := range strings.Split(src, "\n") {
		if rest, ok := strings.CutPrefix(ln, "#| "); ok {
			b.WriteString(rest + "\n")
		}
	}
	return b.String()
}

// The commented answer examples are real rules: uncommented, each is a
// dry-run rule that would answer every recorded approval prompt of its agent
// and does nothing on any other screen.
func TestPackExamplesWouldAnswerEveryApprovalPrompt(t *testing.T) {
	for _, name := range packNames(t) {
		agent := strings.TrimSuffix(name, ".rules")
		t.Run(agent, func(t *testing.T) {
			src, _ := fs.ReadFile(packs.FS, name)
			ex := uncomment(string(src))
			if ex == "" {
				t.Fatal("no commented examples")
			}
			eng := engineOf(t, ex)
			if len(eng.Rules()) < 2 {
				t.Fatalf("%d example rules, want an approving and a declining one", len(eng.Rules()))
			}
			for _, r := range eng.Rules() {
				if !r.DryRun {
					t.Errorf("example %q is not dry_run", r.Name)
				}
			}
			for _, f := range packFixtures(t, agent) {
				lines := Lines(eng, f)
				if !strings.HasPrefix(path.Base(f.Name), "approval") {
					if len(lines) != 0 {
						t.Errorf("%s: examples act on a screen that is no approval: %v", f.Name, lines)
					}
					continue
				}
				if len(lines) != len(eng.Rules()) {
					t.Errorf("%s: %d of %d examples decided: %v", f.Name, len(lines), len(eng.Rules()), lines)
				}
				for _, l := range lines {
					if l.Action != "answer" || l.Result != "would_answer" {
						t.Errorf("%s: %v", f.Name, l)
					}
				}
			}
		})
	}
}

var cursorLineRe = regexp.MustCompile(`cursor_line: ("(?:[^"\\]|\\.)*")`)

// The cursor_line a pack documents for typing is a rule option: it must
// unquote, compile and match the cursor row of the agent's idle screen.
func TestPackCursorLineMatchesTheIdleInputRow(t *testing.T) {
	for _, name := range packNames(t) {
		agent := strings.TrimSuffix(name, ".rules")
		src, _ := fs.ReadFile(packs.FS, name)
		m := cursorLineRe.FindStringSubmatch(string(src))
		if m == nil {
			if agent == "omp" {
				continue // the input box has no stable cursor row (see the pack)
			}
			t.Errorf("%s: no cursor_line documented", agent)
			continue
		}
		pat, err := strconv.Unquote(m[1])
		if err != nil {
			t.Errorf("%s: %v", agent, err)
			continue
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			t.Errorf("%s: %v", agent, err)
			continue
		}
		for _, f := range packFixtures(t, agent) {
			if !strings.HasPrefix(path.Base(f.Name), "idle") {
				continue
			}
			if row := f.Screen[f.Meta.CursorRow]; !re.MatchString(row) {
				t.Errorf("%s %s: %q does not match cursor row %q", agent, f.Name, pat, row)
			}
		}
	}
}
