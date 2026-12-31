package terminal_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/terminal"
)

func testPalette() terminal.Palette {
	var p terminal.Palette
	p.Foreground = 0xeeeeee
	p.Background = 0x111111
	p.Indexed = [16]uint32{
		0x000000, 0xff0000, 0x00ff00, 0xffff00, 0x0000ff, 0xff00ff, 0x00ffff, 0xcccccc,
		0x555555, 0xff5555, 0x55ff55, 0xffff55, 0x5555ff, 0xff55ff, 0x55ffff, 0xffffff,
	}
	return p
}

func newKernel(t *testing.T, cols, rows int, opts ...func(*terminal.KernelOptions)) *terminal.Kernel {
	t.Helper()
	o := terminal.KernelOptions{Cols: cols, Rows: rows, Palette: testPalette(), Scrollback: 5000}
	for _, opt := range opts {
		opt(&o)
	}
	k := terminal.NewKernel(o)
	t.Cleanup(func() { _ = k.Close() })
	return k
}

func feed(t *testing.T, k *terminal.Kernel, s string) {
	t.Helper()
	if _, err := k.Feed([]byte(s)); err != nil {
		t.Fatalf("Feed(%q): %v", s, err)
	}
}

func TestSGRColorsAttributesAndReverse(t *testing.T) {
	k := newKernel(t, 20, 3)
	// Bold+italic+underline+reverse red on default background, followed by reset.
	feed(t, k, "\x1b[1;3;4;7;31mX\x1b[0m\x1b[38;5;196mI\x1b[48;5;21mB\x1b[38;2;1;2;3;48;2;4;5;6mT\x1b[0m")
	s := k.Snapshot()
	if s.Cols != 20 || s.Rows != 3 {
		t.Fatalf("size = %dx%d", s.Cols, s.Rows)
	}
	cell := s.Cells[0][0]
	if !cell.Bold || !cell.Italic || !cell.Underline || !cell.Reverse {
		t.Fatalf("SGR attributes lost: %+v", cell)
	}
	if cell.Text != "X" {
		t.Fatalf("cell text = %q", cell.Text)
	}
	// Reverse swaps the resolved foreground and background.
	if cell.FG != testPalette().Background || cell.BG != testPalette().Indexed[1] {
		t.Fatalf("reverse colors = fg %06x bg %06x, want fg %06x bg %06x", cell.FG, cell.BG, testPalette().Background, testPalette().Indexed[1])
	}

	// 256-color index 196 in the standard xterm cube is pure red.
	i := s.Cells[0][1]
	if i.Text != "I" || i.FG != 0xff0000 {
		t.Fatalf("indexed fg cell = %+v, want fg ff0000", i)
	}
	b := s.Cells[0][2]
	if b.Text != "B" || b.BG != 0x0000ff {
		t.Fatalf("indexed bg cell = %+v, want bg 0000ff", b)
	}
	tr := s.Cells[0][3]
	if tr.Text != "T" || tr.FG != 0x010203 || tr.BG != 0x040506 {
		t.Fatalf("truecolor cell = %+v, want fg 010203 bg 040506", tr)
	}
	// SGR 7 and 27 toggle reverse; default colors resolve from the palette.
	feed(t, k, "\x1b[7;31mR\x1b[27mN")
	s = k.Snapshot()
	r, n := s.Cells[0][4], s.Cells[0][5]
	if !r.Reverse || r.FG != testPalette().Background || r.BG != testPalette().Indexed[1] {
		t.Fatalf("reverse cell = %+v", r)
	}
	if n.Reverse || n.FG != testPalette().Indexed[1] || n.BG != testPalette().Background {
		t.Fatalf("non-reverse cell after SGR 27 = %+v", n)
	}
}

func TestCursorMovementVisibilityAndStyle(t *testing.T) {
	k := newKernel(t, 10, 5)
	feed(t, k, "abc")
	s := k.Snapshot()
	if s.Cursor.X != 3 || s.Cursor.Y != 0 || s.Cursor.Hidden {
		t.Fatalf("after printing abc cursor = %+v", s.Cursor)
	}
	feed(t, k, "\x1b[2;5H")
	s = k.Snapshot()
	if s.Cursor.X != 4 || s.Cursor.Y != 1 {
		t.Fatalf("CUP 2;5 cursor = (%d,%d), want (4,1)", s.Cursor.X, s.Cursor.Y)
	}
	feed(t, k, "\x1b[?25l")
	if s := k.Snapshot(); !s.Cursor.Hidden {
		t.Fatal("CSI ?25l did not hide the cursor")
	}
	feed(t, k, "\x1b[?25h\x1b[4 q")
	s = k.Snapshot()
	if s.Cursor.Hidden {
		t.Fatal("CSI ?25h did not show the cursor")
	}
	if s.Cursor.Style != terminal.CursorUnderline {
		t.Fatalf("DECSCUSR 4 cursor style = %v, want underline", s.Cursor.Style)
	}
	// Save/restore cursor (DECSC / DECRC).
	feed(t, k, "\x1b"+"7\x1b[5;9H\x1b"+"8")
	s = k.Snapshot()
	if s.Cursor.X != 4 || s.Cursor.Y != 1 {
		t.Fatalf("DECRC cursor = (%d,%d), want (4,1)", s.Cursor.X, s.Cursor.Y)
	}
}

func TestScrollRegionInsertAndDeleteLines(t *testing.T) {
	k := newKernel(t, 10, 6)
	feed(t, k, "L1\r\nL2\r\nL3\r\nL4\r\nL5\r\nL6")
	// Scroll region rows 2..5 (1-based), leaving row 1 and row 6 outside.
	// Put the cursor at the top of the region and insert one line.
	feed(t, k, "\x1b[2;5r\x1b[2;1H")
	feed(t, k, "\x1b[L")
	got := lines(k.Snapshot(), 6)
	want := []string{"L1", "", "L2", "L3", "L4", "L6"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("after IL inside region = %q, want %q", got, want)
	}
	// The cursor must stay on the same row at the left margin, so the DL
	// below acts at the top of the region without an explicit reposition.
	if s := k.Snapshot(); s.Cursor.X != 0 || s.Cursor.Y != 1 {
		t.Fatalf("after IL cursor = (%d,%d), want (0,1)", s.Cursor.X, s.Cursor.Y)
	}
	feed(t, k, "\x1b[M")
	got = lines(k.Snapshot(), 6)
	want = []string{"L1", "L2", "L3", "L4", "", "L6"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("after DL inside region = %q, want %q", got, want)
	}
	if s := k.Snapshot(); s.Cursor.X != 0 || s.Cursor.Y != 1 {
		t.Fatalf("after DL cursor = (%d,%d), want (0,1)", s.Cursor.X, s.Cursor.Y)
	}
	// A line feed at the bottom margin scrolls only the region.
	feed(t, k, "\x1b[5;1H\r\n")
	got = lines(k.Snapshot(), 6)
	want = []string{"L1", "L3", "L4", "", "", "L6"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("after scrolling region = %q, want %q", got, want)
	}
	// Reset the region and verify scrollback still receives scrolled lines
	// from the whole screen.
	feed(t, k, "\x1b[r\x1b[6;1H\r\n")
	s := k.Snapshot()
	if s.ScrollbackLen == 0 {
		t.Fatal("full-screen scroll did not reach scrollback")
	}
}

// TestILDLInOffsetScrollRegionCursorPosition is the regression for the cvt
// v1.1.0 defect where CSI L/M inside a scroll region whose top margin is not
// row 1 shifted the cursor down by the top margin. Like xterm, IL and DL keep
// the cursor row, move it to the left margin, and leave lines outside the
// scroll region untouched. This test drives the public Kernel.Feed/Snapshot
// seam; the vendored cvt patch is described in docs/m0/cvt-il-dl-fix.md.
func TestILDLInOffsetScrollRegionCursorPosition(t *testing.T) {
	const base = "L1\r\nL2\r\nL3\r\nL4\r\nL5\r\nL6"
	allLines := []string{"L1", "L2", "L3", "L4", "L5", "L6"}
	cases := []struct {
		name  string
		seq   string
		setup string
		lines []string
		wantX int
		wantY int
	}{
		{
			name:  "IL keeps row and moves to left margin",
			setup: "\x1b[2;5r\x1b[2;5H", // region rows 2..5, cursor (4,1)
			seq:   "\x1b[L",
			lines: []string{"L1", "", "L2", "L3", "L4", "L6"},
			wantX: 0, wantY: 1,
		},
		{
			name:  "DL keeps row and moves to left margin",
			setup: "\x1b[2;5r\x1b[3;5H", // region rows 2..5, cursor (4,2)
			seq:   "\x1b[M",
			lines: []string{"L1", "L2", "L4", "L5", "", "L6"},
			wantX: 0, wantY: 2,
		},
		{
			name:  "IL with top margin 4",
			setup: "\x1b[4;6r\x1b[4;3H", // region rows 4..6, cursor (2,3)
			seq:   "\x1b[L",
			lines: []string{"L1", "L2", "L3", "", "L4", "L5"},
			wantX: 0, wantY: 3,
		},
		{
			name:  "DL with top margin 2",
			setup: "\x1b[2;5r\x1b[2;4H", // region rows 2..5, cursor (3,1)
			seq:   "\x1b[M",
			lines: []string{"L1", "L3", "L4", "L5", "", "L6"},
			wantX: 0, wantY: 1,
		},
		{
			name:  "IL count 2",
			setup: "\x1b[2;5r\x1b[3;4H", // region rows 2..5, cursor (3,2)
			seq:   "\x1b[2L",
			lines: []string{"L1", "L2", "", "", "L3", "L6"},
			wantX: 0, wantY: 2,
		},
		{
			name:  "DL count 2",
			setup: "\x1b[2;5r\x1b[2;4H", // region rows 2..5, cursor (3,1)
			seq:   "\x1b[2M",
			lines: []string{"L1", "L4", "L5", "", "", "L6"},
			wantX: 0, wantY: 1,
		},
		{
			name:  "IL outside region is a no-op",
			setup: "\x1b[2;4r\x1b[5;4H", // region rows 2..4, cursor below it
			seq:   "\x1b[L",
			lines: allLines,
			wantX: 3, wantY: 4,
		},
		{
			name:  "DL outside region is a no-op",
			setup: "\x1b[2;4r\x1b[1;4H", // region rows 2..4, cursor above it
			seq:   "\x1b[M",
			lines: allLines,
			wantX: 3, wantY: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k := newKernel(t, 10, 6)
			feed(t, k, base)
			feed(t, k, tc.setup)
			feed(t, k, tc.seq)
			gotLines := lines(k.Snapshot(), 6)
			if strings.Join(gotLines, "|") != strings.Join(tc.lines, "|") {
				t.Fatalf("lines after %q = %q, want %q", tc.seq, gotLines, tc.lines)
			}
			s := k.Snapshot()
			if s.Cursor.X != tc.wantX || s.Cursor.Y != tc.wantY {
				t.Fatalf("cursor after %q = (%d,%d), want (%d,%d)", tc.seq, s.Cursor.X, s.Cursor.Y, tc.wantX, tc.wantY)
			}
		})
	}

	t.Run("IL moves to left margin with left/right margins", func(t *testing.T) {
		k := newKernel(t, 10, 6)
		feed(t, k, base)
		feed(t, k, "\x1b[?69h\x1b[2;4s\x1b[2;6r\x1b[3;3H") // cols 2..4, rows 2..6, cursor (2,2)
		feed(t, k, "\x1b[L")
		s := k.Snapshot()
		if s.Cursor.X != 1 || s.Cursor.Y != 2 {
			t.Fatalf("cursor after IL with margins = (%d,%d), want (1,2)", s.Cursor.X, s.Cursor.Y)
		}
	})
}

// TestILDLInScrollRegionClearsPendingWrap checks that an IL/DL at the right
// margin clears the deferred wrap, like xterm: the next printable character
// lands at the new cursor position instead of wrapping first.
func TestILDLInScrollRegionClearsPendingWrap(t *testing.T) {
	for _, tc := range []struct {
		name      string
		seq       string
		wantLine0 string
		wantLine1 string
	}{
		{name: "IL", seq: "\x1b[L", wantLine0: "X", wantLine1: "ABCDEF"},
		{name: "DL", seq: "\x1b[M", wantLine0: "X", wantLine1: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := newKernel(t, 6, 4)
			feed(t, k, "\x1b[1;4r\x1b[1;1HABCDEF") // region first, then pending wrap at right margin
			feed(t, k, tc.seq)
			feed(t, k, "X")
			s := k.Snapshot()
			if got := line(s, 0); got != tc.wantLine0 {
				t.Fatalf("line 1 after %s and X = %q, want %q (next char must not wrap)", tc.seq, got, tc.wantLine0)
			}
			if got := line(s, 1); got != tc.wantLine1 {
				t.Fatalf("line 2 after %s and X = %q, want %q", tc.seq, got, tc.wantLine1)
			}
			if s.Cursor.X != 1 || s.Cursor.Y != 0 {
				t.Fatalf("cursor after %s and X = (%d,%d), want (1,0)", tc.seq, s.Cursor.X, s.Cursor.Y)
			}
		})
	}
}

func TestWideCharactersChineseEmojiAndCombiningMarks(t *testing.T) {
	// 5 columns: wide characters occupy two cells with a zero-width placeholder.
	k := newKernel(t, 5, 4)
	feed(t, k, "中A😀e\u0301")
	s := k.Snapshot()
	row := s.Cells[0]
	if row[0].Text != "中" || row[0].Width != 2 {
		t.Fatalf("Chinese cell = %+v, want width 2", row[0])
	}
	if row[1].Width != 0 || row[1].Text != "" {
		t.Fatalf("placeholder after 中 = %+v, want width 0 empty", row[1])
	}
	if row[2].Text != "A" || row[2].Width != 1 {
		t.Fatalf("ASCII after 中 = %+v", row[2])
	}
	if row[3].Text != "😀" || row[3].Width != 2 {
		t.Fatalf("emoji cell = %+v, want width 2", row[3])
	}
	if row[4].Width != 0 {
		t.Fatalf("emoji placeholder = %+v", row[4])
	}
	// "e" plus combining acute is one grapheme in one cell.
	k2 := newKernel(t, 5, 2)
	feed(t, k2, "e\u0301!")
	s2 := k2.Snapshot()
	if s2.Cells[0][0].Text != "e\u0301" || s2.Cells[0][0].Width != 1 {
		t.Fatalf("combining grapheme = %+v", s2.Cells[0][0])
	}
	if s2.Cells[0][1].Text != "!" {
		t.Fatalf("cell after combining mark = %+v", s2.Cells[0][1])
	}
	if got := line(k2.Snapshot(), 0); got != "e\u0301!" {
		t.Fatalf("line = %q, want grapheme + !", got)
	}

	// A wide character that does not fit at the right edge wraps to the next row.
	k3 := newKernel(t, 4, 3)
	feed(t, k3, "ABC中")
	s3 := k3.Snapshot()
	if line(s3, 0) != "ABC" {
		t.Fatalf("row 0 = %q, want ABC", line(s3, 0))
	}
	if s3.Cells[1][0].Text != "中" || s3.Cells[1][0].Width != 2 {
		t.Fatalf("wrapped wide char = %+v, want on row 1 col 0", s3.Cells[1][0])
	}
}

func lines(s terminal.Snapshot, n int) []string {
	out := make([]string, n)
	for i := 0; i < n && i < len(s.Cells); i++ {
		var b strings.Builder
		for _, c := range s.Cells[i] {
			if c.Width == 0 {
				continue
			}
			if c.Text == "" {
				b.WriteByte(' ')
			} else {
				b.WriteString(c.Text)
			}
		}
		out[i] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func line(s terminal.Snapshot, y int) string {
	if y < 0 || y >= len(s.Cells) {
		return ""
	}
	var b strings.Builder
	for _, c := range s.Cells[y] {
		if c.Width == 0 {
			continue
		}
		if c.Text == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(c.Text)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func TestAltScreenRestoreTitleAndScrollbackIsolation(t *testing.T) {
	k := newKernel(t, 10, 3)
	feed(t, k, "MAIN")
	feed(t, k, "\x1b]2;KART terminal title\x07")
	s := k.Snapshot()
	if s.Title != "KART terminal title" {
		t.Fatalf("title = %q", s.Title)
	}
	if s.AltScreen {
		t.Fatal("alt-screen set before CSI ?1049h")
	}
	feed(t, k, "\x1b[?1049h")
	if s := k.Snapshot(); !s.AltScreen {
		t.Fatal("CSI ?1049h did not enter alt-screen")
	}
	feed(t, k, "ALT-SCREEN")
	if !strings.Contains(line(k.Snapshot(), 0), "ALT-SCREEN") {
		t.Fatalf("alt screen content = %q", line(k.Snapshot(), 0))
	}
	// Scrolling the alternate screen does not touch the main scrollback.
	if n := k.ScrollBy(5); n != 0 {
		t.Fatalf("ScrollBy on alt-screen = %d, want 0", n)
	}
	feed(t, k, "\x1b[2;1H\x1b]2;vim title\x07")
	feed(t, k, "\x1b[?1049l")
	s = k.Snapshot()
	if s.AltScreen {
		t.Fatal("CSI ?1049l did not leave alt-screen")
	}
	if got := line(s, 0); got != "MAIN" {
		t.Fatalf("main screen after leaving alt-screen = %q, want MAIN", got)
	}
	if s.Title != "vim title" {
		t.Fatalf("title after leaving alt-screen = %q", s.Title)
	}
}

func TestScrollbackLimit5000FollowAndSelection(t *testing.T) {
	k := newKernel(t, 8, 3, func(o *terminal.KernelOptions) { o.Scrollback = 5000 })
	var b strings.Builder
	for i := 0; i < 5015; i++ {
		fmt.Fprintf(&b, "L%04d\r\n", i)
	}
	feed(t, k, b.String())
	s := k.Snapshot()
	if s.ScrollbackLen != 5000 {
		t.Fatalf("scrollback len = %d, want 5000", s.ScrollbackLen)
	}
	if got := line(s, 0); got != "L5013" {
		t.Fatalf("live top line = %q, want L5013", got)
	}
	// Scroll to the top: the kept window starts at L0013.
	off := k.ScrollBy(100000)
	if off != 5000 {
		t.Fatalf("scroll to top offset = %d, want 5000", off)
	}
	s = k.Snapshot()
	if got := line(s, 0); got != "L0013" {
		t.Fatalf("topmost kept line = %q, want L0013", got)
	}
	// New output while scrolled back keeps the viewed text in place and grows
	// the offset until the scrollback cap is reached.
	feed(t, k, "NEW\r\n")
	s = k.Snapshot()
	if s.ScrollOffset != 5000 {
		t.Fatalf("offset after follow = %d, want 5000", s.ScrollOffset)
	}
	// Selecting across the live screen and scrollback works with negative Y.
	k2 := newKernel(t, 10, 3, func(o *terminal.KernelOptions) { o.Scrollback = 100 })
	var b2 strings.Builder
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b2, "R%02d\r\n", i)
	}
	feed(t, k2, b2.String())
	k2.ScrollBy(5)
	s2 := k2.Snapshot()
	if s2.ScrollOffset != 5 {
		t.Fatalf("offset = %d, want 5", s2.ScrollOffset)
	}
	// top visible line is some Rxx; remember it and confirm new output keeps it.
	topBefore := line(s2, 0)
	feed(t, k2, "MORE\r\n")
	s3 := k2.Snapshot()
	if s3.ScrollOffset != 6 {
		t.Fatalf("offset after new output = %d, want 6", s3.ScrollOffset)
	}
	if got := line(s3, 0); got != topBefore {
		t.Fatalf("top line moved from %q to %q while following scrollback", topBefore, got)
	}
	k2.ScrollToBottom()
	if s4 := k2.Snapshot(); s4.ScrollOffset != 0 {
		t.Fatalf("ScrollToBottom offset = %d, want 0", s4.ScrollOffset)
	}
}

func TestSelectionTextWideWrappedAndHighlight(t *testing.T) {
	k := newKernel(t, 10, 3)
	feed(t, k, "你A好\r\n🙂BC")
	// Select from the first cell through the placeholder of 好 (x=3..4).
	k.SetSelection(terminal.Point{X: 0, Y: 0}, terminal.Point{X: 3, Y: 0})
	if got := k.SelectionText(); got != "你A好" {
		t.Fatalf("selection through wide char = %q, want 你A好", got)
	}
	s := k.Snapshot()
	if !s.Cells[0][0].Selected || !s.Cells[0][1].Selected {
		t.Fatalf("wide char selection highlight incomplete: %+v %+v", s.Cells[0][0], s.Cells[0][1])
	}
	if !s.Cells[0][3].Selected || !s.Cells[0][4].Selected {
		t.Fatalf("wide char 好 highlight incomplete: %+v %+v", s.Cells[0][3], s.Cells[0][4])
	}
	if s.Cells[0][2].Text != "A" || !s.Cells[0][2].Selected {
		t.Fatalf("cell A selection = %+v", s.Cells[0][2])
	}
	// Selecting a wide character by only its placeholder still includes it.
	k.SetSelection(terminal.Point{X: 1, Y: 0}, terminal.Point{X: 1, Y: 0})
	if got := k.SelectionText(); got != "你" {
		t.Fatalf("selection on placeholder = %q, want 你", got)
	}
	// Selecting across rows includes a newline between hard-wrapped rows.
	k.SetSelection(terminal.Point{X: 0, Y: 0}, terminal.Point{X: 1, Y: 1})
	if got := k.SelectionText(); got != "你A好\n🙂" {
		t.Fatalf("multi-row selection = %q", got)
	}

	// Soft-wrapped rows are joined without a newline.
	k3 := newKernel(t, 5, 3)
	feed(t, k3, "ABCDE123")
	k3.SetSelection(terminal.Point{X: 0, Y: 0}, terminal.Point{X: 3, Y: 1})
	if got := k3.SelectionText(); got != "ABCDE123" {
		t.Fatalf("soft-wrapped selection = %q, want ABCDE123", got)
	}
	// Scrollback selection using negative Y (view rows scrolled back).
	k4 := newKernel(t, 10, 3, func(o *terminal.KernelOptions) { o.Scrollback = 50 })
	feed(t, k4, "ONE\r\nTWO\r\nOLD\r\nNEW\r\nCUR")
	k4.ScrollBy(2)
	s4 := k4.Snapshot()
	if s4.ScrollOffset != 2 {
		t.Fatalf("offset = %d, want 2", s4.ScrollOffset)
	}
	if got := line(s4, 0); got != "ONE" {
		t.Fatalf("scrolled top = %q, want ONE", got)
	}
	k4.SetSelection(terminal.Point{X: 0, Y: -2}, terminal.Point{X: 2, Y: 0})
	if got := k4.SelectionText(); got != "ONE\nTWO\nOLD" {
		t.Fatalf("scrollback selection = %q", got)
	}
	k4.ClearSelection()
	if s5 := k4.Snapshot(); s5.Selection != nil || k4.SelectionText() != "" {
		t.Fatalf("ClearSelection left %+v / %q", s5.Selection, k4.SelectionText())
	}
}

func TestKeyEncodingResponsesAndPasteModes(t *testing.T) {
	responses := make(chan string, 8)
	k := newKernel(t, 20, 3, func(o *terminal.KernelOptions) {
		o.OnResponse = func(b []byte) { responses <- string(b) }
	})
	nextResponse := func(t *testing.T) string {
		t.Helper()
		select {
		case s := <-responses:
			return s
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for terminal response")
			return ""
		}
	}
	// SendKey uses the terminal's modes: normal cursor keys are CSI A..D.
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyUp})
	if got := nextResponse(t); got != "\x1b[A" {
		t.Fatalf("KeyUp = %q, want \\x1b[A", got)
	}
	// Application cursor key mode switches arrows to SS3 A..D.
	feed(t, k, "\x1b[?1h")
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyUp})
	if got := nextResponse(t); got != "\x1bOA" {
		t.Fatalf("KeyUp in application cursor mode = %q, want \\x1bOA", got)
	}
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyLeft, Mod: terminal.ModCtrl})
	if got := nextResponse(t); got != "\x1b[1;5D" {
		t.Fatalf("Ctrl+Left = %q, want \\x1b[1;5D", got)
	}
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyEnter})
	if got := nextResponse(t); got != "\r" {
		t.Fatalf("Enter = %q", got)
	}
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyBackspace})
	if got := nextResponse(t); got != "\x7f" {
		t.Fatalf("Backspace = %q", got)
	}
	k.SendKey(terminal.KeyEvent{Code: terminal.KeyTab})
	if got := nextResponse(t); got != "\t" {
		t.Fatalf("Tab = %q", got)
	}
	k.SendKey(terminal.KeyEvent{Code: 'c', Mod: terminal.ModCtrl})
	if got := nextResponse(t); got != "\x03" {
		t.Fatalf("Ctrl+C = %q", got)
	}
	k.SendKey(terminal.KeyEvent{Code: 'x', Mod: terminal.ModAlt, Text: "x"})
	if got := nextResponse(t); got != "\x1bx" {
		t.Fatalf("Alt+x = %q", got)
	}
	k.SendText("你好")
	if got := nextResponse(t); got != "你好" {
		t.Fatalf("SendText = %q", got)
	}
	// Paste is bracketed only when the program enabled mode 2004.
	k.Paste("abc")
	if got := nextResponse(t); got != "abc" {
		t.Fatalf("Paste without bracketed mode = %q", got)
	}
	feed(t, k, "\x1b[?2004h")
	k.Paste("a\nb")
	if got := nextResponse(t); got != "\x1b[200~a\nb\x1b[201~" {
		t.Fatalf("bracketed Paste = %q", got)
	}
	// A cursor position report query is answered by the terminal and arrives
	// through the response handler (which a PTY session forwards to the child).
	feed(t, k, "\x1b[2;3H\x1b[6n")
	if got := nextResponse(t); got != "\x1b[2;3R" {
		t.Fatalf("CPR response = %q, want \\x1b[2;3R", got)
	}
}

func TestResizeReflowsAndClamps(t *testing.T) {
	k := newKernel(t, 10, 3)
	feed(t, k, "hello world")
	k.Resize(5, 3)
	s := k.Snapshot()
	if s.Cols != 5 || s.Rows != 3 {
		t.Fatalf("size after resize = %dx%d", s.Cols, s.Rows)
	}
	if got := line(s, 0); got != "hello" {
		t.Fatalf("reflow row 0 = %q, want hello", got)
	}
	if got := line(s, 1); got != " worl" {
		t.Fatalf("reflow row 1 = %q, want \" worl\" (the space between hello and world)", got)
	}
	if got := line(s, 2); got != "d" {
		t.Fatalf("reflow row 2 = %q, want d", got)
	}
	k.Resize(8, 2)
	s = k.Snapshot()
	if s.Cols != 8 || s.Rows != 2 {
		t.Fatalf("size after shrink = %dx%d", s.Cols, s.Rows)
	}
}

func TestFeedAfterCloseReturnsError(t *testing.T) {
	k := newKernel(t, 10, 3)
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Feed([]byte("x")); err == nil {
		t.Fatal("Feed after Close returned nil error")
	}
}
