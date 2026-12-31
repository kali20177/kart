package cvt

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// testLogger wraps a testing.TB to implement the Logger interface.
type testLogger struct {
	t testing.TB
}

// Printf implements the Logger interface.
func (l *testLogger) Printf(format string, v ...any) {
	l.t.Logf(format, v...)
}

// newTestTerminal creates a new test terminal.
func newTestTerminal(t testing.TB, width, height int) *Emulator {
	term := NewEmulator(width, height)
	term.SetLogger(&testLogger{t})
	return term
}

// rectData is the text the rectangular area cases start from, with the cursor
// back at the top left corner.
const rectData = "abcdefgh\r\nijklmnop\r\nqrstuvwx\r\nyz012345\r\nABCDEFGH\r\nIJKLMNOP\r\nQRSTUVWX\r\nYZ6789!@\x1b[H"

var cases = []struct {
	name  string
	w, h  int
	input []string
	want  []string
	pos   uv.Position
}{
	// Cursor Backward Tabulation [ansi.CBT]
	{
		name: "CBT Left Beyond First Column",
		w:    10, h: 1,
		input: []string{
			"\x1b[?W", // reset tab stops
			"\x1b[10Z",
			"A",
		},
		want: []string{"A         "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "CBT Left Starting After Tab Stop",
		w:    11, h: 1,
		input: []string{
			"\x1b[?W", // reset tab stops
			"\x1b[1;10H",
			"X",
			"\x1b[Z",
			"A",
		},
		want: []string{"        AX "},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "CBT Left Starting on Tabstop",
		w:    10, h: 1,
		input: []string{
			"\x1b[?W", // reset tab stops
			"\x1b[1;9H",
			"X",
			"\x1b[1;9H",
			"\x1b[Z",
			"A",
		},
		want: []string{"A       X "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "CBT Left Margin with Origin Mode",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top left
			"\x1b[2J",   // clear screen
			"\x1b[?W",   // reset tab stops
			"\x1b[?6h",  // origin mode
			"\x1b[?69h", // left margin mode
			"\x1b[3;6s", // scroll region left/right
			"\x1b[1;2H",
			"X",
			"\x1b[Z",
			"A",
		},
		want: []string{"  AX      "},
		pos:  uv.Pos(3, 0),
	},

	// Cursor Horizontal Tabulation [ansi.CHT]
	{
		name: "CHT Right Beyond Last Column",
		w:    10, h: 1,
		input: []string{
			"\x1b[?W",   // reset tab stops
			"\x1b[100I", // move right 100 tab stops
			"A",
		},
		want: []string{"         A"},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "CHT Right From Before Tabstop",
		w:    10, h: 1,
		input: []string{
			"\x1b[?W",   // reset tab stops
			"\x1b[1;2H", // move to column 2
			"A",
			"\x1b[I", // move right one tab stop
			"X",
		},
		want: []string{" A      X "},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "CHT Right Margin",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?W",   // reset tab stops
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;6s", // scroll region left/right
			"\x1b[1;1H", // move cursor in region
			"X",
			"\x1b[I", // move right one tab stop
			"A",
		},
		want: []string{"X    A    "},
		pos:  uv.Pos(6, 0),
	},

	// Carriage Return [ansi.CR]
	{
		name: "CR Pending Wrap is Unset",
		w:    10, h: 2,
		input: []string{
			"\x1b[10G", // move to last column
			"A",        // set pending wrap state
			"\r",       // carriage return
			"X",
		},
		want: []string{
			"X        A",
			"          ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "CR Left Margin",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margin mode
			"\x1b[2;5s", // set left/right margin
			"\x1b[4G",   // move to column 4
			"A",
			"\r",
			"X",
		},
		want: []string{" X A      "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "CR Left of Left Margin",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margin mode
			"\x1b[2;5s", // set left/right margin
			"\x1b[4G",   // move to column 4
			"A",
			"\x1b[1G",
			"\r",
			"X",
		},
		want: []string{"X  A      "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "CR Left Margin with Origin Mode",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?6h",  // enable origin mode
			"\x1b[?69h", // enable left/right margin mode
			"\x1b[2;5s", // set left/right margin
			"\x1b[4G",   // move to column 4
			"A",
			"\x1b[1G",
			"\r",
			"X",
		},
		want: []string{" X  A     "},
		pos:  uv.Pos(2, 0),
	},

	// Cursor Backward [ansi.CUB]
	{
		name: "CUB Pending Wrap is Unset",
		w:    10, h: 2,
		input: []string{
			"\x1b[10G", // move to last column
			"A",        // set pending wrap state
			"\x1b[D",   // move back one
			"XYZ",
		},
		want: []string{
			"        XY",
			"Z         ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "CUB Leftmost Boundary with Reverse Wrap Disabled",
		w:    10, h: 2,
		input: []string{
			"\x1b[?45l", // disable reverse wrap
			"A\n",
			"\x1b[10D", // back
			"B",
		},
		want: []string{
			"A         ",
			"B         ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "CUB Reverse Wrap",
		w:    10, h: 2,
		input: []string{
			"\x1b[?7h",  // enable wraparound
			"\x1b[?45h", // enable reverse wrap
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[10G",  // move to end of line
			"AB",        // write and wrap
			"\x1b[D",    // move back one
			"X",
		},
		want: []string{
			"         A",
			"X         ",
		},
		pos: uv.Pos(1, 1),
	},
	// XXX: Support Reverse Wrap (XTREVWRAP) and Extended Reverse Wrap (XTREVWRAP2)
	// {
	// 	name: "CUB Extended Reverse Wrap Single Line",
	// 	w:    10, h: 2,
	// 	input: []string{
	// 		"\x1b[?7h",    // enable wraparound
	// 		"\x1b[?1045h", // enable extended reverse wrap
	// 		"\x1b[1;1H",   // move to top-left
	// 		"\x1b[2J",     // clear screen
	// 		"A\nB",
	// 		"\x1b[2D", // move back two
	// 		"X",
	// 	},
	// 	want: []string{
	// 		"A        X",
	// 		"B         ",
	// 	},
	// 	pos: uv.Pos(9, 0),
	// },
	// {
	// 	name: "CUB Extended Reverse Wrap Wraps to Bottom",
	// 	w:    10, h: 3,
	// 	input: []string{
	// 		"\x1b[?7h",    // enable wraparound
	// 		"\x1b[?1045h", // enable extended reverse wrap
	// 		"\x1b[1;1H",   // move to top-left
	// 		"\x1b[2J",     // clear screen
	// 		"\x1b[1;3r",   // set scrolling region
	// 		"A\nB",
	// 		"\x1b[D",   // move back one
	// 		"\x1b[10D", // move back entire width
	// 		"\x1b[D",   // move back one
	// 		"X",
	// 	},
	// 	want: []string{
	// 		"A         ",
	// 		"B         ",
	// 		"         X",
	// 	},
	// 	pos: uv.Pos(9, 2),
	// },
	// {
	// 	name: "CUB Reverse Wrap Outside of Margins",
	// 	w:    10, h: 3,
	// 	input: []string{
	// 		"\x1b[1;1H", // move to top-left
	// 		"\x1b[2J",   // clear screen
	// 		"\x1b[?45h", // enable reverse wrap
	// 		"\x1b[3r",   // set scroll region
	// 		"\b",        // backspace
	// 		"X",
	// 	},
	// 	want: []string{
	// 		"          ",
	// 		"          ",
	// 		"X         ",
	// 	},
	// 	pos: uv.Pos(1, 2),
	// },
	// {
	// 	name: "CUB Reverse Wrap with Pending Wrap State",
	// 	w:    10, h: 1,
	// 	input: []string{
	// 		"\x1b[?45h", // enable reverse wrap
	// 		"\x1b[10G",  // move to end
	// 		"\x1b[4D",   // back 4
	// 		"ABCDE",
	// 		"\x1b[D", // back 1
	// 		"X",
	// 	},
	// 	want: []string{
	// 		"     ABCDX",
	// 	},
	// 	pos: uv.Pos(9, 0),
	// },

	// Cursor Down [ansi.CUD]
	{
		name: "CUD Cursor Down",
		w:    10, h: 3,
		input: []string{
			"A",
			"\x1b[2B", // cursor down 2 lines
			"X",
		},
		want: []string{
			"A         ",
			"          ",
			" X        ",
		},
		pos: uv.Pos(2, 2),
	},
	{
		name: "CUD Cursor Down Above Bottom Margin",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\n\n\n\n",  // move down 4 lines
			"\x1b[1;3r", // set scrolling region
			"A",
			"\x1b[5B", // cursor down 5 lines
			"X",
		},
		want: []string{
			"A         ",
			"          ",
			" X        ",
			"          ",
		},
		pos: uv.Pos(2, 2),
	},
	{
		name: "CUD Cursor Down Below Bottom Margin",
		w:    10, h: 5,
		input: []string{
			"\x1b[1;1H",  // move to top-left
			"\x1b[2J",    // clear screen
			"\n\n\n\n\n", // move down 5 lines
			"\x1b[1;3r",  // set scrolling region
			"A",
			"\x1b[4;1H", // move below region
			"\x1b[5B",   // cursor down 5 lines
			"X",
		},
		want: []string{
			"A         ",
			"          ",
			"          ",
			"          ",
			"X         ",
		},
		pos: uv.Pos(1, 4),
	},

	// Cursor Position [ansi.CUP]
	{
		name: "CUP Normal Usage",
		w:    10, h: 2,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[2;3H", // move to row 2, col 3
			"A",
		},
		want: []string{
			"          ",
			"  A       ",
		},
		pos: uv.Pos(3, 1),
	},
	{
		name: "CUP Off the Screen",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H",     // move to top-left
			"\x1b[2J",       // clear screen
			"\x1b[500;500H", // move way off screen
			"A",
		},
		want: []string{
			"          ",
			"          ",
			"         A",
		},
		pos: uv.Pos(9, 2),
	},
	{
		name: "CUP Relative to Origin",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[2;3r", // scroll region top/bottom
			"\x1b[?6h",  // origin mode
			"\x1b[1;1H", // move to top-left
			"X",
		},
		want: []string{
			"          ",
			"X         ",
			"          ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "CUP Relative to Origin with Margins",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[2;3r", // scroll region top/bottom
			"\x1b[?6h",  // origin mode
			"\x1b[1;1H", // move to top-left
			"X",
		},
		want: []string{
			"          ",
			"  X       ",
			"          ",
		},
		pos: uv.Pos(3, 1),
	},
	{
		name: "CUP Limits with Scroll Region and Origin Mode",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H",     // move to top-left
			"\x1b[2J",       // clear screen
			"\x1b[?69h",     // enable left/right margins
			"\x1b[3;5s",     // scroll region left/right
			"\x1b[2;3r",     // scroll region top/bottom
			"\x1b[?6h",      // origin mode
			"\x1b[500;500H", // move way off screen
			"X",
		},
		want: []string{
			"          ",
			"          ",
			"    X     ",
		},
		pos: uv.Pos(5, 2),
	},
	{
		name: "CUP Pending Wrap is Unset",
		w:    10, h: 1,
		input: []string{
			"\x1b[10G", // move to last column
			"A",        // set pending wrap state
			"\x1b[1;1H",
			"X",
		},
		want: []string{
			"X        A",
		},
		pos: uv.Pos(1, 0),
	},

	// Cursor Forward [ansi.CUF]
	{
		name: "CUF Pending Wrap is Unset",
		w:    10, h: 2,
		input: []string{
			"\x1b[10G", // move to last column
			"A",        // set pending wrap state
			"\x1b[C",   // move forward one
			"XYZ",
		},
		want: []string{
			"         X",
			"YZ        ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "CUF Rightmost Boundary",
		w:    10, h: 1,
		input: []string{
			"A",
			"\x1b[500C", // forward larger than screen width
			"B",
		},
		want: []string{
			"A        B",
		},
		pos: uv.Pos(9, 0),
	},
	{
		name: "CUF Left of Right Margin",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[1G",   // move to left
			"\x1b[500C", // forward larger than screen width
			"X",
		},
		want: []string{
			"    X     ",
		},
		pos: uv.Pos(5, 0),
	},
	{
		name: "CUF Right of Right Margin",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[6G",   // move to right of margin
			"\x1b[500C", // forward larger than screen width
			"X",
		},
		want: []string{
			"         X",
		},
		pos: uv.Pos(9, 0),
	},

	// Cursor Up [ansi.CUU]
	{
		name: "CUU Normal Usage",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[3;1H", // move to row 3
			"A",
			"\x1b[2A", // cursor up 2
			"X",
		},
		want: []string{
			" X        ",
			"          ",
			"A         ",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "CUU Below Top Margin",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[2;4r", // set scrolling region
			"\x1b[3;1H", // move to row 3
			"A",
			"\x1b[5A", // cursor up 5
			"X",
		},
		want: []string{
			"          ",
			" X        ",
			"A         ",
			"          ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "CUU Above Top Margin",
		w:    10, h: 5,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[3;5r", // set scrolling region
			"\x1b[3;1H", // move to row 3
			"A",
			"\x1b[2;1H", // move above region
			"\x1b[5A",   // cursor up 5
			"X",
		},
		want: []string{
			"X         ",
			"          ",
			"A         ",
			"          ",
			"          ",
		},
		pos: uv.Pos(1, 0),
	},

	// Delete Line [ansi.DL]
	{
		name: "DL Simple Delete Line",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[M",
		},
		want: []string{
			"ABC     ",
			"GHI     ",
			"        ",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "DL Cursor Outside Scroll Region",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[3;4r", // scroll region top/bottom
			"\x1b[2;2H",
			"\x1b[M",
		},
		want: []string{
			"ABC     ",
			"DEF     ",
			"GHI     ",
			"        ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DL With Top/Bottom Scroll Regions",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI\r\n",
			"123",
			"\x1b[1;3r", // scroll region top/bottom
			"\x1b[2;2H",
			"\x1b[M",
		},
		want: []string{
			"ABC     ",
			"GHI     ",
			"        ",
			"123     ",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "DL With Left/Right Scroll Regions",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC123\r\n",
			"DEF456\r\n",
			"GHI789",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;4s", // scroll region left/right
			"\x1b[2;2H",
			"\x1b[M",
		},
		want: []string{
			"ABC123  ",
			"DHI756  ",
			"G   89  ",
		},
		pos: uv.Pos(1, 1),
	},

	// Insert Line [ansi.IL]
	{
		name: "IL Simple Insert Line",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[L",
		},
		want: []string{
			"ABC     ",
			"        ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "IL Cursor Outside Scroll Region",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[3;4r", // scroll region top/bottom
			"\x1b[2;2H",
			"\x1b[L",
		},
		want: []string{
			"ABC     ",
			"DEF     ",
			"GHI     ",
			"        ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "IL With Top/Bottom Scroll Regions",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI\r\n",
			"123",
			"\x1b[1;3r", // scroll region top/bottom
			"\x1b[2;2H",
			"\x1b[L",
		},
		want: []string{
			"ABC     ",
			"        ",
			"DEF     ",
			"123     ",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "IL With Left/Right Scroll Regions",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC123\r\n",
			"DEF456\r\n",
			"GHI789",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;4s", // scroll region left/right
			"\x1b[2;2H",
			"\x1b[L",
		},
		want: []string{
			"ABC123  ",
			"D   56  ",
			"GEF489  ",
			" HI7    ",
		},
		pos: uv.Pos(1, 1),
	},

	// Insert/Replace Mode [ansi.IRM]
	{
		name: "IRM Insert In The Middle",
		w:    10, h: 1,
		input: []string{
			"ABCDEF",
			"\x1b[3G", // move to column 3
			"\x1b[4h",
			"xy",
		},
		want: []string{"ABxyCDEF  "},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "IRM Reset Replaces",
		w:    10, h: 1,
		input: []string{
			"ABCDEF",
			"\x1b[3G", // move to column 3
			"\x1b[4h",
			"\x1b[4l",
			"xy",
		},
		want: []string{"ABxyEF    "},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "IRM Insert At The Last Column",
		w:    10, h: 1,
		input: []string{
			"ABCDEFGHIJ",
			"\x1b[4h",
			"\x1b[10G", // move to last column
			"X",
		},
		want: []string{"ABCDEFGHIX"},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "IRM Pushes Cells Past The Right Edge",
		w:    10, h: 1,
		input: []string{
			"ABCDEFGHIJ",
			"\x1b[4h",
			"\x1b[9G", // move to column 9
			"X",
		},
		want: []string{"ABCDEFGHXI"},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "IRM Inside Left Right Margins",
		w:    10, h: 1,
		input: []string{
			"ABCDEFGHIJ",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;6s", // set left/right margins
			"\x1b[4h",
			"\x1b[1;4H", // move cursor in region
			"X",
		},
		want: []string{"ABCXDEGHIJ"},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "IRM Outside Left Right Margins",
		w:    10, h: 1,
		input: []string{
			"ABCDEFGHIJ",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;6s", // set left/right margins
			"\x1b[4h",
			"\x1b[1;9H", // move cursor out of region
			"X",
		},
		want: []string{"ABCDEFGHXI"},
		pos:  uv.Pos(9, 0),
	},
	{
		name: "IRM Wide Character",
		w:    10, h: 1,
		input: []string{
			"ABCDEF",
			"\x1b[3G", // move to column 3
			"\x1b[4h",
			"世",
		},
		want: []string{"AB世CDEF  "},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "IRM Wide Character Pushes Cells Past The Right Edge",
		w:    10, h: 1,
		input: []string{
			"ABCDEFGHIJ",
			"\x1b[7G", // move to column 7
			"\x1b[4h",
			"世",
		},
		want: []string{"ABCDEF世GH"},
		pos:  uv.Pos(8, 0),
	},
	{
		name: "IRM Autowrap Inserts On The Next Line",
		w:    5, h: 2,
		input: []string{
			"ABCDE",
			"\x1b[2;1H", // move to the next line
			"12",
			"\x1b[1;5H", // move to last column
			"\x1b[4h",
			"X", // replaces E and sets pending wrap
			"Y", // wraps, then inserts
		},
		want: []string{"ABCDX", "Y12  "},
		pos:  uv.Pos(1, 1),
	},
	{
		name: "IRM Wide Character Wraps Before Inserting",
		w:    5, h: 2,
		input: []string{
			"ABCD",
			"\x1b[2;1H", // move to the next line
			"12",
			"\x1b[1;5H", // move to last column
			"\x1b[4h",
			"世",
		},
		want: []string{"ABCD ", "世12 "},
		pos:  uv.Pos(2, 1),
	},
	{
		name: "IRM Without Autowrap",
		w:    5, h: 1,
		input: []string{
			"\x1b[?7l", // disable autowrap
			"\x1b[4h",
			"ABCDEF",
		},
		want: []string{"ABCDF"},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "IRM Long ASCII Run",
		w:    6, h: 2,
		input: []string{
			"012345ABCDEF",
			"\x1b[H",
			"\x1b[4h",
			"xyzuvw12", // one write
		},
		want: []string{"xyzuvw", "12ABCD"},
		pos:  uv.Pos(2, 1),
	},

	// Delete Character [ansi.DCH]
	{
		name: "DCH Simple Delete Character",
		w:    8, h: 1,
		input: []string{
			"ABC123",
			"\x1b[3G",
			"\x1b[2P",
		},
		want: []string{"AB23    "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "DCH with SGR State",
		w:    8, h: 1,
		input: []string{
			"ABC123",
			"\x1b[3G",
			"\x1b[41m",
			"\x1b[2P",
		},
		want: []string{"AB23    "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "DCH Outside Left/Right Scroll Region",
		w:    8, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC123",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[2G",
			"\x1b[P",
		},
		want: []string{"ABC123  "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DCH Outside Top/Bottom Margins",
		w:    8, h: 3,
		input: []string{
			"ABC123",
			"\x1b[2;3r", // top/bottom margins, cursor home
			"\x1b[P",
		},
		want: []string{"BC123   ", "        ", "        "},
		pos:  uv.Pos(0, 0),
	},
	{
		name: "ICH Outside Top/Bottom Margins",
		w:    8, h: 3,
		input: []string{
			"ABC123",
			"\x1b[2;3r", // top/bottom margins, cursor home
			"\x1b[@",
		},
		want: []string{" ABC123 ", "        ", "        "},
		pos:  uv.Pos(0, 0),
	},
	{
		name: "DECLRMM Reset Clears Left/Right Margins",
		w:    8, h: 1,
		input: []string{
			"ABC123",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[?69l", // disable left/right margins
			"\x1b[2G",
			"\x1b[P",
			"\x1b[8C", // not stopped by the old right margin
		},
		want: []string{"AC123   "},
		pos:  uv.Pos(7, 0),
	},
	{
		name: "DCH Inside Left/Right Scroll Region",
		w:    8, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC123",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // scroll region left/right
			"\x1b[4G",
			"\x1b[P",
		},
		want: []string{"ABC2 3  "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "DCH Split Wide Character",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A橋123",
			"\x1b[3G",
			"\x1b[P",
		},
		want: []string{"A 123     "},
		pos:  uv.Pos(2, 0),
	},

	// Insert Column (DECIC)
	{
		name: "DECIC Default Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;3H",
			"\x1b['}",
		},
		want: []string{
			"ab cdef",
			"AB CDEF",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECIC Zero Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;3H",
			"\x1b[0'}",
		},
		want: []string{
			"ab cdef",
			"AB CDEF",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECIC Explicit Count Affects All Lines",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[2;2H",
			"\x1b[2'}",
		},
		want: []string{
			"a  bcde",
			"A  BCDE",
			"z  yxwv",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DECIC Top/Bottom Margins",
		w:    7, h: 4,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut\r\nZYXWVUT",
			"\x1b[2;3r",
			"\x1b[2;2H",
			"\x1b[2'}",
		},
		want: []string{
			"abcdefg",
			"A  BCDE",
			"z  yxwv",
			"ZYXWVUT",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DECIC Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b['}",
		},
		want: []string{
			"ab cdfg",
			"AB CDFG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECIC Count Beyond Margin",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[99'}",
		},
		want: []string{
			"ab   fg",
			"AB   FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECIC Count Beyond Screen",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;1H",
			"\x1b[99'}",
		},
		want: []string{
			"       ",
			"       ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECIC Cursor Outside Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;1H",
			"\x1b[10'}",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECIC Cursor Outside Top/Bottom Margins",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[2;3r",
			"\x1b[1;1H",
			"\x1b['}",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
			"zyxwvut",
		},
		pos: uv.Pos(0, 0),
	},

	// Delete Column (DECDC)
	{
		name: "DECDC Default Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;2H",
			"\x1b['~",
		},
		want: []string{
			"acdefg ",
			"ACDEFG ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "DECDC Zero Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;2H",
			"\x1b[0'~",
		},
		want: []string{
			"acdefg ",
			"ACDEFG ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "DECDC Explicit Count Affects All Lines",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[2;2H",
			"\x1b[2'~",
		},
		want: []string{
			"adefg  ",
			"ADEFG  ",
			"zwvut  ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DECDC Top/Bottom Margins",
		w:    7, h: 4,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut\r\nZYXWVUT",
			"\x1b[2;3r",
			"\x1b[2;2H",
			"\x1b[2'~",
		},
		want: []string{
			"abcdefg",
			"ADEFG  ",
			"zwvut  ",
			"ZYXWVUT",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DECDC Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b['~",
		},
		want: []string{
			"abde fg",
			"ABDE FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECDC Count Beyond Margin",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[99'~",
		},
		want: []string{
			"ab   fg",
			"AB   FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECDC Count Beyond Screen",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;3H",
			"\x1b[99'~",
		},
		want: []string{
			"ab     ",
			"AB     ",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECDC Cursor Outside Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;1H",
			"\x1b[10'~",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECDC Cursor Outside Top/Bottom Margins",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[2;3r",
			"\x1b[1;1H",
			"\x1b['~",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
			"zyxwvut",
		},
		pos: uv.Pos(0, 0),
	},

	// Scroll Left (SL)
	{
		name: "SL Default Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[ @",
		},
		want: []string{
			"bcdefg ",
			"BCDEFG ",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SL Zero Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[0 @",
		},
		want: []string{
			"bcdefg ",
			"BCDEFG ",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SL Explicit Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[3 @",
		},
		want: []string{
			"defg   ",
			"DEFG   ",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SL Top/Bottom Margins",
		w:    7, h: 4,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut\r\nZYXWVUT",
			"\x1b[2;3r",
			"\x1b[2;1H",
			"\x1b[2 @",
		},
		want: []string{
			"abcdefg",
			"CDEFG  ",
			"xwvut  ",
			"ZYXWVUT",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "SL Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[ @",
		},
		want: []string{
			"acde fg",
			"ACDE FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "SL Count Beyond Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[99 @",
		},
		want: []string{
			"a    fg",
			"A    FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "SL Cursor Outside Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;1H",
			"\x1b[ @",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},

	// Scroll Right (SR)
	{
		name: "SR Default Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[ A",
		},
		want: []string{
			" abcdef",
			" ABCDEF",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SR Zero Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[0 A",
		},
		want: []string{
			" abcdef",
			" ABCDEF",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SR Explicit Count",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[3 A",
		},
		want: []string{
			"   abcd",
			"   ABCD",
		},
		pos: uv.Pos(6, 1),
	},
	{
		name: "SR Top/Bottom Margins",
		w:    7, h: 4,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut\r\nZYXWVUT",
			"\x1b[2;3r",
			"\x1b[2;1H",
			"\x1b[2 A",
		},
		want: []string{
			"abcdefg",
			"  ABCDE",
			"  zyxwv",
			"ZYXWVUT",
		},
		pos: uv.Pos(0, 1),
	},
	{
		name: "SR Left/Right Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[ A",
		},
		want: []string{
			"a bcdfg",
			"A BCDFG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "SR Count Beyond Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b[99 A",
		},
		want: []string{
			"a    fg",
			"A    FG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "SR Cursor Outside Margins",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;1H",
			"\x1b[ A",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},

	// Back Index (DECBI)
	{
		name: "DECBI Moves Cursor Back",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[2;5H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(3, 1),
	},
	{
		name: "DECBI Inside Margins Moves Cursor Back",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;4H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(2, 0),
	},
	{
		name: "DECBI Left Of Margin Moves Cursor Back",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[3;5s",
			"\x1b[1;2H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECBI Left Edge Outside Margins Is Ignored",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[3;5s",
			"\x1b[1;1H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECBI Left Edge Scrolls Screen",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;1H",
			"\x1b6",
		},
		want: []string{
			" abcdef",
			" ABCDEF",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECBI Left Margin Scrolls Region",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[2;3r",
			"\x1b[2;2H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"A BCDFG",
			"z yxwut",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "DECBI Left Margin Outside Top/Bottom Margins Is Ignored",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[2;3r",
			"\x1b[1;2H",
			"\x1b6",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
			"zyxwvut",
		},
		pos: uv.Pos(1, 0),
	},

	// Forward Index (DECFI)
	{
		name: "DECFI Moves Cursor Forward",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[2;5H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(5, 1),
	},
	{
		name: "DECFI Inside Margins Moves Cursor Forward",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[1;3H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(3, 0),
	},
	{
		name: "DECFI Right Of Margin Moves Cursor Forward",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[3;5s",
			"\x1b[1;6H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(6, 0),
	},
	{
		name: "DECFI Right Edge Outside Margins Is Ignored",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[?69h",
			"\x1b[3;5s",
			"\x1b[1;7H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
		},
		pos: uv.Pos(6, 0),
	},
	{
		name: "DECFI Right Edge Scrolls Screen",
		w:    7, h: 2,
		input: []string{
			"abcdefg\r\nABCDEFG",
			"\x1b[1;7H",
			"\x1b9",
		},
		want: []string{
			"bcdefg ",
			"BCDEFG ",
		},
		pos: uv.Pos(6, 0),
	},
	{
		name: "DECFI Right Margin Scrolls Region",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[2;3r",
			"\x1b[2;5H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ACDE FG",
			"zxwv ut",
		},
		pos: uv.Pos(4, 1),
	},
	{
		name: "DECFI Right Margin Outside Top/Bottom Margins Is Ignored",
		w:    7, h: 3,
		input: []string{
			"abcdefg\r\nABCDEFG\r\nzyxwvut",
			"\x1b[?69h",
			"\x1b[2;5s",
			"\x1b[2;3r",
			"\x1b[1;5H",
			"\x1b9",
		},
		want: []string{
			"abcdefg",
			"ABCDEFG",
			"zyxwvut",
		},
		pos: uv.Pos(4, 0),
	},

	// Set Top and Bottom Margins [ansi.DECSTBM]
	{
		name: "DECSTBM Full Screen Scroll Up",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[r", // set full screen scroll region
			"\x1b[T", // scroll up
		},
		want: []string{
			"        ",
			"ABC     ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECSTBM Top Only Scroll Up",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2r", // set scroll region from line 2
			"\x1b[T",  // scroll up
		},
		want: []string{
			"ABC     ",
			"        ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECSTBM Top and Bottom Scroll Up",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[1;2r", // set scroll region from line 1 to 2
			"\x1b[T",    // scroll up
		},
		want: []string{
			"        ",
			"ABC     ",
			"GHI     ",
			"        ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECSTBM Top Equal Bottom Scroll Up",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2r", // set scroll region at line 2 only
			"\x1b[T",    // scroll up
		},
		want: []string{
			"        ",
			"ABC     ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(3, 2),
	},

	// Set Left/Right Margins [ansi.DECSLRM]
	{
		name: "DECSLRM Full Screen",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[s",    // scroll region left/right
			"\x1b[X",
		},
		want: []string{
			" BC     ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECSLRM Left Only",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2s",   // scroll region left/right
			"\x1b[2G",   // move cursor to column 2
			"\x1b[L",
		},
		want: []string{
			"A       ",
			"DBC     ",
			"GEF     ",
			" HI     ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "DECSLRM Left And Right",
		w:    8, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[1;2s", // scroll region left/right
			"\x1b[2G",   // move cursor to column 2
			"\x1b[L",
		},
		want: []string{
			"  C     ",
			"ABF     ",
			"DEI     ",
			"GH      ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECSLRM Left Equal to Right",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;2s", // scroll region left/right
			"\x1b[X",
		},
		want: []string{
			"ABC     ",
			"DEF     ",
			"GHI     ",
		},
		pos: uv.Pos(3, 2),
	},

	// Erase Character [ansi.ECH]
	{
		name: "ECH Simple Operation",
		w:    8, h: 1,
		input: []string{
			"ABC",
			"\x1b[1G",
			"\x1b[2X",
		},
		want: []string{"  C     "},
		pos:  uv.Pos(0, 0),
	},
	{
		name: "ECH Erasing Beyond Edge of Screen",
		w:    8, h: 1,
		input: []string{
			"\x1b[8G",
			"\x1b[2D",
			"ABC",
			"\x1b[D",
			"\x1b[10X",
		},
		want: []string{"     A  "},
		pos:  uv.Pos(6, 0),
	},
	{
		name: "ECH Reset Pending Wrap State",
		w:    8, h: 1,
		input: []string{
			"\x1b[8G", // move to last column
			"A",       // set pending wrap state
			"\x1b[X",  // erase one char
			"X",       // write X
		},
		want: []string{"       X"},
		pos:  uv.Pos(7, 0),
	},
	{
		name: "ECH with SGR State",
		w:    8, h: 1,
		input: []string{
			"ABC",
			"\x1b[1G",
			"\x1b[41m", // set red background
			"\x1b[2X",
		},
		want: []string{"  C     "},
		pos:  uv.Pos(0, 0),
	},
	{
		name: "ECH Multi-cell Character",
		w:    8, h: 1,
		input: []string{
			"橋BC",
			"\x1b[1G",
			"\x1b[X",
			"X",
		},
		want: []string{"X BC    "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "ECH Left/Right Scroll Region Ignored",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margins
			"\x1b[1;3s", // scroll region left/right
			"\x1b[4G",
			"ABC",
			"\x1b[1G",
			"\x1b[4X",
		},
		want: []string{"    BC    "},
		pos:  uv.Pos(0, 0),
	},
	// XXX: Support DECSCA
	// {
	// 	name: "ECH Protected Attributes Ignored with DECSCA",
	// 	w:    8, h: 1,
	// 	input: []string{
	// 		"\x1bV",
	// 		"ABC",
	// 		"\x1b[1\"q",
	// 		"\x1b[0\"q",
	// 		"\x1b[1G",
	// 		"\x1b[2X",
	// 	},
	// 	want: []string{"  C     "},
	// 	pos:  uv.Pos(0, 0),
	// },
	// {
	// 	name: "ECH Protected Attributes Respected without DECSCA",
	// 	w:    8, h: 1,
	// 	input: []string{
	// 		"\x1b[1\"q",
	// 		"ABC",
	// 		"\x1bV",
	// 		"\x1b[1G",
	// 		"\x1b[2X",
	// 	},
	// 	want: []string{"ABC     "},
	// 	pos:  uv.Pos(0, 0),
	// },

	// Erase Line [ansi.EL]
	{
		name: "EL Simple Erase Right",
		w:    8, h: 1,
		input: []string{
			"ABCDE",
			"\x1b[3G",
			"\x1b[0K",
		},
		want: []string{"AB      "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "EL Erase Right Resets Pending Wrap",
		w:    8, h: 1,
		input: []string{
			"\x1b[8G", // move to last column
			"A",       // set pending wrap state
			"\x1b[0K", // erase right
			"X",
		},
		want: []string{"       X"},
		pos:  uv.Pos(7, 0),
	},
	{
		name: "EL Erase Right with SGR State",
		w:    8, h: 1,
		input: []string{
			"ABC",
			"\x1b[2G",
			"\x1b[41m", // set red background
			"\x1b[0K",
		},
		want: []string{"A       "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "EL Erase Right Multi-cell Character",
		w:    8, h: 1,
		input: []string{
			"AB橋DE",
			"\x1b[4G",
			"\x1b[0K",
		},
		want: []string{"AB      "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "EL Erase Right with Left/Right Margins",
		w:    10, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABCDE",
			"\x1b[?69h", // enable left/right margins
			"\x1b[1;3s", // scroll region left/right
			"\x1b[2G",
			"\x1b[0K",
		},
		want: []string{"A         "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "EL Simple Erase Left",
		w:    8, h: 1,
		input: []string{
			"ABCDE",
			"\x1b[3G",
			"\x1b[1K",
		},
		want: []string{"   DE   "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "EL Erase Left with SGR State",
		w:    8, h: 1,
		input: []string{
			"ABC",
			"\x1b[2G",
			"\x1b[41m", // set red background
			"\x1b[1K",
		},
		want: []string{"  C     "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "EL Erase Left Multi-cell Character",
		w:    8, h: 1,
		input: []string{
			"AB橋DE",
			"\x1b[3G",
			"\x1b[1K",
		},
		want: []string{"    DE  "},
		pos:  uv.Pos(2, 0),
	},
	// XXX: Support DECSCA
	// {
	// 	name: "EL Erase Left Protected Attributes Ignored with DECSCA",
	// 	w:    8, h: 1,
	// 	input: []string{
	// 		"\x1bV",
	// 		"ABCDE",
	// 		"\x1b[1\"q",
	// 		"\x1b[0\"q",
	// 		"\x1b[2G",
	// 		"\x1b[1K",
	// 	},
	// 	want: []string{"  CDE   "},
	// 	pos:  uv.Pos(1, 0),
	// },
	{
		name: "EL Simple Erase Complete Line",
		w:    8, h: 1,
		input: []string{
			"ABCDE",
			"\x1b[3G",
			"\x1b[2K",
		},
		want: []string{"        "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "EL Erase Complete with SGR State",
		w:    8, h: 1,
		input: []string{
			"ABC",
			"\x1b[2G",
			"\x1b[41m", // set red background
			"\x1b[2K",
		},
		want: []string{"        "},
		pos:  uv.Pos(1, 0),
	},

	// Index [ansi.IND]
	{
		name: "IND No Scroll Region Top of Screen",
		w:    10, h: 2,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A",
			"\x1bD", // index
			"X",
		},
		want: []string{
			"A         ",
			" X        ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "IND Bottom of Primary Screen",
		w:    10, h: 2,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[2;1H", // move to bottom-left
			"A",
			"\x1bD", // index
			"X",
		},
		want: []string{
			"A         ",
			" X        ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "IND Inside Scroll Region",
		w:    10, h: 2,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[1;3r", // scroll region
			"A",
			"\x1bD", // index
			"X",
		},
		want: []string{
			"A         ",
			" X        ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "IND Bottom of Scroll Region",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[1;3r", // scroll region
			"\x1b[4;1H", // below scroll region
			"B",
			"\x1b[3;1H", // move to last row of region
			"A",
			"\x1bD", // index
			"X",
		},
		want: []string{
			"          ",
			"A         ",
			" X        ",
			"B         ",
		},
		pos: uv.Pos(2, 2),
	},
	{
		name: "IND Bottom of Primary Screen with Scroll Region",
		w:    10, h: 5,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[1;3r", // scroll region
			"\x1b[3;1H", // move to last row of region
			"A",
			"\x1b[5;1H", // move to bottom-left
			"\x1bD",     // index
			"X",
		},
		want: []string{
			"          ",
			"          ",
			"A         ",
			"          ",
			"X         ",
		},
		pos: uv.Pos(1, 4),
	},
	{
		name: "IND Outside of Left/Right Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?69h", // enable left/right margins
			"\x1b[1;3r", // scroll region top/bottom
			"\x1b[3;5s", // scroll region left/right
			"\x1b[3;3H",
			"A",
			"\x1b[3;1H",
			"\x1bD", // index
			"X",
		},
		want: []string{
			"          ",
			"          ",
			"X A       ",
		},
		pos: uv.Pos(1, 2),
	},
	{
		name: "IND Inside of Left/Right Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"AAAAAA\r\n",
			"AAAAAA\r\n",
			"AAAAAA",
			"\x1b[?69h", // enable left/right margins
			"\x1b[1;3s", // set scroll region left/right
			"\x1b[1;3r", // set scroll region top/bottom
			"\x1b[3;1H", // Move to bottom left
			"\x1bD",     // index
		},
		want: []string{
			"AAAAAA    ",
			"AAAAAA    ",
			"   AAA    ",
		},
		pos: uv.Pos(0, 2),
	},

	// Erase Display [ansi.ED]
	{
		name: "ED Simple Erase Below",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[0J",
		},
		want: []string{
			"ABC     ",
			"D       ",
			"        ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "ED Erase Below with SGR State",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[0J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[41m", // set red background
			"\x1b[0J",
		},
		want: []string{
			"ABC     ",
			"D       ",
			"        ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "ED Erase Below with Multi-Cell Character",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"AB橋C\r\n",
			"DE橋F\r\n",
			"GH橋I",
			"\x1b[2;3H", // move to 2nd row 3rd column
			"\x1b[0J",
		},
		want: []string{
			"AB橋C   ",
			"DE      ",
			"        ",
		},
		pos: uv.Pos(2, 1),
	},
	{
		name: "ED Simple Erase Above",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[1J",
		},
		want: []string{
			"        ",
			"  F     ",
			"GHI     ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "ED Simple Erase Complete",
		w:    8, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[2J",
		},
		want: []string{
			"        ",
			"        ",
			"        ",
		},
		pos: uv.Pos(1, 1),
	},

	// Reverse Index [ansi.RI]
	{
		name: "RI No Scroll Region Top of Screen",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A\r\n",
			"B\r\n",
			"C\r\n",
			"\x1b[1;1H", // move to top-left
			"\x1bM",     // reverse index
			"X",
		},
		want: []string{
			"X         ",
			"A         ",
			"B         ",
			"C         ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "RI No Scroll Region Not Top of Screen",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A\r\n",
			"B\r\n",
			"C",
			"\x1b[2;1H",
			"\x1bM", // reverse index
			"X",
		},
		want: []string{
			"X         ",
			"B         ",
			"C         ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "RI Top/Bottom Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A\r\n",
			"B\r\n",
			"C",
			"\x1b[2;3r", // scroll region
			"\x1b[2;1H",
			"\x1bM", // reverse index
			"X",
		},
		want: []string{
			"A         ",
			"X         ",
			"B         ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "RI Outside of Top/Bottom Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"A\r\n",
			"B\r\n",
			"C",
			"\x1b[2;3r", // scroll region
			"\x1b[1;1H",
			"\x1bM", // reverse index
		},
		want: []string{
			"A         ",
			"B         ",
			"C         ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "RI Left/Right Scroll Region",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;3s", // scroll region left/right
			"\x1b[1;2H",
			"\x1bM",
		},
		want: []string{
			"A         ",
			"DBC       ",
			"GEF       ",
			" HI       ",
		},
		pos: uv.Pos(1, 0),
	},
	{
		name: "RI Outside Left/Right Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;3s", // scroll region left/right
			"\x1b[2;1H",
			"\x1bM",
		},
		want: []string{
			"ABC       ",
			"DEF       ",
			"GHI       ",
		},
		pos: uv.Pos(0, 0),
	},

	// Scroll Down [ansi.SD]
	{
		name: "SD Outside of Top/Bottom Scroll Region",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[3;4r", // scroll region top/bottom
			"\x1b[2;2H", // move cursor outside region
			"\x1b[T",    // scroll down
		},
		want: []string{
			"ABC       ",
			"DEF       ",
			"          ",
			"GHI       ",
		},
		pos: uv.Pos(1, 1),
	},

	// Scroll Up [ansi.SU]
	{
		name: "SU Simple Usage",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;2H",
			"\x1b[S",
		},
		want: []string{
			"DEF       ",
			"GHI       ",
			"          ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "SU Top/Bottom Scroll Region",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC\r\n",
			"DEF\r\n",
			"GHI",
			"\x1b[2;3r", // scroll region top/bottom
			"\x1b[1;1H",
			"\x1b[S",
		},
		want: []string{
			"ABC       ",
			"GHI       ",
			"          ",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "SU Left/Right Scroll Regions",
		w:    10, h: 3,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"ABC123\r\n",
			"DEF456\r\n",
			"GHI789",
			"\x1b[?69h", // enable left/right margins
			"\x1b[2;4s", // scroll region left/right
			"\x1b[2;2H",
			"\x1b[S",
		},
		want: []string{
			"AEF423    ",
			"DHI756    ",
			"G   89    ",
		},
		pos: uv.Pos(1, 1),
	},
	{
		name: "SU Preserves Pending Wrap",
		w:    10, h: 4,
		input: []string{
			"\x1b[1;10H", // move to top-right
			"\x1b[2J",    // clear screen
			"A",
			"\x1b[2;10H",
			"B",
			"\x1b[3;10H",
			"C",
			"\x1b[S",
			"X",
		},
		want: []string{
			"         B",
			"         C",
			"          ",
			"X         ",
		},
		pos: uv.Pos(1, 3),
	},
	{
		name: "SU Scroll Full Top/Bottom Scroll Region",
		w:    10, h: 5,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"top",
			"\x1b[5;1H",
			"ABCDEF",
			"\x1b[2;5r", // scroll region top/bottom
			"\x1b[4S",
		},
		want: []string{
			"top       ",
			"          ",
			"          ",
			"          ",
			"          ",
		},
		pos: uv.Pos(0, 0),
	},

	// Tab Clear [ansi.TBC]
	{
		name: "TBC Clear Single Tab Stop",
		w:    23, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?W",   // reset tabs
			"\t",        // tab to first stop
			"\x1b[g",    // clear current tab stop
			"\x1b[1G",   // move back to start
			"\t",        // tab again - should go to next stop
		},
		want: []string{"                       "},
		pos:  uv.Pos(16, 0),
	},
	{
		name: "TBC Clear All Tab Stops",
		w:    23, h: 1,
		input: []string{
			"\x1b[1;1H", // move to top-left
			"\x1b[2J",   // clear screen
			"\x1b[?W",   // reset tabs
			"\x1b[3g",   // clear all tab stops
			"\x1b[1G",   // move back to start
			"\t",        // tab - should go to end since no stops
		},
		want: []string{"                       "},
		pos:  uv.Pos(22, 0),
	},
	// Shift Out and Shift In [ansi.SO] [ansi.SI]
	{
		name: "SO and SI Switch Between G1 and G0",
		w:    10, h: 1,
		input: []string{
			"\x1b)0", // G1 is DEC special graphics
			"\x0eqx",
			"\x0fqx",
		},
		want: []string{"─│qx      "},
		pos:  uv.Pos(4, 0),
	},
	// Single Shift 2 and 3 [ansi.SS2] [ansi.SS3]
	{
		name: "SS2 Applies to One Character",
		w:    10, h: 1,
		input: []string{
			"\x1b*0", // G2 is DEC special graphics
			"\x1bNqqq",
		},
		want: []string{"─qq       "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "SS2 After Printed Characters",
		w:    10, h: 1,
		input: []string{
			"\x1b*0",
			"qq\x1bNqq",
		},
		want: []string{"qq─q      "},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "SS2 Applies to the Next Write",
		w:    10, h: 1,
		input: []string{
			"\x1b*0",
			"\x1bN",
			"qq",
		},
		want: []string{"─q        "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "SS3 Applies to One Character",
		w:    10, h: 1,
		input: []string{
			"\x1b+0", // G3 is DEC special graphics
			"\x1bOqq",
		},
		want: []string{"─q        "},
		pos:  uv.Pos(2, 0),
	},
	{
		name: "SS3 C1 Applies to One Character",
		w:    10, h: 1,
		input: []string{
			"\x1b+0",
			"\x8fqq",
		},
		want: []string{"─q        "},
		pos:  uv.Pos(2, 0),
	},
	// Next Line [ansi.NEL]
	{
		name: "NEL Moves to the Start of the Next Line",
		w:    5, h: 3,
		input: []string{"ab\x1bEc"},
		want:  []string{"ab   ", "c    ", "     "},
		pos:   uv.Pos(1, 1),
	},
	{
		name: "NEL C1 Moves to the Start of the Next Line",
		w:    5, h: 3,
		input: []string{"ab\x85c"},
		want:  []string{"ab   ", "c    ", "     "},
		pos:   uv.Pos(1, 1),
	},
	{
		name: "NEL Scrolls at the Bottom Margin",
		w:    5, h: 2,
		input: []string{
			"a",
			"\x1b[2;1H",
			"b\x1bEc",
		},
		want: []string{"b    ", "c    "},
		pos:  uv.Pos(1, 1),
	},
	{
		name: "NEL Scrolls Only the Scroll Region",
		w:    3, h: 3,
		input: []string{
			"a\r\nb\r\nc",
			"\x1b[1;2r", // scroll region
			"\x1b[2;1H",
			"\x1bEd",
		},
		want: []string{"b  ", "d  ", "c  "},
		pos:  uv.Pos(1, 1),
	},
	{
		name: "NEL Returns to the Left Margin",
		w:    6, h: 3,
		input: []string{
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // set left/right margin
			"\x1b[1;4H",
			"\x1bEX",
		},
		want: []string{"      ", "  X   ", "      "},
		pos:  uv.Pos(3, 1),
	},
	{
		name: "NEL Scrolls Within the Left and Right Margins",
		w:    6, h: 2,
		input: []string{
			"abcdef\r\nghijkl",
			"\x1b[?69h", // enable left/right margins
			"\x1b[3;5s", // set left/right margin
			"\x1b[2;4H",
			"\x1bEX",
		},
		want: []string{"abijkf", "ghX  l"},
		pos:  uv.Pos(3, 1),
	},
	// Copy Rectangular Area [ansi.DECCRA]
	{
		name: "DECCRA Non Overlapping",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[2;2;4;4;1;5;5;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDjklH", "IJKLrstP", "QRSTz01X", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Overlapping Down Right",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[2;2;4;4;1;3;3;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrjklvwx", "yzrst345",
			"ABz01FGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Overlapping Up Left",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[3;3;5;5;1;2;2;1$v"},
		want: []string{
			"abcdefgh", "istumnop", "q012uvwx", "yCDE2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Overlapping Same Line Right",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[1;1;1;4;1;1;3;1$v"},
		want: []string{
			"ababcdgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Overlapping Same Line Left",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[1;3;1;6;1;1;1;1$v"},
		want: []string{
			"cdefefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Default Source",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[;;2;2;;5;5$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDabGH", "IJKLijOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Default Destination",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[2;2;4;4$v"},
		want: []string{
			"jkldefgh", "rstlmnop", "z01tuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Invalid Source",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[2;2;1;1;1;5;5;1$v", "\x1b[2;3;4;2;1;5;5;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Destination Clipped",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[2;2;4;4;1;8;8;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!j",
		},
	},
	{
		name: "DECCRA Destination Clamped",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[1;1;2;2;1;20;20;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!a",
		},
	},
	{
		name: "DECCRA Source Clipped",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[8;8;20;20;1;1;1;1$v"},
		want: []string{
			"@bcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Origin Mode",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;8s\x1b[2;8r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[1;1;3;3;1;4;4;1$v",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDjklH", "IJKLrstP", "QRSTz01X", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Origin Mode Destination Clipped To Margins",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;4s\x1b[2;4r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[;;;;;2;2$v",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrjkuvwx", "yzrs2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECCRA Ignores Margins",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[3;6s\x1b[3;6r", // margins
			"\x1b[2;2;4;4;1;5;5;1$v",
			"\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDjklH", "IJKLrstP", "QRSTz01X", "YZ6789!@",
		},
		pos: uv.Pos(0, 0),
	},
	{
		name: "DECCRA Cursor Does Not Move",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[4;3H", "\x1b[2;2;4;4;1;5;5;1$v"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDjklH", "IJKLrstP", "QRSTz01X", "YZ6789!@",
		},
		pos: uv.Pos(2, 3),
	},
	{
		name: "DECCRA Wide Character",
		w:    6, h: 2,
		input: []string{"世界ab\r\nxxxxxx", "\x1b[1;1;1;2;1;2;5$v", "\x1b[1;2;1;3;1;1;1$v"},
		want:  []string{"  界ab", "xxxx世"},
		pos:   uv.Pos(5, 1),
	},

	// Fill Rectangular Area [ansi.DECFRA]
	{
		name: "DECFRA Basic",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[37;5;5;7;7$x"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD%%%H", "IJKL%%%P", "QRST%%%X", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Invalid Rectangle",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[37;5;5;4;4$x"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Default Rectangle",
		w:    8, h: 3,
		input: []string{"\x1b[37$x"},
		want:  []string{"%%%%%%%%", "%%%%%%%%", "%%%%%%%%"},
	},
	{
		name: "DECFRA Default Character",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[;5;5;7;7$x"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD   H", "IJKL   P", "QRST   X", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Zero Character",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[0;5;5;7;7$x"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD   H", "IJKL   P", "QRST   X", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Characters Not Accepted",
		w:    8, h: 1,
		input: []string{"abcdefgh", "\x1b[$x", "\x1b[31$x", "\x1b[127$x", "\x1b[159$x", "\x1b[256$x", "\x1b[10000$x"},
		want:  []string{"abcdefgh"},
		pos:   uv.Pos(7, 0),
	},
	{
		name: "DECFRA Latin 1",
		w:    8, h: 1,
		input: []string{"abcdefgh", "\x1b[255;1;1;1;1$x", "\x1b[160;2;2;2;2$x", "\x1b[126;3;3;3;3$x", "\x1b[32;4;4;4;4$x"},
		want:  []string{"ÿ\u00a0~ efgh"},
		pos:   uv.Pos(7, 0),
	},
	{
		name: "DECFRA Origin Mode",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;8s\x1b[2;8r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[37;1;1;3;3$x",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "i%%%mnop", "q%%%uvwx", "y%%%2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Origin Mode Outside Margins",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;5s\x1b[2;5r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[37;5;5;8;8$x",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD%FGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Origin Mode Default Rectangle",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;3s\x1b[2;3r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[37$x",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "i%%lmnop", "q%%tuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Clipped",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[37;8;8;20;20$x"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!%",
		},
	},
	{
		name: "DECFRA Ignores Margins",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[3;6s\x1b[3;6r", // margins
			"\x1b[37;5;5;7;7$x",
			"\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD%%%H", "IJKL%%%P", "QRST%%%X", "YZ6789!@",
		},
	},
	{
		name: "DECFRA Cursor Does Not Move",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[4;3H", "\x1b[37;2;2;4;4$x"},
		want: []string{
			"abcdefgh", "i%%%mnop", "q%%%uvwx", "y%%%2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
		pos: uv.Pos(2, 3),
	},
	{
		name: "DECFRA Wide Character",
		w:    6, h: 1,
		input: []string{"世界ab", "\x1b[37;1;2;1;3$x"},
		want:  []string{" %% ab"},
		pos:   uv.Pos(5, 0),
	},

	// Erase Rectangular Area [ansi.DECERA]
	{
		name: "DECERA Basic",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[5;5;7;7$z"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD   H", "IJKL   P", "QRST   X", "YZ6789!@",
		},
	},
	{
		name: "DECERA Invalid Rectangle",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[5;5;4;4$z"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECERA Default Rectangle",
		w:    8, h: 3,
		input: []string{"abcdefgh\r\nabcdefgh\r\nabcdefgh", "\x1b[$z"},
		want:  []string{"        ", "        ", "        "},
		pos:   uv.Pos(7, 2),
	},
	{
		name: "DECERA Zero Parameters",
		w:    8, h: 3,
		input: []string{"abcdefgh\r\nabcdefgh\r\nabcdefgh", "\x1b[0;0;0;0$z"},
		want:  []string{"        ", "        ", "        "},
		pos:   uv.Pos(7, 2),
	},
	{
		name: "DECERA Origin Mode",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[2;8s\x1b[2;8r", // margins
			"\x1b[?6h",                    // origin mode
			"\x1b[1;1;3;3$z",
			"\x1b[?6l\x1b[H",
		},
		want: []string{
			"abcdefgh", "i   mnop", "q   uvwx", "y   2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
	},
	{
		name: "DECERA Clipped",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[8;8;20;20$z"},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789! ",
		},
	},
	{
		name: "DECERA Ignores Margins",
		w:    8, h: 8,
		input: []string{
			rectData,
			"\x1b[?69h\x1b[3;6s\x1b[3;6r", // margins
			"\x1b[5;5;7;7$z",
			"\x1b[H",
		},
		want: []string{
			"abcdefgh", "ijklmnop", "qrstuvwx", "yz012345",
			"ABCD   H", "IJKL   P", "QRST   X", "YZ6789!@",
		},
	},
	{
		name: "DECERA Cursor Does Not Move",
		w:    8, h: 8,
		input: []string{rectData, "\x1b[4;3H", "\x1b[2;2;4;4$z"},
		want: []string{
			"abcdefgh", "i   mnop", "q   uvwx", "y   2345",
			"ABCDEFGH", "IJKLMNOP", "QRSTUVWX", "YZ6789!@",
		},
		pos: uv.Pos(2, 3),
	},
	{
		name: "DECERA Wide Character",
		w:    6, h: 1,
		input: []string{"世界ab", "\x1b[1;2;1;3$z"},
		want:  []string{"    ab"},
		pos:   uv.Pos(5, 0),
	},

	// Save and Restore Cursor [ansi.DECSC] [ansi.DECRC] [ansi.SCOSC]
	// [ansi.SCORC]
	{
		name: "DECRC Restores Position And G0 Designation",
		w:    10, h: 3,
		input: []string{
			"ab\x1b(0\x1b7", // save with G0 as special drawing
			"\x1b(B",        // G0 back to USASCII
			"\x1b[3;5H",
			"\x1b8",
			"q",
		},
		want: []string{"ab─       ", "          ", "          "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "DECRC Restores G2 And Locking Shift 2",
		w:    10, h: 2,
		input: []string{
			"\x1b*0\x1bn\x1b7", // G2 is special drawing and is in GL
			"\x1bo",            // GL is G3, which is USASCII
			"\x1b[2;1H",
			"\x1b8",
			"q",
		},
		want: []string{"─         ", "          "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECRC Restores GL",
		w:    10, h: 2,
		input: []string{
			"\x1b+0\x1bo\x1b7", // G3 is special drawing and is in GL
			"\x1bn",            // GL is G2, which is USASCII
			"\x1b[2;1H",
			"\x1b8",
			"q",
		},
		want: []string{"─         ", "          "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECRC Restores Origin Mode",
		w:    10, h: 5,
		input: []string{
			"\x1b[2;4r\x1b[?6h\x1b[2;3H\x1b7", // origin mode on, in the region
			"\x1b[?6l\x1b[1;1H",
			"\x1b8X",
			"\x1b[1;1HY", // relative to the region again
		},
		want: []string{"          ", "Y         ", "  X       ", "          ", "          "},
		pos:  uv.Pos(1, 1),
	},
	{
		name: "DECRC Restores Origin Mode Reset",
		w:    10, h: 5,
		input: []string{
			"\x1b7",
			"\x1b[2;4r\x1b[?6h",
			"\x1b8",
			"\x1b[1;1HX", // relative to the screen
		},
		want: []string{"X         ", "          ", "          ", "          ", "          "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECRC Restores Pending Wrap",
		w:    5, h: 2,
		input: []string{
			"abcde\x1b7",
			"\x1b[2;1H",
			"\x1b8",
			"f",
		},
		want: []string{"abcde", "f    "},
		pos:  uv.Pos(1, 1),
	},
	{
		name: "DECRC Restores No Pending Wrap",
		w:    5, h: 2,
		input: []string{
			"abcd\x1b7",
			"e",
			"\x1b8",
			"f",
		},
		want: []string{"abcdf", "     "},
		pos:  uv.Pos(4, 0),
	},
	{
		name: "DECRC Without Save Goes Home And Resets",
		w:    5, h: 3,
		input: []string{
			"abc\x1b(0\x1b[2;2H",
			"\x1b8",
			"q",
		},
		want: []string{"qbc  ", "     ", "     "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECRC Without Save Resets Origin Mode",
		w:    5, h: 3,
		input: []string{
			"\x1b[2;3r\x1b[?6h",
			"\x1b8",
			"\x1b[3;1HX", // relative to the screen
		},
		want: []string{"     ", "     ", "X    "},
		pos:  uv.Pos(1, 2),
	},
	{
		name: "SCORC Restores SCOSC",
		w:    10, h: 2,
		input: []string{
			"ab\x1b[s",
			"\x1b[2;4Hxy",
			"\x1b[uZ",
		},
		want: []string{"abZ       ", "   xy     "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "SCORC Restores DECSC",
		w:    10, h: 2,
		input: []string{
			"ab\x1b7",
			"\x1b[2;4H",
			"\x1b[uZ",
		},
		want: []string{"abZ       ", "          "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "SCOSC Is DECSLRM With Margins Enabled",
		w:    10, h: 2,
		input: []string{
			"ab\x1b[?69h\x1b[3;8s", // margins, not a save
			"\x1b[2;4H",
			"\x1b[uZ", // restores home: nothing was saved
		},
		want: []string{"Zb        ", "          "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "Mode 1048 Saves And Restores",
		w:    10, h: 2,
		input: []string{
			"ab\x1b[?1048h",
			"\x1b[2;1H",
			"\x1b[?1048lc",
		},
		want: []string{"abc       ", "          "},
		pos:  uv.Pos(3, 0),
	},
	{
		name: "Mode 1049 Restores G0 Designation On Return",
		w:    10, h: 1,
		input: []string{
			"\x1b[?1049h\x1b(0", // special drawing in the alternate screen
			"\x1b[?1049lq",
		},
		want: []string{"q         "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "Mode 1049 Restores Origin Mode On Return",
		w:    10, h: 3,
		input: []string{
			"\x1b[?1049h\x1b[2;3r\x1b[?6h",
			"\x1b[?1049l\x1b[3;1HX", // relative to the screen
		},
		want: []string{"          ", "          ", "X         "},
		pos:  uv.Pos(1, 2),
	},
	{
		name: "DECSC Slots Are Per Screen: Alternate Screen Starts Unsaved",
		w:    10, h: 3,
		input: []string{
			"\x1b[2;2H\x1b7",
			"\x1b[?1047h", // alternate screen, no save
			"\x1b[3;3H",
			"\x1b8Z",
		},
		want: []string{"Z         ", "          ", "          "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSC Slots Are Per Screen: Main Screen Keeps Its Slot",
		w:    10, h: 3,
		input: []string{
			"\x1b[2;2H\x1b7",
			"\x1b[?1047h\x1b[3;3H\x1b7", // alternate screen saves its own
			"\x1b[?1047l\x1b8Y",
		},
		want: []string{"          ", " Y        ", "          "},
		pos:  uv.Pos(2, 1),
	},
	{
		name: "DECSC Slots Are Per Screen: Alternate Screen Keeps Its Slot",
		w:    10, h: 3,
		input: []string{
			"\x1b[2;2H\x1b7",
			"\x1b[?1047h\x1b[3;3H\x1b7",
			"\x1b[?1047l\x1b[?1047h", // back to the alternate screen
			"\x1b8Z",
		},
		want: []string{"          ", "          ", "  Z       "},
		pos:  uv.Pos(3, 2),
	},

	// Soft Terminal Reset (DECSTR)
	{
		name: "DECSTR Keeps Screen And Cursor",
		w:    6, h: 3,
		input: []string{
			"abc\x1b[2;4Hdef",
			"\x1b[!p",
		},
		want: []string{"abc   ", "   def", "      "},
		pos:  uv.Pos(5, 1),
	},
	{
		name: "DECSTR Resets Origin Mode",
		w:    6, h: 4,
		input: []string{
			"\x1b[?6h",
			"\x1b[!p",
			"\x1b[3;4r", // would home the cursor to the third line if DECOM were set
			"\x1b[1;1HX",
		},
		want: []string{"X     ", "      ", "      ", "      "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Sets Autowrap",
		w:    4, h: 2,
		input: []string{
			"\x1b[?7l",
			"\x1b[!p",
			"abcdef",
		},
		want: []string{"abcd", "ef  "},
		pos:  uv.Pos(2, 1),
	},
	{
		name: "DECSTR Resets Top And Bottom Margins",
		w:    3, h: 4,
		input: []string{
			"\x1b[1;2r",
			"\x1b[!p",
			"\x1b[4;1H",
			"a\r\nb",
		},
		want: []string{"   ", "   ", "a  ", "b  "},
		pos:  uv.Pos(1, 3),
	},
	{
		name: "DECSTR Resets Left And Right Margins",
		w:    8, h: 2,
		input: []string{
			"\x1b[?69h\x1b[3;6s",
			"\x1b[!p",
			"\x1b[1;5H\rX",
		},
		want: []string{"X       ", "        "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Resets G0 And G1",
		w:    4, h: 1,
		input: []string{
			"\x1b(0\x1b)0\x0e",
			"\x1b[!p",
			"q",
		},
		want: []string{"q   "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Resets G2 And GL",
		w:    4, h: 1,
		input: []string{
			"\x1b*0\x1bn",
			"\x1b[!p",
			"q",
		},
		want: []string{"q   "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Clears Single Shift",
		w:    4, h: 1,
		input: []string{
			"\x1b*0\x8e",
			"\x1b[!p",
			"q",
		},
		want: []string{"q   "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Resets Saved Cursor Position",
		w:    6, h: 3,
		input: []string{
			"\x1b[2;4H\x1b7",
			"\x1b[!p",
			"\x1b[3;6H\x1b8",
			"X",
		},
		want: []string{"X     ", "      ", "      "},
		pos:  uv.Pos(1, 0),
	},
	{
		name: "DECSTR Keeps Tab Stops",
		w:    16, h: 1,
		input: []string{
			"\x1b[3g\x1b[1;5H\x1bH",
			"\x1b[!p",
			"\x1b[1G\tX",
		},
		want: []string{"    X           "},
		pos:  uv.Pos(5, 0),
	},

	// Screen Alignment Display (DECALN)
	{
		name: "DECALN Fills Screen",
		w:    4, h: 2,
		input: []string{
			"ab\x1b[2;3H",
			"\x1b#8",
		},
		want: []string{"EEEE", "EEEE"},
		pos:  uv.Pos(0, 0),
	},
	{
		name: "DECALN Resets Top And Bottom Margins",
		w:    4, h: 3,
		input: []string{
			"\x1b[1;2r",
			"\x1b#8",
			"\x1b[3;1H\nz",
		},
		want: []string{"EEEE", "EEEE", "z   "},
		pos:  uv.Pos(1, 2),
	},
	{
		name: "DECALN Resets Left And Right Margins",
		w:    6, h: 2,
		input: []string{
			"\x1b[?69h\x1b[2;4s",
			"\x1b#8",
			"abcdef",
		},
		want: []string{"abcdef", "EEEEEE"},
		pos:  uv.Pos(5, 0),
	},
	{
		name: "DECALN Resets Pending Wrap",
		w:    3, h: 2,
		input: []string{
			"abc",
			"\x1b#8",
			"x",
		},
		want: []string{"xEE", "EEE"},
		pos:  uv.Pos(1, 0),
	},
}

// TestTerminal tests the terminal.
func TestTerminal(t *testing.T) {
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			term := newTestTerminal(t, tt.w, tt.h)
			for _, in := range tt.input {
				term.Write([]byte(in))
			}
			got := termText(term)
			if len(got) != len(tt.want) {
				t.Errorf("output length doesn't match: want %d, got %d", len(tt.want), len(got))
			}
			for i := 0; i < len(got) && i < len(tt.want); i++ {
				if got[i] != tt.want[i] {
					t.Errorf("line %d doesn't match:\nwant: %q\ngot:  %q", i+1, tt.want[i], got[i])
				}
			}
			pos := term.CursorPosition()
			if pos != tt.pos {
				t.Errorf("cursor position doesn't match: want %v, got %v", tt.pos, pos)
			}
		})
	}
}

func termText(term *Emulator) []string {
	var lines []string
	for y := range term.Height() {
		var line string
		for x := 0; x < term.Width(); x++ {
			cell := term.CellAt(x, y)
			if cell == nil {
				continue
			}
			line += cell.String()
			x += cell.Width - 1
		}
		lines = append(lines, line)
	}
	return lines
}

func TestPrimaryDeviceAttributes(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	const want = "\x1b[?62;1;4;22;28c"
	done := make(chan string, 1)
	go func() { done <- readInputs(t, e, len(want)) }()
	if _, err := e.WriteString("\x1b[c"); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

// DECRQM reports insert/replace mode, and RIS puts it back to replace.
func TestInsertReplaceMode(t *testing.T) {
	e := newTestTerminal(t, 10, 1)
	request := func() string {
		t.Helper()
		done := make(chan struct{})
		go func() {
			e.WriteString("\x1b[4$p")
			close(done)
		}()
		got := readInputs(t, e, len("\x1b[4;2$y"))
		<-done
		return got
	}

	if got, want := request(), "\x1b[4;2$y"; got != want {
		t.Fatalf("default: got %q, want %q", got, want)
	}
	e.WriteString("\x1b[4h")
	if got, want := request(), "\x1b[4;1$y"; got != want {
		t.Fatalf("after set: got %q, want %q", got, want)
	}
	e.WriteString("\x1bc")
	if got, want := request(), "\x1b[4;2$y"; got != want {
		t.Fatalf("after RIS: got %q, want %q", got, want)
	}
	e.WriteString("ABC\x1b[1Gx")
	if got, want := termText(e)[0], "xBC       "; got != want {
		t.Fatalf("after RIS: got %q, want %q", got, want)
	}
}

// Erasing the whole screen fills it with the current background color, like
// the other erase sequences do.
func TestEraseDisplayKeepsBackground(t *testing.T) {
	term := newTestTerminal(t, 4, 2)
	term.WriteString("ab\x1b[44m\x1b[2J\x1b[0m")
	for y := range 2 {
		for x := range 4 {
			cell := term.CellAt(x, y)
			if cell == nil || cell.Style.Bg == nil || cell.Content != " " {
				t.Fatalf("cell %d,%d: got %+v, want a blank with a background", x, y, cell)
			}
		}
	}
}

// The columns the column operations blank take the current background color,
// and every column they shift is marked as changed.
func TestColumnOpsBlankAndDamage(t *testing.T) {
	for _, tc := range []struct {
		name, cursor, seq string
		blank             int
	}{
		{"DECIC", "\x1b[1;3H", "\x1b['}", 2},
		{"DECDC", "\x1b[1;3H", "\x1b['~", 5},
		{"SL", "\x1b[1;3H", "\x1b[ @", 5},
		{"SR", "\x1b[1;3H", "\x1b[ A", 1},
		{"DECBI", "\x1b[1;2H", "\x1b6", 1},
		{"DECFI", "\x1b[1;6H", "\x1b9", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := newTestTerminal(t, 6, 1)
			term.WriteString("abcdef\x1b[?69h\x1b[2;6s" + tc.cursor)
			term.scr.ClearTouched()
			term.WriteString("\x1b[44m" + tc.seq)
			if cell := term.CellAt(tc.blank, 0); cell.Content != " " || cell.Style.Bg == nil {
				t.Errorf("cell %d: got %+v, want a blank with a background", tc.blank, cell)
			}
			if got := term.scr.Touched()[0]; got == nil || got.LastCell != 6 {
				t.Errorf("touched: got %+v, want cells up to the right margin", got)
			}
		})
	}
}

// SGR 21 is a double underline, as in ECMA-48 and xterm, wherever it appears
// in the sequence, while a color index 21 stays a color.
func TestSgr21DoubleUnderline(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  uv.UnderlineStyle
	}{
		{"\x1b[21mx", uv.UnderlineDouble},
		{"\x1b[1;21;3mx", uv.UnderlineDouble},
		{"\x1b[21;24mx", uv.UnderlineNone},
		{"\x1b[38;5;21mx", uv.UnderlineNone},
		{"\x1b[4;21mx", uv.UnderlineDouble},
	} {
		term := newTestTerminal(t, 4, 1)
		term.WriteString(tc.input)
		if got := term.CellAt(0, 0).Style.Underline; got != tc.want {
			t.Errorf("%q: got underline %v, want %v", tc.input, got, tc.want)
		}
	}
	term := newTestTerminal(t, 4, 1)
	term.WriteString("\x1b[1;21;3mx")
	if a := term.CellAt(0, 0).Style.Attrs; a&uv.AttrBold == 0 || a&uv.AttrItalic == 0 {
		t.Errorf("expected bold and italic around SGR 21, got attrs %b", a)
	}
}

// A huge CHT or CBT count stops once no tab stop is left to move to, where
// it used to loop through the whole count doing nothing. The count is the
// largest the parser accepts.
func TestTabHugeCount(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		pos   uv.Position
	}{
		{"CHT", strings.Repeat("\x1b[2147483646I", 100), uv.Pos(9, 0)},
		{"CBT", "\x1b[1;6H" + strings.Repeat("\x1b[2147483646Z", 100), uv.Pos(0, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term := newTestTerminal(t, 10, 1)
			done := make(chan struct{})
			go func() {
				term.WriteString(tc.input)
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("still moving the cursor after 1s")
			}
			if pos := term.CursorPosition(); pos != tc.pos {
				t.Errorf("cursor position: want %v, got %v", tc.pos, pos)
			}
		})
	}
}

// A count of 0 does what a count of 1 does, as in xterm.
func TestZeroCount(t *testing.T) {
	for _, final := range "@ABCDEFILMPSTXZabe" {
		t.Run(string(final), func(t *testing.T) {
			run := func(count string) ([]string, uv.Position) {
				term := newTestTerminal(t, 12, 5)
				for y := range 5 {
					term.WriteString(string(rune('A'+y)) + "bcdefghijkl")
				}
				term.WriteString("\x1b[3;6H\x1b[" + count + string(final))
				return termText(term), term.CursorPosition()
			}
			got, gotPos := run("0")
			want, wantPos := run("1")
			if !slices.Equal(got, want) || gotPos != wantPos {
				t.Errorf("CSI 0 %c: got %q at %v, want %q at %v", final, got, gotPos, want, wantPos)
			}
		})
	}
}

func TestAltScreenSizedWhenUsed(t *testing.T) {
	e := NewEmulator(20, 5)
	if w := e.scrs[1].Width(); w != 0 {
		t.Fatalf("alt screen allocated up front: width %d", w)
	}

	e.Resize(30, 6)
	e.WriteString("\x1b[?1049hab\x1b[6;30Hz")

	if !e.IsAltScreen() || e.Width() != 30 || e.Height() != 6 {
		t.Fatalf("alt screen %dx%d, alt %v; want 30x6", e.Width(), e.Height(), e.IsAltScreen())
	}

	if got := e.CellAt(0, 0).Content + e.CellAt(29, 5).Content; got != "az" {
		t.Fatalf("alt screen corners %q, want az", got)
	}

	e.Resize(25, 4)
	e.WriteString("\x1b[?1049l")
	if e.IsAltScreen() || e.Width() != 25 || e.Height() != 4 {
		t.Fatalf("back on the main screen: %dx%d, alt %v", e.Width(), e.Height(), e.IsAltScreen())
	}
}

func TestAltScreenKeepsMarginsWhenReentered(t *testing.T) {
	e := NewEmulator(20, 10)
	e.WriteString("\x1b[?1049h\x1b[3;8r\x1b[?1049l\x1b[?1049h")

	want := uv.Rect(0, 2, 20, 6)
	if got := e.scr.ScrollRegion(); got != want {
		t.Fatalf("alt screen margins %v, want %v", got, want)
	}
}

func TestGraphemeClusteringMode(t *testing.T) {
	e := newTestTerminal(t, 20, 5)
	for _, seq := range []string{"", "\x1b[?2027l"} {
		e.WriteString(seq)
		if got := e.WidthMethod(); got != ansi.GraphemeWidth {
			t.Fatalf("width method %v after %q, want grapheme", got, seq)
		}

		done := make(chan string, 1)
		go func() { done <- readInputs(t, e, 11) }()
		e.WriteString("\x1b[?2027$p")
		if got, want := <-done, "\x1b[?2027;3$y"; got != want {
			t.Fatalf("DECRQM reply after %q is %q, want %q", seq, got, want)
		}
	}
}

func TestGraphemeClusterWidth(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"ZWJ sequence", "\U0001F468\u200D\U0001F469\u200D\U0001F467"},
		{"flag", "\U0001F1FA\U0001F1F8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 5)
			e.WriteString(tt.input + "x")
			if c := e.CellAt(0, 0); c.Content != tt.input || c.Width != 2 {
				t.Fatalf("cell %q width %d, want %q width 2", c.Content, c.Width, tt.input)
			}
			if got := e.CellAt(2, 0).Content; got != "x" {
				t.Fatalf("cell after cluster %q, want x", got)
			}
		})
	}
}

// TestAltScreenCursorStyle verifies that switching screens tells the host the
// cursor style of the screen switched to, when it differs.
func TestAltScreenCursorStyle(t *testing.T) {
	e := NewEmulator(20, 10)
	if _, err := e.WriteString("\x1b[5 q\x1b[?1049h\x1b[2 q"); err != nil {
		t.Fatal(err)
	}

	type cursorStyle struct {
		style CursorStyle
		blink bool
	}
	var got []cursorStyle
	e.SetCallbacks(Callbacks{CursorStyle: func(style CursorStyle, blink bool) {
		got = append(got, cursorStyle{style, blink})
	}})
	if _, err := e.WriteString("\x1b[?1049l\x1b[?1049h"); err != nil {
		t.Fatal(err)
	}
	if want := []cursorStyle{{CursorBar, true}}; !slices.Equal(got, want) {
		t.Fatalf("got callbacks %v, want %v", got, want)
	}
}

// TestSaveCursorState checks what DECSC saves that the text of the screen
// doesn't show: the pen and the hyperlink, but not the cursor visibility and
// shape.
func TestSaveCursorState(t *testing.T) {
	const link = "\x1b]8;id=1;https://example.com/\x1b\\"
	for _, tc := range []struct {
		name  string
		input string
		want  uv.Cell
	}{
		{"Restores Pen And Link", "\x1b[1;31m" + link + "\x1b7\x1b[0m\x1b]8;;\x1b\\\x1b8X", uv.Cell{
			Content: "X",
			Width:   1,
			Style:   uv.Style{Fg: ansi.Red, Attrs: uv.AttrBold},
			Link:    uv.Link{URL: "https://example.com/", Params: "id=1"},
		}},
		{"Restores Background Pen", "\x1b[44m\x1b7\x1b[0m\x1b8X", uv.Cell{
			Content: "X",
			Width:   1,
			Style:   uv.Style{Bg: ansi.Blue},
		}},
		{"Without Save Resets Pen And Link", "\x1b[1;31m" + link + "\x1b8X", uv.Cell{Content: "X", Width: 1}},
		{"SCORC Restores Pen", "\x1b[3m\x1b[s\x1b[0m\x1b[uX", uv.Cell{
			Content: "X",
			Width:   1,
			Style:   uv.Style{Attrs: uv.AttrItalic},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 2)
			e.WriteString(tc.input)
			if got := *e.CellAt(0, 0); got != tc.want {
				t.Fatalf("cell %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestRestoreCursorKeepsVisibilityAndShape checks that restoring leaves the
// cursor visibility and shape as they are, and tells the host nothing about
// them.
func TestRestoreCursorKeepsVisibilityAndShape(t *testing.T) {
	for _, tc := range []struct {
		name            string
		input           string
		restore         string
		hidden          bool
		style           CursorStyle
		blink           bool
		wantPositionCbs int
	}{
		{"Hidden After Save", "\x1b7\x1b[?25l\x1b[6 q\x1b[2;2H", "\x1b8", true, CursorBar, false, 1},
		{"Visible After Save", "\x1b[?25l\x1b[4 q\x1b7\x1b[?25h\x1b[2 q\x1b[2;2H", "\x1b8", false, CursorBlock, false, 1},
		{"SCORC", "\x1b[s\x1b[?25l\x1b[6 q\x1b[2;2H", "\x1b[u", true, CursorBar, false, 1},
		{"Mode 1048", "\x1b[?1048h\x1b[?25l\x1b[6 q\x1b[2;2H", "\x1b[?1048l", true, CursorBar, false, 1},
		{"Without Save", "\x1b[?25l\x1b[6 q\x1b[2;2H", "\x1b8", true, CursorBar, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 3)
			var visibility, style, position int
			e.SetCallbacks(Callbacks{
				CursorVisibility: func(bool) { visibility++ },
				CursorStyle:      func(CursorStyle, bool) { style++ },
				CursorPosition:   func(_, _ uv.Position) { position++ },
			})
			e.WriteString(tc.input)
			visibility, style, position = 0, 0, 0

			e.WriteString(tc.restore)
			if got := e.CursorHidden(); got != tc.hidden {
				t.Errorf("hidden %v, want %v", got, tc.hidden)
			}
			if gotStyle, gotBlink := e.CursorStyle(); gotStyle != tc.style || gotBlink != tc.blink {
				t.Errorf("style %v blink %v, want %v blink %v", gotStyle, gotBlink, tc.style, tc.blink)
			}
			if got := e.CursorPosition(); got != uv.Pos(0, 0) {
				t.Errorf("position %v, want home", got)
			}
			if visibility != 0 || style != 0 {
				t.Errorf("restoring told the host about visibility %d times and shape %d times", visibility, style)
			}
			if position != tc.wantPositionCbs {
				t.Errorf("position callback fired %d times, want %d", position, tc.wantPositionCbs)
			}
		})
	}
}

// TestRestoreCursorAfterResize checks that a saved position is clamped to the
// current screen, and that a pending wrap only holds at the last column.
func TestRestoreCursorAfterResize(t *testing.T) {
	for _, tc := range []struct {
		name         string
		input        string
		w, h         int
		want         []string
		wantX, wantY int
	}{
		{"Shrunk Stays After The Text", "abcdefgh\x1b7\r", 5, 2, []string{"abcde", "fghZ "}, 4, 1},
		{"Grown Stays After The Text", "abcdefgh\x1b7\r", 10, 2, []string{"abcdefghZ ", "          "}, 9, 0},
		{"Wide Keeps Pending Wrap", "abcdef\u4e00\x1b7\r", 8, 2, []string{"abcdef\u4e00", "Z       "}, 1, 1},
		{"Same Width Keeps Pending Wrap", "abcdefgh\x1b7\r", 8, 2, []string{"abcdefgh", "Z       "}, 1, 1},
		{"Clamps Row", "\x1b[4;2H\x1b7\x1b[1;1H", 8, 2, []string{"        ", " Z      "}, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestTerminal(t, 8, 4)
			e.WriteString(tc.input)
			e.Resize(tc.w, tc.h)
			e.WriteString("\x1b8Z")
			if got := termText(e); !slices.Equal(got, tc.want) {
				t.Errorf("screen %q, want %q", got, tc.want)
			}
			if got := e.CursorPosition(); got != uv.Pos(tc.wantX, tc.wantY) {
				t.Errorf("position %v, want %d,%d", got, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestSoftResetModes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		mode  ansi.Mode
		want  ansi.ModeSetting
	}{
		{"DECTCEM", "\x1b[?25l", ansi.ModeTextCursorEnable, ansi.ModeSet},
		{"IRM", "\x1b[4h", ansi.ModeInsertReplace, ansi.ModeReset},
		{"DECOM", "\x1b[?6h", ansi.ModeOrigin, ansi.ModeReset},
		{"DECAWM", "\x1b[?7l", ansi.ModeAutoWrap, ansi.ModeSet},
		{"DECCKM", "\x1b[?1h", ansi.ModeCursorKeys, ansi.ModeReset},
		{"DECKPNM", "\x1b=", ansi.ModeNumericKeypad, ansi.ModeReset},
		{"DECLRMM", "\x1b[?69h", ansi.ModeLeftRightMargin, ansi.ModeReset},
		{"LNM Kept", "\x1b[20h", ansi.ModeLineFeedNewLine, ansi.ModeSet},
		{"Mouse Kept", "\x1b[?1000h\x1b[?1006h", ansi.ModeMouseNormal, ansi.ModeSet},
		{"Mouse Format Kept", "\x1b[?1000h\x1b[?1006h", ansi.ModeMouseExtSgr, ansi.ModeSet},
		{"Focus Events Kept", "\x1b[?1004h", ansi.ModeFocusEvent, ansi.ModeSet},
		{"Bracketed Paste Kept", "\x1b[?2004h", ansi.ModeBracketedPaste, ansi.ModeSet},
		{"Alt Screen Kept", "\x1b[?1049h", ansi.ModeAltScreenSaveCursor, ansi.ModeSet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 4)
			e.WriteString(tt.input + "\x1b[!p")
			if got := e.modes[tt.mode]; got != tt.want {
				t.Errorf("mode %v is %v, want %v", tt.mode, got, tt.want)
			}
			if e.autoWrap != e.isModeSet(ansi.ModeAutoWrap) ||
				e.originMode != e.isModeSet(ansi.ModeOrigin) ||
				e.lineFeedNewLine != e.isModeSet(ansi.ModeLineFeedNewLine) {
				t.Errorf("cached modes out of step: %v %v %v", e.autoWrap, e.originMode, e.lineFeedNewLine)
			}
		})
	}
}

func TestSoftResetCursorVisibility(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	var got []bool
	e.SetCallbacks(Callbacks{CursorVisibility: func(visible bool) { got = append(got, visible) }})
	e.WriteString("\x1b[!p\x1b[?25l\x1b[!p\x1b[!p")
	if want := []bool{false, true}; !slices.Equal(got, want) {
		t.Errorf("visibility callbacks %v, want %v", got, want)
	}
	if e.CursorHidden() {
		t.Error("cursor hidden after DECSTR")
	}
}

func TestSoftResetStyle(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.WriteString("\x1b[1;31;44m\x1b7\x1b[!p")
	if pen := e.scr.cursorPen(); !pen.Equal(&uv.Style{}) {
		t.Errorf("pen %v after DECSTR, want default", pen)
	}
	e.WriteString("\x1b[1;31;44m\x1b8X")
	if c := e.CellAt(0, 0); c.Content != "X" || !c.Style.Equal(&uv.Style{}) {
		t.Errorf("cell %q with style %v after restoring the saved cursor, want default", c.Content, c.Style)
	}
}

func TestSoftResetCursorStyle(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.WriteString("\x1b[4 q\x1b[!p")
	if style, blink := e.CursorStyle(); style != CursorBlock || !blink {
		t.Errorf("cursor style %v blink %v, want blinking block", style, blink)
	}
}

// Like xterm, DECSTR resets the palette and modifyOtherKeys.
func TestSoftResetPaletteAndKeys(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.WriteString("\x1b]4;1;rgb:00/00/ff\a\x1b[>4;2m")
	if e.IndexedColor(1) == ansi.IndexedColor(1) || e.modifyOtherKeys != 2 {
		t.Fatal("palette or modifyOtherKeys not set")
	}
	e.WriteString("\x1b[!p")
	if got, want := e.IndexedColor(1), ansi.IndexedColor(1); got != want {
		t.Errorf("color 1 is %v, want %v", got, want)
	}
	if e.modifyOtherKeys != 0 {
		t.Errorf("modifyOtherKeys is %d, want 0", e.modifyOtherKeys)
	}
}

// DECSTR leaves the screen, the alternate screen, the colors and the title as
// they are.
func TestSoftResetKeepsState(t *testing.T) {
	e := newTestTerminal(t, 10, 4)
	e.SetForegroundColor(color.White)
	e.WriteString("\x1b]2;title\a\x1b[?1049hhello\x1b[!p")
	if !e.IsAltScreen() {
		t.Error("left the alternate screen")
	}
	if e.title != "title" {
		t.Errorf("title %q, want %q", e.title, "title")
	}
	if e.ForegroundColor() != color.White {
		t.Errorf("foreground color %v, want white", e.ForegroundColor())
	}
	if got := termText(e)[0]; got != "hello     " {
		t.Errorf("first line %q, want %q", got, "hello     ")
	}
}

func TestScreenAlignmentTestStyle(t *testing.T) {
	e := newTestTerminal(t, 4, 2)
	e.WriteString("\x1b[1;31;44m\x1b#8")
	want := uv.Style{}
	for y := range e.Height() {
		for x := range e.Width() {
			if c := e.CellAt(x, y); c.Content != "E" || !c.Style.Equal(&want) {
				t.Fatalf("cell %d,%d is %q with style %v, want default E", x, y, c.Content, c.Style)
			}
		}
	}
	e.WriteString("X")
	if c := e.CellAt(0, 0); c.Style.Equal(&want) {
		t.Error("the pen was reset by DECALN")
	}
}

// BenchmarkNewEmulator is what an emulator takes before anything is written.
func BenchmarkNewEmulator(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = NewEmulator(120, 40)
	}
}

// countLogger counts the messages logged to it.
type countLogger int

func (l *countLogger) Printf(string, ...any) { *l++ }

func TestStringTerminatorAlone(t *testing.T) {
	for _, in := range []string{"\x1b]2;title\x1b\\", "\x1b\\"} {
		var n countLogger
		e := NewEmulator(10, 2)
		e.SetLogger(&n)
		_, _ = e.WriteString(in)
		if n != 0 {
			t.Errorf("%q logged %d messages, want none", in, n)
		}
	}
}

func TestCursorPositionReportOriginMode(t *testing.T) {
	const margins = "\x1b[3;6r\x1b[?69h\x1b[4;8s"
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"absolute", margins + "\x1b[4;5H", "\x1b[4;5R\x1b[?4;5R"},
		{"origin", margins + "\x1b[?6h\x1b[2;3H", "\x1b[2;3R\x1b[?2;3R"},
		{"origin rows only", "\x1b[3;6r\x1b[?6h\x1b[2;3H", "\x1b[2;3R\x1b[?2;3R"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := newTestTerminal(t, 10, 8)
			go term.WriteString(tt.input + "\x1b[6n\x1b[?6n")
			if got := readInputs(t, term, len(tt.want)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Cursor positioning sequences are relative to the margins in origin mode and
// absolute otherwise. The margins are rows 3 to 6 and columns 4 to 8 of a 10x8
// screen.
func TestCursorPositionOriginMode(t *testing.T) {
	const (
		rows    = "\x1b[3;6r"
		columns = "\x1b[?69h\x1b[4;8s"
		origin  = "\x1b[?6h"
		both    = rows + columns + origin
		rowsDOM = rows + origin
		absolut = rows + columns
		outside = origin + "\x1b[1;1H\x1b7" + both + "\x1b8" // cursor above and left of the margins
	)
	tests := []struct {
		name  string
		input string
		pos   uv.Position
	}{
		{"CUP origin", both + "\x1b[2;3H", uv.Pos(5, 3)},
		{"CUP origin default", both + "\x1b[2;3H\x1b[H", uv.Pos(3, 2)},
		{"CUP origin zero", both + "\x1b[2;3H\x1b[0;0H", uv.Pos(3, 2)},
		{"CUP origin oversized", both + "\x1b[99;99H", uv.Pos(7, 5)},
		{"CUP origin rows only", rowsDOM + "\x1b[2;3H", uv.Pos(2, 3)},
		{"CUP origin rows only oversized", rowsDOM + "\x1b[99;99H", uv.Pos(9, 5)},
		{"CUP absolute", absolut + "\x1b[2;3H", uv.Pos(2, 1)},
		{"CUP absolute oversized", absolut + "\x1b[99;99H", uv.Pos(9, 7)},
		{"HVP origin", both + "\x1b[2;3f", uv.Pos(5, 3)},
		{"HVP origin default", both + "\x1b[2;3H\x1b[f", uv.Pos(3, 2)},
		{"HVP origin zero", both + "\x1b[2;3H\x1b[0;0f", uv.Pos(3, 2)},
		{"HVP origin oversized", both + "\x1b[99;99f", uv.Pos(7, 5)},
		{"HVP origin rows only", rowsDOM + "\x1b[2;3f", uv.Pos(2, 3)},
		{"HVP absolute", absolut + "\x1b[2;3f", uv.Pos(2, 1)},
		{"HVP absolute oversized", absolut + "\x1b[99;99f", uv.Pos(9, 7)},

		{"CHA origin", both + "\x1b[3;3H\x1b[3G", uv.Pos(5, 4)},
		{"CHA origin first", both + "\x1b[3;3H\x1b[1G", uv.Pos(3, 4)},
		{"CHA origin default", both + "\x1b[3;3H\x1b[G", uv.Pos(3, 4)},
		{"CHA origin zero", both + "\x1b[3;3H\x1b[0G", uv.Pos(3, 4)},
		{"CHA origin oversized", both + "\x1b[3;3H\x1b[99G", uv.Pos(7, 4)},
		{"CHA origin rows only", rowsDOM + "\x1b[3;3H\x1b[99G", uv.Pos(9, 4)},
		{"CHA absolute", absolut + "\x1b[4;5H\x1b[2G", uv.Pos(1, 3)},
		{"CHA absolute zero", absolut + "\x1b[4;5H\x1b[0G", uv.Pos(0, 3)},
		{"CHA absolute oversized", absolut + "\x1b[4;5H\x1b[99G", uv.Pos(9, 3)},

		{"HPA origin", both + "\x1b[3;3H\x1b[3`", uv.Pos(5, 4)},
		{"HPA origin first", both + "\x1b[3;3H\x1b[1`", uv.Pos(3, 4)},
		{"HPA origin default", both + "\x1b[3;3H\x1b[`", uv.Pos(3, 4)},
		{"HPA origin zero", both + "\x1b[3;3H\x1b[0`", uv.Pos(3, 4)},
		{"HPA origin oversized", both + "\x1b[3;3H\x1b[99`", uv.Pos(7, 4)},
		{"HPA origin rows only", rowsDOM + "\x1b[3;3H\x1b[99`", uv.Pos(9, 4)},
		{"HPA absolute", absolut + "\x1b[4;5H\x1b[2`", uv.Pos(1, 3)},
		{"HPA absolute oversized", absolut + "\x1b[4;5H\x1b[99`", uv.Pos(9, 3)},

		{"VPA origin", both + "\x1b[3;3H\x1b[3d", uv.Pos(5, 4)},
		{"VPA origin first", both + "\x1b[3;3H\x1b[1d", uv.Pos(5, 2)},
		{"VPA origin default", both + "\x1b[3;3H\x1b[d", uv.Pos(5, 2)},
		{"VPA origin zero", both + "\x1b[3;3H\x1b[0d", uv.Pos(5, 2)},
		{"VPA origin oversized", both + "\x1b[3;3H\x1b[99d", uv.Pos(5, 5)},
		{"VPA absolute", absolut + "\x1b[4;5H\x1b[2d", uv.Pos(4, 1)},
		{"VPA absolute oversized", absolut + "\x1b[4;5H\x1b[99d", uv.Pos(4, 7)},

		{"HPR origin", both + "\x1b[3;2H\x1b[2a", uv.Pos(6, 4)},
		{"HPR origin default", both + "\x1b[3;2H\x1b[a", uv.Pos(5, 4)},
		{"HPR origin zero", both + "\x1b[3;2H\x1b[0a", uv.Pos(5, 4)},
		{"HPR origin oversized", both + "\x1b[3;2H\x1b[99a", uv.Pos(7, 4)},
		{"HPR origin rows only", rowsDOM + "\x1b[3;2H\x1b[2a", uv.Pos(3, 4)},
		{"HPR absolute", absolut + "\x1b[4;5H\x1b[2a", uv.Pos(6, 3)},
		{"HPR absolute oversized", absolut + "\x1b[4;5H\x1b[99a", uv.Pos(9, 3)},

		{"VPR origin", both + "\x1b[2;3H\x1b[1e", uv.Pos(5, 4)},
		{"VPR origin default", both + "\x1b[2;3H\x1b[e", uv.Pos(5, 4)},
		{"VPR origin zero", both + "\x1b[2;3H\x1b[0e", uv.Pos(5, 4)},
		{"VPR origin oversized", both + "\x1b[2;3H\x1b[99e", uv.Pos(5, 5)},
		{"VPR absolute", absolut + "\x1b[4;5H\x1b[2e", uv.Pos(4, 5)},
		{"VPR absolute oversized", absolut + "\x1b[4;5H\x1b[99e", uv.Pos(4, 7)},

		{"CHA origin outside", outside + "\x1b[1G", uv.Pos(3, 0)},
		{"HPA origin outside", outside + "\x1b[2`", uv.Pos(4, 0)},
		{"VPA origin outside", outside + "\x1b[2d", uv.Pos(0, 3)},
		{"HPR origin outside", outside + "\x1b[1a", uv.Pos(1, 0)},
		{"HPR origin outside oversized", outside + "\x1b[99a", uv.Pos(7, 0)},
		{"VPR origin outside", outside + "\x1b[1e", uv.Pos(0, 1)},
		{"VPR origin outside oversized", outside + "\x1b[99e", uv.Pos(0, 5)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := newTestTerminal(t, 10, 8)
			term.WriteString(tt.input)
			if pos := term.CursorPosition(); pos != tt.pos {
				t.Errorf("cursor position doesn't match: want %v, got %v", tt.pos, pos)
			}
		})
	}
}

// TestXTVERSION verifies CSI > q and CSI > 0 q report the terminal name and
// that other parameters are ignored.
func TestXTVERSION(t *testing.T) {
	e := newTestTerminal(t, 20, 5)

	go func() { _, _ = e.WriteString("\x1b[>1q\x1b[>q\x1b[>0q") }()

	const want = "\x1bP>|cvt\x1b\\"
	if got := readInputs(t, e, 2*len(want)); got != want+want {
		t.Fatalf("expected %q, got %q", want+want, got)
	}
}
