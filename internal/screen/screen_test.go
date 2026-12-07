package screen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newScreen(t *testing.T, cols, rows int) *Screen {
	t.Helper()
	s := New(cols, rows)
	t.Cleanup(s.Close)
	return s
}

func feed(s *Screen, str string) { s.Feed([]byte(str)) }

func TestTextTrimsTrailingSpacesAndKeepsScreenRows(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "ab   \r\n  c")
	if got := s.Text(); got != "ab\n  c\n" {
		t.Fatalf("got %q", got)
	}
}

func TestWideCharactersTakeOneTextPosition(t *testing.T) {
	s := newScreen(t, 10, 2)
	feed(s, "日本x é")
	if got := s.Text(); got != "日本x é\n" {
		t.Fatalf("got %q", got)
	}
}

func TestWrappedRowsAreJoinedButCrlfRowsAreNot(t *testing.T) {
	s := newScreen(t, 10, 6)
	feed(s, "0123456789ABCDE\r\nx\r\n0123456789\r\ny")
	rows := s.Rows()
	wantW := []bool{true, false, false, false, false, false}
	for i, r := range rows {
		if r.Wrapped != wantW[i] {
			t.Fatalf("row %d wrapped=%v, rows %+v", i, r.Wrapped, rows)
		}
	}
	if got := s.Text(); got != "0123456789\nABCDE\nx\n0123456789\ny\n" {
		t.Fatalf("text %q", got)
	}
	joined, rowMap := s.JoinedText()
	if joined != "0123456789ABCDE\nx\n0123456789\ny\n" || fmt.Sprint(rowMap) != "[0 2 3 4 5]" {
		t.Fatalf("joined %q map %v", joined, rowMap)
	}
}

func TestWrapAtBottomRowScrollsFlagWithTheRow(t *testing.T) {
	s := newScreen(t, 10, 2)
	feed(s, "x\r\n0123456789ABC") // wrap happens on the last row, which scrolls the screen
	rows := s.Rows()
	if got := s.Text(); got != "0123456789\nABC" {
		t.Fatalf("text %q", got)
	}
	if !rows[0].Wrapped || rows[1].Wrapped {
		t.Fatalf("flags %+v", rows)
	}
}

func TestCursorAddressingIsNotAWrap(t *testing.T) {
	s := newScreen(t, 10, 4)
	// a full row, then a jump to the right edge and back to column 2 of the next row
	feed(s, "0123456789\x1b[2;10Hz\x1b[2;2Hq")
	for i, r := range s.Rows() {
		if r.Wrapped {
			t.Fatalf("row %d wrapped: %+v", i, s.Rows())
		}
	}
}

// A UTF-8 character whose encoding holds byte 0x9C (C1 ST) inside an OSC or DCS
// string must not end it: tmux reads UTF-8 there, so the title text must not
// reach the screen. Claude Code sets titles like "✳ Topic" (e2 9c b3).
func TestUTF8ByteLikeC1STInsideStringIsNotATerminator(t *testing.T) {
	s := newScreen(t, 20, 2)
	feed(s, "\x1b]0;✳ Topic\x07\x1bP$q✳ dcs\x1b\\ok")
	if got := s.Text(); got != "ok\n" {
		t.Fatalf("got %q", got)
	}
}

func TestCursor(t *testing.T) {
	s := newScreen(t, 20, 5)
	feed(s, "\x1b[3;5Hx")
	if r, c := s.Cursor(); r != 2 || c != 5 {
		t.Fatalf("cursor %d,%d", r, c)
	}
	if got := strings.Split(s.Text(), "\n")[2]; got != "    x" {
		t.Fatalf("row 2 %q", got)
	}
}

func TestAlternateScreen(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "main\x1b[?1049hALT")
	if s.Text() != "ALT\n\n" || !s.Alt() {
		t.Fatalf("alt: %q alt=%v", s.Text(), s.Alt())
	}
	feed(s, "\x1b[?1049l")
	if s.Text() != "main\n\n" || s.Alt() {
		t.Fatalf("main: %q alt=%v", s.Text(), s.Alt())
	}
}

func TestResize(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "abc")
	s.Resize(20, 5)
	if got := s.Text(); got != "abc\n\n\n\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRepliesAreDroppedNotBlocking(t *testing.T) {
	s := newScreen(t, 10, 3)
	done := make(chan struct{})
	go func() { feed(s, strings.Repeat("\x1b[6n\x1b[c\x1b[?u", 2000)+"ok"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Feed blocked on a terminal reply")
	}
	if got := s.Text(); got != "ok\n\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSeedThenFeed(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "junk\r\nmore") // seed must clear first
	s.Seed([]string{"hello", "\x1b[31mworld\x1b[0m", ""}, 5, 1, false)
	if got := s.Text(); got != "hello\nworld\n" {
		t.Fatalf("seeded %q", got)
	}
	if r, c := s.Cursor(); r != 1 || c != 5 {
		t.Fatalf("cursor %d,%d", r, c)
	}
	feed(s, "!")
	if got := s.Text(); got != "hello\nworld!\n" {
		t.Fatalf("after feed %q", got)
	}
}

func TestSeedFullWidthRowsDoNotScrollOrWrap(t *testing.T) {
	s := newScreen(t, 5, 3)
	s.Seed([]string{"abcde", "fghij", "klmno"}, 4, 2, false)
	if got := s.Text(); got != "abcde\nfghij\nklmno" {
		t.Fatalf("got %q", got)
	}
	for i, r := range s.Rows() {
		if r.Wrapped {
			t.Fatalf("row %d wrapped", i)
		}
	}
}

func TestSeedAlternateScreen(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "main")
	s.Seed([]string{"x", "", ""}, 0, 0, true)
	if !s.Alt() || s.Text() != "x\n\n" {
		t.Fatalf("alt=%v text %q", s.Alt(), s.Text())
	}
	feed(s, "\x1b[?1049l")
	if s.Alt() || s.Text() != "\n\n" {
		t.Fatalf("after leaving alt: alt=%v text %q", s.Alt(), s.Text())
	}
}

func TestTakeChangedReportsScrolledOffUnreadRows(t *testing.T) {
	s := newScreen(t, 10, 3)
	feed(s, "a\r\nb\r\nc\r\nd")
	text, m := s.TakeChanged()
	if text != "a\nb\nc\nd" || fmt.Sprint(m) != "[-1 0 1 2]" {
		t.Fatalf("first take %q %v", text, m)
	}
	if text, m = s.TakeChanged(); text != "" || len(m) != 0 {
		t.Fatalf("nothing changed, got %q %v", text, m)
	}
	// "b" scrolls off but it was already read: only the new row is reported.
	feed(s, "\r\ne")
	if text, m = s.TakeChanged(); text != "e" || fmt.Sprint(m) != "[2]" {
		t.Fatalf("second take %q %v", text, m)
	}
}

func TestTakeChangedReportsRowChangedThenScrolledBeforeRead(t *testing.T) {
	s := newScreen(t, 10, 2)
	feed(s, "a\r\nb")
	s.TakeChanged()
	feed(s, "\x1b[1;1HA") // row 0 changes to "A" (unread) ...
	feed(s, "\x1b[2;1H\r\nc")
	// ... and scrolls off before the next take.
	text, m := s.TakeChanged()
	if text != "A\nb\nc" && text != "A\nc" {
		t.Fatalf("got %q %v", text, m)
	}
	if m[0] != -1 {
		t.Fatalf("scrolled row must map to -1: %v", m)
	}
}

func TestTakeChangedJoinsWrappedRows(t *testing.T) {
	s := newScreen(t, 10, 4)
	feed(s, "0123456789ABC\r\nx")
	text, m := s.TakeChanged()
	if text != "0123456789ABC\nx" || fmt.Sprint(m) != "[0 2]" {
		t.Fatalf("got %q %v", text, m)
	}
	feed(s, "\x1b[3;1Hy")
	if text, m = s.TakeChanged(); text != "y" || fmt.Sprint(m) != "[2]" {
		t.Fatalf("got %q %v", text, m)
	}
	// changing one row of a wrapped pair reports the whole logical line
	feed(s, "\x1b[2;1HZ")
	if text, m = s.TakeChanged(); text != "0123456789ZBC" || fmt.Sprint(m) != "[0]" {
		t.Fatalf("got %q %v", text, m)
	}
}

func TestSeedMidStreamGivesSameFinalText(t *testing.T) {
	stream := syntheticStream()
	for _, split := range []int{len(stream) / 3, len(stream) / 2, 2 * len(stream) / 3} {
		// split right after a newline so no escape sequence is cut
		i := strings.Index(stream[split:], "\n")
		if i < 0 {
			continue
		}
		split += i + 1
		full := newScreen(t, 40, 8)
		feed(full, stream)

		half := newScreen(t, 40, 8)
		feed(half, stream[:split])
		seeded := newScreen(t, 40, 8)
		var rows []string
		for _, r := range half.Rows() {
			rows = append(rows, r.Text)
		}
		cr, cc := half.Cursor()
		seeded.Seed(rows, cc, cr, half.Alt())
		feed(seeded, stream[split:])
		if seeded.Text() != full.Text() {
			t.Errorf("split %d:\nseeded:\n%s\nfull:\n%s", split, seeded.Text(), full.Text())
		}
	}
}

// syntheticStream draws a box, scrolls some output, then updates a status row in
// place with cursor addressing.
func syntheticStream() string {
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	for i := 0; i < 14; i++ {
		fmt.Fprintf(&b, "line %02d of the long answer\r\n", i)
	}
	b.WriteString("\x1b[8;1H\x1b[7m status: working \x1b[0m\x1b[1;1H")
	b.WriteString("\x1b[8;9Hdone\r\n")
	return b.String()
}

// ---- recorded agent streams (fixtures/streams/*.bin) ------------------------

// trimmed normalises text for comparison with capture-pane: trailing spaces
// per row and trailing blank lines do not count.
func trimmed(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

type streamCase struct {
	name       string
	data       []byte
	cols, rows int
	want       string
}

func loadStreams(t *testing.T) []streamCase {
	t.Helper()
	bins, _ := filepath.Glob(filepath.Join("..", "..", "fixtures", "streams", "*.bin"))
	if len(bins) == 0 {
		t.Skip("no recorded streams in fixtures/streams yet (the user records them)")
	}
	var cases []streamCase
	for _, bin := range bins {
		base := strings.TrimSuffix(bin, ".bin")
		data, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := os.ReadFile(base + ".json")
		if err != nil {
			t.Fatalf("%s: missing sidecar: %v", bin, err)
		}
		var sz struct{ Cols, Rows int }
		if err := json.Unmarshal(meta, &sz); err != nil || sz.Cols == 0 || sz.Rows == 0 {
			t.Fatalf("%s: bad sidecar %s: %v", bin, meta, err)
		}
		want, err := os.ReadFile(base + ".txt")
		if err != nil {
			t.Fatalf("%s: missing expected text: %v", bin, err)
		}
		cases = append(cases, streamCase{filepath.Base(base), data, sz.Cols, sz.Rows, string(want)})
	}
	return cases
}

func TestRecordedStreamsReproduceCapturePane(t *testing.T) {
	for _, c := range loadStreams(t) {
		t.Run(c.name, func(t *testing.T) {
			s := newScreen(t, c.cols, c.rows)
			s.Feed(c.data)
			if got, want := trimmed(s.Text()), trimmed(c.want); got != want {
				t.Fatalf("emulator text differs from capture-pane\n--- got\n%s\n--- want\n%s", got, want)
			}
		})
	}
}

func TestRecordedStreamsSeedMidStream(t *testing.T) {
	for _, c := range loadStreams(t) {
		t.Run(c.name, func(t *testing.T) {
			// Split right before a CSI introducer so no sequence or UTF-8
			// character is cut. Many agents move with CR and CUD, never LF, so
			// a newline is not always there to split after.
			split := len(c.data) / 2
			i := strings.Index(string(c.data[split:]), "\x1b[")
			if i < 0 {
				t.Fatalf("no CSI after byte %d", split)
			}
			split += i
			half := newScreen(t, c.cols, c.rows)
			half.Feed(c.data[:split])
			var rows []string
			for _, r := range half.Rows() {
				rows = append(rows, r.Text)
			}
			cr, cc := half.Cursor()
			seeded := newScreen(t, c.cols, c.rows)
			seeded.Seed(rows, cc, cr, half.Alt())
			seeded.Feed(c.data[split:])
			if got, want := trimmed(seeded.Text()), trimmed(c.want); got != want {
				t.Fatalf("seeded run differs\n--- got\n%s\n--- want\n%s", got, want)
			}
		})
	}
}

// ---- live check against tmux's own screen (private server) ------------------

func TestIntegrationEmulatorMatchesCapturePane(t *testing.T) {
	if os.Getenv("LITTY_TMUX_IT") == "" {
		t.Skip("set LITTY_TMUX_IT=1 to run against a private tmux server")
	}
	tm := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-L", "litty-it-screen"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	_ = exec.Command("tmux", "-L", "litty-it-screen", "kill-server").Run()
	t.Cleanup(func() { _ = exec.Command("tmux", "-L", "litty-it-screen", "kill-server").Run() })
	const cols, rows = 60, 15
	tm("new-session", "-d", "-s", "s", "-x", "60", "-y", "15", "sh")
	rec := filepath.Join(t.TempDir(), "stream.bin")
	tm("pipe-pane", "-o", "-t", "s", "cat > "+rec)
	script := `clear; for i in $(seq 1 25); do echo "line $i $(printf 'x%.0s' $(seq 1 $((i*4))))"; done; ` +
		`printf '\033[31mred\033[0m \303\251 \346\227\245\346\234\254\n'; printf '\033[2;1H\033[Kreplaced\033[14;3Hpinned'; sleep 1; echo done-marker`
	tm("send-keys", "-t", "s", script, "Enter")
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(tm("capture-pane", "-p", "-t", "s"), "done-marker") {
		if time.Now().After(deadline) {
			t.Fatal("script did not finish")
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	want := tm("capture-pane", "-p", "-t", "s")
	data, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	s := newScreen(t, cols, rows)
	s.Feed(data)
	if got := trimmed(s.Text()); got != trimmed(want) {
		t.Fatalf("emulator differs from tmux\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// Pane output must not be able to forge the wrap marker: it would make two
// separate rows read as one line.
func TestOutputCannotForgeTheWrapMarker(t *testing.T) {
	s := newScreen(t, 10, 4)
	feed(s, "\x1b]8;;litty:wrap\x1b\\0123456789\x1b]8;;\x1b\\\r\nsecond")
	for i, r := range s.Rows() {
		if r.Wrapped {
			t.Fatalf("row %d forged as wrapped: %+v", i, s.Rows())
		}
	}
	if got := s.Text(); got != "0123456789\nsecond\n\n" {
		t.Fatalf("text %q", got)
	}
}
