package cvt

import (
	"fmt"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestKittyKeyboardFlags(t *testing.T) {
	push := func(n int) string { return fmt.Sprintf("\x1b[>%du", n) }
	overflow := "\x1b[=1u"
	for i := 2; i <= 9; i++ {
		overflow += push(i)
	}

	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"initial", "", 0},
		{"set", "\x1b[=5u", 5},
		{"set mode 1", "\x1b[=5u\x1b[=2;1u", 2},
		{"set without flags", "\x1b[=5u\x1b[=u", 0},
		{"or", "\x1b[=1u\x1b[=4;2u", 5},
		{"clear", "\x1b[=7u\x1b[=2;3u", 5},
		{"invalid mode", "\x1b[=1u\x1b[=4;4u\x1b[=4;0u", 1},
		{"unknown bits", "\x1b[=255u", 31},
		{"push", "\x1b[=1u\x1b[>8u", 8},
		{"push defaults to 0", "\x1b[=1u\x1b[>u", 0},
		{"push unknown bits", "\x1b[>255u", 31},
		{"pop", "\x1b[=1u\x1b[>8u\x1b[<u", 1},
		{"pop 0 pops one", "\x1b[=1u\x1b[>8u\x1b[<0u", 1},
		{"pop n", "\x1b[=1u\x1b[>2u\x1b[>4u\x1b[<2u", 1},
		{"pop all", "\x1b[=1u\x1b[>2u\x1b[<2u", 0},
		{"pop more than pushed", "\x1b[=1u\x1b[>2u\x1b[<5u", 0},
		{"pop empty", "\x1b[=3u\x1b[<u", 0},
		{"push after emptying", "\x1b[=3u\x1b[<u\x1b[>4u\x1b[<u", 0},
		{"set after push", "\x1b[=1u\x1b[>2u\x1b[=4;2u\x1b[<u", 1},
		{"full stack evicts the oldest", overflow + "\x1b[<7u", 2},
		{"full stack holds 8 entries", overflow + "\x1b[<8u", 0},
		{"SCORC is not taken", "\x1b[=1u\x1b[u", 1},
		{"alternate screen is independent", "\x1b[=1u\x1b[?1049h", 0},
		{"alternate screen keeps its flags", "\x1b[?1049h\x1b[=2u\x1b[?1049l\x1b[?1049h", 2},
		{"main screen keeps its flags", "\x1b[=1u\x1b[?1049h\x1b[=2u\x1b[?1049l", 1},
		{"alternate screen has its own stack", "\x1b[=1u\x1b[>2u\x1b[?1049h\x1b[<u", 0},
		{"main screen has its own stack", "\x1b[=1u\x1b[>2u\x1b[?1049h\x1b[>4u\x1b[?1049l\x1b[<u", 1},
		{"RIS", "\x1b[=1u\x1b[>2u\x1bc\x1b[<u", 0},
		{"RIS resets the alternate screen", "\x1b[?1049h\x1b[=1u\x1b[>2u\x1b[?1049l\x1bc\x1b[?1049h", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(tt.input); err != nil {
				t.Fatal(err)
			}
			if got := e.scr.kittyFlags; got != tt.want {
				t.Fatalf("expected flags %d, got %d", tt.want, got)
			}
		})
	}
}

func TestKittyKeyboardRISClearsStacks(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[>1u\x1b[?1049h\x1b[>2u\x1bc"); err != nil {
		t.Fatal(err)
	}
	for i := range e.scrs {
		if s := &e.scrs[i]; s.kittyFlags != 0 || len(s.kittyStack) != 0 {
			t.Fatalf("screen %d: expected no flags and no stack, got %d and %v", i, s.kittyFlags, s.kittyStack)
		}
	}
}

func TestKittyKeyboardQuery(t *testing.T) {
	for _, flags := range []int{0, 1, 5, 31} {
		t.Run(fmt.Sprint(flags), func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			want := fmt.Sprintf("\x1b[?%du", flags)
			go func() {
				_, _ = e.WriteString(fmt.Sprintf("\x1b[=%du\x1b[?u", flags))
			}()
			if got := readInputs(t, e, len(want)); got != want {
				t.Fatalf("expected %q, got %q", want, got)
			}
		})
	}
}

func TestKittyKeyboardSendKey(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	if _, err := e.WriteString("\x1b[=3u"); err != nil {
		t.Fatal(err)
	}
	want := "\x1b[97;5u\x1b[97;5:3u"
	done := make(chan string, 1)
	go func() { done <- readInputs(t, e, len(want)) }()
	e.SendKeys(uv.KeyPressEvent{Code: 'a', Mod: ModCtrl}, uv.KeyReleaseEvent{Code: 'a', Mod: ModCtrl})
	if got := <-done; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestKittyKeyboardCursorKeysMode(t *testing.T) {
	tests := []struct {
		flags int
		want  string
	}{
		{0, "\x1bOA"},
		{4, "\x1bOA"},
		{1, "\x1b[A"},
		{2, "\x1bOA"},
		{8, "\x1b[A"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.flags), func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(fmt.Sprintf("\x1b[?1h\x1b[=%du", tt.flags)); err != nil {
				t.Fatal(err)
			}
			if got := e.keySequence(uv.KeyPressEvent{Code: KeyUp}); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestKittyKeyboardKeys(t *testing.T) {
	const (
		disambiguate = 1
		events       = 2
		alternates   = 4
		allKeys      = 8
		text         = 16
	)
	press := func(k uv.Key) uv.KeyEvent { return uv.KeyPressEvent(k) }
	release := func(k uv.Key) uv.KeyEvent { return uv.KeyReleaseEvent(k) }
	repeat := func(k uv.Key) uv.KeyEvent { k.IsRepeat = true; return uv.KeyPressEvent(k) }
	const (
		super = uv.ModSuper
		hyper = uv.ModHyper
		caps  = uv.ModCapsLock
		num   = uv.ModNumLock
	)

	tests := []struct {
		name  string
		flags int
		key   uv.KeyEvent
		want  string
	}{
		// Legacy.
		{"no flags press", 0, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x01"},
		{"no flags release", 0, release(uv.Key{Code: 'a', Text: "a"}), ""},
		{"alternates only is legacy", alternates, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x01"},
		{"alternates only release", alternates, release(uv.Key{Code: 'a', Text: "a"}), ""},
		{"text only is legacy", text, press(uv.Key{Code: KeyEscape}), "\x1b"},
		{"alternates and text release", alternates | text, release(uv.Key{Code: 'a', Text: "a"}), ""},

		// Disambiguate escape codes.
		{"escape", disambiguate, press(uv.Key{Code: KeyEscape}), "\x1b[27u"},
		{"alt+escape", disambiguate, press(uv.Key{Code: KeyEscape, Mod: ModAlt}), "\x1b[27;3u"},
		{"alt+a", disambiguate, press(uv.Key{Code: 'a', Mod: ModAlt}), "\x1b[97;3u"},
		{"ctrl+a", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"ctrl+alt+a", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl | ModAlt}), "\x1b[97;7u"},
		{"shift+alt+a", disambiguate, press(uv.Key{Code: 'a', Mod: ModShift | ModAlt}), "\x1b[97;4u"},
		{"ctrl+shift+a", disambiguate, press(uv.Key{Code: 'A', Mod: ModCtrl | ModShift}), "\x1b[97;6u"},
		{"ctrl+space", disambiguate, press(uv.Key{Code: KeySpace, Mod: ModCtrl}), "\x1b[32;5u"},
		{"ctrl+[", disambiguate, press(uv.Key{Code: '[', Mod: ModCtrl}), "\x1b[91;5u"},
		{"ctrl+я", disambiguate, press(uv.Key{Code: 'я', Mod: ModCtrl}), "\x1b[1103;5u"},
		{"super+a", disambiguate, press(uv.Key{Code: 'a', Mod: super}), "\x1b[97;9u"},
		{"hyper+a", disambiguate, press(uv.Key{Code: 'a', Mod: hyper}), "\x1b[97;17u"},
		{"meta+a", disambiguate, press(uv.Key{Code: 'a', Mod: ModMeta}), "\x1b[97;33u"},
		{"all modifiers", disambiguate, press(uv.Key{Code: 'a', Mod: ModShift | ModAlt | ModCtrl | super | hyper | ModMeta | caps | num}), "\x1b[97;256u"},
		{"scroll lock is not a modifier", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl | uv.ModScrollLock}), "\x1b[97;5u"},
		{"ctrl+a with caps lock", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl | caps}), "\x1b[97;69u"},
		{"ctrl+a with num lock", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl | num}), "\x1b[97;133u"},
		{"text", disambiguate, press(uv.Key{Code: 'a', Text: "a"}), "a"},
		{"text without text field", disambiguate, press(uv.Key{Code: 'a'}), "a"},
		{"shifted text", disambiguate, press(uv.Key{Code: 'a', Text: "A", Mod: ModShift}), "A"},
		{"text with caps lock", disambiguate, press(uv.Key{Code: 'a', Text: "A", Mod: caps}), "A"},
		{"text with locks", disambiguate, press(uv.Key{Code: '1', Text: "!", Mod: ModShift | caps | num}), "!"},
		{"multiple runes", disambiguate, press(uv.Key{Code: KeyExtended, Text: "ab"}), "ab"},
		{"alt+multiple runes", disambiguate, press(uv.Key{Code: KeyExtended, Text: "ab", Mod: ModAlt}), "\x1bab"},
		{"enter with num lock", disambiguate, press(uv.Key{Code: KeyEnter, Mod: num}), "\r"},
		{"tab with caps lock", disambiguate, press(uv.Key{Code: KeyTab, Mod: caps}), "\t"},
		{"shift without text", disambiguate, press(uv.Key{Code: 'a', Mod: ModShift}), "\x1b[97;2u"},
		{"enter", disambiguate, press(uv.Key{Code: KeyEnter}), "\r"},
		{"tab", disambiguate, press(uv.Key{Code: KeyTab}), "\t"},
		{"backspace", disambiguate, press(uv.Key{Code: KeyBackspace}), "\x7f"},
		{"shift+tab", disambiguate, press(uv.Key{Code: KeyTab, Mod: ModShift}), "\x1b[9;2u"},
		{"ctrl+enter", disambiguate, press(uv.Key{Code: KeyEnter, Mod: ModCtrl}), "\x1b[13;5u"},
		{"alt+backspace", disambiguate, press(uv.Key{Code: KeyBackspace, Mod: ModAlt}), "\x1b[127;3u"},
		{"release is not reported", disambiguate, release(uv.Key{Code: 'a', Mod: ModCtrl}), ""},
		{"alternates are not reported", disambiguate, press(uv.Key{Code: 'a', Mod: ModCtrl | ModShift, ShiftedCode: 'A', BaseCode: 'q'}), "\x1b[97;6u"},
		{"text is not reported", disambiguate | text, press(uv.Key{Code: 'a', Mod: ModAlt, Text: "å"}), "\x1b[97;3u"},

		// Functional keys.
		{"up", disambiguate, press(uv.Key{Code: KeyUp}), "\x1b[A"},
		{"down", disambiguate, press(uv.Key{Code: KeyDown}), "\x1b[B"},
		{"right", disambiguate, press(uv.Key{Code: KeyRight}), "\x1b[C"},
		{"left", disambiguate, press(uv.Key{Code: KeyLeft}), "\x1b[D"},
		{"begin", disambiguate, press(uv.Key{Code: KeyBegin}), "\x1b[E"},
		{"end", disambiguate, press(uv.Key{Code: KeyEnd}), "\x1b[F"},
		{"home", disambiguate, press(uv.Key{Code: KeyHome}), "\x1b[H"},
		{"ctrl+up", disambiguate, press(uv.Key{Code: KeyUp, Mod: ModCtrl}), "\x1b[1;5A"},
		{"up with caps lock", disambiguate, press(uv.Key{Code: KeyUp, Mod: caps}), "\x1b[1;65A"},
		{"up alternates are not reported", disambiguate | alternates, press(uv.Key{Code: KeyUp, Mod: ModShift, BaseCode: 'a'}), "\x1b[1;2A"},
		{"f1", disambiguate, press(uv.Key{Code: KeyF1}), "\x1b[P"},
		{"f2", disambiguate, press(uv.Key{Code: KeyF2}), "\x1b[Q"},
		{"f3", disambiguate, press(uv.Key{Code: KeyF3}), "\x1b[13~"},
		{"f4", disambiguate, press(uv.Key{Code: KeyF4}), "\x1b[S"},
		{"f5", disambiguate, press(uv.Key{Code: KeyF5}), "\x1b[15~"},
		{"f6", disambiguate, press(uv.Key{Code: KeyF6}), "\x1b[17~"},
		{"f7", disambiguate, press(uv.Key{Code: KeyF7}), "\x1b[18~"},
		{"f8", disambiguate, press(uv.Key{Code: KeyF8}), "\x1b[19~"},
		{"f9", disambiguate, press(uv.Key{Code: KeyF9}), "\x1b[20~"},
		{"f10", disambiguate, press(uv.Key{Code: KeyF10}), "\x1b[21~"},
		{"f11", disambiguate, press(uv.Key{Code: KeyF11}), "\x1b[23~"},
		{"f12", disambiguate, press(uv.Key{Code: KeyF12}), "\x1b[24~"},
		{"shift+f3", disambiguate, press(uv.Key{Code: KeyF3, Mod: ModShift}), "\x1b[13;2~"},
		{"alt+f1", disambiguate, press(uv.Key{Code: KeyF1, Mod: ModAlt}), "\x1b[1;3P"},
		{"insert", disambiguate, press(uv.Key{Code: KeyInsert}), "\x1b[2~"},
		{"delete", disambiguate, press(uv.Key{Code: KeyDelete}), "\x1b[3~"},
		{"page up", disambiguate, press(uv.Key{Code: KeyPgUp}), "\x1b[5~"},
		{"page down", disambiguate, press(uv.Key{Code: KeyPgDown}), "\x1b[6~"},
		{"ctrl+delete", disambiguate, press(uv.Key{Code: KeyDelete, Mod: ModCtrl}), "\x1b[3;5~"},
		{"f13", disambiguate, press(uv.Key{Code: KeyF13}), "\x1b[57376u"},
		{"f35", disambiguate, press(uv.Key{Code: KeyF35}), "\x1b[57398u"},
		{"f36 has no code", disambiguate, press(uv.Key{Code: KeyF36}), ""},
		{"caps lock", allKeys, press(uv.Key{Code: KeyCapsLock}), "\x1b[57358u"},
		{"scroll lock", allKeys, press(uv.Key{Code: KeyScrollLock}), "\x1b[57359u"},
		{"num lock", allKeys, press(uv.Key{Code: KeyNumLock}), "\x1b[57360u"},
		{"print screen", disambiguate, press(uv.Key{Code: KeyPrintScreen}), "\x1b[57361u"},
		{"pause", disambiguate, press(uv.Key{Code: KeyPause}), "\x1b[57362u"},
		{"menu", disambiguate, press(uv.Key{Code: KeyMenu}), "\x1b[57363u"},
		{"find has no code", disambiguate, press(uv.Key{Code: KeyFind}), ""},
		{"select has no code", disambiguate, press(uv.Key{Code: KeySelect}), ""},
		{"extended without text", allKeys, press(uv.Key{Code: KeyExtended}), ""},

		// Keypad keys.
		{"kp0", disambiguate, press(uv.Key{Code: KeyKp0}), "\x1b[57399u"},
		{"kp9", disambiguate, press(uv.Key{Code: KeyKp9}), "\x1b[57408u"},
		{"kp0 text", disambiguate, press(uv.Key{Code: KeyKp0, Text: "0"}), "0"},
		{"kp decimal", disambiguate, press(uv.Key{Code: KeyKpDecimal}), "\x1b[57409u"},
		{"kp divide", disambiguate, press(uv.Key{Code: KeyKpDivide}), "\x1b[57410u"},
		{"kp multiply", disambiguate, press(uv.Key{Code: KeyKpMultiply}), "\x1b[57411u"},
		{"kp minus", disambiguate, press(uv.Key{Code: KeyKpMinus}), "\x1b[57412u"},
		{"kp plus", disambiguate, press(uv.Key{Code: KeyKpPlus}), "\x1b[57413u"},
		{"kp enter", disambiguate, press(uv.Key{Code: KeyKpEnter}), "\x1b[57414u"},
		{"kp equal", disambiguate, press(uv.Key{Code: KeyKpEqual}), "\x1b[57415u"},
		{"kp separator", disambiguate, press(uv.Key{Code: KeyKpSep}), "\x1b[57416u"},
		{"kp comma", disambiguate, press(uv.Key{Code: KeyKpComma}), "\x1b[57416u"},
		{"kp left", disambiguate, press(uv.Key{Code: KeyKpLeft}), "\x1b[57417u"},
		{"kp right", disambiguate, press(uv.Key{Code: KeyKpRight}), "\x1b[57418u"},
		{"kp up", disambiguate, press(uv.Key{Code: KeyKpUp}), "\x1b[57419u"},
		{"kp down", disambiguate, press(uv.Key{Code: KeyKpDown}), "\x1b[57420u"},
		{"kp page up", disambiguate, press(uv.Key{Code: KeyKpPgUp}), "\x1b[57421u"},
		{"kp page down", disambiguate, press(uv.Key{Code: KeyKpPgDown}), "\x1b[57422u"},
		{"kp home", disambiguate, press(uv.Key{Code: KeyKpHome}), "\x1b[57423u"},
		{"kp end", disambiguate, press(uv.Key{Code: KeyKpEnd}), "\x1b[57424u"},
		{"kp insert", disambiguate, press(uv.Key{Code: KeyKpInsert}), "\x1b[57425u"},
		{"kp delete", disambiguate, press(uv.Key{Code: KeyKpDelete}), "\x1b[57426u"},
		{"kp begin", disambiguate, press(uv.Key{Code: KeyKpBegin}), "\x1b[57427u"},
		{"ctrl+kp enter", disambiguate, press(uv.Key{Code: KeyKpEnter, Mod: ModCtrl}), "\x1b[57414;5u"},

		// Media and modifier keys.
		{"media play", disambiguate, press(uv.Key{Code: KeyMediaPlay}), "\x1b[57428u"},
		{"media play pause", disambiguate, press(uv.Key{Code: KeyMediaPlayPause}), "\x1b[57430u"},
		{"media record", disambiguate, press(uv.Key{Code: KeyMediaRecord}), "\x1b[57437u"},
		{"lower volume", disambiguate, press(uv.Key{Code: KeyLowerVol}), "\x1b[57438u"},
		{"mute", disambiguate, press(uv.Key{Code: KeyMute}), "\x1b[57440u"},
		{"left shift is not reported", disambiguate, press(uv.Key{Code: KeyLeftShift, Mod: ModShift}), ""},
		{"caps lock is not reported", disambiguate | events, release(uv.Key{Code: KeyCapsLock}), ""},
		{"left shift", allKeys, press(uv.Key{Code: KeyLeftShift, Mod: ModShift}), "\x1b[57441;2u"},
		{"left ctrl", allKeys, press(uv.Key{Code: KeyLeftCtrl, Mod: ModCtrl}), "\x1b[57442;5u"},
		{"left alt", allKeys, press(uv.Key{Code: KeyLeftAlt, Mod: ModAlt}), "\x1b[57443;3u"},
		{"left super", allKeys, press(uv.Key{Code: KeyLeftSuper, Mod: super}), "\x1b[57444;9u"},
		{"left hyper", allKeys, press(uv.Key{Code: KeyLeftHyper, Mod: hyper}), "\x1b[57445;17u"},
		{"left meta", allKeys, press(uv.Key{Code: KeyLeftMeta, Mod: ModMeta}), "\x1b[57446;33u"},
		{"right shift", allKeys, press(uv.Key{Code: KeyRightShift, Mod: ModShift}), "\x1b[57447;2u"},
		{"right ctrl", allKeys, press(uv.Key{Code: KeyRightCtrl, Mod: ModCtrl}), "\x1b[57448;5u"},
		{"iso level 3 shift", allKeys, press(uv.Key{Code: KeyIsoLevel3Shift}), "\x1b[57453u"},
		{"iso level 5 shift", allKeys, press(uv.Key{Code: KeyIsoLevel5Shift}), "\x1b[57454u"},
		{"left shift release", allKeys | events, release(uv.Key{Code: KeyLeftShift}), "\x1b[57441;1:3u"},

		// Event types.
		{"press", disambiguate | events, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"repeat", disambiguate | events, repeat(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5:2u"},
		{"release", disambiguate | events, release(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5:3u"},
		{"repeat without events", disambiguate, repeat(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"text press", disambiguate | events, press(uv.Key{Code: 'a', Text: "a"}), "a"},
		{"text repeat", disambiguate | events, repeat(uv.Key{Code: 'a', Text: "a"}), "a"},
		{"text release", disambiguate | events, release(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:3u"},
		{"shifted text release", disambiguate | events, release(uv.Key{Code: 'a', Text: "A", Mod: ModShift}), "\x1b[97;2:3u"},
		{"release with caps lock", disambiguate | events, release(uv.Key{Code: 'a', Text: "A", Mod: caps}), "\x1b[97;65:3u"},
		{"enter repeat", disambiguate | events, repeat(uv.Key{Code: KeyEnter}), "\r"},
		{"enter release", disambiguate | events, release(uv.Key{Code: KeyEnter}), ""},
		{"tab release", disambiguate | events, release(uv.Key{Code: KeyTab}), ""},
		{"backspace release", disambiguate | events, release(uv.Key{Code: KeyBackspace}), ""},
		{"shift+tab release", disambiguate | events, release(uv.Key{Code: KeyTab, Mod: ModShift}), "\x1b[9;2:3u"},
		{"escape release", disambiguate | events, release(uv.Key{Code: KeyEscape}), "\x1b[27;1:3u"},
		{"up press", disambiguate | events, press(uv.Key{Code: KeyUp}), "\x1b[A"},
		{"up repeat", disambiguate | events, repeat(uv.Key{Code: KeyUp}), "\x1b[1;1:2A"},
		{"up release", disambiguate | events, release(uv.Key{Code: KeyUp}), "\x1b[1;1:3A"},
		{"ctrl+up release with caps lock", disambiguate | events, release(uv.Key{Code: KeyUp, Mod: ModCtrl | caps}), "\x1b[1;69:3A"},
		{"f3 release", disambiguate | events, release(uv.Key{Code: KeyF3}), "\x1b[13;1:3~"},
		{"f1 release", disambiguate | events, release(uv.Key{Code: KeyF1}), "\x1b[1;1:3P"},
		{"events only press", events, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x01"},
		{"events only text press", events, press(uv.Key{Code: 'a', Text: "a"}), "a"},
		{"events only escape press", events, press(uv.Key{Code: KeyEscape}), "\x1b"},
		{"events only repeat", events, repeat(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5:2u"},
		{"events only release", events, release(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5:3u"},
		{"events only text release", events, release(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:3u"},
		{"events only enter release", events, release(uv.Key{Code: KeyEnter}), ""},
		{"events only up repeat", events, repeat(uv.Key{Code: KeyUp}), "\x1b[1;1:2A"},
		{"events only up release", events, release(uv.Key{Code: KeyUp}), "\x1b[1;1:3A"},
		{"release is ignored without events", allKeys, release(uv.Key{Code: 'a', Text: "a"}), ""},

		// Alternate keys.
		{"shifted key", disambiguate | alternates, press(uv.Key{Code: 'a', Mod: ModCtrl | ModShift, ShiftedCode: 'A'}), "\x1b[97:65;6u"},
		{"shifted key without shift", disambiguate | alternates, press(uv.Key{Code: 'a', Mod: ModCtrl, ShiftedCode: 'A'}), "\x1b[97;5u"},
		{"base key", disambiguate | alternates, press(uv.Key{Code: 'я', Mod: ModCtrl, BaseCode: 'z'}), "\x1b[1103::122;5u"},
		{"shifted and base keys", disambiguate | alternates, press(uv.Key{Code: 'a', Mod: ModCtrl | ModShift, ShiftedCode: 'A', BaseCode: 'q'}), "\x1b[97:65:113;6u"},
		{"base key with shift", disambiguate | alternates, press(uv.Key{Code: 'я', Mod: ModCtrl | ModShift, BaseCode: 'z'}), "\x1b[1103::122;6u"},
		{"alternates without any", disambiguate | alternates, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"alternates with release", disambiguate | events | alternates, release(uv.Key{Code: 'a', Mod: ModCtrl | ModShift, ShiftedCode: 'A'}), "\x1b[97:65;6:3u"},
		{"alternates of escape", disambiguate | alternates, press(uv.Key{Code: KeyEscape, BaseCode: 'q'}), "\x1b[27::113u"},
		{"alternates of text", disambiguate | alternates, press(uv.Key{Code: 'a', Text: "A", Mod: ModShift, ShiftedCode: 'A'}), "A"},
		{"alternates of all keys", allKeys | alternates, press(uv.Key{Code: 'a', Mod: ModShift, ShiftedCode: 'A'}), "\x1b[97:65;2u"},

		// Report all keys as escape codes.
		{"all keys text", allKeys, press(uv.Key{Code: 'a', Text: "a"}), "\x1b[97u"},
		{"all keys text without text field", allKeys, press(uv.Key{Code: 'a'}), "\x1b[97u"},
		{"all keys shifted text", allKeys, press(uv.Key{Code: 'a', Text: "A", Mod: ModShift}), "\x1b[97;2u"},
		{"all keys caps lock", allKeys, press(uv.Key{Code: 'a', Text: "A", Mod: caps}), "\x1b[97;65u"},
		{"all keys space", allKeys, press(uv.Key{Code: KeySpace, Text: " "}), "\x1b[32u"},
		{"all keys enter", allKeys, press(uv.Key{Code: KeyEnter}), "\x1b[13u"},
		{"all keys tab", allKeys, press(uv.Key{Code: KeyTab}), "\x1b[9u"},
		{"all keys backspace", allKeys, press(uv.Key{Code: KeyBackspace}), "\x1b[127u"},
		{"all keys escape", allKeys, press(uv.Key{Code: KeyEscape}), "\x1b[27u"},
		{"all keys up", allKeys, press(uv.Key{Code: KeyUp}), "\x1b[A"},
		{"all keys ctrl+a", allKeys, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"all keys repeat", allKeys, repeat(uv.Key{Code: 'a', Text: "a"}), "\x1b[97u"},
		{"all keys and events press", allKeys | events, press(uv.Key{Code: 'a', Text: "a"}), "\x1b[97u"},
		{"all keys and events repeat", allKeys | events, repeat(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:2u"},
		{"all keys and events release", allKeys | events, release(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:3u"},
		{"all keys enter release", allKeys | events, release(uv.Key{Code: KeyEnter}), "\x1b[13;1:3u"},
		{"all keys tab release", allKeys | events, release(uv.Key{Code: KeyTab}), "\x1b[9;1:3u"},
		{"all keys backspace release", allKeys | events, release(uv.Key{Code: KeyBackspace}), "\x1b[127;1:3u"},
		{"all keys shift+tab", allKeys, press(uv.Key{Code: KeyTab, Mod: ModShift}), "\x1b[9;2u"},
		{"all keys enter with num lock", allKeys, press(uv.Key{Code: KeyEnter, Mod: num}), "\x1b[13;129u"},
		{"all keys multiple runes", allKeys, press(uv.Key{Code: KeyExtended, Text: "ab"}), "ab"},
		{"all keys text without key", allKeys, press(uv.Key{Text: "å"}), "å"},
		{"all keys multiple runes release", allKeys | events, release(uv.Key{Code: KeyExtended, Text: "ab"}), ""},

		// Associated text.
		{"associated text", allKeys | text, press(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;;97u"},
		{"associated text without text field", allKeys | text, press(uv.Key{Code: 'a'}), "\x1b[97;;97u"},
		{"associated shifted text", allKeys | text, press(uv.Key{Code: 'a', Text: "A", Mod: ModShift}), "\x1b[97;2;65u"},
		{"associated text of caps lock", allKeys | text, press(uv.Key{Code: 'a', Text: "A", Mod: caps}), "\x1b[97;65;65u"},
		{"associated text of space", allKeys | text, press(uv.Key{Code: KeySpace, Text: " "}), "\x1b[32;;32u"},
		{"associated text without key", allKeys | text, press(uv.Key{Text: "å"}), "\x1b[0;;229u"},
		{"associated text of multiple runes", allKeys | text, press(uv.Key{Code: KeyExtended, Text: "ab"}), "\x1b[0;;97:98u"},
		{"associated text of keypad", allKeys | text, press(uv.Key{Code: KeyKp0, Text: "0"}), "\x1b[57399;;48u"},
		{"associated text of control code", allKeys | text, press(uv.Key{Code: KeyEnter, Text: "\r"}), "\x1b[13u"},
		{"associated text without any", allKeys | text, press(uv.Key{Code: 'a', Mod: ModCtrl}), "\x1b[97;5u"},
		{"associated text of repeat", allKeys | text | events, repeat(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:2;97u"},
		{"associated text of press", allKeys | text | events, press(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;;97u"},
		{"associated text of release", allKeys | text | events, release(uv.Key{Code: 'a', Text: "a"}), "\x1b[97;1:3u"},
		{"associated text with alternates", allKeys | text | alternates, press(uv.Key{Code: 'a', Text: "A", Mod: ModShift, ShiftedCode: 'A', BaseCode: 'q'}), "\x1b[97:65:113;2;65u"},
		{"text is only sent with all keys", disambiguate | text, press(uv.Key{Code: KeyEscape, Mod: ModAlt, Text: "x"}), "\x1b[27;3u"},
		{"key without text or code", allKeys | text, press(uv.Key{}), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			if _, err := e.WriteString(fmt.Sprintf("\x1b[=%du", tt.flags)); err != nil {
				t.Fatal(err)
			}
			if got := e.keySequence(tt.key); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
