package cvt

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestAlternateScroll(t *testing.T) {
	const (
		on  = "\x1b[?1007h\x1b[?1049h"
		sgr = "\x1b[?1006h"
	)

	var (
		up   = uv.MouseWheelEvent{Button: MouseWheelUp}
		down = uv.MouseWheelEvent{Button: MouseWheelDown}
	)

	tests := []struct {
		name  string
		setup string
		event Mouse
		want  string
	}{
		{"wheel up", on, up, "\x1b[A"},
		{"wheel down", on, down, "\x1b[B"},
		{"wheel up with DECCKM", on + "\x1b[?1h", up, "\x1bOA"},
		{"wheel down with DECCKM", on + "\x1b[?1h", down, "\x1bOB"},
		{"kitty keyboard", on + "\x1b[>1u", up, "\x1b[A"},
		{"kitty key releases", on + "\x1b[>3u", up, "\x1b[A\x1b[1;1:3A"},
		{"wheel left", on, uv.MouseWheelEvent{Button: MouseWheelLeft}, ""},
		{"wheel right", on, uv.MouseWheelEvent{Button: MouseWheelRight}, ""},
		{"click", on, uv.MouseClickEvent{Button: MouseLeft}, ""},
		{"mode off", "\x1b[?1049h", up, ""},
		{"mode reset", on + "\x1b[?1007l", up, ""},
		{"main screen", "\x1b[?1007h", up, ""},
		{"left alternate screen", on + "\x1b[?1049l", up, ""},
		{"x10 tracking", on + "\x1b[?9h", up, ""},
		{"normal tracking", on + "\x1b[?1000h", up, "\x1b[M`!!"},
		{"button event tracking", on + "\x1b[?1002h", up, "\x1b[M`!!"},
		{"any event tracking", on + "\x1b[?1003h", down, "\x1b[Ma!!"},
		{"sgr tracking", on + "\x1b[?1000h" + sgr, up, "\x1b[<64;1;1M"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(tt.setup); err != nil {
				t.Fatal(err)
			}
			if got := e.mouseSequence(tt.event); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestAlternateScrollSendMouse(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[?1007h\x1b[?1049h"); err != nil {
		t.Fatal(err)
	}

	done := make(chan string, 1)
	go func() { done <- readInputs(t, e, 6) }()

	e.SendMouse(uv.MouseWheelEvent{Button: MouseWheelUp})
	e.SendMouse(uv.MouseWheelEvent{Button: MouseWheelRight})
	e.SendMouse(uv.MouseWheelEvent{Button: MouseWheelDown})

	if got := <-done; got != "\x1b[A\x1b[B" {
		t.Fatalf("expected %q, got %q", "\x1b[A\x1b[B", got)
	}
}

func TestAlternateScrollDefaultAndReset(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"default", "", "\x1b[?1007;2$y"},
		{"set", "\x1b[?1007h", "\x1b[?1007;1$y"},
		{"reset", "\x1b[?1007h\x1b[?1007l", "\x1b[?1007;2$y"},
		{"RIS", "\x1b[?1007h\x1bc", "\x1b[?1007;2$y"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(tt.input); err != nil {
				t.Fatal(err)
			}

			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()

			if _, err := e.WriteString("\x1b[?1007$p"); err != nil {
				t.Fatal(err)
			}
			if got := <-done; got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
