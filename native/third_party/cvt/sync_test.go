package cvt

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

const (
	frameA = "\x1b[2J\x1b[HAAAA\x1b[?25l"
	frameB = "\x1b[2J\x1b[HBBBB\x1b[2;3H\x1b[?25h\x1b[6 q"
)

// TestSynchronizedOutput verifies that the getters keep showing the frame
// drawn before synchronized output was set until something ends it.
func TestSynchronizedOutput(t *testing.T) {
	type state struct {
		cell   string
		pos    uv.Position
		hidden bool
		style  CursorStyle
	}
	a := state{"A", uv.Pos(4, 0), true, CursorBlock}
	b := state{"B", uv.Pos(2, 1), false, CursorBar}

	tests := []struct {
		name string
		end  func(e *Emulator)
		want state
	}{
		{"still set", func(*Emulator) {}, a},
		{"reset", func(e *Emulator) { e.WriteString("\x1b[?2026l") }, b},
		{"resize", func(e *Emulator) { e.Resize(10, 3) }, b},
		{"RIS", func(e *Emulator) { e.WriteString("\x1bc") }, state{" ", uv.Pos(0, 0), false, CursorBlock}},
		{"timeout", func(e *Emulator) { e.syncStart = time.Now().Add(-2 * time.Second) }, b},
		{"just before timeout", func(e *Emulator) { e.syncStart = time.Now().Add(-SyncTimeout / 2) }, a},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 4)
			e.WriteString(frameA)
			e.WriteString("\x1b[?2026h")
			e.WriteString(frameB)

			if got := e.Render(); !strings.Contains(got, "AAAA") || strings.Contains(got, "BBBB") {
				t.Fatalf("Render during sync = %q, want frame A", got)
			}
			if got := e.String(); !strings.HasPrefix(got, "AAAA") {
				t.Fatalf("String during sync = %q, want frame A", got)
			}
			scr := uv.NewScreenBuffer(10, 4)
			e.Draw(scr, scr.Bounds())
			if got := scr.Render(); !strings.Contains(got, "AAAA") || strings.Contains(got, "BBBB") {
				t.Fatalf("Draw during sync = %q, want frame A", got)
			}

			tc.end(e)

			style, _ := e.CursorStyle()
			got := state{e.CellAt(0, 0).Content, e.CursorPosition(), e.CursorHidden(), style}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestSynchronizedOutputSetAgain verifies that setting the mode again keeps
// the frame held back, and takes a new snapshot once that has timed out.
func TestSynchronizedOutputSetAgain(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.WriteString(frameA + "\x1b[?2026h\x1b[2J\x1b[HBB\x1b[?2026h" + frameB)
	if c := e.CellAt(0, 0); c == nil || c.Content != "A" {
		t.Fatalf("CellAt(0, 0) = %v, want A from the first snapshot", c)
	}
	e.syncStart = time.Now().Add(-2 * time.Second)

	e.WriteString("\x1b[?2026h" + frameA)
	if c := e.CellAt(0, 0); c == nil || c.Content != "B" {
		t.Fatalf("CellAt(0, 0) = %v, want B from the new snapshot", c)
	}
}

// TestSynchronizedOutputAltScreen verifies that switching screens does not end
// synchronized output.
func TestSynchronizedOutputAltScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.WriteString(frameA + "\x1b[?2026h\x1b[?1049hALT")

	if !e.IsAltScreen() {
		t.Fatal("IsAltScreen should report the live screen")
	}
	if c := e.CellAt(0, 0); c == nil || c.Content != "A" {
		t.Fatalf("CellAt(0, 0) = %v, want A from the main screen", c)
	}

	e.WriteString("\x1b[?2026l")
	if got := e.String(); !strings.HasPrefix(got, "ALT") {
		t.Fatalf("String = %q, want ALT", got)
	}
}

// TestSynchronizedOutputImages verifies that the images are held back with
// the screen.
func TestSynchronizedOutputImages(t *testing.T) {
	const img = "\x1b_Ga=T,f=24,s=1,v=1;AAAA\x1b\\"
	e := newTestTerminal(t, 10, 4)
	e.WriteString("a\r\nb\r\n" + img + "\x1b[?2026h\r\n\r\n\r\n" + img)

	if got := e.Images(); len(got) != 1 || got[0].Bounds != uv.Rect(0, 2, 1, 1) {
		t.Fatalf("Images() = %v, want the one at row 2", got)
	}
	e.WriteString("\x1b[?2026l")
	if got := e.Images(); len(got) != 2 || got[0].Bounds != uv.Rect(0, 0, 1, 1) {
		t.Fatalf("Images() = %v, want the live ones", got)
	}
}

// TestSynchronizedOutputScrolledBack verifies that a view scrolled back shows
// the live screen, since the scrollback is live.
func TestSynchronizedOutputScrolledBack(t *testing.T) {
	tests := []struct {
		name          string
		before, after int // the offset before the mode is set, and after it, or -1
		want          []string
		cell          string
	}{
		{"on the screen", 0, -1, []string{"b", "c", "d"}, "b"},
		{"scrolled back", 1, -1, []string{"a", "b", "c"}, "c"},
		{"scrolled back while set", 0, 1, []string{"b", "c", "d"}, "c"},
		{"scrolled to the screen while set", 1, 0, []string{"b", "c", "d"}, "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 5, 3)
			e.WriteString("a\r\nb\r\nc\r\nd")
			e.SetScrollOffset(tt.before)
			e.WriteString("\x1b[?2026h\r\ne")
			if tt.after >= 0 {
				e.SetScrollOffset(tt.after)
			}
			if got := viewRows(e); !slices.Equal(got, tt.want) {
				t.Errorf("Draw() = %q, want %q", got, tt.want)
			}
			if got := e.CellAt(0, 0).Content; got != tt.cell {
				t.Errorf("CellAt(0, 0) = %q, want %q", got, tt.cell)
			}
		})
	}
}

// TestSynchronizedOutputRequestMode verifies DECRQM reports the mode.
func TestSynchronizedOutputRequestMode(t *testing.T) {
	tests := []struct {
		name, input string
		end         func(e *Emulator)
		want        string
	}{
		{"reset", "", nil, "\x1b[?2026;2$y"},
		{"set", "\x1b[?2026h", nil, "\x1b[?2026;1$y"},
		{"set then reset", "\x1b[?2026h\x1b[?2026l", nil, "\x1b[?2026;2$y"},
		{"resized", "\x1b[?2026h", func(e *Emulator) { e.Resize(12, 4) }, "\x1b[?2026;2$y"},
		{"timed out", "\x1b[?2026h", func(e *Emulator) { e.syncStart = time.Now().Add(-2 * SyncTimeout) }, "\x1b[?2026;2$y"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 4)
			e.WriteString(tc.input)
			if tc.end != nil {
				tc.end(e)
			}

			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tc.want)) }()
			e.WriteString("\x1b[?2026$p")

			if got := <-done; got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// BenchmarkSynchronizedOutput measures a frame loop of a full-screen TUI that
// wraps every frame in synchronized output, as Bubble Tea does.
func BenchmarkSynchronizedOutput(b *testing.B) {
	for _, sync := range []bool{false, true} {
		b.Run(fmt.Sprintf("sync=%v", sync), func(b *testing.B) {
			e := NewEmulator(80, 24)
			line := "\x1b[31m" + strings.Repeat("x", 80) + "\x1b[m"
			frame := "\x1b[H" + strings.Repeat(line+"\r\n", 23) + line
			if sync {
				frame = "\x1b[?2026h" + frame + "\x1b[?2026l"
			}
			b.ReportAllocs()
			for b.Loop() {
				_, _ = e.WriteString(frame)
				_ = e.CellAt(0, 0)
			}
		})
	}
}

// TestSafeEmulatorSynchronizedOutputConcurrent runs under the race detector to
// verify that reading while a frame is written needs no more than the read
// lock.
func TestSafeEmulatorSynchronizedOutputConcurrent(t *testing.T) {
	se := NewSafeEmulator(10, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			_, _ = se.Write([]byte("\x1b[?2026h" + frameB + "\x1b[?2026l"))
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
			_ = se.Render()
			_ = se.CellAt(0, 0)
			_ = se.CursorPosition()
		}
	}
}
