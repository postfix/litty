// Package fixture loads recorded screens with their expected rule outcome and
// runs them through the rule engine and the gate's checks with no effects.
package fixture

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"litty/internal/gate"
	"litty/internal/rules"
	runargs "litty/internal/run"
	"litty/internal/tmux"
)

// Capture is the screen the gate sees at send time.
type Capture struct {
	ScreenFile string `json:"screen_file"`
	CursorRow  *int   `json:"cursor_row"`
	Command    string `json:"command"`
	Project    string `json:"project"`
}

// Expect is the outcome a fixture must produce; "-" means none.
type Expect struct {
	Rule   string `json:"rule"`
	Action string `json:"action"`
	Result string `json:"result"`
}

// Meta is the <name>.json file of a fixture.
type Meta struct {
	Cols         int            `json:"cols"`
	Rows         int            `json:"rows"`
	CursorRow    int            `json:"cursor_row"`
	CursorCol    int            `json:"cursor_col"`
	Command      string         `json:"command"`
	CWD          string         `json:"cwd"`
	Project      string         `json:"project"`
	Session      string         `json:"session"`
	Window       string         `json:"window"`
	IdleSeconds  int            `json:"idle_seconds"`
	InMode       bool           `json:"in_mode"`
	InputOff     bool           `json:"input_off"`
	Synchronized bool           `json:"synchronized"`
	Paused       bool           `json:"paused"`  // extension: @litty_paused set at send time
	NoUTF8       bool           `json:"no_utf8"` // extension: the daemon found a non-UTF-8 client
	NewLines     string         `json:"new_lines"`
	LLM          map[string]any `json:"llm"`
	Capture      *Capture       `json:"capture"`
	Expect       *Expect        `json:"expect"`
}

// Fixture is one loaded fixture.
type Fixture struct {
	Name       string // path relative to the root, without extension
	Screen     []string
	CaptureRow []string // the capture's screen
	Meta       Meta
}

// Load reads every <name>.json (with its <name>.txt) under root, recursively,
// in path order. A missing or empty root has no fixtures.
func Load(root string) ([]Fixture, error) {
	var out []Fixture
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		name := strings.TrimSuffix(rel, ".json")
		f, err := loadOne(path, strings.TrimSuffix(path, ".json")+".txt", name)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		out = append(out, f)
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	slices.SortFunc(out, func(a, b Fixture) int { return cmp.Compare(a.Name, b.Name) })
	return out, err
}

func loadOne(jsonPath, txtPath, name string) (Fixture, error) {
	f := Fixture{Name: name}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		return f, err
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f.Meta); err != nil {
		return f, err
	}
	if f.Screen, err = readScreen(txtPath, f.Meta.Rows); err != nil {
		return f, err
	}
	f.CaptureRow = f.Screen
	if c := f.Meta.Capture; c != nil && c.ScreenFile != "" {
		if f.CaptureRow, err = readScreen(filepath.Join(filepath.Dir(txtPath), c.ScreenFile), f.Meta.Rows); err != nil {
			return f, err
		}
	}
	return f, nil
}

// readScreen reads a screen file: one line per row, padded to rows.
func readScreen(path string, rows int) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines, nil
}

// Line is the outcome of one fixture.
type Line struct {
	Fixture, Rule, Action, Result string
	Want                          *Expect
}

// OK reports whether the outcome equals the fixture's expectation.
func (l Line) OK() bool {
	return l.Want != nil && l.Want.Rule == l.Rule && l.Want.Action == l.Action && l.Want.Result == l.Result
}

func (l Line) String() string {
	return fmt.Sprintf("%s %s %s %s", l.Fixture, l.Rule, l.Action, l.Result)
}

// Run evaluates the fixture with no effects and reports the outcome of the
// first decision whose result is not a would_* one, else of the first
// decision, else "- - -".
func Run(eng *rules.Engine, f Fixture) Line {
	lines := Lines(eng, f)
	for _, l := range lines {
		if !strings.HasPrefix(l.Result, "would_") {
			return l
		}
	}
	if len(lines) > 0 {
		return lines[0]
	}
	return Line{Fixture: f.Name, Rule: "-", Action: "-", Result: "-", Want: f.Meta.Expect}
}

// Lines evaluates the fixture with no effects and returns the outcome of
// every decision the engine made, in order, up to the rule that stopped it.
func Lines(eng *rules.Engine, f Fixture) []Line {
	m := f.Meta
	id := "%1"
	defer eng.Forget(id)
	newLines, rowMap := strings.Join(f.Screen, "\n"), []int(nil)
	if m.NewLines != "" {
		newLines = m.NewLines
		rowMap = rowsOf(newLines, f.Screen)
	}
	ev := rules.Event{
		Pane: rules.Facts{ID: id, Session: cmpOr(m.Session, "$1"), Window: cmpOr(m.Window, "@1"),
			Command: m.Command, CWD: m.CWD, Project: m.Project, IdleSeconds: m.IdleSeconds},
		NewLines: newLines, RowMap: rowMap, Screen: strings.Join(f.Screen, "\n"),
		Rows: f.Screen, CursorRow: m.CursorRow,
	}
	snap := tmux.Snapshot{
		Rows: f.CaptureRow, CursorX: m.CursorCol, CursorY: m.CursorRow,
		InMode: m.InMode, InputOff: m.InputOff, Synchronized: m.Synchronized, Paused: m.Paused,
		RawCommand: m.Command, Path: m.CWD, Command: m.Command, Project: m.Project, UTF8OK: !m.NoUTF8,
	}
	if c := m.Capture; c != nil {
		if c.CursorRow != nil {
			snap.CursorY = *c.CursorRow
		}
		snap.Command, snap.RawCommand = cmpOr(c.Command, m.Command), cmpOr(c.Command, m.Command)
		snap.Project = cmpOr(c.Project, m.Project)
	}
	ask := func(_, _, _, q string, _ []string, _ string, _ []string, _, _ float64) (any, error) {
		if a, ok := m.LLM[q]; ok {
			return a, nil
		}
		return nil, fmt.Errorf("fixture has no answer for %q", q)
	}
	var lines []Line
	eng.Eval(ev, ask, func(d rules.Decision) bool {
		if d.Warning {
			return false
		}
		res := resultOf(eng, snap, d)
		lines = append(lines, Line{Fixture: f.Name, Rule: d.Rule.Name, Action: d.Action, Result: res, Want: m.Expect})
		return d.Rule.StopsAfter(res)
	})
	return lines
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// resultOf is the no-effect result of one decision.
func resultOf(eng *rules.Engine, snap tmux.Snapshot, d rules.Decision) string {
	switch d.Action {
	case "type", "keys", "answer":
		_, res := gate.Verdict(snap, d, eng)
		return res
	case "run":
		if d.Rule.DryRun {
			return "would_run"
		}
		argv, _ := d.Args["argv"].([]string)
		if why := runargs.RefuseArgs(argv, d.Rule.ArgvLit); why != "" {
			return why
		}
		return "started"
	default: // popup
		if d.Rule.DryRun {
			return "would_" + d.Action
		}
		return "queued"
	}
}

// rowsOf maps each line of text to the first screen row with the same text
// (trailing spaces ignored), or -1 when no row has it.
func rowsOf(text string, screen []string) []int {
	var out []int
	for _, ln := range strings.Split(text, "\n") {
		row := slices.IndexFunc(screen, func(r string) bool { return strings.TrimRight(r, " ") == strings.TrimRight(ln, " ") })
		out = append(out, row)
	}
	return out
}
