package cvt

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// viewRows returns the text of the rows that Draw paints.
func viewRows(e *Emulator) []string {
	scr := uv.NewScreenBuffer(e.Width(), e.Height())
	e.Draw(scr, scr.Bounds())
	rows := make([]string, e.Height())
	for y := range rows {
		var sb strings.Builder
		for x := 0; x < e.Width(); x++ {
			switch c := scr.CellAt(x, y); {
			case c == nil || c.Width == 0:
			case c.Content == "":
				sb.WriteByte(' ')
			default:
				sb.WriteString(c.Content)
			}
		}
		rows[y] = strings.TrimRight(sb.String(), " ")
	}
	return rows
}

// numberedLines returns the lines "1" to "n", each ending with a newline.
func numberedLines(n int) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		sb.WriteString(strconv.Itoa(i) + "\r\n")
	}
	return sb.String()
}

func TestScrollOffsetDraw(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		offset int
		want   []string
		wantN  int
	}{
		{"live", "a\r\nb\r\nc\r\nd\r\ne", 0, []string{"c", "d", "e"}, 0},
		{"one", "a\r\nb\r\nc\r\nd\r\ne", 1, []string{"b", "c", "d"}, 1},
		{"all", "a\r\nb\r\nc\r\nd\r\ne", 2, []string{"a", "b", "c"}, 2},
		{"above the scrollback", "a\r\nb\r\nc\r\nd\r\ne", 99, []string{"a", "b", "c"}, 2},
		{"below zero", "a\r\nb\r\nc\r\nd\r\ne", -3, []string{"c", "d", "e"}, 0},
		{"no scrollback", "a", 5, []string{"a", "", ""}, 0},
		{"short lines are blank", "ab\r\n\r\nc\r\nd\r\ne\r\nf", 3, []string{"ab", "", "c"}, 3},
		{"wide characters", "世界x\r\n😀a\r\nc\r\nd\r\ne", 2, []string{"世界x", "😀a", "c"}, 2},
		{"wrapped line", "abcdefghijklm\r\nz\r\ny\r\nx", 2, []string{"abcdefghij", "klm", "z"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 3)
			_, _ = e.WriteString(tt.input)
			e.SetScrollOffset(tt.offset)
			if got := e.ScrollOffset(); got != tt.wantN {
				t.Errorf("ScrollOffset() = %d, want %d", got, tt.wantN)
			}
			if got := viewRows(e); !slices.Equal(got, tt.want) {
				t.Errorf("Draw() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestScrollOffsetDrawBlanks(t *testing.T) {
	e := newTestTerminal(t, 10, 2)
	_, _ = e.WriteString("ab\r\ncd\r\nef")
	e.SetScrollOffset(1)
	scr := uv.NewScreenBuffer(10, 2)
	e.Draw(scr, scr.Bounds())
	// Past the end of a short scrollback line, the cells are painted like the
	// blank cells of the screen.
	if got, want := scr.CellAt(5, 0), scr.CellAt(5, 1); !got.Equal(want) {
		t.Errorf("cell past the line = %+v, want %+v", got, want)
	}
}

func TestScrollOffsetLiveScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	_, _ = e.WriteString("a\r\nb\r\nc\r\nd\r\ne")
	e.SetScrollOffset(2)
	if got, want := screenRows(e), []string{"c", "d", "e"}; !slices.Equal(got, want) {
		t.Errorf("screen = %q, want %q", got, want)
	}
	if c := e.CellAt(0, 0); c == nil || c.Content != "c" {
		t.Errorf("CellAt(0, 0) = %v, want c", c)
	}
	if got, want := e.CursorPosition(), uv.Pos(1, 2); got != want {
		t.Errorf("CursorPosition() = %v, want %v", got, want)
	}
}

func TestScrollOffsetAnchor(t *testing.T) {
	tests := []struct {
		name    string
		size    int // scrollback size, 0 for the default
		offset  int
		more    int // lines written once scrolled back
		wantN   int
		wantTop string
	}{
		{"live follows", 0, 0, 3, 0, ""},
		{"anchored", 0, 2, 3, 5, "4"},
		{"anchored at the end", 0, 1, 1, 2, "5"},
		{"capped by a full scrollback", 4, 4, 3, 4, "5"},
		{"dropped lines leave the view", 4, 3, 5, 4, "7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 3)
			if tt.size > 0 {
				e.SetScrollbackSize(tt.size)
			}
			_, _ = e.WriteString(numberedLines(7)) // 1 to 5 scroll off, leaving 6, 7 and a blank row
			e.SetScrollOffset(tt.offset)
			_, _ = e.WriteString(numberedLines(tt.more))
			if got := e.ScrollOffset(); got != tt.wantN {
				t.Errorf("ScrollOffset() = %d, want %d", got, tt.wantN)
			}
			if tt.wantTop == "" {
				return
			}
			if got := viewRows(e)[0]; got != tt.wantTop {
				t.Errorf("top row = %q, want %q", got, tt.wantTop)
			}
		})
	}
}

func TestScrollOffsetKeepsText(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	_, _ = e.WriteString(numberedLines(10))
	e.SetScrollOffset(4)
	before := viewRows(e)
	_, _ = e.WriteString(numberedLines(5))
	if got := viewRows(e); !slices.Equal(got, before) {
		t.Errorf("view = %q, want %q", got, before)
	}
}

func TestScrollOffsetReset(t *testing.T) {
	tests := []struct {
		name string
		do   func(e *Emulator)
		want int
	}{
		{"alt screen on", func(e *Emulator) { _, _ = e.WriteString("\x1b[?1049h") }, 0},
		{"alt screen off", func(e *Emulator) {
			_, _ = e.WriteString("\x1b[?1049h")
			_, _ = e.WriteString("\x1b[?1049l")
		}, 0},
		{"resize", func(e *Emulator) { e.Resize(10, 4) }, 0},
		{"RIS", func(e *Emulator) { _, _ = e.WriteString("\x1bc") }, 0},
		{"clear scrollback", func(e *Emulator) { e.ClearScrollback() }, 0},
		{"ED 3", func(e *Emulator) { _, _ = e.WriteString("\x1b[3J") }, 0},
		{"smaller scrollback", func(e *Emulator) { e.SetScrollbackSize(3) }, 3},
		{"larger scrollback", func(e *Emulator) { e.SetScrollbackSize(50) }, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 3)
			_, _ = e.WriteString(numberedLines(7))
			e.SetScrollOffset(5)
			tt.do(e)
			if got := e.ScrollOffset(); got != tt.want {
				t.Errorf("ScrollOffset() = %d, want %d", got, tt.want)
			}
			if e.ScrollOffset() > e.ScrollbackLen() {
				t.Errorf("ScrollOffset() = %d, past %d lines", e.ScrollOffset(), e.ScrollbackLen())
			}
		})
	}
}

func TestScrollOffsetClearThenWrite(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	_, _ = e.WriteString(numberedLines(7))
	e.SetScrollOffset(5)
	e.ClearScrollback()
	_, _ = e.WriteString(numberedLines(3))
	if got := e.ScrollOffset(); got != 0 {
		t.Errorf("ScrollOffset() = %d, want 0", got)
	}
}

func TestScrollOffsetAltScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	_, _ = e.WriteString(numberedLines(7))
	_, _ = e.WriteString("\x1b[?1049h")
	e.SetScrollOffset(3)
	if got := e.ScrollOffset(); got != 0 {
		t.Errorf("ScrollOffset() = %d, want 0", got)
	}
	_, _ = e.WriteString(numberedLines(7))
	if got := e.ScrollOffset(); got != 0 {
		t.Errorf("ScrollOffset() = %d after scrolling, want 0", got)
	}
}

func TestScrollOffsetSink(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	_, _ = e.WriteString(numberedLines(7))
	e.SetScrollOffset(2)
	e.Scrollback().SetSink(func(uv.Line) {})
	_, _ = e.WriteString(numberedLines(3))
	if got := e.ScrollOffset(); got != 2 {
		t.Errorf("ScrollOffset() = %d, want 2", got)
	}
}
