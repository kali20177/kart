package cvt

import (
	"fmt"
	"regexp"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestSearch(t *testing.T) {
	type found struct {
		text       string
		start, end uv.Position
	}
	tests := []struct {
		name   string
		w, h   int
		input  string
		nw, nh int // Resize to this before searching, if set.
		re     string
		want   []found
	}{
		{
			name: "match on screen",
			w:    10, h: 3,
			input: "hello world",
			re:    `wor.`,
			want:  []found{{"worl", uv.Pos(6, 0), uv.Pos(9, 0)}},
		},
		{
			name: "marked rows end their lines",
			w:    10, h: 2,
			input: mark("A") + "ab\r\n" + mark("A") + "cd\r\nef",
			re:    `b *c|d *e`,
		},
		{
			name: "several matches in order",
			w:    10, h: 3,
			input: "ab ab\r\nxab",
			re:    `ab`,
			want: []found{
				{"ab", uv.Pos(0, 0), uv.Pos(1, 0)},
				{"ab", uv.Pos(3, 0), uv.Pos(4, 0)},
				{"ab", uv.Pos(1, 1), uv.Pos(2, 1)},
			},
		},
		{
			name: "no match",
			w:    10, h: 3,
			input: "hello",
			re:    `x`,
		},
		{
			name: "across a soft wrap",
			w:    5, h: 3,
			input: "abcdefgh",
			re:    `cdef`,
			want:  []found{{"cdef", uv.Pos(2, 0), uv.Pos(0, 1)}},
		},
		{
			name: "from the scrollback into the screen",
			w:    5, h: 2,
			input: "abcdefghijkl\r\nxy",
			re:    `ijkl`,
			want:  []found{{"ijkl", uv.Pos(3, -1), uv.Pos(1, 0)}},
		},
		{
			name: "in the scrollback",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\r\nddd",
			re:    `[ab]+`,
			want: []found{
				{"aaa", uv.Pos(0, -2), uv.Pos(2, -2)},
				{"bbb", uv.Pos(0, -1), uv.Pos(2, -1)},
			},
		},
		{
			name: "not across a hard break",
			w:    5, h: 3,
			input: "ab\r\ncd",
			re:    `(?s)b.c`,
		},
		{
			name: "not across a hard break after a full row",
			w:    5, h: 3,
			input: "abcde\r\nfg",
			re:    `(?s)e.f`,
		},
		{
			name: "start and end of each line",
			w:    10, h: 3,
			input: "ab\r\ncd",
			re:    `^.|.$`,
			want: []found{
				{"a", uv.Pos(0, 0), uv.Pos(0, 0)},
				{"b", uv.Pos(1, 0), uv.Pos(1, 0)},
				{"c", uv.Pos(0, 1), uv.Pos(0, 1)},
				{"d", uv.Pos(1, 1), uv.Pos(1, 1)},
			},
		},
		{
			name: "start and end of a wrapped line",
			w:    5, h: 3,
			input: "abcdefg",
			re:    `^.|.$`,
			want: []found{
				{"a", uv.Pos(0, 0), uv.Pos(0, 0)},
				{"g", uv.Pos(1, 1), uv.Pos(1, 1)},
			},
		},
		{
			name: "trailing blanks are not matched",
			w:    10, h: 3,
			input: "ab   ",
			re:    ` +$`,
		},
		{
			name: "blanks with a background are not matched",
			w:    10, h: 3,
			input: "ab\x1b[44m   \x1b[m",
			re:    ` `,
		},
		{
			name: "inner blanks are spaces",
			w:    10, h: 3,
			input: "a\x1b[1;5Hb   ",
			re:    `a +b`,
			want:  []found{{"a   b", uv.Pos(0, 0), uv.Pos(4, 0)}},
		},
		{
			name: "blanks at the end of a wrapped row are matched",
			w:    5, h: 3,
			input: "ab   cd",
			re:    `b +c`,
			want:  []found{{"b   c", uv.Pos(1, 0), uv.Pos(0, 1)}},
		},
		{
			name: "wide character at the start",
			w:    10, h: 1,
			input: "a世b",
			re:    `世b`,
			want:  []found{{"世b", uv.Pos(1, 0), uv.Pos(3, 0)}},
		},
		{
			name: "wide character at the end",
			w:    10, h: 1,
			input: "a世b",
			re:    `a世`,
			want:  []found{{"a世", uv.Pos(0, 0), uv.Pos(2, 0)}},
		},
		{
			name: "wide character alone",
			w:    10, h: 1,
			input: "a世b",
			re:    `世`,
			want:  []found{{"世", uv.Pos(1, 0), uv.Pos(2, 0)}},
		},
		{
			name: "wide characters in a row",
			w:    10, h: 1,
			input: "世界",
			re:    `.`,
			want: []found{
				{"世", uv.Pos(0, 0), uv.Pos(1, 0)},
				{"界", uv.Pos(2, 0), uv.Pos(3, 0)},
			},
		},
		{
			name: "grapheme cluster",
			w:    10, h: 1,
			input: "xe\u0301y",
			re:    "e\u0301y",
			want:  []found{{"e\u0301y", uv.Pos(1, 0), uv.Pos(2, 0)}},
		},
		{
			name: "part of a grapheme cluster at the end",
			w:    10, h: 1,
			input: "abe\u0301x",
			re:    `abe`,
			want:  []found{{"abe\u0301", uv.Pos(0, 0), uv.Pos(2, 0)}},
		},
		{
			name: "part of a grapheme cluster alone",
			w:    10, h: 1,
			input: "e\u0301",
			re:    `e`,
			want:  []found{{"e\u0301", uv.Pos(0, 0), uv.Pos(0, 0)}},
		},
		{
			name: "part of a grapheme cluster at the start",
			w:    10, h: 1,
			input: "xe\u0301y",
			re:    "\u0301y",
			want:  []found{{"e\u0301y", uv.Pos(1, 0), uv.Pos(2, 0)}},
		},
		{
			name: "part of a wide grapheme cluster",
			w:    10, h: 1,
			input: "a世\u0301b",
			re:    `a世`,
			want:  []found{{"a世\u0301", uv.Pos(0, 0), uv.Pos(2, 0)}},
		},
		{
			name: "padding of a wide character that did not fit",
			w:    5, h: 3,
			input: "abcd世e",
			re:    `d世e`,
			want:  []found{{"d世e", uv.Pos(3, 0), uv.Pos(2, 1)}},
		},
		{
			name: "padding of a wide character is not matched",
			w:    5, h: 3,
			input: "abcd世e",
			re:    `d +世`,
		},
		{
			name: "empty matches are skipped",
			w:    10, h: 2,
			input: "abc",
			re:    `b|x*`,
			want:  []found{{"b", uv.Pos(1, 0), uv.Pos(1, 0)}},
		},
		{
			name: "alternate screen excludes the scrollback",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\x1b[?1049h\x1b[Hxyz",
			re:    `[a-z]+`,
			want:  []found{{"xyz", uv.Pos(0, 0), uv.Pos(2, 0)}},
		},
		{
			name: "back on the main screen",
			w:    5, h: 2,
			input: "aaa\r\nbbb\r\nccc\x1b[?1049h\x1b[Hxyz\x1b[?1049l",
			re:    `a+`,
			want:  []found{{"aaa", uv.Pos(0, -1), uv.Pos(2, -1)}},
		},
		{
			name: "narrower joins what wrapped",
			w:    10, h: 3,
			input: "abcdefghijkl",
			nw:    5, nh: 3,
			re:   `defghi`,
			want: []found{{"defghi", uv.Pos(3, 0), uv.Pos(3, 1)}},
		},
		{
			name: "narrower moves text to the scrollback",
			w:    10, h: 2,
			input: "abcdefghijklmnopqrst",
			nw:    4, nh: 2,
			re:   `ghijklm`,
			want: []found{{"ghijklm", uv.Pos(2, -2), uv.Pos(0, 0)}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			e.WriteString(tc.input)
			if tc.nw > 0 {
				e.Resize(tc.nw, tc.nh)
			}
			got := e.Search(regexp.MustCompile(tc.re))
			if len(got) != len(tc.want) {
				t.Fatalf("want %d matches, got %v", len(tc.want), got)
			}
			if tc.want == nil && got != nil {
				t.Errorf("want nil, got %v", got)
			}
			for i, w := range tc.want {
				if got[i].Start != w.start || got[i].End != w.end {
					t.Errorf("match %d: want %v to %v, got %v to %v", i, w.start, w.end, got[i].Start, got[i].End)
				}
				if text := e.Text(got[i].Start, got[i].End); text != w.text {
					t.Errorf("match %d: want text %q, got %q", i, w.text, text)
				}
			}
		})
	}
}

func BenchmarkSearch(b *testing.B) {
	e := newTestTerminal(b, 80, 24)
	for i := range DefaultScrollbackSize + 24 {
		fmt.Fprintf(e, "line %d: the quick brown fox jumps over the lazy dog\r\n", i)
	}
	for _, pattern := range []string{`zebra`, `fox`} {
		re := regexp.MustCompile(pattern)
		b.Run(pattern, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e.Search(re)
			}
		})
	}
}
