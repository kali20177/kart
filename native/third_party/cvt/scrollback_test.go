package cvt

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestScrollback(t *testing.T) {
	t.Run("basic push and len", func(t *testing.T) {
		sb := NewScrollback(100)
		if sb.Len() != 0 {
			t.Errorf("expected len 0, got %d", sb.Len())
		}
		if sb.MaxLines() != 100 {
			t.Errorf("expected max 100, got %d", sb.MaxLines())
		}
	})

	t.Run("scrollback in emulator", func(t *testing.T) {
		// Create a small terminal
		e := NewEmulator(10, 5)

		// Fill the screen with numbered lines and force scrolling
		for i := 0; i < 10; i++ {
			e.WriteString("\r\n") // Scroll up
		}

		// Check scrollback has captured some lines
		sbLen := e.ScrollbackLen()
		t.Logf("scrollback length after 10 newlines: %d", sbLen)

		if sbLen == 0 {
			t.Error("expected scrollback to have captured lines, got 0")
		}
	})

	t.Run("scrollback with content", func(t *testing.T) {
		e := NewEmulator(20, 5)

		// Write content that will scroll
		for i := 0; i < 10; i++ {
			e.WriteString("line\r\n")
		}

		// Verify scrollback captured the scrolled content
		sb := e.Scrollback()
		if sb == nil {
			t.Fatal("scrollback is nil")
		}

		// Should have captured lines (at least 5, since screen is 5 tall and we wrote 10 lines)
		if sb.Len() < 5 {
			t.Errorf("expected at least 5 lines in scrollback, got %d", sb.Len())
		}
	})

	t.Run("scrollback max lines", func(t *testing.T) {
		sb := NewScrollback(5)

		// Push more lines than max
		for i := 0; i < 10; i++ {
			sb.Push(nil)
		}

		if sb.Len() != 5 {
			t.Errorf("expected len 5 after overflow, got %d", sb.Len())
		}
	})

	t.Run("clear scrollback", func(t *testing.T) {
		e := NewEmulator(20, 5)

		// Write content that will scroll
		for i := 0; i < 10; i++ {
			e.WriteString("line\r\n")
		}

		// Verify we have scrollback
		if e.ScrollbackLen() == 0 {
			t.Error("expected scrollback before clear")
		}

		// Clear it
		e.ClearScrollback()

		if e.ScrollbackLen() != 0 {
			t.Errorf("expected empty scrollback after clear, got %d", e.ScrollbackLen())
		}
	})

	t.Run("alt screen does not have scrollback", func(t *testing.T) {
		e := NewEmulator(20, 5)

		// Write some content to main screen
		for i := 0; i < 10; i++ {
			e.WriteString("line\r\n")
		}

		mainScrollbackLen := e.ScrollbackLen()
		if mainScrollbackLen == 0 {
			t.Error("expected scrollback on main screen")
		}

		// Enter alt screen
		e.WriteString("\x1b[?1049h") // DECSET alt screen

		// Scrollback should still be from main screen
		if e.ScrollbackLen() != mainScrollbackLen {
			t.Errorf("expected scrollback len %d in alt screen, got %d",
				mainScrollbackLen, e.ScrollbackLen())
		}

		// Write to alt screen - should not affect main scrollback
		for i := 0; i < 10; i++ {
			e.WriteString("alt\r\n")
		}

		// Main screen scrollback should be unchanged
		if e.ScrollbackLen() != mainScrollbackLen {
			t.Errorf("expected scrollback len %d after alt screen writes, got %d",
				mainScrollbackLen, e.ScrollbackLen())
		}

		if sb := e.scrs[1].Scrollback(); sb != nil {
			t.Errorf("expected alt screen to have no scrollback, got %d lines", sb.Len())
		}
	})

	t.Run("ED 2 saves to scrollback", func(t *testing.T) {
		e := NewEmulator(20, 5)

		// Write some content (not enough to scroll)
		e.WriteString("line 1\r\n")
		e.WriteString("line 2\r\n")
		e.WriteString("line 3\r\n")

		// Should have no scrollback yet (didn't scroll)
		initialLen := e.ScrollbackLen()

		// Clear screen with ED 2 (ESC[2J)
		e.WriteString("\x1b[2J")

		// Should have saved lines to scrollback
		newLen := e.ScrollbackLen()
		if newLen <= initialLen {
			t.Errorf("expected scrollback to grow after ED 2, was %d now %d", initialLen, newLen)
		}
		t.Logf("scrollback after ED 2: %d lines", newLen)
	})

	t.Run("ED 3 clears only scrollback", func(t *testing.T) {
		e := NewEmulator(10, 3)
		e.WriteString("\x1b[1mone\r\ntwo\r\nthree\r\nfour\r\nfive")
		if e.ScrollbackLen() == 0 {
			t.Fatal("expected scrollback before ED 3")
		}
		want := e.Render()
		pos := e.CursorPosition()

		e.WriteString("\x1b[3J")

		if n := e.ScrollbackLen(); n != 0 {
			t.Errorf("expected empty scrollback after ED 3, got %d", n)
		}
		if got := e.Render(); got != want {
			t.Errorf("screen changed by ED 3:\n got %q\nwant %q", got, want)
		}
		if got := e.CursorPosition(); got != pos {
			t.Errorf("cursor = %v, want %v", got, pos)
		}
		e.WriteString("x")
		if c := e.CellAt(pos.X, pos.Y); c == nil || c.Style.Attrs&uv.AttrBold == 0 {
			t.Errorf("pen not preserved by ED 3, cell = %+v", c)
		}
	})

	t.Run("ED 3 on alt screen clears main scrollback", func(t *testing.T) {
		e := NewEmulator(10, 3)
		e.WriteString("one\r\ntwo\r\nthree\r\nfour\r\nfive")
		main := e.Render()
		e.WriteString("\x1b[?1049hALT")
		alt := e.Render()

		e.WriteString("\x1b[3J")

		if n := e.ScrollbackLen(); n != 0 {
			t.Errorf("expected empty scrollback after ED 3, got %d", n)
		}
		if got := e.Render(); got != alt {
			t.Errorf("alt screen changed by ED 3:\n got %q\nwant %q", got, alt)
		}
		e.WriteString("\x1b[?1049l")
		if got := e.Render(); got != main {
			t.Errorf("main screen changed by ED 3:\n got %q\nwant %q", got, main)
		}
	})

	t.Run("ED 3 does not feed the sink", func(t *testing.T) {
		e := NewEmulator(10, 3)
		e.WriteString("one\r\ntwo\r\nthree\r\nfour\r\nfive")
		n := 0
		e.Scrollback().SetSink(func(uv.Line) { n++ })

		e.WriteString("\x1b[3J")

		if n != 0 {
			t.Errorf("sink got %d lines from ED 3, want 0", n)
		}
	})
}

func TestScrollbackScrollRegion(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"scroll in a region at the top", "a\r\nb\r\nc\r\nd\r\ne\x1b[1;4r\x1b[4;1H\n", 1},
		{"scroll in a region below the top", "a\r\nb\r\nc\r\nd\r\ne\x1b[2;4r\x1b[4;1H\n", 0},
		{"scroll up in a region below the top", "a\r\nb\r\nc\r\nd\r\ne\x1b[2;4r\x1b[S", 0},
		{"delete line at the top", "a\r\nb\x1b[1;1H\x1b[M", 1},
		{"delete line at the top of a region below the top", "a\r\nb\r\nc\x1b[2;4r\x1b[2;1H\x1b[M", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEmulator(10, 5)
			_, _ = e.WriteString(tt.input)
			if got := e.ScrollbackLen(); got != tt.want {
				t.Errorf("ScrollbackLen() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestScrollbackSink(t *testing.T) {
	e := NewEmulator(10, 3)

	var got []string
	e.Scrollback().SetSink(func(l uv.Line) { got = append(got, l.String()) })

	e.WriteString("one\r\ntwo\r\nthree\r\nfour\r\nfive")

	if want := []string{"one", "two"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("sink got %q, want %q", got, want)
	}

	if n := e.ScrollbackLen(); n != 0 {
		t.Fatalf("a sink's lines are not kept, got %d", n)
	}
}

// BenchmarkScrollOff writes colored lines that scroll off a 120x40 screen,
// each kept by the scrollback or handed to a sink.
func BenchmarkScrollOff(b *testing.B) {
	line := strings.Repeat("\x1b[33mword\x1b[1m bold\x1b[0m ", 8) + "\r\n"
	for _, sink := range []bool{false, true} {
		b.Run(map[bool]string{false: "scrollback", true: "sink"}[sink], func(b *testing.B) {
			e := NewEmulator(120, 40)
			if sink {
				e.Scrollback().SetSink(func(uv.Line) {})
			}

			b.ReportAllocs()
			for b.Loop() {
				e.WriteString(line)
				e.Scrollback().Clear()
			}
		})
	}
}
