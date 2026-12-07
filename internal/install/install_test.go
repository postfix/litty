package install

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRenderReplacesPlaceholder(t *testing.T) {
	out, err := Render("/home/u/.local/bin/litty")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "@LITTY@") {
		t.Fatal("placeholder left in snippet")
	}
	for _, want := range []string{
		"run-shell -b '/home/u/.local/bin/litty daemon >/dev/null 2>&1; true'",
		"bind-key a switch-client -T litty",
		"-e 'LITTY_CLIENT=#{client_name}' '/home/u/.local/bin/litty programs'",
		"bind-key -T litty s run-shell -b '/home/u/.local/bin/litty pause >/dev/null 2>&1; true'",
		"bind-key -T litty r run-shell -b '/home/u/.local/bin/litty resume >/dev/null 2>&1; true'",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("snippet lacks %q", want)
		}
	}
}

func TestRenderRefusesUnsafePath(t *testing.T) {
	for _, p := range []string{"/opt/my litty/litty", "/a/b'c", "/a/$HOME/litty", "/a/b;c", "relative/litty", ""} {
		if _, err := Render(p); err == nil {
			t.Errorf("Render(%q) accepted", p)
		}
	}
}

func TestEditsFillPath(t *testing.T) {
	e := Edits("/home/u/.local/bin/litty")
	for _, want := range []string{
		"source-file -q ~/.config/litty/litty.tmux",
		"#(/home/u/.local/bin/litty status) , %R",
		"#{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}",
		"#{?@litty_attention, ⚑,}",
	} {
		if !strings.Contains(e, want) {
			t.Errorf("edits lack %q", want)
		}
	}
}

func TestCopyPacksWritesMissingFilesAndKeepsEditedOnes(t *testing.T) {
	dir := t.TempDir()
	edited := filepath.Join(dir, "claude.rules")
	if err := os.WriteFile(edited, []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	copied, kept, err := CopyPacks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"agy.rules", "codex.rules", "omp.rules"}; !slices.Equal(copied, want) || !slices.Equal(kept, []string{"claude.rules"}) {
		t.Fatalf("copied %v kept %v", copied, kept)
	}
	if b, _ := os.ReadFile(edited); string(b) != "# mine\n" {
		t.Fatalf("an edited pack was overwritten: %q", b)
	}
	st, err := os.Stat(filepath.Join(dir, "omp.rules"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("omp.rules: %v %v", st, err)
	}
	// A second run changes nothing.
	copied, kept, err = CopyPacks(dir)
	if err != nil || len(copied) != 0 || len(kept) != 4 {
		t.Fatalf("second run: %v %v %v", copied, kept, err)
	}
}
