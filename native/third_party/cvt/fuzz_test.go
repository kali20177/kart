package cvt

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// fuzzSeeds are sequences that stress the parameter handling, the clamping
// of counts, wide characters at the margins, and screen switches.
var fuzzSeeds = func() []string {
	seeds := []string{
		"\x1b[?1049h\x1b[1;1H\x1b[?1049l",
		"\x1b[?47h\x00\x1b[?47l\x00\x1b[?1047h\x00\x1b[?1047l",
		"\x1b[?1049h\x00\x00\x00\x1b[?1049l",
		"\x1b[5;2r\x1b[3;3r\x1b[2;2r\x1b[r\x1b[0;0r\x1b[99999999;99999999r",
		"\x1b[?69h\x1b[3;2s\x1b[2;3s\x1b[99999999;99999999s\x1b[s\x1b[?69l\x1b[s",
		"\x1b[?6h\x1b[2;3r\x1b[99999999;99999999H\x1b[?6l",
		"\x1b[?69h\x1b[2;4s\x1b[?6h\x1b[1;1Habcdefgh\x1b[99999999C\x1b[5@\x1b[5P\r\n",
		"\x1b[?69h\x1b[2;4s\x1b[2;3r\x1b[99999999@\x1b[99999999P\x1b[99999999L\x1b[99999999M\x1b[99999999X",
		"日本語日本語\x1b[3D日\x1b[2G本\x1b[1G語",
		"e\u0301\u0301\u0301\x1b[1Ge\u0301👍🏽🇺🇸\u200d\u200d👨\u200d👩\u200d👧",
		"\x1b[?2027h日\u0301👍🏽\x1b[?2027l日\u0301",
		"a\x1b[99999999b\x1b[b\x1b[0b\x1b[3;1;2b\x1b[99999999b",
		"日\x1b[99999999b",
		"a\x1b[99999999@\x1b[99999999P\x1b[99999999X\x1b[99999999L\x1b[99999999M",
		"a\x1b[99999999S\x1b[99999999T\x1b[99999999C\x1b[99999999D\x1b[99999999A\x1b[99999999B",
		"a\x1b[99999999I\x1b[99999999Z\x1b[99999999E\x1b[99999999F\x1b[99999999G\x1b[99999999d",
		"\t\t\x1bH\x1b[g\x1b[3g\x1b[0g\x1b[2I\x1b[2Z\x1b[?5W",
		"\x1b[?3h\x1b[?3l\x1b[?40h\x1b[?3h\x1b[?3l\x1b[?1049h\x1b[?3h\x1b[?3l",
		"\x1b[8;99999999;99999999t\x1b[18t\x1b[19t\x1b[14t\x1b[16t\x1b[22t\x1b[23t",
		"\x1b[?2048h\x1b[?1000h\x1b[?1006h\x1b[?2004h\x1b[?1004h\x1b[?25h\x1b[?7l\x1b[?7h",
		"\x1b[?7l\x1b[?4h日日日\x1b[?4l\x1b[4h\x1b[20h\x1b[1Gabc\x1b[4l",
		"\x1b[0c\x1b[>c\x1b[=c\x1b[5n\x1b[6n\x1b[?6n\x1b[0x\x1b[?996n\x1b[?u\x1b[>q\x1b[$p\x1b[?$p",
		"\x1b[1;1H\x1b[1J\x1b[2J\x1b[3J\x1b[0J\x1b[1K\x1b[2K\x1b[?2J\x1b[?1K\x1b#8\x1b[1;1;1;1;1$z",
		"\x1b[1;2;3;4$r\x1b[1;1;99999999;99999999$x\x1b[99999999;1;1;1;1;1;1$v\x1b[1;1;1;1;1;1;1;1$}",
		"\x1bD\x1bM\x1bE\x1bc\x1b7\x1b8\x1b=\x1b>\x1b(0\x1b)B\x1b*A\x1b+0\x0e\x0f\x1bn\x1bo\x1b~\x1b}\x1b|\x1bN\x1bO",
		"\x1b[38;2;999;999;999m\x1b[48;5;999m\x1b[38:2::1:2:3m\x1b[4:9m\x1b[38;2m\x1b[58;5m\x1b[38;99999999m\x1b[m",
		"\x1b]0;" + strings.Repeat("x", 1<<16) + "\x07\x1b]8;;" + strings.Repeat("y", 1<<12) + "\x1b\\z\x1b]8;;\x1b\\",
		"\x1b]52;c;" + strings.Repeat("QUJD", 1<<12) + "\x07\x1b]52;c;?\x07\x1b]52;;!\x07\x1b]52;c;a\x07",
		"\x1b]4;1;rgb:ff/ff/ff;999;?;-1;?\x07\x1b]104;999;1\x07\x1b]10;?\x07\x1b]11;rgb:1/2/3\x07\x1b]12;#fff\x07\x1b]110\x07\x1b]7;file:///%zz\x07\x1b]133;A\x07\x1b]9;4;9;999\x07",
		"\x1bP" + strings.Repeat("1;2;3", 1<<14) + "q\x1b\\\x1bP$qm\x1b\\\x1bP$q\"p\x1b\\\x1bP+q544e\x1b\\\x1bP1$r\x1b\\\x1bPzzz\x1b\\",
		"\x1bP0;1;q\"1;1;30;40#1;2;100;0;0#2;1;120;50;100#1!5~$#2!3?~-#99999999;2;1;1;1!999999999~\x1b\\\x1b[3;3Hab\x1b[1J\x1b[?80h\x1bPq!3~\x1b\\\x1b[?1;3;2S\x1b[?2;1;0S",
		"\x1bP9q\"1;1;99999;99999\x1b\\\x1b[5;5H\x1bPq" + strings.Repeat("-", 1<<10) + "\x1b\\\x1b[2J\x1bPq#1;2;1;1;1~\x1b\\日\x1b[4h\x1b[2X\x1b[2@\x1b[2P",
		"\x1bPq#1;2;100;0;0~~~-~~~\x1b\\\x1b[2;2H\x1bPq~~~\x1b\\\x1b[2;2r\x1b[?69h\x1b[2;3s\x1b[1;1;4;4$z\x1b[2;3;1;1;1;1;1;3$v\x1b[?1049h\x1bPq~\x1b\\\x1b[?1049l",
		"\x1b_" + strings.Repeat("G", 1<<16) + "\x1b\\\x1b_Ga=T,f=24,s=99999999,v=99999999;AAAA\x1b\\\x1b^pm\x1b\\\x1bXsos\x1b\\",
		"\x1b[" + strings.Repeat("1;", 1<<10) + "H\x1b[" + strings.Repeat("1:", 1<<10) + "m\x1b[" + strings.Repeat("9", 1<<10) + "A",
		"\xff\xfe\xc0\xaf\xe0\x80\x80\xed\xa0\x80\xf4\x90\x80\x80\xf8\x88\x80\x80\x80\xc2\x1b[A\xe2\x82\x1b[A\xf0\x9f\x91",
		"\x9b1;1H\x90q\x9c\x9d0;t\x07\x9f\x9e\x98\x84\x85\x88",
		"\x1b[?9h\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1005h\x1b[?1006h\x1b[?1015h\x1b[?1016h\x1b[?1l",
	}
	for final := byte(0x40); final <= 0x7e; final++ {
		for _, params := range []string{"", "0", "99999999", "1;2;3;4;5;6;7;8;9;10;11;12;13;14;15;16;17;18", "?", "?99999999", ">1", "=1", "1 ", "1$", "1\"", "1;;;1"} {
			seeds = append(seeds, fmt.Sprintf("日a\x1b[%s%c", params, final))
		}
	}
	return seeds
}()

func FuzzWrite(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(uint8(i%11+1), uint8(i%7+1), []byte(s))
		f.Add(uint8(40), uint8(24), []byte(s))
	}
	f.Add(uint8(1), uint8(1), []byte("\x00\x01\x02\x01\x03\x04\x05"))

	f.Fuzz(func(t *testing.T, w, h uint8, data []byte) {
		start := time.Now()
		e := NewEmulator(int(w%65), int(h%33))
		e.SetScrollbackSize(int(w % 8))
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = io.Copy(io.Discard, e)
		}()
		defer func() {
			_ = e.Close()
			<-done
		}()

		// The input is split at NUL bytes into chunks. A chunk's first byte
		// picks what is done after the rest of the chunk is written.
		for i, chunk := range bytes.Split(data, []byte{0}) {
			var op byte
			if len(chunk) > 0 {
				op, chunk = chunk[0], chunk[1:]
			}
			_, _ = e.Write(chunk)
			switch op % 8 {
			case 0:
				e.Resize(int(op>>3)%40, int(op>>3)%20+i%3%2)
			case 1:
				e.setAltScreenMode(!e.IsAltScreen())
			case 2:
				e.SendKey(uv.KeyPressEvent{Code: rune(op), Mod: uv.KeyMod(op >> 3)})
				e.SendKey(uv.KeyPressEvent{Code: rune(op) << 8, Text: string(rune(op)), Mod: uv.KeyMod(op)})
			case 3:
				e.SendMouse(MouseClick{X: int(op) - 64, Y: i - 2, Button: MouseButton(op >> 3)})
				e.SendMouse(MouseMotion{X: int(op) << 8, Y: int(op) << 8, Button: MouseButton(op >> 3)})
				e.SendMouse(MouseWheel{X: int(op), Y: int(op), Button: MouseButton(op >> 3)})
			case 4:
				e.Paste(string(chunk))
			case 5:
				e.SendText(string(chunk))
			}
			checkInvariants(t, e)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("took %v for %dx%d %q", d, w, h, data)
		}
	})
}

// checkInvariants reads back everything the emulator exposes, and fails if
// the cursor has left the screen.
func checkInvariants(t *testing.T, e *Emulator) {
	t.Helper()
	w, h := e.Width(), e.Height()
	if p := e.CursorPosition(); w > 0 && h > 0 && (p.X < 0 || p.X >= w || p.Y < 0 || p.Y >= h) {
		t.Fatalf("cursor %v outside %dx%d", p, w, h)
	}
	_ = e.Render()
	_ = e.String()
	_ = e.Touched()
	scr := uv.NewScreenBuffer(w, h)
	e.Draw(scr, scr.Bounds())
	for y := range h {
		for x := range w {
			_ = e.CellAt(x, y)
		}
	}
	e.CellAt(-1, -1)
	e.CellAt(w, h)
	for y := range e.ScrollbackLen() {
		for x := range w + 1 {
			_ = e.ScrollbackCellAt(x, y)
		}
	}
	_ = e.Scrollback().Lines()
}
