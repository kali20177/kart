//go:build vivahead

package proto_test

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/proto"
	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/theme"
)

// openProtoOffscreen opens the real prototype page at render scale 1 so pixel
// coordinates map directly to logical pixels. The shell sleeps instead of
// printing, so deterministic ANSI output can be fed into the kernel.
func openProtoOffscreen(t *testing.T) (*proto.Model, *headless.Session) {
	t.Helper()
	requireUnix(t)
	opts := proto.Options{
		Shell: "/bin/sh",
		Args:  []string{"-c", "sleep 60"},
		Env: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"TERM=xterm-256color",
			"LANG=en_US.UTF-8",
		},
	}
	model, err := proto.New(opts)
	if err != nil {
		t.Fatalf("proto.New: %v", err)
	}
	t.Cleanup(func() { _ = model.Close() })
	session, err := headless.Open(proto.NewConfig(model), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatalf("headless.Open: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	return model, session
}

func artifactPath(t *testing.T, name string) string {
	t.Helper()
	dir := os.Getenv("KART_ARTIFACT_DIR")
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

func rgbAt(img *image.RGBA, x, y int) (int, int, int) {
	r, g, b, _ := img.At(x, y).RGBA()
	return int(r >> 8), int(g >> 8), int(b >> 8)
}

func near(r, g, b, wantR, wantG, wantB, tolerance int) bool {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(r-wantR) <= tolerance && abs(g-wantG) <= tolerance && abs(b-wantB) <= tolerance
}

func countNear(img *image.RGBA, bounds image.Rectangle, wantR, wantG, wantB, tolerance int) int {
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b := rgbAt(img, x, y)
			if near(r, g, b, wantR, wantG, wantB, tolerance) {
				count++
			}
		}
	}
	return count
}

func cellRect(rect gfx.Rect, cw, ch float32, col, row, span int) image.Rectangle {
	if span < 1 {
		span = 1
	}
	x0 := int(rect.X + float32(col)*cw)
	y0 := int(rect.Y + float32(row)*ch)
	x1 := int(rect.X + float32(col+span)*cw)
	y1 := int(rect.Y + float32(row+1)*ch)
	return image.Rect(x0, y0, x1, y1)
}

func TestCanvasPixelsCoverColoredOutputWideChineseCursorAndSelection(t *testing.T) {
	model, session := openProtoOffscreen(t)
	shell := model.Session().Kernel()
	// Clear and paint deterministic content:
	// row 0: bold indexed red, 256-color green, truecolor orange
	// row 1: italic/underline and reverse text
	// row 2: two space cells with a truecolor background
	// row 3: full-width Chinese, emoji
	// row 4: cursor target (blank)
	out := "\x1b[2J\x1b[H" +
		"\x1b[1;31mRED\x1b[0m" +
		"\x1b[1;8H\x1b[38;5;46mGREEN\x1b[0m" +
		"\x1b[1;16H\x1b[38;2;250;100;20mTRUE\x1b[0m" +
		"\x1b[2;1H\x1b[3;4mITALIC-UNDER\x1b[0m \x1b[7mREVERSE\x1b[0m" +
		"\x1b[3;1H\x1b[48;2;10;120;200m  \x1b[0m" +
		"\x1b[4;1H中文全角测试 😀" +
		"\x1b[5;11H"
	if _, err := shell.Feed([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if !session.HasText("中文全角测试 😀") {
		t.Fatalf("wide Chinese row not painted as a text: %q", session.Texts())
	}
	if !session.HasText("主屏") {
		t.Fatalf("status line missing 主屏: %q", session.Texts())
	}
	rect := model.View().Bounds()
	cw, ch := model.View().CellSize()
	if rect.Width <= 0 || cw <= 0 || ch <= 0 {
		t.Fatalf("invalid geometry rect=%+v cell=%.2fx%.2f", rect, cw, ch)
	}
	img, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got.X != proto.WindowWidth || got.Y != proto.WindowHeight {
		t.Fatalf("image size = %v, want %dx%d", got, proto.WindowWidth, proto.WindowHeight)
	}
	if err := session.Screenshot(artifactPath(t, "terminal-color.png")); err != nil {
		t.Fatal(err)
	}

	// Indexed red #ff7b72, 256-color green (index 46 = 0,255,0) and truecolor
	// orange (250,100,20) appear in their cells.
	if n := countNear(img, cellRect(rect, cw, ch, 0, 0, 3), 255, 123, 114, 14); n == 0 {
		t.Error("indexed red bold text has no red pixels in row 0 cols 0-2")
	}
	if n := countNear(img, cellRect(rect, cw, ch, 8, 0, 5), 0, 255, 0, 14); n == 0 {
		t.Error("256-color green text has no green pixels in row 0 cols 8-12")
	}
	if n := countNear(img, cellRect(rect, cw, ch, 16, 0, 4), 250, 100, 20, 14); n == 0 {
		t.Error("truecolor orange text has no orange pixels in row 0 cols 16-19")
	}
	// The two background spaces fill their cells with (10,120,200).
	bgCell := cellRect(rect, cw, ch, 0, 2, 2)
	bgR, bgG, bgB := rgbAt(img, bgCell.Min.X+bgCell.Dx()/4, bgCell.Min.Y+bgCell.Dy()/2)
	if !near(bgR, bgG, bgB, 10, 120, 200, 3) {
		t.Errorf("truecolor background cell = (%d,%d,%d), want (10,120,200)", bgR, bgG, bgB)
	}

	// The Chinese/emoji row has visible glyph pixels different from the blank
	// terminal background (22,27,34 from Glass Industrial dark's terminal bg).
	termDef, _ := theme.ByID("glass-industrial-dark")
	blankR, blankG, blankB := 22, 27, 34
	ink := 0
	for y := int(rect.Y + 3*ch); y < int(rect.Y+4*ch); y++ {
		for x := int(rect.X); x < int(rect.X+20*cw); x++ {
			r, g, b := rgbAt(img, x, y)
			if !near(r, g, b, blankR, blankG, blankB, 8) {
				ink++
			}
		}
	}
	if ink < 200 {
		t.Errorf("wide Chinese/emoji row has only %d ink pixels; expected visible glyphs (theme %s)", ink, termDef.Name)
	}

	// The block cursor at row 5 col 11 (index 10) paints the cursor colour
	// #58a6ff on a blank cell.
	cursorCell := cellRect(rect, cw, ch, 10, 4, 1)
	cx, cy := cursorCell.Min.X+cursorCell.Dx()/2, cursorCell.Min.Y+cursorCell.Dy()/2
	cr, cg, cb := rgbAt(img, cx, cy)
	if !near(cr, cg, cb, 88, 166, 255, 6) {
		t.Errorf("block cursor pixel = (%d,%d,%d), want cursor color (88,166,255)", cr, cg, cb)
	}

	// Hiding the cursor removes it; showing an underline cursor paints only the
	// bottom strip.
	if _, err := shell.Feed([]byte("\x1b[?25l")); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	imgHidden, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	hr, hg, hb := rgbAt(imgHidden, cx, cy)
	if !near(hr, hg, hb, blankR, blankG, blankB, 8) {
		t.Errorf("hidden cursor cell = (%d,%d,%d), want terminal background (%d,%d,%d)", hr, hg, hb, blankR, blankG, blankB)
	}
	if _, err := shell.Feed([]byte("\x1b[?25h\x1b[4 q\x1b[5;11H")); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	imgUnderline, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Screenshot(artifactPath(t, "terminal-underline-cursor.png")); err != nil {
		t.Fatal(err)
	}
	ur, ug, ub := rgbAt(imgUnderline, cx, cy)
	if !near(ur, ug, ub, blankR, blankG, blankB, 8) {
		t.Errorf("underline cursor cell centre = (%d,%d,%d), want background (cursor should only underline)", ur, ug, ub)
	}
	bottomY := int(rect.Y+5*ch) - 2
	br, bg, bb := rgbAt(imgUnderline, cx, bottomY)
	if !near(br, bg, bb, 88, 166, 255, 12) {
		t.Errorf("underline cursor bottom pixel = (%d,%d,%d), want cursor color", br, bg, bb)
	}

	// Selection highlights the selected cells behind the glyphs.
	if _, err := shell.Feed([]byte("\x1b[?25l\x1b[4 q")); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	before, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	model.Session().SetSelection(terminal.Point{X: 0, Y: 0}, terminal.Point{X: 2, Y: 0})
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	after, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Screenshot(artifactPath(t, "terminal-selection.png")); err != nil {
		t.Fatal(err)
	}
	if !session.HasText("选中 3 字符") {
		t.Fatalf("selection status not painted: %q", session.Texts())
	}
	sample := cellRect(rect, cw, ch, 0, 0, 1)
	sx, sy := sample.Min.X+1, sample.Min.Y+1
	r1, g1, b1 := rgbAt(before, sx, sy)
	r2, g2, b2 := rgbAt(after, sx, sy)
	if r1 == r2 && g1 == g2 && b1 == b2 {
		t.Errorf("selection did not change cell background pixel: before (%d,%d,%d) after (%d,%d,%d)", r1, g1, b1, r2, g2, b2)
	}
	// The tint is blue-ish (selection rgba(88,166,255,0.30) over the dark bg).
	if !(b2 > r2 && b2 > b1) {
		t.Errorf("selection tint after selection = (%d,%d,%d); expected more blue than before (%d,%d,%d)", r2, g2, b2, r1, g1, b1)
	}

	// Alternate screen switches the status line and paints its own content;
	// leaving restores the main screen text.
	if _, err := shell.Feed([]byte("\x1b[?25h\x1b[?1049h\x1b[2J\x1b[HALT-SCREEN-内容")); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if !session.HasText("alt-screen") || !session.HasText("ALT-SCREEN-内容") {
		t.Fatalf("alt-screen status/content not painted: %q", session.Texts())
	}
	if err := session.Screenshot(artifactPath(t, "terminal-alt-screen.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := shell.Feed([]byte("\x1b[?1049l")); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if !session.HasText("主屏") || !session.HasText("中文全角测试 😀") {
		t.Fatalf("main screen not restored in painted texts: %q", session.Texts())
	}
}
