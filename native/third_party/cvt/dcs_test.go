package cvt

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestRequestStatusString verifies DECRQSS replies with the setting as the
// sequence that sets it, and with an invalid reply for anything else.
func TestRequestStatusString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		query string
		want  string
	}{
		{"sgr default", "", "m", "\x1bP1$r0m\x1b\\"},
		{"decsace default", "", "*x", "\x1bP1$r0*x\x1b\\"},
		{"decsace rectangle", "\x1b[2*x", "*x", "\x1bP1$r2*x\x1b\\"},
		{"decsace stream", "\x1b[2*x\x1b[1*x", "*x", "\x1bP1$r0*x\x1b\\"},
		{"sgr reset", "\x1b[1;31m\x1b[m", "m", "\x1bP1$r0m\x1b\\"},
		{"sgr bold underline red", "\x1b[1;4;31m", "m", "\x1bP1$r0;1;4;31m\x1b\\"},
		{"sgr xterm order", "\x1b[9;3;2;8;7;5;4;1m", "m", "\x1bP1$r0;1;4;5;7;8;2;3;9m\x1b\\"},
		{"sgr rapid blink", "\x1b[6m", "m", "\x1bP1$r0;5m\x1b\\"},
		{"sgr double underline", "\x1b[21m", "m", "\x1bP1$r0;21m\x1b\\"},
		{"sgr curly underline", "\x1b[4:3m", "m", "\x1bP1$r0;4:3m\x1b\\"},
		{"sgr dotted underline", "\x1b[4:4m", "m", "\x1bP1$r0;4:4m\x1b\\"},
		{"sgr dashed underline", "\x1b[4:5m", "m", "\x1bP1$r0;4:5m\x1b\\"},
		{"sgr basic colors", "\x1b[32;45m", "m", "\x1bP1$r0;32;45m\x1b\\"},
		{"sgr bright colors", "\x1b[91;104m", "m", "\x1bP1$r0;91;104m\x1b\\"},
		{"sgr indexed basic colors", "\x1b[38;5;1;48;5;12m", "m", "\x1bP1$r0;31;104m\x1b\\"},
		{"sgr 256 colors", "\x1b[38;5;196;48;5;16m", "m", "\x1bP1$r0;38:5:196;48:5:16m\x1b\\"},
		{"sgr true colors", "\x1b[38;2;1;2;3;48:2::4:5:6m", "m", "\x1bP1$r0;38:2::1:2:3;48:2::4:5:6m\x1b\\"},
		{"sgr underline color", "\x1b[4;58;2;7;8;9m", "m", "\x1bP1$r0;4;58:2::7:8:9m\x1b\\"},
		{"sgr indexed underline color", "\x1b[58;5;2m", "m", "\x1bP1$r0;58:5:2m\x1b\\"},
		{"sgr everything", "\x1b[1;3;4;7;9;33;48;5;99m", "m", "\x1bP1$r0;1;4;7;3;9;33;48:5:99m\x1b\\"},
		{"sgr default colors", "\x1b[31;41;39;49m", "m", "\x1bP1$r0m\x1b\\"},
		{"sgr transparent", "\x1b[1;38;1m", "m", "\x1bP1$r0;1m\x1b\\"},
		{"margins default", "", "r", "\x1bP1$r1;5r\x1b\\"},
		{"margins", "\x1b[2;4r", "r", "\x1bP1$r2;4r\x1b\\"},
		{"margins bottom only", "\x1b[;3r", "r", "\x1bP1$r1;3r\x1b\\"},
		{"margins after reset", "\x1b[2;4r\x1bc", "r", "\x1bP1$r1;5r\x1b\\"},
		{"margins in origin mode", "\x1b[?6h\x1b[2;4r", "r", "\x1bP1$r2;4r\x1b\\"},
		{"left right margins default", "", "s", "\x1bP1$r1;20s\x1b\\"},
		{"left right margins", "\x1b[?69h\x1b[3;10s", "s", "\x1bP1$r3;10s\x1b\\"},
		{"cursor style default", "", " q", "\x1bP1$r1 q\x1b\\"},
		{"cursor steady block", "\x1b[2 q", " q", "\x1bP1$r2 q\x1b\\"},
		{"cursor blinking underline", "\x1b[3 q", " q", "\x1bP1$r3 q\x1b\\"},
		{"cursor steady underline", "\x1b[4 q", " q", "\x1bP1$r4 q\x1b\\"},
		{"cursor blinking bar", "\x1b[5 q", " q", "\x1bP1$r5 q\x1b\\"},
		{"cursor steady bar", "\x1b[6 q", " q", "\x1bP1$r6 q\x1b\\"},
		{"empty request", "", "", "\x1bP0$r\x1b\\"},
		{"unknown request", "", "x", "\x1bP0$r\x1b\\"},
		{"unsupported request", "", "\"p", "\x1bP0$r\x1b\\"},
		{"prefix of a request", "", "m ", "\x1bP0$r\x1b\\"},
		{"request with extra data", "", "mm", "\x1bP0$r\x1b\\"},
		{"request with a parameter", "\x1bP5$qr\x1b\\", "m", "\x1bP1$r0m\x1b\\"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)

			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()

			if _, err := e.WriteString(tt.input + "\x1bP$q" + tt.query + "\x1b\\"); err != nil {
				t.Fatal(err)
			}
			if got := <-done; got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestXtgettcap verifies XTGETTCAP replies with the capabilities it knows,
// in the form xterm uses.
func TestXtgettcap(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"string", ansi.XTGETTCAP("TN"), "\x1bP1+r544E=787465726D2D323536636F6C6F72\x1b\\"},
		{"number", ansi.XTGETTCAP("Co"), "\x1bP1+r436F=323536\x1b\\"},
		{"boolean", ansi.XTGETTCAP("bce"), "\x1bP1+r626365\x1b\\"},
		{"escape value", ansi.XTGETTCAP("Se"), "\x1bP1+r5365=1B5B302071\x1b\\"},
		{"several", ansi.XTGETTCAP("Co", "bce", "colors"), "\x1bP1+r436F=323536;626365;636F6C6F7273=323536\x1b\\"},
		{"unknown", ansi.XTGETTCAP("xx"), "\x1bP0+r\x1b\\"},
		{"clipboard without a host", ansi.XTGETTCAP("Ms"), "\x1bP0+r\x1b\\"},
		{"unknown after valid", ansi.XTGETTCAP("Co", "xx", "TN"), "\x1bP1+r436F=323536;\x1b\\"},
		{"valid after unknown", ansi.XTGETTCAP("xx", "Co"), "\x1bP0+r\x1b\\"},
		{"lowercase hex", "\x1bP+q436f;626365\x1b\\", "\x1bP1+r436f=323536;626365\x1b\\"},
		{"odd hex", "\x1bP+q436\x1b\\", "\x1bP0+r\x1b\\"},
		{"invalid hex", "\x1bP+qzz\x1b\\", "\x1bP0+r\x1b\\"},
		{"empty", "\x1bP+q\x1b\\", "\x1bP0+r\x1b\\"},
		{"empty name", "\x1bP+q436F;;626365\x1b\\", "\x1bP1+r436F=323536;\x1b\\"},
		{"request with a parameter", "\x1bP1+q436F\x1b\\" + ansi.XTGETTCAP("bce"), "\x1bP1+r626365\x1b\\"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 2)

			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()

			if _, err := e.WriteString(tt.input); err != nil {
				t.Fatal(err)
			}
			if got := <-done; got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestXtgettcapClipboard(t *testing.T) {
	e := newTestTerminal(t, 10, 2)
	e.SetCallbacks(Callbacks{WriteClipboard: func(byte, []byte) {}})
	go e.WriteString(ansi.XTGETTCAP("Ms"))
	want := "\x1bP1+r4D73=1B5D35323B25703125733B257032257307\x1b\\"
	if got := readInputs(t, e, len(want)); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestXtgettcapSeRestoresCursor(t *testing.T) {
	e := newTestTerminal(t, 10, 2)
	style, blink := e.CursorStyle()
	_, _ = e.WriteString("\x1b[6 q" + termcaps["Se"])
	if s, b := e.CursorStyle(); s != style || b != blink {
		t.Fatalf("cursor style = %v, %v after Se, want %v, %v", s, b, style, blink)
	}
}
