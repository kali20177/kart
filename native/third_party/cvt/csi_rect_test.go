package cvt

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// attrData is the text the attribute cases start from, with the cursor back at
// the top left corner.
const attrData = "aaaaaa\r\naaaaaa\r\naaaaaa\r\naaaaaa\x1b[H"

// attrRows returns the attributes of every cell, a base 32 digit for each: the
// sum of bold 1, underline 2, blink 4, reverse 8 and conceal 16.
func attrRows(e *Emulator) []string {
	var rows []string
	for y := range e.Height() {
		var row strings.Builder
		for x := range e.Width() {
			s := e.CellAt(x, y).Style
			var n int64
			for i, on := range []bool{
				s.Attrs&uv.AttrBold != 0,
				s.Underline != uv.UnderlineNone,
				s.Attrs&uv.AttrBlink != 0,
				s.Attrs&uv.AttrReverse != 0,
				s.Attrs&uv.AttrConceal != 0,
			} {
				if on {
					n += 1 << i
				}
			}
			row.WriteString(strconv.FormatInt(n, 32))
		}
		rows = append(rows, row.String())
	}
	return rows
}

func TestRectAttrs(t *testing.T) {
	const (
		bold     = "\x1b[1m" + attrData + "\x1b[m"
		boldRev  = "\x1b[1;7m" + attrData + "\x1b[m"
		allAttrs = "\x1b[1;4;5;7;8m" + attrData + "\x1b[m"
		margins  = "\x1b[?69h\x1b[2;5s\x1b[2;4r"
		plain    = "000000"
	)
	for _, tc := range []struct {
		name  string
		input string
		want  []string
	}{
		// Change Attributes in Rectangular Area [ansi.DECCARA]
		{"DECCARA Rectangle", attrData + "\x1b[2*x\x1b[2;2;3;4;1;4$r", []string{plain, "033300", "033300", plain}},
		{"DECCARA Stream", attrData + "\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECCARA Stream Single Line", attrData + "\x1b[2;2;2;4;1$r", []string{plain, "011100", plain, plain}},
		{"DECCARA Stream Many Lines", attrData + "\x1b[1;2;4;5;1$r", []string{"011111", "111111", "111111", "111110"}},
		{"DECCARA Stream Left Past Right", attrData + "\x1b[1;4;4;2;1$r", []string{plain, plain, plain, plain}},
		{"DECSACE 0 Is Stream", attrData + "\x1b[2*x\x1b[0*x\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECSACE 1 Is Stream", attrData + "\x1b[2*x\x1b[1*x\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECSACE Default Is Stream", attrData + "\x1b[2*x\x1b[*x\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECSACE 3 Is Stream", attrData + "\x1b[2*x\x1b[3*x\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECSACE Reset By RIS", attrData + "\x1b[2*x\x1bc" + attrData + "\x1b[2;3;3;4;1$r", []string{plain, "001111", "111100", plain}},
		{"DECCARA Default Rectangle", attrData + "\x1b[;;;;7$r", []string{"888888", "888888", "888888", "888888"}},
		{"DECCARA Clamped", attrData + "\x1b[4;6;20;20;1$r", []string{plain, plain, plain, "000001"}},
		{"DECCARA Invalid Rectangle", attrData + "\x1b[3;3;2;2;1$r\x1b[2;4;3;2;1$r", []string{plain, plain, plain, plain}},
		{"DECCARA Without Attributes", attrData + "\x1b[1;1;4;6$r", []string{plain, plain, plain, plain}},
		{"DECCARA Set", attrData + "\x1b[1;1;1;1;1$r\x1b[1;2;1;2;4$r\x1b[1;3;1;3;5$r\x1b[1;4;1;4;7$r\x1b[1;5;1;5;8$r", []string{"1248g0", plain, plain, plain}},
		{"DECCARA Reset", allAttrs + "\x1b[1;1;1;1;22$r\x1b[1;2;1;2;24$r\x1b[1;3;1;3;25$r\x1b[1;4;1;4;27$r\x1b[1;5;1;5;28$r", []string{"utrnfv", "vvvvvv", "vvvvvv", "vvvvvv"}},
		{"DECCARA Zero Resets All", allAttrs + "\x1b[2*x\x1b[2;2;3;3;0$r", []string{"vvvvvv", "v00vvv", "v00vvv", "vvvvvv"}},
		{"DECCARA Order", attrData + "\x1b[1;1;1;1;1;22$r\x1b[1;2;1;2;22;1$r", []string{"010000", plain, plain, plain}},
		{"DECCARA Ignores Other Attributes", bold + "\x1b[1;1;4;6;2;3;9;21;31;38;2;1;2;3$r", []string{"111111", "111111", "111111", "111111"}},
		{"DECCARA Rapid Blink Is Blink", "\x1b[6m" + attrData + "\x1b[m\x1b[1;1;1;1;25$r\x1b[1;2;1;2;1$r", []string{"050000", plain, plain, plain}},
		{"DECCARA Origin Mode", attrData + margins + "\x1b[?6h\x1b[2*x\x1b[1;1;2;2;1$r\x1b[?6l\x1b[H", []string{plain, "011000", "011000", plain}},
		{"DECCARA Origin Mode Default Rectangle", attrData + margins + "\x1b[?6h\x1b[2*x\x1b[;;;;1$r\x1b[?6l\x1b[H", []string{plain, "011110", "011110", "011110"}},
		{"DECCARA Origin Mode Outside Margins", attrData + margins + "\x1b[?6h\x1b[5;5;8;8;1$r\x1b[?6l\x1b[H", []string{plain, plain, plain, "000010"}},
		{"DECCARA Ignores Margins", attrData + margins + "\x1b[2*x\x1b[1;1;4;6;1$r\x1b[H", []string{"111111", "111111", "111111", "111111"}},
		{"DECCARA Wide Character Cell", "世界ab\x1b[1;2;1;2;1$r\x1b[1;5;1;5;1$r\x1b[H", []string{"000010", plain, plain, plain}},
		{"DECCARA Wide Character Head", "世界ab\x1b[1;1;1;3;1$r\x1b[H", []string{"101000", plain, plain, plain}},

		// Reverse Attributes in Rectangular Area [ansi.DECRARA]
		{"DECRARA Rectangle", bold + "\x1b[2*x\x1b[2;2;3;3;1;4$t", []string{"111111", "122111", "122111", "111111"}},
		{"DECRARA Stream", attrData + "\x1b[2;3;3;4;7$t", []string{plain, "008888", "888800", plain}},
		{"DECRARA Twice", attrData + "\x1b[2;3;3;4;7$t\x1b[2;3;3;4;7$t", []string{plain, plain, plain, plain}},
		{"DECRARA Zero Reverses All", boldRev + "\x1b[2*x\x1b[2;2;3;3;0$t", []string{"999999", "9mm999", "9mm999", "999999"}},
		{"DECRARA Same Attribute Twice", bold + "\x1b[1;1;4;6;1;1$t", []string{"111111", "111111", "111111", "111111"}},
		{"DECRARA Ignores Resets", bold + "\x1b[1;1;4;6;22;4;24$t", []string{"333333", "333333", "333333", "333333"}},
		{"DECRARA Without Attributes", bold + "\x1b[1;1;4;6$t", []string{"111111", "111111", "111111", "111111"}},
		{"DECRARA Invalid Rectangle", bold + "\x1b[3;3;2;2;1$t", []string{"111111", "111111", "111111", "111111"}},
		{"DECRARA Origin Mode", bold + margins + "\x1b[?6h\x1b[2*x\x1b[1;1;2;2;1$t\x1b[?6l\x1b[H", []string{"111111", "100111", "100111", "111111"}},
		{"DECRARA Conceal", attrData + "\x1b[1;1;1;1;8$t", []string{"g00000", plain, plain, plain}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 6, 4)
			e.WriteString(tc.input)
			if got := attrRows(e); !slices.Equal(got, tc.want) {
				t.Errorf("got attributes %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRectFillStyle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  uv.Cell
	}{
		{"DECFRA Uses Pen", "\x1b[1;31;44m\x1b[37;1;1;1;1$x", uv.Cell{Content: "%", Width: 1, Style: uv.Style{
			Fg: ansi.Red, Bg: ansi.Blue, Attrs: uv.AttrBold,
		}}},
		{"DECFRA Uses Link", "\x1b]8;;http://a\x07\x1b[37;1;1;1;1$x", uv.Cell{Content: "%", Width: 1, Link: uv.Link{URL: "http://a"}}},
		{"DECERA Keeps Background", "\x1b[1;31;44m\x1b[1;1;1;1$z", uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: ansi.Blue}}},
		{"DECERA Without Background", "\x1b[1;31m\x1b[1;1;1;1$z", uv.EmptyCell},
		{"DECCARA Keeps Colors", "\x1b[31;44mx\x1b[1;1;1;1;1;4$r", uv.Cell{Content: "x", Width: 1, Style: uv.Style{
			Fg: ansi.Red, Bg: ansi.Blue, Attrs: uv.AttrBold, Underline: uv.UnderlineSingle,
		}}},
		{"DECCARA Keeps Underline Style", "\x1b[4:3mx\x1b[1;1;1;1;1$r", uv.Cell{Content: "x", Width: 1, Style: uv.Style{
			Attrs: uv.AttrBold, Underline: uv.UnderlineCurly,
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 3, 1)
			e.WriteString(tc.input)
			got := e.CellAt(0, 0)
			if got == nil || !got.Equal(&tc.want) {
				t.Errorf("got cell %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestRectDA1(t *testing.T) {
	e := newTestTerminal(t, 3, 1)
	go e.WriteString("\x1b[c")
	if got, want := readInputs(t, e, len("\x1b[?62;1;4;22;28c")), "\x1b[?62;1;4;22;28c"; got != want {
		t.Errorf("got DA1 reply %q, want %q", got, want)
	}
}

func TestRectEmptyScreen(t *testing.T) {
	e := newTestTerminal(t, 3, 3)
	e.Resize(0, 0)
	e.WriteString("\x1b[1;1;2;2$z\x1b[1;1;2;2;1$r\x1b[1;1;2;2;1$t\x1b[1;1;2;2;1;1;1;1$v\x1b[37;1;1;2;2$x\x1b[2*x\x1b[1;1;2;2;1$r")
}
