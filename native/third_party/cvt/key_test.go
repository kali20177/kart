package cvt

import (
	"fmt"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestSendKeyModified(t *testing.T) {
	tests := []struct {
		name string
		key  uv.KeyPressEvent
		want string
	}{
		{"ctrl+left", uv.KeyPressEvent{Code: KeyLeft, Mod: ModCtrl}, "\x1b[1;5D"},
		{"shift+up", uv.KeyPressEvent{Code: KeyUp, Mod: ModShift}, "\x1b[1;2A"},
		{"alt+right", uv.KeyPressEvent{Code: KeyRight, Mod: ModAlt}, "\x1b[1;3C"},
		{"ctrl+shift+end", uv.KeyPressEvent{Code: KeyEnd, Mod: ModCtrl | ModShift}, "\x1b[1;6F"},
		{"ctrl+delete", uv.KeyPressEvent{Code: KeyDelete, Mod: ModCtrl}, "\x1b[3;5~"},
		{"shift+pgup", uv.KeyPressEvent{Code: KeyPgUp, Mod: ModShift}, "\x1b[5;2~"},
		{"ctrl+f1", uv.KeyPressEvent{Code: KeyF1, Mod: ModCtrl}, "\x1b[1;5P"},
		{"alt+f5", uv.KeyPressEvent{Code: KeyF5, Mod: ModAlt}, "\x1b[15;3~"},
		{"shift+enter", uv.KeyPressEvent{Code: KeyEnter, Mod: ModShift}, "\r"},
		{"ctrl+enter", uv.KeyPressEvent{Code: KeyEnter, Mod: ModCtrl}, "\r"},
		{"alt+enter", uv.KeyPressEvent{Code: KeyEnter, Mod: ModAlt}, "\x1b\r"},
		{"ctrl+backspace", uv.KeyPressEvent{Code: KeyBackspace, Mod: ModCtrl}, "\x08"},
		{"ctrl+shift+c", uv.KeyPressEvent{Code: 'C', Mod: ModCtrl | ModShift}, "\x03"},
		{"ctrl+alt+c", uv.KeyPressEvent{Code: 'c', Mod: ModCtrl | ModAlt}, "\x1b\x03"},
		{"shift+tab", uv.KeyPressEvent{Code: KeyTab, Mod: ModShift}, "\x1b[Z"},
		{"alt+kp8", uv.KeyPressEvent{Code: KeyKp8, Mod: ModAlt}, "\x1b8"},
		{"numlock+enter", uv.KeyPressEvent{Code: KeyEnter, Mod: uv.ModNumLock}, "\r"},
		{"scrolllock+tab", uv.KeyPressEvent{Code: KeyTab, Mod: uv.ModScrollLock}, "\t"},
		{"capslock+a", uv.KeyPressEvent{Code: 'a', Text: "A", Mod: uv.ModCapsLock}, "A"},
		{"capslock+ctrl+c", uv.KeyPressEvent{Code: 'c', Mod: ModCtrl | uv.ModCapsLock}, "\x03"},
		{"numlock+alt+x", uv.KeyPressEvent{Code: 'x', Text: "x", Mod: ModAlt | uv.ModNumLock}, "\x1bx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()
			e.SendKey(tt.key)
			if got := <-done; got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestSendKeyModifiedIgnoresCursorMode(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[?1h"); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- readInputs(t, e, 6) }()
	e.SendKey(uv.KeyPressEvent{Code: KeyLeft, Mod: ModCtrl})
	if got := <-done; got != "\x1b[1;5D" {
		t.Fatalf("expected %q, got %q", "\x1b[1;5D", got)
	}
}

// TestSendKeyNoEncoding verifies keys without an encoding send nothing.
func TestSendKeyNoEncoding(t *testing.T) {
	for _, k := range []uv.KeyPressEvent{
		{Code: KeyCapsLock},
		{Code: KeyMediaPlay},
		{Code: KeyF13},
		{Code: KeyLeftShift, Mod: ModShift},
		{Code: '1', Mod: ModCtrl | ModAlt},
	} {
		e := newTestTerminal(t, 20, 5)
		go func() {
			e.SendKey(k)
			e.SendKey(uv.KeyPressEvent{Code: 'x', Text: "x"})
		}()
		if got := readInputs(t, e, 1); got != "x" {
			t.Errorf("%v: got %q, want nothing before %q", k, got, "x")
		}
		_ = e.Close()
	}
}

func TestSendKeyModes(t *testing.T) {
	const (
		appCursor = "\x1b[?1h"
		appKeypad = "\x1b="
		newLine   = "\x1b[20h"
	)
	tests := []struct {
		name  string
		setup string
		key   uv.KeyPressEvent
		want  string
	}{
		{"home", "", uv.KeyPressEvent{Code: KeyHome}, "\x1b[H"},
		{"home decckm", appCursor, uv.KeyPressEvent{Code: KeyHome}, "\x1bOH"},
		{"end", "", uv.KeyPressEvent{Code: KeyEnd}, "\x1b[F"},
		{"end decckm", appCursor, uv.KeyPressEvent{Code: KeyEnd}, "\x1bOF"},
		{"begin", "", uv.KeyPressEvent{Code: KeyBegin}, "\x1b[E"},
		{"begin decckm", appCursor, uv.KeyPressEvent{Code: KeyBegin}, "\x1bOE"},
		{"alt+home decckm", appCursor, uv.KeyPressEvent{Code: KeyHome, Mod: ModAlt}, "\x1b[1;3H"},
		{"shift+end", "", uv.KeyPressEvent{Code: KeyEnd, Mod: ModShift}, "\x1b[1;2F"},
		{"ctrl+end decckm", appCursor, uv.KeyPressEvent{Code: KeyEnd, Mod: ModCtrl}, "\x1b[1;5F"},
		{"shift+begin", "", uv.KeyPressEvent{Code: KeyBegin, Mod: ModShift}, "\x1b[1;2E"},
		{"ctrl+begin decckm", appCursor, uv.KeyPressEvent{Code: KeyBegin, Mod: ModCtrl}, "\x1b[1;5E"},
		{"up decckm", appCursor, uv.KeyPressEvent{Code: KeyUp}, "\x1bOA"},
		{"insert decckm", appCursor, uv.KeyPressEvent{Code: KeyInsert}, "\x1b[2~"},

		{"kp up", "", uv.KeyPressEvent{Code: KeyKpUp}, "\x1b[A"},
		{"kp up decckm", appCursor, uv.KeyPressEvent{Code: KeyKpUp}, "\x1bOA"},
		{"kp up deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpUp}, "\x1b[A"},
		{"kp down", "", uv.KeyPressEvent{Code: KeyKpDown}, "\x1b[B"},
		{"kp right", "", uv.KeyPressEvent{Code: KeyKpRight}, "\x1b[C"},
		{"kp left", "", uv.KeyPressEvent{Code: KeyKpLeft}, "\x1b[D"},
		{"kp home", "", uv.KeyPressEvent{Code: KeyKpHome}, "\x1b[H"},
		{"kp home decckm", appCursor, uv.KeyPressEvent{Code: KeyKpHome}, "\x1bOH"},
		{"kp end", "", uv.KeyPressEvent{Code: KeyKpEnd}, "\x1b[F"},
		{"kp end decckm", appCursor, uv.KeyPressEvent{Code: KeyKpEnd}, "\x1bOF"},
		{"kp begin", "", uv.KeyPressEvent{Code: KeyKpBegin}, "\x1b[E"},
		{"kp begin decckm", appCursor, uv.KeyPressEvent{Code: KeyKpBegin}, "\x1bOE"},
		{"kp insert", "", uv.KeyPressEvent{Code: KeyKpInsert}, "\x1b[2~"},
		{"kp delete", "", uv.KeyPressEvent{Code: KeyKpDelete}, "\x1b[3~"},
		{"kp pgup", "", uv.KeyPressEvent{Code: KeyKpPgUp}, "\x1b[5~"},
		{"kp pgdown", "", uv.KeyPressEvent{Code: KeyKpPgDown}, "\x1b[6~"},
		{"ctrl+kp left", "", uv.KeyPressEvent{Code: KeyKpLeft, Mod: ModCtrl}, "\x1b[1;5D"},
		{"shift+kp home", "", uv.KeyPressEvent{Code: KeyKpHome, Mod: ModShift}, "\x1b[1;2H"},
		{"alt+kp delete", "", uv.KeyPressEvent{Code: KeyKpDelete, Mod: ModAlt}, "\x1b[3;3~"},

		{"kp0", "", uv.KeyPressEvent{Code: KeyKp0}, "0"},
		{"kp0 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp0}, "\x1bOp"},
		{"kp1", "", uv.KeyPressEvent{Code: KeyKp1}, "1"},
		{"kp1 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp1}, "\x1bOq"},
		{"kp2", "", uv.KeyPressEvent{Code: KeyKp2}, "2"},
		{"kp2 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp2}, "\x1bOr"},
		{"kp3", "", uv.KeyPressEvent{Code: KeyKp3}, "3"},
		{"kp3 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp3}, "\x1bOs"},
		{"kp4", "", uv.KeyPressEvent{Code: KeyKp4}, "4"},
		{"kp4 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp4}, "\x1bOt"},
		{"kp5", "", uv.KeyPressEvent{Code: KeyKp5}, "5"},
		{"kp5 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp5}, "\x1bOu"},
		{"kp6", "", uv.KeyPressEvent{Code: KeyKp6}, "6"},
		{"kp6 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp6}, "\x1bOv"},
		{"kp7", "", uv.KeyPressEvent{Code: KeyKp7}, "7"},
		{"kp7 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp7}, "\x1bOw"},
		{"kp8", "", uv.KeyPressEvent{Code: KeyKp8}, "8"},
		{"kp8 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp8}, "\x1bOx"},
		{"kp9", "", uv.KeyPressEvent{Code: KeyKp9}, "9"},
		{"kp9 deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKp9}, "\x1bOy"},
		{"kp enter", "", uv.KeyPressEvent{Code: KeyKpEnter}, "\r"},
		{"kp enter deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpEnter}, "\x1bOM"},
		{"kp enter lnm", newLine, uv.KeyPressEvent{Code: KeyKpEnter}, "\r\n"},
		{"kp enter lnm deckpam", newLine + appKeypad, uv.KeyPressEvent{Code: KeyKpEnter}, "\x1bOM"},
		{"ctrl+kp enter", "", uv.KeyPressEvent{Code: KeyKpEnter, Mod: ModCtrl}, "\r"},
		{"alt+kp enter", "", uv.KeyPressEvent{Code: KeyKpEnter, Mod: ModAlt}, "\x1b\r"},
		{"kp equal", "", uv.KeyPressEvent{Code: KeyKpEqual}, "="},
		{"kp equal deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpEqual}, "\x1bOX"},
		{"kp multiply", "", uv.KeyPressEvent{Code: KeyKpMultiply}, "*"},
		{"kp multiply deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpMultiply}, "\x1bOj"},
		{"kp plus", "", uv.KeyPressEvent{Code: KeyKpPlus}, "+"},
		{"kp plus deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpPlus}, "\x1bOk"},
		{"kp comma", "", uv.KeyPressEvent{Code: KeyKpComma}, ","},
		{"kp comma deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpComma}, "\x1bOl"},
		{"kp minus", "", uv.KeyPressEvent{Code: KeyKpMinus}, "-"},
		{"kp minus deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpMinus}, "\x1bOm"},
		{"kp decimal", "", uv.KeyPressEvent{Code: KeyKpDecimal}, "."},
		{"kp decimal deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpDecimal}, "\x1bOn"},
		{"kp divide", "", uv.KeyPressEvent{Code: KeyKpDivide}, "/"},
		{"kp divide deckpam", appKeypad, uv.KeyPressEvent{Code: KeyKpDivide}, "\x1bOo"},
		{"kp divide after deckpnm", appKeypad + "\x1b>", uv.KeyPressEvent{Code: KeyKpDivide}, "/"},

		{"enter", "", uv.KeyPressEvent{Code: KeyEnter}, "\r"},
		{"enter lnm", newLine, uv.KeyPressEvent{Code: KeyEnter}, "\r\n"},
		{"enter after lnm reset", newLine + "\x1b[20l", uv.KeyPressEvent{Code: KeyEnter}, "\r"},
		{"alt+enter lnm", newLine, uv.KeyPressEvent{Code: KeyEnter, Mod: ModAlt}, "\x1b\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(tt.setup); err != nil {
				t.Fatal(err)
			}
			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()
			e.SendKey(tt.key)
			if got := <-done; got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestSendKeyControl(t *testing.T) {
	tests := []struct {
		name string
		code rune
		want string
	}{
		{"ctrl+space", ' ', "\x00"},
		{"ctrl+@", '@', "\x00"},
		{"ctrl+2", '2', "\x00"},
		{"ctrl+a", 'a', "\x01"},
		{"ctrl+A", 'A', "\x01"},
		{"ctrl+m", 'm', "\r"},
		{"ctrl+z", 'z', "\x1a"},
		{"ctrl+Z", 'Z', "\x1a"},
		{"ctrl+[", '[', "\x1b"},
		{"ctrl+3", '3', "\x1b"},
		{"ctrl+\\", '\\', "\x1c"},
		{"ctrl+4", '4', "\x1c"},
		{"ctrl+]", ']', "\x1d"},
		{"ctrl+5", '5', "\x1d"},
		{"ctrl+^", '^', "\x1e"},
		{"ctrl+6", '6', "\x1e"},
		{"ctrl+~", '~', "\x1e"},
		{"ctrl+_", '_', "\x1f"},
		{"ctrl+/", '/', "\x1f"},
		{"ctrl+7", '7', "\x1f"},
		{"ctrl+?", '?', "\x7f"},
		{"ctrl+8", '8', "\x7f"},
	}
	for _, tt := range tests {
		for _, mod := range []struct {
			name string
			mod  KeyMod
			pre  string
		}{
			{"", ModCtrl, ""},
			{"shift+", ModCtrl | ModShift, ""},
			{"alt+", ModCtrl | ModAlt, "\x1b"},
		} {
			t.Run(mod.name+tt.name, func(t *testing.T) {
				e := newTestTerminal(t, 20, 5)
				want := mod.pre + tt.want
				done := make(chan string, 1)
				go func() { done <- readInputs(t, e, len(want)) }()
				e.SendKey(uv.KeyPressEvent{Code: tt.code, Mod: mod.mod})
				if got := <-done; got != want {
					t.Fatalf("expected %q, got %q", want, got)
				}
			})
		}
	}
}

func TestModifyOtherKeysQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"default", "", "\x1b[>4;0m"},
		{"level 1", "\x1b[>4;1m", "\x1b[>4;1m"},
		{"level 2", "\x1b[>4;2m", "\x1b[>4;2m"},
		{"level 2 then 0", "\x1b[>4;2m\x1b[>4;0m", "\x1b[>4;0m"},
		{"unsupported level", "\x1b[>4;2m\x1b[>4;3m", "\x1b[>4;2m"},
		{"reset", "\x1b[>4;2m\x1b[>4m", "\x1b[>4;0m"},
		{"reset with empty value", "\x1b[>4;2m\x1b[>4;m", "\x1b[>4;0m"},
		{"reset all", "\x1b[>4;2m\x1b[>m", "\x1b[>4;0m"},
		{"missing resource", "\x1b[>4;2m\x1b[>;1m", "\x1b[>4;2m"},
		{"disable", "\x1b[>4;2m\x1b[>4n", "\x1b[>4;0m"},
		{"disable other resources", "\x1b[>4;2m\x1b[>n\x1b[>1n", "\x1b[>4;2m"},
		{"other resources", "\x1b[>4;2m\x1b[>0;1m\x1b[>1;1m\x1b[>2;1m\x1b[>6;1m\x1b[>7;1m\x1b[>7m", "\x1b[>4;2m"},
		{"RIS", "\x1b[>4;2m\x1bc", "\x1b[>4;0m"},
		{"SGR is separate", "\x1b[>4;2m\x1b[4m", "\x1b[>4;2m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(tt.input); err != nil {
				t.Fatal(err)
			}
			done := make(chan string, 1)
			go func() { done <- readInputs(t, e, len(tt.want)) }()
			if _, err := e.WriteString("\x1b[?4m"); err != nil {
				t.Fatal(err)
			}
			if got := <-done; got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestModifyOtherKeysDoesNotSetSGR(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[>4;2mA"); err != nil {
		t.Fatal(err)
	}
	if a := e.CellAt(0, 0).Style.Attrs; a != 0 {
		t.Fatalf("expected no attributes, got %v", a)
	}
}

func TestSendKeyModifyOtherKeys(t *testing.T) {
	shift := func(code, shifted rune) uv.KeyPressEvent {
		return uv.KeyPressEvent{Code: code, ShiftedCode: shifted, Text: string(shifted), Mod: ModShift}
	}
	with := func(code rune, mod KeyMod) uv.KeyPressEvent {
		return uv.KeyPressEvent{Code: code, Mod: mod}
	}
	text := func(code rune, mod KeyMod) uv.KeyPressEvent {
		return uv.KeyPressEvent{Code: code, Text: string(code), Mod: mod}
	}

	// An empty sequence means the key sends nothing.
	tests := []struct {
		name       string
		key        uv.KeyPressEvent
		l0, l1, l2 string
	}{
		{"a", text('a', 0), "a", "a", "a"},
		{"shift+a", shift('a', 'A'), "A", "A", "\x1b[27;2;65~"},
		{"shift+1", shift('1', '!'), "!", "!", "!"},
		{"shift+-", shift('-', '_'), "_", "_", "\x1b[27;2;95~"},
		{"shift+=", shift('=', '+'), "+", "+", "+"},
		{"shift+[", shift('[', '{'), "{", "{", "\x1b[27;2;123~"},
		{"shift+é", shift('é', 'É'), "É", "É", "É"},
		{"ctrl+a", with('a', ModCtrl), "\x01", "\x01", "\x1b[27;5;97~"},
		{"ctrl+shift+a", with('a', ModCtrl|ModShift), "\x01", "\x01", "\x1b[27;6;97~"},
		{
			"ctrl+shift+a with shifted code",
			uv.KeyPressEvent{Code: 'a', ShiftedCode: 'A', Mod: ModCtrl | ModShift},
			"\x01", "\x01", "\x1b[27;6;65~",
		},
		{"ctrl+[", with('[', ModCtrl), "\x1b", "\x1b", "\x1b[27;5;91~"},
		{"ctrl+_", with('_', ModCtrl), "\x1f", "\x1f", "\x1b[27;5;95~"},
		{"ctrl+1", with('1', ModCtrl), "", "\x1b[27;5;49~", "\x1b[27;5;49~"},
		{"ctrl+2", with('2', ModCtrl), "\x00", "\x00", "\x1b[27;5;50~"},
		{"ctrl+8", with('8', ModCtrl), "\x7f", "\x7f", "\x1b[27;5;56~"},
		{"ctrl+/", with('/', ModCtrl), "\x1f", "\x1f", "\x1b[27;5;47~"},
		{"ctrl+;", with(';', ModCtrl), "", "\x1b[27;5;59~", "\x1b[27;5;59~"},
		{"ctrl+é", with('é', ModCtrl), "", "\x1b[27;5;233~", "\x1b[27;5;233~"},
		{
			"ctrl+shift+1",
			uv.KeyPressEvent{Code: '1', ShiftedCode: '!', Mod: ModCtrl | ModShift},
			"", "\x1b[27;6;33~", "\x1b[27;6;33~",
		},
		{"alt+a", text('a', ModAlt), "\x1ba", "\x1ba", "\x1b[27;3;97~"},
		{"alt+1", text('1', ModAlt), "\x1b1", "\x1b1", "\x1b[27;3;49~"},
		{
			"alt+shift+a",
			uv.KeyPressEvent{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: ModAlt | ModShift},
			"\x1bA", "\x1bA", "\x1b[27;4;65~",
		},
		{"ctrl+alt+a", with('a', ModCtrl|ModAlt), "\x1b\x01", "\x1b\x01", "\x1b[27;7;97~"},
		{"ctrl+alt+1", with('1', ModCtrl|ModAlt), "", "\x1b[27;5;49~", "\x1b[27;7;49~"},
		{"meta+a", text('a', ModMeta), "a", "a", "\x1b[27;9;97~"},
		{"enter", with(KeyEnter, 0), "\r", "\r", "\r"},
		{"shift+enter", with(KeyEnter, ModShift), "\r", "\x1b[27;2;13~", "\x1b[27;2;13~"},
		{"ctrl+enter", with(KeyEnter, ModCtrl), "\r", "\x1b[27;5;13~", "\x1b[27;5;13~"},
		{"alt+enter", with(KeyEnter, ModAlt), "\x1b\r", "\x1b\r", "\x1b[27;3;13~"},
		{"ctrl+alt+enter", with(KeyEnter, ModCtrl|ModAlt), "\x1b\r", "\x1b\r", "\x1b[27;7;13~"},
		{"ctrl+alt+shift+enter", with(KeyEnter, ModCtrl|ModAlt|ModShift), "\x1b\r", "\x1b[27;2;13~", "\x1b[27;8;13~"},
		{"tab", with(KeyTab, 0), "\t", "\t", "\t"},
		{"shift+tab", with(KeyTab, ModShift), "\x1b[Z", "\x1b[Z", "\x1b[Z"},
		{"ctrl+tab", with(KeyTab, ModCtrl), "", "\x1b[27;5;9~", "\x1b[27;5;9~"},
		{"ctrl+shift+tab", with(KeyTab, ModCtrl|ModShift), "", "", "\x1b[27;6;9~"},
		{"alt+tab", with(KeyTab, ModAlt), "\x1b\t", "\x1b\t", "\x1b[27;3;9~"},
		{"ctrl+alt+tab", with(KeyTab, ModCtrl|ModAlt), "", "", "\x1b[27;7;9~"},
		{"alt+shift+tab", with(KeyTab, ModAlt|ModShift), "\x1b\x1b[Z", "\x1b\x1b[Z", "\x1b[27;4;9~"},
		{"backspace", with(KeyBackspace, 0), "\x7f", "\x7f", "\x7f"},
		{"shift+backspace", with(KeyBackspace, ModShift), "", "", "\x1b[27;2;127~"},
		{"ctrl+backspace", with(KeyBackspace, ModCtrl), "\x08", "\x08", "\x08"},
		{"ctrl+shift+backspace", with(KeyBackspace, ModCtrl|ModShift), "\x08", "\x08", "\x1b[27;6;8~"},
		{"ctrl+alt+backspace", with(KeyBackspace, ModCtrl|ModAlt), "\x08", "\x08", "\x1b[27;7;8~"},
		{"alt+backspace", with(KeyBackspace, ModAlt), "\x1b\x7f", "\x1b\x7f", "\x1b[27;3;127~"},
		{"escape", with(KeyEscape, 0), "\x1b", "\x1b", "\x1b"},
		{"shift+escape", with(KeyEscape, ModShift), "", "", "\x1b[27;2;27~"},
		{"ctrl+escape", with(KeyEscape, ModCtrl), "", "", "\x1b[27;5;27~"},
		{"alt+escape", with(KeyEscape, ModAlt), "\x1b\x1b", "\x1b\x1b", "\x1b[27;3;27~"},
		{"space", text(KeySpace, 0), " ", " ", " "},
		{"shift+space", text(KeySpace, ModShift), " ", " ", "\x1b[27;2;32~"},
		{"ctrl+space", with(KeySpace, ModCtrl), "\x00", "\x00", "\x1b[27;5;32~"},
		{"alt+space", text(KeySpace, ModAlt), "\x1b ", "\x1b ", "\x1b[27;3;32~"},
		{"ctrl+left", with(KeyLeft, ModCtrl), "\x1b[1;5D", "\x1b[1;5D", "\x1b[1;5D"},
		{"ctrl+f5", with(KeyF5, ModCtrl), "\x1b[15;5~", "\x1b[15;5~", "\x1b[15;5~"},
		{"ctrl+kp1", with(KeyKp1, ModCtrl), "", "", ""},
		{"alt+kp8", with(KeyKp8, ModAlt), "\x1b8", "\x1b8", "\x1b8"},
	}
	for _, tt := range tests {
		for level, want := range []string{tt.l0, tt.l1, tt.l2} {
			t.Run(fmt.Sprintf("%s/level %d", tt.name, level), func(t *testing.T) {
				e := newTestTerminal(t, 20, 5)
				if _, err := fmt.Fprintf(e, "\x1b[>4;%dm", level); err != nil {
					t.Fatal(err)
				}
				if got := e.keySequence(tt.key); got != want {
					t.Fatalf("expected %q, got %q", want, got)
				}
			})
		}
	}
}

// TestModifyOtherKeysKitty verifies that the kitty keyboard protocol takes
// over from modifyOtherKeys.
func TestModifyOtherKeysKitty(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[>4;2m\x1b[>1u"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		key  uv.KeyPressEvent
		want string
	}{
		{uv.KeyPressEvent{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: ModShift}, "A"},
		{uv.KeyPressEvent{Code: 'a', Mod: ModCtrl}, "\x1b[97;5u"},
	} {
		if got := e.keySequence(tt.key); got != tt.want {
			t.Errorf("%v: expected %q, got %q", tt.key, tt.want, got)
		}
	}
}
