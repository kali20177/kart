package cvt

import (
	"image/color"
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// OSC 8 wire format per https://gist.github.com/egmontkov/eb6100b9 is
// ESC ] 8 ; <params> ; <uri> ST. handleHyperlink must store the
// <params> segment in Link.Params and the <uri> segment in Link.URL.
// Prior to the fix in this commit the two were swapped: Link.URL
// received parts[1] (params) and Link.Params received parts[2] (uri),
// which produced visible-but-unclickable links once Buffer.Render()
// emitted them back out via ansi.SetHyperlink(URL, Params).
func TestHandleHyperlink_StoresURLAndParamsInCorrectFields(t *testing.T) {
	t.Parallel()

	t.Run("empty params, populated uri (common case)", func(t *testing.T) {
		t.Parallel()
		term := newTestTerminal(t, 80, 24)
		// Feed an OSC 8 open + a single character + OSC 8 close so the
		// open's Link metadata sticks on the cell.
		_, _ = term.Write([]byte("\x1b]8;;https://example.com/\x1b\\X\x1b]8;;\x1b\\"))
		cell := term.CellAt(0, 0)
		if cell == nil {
			t.Fatal("cell at (0,0) is nil")
		}
		if got, want := cell.Link.URL, "https://example.com/"; got != want {
			t.Errorf("Link.URL = %q, want %q", got, want)
		}
		if got, want := cell.Link.Params, ""; got != want {
			t.Errorf("Link.Params = %q, want %q", got, want)
		}
	})

	t.Run("populated params and uri", func(t *testing.T) {
		t.Parallel()
		term := newTestTerminal(t, 80, 24)
		_, _ = term.Write([]byte("\x1b]8;id=42:tag=demo;https://example.com/path?x=1\x1b\\X\x1b]8;;\x1b\\"))
		cell := term.CellAt(0, 0)
		if cell == nil {
			t.Fatal("cell at (0,0) is nil")
		}
		if got, want := cell.Link.URL, "https://example.com/path?x=1"; got != want {
			t.Errorf("Link.URL = %q, want %q", got, want)
		}
		if got, want := cell.Link.Params, "id=42:tag=demo"; got != want {
			t.Errorf("Link.Params = %q, want %q", got, want)
		}
	})
}

func TestHandleTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		title string
		icon  string
	}{
		{"OSC 0 plain", "\x1b]0;abc\x07", "abc", "abc"},
		{"OSC 0 semicolons", "\x1b]0;a;b;c\x07", "a;b;c", "a;b;c"},
		{"OSC 0 empty", "\x1b]0;\x07", "", ""},
		{"OSC 1 plain", "\x1b]1;abc\x07", "", "abc"},
		{"OSC 1 semicolons", "\x1b]1;a;b\x07", "", "a;b"},
		{"OSC 1 empty", "\x1b]1;\x07", "", ""},
		{"OSC 2 plain", "\x1b]2;abc\x07", "abc", ""},
		{"OSC 2 semicolons", "\x1b]2;a;b\x07", "a;b", ""},
		{"OSC 2 leading semicolon", "\x1b]2;;b\x07", ";b", ""},
		{"OSC 2 empty", "\x1b]2;\x07", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := newTestTerminal(t, 80, 24)
			var title, icon string
			term.SetCallbacks(Callbacks{
				Title:    func(s string) { title = s },
				IconName: func(s string) { icon = s },
			})
			_, _ = term.Write([]byte(tt.input))
			if title != tt.title {
				t.Errorf("title = %q, want %q", title, tt.title)
			}
			if icon != tt.icon {
				t.Errorf("icon name = %q, want %q", icon, tt.icon)
			}
		})
	}
}

func TestHandleWorkingDirectory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
		set   bool
	}{
		{"plain", "\x1b]7;file://host/tmp/a\x07", "file://host/tmp/a", true},
		{"semicolons", "\x1b]7;file://host/tmp/a;b;c\x07", "file://host/tmp/a;b;c", true},
		{"empty", "\x1b]7;\x07", "", true},
		{"no separator", "\x1b]7\x07", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := newTestTerminal(t, 80, 24)
			var got string
			var set bool
			term.SetCallbacks(Callbacks{
				WorkingDirectory: func(s string) { got, set = s, true },
			})
			_, _ = term.Write([]byte(tt.input))
			if got != tt.want || set != tt.set {
				t.Errorf("got (%q, %v), want (%q, %v)", got, set, tt.want, tt.set)
			}
		})
	}
}

func TestHandleHyperlinkPayloads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      string
		wantURL    string
		wantParams string
	}{
		{"semicolon in uri", "\x1b]8;;http://h/a;b\x07", "http://h/a;b", ""},
		{"params and semicolons in uri", "\x1b]8;id=x;http://h/a;b;c\x07", "http://h/a;b;c", "id=x"},
		{"multiple params", "\x1b]8;id=x:k=v;http://h/\x07", "http://h/", "id=x:k=v"},
		{"empty uri closes link", "\x1b]8;;\x07", "", ""},
		{"empty uri keeps params", "\x1b]8;id=x;\x07", "", "id=x"},
		{"missing uri is ignored", "\x1b]8;id=x\x07", "", ""},
		{"missing params is ignored", "\x1b]8\x07", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := newTestTerminal(t, 80, 24)
			_, _ = term.Write([]byte(tt.input + "X"))
			cell := term.CellAt(0, 0)
			if cell == nil {
				t.Fatal("cell at (0,0) is nil")
			}
			if cell.Link.URL != tt.wantURL {
				t.Errorf("Link.URL = %q, want %q", cell.Link.URL, tt.wantURL)
			}
			if cell.Link.Params != tt.wantParams {
				t.Errorf("Link.Params = %q, want %q", cell.Link.Params, tt.wantParams)
			}
		})
	}
}

func TestClipboardWrite(t *testing.T) {
	t.Parallel()

	type write struct {
		selection byte
		data      string
	}
	tests := []struct {
		name  string
		input string
		want  []write
	}{
		{"empty targets default to c", "\x1b]52;;Zm9v\x07", []write{{'c', "foo"}}},
		{"clipboard", "\x1b]52;c;Zm9v\x07", []write{{'c', "foo"}}},
		{"primary", "\x1b]52;p;Zm9v\x07", []write{{'p', "foo"}}},
		{"cut buffer", "\x1b]52;3;Zm9v\x07", []write{{'3', "foo"}}},
		{"first of multiple targets", "\x1b]52;ps;Zm9v\x07", []write{{'p', "foo"}}},
		{"skips invalid targets", "\x1b]52;xq;Zm9v\x07", []write{{'q', "foo"}}},
		{"only invalid targets default to c", "\x1b]52;xy;Zm9v\x07", []write{{'c', "foo"}}},
		{"ST terminator", "\x1b]52;c;Zm9v\x1b\\", []write{{'c', "foo"}}},
		{"binary data", "\x1b]52;c;AP8=\x07", []write{{'c', "\x00\xff"}}},
		{"clear", "\x1b]52;c;\x07", []write{{'c', ""}}},
		{"clear with empty targets", "\x1b]52;;\x07", []write{{'c', ""}}},
		{"invalid base64", "\x1b]52;c;Zm9v!\x07", nil},
		{"missing padding", "\x1b]52;c;Zm8\x07", nil},
		{"missing data field", "\x1b]52;c\x07", nil},
		{"extra field", "\x1b]52;c;Zm9v;Zm9v\x07", nil},
		{"set after invalid", "\x1b]52;c;!\x07\x1b]52;p;YmFy\x07", []write{{'p', "bar"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestTerminal(t, 10, 2)
			var got []write
			e.SetCallbacks(Callbacks{WriteClipboard: func(selection byte, data []byte) {
				got = append(got, write{selection, string(data)})
			}})
			_, _ = e.Write([]byte(tt.input))
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("write %d = %v, want %v", i, got[i], tt.want[i])
				}
			}
		})
	}

	t.Run("no callback", func(t *testing.T) {
		t.Parallel()
		e := newTestTerminal(t, 10, 2)
		_, _ = e.Write([]byte("\x1b]52;c;Zm9v\x07"))
	})
}

func TestClipboardQuery(t *testing.T) {
	t.Parallel()

	const da1 = "\x1b[?62;1;4;22;28c"
	tests := []struct {
		name string
		cb   func(selection byte) ([]byte, bool)
		in   string
		want string
	}{
		{"clipboard", func(byte) ([]byte, bool) { return []byte("foo"), true }, "\x1b]52;c;?\x07", "\x1b]52;c;Zm9v\x07"},
		{"empty targets default to c", func(byte) ([]byte, bool) { return []byte("foo"), true }, "\x1b]52;;?\x07", "\x1b]52;c;Zm9v\x07"},
		{"first of multiple targets", func(s byte) ([]byte, bool) { return []byte{s}, true }, "\x1b]52;sp;?\x07", "\x1b]52;s;cw==\x07"},
		{"ST terminator", func(byte) ([]byte, bool) { return []byte("foo"), true }, "\x1b]52;p;?\x1b\\", "\x1b]52;p;Zm9v\x07"},
		{"empty selection", func(byte) ([]byte, bool) { return nil, true }, "\x1b]52;c;?\x07", "\x1b]52;c;\x07"},
		{"unavailable selection", func(byte) ([]byte, bool) { return nil, false }, "\x1b]52;c;?\x07", ""},
		{"no read callback", nil, "\x1b]52;c;?\x07", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestTerminal(t, 10, 2)
			e.SetCallbacks(Callbacks{ReadClipboard: tt.cb})

			// The DA1 reply marks the end of the output, so a missing reply
			// does not block the test.
			want := tt.want + da1
			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(want)) }()
			_, _ = e.Write([]byte(tt.in + "\x1b[c"))
			if got := <-done; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestPrimaryDeviceAttributesClipboard(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		cb   Callbacks
		want string
	}{
		{"no clipboard", Callbacks{}, "\x1b[?62;1;4;22;28c"},
		{"clipboard", Callbacks{WriteClipboard: func(byte, []byte) {}}, "\x1b[?62;1;4;22;28;52c"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestTerminal(t, 10, 2)
			e.SetCallbacks(tt.cb)
			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()
			_, _ = e.Write([]byte("\x1b[c"))
			if got := <-done; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNotify(t *testing.T) {
	t.Parallel()

	type notification struct{ title, body string }

	tests := []struct {
		name  string
		input string
		want  []notification
	}{
		{"osc 9", "\x1b]9;Build done\x07", []notification{{"", "Build done"}}},
		{"osc 9 st", "\x1b]9;Build done\x1b\\", []notification{{"", "Build done"}}},
		{"osc 9 empty body", "\x1b]9;\x07", nil},
		{"osc 9 no body", "\x1b]9\x07", nil},
		{"osc 9 body with semicolons", "\x1b]9;a;b;c\x07", []notification{{"", "a;b;c"}}},
		{"osc 9 body starting with number", "\x1b]9;4 apples\x07", []notification{{"", "4 apples"}}},
		{"osc 9 body of only a number", "\x1b]9;42\x07", []notification{{"", "42"}}},
		{"osc 9 body with number after semicolon", "\x1b]9;hi;4;5\x07", []notification{{"", "hi;4;5"}}},
		{"conemu sleep", "\x1b]9;1;100\x07", nil},
		{"conemu message box", "\x1b]9;2;text\x07", nil},
		{"conemu cwd", "\x1b]9;9;/tmp\x07", nil},
		{"conemu wait for input", "\x1b]9;5\x07", nil},
		{"conemu prompt start", "\x1b]9;12\x07", nil},
		{"conemu progress without arguments", "\x1b]9;4\x07", nil},
		{"number after the conemu commands", "\x1b]9;13;x\x07", []notification{{"", "13;x"}}},
		{"number like a conemu command", "\x1b]9;99;x\x07", []notification{{"", "99;x"}}},
		{"osc 777", "\x1b]777;notify;Title;Body\x07", []notification{{"Title", "Body"}}},
		{"osc 777 st", "\x1b]777;notify;Title;Body\x1b\\", []notification{{"Title", "Body"}}},
		{"osc 777 body with semicolons", "\x1b]777;notify;T;a;b;c\x07", []notification{{"T", "a;b;c"}}},
		{"osc 777 empty body", "\x1b]777;notify;Title;\x07", []notification{{"Title", ""}}},
		{"osc 777 empty title", "\x1b]777;notify;;Body\x07", []notification{{"", "Body"}}},
		{"osc 777 no body", "\x1b]777;notify;Title\x07", []notification{{"Title", ""}}},
		{"osc 777 no title", "\x1b]777;notify\x07", nil},
		{"osc 777 empty", "\x1b]777;notify;;\x07", nil},
		{"osc 777 other subcommand", "\x1b]777;precmd\x07", nil},
		{"osc 777 other subcommand with args", "\x1b]777;preexec;ls\x07", nil},
		{"multiple", "\x1b]9;one\x07\x1b]777;notify;t;two\x07", []notification{{"", "one"}, {"t", "two"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []notification
			term := newTestTerminal(t, 80, 24)
			term.SetCallbacks(Callbacks{Notify: func(title, body string) {
				got = append(got, notification{title, body})
			}})
			_, _ = term.Write([]byte(tt.input))
			if !slices.Equal(got, tt.want) {
				t.Errorf("notifications = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProgress(t *testing.T) {
	t.Parallel()

	type report struct{ state, progress int }

	tests := []struct {
		name  string
		input string
		want  []report
	}{
		{"remove", "\x1b]9;4;0\x07", []report{{0, -1}}},
		{"remove with progress", "\x1b]9;4;0;50\x07", []report{{0, 50}}},
		{"normal", "\x1b]9;4;1;42\x07", []report{{1, 42}}},
		{"normal st", "\x1b]9;4;1;42\x1b\\", []report{{1, 42}}},
		{"normal zero", "\x1b]9;4;1;0\x07", []report{{1, 0}}},
		{"normal full", "\x1b]9;4;1;100\x07", []report{{1, 100}}},
		{"normal missing progress", "\x1b]9;4;1\x07", []report{{1, -1}}},
		{"normal empty progress", "\x1b]9;4;1;\x07", nil},
		{"normal invalid progress", "\x1b]9;4;1;abc\x07", nil},
		{"normal extra argument", "\x1b]9;4;1;50;x\x07", nil},
		{"normal progress over 100", "\x1b]9;4;1;150\x07", []report{{1, 100}}},
		{"normal negative progress", "\x1b]9;4;1;-5\x07", []report{{1, 0}}},
		{"error", "\x1b]9;4;2;70\x07", []report{{2, 70}}},
		{"indeterminate", "\x1b]9;4;3\x07", []report{{3, -1}}},
		{"warning", "\x1b]9;4;4;30\x07", []report{{4, 30}}},
		{"warning keeps progress", "\x1b]9;4;4\x07", []report{{4, -1}}},
		{"unknown state", "\x1b]9;4;5;10\x07", nil},
		{"negative state", "\x1b]9;4;-1;10\x07", nil},
		{"invalid state", "\x1b]9;4;x;10\x07", nil},
		{"missing state", "\x1b]9;4;\x07", nil},
		{"multiple", "\x1b]9;4;1;10\x07\x1b]9;4;0\x07", []report{{1, 10}, {0, -1}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []report
			notified := false
			term := newTestTerminal(t, 80, 24)
			term.SetCallbacks(Callbacks{
				Notify: func(string, string) { notified = true },
				Progress: func(state, progress int) {
					got = append(got, report{state, progress})
				},
			})
			_, _ = term.Write([]byte(tt.input))
			if !slices.Equal(got, tt.want) {
				t.Errorf("progress = %v, want %v", got, tt.want)
			}
			if notified {
				t.Error("progress report must not be a notification")
			}
		})
	}
}

func TestNotifyNilCallbacks(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"\x1b]9;body\x07",
		"\x1b]777;notify;title;body\x07",
		"\x1b]9;4;1;50\x07",
	} {
		term := newTestTerminal(t, 80, 24)
		if _, err := term.Write([]byte(input + "ok")); err != nil {
			t.Fatalf("Write(%q) error: %v", input, err)
		}
		if got := term.CellAt(0, 0); got == nil || got.Content != "o" {
			t.Errorf("Write(%q): cell (0,0) = %v, want %q", input, got, "o")
		}
	}
}

func TestOscPalette(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xff, A: 0xff}
	green := color.RGBA{G: 0xff, A: 0xff}
	blue := color.RGBA{B: 0xff, A: 0xff}

	tests := []struct {
		name  string
		input string
		reply string
		want  map[int]color.Color
	}{
		{"set one", "\x1b]4;1;rgb:ff/00/00\x07", "", map[int]color.Color{1: red}},
		{"set hex", "\x1b]4;1;#ff0000\x1b\\", "", map[int]color.Color{1: red}},
		{"set several", "\x1b]4;1;#ff0000;2;#00ff00;255;#0000ff\x07", "", map[int]color.Color{1: red, 2: green, 255: blue}},
		{"query default", "\x1b]4;1;?\x07", "\x1b]4;1;rgb:8080/0000/0000\x07", map[int]color.Color{1: ansi.IndexedColor(1)}},
		{"query set entry", "\x1b]4;1;#ff0000\x07\x1b]4;1;?\x07", "\x1b]4;1;rgb:ffff/0000/0000\x07", map[int]color.Color{1: red}},
		{
			"query several",
			"\x1b]4;1;#ff0000\x07\x1b]4;1;?;2;?\x07",
			"\x1b]4;1;rgb:ffff/0000/0000\x07\x1b]4;2;rgb:0000/8080/0000\x07",
			map[int]color.Color{1: red},
		},
		{
			"set and query",
			"\x1b]4;1;#ff0000;2;?;3;#0000ff;1;?\x07",
			"\x1b]4;2;rgb:0000/8080/0000\x07\x1b]4;1;rgb:ffff/0000/0000\x07",
			map[int]color.Color{1: red, 3: blue},
		},
		{
			"stop at a bad spec",
			"\x1b]4;1;#ff0000;2;bogus;3;#0000ff\x07",
			"",
			map[int]color.Color{1: red, 2: ansi.IndexedColor(2), 3: ansi.IndexedColor(3)},
		},
		{
			"stop at a bad index",
			"\x1b]4;1;#ff0000;256;#00ff00;2;#00ff00\x07\x1b]4;-1;#0000ff;3;#0000ff\x07\x1b]4;x;#0000ff;4;#0000ff\x07",
			"",
			map[int]color.Color{1: red, 2: ansi.IndexedColor(2), 3: ansi.IndexedColor(3), 4: ansi.IndexedColor(4)},
		},
		{
			"stop at a bad query index",
			"\x1b]4;1;?;256;?;2;?\x07",
			"\x1b]4;1;rgb:8080/0000/0000\x07",
			nil,
		},
		{"index without spec", "\x1b]4;1;#ff0000;2\x07", "", map[int]color.Color{1: red, 2: ansi.IndexedColor(2)}},
		{"reset one", "\x1b]4;1;#ff0000;2;#00ff00\x07\x1b]104;1\x07", "", map[int]color.Color{1: ansi.IndexedColor(1), 2: green}},
		{
			"reset several",
			"\x1b]4;1;#ff0000;2;#00ff00;3;#0000ff\x07\x1b]104;1;999;3;x;2\x07",
			"",
			map[int]color.Color{1: ansi.IndexedColor(1), 2: green, 3: ansi.IndexedColor(3)},
		},
		{
			"reset all",
			"\x1b]4;1;#ff0000;2;#00ff00;255;#0000ff\x07\x1b]104\x07",
			"",
			map[int]color.Color{1: ansi.IndexedColor(1), 2: ansi.IndexedColor(2), 255: ansi.IndexedColor(255)},
		},
		{"reset all with separator", "\x1b]4;1;#ff0000\x07\x1b]104;\x07", "", map[int]color.Color{1: ansi.IndexedColor(1)}},
	}

	// A final query ends every case so that a stray reply shows up before its
	// reply instead of blocking the write.
	const end, endReply = "\x1b]4;0;?\x07", "\x1b]4;0;rgb:0000/0000/0000\x07"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newTestTerminal(t, 10, 2)
			done := make(chan struct{})
			go func() {
				defer close(done)
				e.WriteString(tt.input + end)
			}()
			want := tt.reply + endReply
			if got := readInputs(t, e, len(want)); got != want {
				t.Fatalf("reply = %q, want %q", got, want)
			}
			<-done
			for i, want := range tt.want {
				if got := e.IndexedColor(i); !sameColor(got, want) {
					t.Errorf("IndexedColor(%d) = %v, want %v", i, got, want)
				}
			}
		})
	}
}

// TestOscPaletteHostColors verifies that the colors programs set win over the
// ones the host set, and that resetting them brings back the host's.
func TestOscPaletteHostColors(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xff, A: 0xff}
	host := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}
	for _, reset := range []string{"\x1b]104;1\x07", "\x1b]104\x07", "\x1bc"} {
		e := newTestTerminal(t, 10, 2)
		e.SetIndexedColor(1, color.White)
		e.WriteString("\x1b]4;1;#ff0000\x07")
		e.SetIndexedColor(1, host)
		if got := e.IndexedColor(1); !sameColor(got, red) {
			t.Errorf("%q: IndexedColor(1) before the reset = %v, want %v", reset, got, red)
		}
		e.WriteString(reset)
		if got := e.IndexedColor(1); !sameColor(got, host) {
			t.Errorf("%q: IndexedColor(1) after the reset = %v, want %v", reset, got, host)
		}
	}
}

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
