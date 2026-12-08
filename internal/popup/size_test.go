package popup

import (
	"strings"
	"testing"
	"time"
)

// The body prints: blank line, the text indented 2, blank line, "  (hint)",
// and a final newline. Inner width = 2 + widest line + 2 (hint: 2 + len + 2);
// inner height = text lines + 4; the border adds 2 to each.

func TestSizeShortSentenceIsSmall(t *testing.T) {
	// hint "Esc or q closes and goes to the pane" is 36 cells: need 2+38, inner 42, outer 44.
	if w, h := Size("hello world", false, 200, 50); w != 44 || h != 7 {
		t.Errorf("warn: %dx%d, want 44x7", w, h)
	}
	// "(any key closes)" is short: 22 wide, below the 30x5 minimum.
	if w, h := Size("hello world", true, 200, 50); w != 30 || h != 7 {
		t.Errorf("plain: %dx%d, want 30x7", w, h)
	}
}

func TestSizeNewlinesAddLines(t *testing.T) {
	if _, h := Size("a\nb\nc", true, 200, 50); h != 9 {
		t.Errorf("h=%d, want 9", h)
	}
}

func TestSizeLongTextWrapsAtEightyPercent(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("abcd ", 60)) // 299 cells
	// 80% of 100 = 80 outer; inner 78; text width 74 = 15 words; 4 lines.
	if w, h := Size(text, true, 100, 40); w != 80 || h != 10 {
		t.Errorf("%dx%d, want 80x10", w, h)
	}
}

func TestSizeCountsDisplayWidthNotBytes(t *testing.T) {
	// 20 CJK characters: 40 cells, 60 bytes. need 42, inner 44, outer 46.
	if w, _ := Size(strings.Repeat("你", 20), true, 200, 50); w != 46 {
		t.Errorf("cjk w=%d, want 46", w)
	}
	// "⚑ " + 30 x: 32 cells, 34 bytes. need 34, inner 36, outer 38.
	if w, _ := Size("⚑ "+strings.Repeat("x", 30), true, 200, 50); w != 38 {
		t.Errorf("flag w=%d, want 38", w)
	}
}

func TestSizeClampedToTinyClient(t *testing.T) {
	if w, h := Size("hello world", false, 20, 4); w != 20 || h != 4 {
		t.Errorf("%dx%d, want 20x4", w, h)
	}
	// A tall text on a short client keeps the client's height.
	if _, h := Size(strings.Repeat("x\n", 30), true, 200, 12); h != 12 {
		t.Errorf("h=%d, want 12", h)
	}
}

func TestSizeUnknownClientIsFullScreen(t *testing.T) {
	if w, h := Size("hello", true, 0, 0); w != 0 || h != 0 {
		t.Errorf("%dx%d, want 0x0", w, h)
	}
}

func TestWarnBodyWrapsToItsWidth(t *testing.T) {
	// Inner width 14 minus the 2-cell indent and 2-cell right pad leaves 10.
	w := startWarnWidth(t, true, Request{Kind: "popup", Client: "c", Payload: Payload{Text: "aaaa bbbb cccc dddd"}}, 14)
	time.Sleep(200 * time.Millisecond)
	_, _ = w.in.Write([]byte("z"))
	if !w.closed(2 * time.Second) {
		t.Fatal("did not close")
	}
	if got := w.out.String(); !strings.Contains(got, "  aaaa bbbb\r\n  cccc dddd\r\n") {
		t.Errorf("output %q", got)
	}
}
