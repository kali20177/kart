package cvt

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// screenRows returns the text of the rows of the active screen.
func screenRows(e *Emulator) []string {
	rows := make([]string, e.Height())
	for y := range rows {
		rows[y] = e.scr.buf.Line(y).String()
	}
	return rows
}

// scrollbackRows returns the text of the lines of the scrollback.
func scrollbackRows(e *Emulator) []string {
	rows := make([]string, e.ScrollbackLen())
	for i := range rows {
		rows[i] = e.Scrollback().Line(i).String()
	}
	return rows
}

func TestReflow(t *testing.T) {
	tests := []struct {
		name       string
		w, h       int
		input      string
		nw, nh     int
		scrollback []string
		screen     []string
		pos        uv.Position
	}{
		{
			name: "narrower joins and splits",
			w:    10, h: 3,
			input: "abcdefghijkl",
			nw:    5, nh: 3,
			screen: []string{"abcde", "fghij", "kl"},
			pos:    uv.Pos(2, 2),
		},
		{
			name: "narrower pushes the top to the scrollback",
			w:    10, h: 3,
			input: "abcdefghijklmnopqrst\r\nxy",
			nw:    5, nh: 3,
			scrollback: []string{"abcde", "fghij"},
			screen:     []string{"klmno", "pqrst", "xy"},
			pos:        uv.Pos(2, 2),
		},
		{
			name: "wider joins rows",
			w:    5, h: 4,
			input: "abcdefghijkl\r\nxy",
			nw:    10, nh: 4,
			screen: []string{"abcdefghij", "kl", "xy", ""},
			pos:    uv.Pos(2, 2),
		},
		{
			name: "wider joins the scrollback and the screen",
			w:    5, h: 2,
			input: "abcdefghijklmn",
			nw:    20, nh: 2,
			screen: []string{"abcdefghijklmn", ""},
			pos:    uv.Pos(14, 0),
		},
		{
			name: "hard line breaks stay",
			w:    10, h: 3,
			input: "abcdefgh\r\nijklm",
			nw:    4, nh: 6,
			screen: []string{"abcd", "efgh", "ijkl", "m", "", ""},
			pos:    uv.Pos(1, 3),
		},
		{
			name: "wide character moves to the next row",
			w:    5, h: 3,
			input: "abc世d",
			nw:    4, nh: 3,
			screen: []string{"abc", "世d", ""},
			pos:    uv.Pos(3, 1),
		},
		{
			name: "wide character comes back",
			w:    4, h: 3,
			input: "abc世d",
			nw:    5, nh: 3,
			screen: []string{"abc世", "d", ""},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "wide character in the scrollback comes back",
			w:    5, h: 2,
			input: "abcd世ef\r\nz",
			nw:    8, nh: 2,
			screen: []string{"abcd世ef", "z"},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "space before a wide character stays",
			w:    4, h: 3,
			input: "ab 世d",
			nw:    5, nh: 3,
			screen: []string{"ab 世", "d", ""},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "wide characters filling rows",
			w:    4, h: 4,
			input: "世世世世",
			nw:    6, nh: 4,
			screen: []string{"世世世", "世", "", ""},
			pos:    uv.Pos(2, 1),
		},
		{
			name: "cursor in the middle of a line",
			w:    10, h: 3,
			input: "abcdefghijkl\x1b[2;2H",
			nw:    4, nh: 3,
			screen: []string{"abcd", "efgh", "ijkl"},
			pos:    uv.Pos(3, 2),
		},
		{
			name: "cursor past the text",
			w:    10, h: 3,
			input: "$\x1b[1;8H",
			nw:    4, nh: 3,
			screen: []string{"$", "", ""},
			pos:    uv.Pos(3, 1),
		},
		{
			name: "pending wrap stays pending",
			w:    10, h: 3,
			input: "abcdefghij",
			nw:    5, nh: 3,
			screen: []string{"abcde", "fghij", ""},
			pos:    uv.Pos(4, 1),
		},
		{
			name: "pending wrap ends when there is room",
			w:    5, h: 3,
			input: "abcde",
			nw:    8, nh: 3,
			screen: []string{"abcde", "", ""},
			pos:    uv.Pos(5, 0),
		},
		{
			name: "shorter pushes the top to the scrollback",
			w:    10, h: 5,
			input: "a\r\nb\r\nc\r\nd\r\ne",
			nw:    10, nh: 3,
			scrollback: []string{"a", "b"},
			screen:     []string{"c", "d", "e"},
			pos:        uv.Pos(1, 2),
		},
		{
			name: "shorter drops blank rows below the cursor",
			w:    10, h: 5,
			input: "a\r\nb",
			nw:    10, nh: 3,
			screen: []string{"a", "b", ""},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "shorter keeps the cursor in view above text",
			w:    10, h: 5,
			input: "a\r\nb\r\nc\r\nd\r\ne\x1b[2;1H",
			nw:    10, nh: 3,
			scrollback: []string{"a"},
			screen:     []string{"b", "c", "d"},
			pos:        uv.Pos(0, 0),
		},
		{
			name: "taller pulls rows from the scrollback",
			w:    10, h: 3,
			input: "a\r\nb\r\nc\r\nd\r\ne",
			nw:    10, nh: 5,
			screen: []string{"a", "b", "c", "d", "e"},
			pos:    uv.Pos(1, 4),
		},
		{
			name: "taller pulls what the scrollback has",
			w:    10, h: 3,
			input: "a\r\nb\r\nc\r\nd",
			nw:    10, nh: 6,
			screen: []string{"a", "b", "c", "d", "", ""},
			pos:    uv.Pos(1, 3),
		},
		{
			name: "taller without scrollback keeps the rows",
			w:    10, h: 3,
			input: "a\r\nb",
			nw:    10, nh: 5,
			screen: []string{"a", "b", "", "", ""},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "erased screen stays erased as it gets shorter",
			w:    10, h: 4,
			input: "ab\r\ncd\x1b[2J\x1b[Hxy\x1b[2;3H",
			nw:    10, nh: 3,
			scrollback: []string{"ab", "cd"},
			screen:     []string{"xy", "", ""},
			pos:        uv.Pos(2, 1),
		},
		{
			name: "erased screen stays erased as it gets taller",
			w:    10, h: 4,
			input: "ab\r\ncd\x1b[2J\x1b[Hxy\x1b[2;3H",
			nw:    10, nh: 6,
			scrollback: []string{"ab", "cd"},
			screen:     []string{"xy", "", "", "", "", ""},
			pos:        uv.Pos(2, 1),
		},
		{
			name: "both sizes",
			w:    10, h: 3,
			input: "abcdefghijklmnopqrst\r\nxy",
			nw:    4, nh: 2,
			scrollback: []string{"abcd", "efgh", "ijkl", "mnop"},
			screen:     []string{"qrst", "xy"},
			pos:        uv.Pos(2, 1),
		},
		{
			name: "same size",
			w:    5, h: 3,
			input: "abcdefg",
			nw:    5, nh: 3,
			screen: []string{"abcde", "fg", ""},
			pos:    uv.Pos(2, 1),
		},
		{
			name: "background blanks are not text",
			w:    10, h: 4,
			input: "\x1b[44m\x1b[2J\x1b[Hprompt",
			nw:    5, nh: 4,
			screen: []string{"promp", "t", "", ""},
			pos:    uv.Pos(1, 1),
		},
		{
			name: "background blanks at the line end are not text",
			w:    10, h: 3,
			input: "ab\x1b[44m\x1b[K\x1b[m\r\ncd",
			nw:    5, nh: 3,
			screen: []string{"ab", "cd", ""},
			pos:    uv.Pos(2, 1),
		},
		{
			name: "reset ends the last line of the scrollback",
			w:    5, h: 2,
			input: "xx\r\nabcdefg\r\n\x1bczz",
			nw:    10, nh: 2,
			scrollback: []string{"xx", "abcde"},
			screen:     []string{"zz", ""},
			pos:        uv.Pos(2, 0),
		},
		{
			name: "erasing the screen ends the last line of the scrollback",
			w:    5, h: 3,
			input: "abcde \x1b[2J\x1b[Hxy",
			nw:    10, nh: 3,
			scrollback: []string{"abcde"},
			screen:     []string{"xy", "", ""},
			pos:        uv.Pos(2, 0),
		},
		{
			name: "erasing the screen ends a line before an empty one",
			w:    5, h: 4,
			input: "abcde   \r\n\r\nxy\x1b[2J\x1b[Hzw",
			nw:    10, nh: 4,
			scrollback: []string{"abcde", "xy"},
			screen:     []string{"zw", "", "", ""},
			pos:        uv.Pos(2, 0),
		},
		{
			name: "blank row of a wrapped line stays",
			w:    5, h: 4,
			input: "abcde   \r\n$ ",
			nw:    5, nh: 3,
			screen: []string{"abcde", "", "$"},
			pos:    uv.Pos(2, 2),
		},
		{
			name: "wide character overwritten at the row end",
			w:    5, h: 3,
			input: "abcd世\x1b[1;5HX",
			nw:    10, nh: 3,
			screen: []string{"abcdX世", "", ""},
			pos:    uv.Pos(5, 0),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			e.WriteString(tc.input)
			e.Resize(tc.nw, tc.nh)

			if got := scrollbackRows(e); !slices.Equal(got, tc.scrollback) {
				t.Errorf("scrollback: want %q, got %q", tc.scrollback, got)
			}
			if got := screenRows(e); !slices.Equal(got, tc.screen) {
				t.Errorf("screen: want %q, got %q", tc.screen, got)
			}
			if got := e.CursorPosition(); got != tc.pos {
				t.Errorf("cursor: want %v, got %v", tc.pos, got)
			}
			for _, line := range e.scr.buf.Lines {
				if len(line) != tc.nw {
					t.Fatalf("line has %d cells, want %d", len(line), tc.nw)
				}
			}
			if msg := checkUsedBounds(e); msg != "" {
				t.Error(msg)
			}
		})
	}
}

// TestReflowSteps writes and resizes in turns: each step writes its input,
// and then resizes if it has a size.
func TestReflowSteps(t *testing.T) {
	type step struct {
		input string
		w, h  int
	}
	tests := []struct {
		name       string
		w, h       int
		steps      []step
		scrollback []string
		screen     []string
		pos        uv.Position
		pending    bool
	}{
		{
			name: "saved cursor does not pad the line",
			w:    10, h: 3,
			steps:  []step{{"$\x1b[1;8H\x1b7\x1b[1;2H", 4, 3}, {"\r\nabc", 10, 3}},
			screen: []string{"$", "abc", ""},
			pos:    uv.Pos(3, 1),
		},
		{
			name: "default saved cursor does not pad the line",
			w:    3, h: 2,
			steps:      []step{{"\x1b[44myz世xyzéb\n", 5, 2}, {"", 3, 2}},
			scrollback: []string{"yz", "世x", "yzé"},
			screen:     []string{"b", ""},
			pos:        uv.Pos(1, 1),
		},
		{
			name: "pending wrap comes back",
			w:    6, h: 3,
			steps:  []step{{"abcdef", 4, 3}, {"", 6, 3}, {"\rx", 0, 0}},
			screen: []string{"xbcdef", "", ""},
			pos:    uv.Pos(1, 0),
		},
		{
			name: "pending wrap comes back after growing",
			w:    3, h: 3,
			steps:  []step{{"abc", 6, 3}, {"", 3, 3}, {"\rx", 0, 0}},
			screen: []string{"xbc", "", ""},
			pos:    uv.Pos(1, 0),
		},
		{
			name: "pending wrap after a wide character comes back",
			w:    6, h: 3,
			steps:   []step{{"abcd世", 5, 3}, {"", 6, 3}},
			screen:  []string{"abcd世", "", ""},
			pos:     uv.Pos(4, 0),
			pending: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			for _, s := range tc.steps {
				e.WriteString(s.input)
				if s.w > 0 {
					e.Resize(s.w, s.h)
				}
			}

			if got := scrollbackRows(e); !slices.Equal(got, tc.scrollback) {
				t.Errorf("scrollback: want %q, got %q", tc.scrollback, got)
			}
			if got := screenRows(e); !slices.Equal(got, tc.screen) {
				t.Errorf("screen: want %q, got %q", tc.screen, got)
			}
			if got := e.CursorPosition(); got != tc.pos {
				t.Errorf("cursor: want %v, got %v", tc.pos, got)
			}
			if e.atPhantom != tc.pending {
				t.Errorf("pending wrap: want %v, got %v", tc.pending, e.atPhantom)
			}
		})
	}
}

// TestResizeSameSize checks that resizing to the size the terminal has changes
// nothing.
func TestResizeSameSize(t *testing.T) {
	tests := []struct {
		name  string
		w, h  int
		input string
	}{
		{"text", 6, 3, "abc\r\nde"},
		{"pending wrap", 6, 3, "abcdef"},
		{"pending wrap after a wide character", 6, 3, "abcd世"},
		{"wrapped lines", 5, 3, "abcdefghijkl"},
		{"scrollback", 5, 2, "abcdefghijklmnopqrst\r\nxy\r\nz"},
		{"wide character at the row end", 5, 3, "abcd世ef"},
		{"cursor past the text", 10, 3, "$\x1b[1;8H"},
		{"saved cursor", 10, 3, "ab\x1b[2;5H\x1b7\x1b[1;1H"},
		{"erased into the scrollback", 10, 4, "ab\r\ncd\x1b[2J\x1b[Hxy\x1b[2;3H"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			e.WriteString(tc.input)
			scrollback, screen := scrollbackRows(e), screenRows(e)
			pos, pending, saved := e.CursorPosition(), e.atPhantom, e.scr.saved.Position

			e.Resize(tc.w, tc.h)

			if got := scrollbackRows(e); !slices.Equal(got, scrollback) {
				t.Errorf("scrollback: want %q, got %q", scrollback, got)
			}
			if got := screenRows(e); !slices.Equal(got, screen) {
				t.Errorf("screen: want %q, got %q", screen, got)
			}
			if got := e.CursorPosition(); got != pos {
				t.Errorf("cursor: want %v, got %v", pos, got)
			}
			if e.atPhantom != pending {
				t.Errorf("pending wrap: want %v, got %v", pending, e.atPhantom)
			}
			if got := e.scr.saved.Position; got != saved {
				t.Errorf("saved cursor: want %v, got %v", saved, got)
			}
		})
	}
}

// TestReflowDamage checks that every line is damaged by a resize, since the
// text of each one may have moved.
func TestReflowDamage(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	e.WriteString("abcdefghijkl\r\nxy")
	e.scr.ClearTouched()
	e.Resize(5, 4)

	touched := e.Touched()
	if len(touched) != 4 {
		t.Fatalf("touched %d lines, want 4", len(touched))
	}
	for y, l := range touched {
		if l == nil || l.FirstCell != 0 || l.LastCell != 5 {
			t.Errorf("line %d: touched %+v, want the whole line", y, l)
		}
	}
}

func TestReflowRoundTrip(t *testing.T) {
	var input strings.Builder
	for i := range 30 {
		input.WriteString(strings.Repeat(string(rune('a'+i%26)), 5+i*3))
		input.WriteString("世界 世 \x1b[31mred\x1b[m\r\n")
	}
	e := newTestTerminal(t, 40, 10)
	e.WriteString(input.String())
	want := scrollbackRows(e)
	wantScreen := e.Render()
	wantPos := e.CursorPosition()

	for _, widths := range [][]int{{7}, {13, 5, 80}, {2, 3}, {200}} {
		for _, w := range widths {
			e.Resize(w, 10)
		}
		e.Resize(40, 10)

		if got := scrollbackRows(e); !slices.Equal(got, want) {
			t.Errorf("widths %v: scrollback differs:\nwant %q\n got %q", widths, want, got)
		}
		if got := e.Render(); got != wantScreen {
			t.Errorf("widths %v: screen differs:\nwant %q\n got %q", widths, wantScreen, got)
		}
		if got := e.CursorPosition(); got != wantPos {
			t.Errorf("widths %v: cursor: want %v, got %v", widths, wantPos, got)
		}
	}
}

func TestReflowSavedCursor(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	e.WriteString("abcdefghijkl\x1b[2;2H\x1b7\x1b[1;1H")
	e.Resize(4, 3)
	if got := e.scrs[0].saved.Position; got != uv.Pos(3, 2) {
		t.Errorf("saved cursor after narrowing: want (3,2), got %v", got)
	}

	e.Resize(10, 3)
	if got := e.scrs[0].saved.Position; got != uv.Pos(1, 1) {
		t.Errorf("saved cursor after widening: want (1,1), got %v", got)
	}

	e.WriteString("\x1b8")
	if got := e.CursorPosition(); got != uv.Pos(1, 1) {
		t.Errorf("restored cursor: want (1,1), got %v", got)
	}
}

// TestReflowWrapFlag checks which operations tell a line from the continuation
// of the one above, by widening the screen after them.
func TestReflowWrapFlag(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		scrollback []string
		screen     []string
	}{
		{name: "wrapped", input: "abcdefg", screen: []string{"abcdefg", "", ""}},
		{name: "line feed", input: "abcde\r\nfg", screen: []string{"abcde", "fg", ""}},
		{name: "line feed after pending wrap", input: "abcde\nfg", screen: []string{"abcde", "    fg", ""}},
		{name: "EL 0 at the line end", input: "abcdefg\x1b[1;3H\x1b[K", screen: []string{"ab", "fg", ""}},
		{name: "EL 2", input: "abcdefg\x1b[1;1H\x1b[2K", screen: []string{"", "fg", ""}},
		{name: "EL 1 keeps the end", input: "abcdefg\x1b[1;2H\x1b[1K", screen: []string{"  cdefg", "", ""}},
		{name: "ECH at the line end", input: "abcdefg\x1b[1;5H\x1b[X", screen: []string{"abcd", "fg", ""}},
		{name: "ED 0", input: "abcdefg\x1b[1;3H\x1b[J", screen: []string{"ab", "", ""}},
		{name: "ED 1 from below", input: "abcdefg\x1b[2;3H\x1b[1J", screen: []string{"", "", ""}},
		{name: "ED 1 keeps the end", input: "abcdefg\x1b[1;2H\x1b[1J", screen: []string{"  cdefg", "", ""}},
		{name: "ED 2", input: "abcdefg\x1b[2J\x1b[Hxy\x1b[2;1Hzw", scrollback: []string{"abcdefg"}, screen: []string{"xy", "zw", ""}},
		{name: "insert line moves it", input: "abcdefg\x1b[1;1H\x1b[L", screen: []string{"", "abcdefg", ""}},
		{name: "insert line blanks", input: "abcdefg\x1b[2;1H\x1b[L", screen: []string{"abcde", "fg", ""}},
		{name: "delete line moves it", input: "x\r\nabcdefg\x1b[1;1H\x1b[M", scrollback: []string{"x"}, screen: []string{"abcdefg", "", ""}},
		{name: "scroll up moves it", input: "\r\nabcdefg\x1b[S", screen: []string{"", "abcdefg", ""}},
		{name: "scroll down moves it", input: "abcdefg\x1b[T", screen: []string{"", "abcdefg", ""}},
		{name: "scrolling in new lines", input: "abcdefg\r\n\r\n\r\nx", scrollback: []string{"abcdefg"}, screen: []string{"", "", "x"}},
		{name: "margins keep it", input: "abcdefg\x1b[1;3r\x1b[3;1H\n", screen: []string{"abcdefg", "", ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 5, 3)
			e.WriteString(tc.input)
			e.Resize(10, 3)

			if got := scrollbackRows(e); !slices.Equal(got, tc.scrollback) {
				t.Errorf("scrollback: want %q, got %q", tc.scrollback, got)
			}
			if got := screenRows(e); !slices.Equal(got, tc.screen) {
				t.Errorf("screen: want %q, got %q", tc.screen, got)
			}
		})
	}
}

func TestReflowAltScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	e.WriteString("abcdefghijkl\x1b[?1049hABCDEFGHIJKL")
	e.Resize(5, 3)

	if got, want := screenRows(e), []string{"ABCDE", "KL", ""}; !slices.Equal(got, want) {
		t.Errorf("alt screen: want %q, got %q", want, got)
	}
	main := &e.scrs[0]
	if got, want := main.cur.Position, uv.Pos(2, 2); got != want {
		t.Errorf("main cursor while on the alt screen: want %v, got %v", want, got)
	}

	e.WriteString("\x1b[?1049l")
	if got, want := e.CursorPosition(), uv.Pos(2, 2); got != want {
		t.Errorf("cursor after leaving: want %v, got %v", want, got)
	}
	e.WriteString("Z")
	if got, want := screenRows(e), []string{"abcde", "fghij", "klZ"}; !slices.Equal(got, want) {
		t.Errorf("main screen: want %q, got %q", want, got)
	}
}

// TestReflowAltScreenPendingWrap checks that the cursor of the main screen
// that waits to wrap still does once the alternate screen is left, with the
// screen resized meanwhile or not.
func TestReflowAltScreenPendingWrap(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mode  string
		width int
		want  []string
		pos   uv.Position
	}{
		{"saved and resized", "1049", 5, []string{"abcde", "fghZ", "", ""}, uv.Pos(4, 1)},
		{"resized", "1047", 5, []string{"abcde", "fghZ", "", ""}, uv.Pos(4, 1)},
		{"not resized", "1047", 8, []string{"abcdefgh", "Z", "", ""}, uv.Pos(1, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 8, 4)
			e.WriteString("abcdefgh\x1b[?" + tc.mode + "hx")
			e.Resize(tc.width, 4)
			e.WriteString("\x1b[?" + tc.mode + "lZ")

			if got := screenRows(e); !slices.Equal(got, tc.want) {
				t.Errorf("screen: want %q, got %q", tc.want, got)
			}
			if got := e.CursorPosition(); got != tc.pos {
				t.Errorf("cursor: want %v, got %v", tc.pos, got)
			}
		})
	}
}

// reflowedLines returns the lines of the main screen and its scrollback, up to
// the last one with text, and whether every wide character is whole.
func reflowedLines(e *Emulator) ([]string, bool) {
	var lines []string
	var line strings.Builder
	whole := true
	add := func(l uv.Line, kind wrapKind) {
		for x, c := range l {
			if c.Width == 2 && (x+1 == len(l) || l[x+1].Width != 0) || c.Width == 0 && (x == 0 || l[x-1].Width != 2) {
				whole = false
			}
			line.WriteString(c.Content)
		}
		if kind == noWrap {
			lines = append(lines, line.String())
			line.Reset()
		}
	}
	s := &e.scrs[0]
	sb := s.scrollback
	for i := range sb.Len() {
		add(sb.Line(i), sb.wrapped[(sb.head+i)%sb.Len()])
	}
	for y, l := range s.buf.Lines {
		if s.wrapped[y] == wideWrap {
			l = l[:len(l)-1]
		}
		add(l, s.wrapped[y])
	}
	return trimLines(append(lines, line.String())), whole
}

// trimLines trims the blanks that end the lines, and the lines that end up
// empty at the end.
func trimLines(lines []string) []string {
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// TestReflowKeepsText resizes random text, from the main screen or from the
// alternate one, and checks that the lines, their wide characters, and the
// cursor at the end of the text come through.
func TestReflowKeepsText(t *testing.T) {
	seeds := 1000
	if testing.Short() {
		seeds = 100
	}
	for seed := range seeds {
		r := rand.New(rand.NewPCG(uint64(seed), 0))
		text := make([]string, 1+r.IntN(8))
		for i := range text {
			var b strings.Builder
			for range r.IntN(30) {
				switch r.IntN(10) {
				case 0:
					b.WriteString("世")
				case 1:
					b.WriteByte(' ')
				default:
					b.WriteByte(byte('a' + r.IntN(26)))
				}
			}
			text[i] = b.String()
		}
		input, end := strings.Join(text, "\r\n"), "Z"
		if r.IntN(2) == 0 {
			input += "\x1b[?1049hjunk\r\nmore junk"
			end = "\x1b[?1049l" + end
		}

		e := newTestTerminal(t, 2+r.IntN(12), 1+r.IntN(7))
		e.SetScrollbackSize(1000)
		e.WriteString(input)
		want := trimLines(slices.Clone(text))
		var sizes []uv.Position
		for range 1 + r.IntN(6) {
			sizes = append(sizes, uv.Pos(2+r.IntN(14), 1+r.IntN(8)))
			e.Resize(sizes[len(sizes)-1].X, sizes[len(sizes)-1].Y)
			if got, whole := reflowedLines(e); !whole || !slices.Equal(got, want) {
				t.Fatalf("%q resized to %v: want %q, got %q (wide characters whole: %v)", input, sizes, want, got, whole)
			}
		}

		e.WriteString(end)
		text[len(text)-1] += "Z"
		if got, _ := reflowedLines(e); !slices.Equal(got, trimLines(text)) {
			t.Fatalf("%q resized to %v, then %q: want %q, got %q", input, sizes, end, trimLines(text), got)
		}
	}
}

func TestResizeClampsCursors(t *testing.T) {
	e := newTestTerminal(t, 10, 5)
	e.WriteString("\x1b[5;10H\x1b7\x1b[?1049h\x1b[5;10H\x1b7")
	e.Resize(4, 2)

	for i := range e.scrs {
		for _, p := range []uv.Position{e.scrs[i].cur.Position, e.scrs[i].saved.Position} {
			if p.X < 0 || p.X >= 4 || p.Y < 0 || p.Y >= 2 {
				t.Errorf("screen %d: cursor %v out of bounds", i, p)
			}
		}
	}

	e.WriteString("\x1b[?1049l")
	e.WriteString("\x1b[?1049h\x1b8")
	if got := e.CursorPosition(); got.X >= 4 || got.Y >= 2 {
		t.Errorf("restored alt cursor %v out of bounds", got)
	}
}

func TestReflowScrollbackLimits(t *testing.T) {
	t.Run("size", func(t *testing.T) {
		e := newTestTerminal(t, 10, 2)
		e.SetScrollbackSize(3)
		e.WriteString("abcdefghijklmnopqrst\r\nxy")
		e.Resize(2, 2)

		want := []string{"mn", "op", "qr"}
		if got := scrollbackRows(e); !slices.Equal(got, want) {
			t.Errorf("scrollback: want %q, got %q", want, got)
		}
		if got, want := screenRows(e), []string{"st", "xy"}; !slices.Equal(got, want) {
			t.Errorf("screen: want %q, got %q", want, got)
		}
	})

	t.Run("sink", func(t *testing.T) {
		e := newTestTerminal(t, 10, 3)
		var got []string
		e.Scrollback().SetSink(func(l uv.Line) { got = append(got, l.String()) })
		e.WriteString("abcdefghijklmnopqrst\r\nxy")
		e.Resize(5, 2)

		if want := []string{"abcde", "fghij", "klmno"}; !slices.Equal(got, want) {
			t.Errorf("sink: want %q, got %q", want, got)
		}
		if got, want := screenRows(e), []string{"pqrst", "xy"}; !slices.Equal(got, want) {
			t.Errorf("screen: want %q, got %q", want, got)
		}
		if n := e.ScrollbackLen(); n != 0 {
			t.Errorf("a sink's lines are not kept, got %d", n)
		}
	})

	t.Run("evicting split rows", func(t *testing.T) {
		e := newTestTerminal(t, 12, 2)
		e.SetScrollbackSize(6)
		e.WriteString("aaaabbbbccccddddeeeeffff\r\nx")
		e.Resize(4, 2)
		if got, want := scrollbackRows(e), []string{"aaaa", "bbbb", "cccc", "dddd", "eeee"}; !slices.Equal(got, want) {
			t.Fatalf("scrollback: want %q, got %q", want, got)
		}

		// The line that takes the place of "aaaa" must not touch its neighbors.
		e.WriteString("\r\n\r\n")
		want := []string{"bbbb", "cccc", "dddd", "eeee", "ffff", "x"}
		if got := scrollbackRows(e); !slices.Equal(got, want) {
			t.Errorf("scrollback: want %q, got %q", want, got)
		}
	})

	t.Run("no scrollback", func(t *testing.T) {
		e := newTestTerminal(t, 10, 2)
		e.scrs[0].SetScrollback(nil)
		e.WriteString("abcdefghijklmnopqrst\r\nxy")
		e.Resize(5, 2)

		if got, want := screenRows(e), []string{"pqrst", "xy"}; !slices.Equal(got, want) {
			t.Errorf("screen: want %q, got %q", want, got)
		}
	})
}

func TestReflowBacksCells(t *testing.T) {
	e := newTestTerminal(t, 10, 3)
	e.WriteString("\x1b[31mred \x1b[44mblue text\x1b[m")
	e.Resize(5, 3)

	if c := e.CellAt(0, 0); c.Content != "r" || c.Style.Fg == nil {
		t.Errorf("style lost: %#v", c)
	}
	if c := e.CellAt(4, 0); c.Content != "b" || c.Style.Bg == nil {
		t.Errorf("style lost: %#v", c)
	}
	if c := e.CellAt(4, 2); c.Content != " " || c.Width != 1 {
		t.Errorf("rows past the text are not blank: %#v", c)
	}
}

// BenchmarkResizeScrollback resizes a screen with a scrollback of 100000
// lines: all of them wrapped, and mostly short ones with a few wrapped.
func BenchmarkResizeScrollback(b *testing.B) {
	short := "drwxr-xr-x 2 user staff 4096 file\r\n"
	for _, bench := range []struct {
		name string
		line func(i int) string
	}{
		{"wrapped", func(int) string { return strings.Repeat("word ", 30) + "\r\n" }},
		{"typical", func(i int) string {
			if i%500 == 0 {
				return strings.Repeat("word ", 30) + "\r\n"
			}
			return short
		}},
	} {
		b.Run(bench.name, func(b *testing.B) {
			e := NewEmulator(80, 40)
			e.SetScrollbackSize(100000)
			for i := range 100040 {
				e.WriteString(bench.line(i))
			}

			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				e.Resize(60+i%2*40, 40)
			}
		})
	}
}
