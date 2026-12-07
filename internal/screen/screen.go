// Package screen models one pane's screen over charmbracelet/x/vt. The
// emulator is fed the pane's output stream (or seeded from a capture) and
// answers what the rules and the gate read: rows, joined text, the cursor and
// the rows that changed since the last read.
//
// A Screen is not safe for concurrent use: the caller holds the pane lock for
// every call.
package screen

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/parser"
	"github.com/charmbracelet/x/vt"
)

// wrapMark tags the last cell of a row that autowrapped into the next one.
// vt keeps no per-row wrap flag, but a cell's hyperlink moves with the cell
// when the screen scrolls and is replaced when the cell is overwritten, so a
// mark on the cell has exactly the lifetime of the wrap.
//
// The URL is random per process: pane output can emit any OSC 8 link, so a
// fixed value would let it forge wrapped rows.
var wrapMark = newWrapMark()

func newWrapMark() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no entropy: a guessable marker is worse than stopping
	}
	return "litty:wrap-" + hex.EncodeToString(b)
}

// x/ansi (v0.11.7, also v0.11.10) ends an OSC or DCS string on byte 0x9C (C1
// ST), but that byte is a UTF-8 continuation byte (✳ is e2 9c b3, Ü is c3 9c),
// so a title like "✳ Topic" ends early and its tail is printed on the screen.
// tmux, whose screen this must match, never reads 0x9C as ST: keep it as data.
// The table is the package-level one every x/ansi parser shares.
// ponytail: patches a dependency global; drop when x/ansi decodes UTF-8 in strings.
func init() {
	parser.Table.AddOne(0x9C, parser.OscStringState, parser.PutAction, parser.OscStringState)
	parser.Table.AddOne(0x9C, parser.DcsStringState, parser.PutAction, parser.DcsStringState)
}

// scrollbackLines bounds the rows kept between two TakeChanged calls.
const scrollbackLines = 10000

// Row is one screen row.
type Row struct {
	Text    string // visible text, trailing spaces trimmed
	Wrapped bool   // the text continues on the next row (autowrap)
}

// Screen is one pane's emulator.
type Screen struct {
	em         *vt.Emulator
	cols, rows int
	quiet      bool     // set while seeding: cursor jumps there are not wraps
	last       []string // per row at the last TakeChanged: text plus wrap flag
}

// New creates a blank screen. Close it when the pane goes away.
func New(cols, rows int) *Screen {
	s := &Screen{em: vt.NewEmulator(cols, rows), cols: cols, rows: rows}
	s.em.SetScrollbackSize(scrollbackLines)
	s.em.SetCallbacks(vt.Callbacks{CursorPosition: s.onCursor})
	// The emulator answers queries (DSR, DA, ...) on a pipe that blocks until
	// someone reads it. Nobody should answer the program: read and drop.
	go func() { _, _ = io.Copy(io.Discard, s.em) }()
	s.last = s.keys()
	return s
}

// Close releases the emulator's reply reader.
func (s *Screen) Close() { _ = s.em.Close() }

// onCursor detects autowrap. A character printed at the pending-wrap position
// moves the cursor from the last column of a row to column 1 (or 2 after a
// wide character) of the row below; at the bottom row the screen scrolls
// instead, but the cursor lands in the same place. Either way the row above
// the cursor is the one that wrapped.
func (s *Screen) onCursor(old, cur uv.Position) {
	if s.quiet || s.cols < 4 || old.X != s.cols-1 || cur.Y != old.Y || cur.X < 1 || cur.X > 2 || old.Y < 1 {
		return
	}
	// A cursor jump (CUP/CHA) from the last column to column 2 or 3 looks the
	// same. The printed character is in column 0 of the new row and the row
	// above is full, so require both; a jump onto a row that already holds text
	// at column 0, under a full row, is still mistaken for a wrap (rare).
	y := old.Y - 1
	c, first := s.em.CellAt(s.cols-1, y), s.em.CellAt(0, cur.Y)
	if c == nil || strings.TrimSpace(c.Content) == "" || first == nil || strings.TrimSpace(first.Content) == "" {
		return
	}
	m := *c
	m.Link.URL = wrapMark
	s.em.SetCell(s.cols-1, y, &m)
}

// Seed replaces the screen with captured rows (as printed by
// `capture-pane -p -e`, so they may carry SGR sequences) and places the
// cursor. Wrap information is not in a capture, so no row is marked wrapped.
func (s *Screen) Seed(rows []string, cx, cy int, alt bool) {
	s.quiet = true
	defer func() { s.quiet = false }()
	// Leave the alternate screen first: a reset does not switch back.
	var b strings.Builder
	b.WriteString("\x1b[?1049l\x1bc")
	s.em.ClearScrollback()
	if alt {
		b.WriteString("\x1b[?1049h")
	}
	if len(rows) > s.rows {
		rows = rows[len(rows)-s.rows:]
	}
	// CRLF between rows, not after the last: that would scroll a full screen.
	b.WriteString(strings.Join(rows, "\r\n"))
	b.WriteString("\x1b[0m")
	b.WriteString(fmt.Sprintf("\x1b[%d;%dH", max(cy, 0)+1, max(cx, 0)+1))
	_, _ = s.em.WriteString(b.String())
	s.last = s.keys()
}

// Feed writes pane output to the emulator.
func (s *Screen) Feed(b []byte) { _, _ = s.em.Write(b) }

// Resize changes the screen size. The caller reseeds afterwards (tmux sends
// no repaint); rows are all reported as changed by the next TakeChanged.
func (s *Screen) Resize(cols, rows int) {
	s.cols, s.rows = cols, rows
	s.em.Resize(cols, rows)
	s.em.ClearScrollback()
	s.last = make([]string, rows)
}

// Alt reports whether the alternate screen is showing.
func (s *Screen) Alt() bool { return s.em.IsAltScreen() }

// rowAt reads screen row y.
func (s *Screen) rowAt(y int) Row {
	var b strings.Builder
	for x := 0; x < s.cols; x++ {
		c := s.em.CellAt(x, y)
		if c == nil || c.Width == 0 {
			continue // continuation of a wide character
		}
		if c.Content == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(c.Content)
		}
	}
	r := Row{Text: strings.TrimRight(b.String(), " ")}
	if last := s.em.CellAt(s.cols-1, y); last != nil && last.Link.URL == wrapMark && strings.TrimSpace(last.Content) != "" {
		r.Wrapped = true
		r.Text = b.String() // a wrapped row is full: its trailing spaces are content
	}
	return r
}

// Rows returns the visible rows.
func (s *Screen) Rows() []Row {
	rows := make([]Row, s.rows)
	for y := range rows {
		rows[y] = s.rowAt(y)
	}
	return rows
}

// Text is the visible rows joined by newlines, wrapped rows not joined, so it
// equals `capture-pane -p` (trailing spaces trimmed).
func (s *Screen) Text() string {
	var b strings.Builder
	for y, r := range s.Rows() {
		if y > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.TrimRight(r.Text, " "))
	}
	return b.String()
}

// JoinedText is Text with wrapped rows joined, and the screen row at which
// each joined line starts.
func (s *Screen) JoinedText() (string, []int) {
	rows := s.Rows()
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	return joinRows(rows, idx, nil)
}

// joinRows joins wrapped chains. rows[i] carries map value idx[i]; when keep
// is not nil, only chains with at least one kept row are emitted.
func joinRows(rows []Row, idx []int, keep []bool) (string, []int) {
	var lines []string
	var m []int
	for i := 0; i < len(rows); {
		j, any := i, keep == nil
		var b strings.Builder
		for {
			b.WriteString(rows[j].Text)
			any = any || keep[j]
			if !rows[j].Wrapped || j+1 >= len(rows) {
				break
			}
			j++
		}
		if any {
			lines = append(lines, strings.TrimRight(b.String(), " "))
			m = append(m, idx[i])
		}
		i = j + 1
	}
	return strings.Join(lines, "\n"), m
}

// Cursor returns the cursor's row and column (0-based).
func (s *Screen) Cursor() (row, col int) {
	p := s.em.CursorPosition()
	return p.Y, p.X
}

// keys is each row's text plus its wrap flag, the unit of change detection.
func (s *Screen) keys() []string {
	rows := s.Rows()
	k := make([]string, len(rows))
	for i, r := range rows {
		k[i] = rowKey(r)
	}
	return k
}

func rowKey(r Row) string {
	if r.Wrapped {
		return r.Text + "\x00w"
	}
	return r.Text
}

// TakeChanged returns the text that changed since the last call, wrapped rows
// joined, one line per changed row chain, plus rows that scrolled off the top
// while still unread. rowMap gives each line's first screen row, or -1 for a
// line that starts in a scrolled-off row: a rule hit on such a line has no
// row to anchor to.
func (s *Screen) TakeChanged() (string, []int) {
	sb := s.em.Scrollback()
	n := 0
	if sb != nil {
		n = sb.Len()
	}
	cur := s.Rows()

	var rows []Row
	var idx []int
	var keep []bool
	// Rows pushed to scrollback: line k was screen row k at the last call
	// while k < height. It is unread unless its final text equals what was read.
	for k := 0; k < n; k++ {
		r := lineRow(sb.Line(k), s.cols)
		read := k < len(s.last) && rowKey(r) == s.last[k]
		rows, idx, keep = append(rows, r), append(idx, -1), append(keep, !read)
	}
	for y, r := range cur {
		old := y + n
		changed := old >= len(s.last) || s.last[old] != rowKey(r)
		rows, idx, keep = append(rows, r), append(idx, y), append(keep, changed)
	}
	text, m := joinRows(rows, idx, keep)

	s.last = s.keys()
	if sb != nil {
		sb.Clear()
	}
	return text, m
}

// lineRow converts a scrollback line to a Row.
func lineRow(line uv.Line, cols int) Row {
	var b strings.Builder
	for _, c := range line {
		if c.Width == 0 {
			continue
		}
		if c.Content == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(c.Content)
		}
	}
	r := Row{Text: strings.TrimRight(b.String(), " ")}
	if len(line) == cols && line[cols-1].Link.URL == wrapMark && strings.TrimSpace(line[cols-1].Content) != "" {
		r.Wrapped, r.Text = true, b.String()
	}
	return r
}
