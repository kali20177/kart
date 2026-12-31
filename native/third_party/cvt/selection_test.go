package cvt

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestText(t *testing.T) {
	tests := []struct {
		name       string
		w, h       int
		input      string
		nw, nh     int // Resize to this before selecting, if set.
		start, end uv.Position
		want       string
	}{
		{
			name: "text on screen",
			w:    10, h: 3,
			input: "hello world",
			start: uv.Pos(1, 0), end: uv.Pos(3, 0),
			want: "ell",
		},
		{
			name: "marked rows end their lines",
			w:    10, h: 2,
			input: mark("A") + "ab\r\n" + mark("A") + "cd\r\nef",
			start: uv.Pos(0, -1), end: uv.Pos(9, 1),
			want: "ab\ncd\nef",
		},
		{
			name: "single cell",
			w:    10, h: 3,
			input: "hello",
			start: uv.Pos(4, 0), end: uv.Pos(4, 0),
			want: "o",
		},
		{
			name: "across hard line breaks",
			w:    10, h: 3,
			input: "one\r\ntwo\r\nthree",
			start: uv.Pos(1, 0), end: uv.Pos(2, 2),
			want: "ne\ntwo\nthr",
		},
		{
			name: "across a soft wrap",
			w:    5, h: 3,
			input: "abcdefgh\r\nxy",
			start: uv.Pos(3, 0), end: uv.Pos(1, 2),
			want: "defgh\nxy",
		},
		{
			name: "reversed range",
			w:    10, h: 3,
			input: "one\r\ntwo\r\nthree",
			start: uv.Pos(2, 2), end: uv.Pos(1, 0),
			want: "ne\ntwo\nthr",
		},
		{
			name: "reversed on a row",
			w:    10, h: 1,
			input: "hello",
			start: uv.Pos(3, 0), end: uv.Pos(1, 0),
			want: "ell",
		},
		{
			name: "wide character covered by its first cell at the end",
			w:    10, h: 1,
			input: "a世b",
			start: uv.Pos(0, 0), end: uv.Pos(1, 0),
			want: "a世",
		},
		{
			name: "wide character covered by its second cell at the end",
			w:    10, h: 1,
			input: "a世b",
			start: uv.Pos(0, 0), end: uv.Pos(2, 0),
			want: "a世",
		},
		{
			name: "wide character covered by its first cell at the start",
			w:    10, h: 1,
			input: "a世b",
			start: uv.Pos(1, 0), end: uv.Pos(3, 0),
			want: "世b",
		},
		{
			name: "wide character covered by its second cell at the start",
			w:    10, h: 1,
			input: "a世b",
			start: uv.Pos(2, 0), end: uv.Pos(3, 0),
			want: "世b",
		},
		{
			name: "only the second cell of a wide character",
			w:    10, h: 1,
			input: "a世b",
			start: uv.Pos(2, 0), end: uv.Pos(2, 0),
			want: "世",
		},
		{
			name: "grapheme cluster",
			w:    10, h: 1,
			input: "e\u0301x",
			start: uv.Pos(0, 0), end: uv.Pos(1, 0),
			want: "e\u0301x",
		},
		{
			name: "trailing blanks are dropped",
			w:    10, h: 3,
			input: "ab\x1b[1;6Hc  \r\ndef",
			start: uv.Pos(0, 0), end: uv.Pos(9, 1),
			want: "ab   c\ndef",
		},
		{
			name: "blank row",
			w:    10, h: 3,
			input: "a\r\n\r\nb",
			start: uv.Pos(0, 0), end: uv.Pos(9, 2),
			want: "a\n\nb",
		},
		{
			name: "trailing blanks of a selection that stops inside the text",
			w:    10, h: 1,
			input: "a  b",
			start: uv.Pos(0, 0), end: uv.Pos(2, 0),
			want: "a  ",
		},
		{
			name: "blanks with a background are dropped",
			w:    10, h: 2,
			input: "ab\x1b[44m   \x1b[m\r\ncd",
			start: uv.Pos(0, 0), end: uv.Pos(9, 1),
			want: "ab\ncd",
		},
		{
			name: "blanks at the end of a soft wrapped row are kept",
			w:    5, h: 3,
			input: "ab   cd",
			start: uv.Pos(0, 0), end: uv.Pos(4, 1),
			want: "ab   cd",
		},
		{
			name: "padding of a wide character that did not fit is skipped",
			w:    5, h: 3,
			input: "abcd世e",
			start: uv.Pos(0, 0), end: uv.Pos(4, 1),
			want: "abcd世e",
		},
		{
			name: "padding is skipped when the selection ends in it",
			w:    5, h: 3,
			input: "abcd世e",
			start: uv.Pos(0, 0), end: uv.Pos(4, 0),
			want: "abcd",
		},
		{
			name: "scrollback rows",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\r\nddd",
			start: uv.Pos(1, -2), end: uv.Pos(1, -1),
			want: "aa\nbb",
		},
		{
			name: "scrollback into the screen",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\r\nddd",
			start: uv.Pos(2, -2), end: uv.Pos(1, 0),
			want: "a\nbbb\ncc",
		},
		{
			name: "scrollback soft wrap",
			w:    5, h: 2,
			input: "abcdefghijkl\r\nxy",
			start: uv.Pos(2, -2), end: uv.Pos(2, -1),
			want: "cdefgh",
		},
		{
			name: "scrollback soft wrap into the screen",
			w:    5, h: 2,
			input: "abcdefghijkl\r\nxy",
			start: uv.Pos(3, -2), end: uv.Pos(1, 0),
			want: "defghijkl",
		},
		{
			name: "scrollback padding of a wide character",
			w:    5, h: 2,
			input: "abcd世ef\r\nxy",
			start: uv.Pos(0, -1), end: uv.Pos(4, 0),
			want: "abcd世ef",
		},
		{
			name: "scrollback wide character",
			w:    5, h: 2,
			input: "a世b\r\nxy\r\nz",
			start: uv.Pos(2, -2), end: uv.Pos(4, -2),
			want: "世b",
		},
		{
			name: "scrollback line shorter than the selection",
			w:    5, h: 2,
			input: "a\r\nb\r\nc",
			start: uv.Pos(0, -1), end: uv.Pos(4, -1),
			want: "a",
		},
		{
			name: "rows are clamped",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\r\nddd",
			start: uv.Pos(0, -10), end: uv.Pos(4, 10),
			want: "aaa\nbbb\nccc\nddd",
		},
		{
			name: "columns are clamped",
			w:    5, h: 2,
			input: "abcde\r\nfg",
			start: uv.Pos(-3, 0), end: uv.Pos(100, 0),
			want: "abcde",
		},
		{
			name: "start below the screen",
			w:    5, h: 2,
			input: "abc\r\ndef",
			start: uv.Pos(1, 5), end: uv.Pos(2, 7),
			want: "ef",
		},
		{
			name: "empty screen",
			w:    5, h: 2,
			start: uv.Pos(0, 0), end: uv.Pos(4, 1),
			want: "\n",
		},
		{
			name: "alternate screen ignores negative rows",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\x1b[?1049h\x1b[Hxyz\r\nuv",
			start: uv.Pos(0, -3), end: uv.Pos(4, 1),
			want: "xyz\nuv",
		},
		{
			name: "back to the main screen reaches the scrollback",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\x1b[?1049h\x1b[Hxyz\x1b[?1049l",
			start: uv.Pos(0, -1), end: uv.Pos(4, -1),
			want: "aaa",
		},
		{
			name: "narrower joins what wrapped",
			w:    10, h: 3,
			input: "abcdefghijkl",
			nw:    5, nh: 3,
			start: uv.Pos(0, 0), end: uv.Pos(4, 2),
			want: "abcdefghijkl",
		},
		{
			name: "wider joins what wrapped",
			w:    5, h: 3,
			input: "abcdefghijkl",
			nw:    20, nh: 3,
			start: uv.Pos(0, 0), end: uv.Pos(19, 0),
			want: "abcdefghijkl",
		},
		{
			name: "narrower moves text to the scrollback",
			w:    10, h: 2,
			input: "abcdefghijklmnopqrst",
			nw:    4, nh: 2,
			start: uv.Pos(0, -3), end: uv.Pos(3, 1),
			want: "abcdefghijklmnopqrst",
		},
		{
			name: "narrower with a wide character",
			w:    10, h: 3,
			input: "abc世def",
			nw:    4, nh: 3,
			start: uv.Pos(0, 0), end: uv.Pos(3, 2),
			want: "abc世def",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			e.WriteString(tc.input)
			if tc.nw > 0 {
				e.Resize(tc.nw, tc.nh)
			}
			if got := e.Text(tc.start, tc.end); got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestTextNothingSelected(t *testing.T) {
	e := newTestTerminal(t, 5, 2)
	e.WriteString("abc")
	e.Resize(5, 0)
	e.ClearScrollback()
	if got := e.Text(uv.Pos(0, 0), uv.Pos(4, 0)); got != "" {
		t.Errorf("want an empty string, got %q", got)
	}
}
