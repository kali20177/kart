package cvt

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const (
	dark  = "\x1b[?997;1n"
	light = "\x1b[?997;2n"
)

// writeString returns a step that writes s to the emulator.
func writeString(s string) func(*Emulator) {
	return func(e *Emulator) { _, _ = e.WriteString(s) }
}

// TestColorSchemeReport verifies that the query and the notifications of mode
// 2031 report the dark or light effective background, and that the
// notifications are only sent when it flips. A final query ends every case so
// that a stray notification shows up before its reply.
func TestColorSchemeReport(t *testing.T) {
	white := color.White
	black := color.Black
	grey := color.Gray{Y: 128}
	notDark := color.Gray{Y: 127}

	tests := []struct {
		name  string
		steps []func(*Emulator)
		want  string
	}{
		{"default background", nil, dark},
		{"host default light", []func(*Emulator){func(e *Emulator) { e.SetDefaultBackgroundColor(white) }}, light},
		{"host default nil", []func(*Emulator){
			func(e *Emulator) { e.SetDefaultBackgroundColor(white) },
			func(e *Emulator) { e.SetDefaultBackgroundColor(nil) },
		}, dark},
		{"host background light", []func(*Emulator){func(e *Emulator) { e.SetBackgroundColor(white) }}, light},
		{"darkest light", []func(*Emulator){func(e *Emulator) { e.SetBackgroundColor(grey) }}, light},
		{"lightest dark", []func(*Emulator){func(e *Emulator) { e.SetBackgroundColor(notDark) }}, dark},
		{"program background wins", []func(*Emulator){
			func(e *Emulator) { e.SetDefaultBackgroundColor(white) },
			writeString("\x1b]11;#000000\x07"),
		}, dark},
		{"program background light", []func(*Emulator){writeString("\x1b]11;rgb:ffff/ffff/ffff\x07")}, light},
		{"program background reset", []func(*Emulator){
			func(e *Emulator) { e.SetDefaultBackgroundColor(white) },
			writeString("\x1b]11;#000000\x07\x1b]111\x07"),
		}, light},
		{"no notification when off", []func(*Emulator){
			func(e *Emulator) { e.SetBackgroundColor(white) },
			func(e *Emulator) { e.SetBackgroundColor(black) },
		}, dark},
		{"notify on flip", []func(*Emulator){
			writeString("\x1b[?2031h"),
			func(e *Emulator) { e.SetBackgroundColor(white) },
		}, light + light},
		{"notify on flip both ways", []func(*Emulator){
			writeString("\x1b[?2031h"),
			func(e *Emulator) { e.SetBackgroundColor(white) },
			func(e *Emulator) { e.SetBackgroundColor(black) },
		}, light + dark + dark},
		{"no notification without flip", []func(*Emulator){
			writeString("\x1b[?2031h"),
			func(e *Emulator) { e.SetBackgroundColor(grey) },
			func(e *Emulator) { e.SetBackgroundColor(white) },
			func(e *Emulator) { e.SetDefaultBackgroundColor(black) },
		}, light + light},
		{"notify on host default", []func(*Emulator){
			writeString("\x1b[?2031h"),
			func(e *Emulator) { e.SetDefaultBackgroundColor(white) },
		}, light + light},
		{"notify on program background", []func(*Emulator){
			writeString("\x1b[?2031h\x1b]11;#ffffff\x07\x1b]11;#eeeeee\x07\x1b]111\x07"),
		}, light + dark + dark},
		{"no notification when reset", []func(*Emulator){
			writeString("\x1b[?2031h\x1b[?2031l"),
			func(e *Emulator) { e.SetBackgroundColor(white) },
		}, light},
		{"no notification after RIS", []func(*Emulator){
			writeString("\x1b[?2031h\x1bc"),
			func(e *Emulator) { e.SetBackgroundColor(white) },
		}, light},
		{"no initial notification", []func(*Emulator){
			func(e *Emulator) { e.SetBackgroundColor(white) },
			writeString("\x1b[?2031h"),
		}, light},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			go func() {
				for _, step := range tc.steps {
					step(e)
				}
				writeString(ansi.RequestLightDarkReport)(e)
			}()
			if got := readInputs(t, e, len(tc.want)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestColorSchemeMode verifies that DECRQM reports mode 2031 as reset by
// default, set after being enabled, and reset again by RIS.
func TestColorSchemeMode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"default", "", "\x1b[?2031;2$y"},
		{"set", "\x1b[?2031h", "\x1b[?2031;1$y"},
		{"reset", "\x1b[?2031h\x1b[?2031l", "\x1b[?2031;2$y"},
		{"RIS", "\x1b[?2031h\x1bc", "\x1b[?2031;2$y"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			go func() {
				writeString(tc.input + ansi.RequestModeLightDark)(e)
			}()
			if got := readInputs(t, e, len(tc.want)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
