package gate

import (
	"regexp"
	"testing"
)

func TestSanitize(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"apostrophe", "it's", "it?s"},
		{"semicolon", "a;b", "a?b"},
		{"brace", "a}b", "a?b"},
		{"format opener is two chars", "#{x", "??x"},
		{"dollar", "$HOME", "?HOME"},
		{"box drawing rune is one char", "│ x │", "? x ?"},
		{"allowed set kept", "a Z9 ./_-", "a Z9 ./_-"},
		{"emoji is one char", "a😀b", "a?b"},
	} {
		if got := Sanitize(c.in); got != c.want {
			t.Errorf("%s: Sanitize(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestFnmatch(t *testing.T) {
	for _, c := range []struct {
		pat, s string
		want   bool
	}{
		{"abc", "abc", true},
		{"abc", "abd", false},
		{"a*c", "a/b/c", true}, // * matches / (flags 0)
		{"a?c", "a/c", true},   // ? matches /
		{"a?c", "aéc", true},   // one character
		{"a??c", "aéc", true},  // raw bytes of the character
		{"a???c", "aéc", false},
		{"*x*", "abxcd", true},
		{"*x*", "abcd", false},
		{"", "", true},
		{"a?b???c", "aéb€c", false}, // never mixes the two readings
	} {
		if got := Fnmatch(c.pat, c.s); got != c.want {
			t.Errorf("Fnmatch(%q, %q) = %v, want %v", c.pat, c.s, got, c.want)
		}
	}
}

var defOpt = regexp.MustCompile(`^\W*(?P<key>\d)[.)]\s+(?P<label>.+?)[\s│\|]*$`)

func TestFindBlock(t *testing.T) {
	rows := []string{
		"header",   // 0
		"",         // 1
		"Proceed?", // 2
		"❯ 1. Yes", // 3
		"  2. No",  // 4
		"",         // 5
		"footer a", // 6
		"",         // 7
	}
	t.Run("block spans prompt rows above the first option to the last option", func(t *testing.T) {
		b, why := FindBlock(rows, 4, 2, 1, defOpt)
		if why != "" || b.Top != 1 || b.First != 3 || b.Last != 4 || len(b.Rows) != 4 {
			t.Fatalf("got %+v %q", b, why)
		}
		if len(b.Options) != 2 || b.Options[0] != (Option{Row: 3, Key: "1", Label: "Yes"}) || b.Options[1] != (Option{Row: 4, Key: "2", Label: "No"}) {
			t.Fatalf("options %+v", b.Options)
		}
	})
	t.Run("top is clamped to row 0", func(t *testing.T) {
		b, _ := FindBlock(rows, 4, 99, 1, defOpt)
		if b.Top != 0 {
			t.Fatalf("top %d", b.Top)
		}
	})
	t.Run("no option row is no_prompt", func(t *testing.T) {
		if _, why := FindBlock(rows, 2, 6, 0, defOpt); why != "no_prompt" {
			t.Fatalf("why %q", why)
		}
	})
	t.Run("a non-blank row below the last option is not_last unless footer_rows allows it", func(t *testing.T) {
		if _, why := FindBlock(rows, 7, 6, 0, defOpt); why != "not_last" {
			t.Fatalf("footer 0: %q", why)
		}
		if _, why := FindBlock(rows, 7, 6, 1, defOpt); why != "" {
			t.Fatalf("footer 1: %q", why)
		}
	})
	t.Run("rows below the cursor count too", func(t *testing.T) {
		if _, why := FindBlock(rows, 4, 6, 0, defOpt); why != "not_last" {
			t.Fatalf("footer row below cursor: %q", why)
		}
	})
	t.Run("each regex match on a row is one option; label defaults to key", func(t *testing.T) {
		apt := regexp.MustCompile(`(?P<key>[Yn])[/\]]`)
		b, why := FindBlock([]string{"Continue? [Y/n]"}, 0, 6, 0, apt)
		if why != "" || len(b.Options) != 2 || b.Options[0] != (Option{Key: "Y", Label: "Y"}) || b.Options[1] != (Option{Key: "n", Label: "n"}) {
			t.Fatalf("%+v %q", b, why)
		}
	})
	t.Run("a cursor parked on an option row still sees the options below it", func(t *testing.T) {
		// Claude Code parks the cursor on the selected option, not below the menu.
		r := []string{"Proceed?", "❯ 1. Yes", "  2. Always", "  3. No", "", "Esc to cancel"}
		b, why := FindBlock(r, 1, 3, 1, defOpt)
		if why != "" || b.First != 1 || b.Last != 3 || len(b.Options) != 3 || b.Options[2].Label != "No" {
			t.Fatalf("%+v %q", b, why)
		}
	})
	t.Run("the walk up stops at a non-option row", func(t *testing.T) {
		r := []string{"1. Old", "text", "2. A", "3. B"}
		b, _ := FindBlock(r, 3, 0, 0, defOpt)
		if b.First != 2 || b.Top != 2 {
			t.Fatalf("%+v", b)
		}
	})
}
