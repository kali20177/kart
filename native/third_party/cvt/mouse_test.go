package cvt

import (
	"strconv"
	"testing"
)

func TestMouseSequence(t *testing.T) {
	const (
		x10    = 9
		normal = 1000
		button = 1002
		anyEv  = 1003
		sgr    = 1006
	)

	tests := []struct {
		name  string
		modes []int
		event Mouse
		want  string
	}{
		// X10.
		{"x10 left press", []int{x10}, MouseClick{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M \"#"},
		{"x10 right press", []int{x10}, MouseClick{X: 1, Y: 2, Button: MouseRight}, "\x1b[M\"\"#"},
		{"x10 press ignores modifiers", []int{x10}, MouseClick{X: 1, Y: 2, Button: MouseLeft, Mod: ModShift | ModAlt | ModCtrl}, "\x1b[M \"#"},
		{"x10 release", []int{x10}, MouseRelease{X: 1, Y: 2, Button: MouseLeft}, ""},
		{"x10 wheel", []int{x10}, MouseWheel{X: 1, Y: 2, Button: MouseWheelUp}, ""},
		{"x10 extra button", []int{x10}, MouseClick{X: 1, Y: 2, Button: MouseBackward}, ""},
		{"x10 motion", []int{x10}, MouseMotion{X: 1, Y: 2, Button: MouseLeft}, ""},
		{"x10 sgr press", []int{x10, sgr}, MouseClick{X: 1, Y: 2, Button: MouseLeft, Mod: ModCtrl}, "\x1b[<0;2;3M"},
		{"x10 sgr release", []int{x10, sgr}, MouseRelease{X: 1, Y: 2, Button: MouseLeft}, ""},

		// Normal.
		{"normal left press", []int{normal}, MouseClick{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M \"#"},
		{"normal release is button 3", []int{normal}, MouseRelease{X: 1, Y: 2, Button: MouseRight}, "\x1b[M#\"#"},
		{"normal modifiers", []int{normal}, MouseClick{X: 1, Y: 2, Button: MouseLeft, Mod: ModShift | ModAlt | ModCtrl}, "\x1b[M<\"#"},
		{"normal wheel up", []int{normal}, MouseWheel{X: 1, Y: 2, Button: MouseWheelUp}, "\x1b[M`\"#"},
		{"normal wheel right", []int{normal}, MouseWheel{X: 1, Y: 2, Button: MouseWheelRight}, "\x1b[Mc\"#"},
		{"normal wheel release", []int{normal}, MouseRelease{X: 1, Y: 2, Button: MouseWheelDown}, ""},
		{"normal extra button press", []int{normal}, MouseClick{X: 1, Y: 2, Button: MouseBackward}, "\x1b[M\xa0\"#"},
		{"normal extra button release", []int{normal}, MouseRelease{X: 1, Y: 2, Button: MouseButton11}, "\x1b[M#\"#"},
		{"normal motion with button", []int{normal}, MouseMotion{X: 1, Y: 2, Button: MouseLeft}, ""},
		{"normal motion without button", []int{normal}, MouseMotion{X: 1, Y: 2}, ""},
		{"normal invalid button", []int{normal}, MouseClick{X: 1, Y: 2, Button: MouseButton11 + 1}, ""},
		{"normal clamps x and y", []int{normal}, MouseClick{X: 300, Y: 1000, Button: MouseLeft}, "\x1b[M \xff\xff"},
		{"normal last encodable cell", []int{normal}, MouseClick{X: 222, Y: 222, Button: MouseLeft}, "\x1b[M \xff\xff"},
		{"normal first unencodable cell", []int{normal}, MouseClick{X: 223, Y: 223, Button: MouseLeft}, "\x1b[M \xff\xff"},
		{"normal clamps negative", []int{normal}, MouseClick{X: -5, Y: -1, Button: MouseLeft}, "\x1b[M !!"},
		{"normal utf8-looking column", []int{normal}, MouseClick{X: 100, Y: 100, Button: MouseLeft}, "\x1b[M \x85\x85"},
		{"normal sgr press", []int{normal, sgr}, MouseClick{X: 1, Y: 2, Button: MouseMiddle}, "\x1b[<1;2;3M"},
		{"normal sgr release keeps button", []int{normal, sgr}, MouseRelease{X: 1, Y: 2, Button: MouseRight}, "\x1b[<2;2;3m"},
		{"normal sgr modifiers", []int{normal, sgr}, MouseClick{X: 1, Y: 2, Button: MouseLeft, Mod: ModShift | ModAlt | ModCtrl}, "\x1b[<28;2;3M"},
		{"normal sgr wheel", []int{normal, sgr}, MouseWheel{X: 1, Y: 2, Button: MouseWheelDown}, "\x1b[<65;2;3M"},
		{"normal sgr wheel release", []int{normal, sgr}, MouseRelease{X: 1, Y: 2, Button: MouseWheelDown}, ""},
		{"normal sgr extra button press", []int{normal, sgr}, MouseClick{X: 1, Y: 2, Button: MouseForward}, "\x1b[<129;2;3M"},
		{"normal sgr extra button release", []int{normal, sgr}, MouseRelease{X: 1, Y: 2, Button: MouseButton10}, "\x1b[<130;2;3m"},
		{"normal sgr large coordinates", []int{normal, sgr}, MouseClick{X: 300, Y: 1000, Button: MouseLeft}, "\x1b[<0;301;1001M"},
		{"normal sgr motion", []int{normal, sgr}, MouseMotion{X: 1, Y: 2, Button: MouseLeft}, ""},

		// Button-event.
		{"button press", []int{button}, MouseClick{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M \"#"},
		{"button release", []int{button}, MouseRelease{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M#\"#"},
		{"button drag", []int{button}, MouseMotion{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M@\"#"},
		{"button drag modifiers", []int{button}, MouseMotion{X: 1, Y: 2, Button: MouseRight, Mod: ModShift}, "\x1b[MF\"#"},
		{"button motion without button", []int{button}, MouseMotion{X: 1, Y: 2}, ""},
		{"button sgr drag", []int{button, sgr}, MouseMotion{X: 1, Y: 2, Button: MouseMiddle}, "\x1b[<33;2;3M"},
		{"button sgr extra button drag", []int{button, sgr}, MouseMotion{X: 1, Y: 2, Button: MouseBackward}, "\x1b[<160;2;3M"},
		{"button sgr motion without button", []int{button, sgr}, MouseMotion{X: 1, Y: 2}, ""},

		// Any-event.
		{"any press", []int{anyEv}, MouseClick{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M \"#"},
		{"any release", []int{anyEv}, MouseRelease{X: 1, Y: 2, Button: MouseLeft}, "\x1b[M#\"#"},
		{"any drag", []int{anyEv}, MouseMotion{X: 1, Y: 2, Button: MouseRight}, "\x1b[MB\"#"},
		{"any motion without button", []int{anyEv}, MouseMotion{X: 1, Y: 2}, "\x1b[MC\"#"},
		{"any motion without button modifiers", []int{anyEv}, MouseMotion{X: 1, Y: 2, Mod: ModCtrl}, "\x1b[MS\"#"},
		{"any motion clamps", []int{anyEv}, MouseMotion{X: 500, Y: 500}, "\x1b[MC\xff\xff"},
		{"any sgr motion without button", []int{anyEv, sgr}, MouseMotion{X: 1, Y: 2}, "\x1b[<35;2;3M"},
		{"any sgr drag", []int{anyEv, sgr}, MouseMotion{X: 1, Y: 2, Button: MouseLeft}, "\x1b[<32;2;3M"},
		{"any sgr motion modifiers", []int{anyEv, sgr}, MouseMotion{X: 1, Y: 2, Mod: ModShift | ModAlt}, "\x1b[<47;2;3M"},

		// Mode precedence and disabled reporting.
		{"highest mode wins", []int{normal, anyEv, x10}, MouseMotion{X: 1, Y: 2}, "\x1b[MC\"#"},
		{"no tracking mode", []int{sgr}, MouseClick{X: 1, Y: 2, Button: MouseLeft}, ""},
		{"no mode at all", nil, MouseClick{X: 1, Y: 2, Button: MouseLeft}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 10)
			for _, m := range tt.modes {
				e.Write([]byte("\x1b[?" + strconv.Itoa(m) + "h"))
			}
			if got := e.mouseSequence(tt.event); got != tt.want {
				t.Errorf("mouseSequence(%v) = %q, want %q", tt.event, got, tt.want)
			}
		})
	}
}

func TestSendMouseSgrPixel(t *testing.T) {
	click := func(x, y int) Mouse { return MouseClick{X: x, Y: y, Button: MouseLeft} }
	tests := []struct {
		name  string
		modes string
		cell  [2]int // set if non-zero
		mouse Mouse
		want  string
	}{
		{"press", "\x1b[?1000h\x1b[?1016h", [2]int{}, click(4, 2), "\x1b[<0;41;41M"},
		{"release", "\x1b[?1000h\x1b[?1016h", [2]int{}, MouseRelease{X: 4, Y: 2, Button: MouseLeft}, "\x1b[<0;41;41m"},
		{"motion", "\x1b[?1003h\x1b[?1016h", [2]int{}, MouseMotion{X: 4, Y: 2, Button: MouseLeft}, "\x1b[<32;41;41M"},
		{"wheel", "\x1b[?1000h\x1b[?1016h", [2]int{}, MouseWheel{X: 4, Y: 2, Button: MouseWheelUp}, "\x1b[<64;41;41M"},
		{"origin", "\x1b[?1000h\x1b[?1016h", [2]int{}, click(0, 0), "\x1b[<0;1;1M"},
		{"far cell", "\x1b[?1000h\x1b[?1016h", [2]int{}, click(300, 100), "\x1b[<0;3001;2001M"},
		{"custom cell press", "\x1b[?1000h\x1b[?1016h", [2]int{7, 15}, click(4, 2), "\x1b[<0;29;31M"},
		{"custom cell release", "\x1b[?1000h\x1b[?1016h", [2]int{7, 15}, MouseRelease{X: 4, Y: 2, Button: MouseLeft}, "\x1b[<0;29;31m"},
		{"custom cell motion", "\x1b[?1003h\x1b[?1016h", [2]int{7, 15}, MouseMotion{X: 4, Y: 2, Button: MouseLeft}, "\x1b[<32;29;31M"},
		{"custom cell wheel", "\x1b[?1000h\x1b[?1016h", [2]int{7, 15}, MouseWheel{X: 4, Y: 2, Button: MouseWheelDown}, "\x1b[<65;29;31M"},
		{"custom cell origin", "\x1b[?1000h\x1b[?1016h", [2]int{7, 15}, click(0, 0), "\x1b[<0;1;1M"},
		{"custom far cell", "\x1b[?1000h\x1b[?1016h", [2]int{7, 15}, click(300, 100), "\x1b[<0;2101;1501M"},
		{"sgr uses cells", "\x1b[?1000h\x1b[?1006h", [2]int{7, 15}, click(4, 2), "\x1b[<0;5;3M"},
		{"sgr then pixel", "\x1b[?1000h\x1b[?1006h\x1b[?1016h", [2]int{}, click(4, 2), "\x1b[<0;41;41M"},
		{"pixel then sgr", "\x1b[?1000h\x1b[?1016h\x1b[?1006h", [2]int{}, click(4, 2), "\x1b[<0;5;3M"},
		{"reset sgr keeps pixel", "\x1b[?1000h\x1b[?1016h\x1b[?1006l", [2]int{}, click(4, 2), "\x1b[<0;41;41M"},
		{"reset pixel keeps sgr", "\x1b[?1000h\x1b[?1006h\x1b[?1016l", [2]int{}, click(4, 2), "\x1b[<0;5;3M"},
		{"reset pixel", "\x1b[?1000h\x1b[?1016h\x1b[?1016l", [2]int{}, click(4, 2), "\x1b[M %#"},
		{"reset sgr after pixel then sgr", "\x1b[?1000h\x1b[?1016h\x1b[?1006h\x1b[?1016l", [2]int{}, click(4, 2), "\x1b[<0;5;3M"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			if tt.cell != [2]int{} {
				e.SetCellSize(tt.cell[0], tt.cell[1])
			}
			if _, err := e.WriteString(tt.modes); err != nil {
				t.Fatal(err)
			}
			go e.SendMouse(tt.mouse)
			if got := readInputs(t, e, len(tt.want)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRequestModeSgrPixel(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"default", "\x1b[?1016$p", "\x1b[?1016;2$y"},
		{"set", "\x1b[?1016h\x1b[?1016$p", "\x1b[?1016;1$y"},
		{"reset", "\x1b[?1016h\x1b[?1016l\x1b[?1016$p", "\x1b[?1016;2$y"},
		{"sgr set after pixel", "\x1b[?1016h\x1b[?1006h\x1b[?1016$p", "\x1b[?1016;2$y"},
		{"pixel set after sgr", "\x1b[?1006h\x1b[?1016h\x1b[?1006$p", "\x1b[?1006;2$y"},
		{"sgr reset keeps pixel", "\x1b[?1016h\x1b[?1006l\x1b[?1016$p", "\x1b[?1016;1$y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			writeAsync(t, e, tt.input)
			if got := readInputs(t, e, len(tt.want)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
