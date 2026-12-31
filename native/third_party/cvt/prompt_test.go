package cvt

import (
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// mark returns the OSC 133 sequence that sends the given mark and parameters.
func mark(params ...string) string {
	return ansi.FinalTerm(params...)
}

func TestSemanticPromptCallback(t *testing.T) {
	type call struct {
		mark     PromptMark
		exitCode int
	}
	tests := []struct {
		name  string
		input string
		want  []call
	}{
		{"prompt start", mark("A"), []call{{PromptStart, -1}}},
		{"command start", mark("B"), []call{{CommandStart, -1}}},
		{"output start", mark("C"), []call{{OutputStart, -1}}},
		{"command end", mark("D"), []call{{CommandEnd, -1}}},
		{"command end with a status", mark("D", "0"), []call{{CommandEnd, 0}}},
		{"command end with a failure", mark("D", "130"), []call{{CommandEnd, 130}}},
		{"command end with a bad status", mark("D", "abc"), []call{{CommandEnd, -1}}},
		{"command end with an empty status", mark("D", ""), []call{{CommandEnd, -1}}},
		{"command end with an option instead of a status", mark("D", "aid=1"), []call{{CommandEnd, -1}}},
		{"command end with a status and options", mark("D", "2", "aid=1"), []call{{CommandEnd, 2}}},
		{"options are ignored", mark("A", "aid=1", "cl=m", "k=s"), []call{{PromptStart, -1}}},
		{"status of other marks is ignored", mark("C", "7"), []call{{OutputStart, -1}}},
		{"unknown marks are ignored", mark("Z") + mark("L") + mark("a") + mark("AB") + mark("") + "\x1b]133\x07", nil},
		{
			"a session",
			mark("A") + "$ " + mark("B") + "ls\r\n" + mark("C") + "out\r\n" + mark("D", "1") + mark("A"),
			[]call{{PromptStart, -1}, {CommandStart, -1}, {OutputStart, -1}, {CommandEnd, 1}, {PromptStart, -1}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			var got []call
			e.SetCallbacks(Callbacks{SemanticPrompt: func(m PromptMark, code int) {
				got = append(got, call{m, code})
			}})
			_, _ = e.WriteString(tc.input)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("calls = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSemanticPromptNoCallback(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	_, _ = e.WriteString(mark("A") + "$ " + mark("D", "0"))
	if got, want := e.Marks(PromptStart), []int{0}; !slices.Equal(got, want) {
		t.Fatalf("marks = %v, want %v", got, want)
	}
	if got := e.scr.cur.Position; got.X != 2 || got.Y != 0 {
		t.Fatalf("cursor moved to %v", got)
	}
}

func TestMarks(t *testing.T) {
	const (
		il = "\x1b[L"
		dl = "\x1b[M"
	)
	tests := []struct {
		name       string
		w, h       int
		scrollback int // The size of the scrollback, if not the default.
		input      string
		resize     [2]int // The size to resize to, if any.
		mark       PromptMark
		want       []int
	}{
		{"none", 10, 5, 0, "a\r\nb", [2]int{}, PromptStart, nil},
		{"on the screen", 10, 5, 0, mark("A") + "$ \r\nout\r\n" + mark("A") + "$ ", [2]int{}, PromptStart, []int{0, 2}},
		{"each kind of its own", 10, 5, 0, mark("A") + "p" + mark("B") + "c\r\n" + mark("C") + "o\r\n" + mark("D", "0"), [2]int{}, OutputStart, []int{1}},
		{"command end", 10, 5, 0, mark("A") + "p" + mark("B") + "c\r\n" + mark("C") + "o\r\n" + mark("D", "0"), [2]int{}, CommandEnd, []int{2}},
		{"kinds share a row", 10, 5, 0, mark("A") + "p" + mark("B"), [2]int{}, CommandStart, []int{0}},
		{"once in a row", 10, 5, 0, mark("A") + "p" + mark("A") + mark("A"), [2]int{}, PromptStart, []int{0}},
		{"options are ignored", 10, 5, 0, mark("A", "aid=1", "cl=m"), [2]int{}, PromptStart, []int{0}},
		{"unknown marks are ignored", 10, 5, 0, mark("Z") + mark("N") + mark("L"), [2]int{}, PromptStart, nil},
		{"not a mark", 10, 5, 0, mark("A"), [2]int{}, 'Z', nil},
		{"no rows", 10, 0, 0, mark("A"), [2]int{}, PromptStart, nil},
		{"erase above with no rows", 10, 0, 0, "\x1b[1J", [2]int{}, PromptStart, nil},

		{"scrolled into the scrollback", 10, 3, 0, mark("A") + "1\r\n2\r\n3\r\n", [2]int{}, PromptStart, []int{-1}},
		{"newest is -1", 10, 3, 0, mark("A") + "1\r\n2\r\n3\r\n4\r\n" + mark("A") + "5\r\n6\r\n7\r\n8", [2]int{}, PromptStart, []int{-5, -1}},
		{"scrollback before screen", 10, 3, 0, mark("A") + "1\r\n2\r\n3\r\n" + mark("A") + "4", [2]int{}, PromptStart, []int{-1, 2}},
		{"dropped from a full scrollback", 10, 2, 1, mark("A") + "1\r\n2\r\n3\r\n", [2]int{}, PromptStart, nil},
		{"kept in a full scrollback", 10, 2, 3, mark("A") + "1\r\n2\r\n3\r\n4\r\n", [2]int{}, PromptStart, []int{-3}},
		{"kept in a scrollback that went around", 10, 2, 3, "1\r\n2\r\n3\r\n" + mark("A") + "4\r\n5\r\n6\r\n", [2]int{}, PromptStart, []int{-2}},
		{"dropped while the others stay", 10, 2, 1, mark("A") + "1\r\n2\r\n" + mark("A") + "3\r\n", [2]int{}, PromptStart, []int{0}},

		{"insert line moves down", 10, 4, 0, "a\r\n" + mark("A") + "b\r\nc\x1b[2;1H" + il, [2]int{}, PromptStart, []int{2}},
		{"insert line pushes off the bottom", 10, 3, 0, "\r\n\r\n" + mark("A") + "c\x1b[1;1H" + il, [2]int{}, PromptStart, nil},
		{"insert line is not marked", 10, 4, 0, mark("A") + "a\r\nb\x1b[1;1H" + il, [2]int{}, PromptStart, []int{1}},
		{"delete line moves up", 10, 4, 0, "a\r\nb\r\n" + mark("A") + "c\x1b[1;1H" + dl, [2]int{}, PromptStart, []int{1}},
		{"delete line of the mark", 10, 4, 0, "a\r\n" + mark("A") + "b\r\nc\x1b[2;1H" + dl, [2]int{}, PromptStart, nil},
		{"delete line at the top to the scrollback", 10, 4, 0, mark("A") + "a\r\nb\x1b[1;1H" + dl, [2]int{}, PromptStart, []int{-1}},
		{"scroll region moves its lines", 10, 5, 0, mark("A") + "a\r\nb\r\n" + mark("B") + "c\r\nd\r\ne\x1b[2;4r\x1b[4;1H\n", [2]int{}, CommandStart, []int{1}},
		{"scroll region leaves the others", 10, 5, 0, mark("A") + "a\r\nb\r\nc\r\nd\r\ne\x1b[2;4r\x1b[4;1H\n", [2]int{}, PromptStart, []int{0}},
		{"scroll region moves its bottom row", 10, 5, 0, "a\r\nb\r\nc\r\nd" + mark("A") + "\x1b[2;4r\x1b[4;1H\n", [2]int{}, PromptStart, []int{2}},
		{"reverse index", 10, 3, 0, mark("A") + "a\x1bM", [2]int{}, PromptStart, []int{1}},

		{"erase below", 10, 3, 0, mark("A") + "a\r\n" + mark("A") + "b\r\n" + mark("A") + "c\x1b[2;1H\x1b[J", [2]int{}, PromptStart, []int{0, 1}},
		{"erase above", 10, 3, 0, mark("A") + "a\r\n" + mark("A") + "b\r\n" + mark("A") + "c\x1b[2;1H\x1b[1J", [2]int{}, PromptStart, []int{1, 2}},
		{"erase screen goes with the lines", 10, 4, 0, mark("A") + "a\r\nb\r\n" + mark("A") + "c\x1b[2J", [2]int{}, PromptStart, []int{-3, -1}},
		{"erase blank rows", 10, 4, 0, mark("A") + "\x1b[2J", [2]int{}, PromptStart, nil},
		{"erase saved lines", 10, 2, 0, mark("A") + "1\r\n2\r\n3" + mark("A") + "\x1b[3J", [2]int{}, PromptStart, []int{1}},
		{"full reset", 10, 3, 0, mark("A") + "a\r\n" + mark("B") + "b\x1bc", [2]int{}, PromptStart, nil},
		{"erase line", 10, 3, 0, mark("A") + "$ prompt\x1b[2K", [2]int{}, PromptStart, []int{0}},
		{"erase line from the start", 10, 3, 0, mark("A") + "$ prompt\r\x1b[K", [2]int{}, PromptStart, []int{0}},
		{"erase line to the cursor", 10, 3, 0, mark("A") + "$ prompt\x1b[1K", [2]int{}, PromptStart, []int{0}},
		{"erase line to the end", 10, 3, 0, mark("A") + "$ prompt\x1b[3G\x1b[K", [2]int{}, PromptStart, []int{0}},
		{"erase characters", 10, 3, 0, mark("A") + "$ prompt\r\x1b[10X", [2]int{}, PromptStart, []int{0}},
		{"redrawn prompt", 10, 3, 0, mark("A") + "$ ls\r\x1b[2K" + mark("A") + "$ ", [2]int{}, PromptStart, []int{0}},

		{"reflow narrower keeps the first row", 10, 3, 0, mark("A") + "abcdefghijkl", [2]int{5, 3}, PromptStart, []int{0}},
		{"reflow narrower to the scrollback", 10, 3, 0, mark("A") + "abcdefghijklmnopqrst\r\nxy", [2]int{5, 3}, PromptStart, []int{-2}},
		{"reflow does not mark the other rows", 10, 4, 0, "ab\r\n" + mark("A") + "cdefghijklmn", [2]int{5, 4}, PromptStart, []int{1}},
		{"reflow wider moves up to the first row", 5, 4, 0, "abcdefghij" + mark("B"), [2]int{10, 4}, CommandStart, []int{0}},
		{"reflow joins the marks", 5, 4, 0, mark("A") + "abcdefghijkl" + mark("C"), [2]int{20, 4}, PromptStart, []int{0}},
		{"reflow joins the marks of the others", 5, 4, 0, mark("A") + "abcdefghijkl" + mark("C"), [2]int{20, 4}, OutputStart, []int{0}},
		{"reflow of the scrollback", 5, 2, 0, mark("A") + "abcdefghij" + mark("B") + "\r\nx\r\ny\r\nz", [2]int{10, 2}, PromptStart, []int{-2}},
		{"reflow of the scrollback joins the marks", 5, 2, 0, mark("A") + "abcdefghij" + mark("B") + "\r\nx\r\ny\r\nz", [2]int{10, 2}, CommandStart, []int{-2}},
		{"reflow taller brings it back", 10, 2, 0, mark("A") + "1\r\n2\r\n3", [2]int{10, 3}, PromptStart, []int{0}},
		{"reflow shorter", 10, 3, 0, mark("A") + "1\r\n2\r\n3", [2]int{10, 2}, PromptStart, []int{-1}},
		{"reflow drops what does not fit", 10, 3, 1, mark("A") + "abcdefghijkl\r\nx\r\ny", [2]int{5, 3}, PromptStart, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, tc.w, tc.h)
			if tc.scrollback > 0 {
				e.SetScrollbackSize(tc.scrollback)
			}
			_, _ = e.WriteString(tc.input)
			if tc.resize != [2]int{} {
				e.Resize(tc.resize[0], tc.resize[1])
			}
			if got := e.Marks(tc.mark); !slices.Equal(got, tc.want) {
				t.Fatalf("marks = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMarksAltScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 2)
	steps := []struct {
		name  string
		input string
		mark  PromptMark
		want  []int
	}{
		{"main screen", mark("A") + "1\r\n2\r\n3", PromptStart, []int{-1}},
		{"alternate screen starts without", "\x1b[?1049h", PromptStart, nil},
		{"alternate screen marks", mark("B") + "x", CommandStart, []int{0}},
		{"main marks are kept", "", PromptStart, nil},
		{"back to the main screen", "\x1b[?1049l", PromptStart, []int{-1}},
		{"main screen has not got the others", "", CommandStart, nil},
		{"alternate screen again starts clean", "\x1b[?1049h", CommandStart, nil},
		{"and keeps marks of its own", mark("C"), OutputStart, []int{0}},
		{"main screen again", "\x1b[?1049l", OutputStart, nil},
	}
	for _, st := range steps {
		_, _ = e.WriteString(st.input)
		if got := e.Marks(st.mark); !slices.Equal(got, st.want) {
			t.Fatalf("%s: marks = %v, want %v", st.name, got, st.want)
		}
	}
}
