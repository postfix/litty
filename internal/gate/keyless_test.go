package gate

import (
	"strings"
	"testing"

	"litty/internal/tmux"
)

// A menu without option keys (omp's approval box): the selection moves with
// Down and Up and Enter commits.
const ruleKeyless = `rule "k" [program: omp, prompt_rows: 3, footer_rows: 1,
  option_line: "^│ (?:(?P<sel>❯)|\\s) (?P<label>Approve|Approve for this session|Deny)\\s*│$"] {
  has_keyword(["Allow tool"])
} -> answer(label="LABEL")`

func keylessRows(selected int) []string {
	labels := []string{"Approve", "Approve for this session", "Deny"}
	rows := []string{"╭─ Allow tool: bash ─────────╮", "│ Command: touch x           │"}
	for i, l := range labels {
		mark := " "
		if i == selected {
			mark = "❯"
		}
		rows = append(rows, "│ "+mark+" "+l+strings.Repeat(" ", 26-len(l))+"│")
	}
	return append(rows, "│ ↑/↓ choose                 │", "")
}

func keylessSetup(t *testing.T, label string, selected int) (*fake, tmux.Snapshot) {
	t.Helper()
	src := strings.Replace(ruleKeyless, "LABEL", label, 1)
	eng, _ := engineWith(t, strings.Replace(src, "footer_rows: 1,", "footer_rows: 1, allow_dont_ask: true,", 1))
	rows := keylessRows(selected)
	d := decide(t, eng, "omp", rows, 6)
	snap := snapAt("omp", rows, 6)
	f := &fake{t: t, caps: []tmux.Snapshot{snap, snapAt("omp", []string{"gone"}, 0)}}
	if r := f.gate(eng).Send(d); r.Status != "sent" {
		t.Fatalf("status %q", r.Status)
	}
	return f, snap
}

func TestKeylessAnswerSendsDownsThenEnterInOneIfShell(t *testing.T) {
	for _, c := range []struct {
		label    string
		selected int
		want     string
	}{
		{"Deny", 0, "send-keys -t %3 Down Down ; send-keys -t %3 Enter"},
		{"Approve for this session", 0, "send-keys -t %3 Down ; send-keys -t %3 Enter"},
		{"Approve", 2, "send-keys -t %3 Up Up ; send-keys -t %3 Enter"},
		{"Deny", 2, "send-keys -t %3 Enter"},
	} {
		f, _ := keylessSetup(t, c.label, c.selected)
		c2 := f.ifShell()
		if len(c2) != 7 || c2[5] != c.want {
			t.Errorf("%s from row %d: send %q, want %q", c.label, c.selected, c2[5:6], c.want)
		}
	}
}

func TestKeylessAtomicConditionPinsTheSelectedRow(t *testing.T) {
	f, _ := keylessSetup(t, "Deny", 0)
	cond := f.ifShell()[4]
	// the main anchor and the selected row, each an exact 1-based line number
	if n := strings.Count(cond, "#{C:"); n != 2 {
		t.Fatalf("%d C terms in %s", n, cond)
	}
	if !strings.Contains(cond, "Approve") || !strings.Contains(cond, ",3}") {
		t.Fatalf("selected row 3 (1-based) not pinned: %s", cond)
	}
}

func TestKeylessRefusals(t *testing.T) {
	for _, c := range []struct {
		name, rule string
		rows       []string
		want       string
	}{
		{"no row is selected", ruleKeyless, keylessRows(-1), "no_selection"},
		{"two rows are selected", ruleKeyless, twoSelected(), "no_selection"},
		{"a key argument has no key to send", `rule "k" [program: omp, prompt_rows: 3, footer_rows: 1,
  option_line: "^│ (?:(?P<sel>❯)|\\s) (?P<label>Approve|Approve for this session|Deny)\\s*│$"] { has_keyword(["Allow tool"]) } -> answer(label="Deny", key="1")`, keylessRows(0), "bad_key"},
		{"a session-wide option needs allow_dont_ask", strings.Replace(ruleKeyless, "LABEL", "Approve for this session", 1), keylessRows(0), "dont_ask_option"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := strings.Replace(c.rule, "LABEL", "Deny", 1)
			eng, _ := engineWith(t, src)
			d := decide(t, eng, "omp", c.rows, 6)
			if _, err := Check(snapAt("omp", c.rows, 6), d, eng); err == nil || err.Error() != c.want {
				t.Fatalf("err %v, want %s", err, c.want)
			}
		})
	}
}

func twoSelected() []string {
	r := keylessRows(0)
	r[4] = strings.Replace(r[4], "│   Deny", "│ ❯ Deny", 1)
	return r
}

func TestKeylessPostSendCheck(t *testing.T) {
	eng, _ := engineWith(t, strings.Replace(ruleKeyless, "LABEL", "Deny", 1))
	rows := keylessRows(0)
	d := decide(t, eng, "omp", rows, 6)
	still := snapAt("omp", keylessRows(2), 6) // the selection moved but the box stays
	f := &fake{caps: []tmux.Snapshot{snapAt("omp", rows, 6), still}}
	if r := f.gate(eng).Send(d); r.Status != "uncertain" {
		t.Fatalf("box still shown: %q", r.Status)
	}
}
