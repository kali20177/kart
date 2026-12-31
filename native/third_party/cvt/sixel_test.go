package cvt

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"
)

// sixelDCS returns a sixel image sequence with the parameters, such as "0;1"
// for a transparent background, and the data.
func sixelDCS(params, data string) string {
	return "\x1bP" + params + "q" + data + "\x1b\\"
}

// sixelBlank returns an image of w by h pixels that has nothing drawn, on a
// transparent background.
func sixelBlank(w, h int) string {
	return sixelDCS("0;1", fmt.Sprintf("\"1;1;%d;%d?", w, h))
}

// decodeSixelData decodes data into an image with cells of one pixel.
func decodeSixelData(data string, transparent bool) (*image.RGBA, int) {
	d := sixelDecoder{maxW: sixelMaxPixels, maxH: sixelMaxPixels, registers: sixelMaxRegisters, transparent: transparent}
	return d.decode([]byte(data), 1, 1)
}

func TestSixelDecode(t *testing.T) {
	type px struct {
		x, y int
		c    color.RGBA
	}
	red := color.RGBA{255, 0, 0, 255}
	green := color.RGBA{0, 255, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	none := color.RGBA{}
	tests := []struct {
		name        string
		data        string
		transparent bool
		size        image.Point // zero if there is no image
		pixels      []px
	}{
		{"nothing", "", true, image.Point{}, nil},
		{"colors only", "#1;2;100;0;0", true, image.Point{}, nil},
		{"blank sixel", "?", true, image.Point{}, nil},
		{"rgb", "#1;2;100;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, red}, {0, 5, red}}},
		{"rgb in percent", "#1;2;50;0;100#1~", true, image.Pt(1, 6), []px{{0, 3, color.RGBA{128, 0, 255, 255}}}},
		{"bits are rows", "#1;2;100;0;0#1A", true, image.Pt(1, 2), []px{{0, 0, none}, {0, 1, red}}},
		{"first bit is the top row", "#1;2;100;0;0#1@", true, image.Pt(1, 1), []px{{0, 0, red}}},
		{"repeat", "#1;2;0;100;0!5~", true, image.Pt(5, 6), []px{{0, 0, green}, {4, 5, green}}},
		{"repeat without a count", "#1;2;0;100;0!~", true, image.Pt(1, 6), nil},
		{"repeat of the blank sixel", "#1;2;0;100;0!5?~", true, image.Pt(6, 6), []px{{4, 0, none}, {5, 0, green}}},
		{"repeat dropped before a control", "#1;2;0;100;0!5$~", true, image.Pt(1, 6), []px{{0, 0, green}}},
		{"carriage return overdraws", "#1;2;100;0;0~~$#2;2;0;0;100?~", true, image.Pt(2, 6), []px{{0, 0, red}, {1, 0, blue}}},
		{"next band", "#1;2;100;0;0~-~", true, image.Pt(1, 12), []px{{0, 5, red}, {0, 6, red}, {0, 11, red}}},
		{"next band returns to the left", "#1;2;100;0;0~~-~", true, image.Pt(2, 12), []px{{0, 6, red}, {1, 6, none}}},
		{"white space is ignored", "#1;2;\n100 ;0;\t0 #\r1 ~", true, image.Pt(1, 6), []px{{0, 0, red}}},
		{"unknown bytes are ignored", "#1;2;100;0;0\x01#1\x7f%~", true, image.Pt(1, 6), []px{{0, 0, red}}},
		{"default colors", "~$#1~$#2~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{204, 33, 33, 255}}}},
		{"default current color", "~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 204, 51, 255}}}},
		{"default color 1", "#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"default color 15", "#15~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{204, 204, 204, 255}}}},
		{"default color 16", "#16~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{0, 0, 0, 255}}}},
		{"hls blue", "#1;1;0;50;100#1~", true, image.Pt(1, 6), []px{{0, 0, blue}}},
		{"hls red", "#1;1;120;50;100#1~", true, image.Pt(1, 6), []px{{0, 0, red}}},
		{"hls green", "#1;1;240;50;100#1~", true, image.Pt(1, 6), []px{{0, 0, green}}},
		{"hls magenta", "#1;1;60;50;100#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{255, 0, 255, 255}}}},
		{"hls without saturation", "#1;1;0;50;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{128, 128, 128, 255}}}},
		{"hls white", "#1;1;0;100;100#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{255, 255, 255, 255}}}},
		{"hls out of range", "#1;1;361;50;100#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"rgb out of range", "#1;2;101;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"unknown color space", "#1;3;100;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"short color", "#1;2;100;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"empty color component", "#1;2;;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"long color", "#1;2;100;0;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 51, 204, 255}}}},
		{"register without a number", "#;2;100;0;0~", true, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 204, 51, 255}}}},
		{"registers wrap", "#1025;2;100;0;0#1~", true, image.Pt(1, 6), []px{{0, 0, red}}},
		{"huge register wraps", "#99999999999999999999;2;100;0;0~", true, image.Pt(1, 6), nil},
		{"raster extends the image", "\"1;1;4;3#1;2;100;0;0#1~", true, image.Pt(4, 6), []px{{0, 0, red}, {3, 0, none}}},
		{"raster alone", "\"1;1;4;3?", true, image.Pt(4, 3), []px{{0, 0, none}}},
		{"raster is not smaller than the data", "\"1;1;1;1#1;2;100;0;0#1!3~", true, image.Pt(3, 6), nil},
		{"raster with a missing size", "\"1;1~", true, image.Pt(1, 6), nil},
		{"raster is too big", "\"1;1;4097;10~", true, image.Pt(1, 6), nil},
		{"raster at the limit", "\"1;1;4096;1?", true, image.Pt(4096, 1), nil},
		{"aspect ratio is ignored", "\"3;1;1;1~", true, image.Pt(1, 6), nil},
		{"opaque fills the raster", "\"1;1;4;3?", false, image.Pt(4, 3), []px{{0, 0, color.RGBA{0, 0, 0, 255}}, {3, 2, color.RGBA{0, 0, 0, 255}}}},
		{"opaque fills with register 0", "#0;2;100;0;0\"1;1;2;2?", false, image.Pt(2, 2), []px{{1, 1, red}}},
		{"opaque leaves the rest", "\"1;1;4;3#1;2;100;0;0#1~", false, image.Pt(4, 6), []px{{3, 2, color.RGBA{0, 0, 0, 255}}, {3, 4, none}, {0, 4, red}}},
		{"opaque without a raster", "~", false, image.Pt(1, 6), []px{{0, 0, color.RGBA{51, 204, 51, 255}}}},
		{"clipped repeat", "#1;2;100;0;0!99999999~", true, image.Pt(4096, 6), []px{{4095, 5, red}}},
		{"clipped rows", "#1;2;100;0;0" + strings.Repeat("-", 682) + "~~", true, image.Pt(2, 4096), []px{{1, 4095, red}, {1, 4091, none}}},
		{"rows past the limit", "#1;2;100;0;0" + strings.Repeat("-", 683) + "~", true, image.Point{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, _ := decodeSixelData(tt.data, tt.transparent)
			if tt.size == (image.Point{}) {
				if img != nil {
					t.Fatalf("got an image of %v", img.Rect)
				}
				return
			}
			if img == nil {
				t.Fatal("got no image")
			}
			if img.Rect.Size() != tt.size {
				t.Fatalf("got a size of %v, want %v", img.Rect.Size(), tt.size)
			}
			for _, p := range tt.pixels {
				if got := img.RGBAAt(p.x, p.y); got != p.c {
					t.Errorf("pixel %d,%d is %v, want %v", p.x, p.y, got, p.c)
				}
			}
		})
	}
}

func TestSixelDecodeRegisters(t *testing.T) {
	// With two registers, the register 2 is the register 0.
	d := sixelDecoder{maxW: 10, maxH: 10, registers: 2}
	img, _ := d.decode([]byte("#2;2;100;0;0#0~$#1;2;0;100;0#1?~"), 1, 1)
	if got := img.RGBAAt(0, 0); got != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("got %v", got)
	}
	if got := img.RGBAAt(1, 0); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("got %v", got)
	}
}

func TestSixelDecodePadding(t *testing.T) {
	d := sixelDecoder{maxW: 100, maxH: 100, registers: sixelMaxRegisters, transparent: true}
	img, _ := d.decode([]byte("#1;2;100;0;0#1!3~"), 4, 8)
	if img.Rect != image.Rect(0, 0, 4, 8) {
		t.Fatalf("got %v", img.Rect)
	}
	for y := range 8 {
		for x := range 4 {
			want := color.RGBA{}
			if x < 3 && y < 6 {
				want = color.RGBA{255, 0, 0, 255}
			}
			if got := img.RGBAAt(x, y); got != want {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestSixelDecodeBandBottom(t *testing.T) {
	tests := []struct {
		data string
		want int
	}{
		{"~", 0},
		{"~-", 6},
		{"~-~", 6},
		{"~-~-", 12},
		{"~-~-~", 12},
		{"\"1;1;1;20~-", 6},
		{"\"1;1;1;4~-", 6},
		{"-", 0},
	}
	for _, tt := range tests {
		t.Run(tt.data, func(t *testing.T) {
			if _, got := decodeSixelData(tt.data, true); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSixelDecodeHostile(t *testing.T) {
	const sample = "\"1;1;30;20#0;2;0;0;0#1;1;120;50;100#2;2;100;0;0#1!10~$#2!5?!5~-#1!30~-"
	tests := []struct {
		name string
		data string
	}{
		{"huge register", "#99999999999999999999;2;100;0;0~#4294967296;2;1;1;1~#-1~"},
		{"huge color", "#1;2;99999999999999999999;0;0~#1;1;99999999999;1;1~"},
		{"huge repeat", "!999999999~!99999999999999999999999~"},
		{"huge raster", "\"1;1;99999;99999~\"1;1;99999999999999999999;1~"},
		{"max raster", "\"1;1;4096;4096?"},
		{"many new lines", strings.Repeat("-", 4<<20) + "~"},
		{"many new lines and pixels", strings.Repeat("~-", 1<<20)},
		{"many repeats", strings.Repeat("!4096~", 1<<19)},
		{"many repeats and returns", strings.Repeat("!4096~$", 1<<19)},
		{"many colors", strings.Repeat("#1;2;1;2;3~", 1<<18)},
		{"many pixels", strings.Repeat("~", 4<<20)},
		{"many pixels in one place", strings.Repeat("~$", 2<<20)},
		{"many numbers", "#" + strings.Repeat("1;", 1<<20) + "~" + "\"" + strings.Repeat("1;", 1<<20) + "~"},
		{"many digits", "!" + strings.Repeat("9", 1<<20) + "~"},
		{"many repeat operators", strings.Repeat("!", 1<<20) + "~"},
		{"binary", strings.Repeat("\x00\xff\x1b\x9b\x90", 1<<10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			for _, transparent := range []bool{true, false} {
				if img, _ := decodeSixelData(tt.data, transparent); img != nil && len(img.Pix) > 64<<20 {
					t.Fatalf("got an image of %d bytes", len(img.Pix))
				}
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Fatalf("took %v", d)
			}
		})
	}
	t.Run("truncated", func(t *testing.T) {
		for i := range len(sample) + 1 {
			decodeSixelData(sample[:i], true)
			decodeSixelData(sample[:i], false)
		}
	})
}

func TestSixelDecodeWorkLimit(t *testing.T) {
	// A string of 4 MiB can draw the whole image again about 650000 times.
	// Drawing stops after some work, but keeps what was drawn.
	data := "#1;2;100;0;0#1" + strings.Repeat("!4096~$", 1<<19)
	img, _ := decodeSixelData(data, true)
	if img == nil || img.Rect.Size() != image.Pt(4096, 6) || img.RGBAAt(4095, 5) != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("got %v", img)
	}
}

func TestSixelPlacement(t *testing.T) {
	// The screen is 10 by 6 cells of 10 by 20 pixels.
	tests := []struct {
		name       string
		input      string
		want       ImagePlacement
		wantCursor image.Point
	}{
		{
			"rounds up to cells", "\x1b[2;3H" + sixelBlank(25, 45),
			ImagePlacement{Source: image.Rect(0, 0, 30, 60), Bounds: image.Rect(2, 1, 5, 4)},
			image.Pt(2, 3),
		},
		{
			"one cell", "\x1b[2;3H" + sixelBlank(10, 20),
			ImagePlacement{Source: image.Rect(0, 0, 10, 20), Bounds: image.Rect(2, 1, 3, 2)},
			image.Pt(2, 1),
		},
		{
			"a pixel more than a cell", "" + sixelBlank(11, 21),
			ImagePlacement{Source: image.Rect(0, 0, 20, 40), Bounds: image.Rect(0, 0, 2, 2)},
			image.Pt(0, 1),
		},
		{
			"drawn pixels", "\x1b[2;3H" + sixelDCS("", "#1;2;100;0;0#1!3~"),
			ImagePlacement{Source: image.Rect(0, 0, 10, 20), Bounds: image.Rect(2, 1, 3, 2)},
			image.Pt(2, 1),
		},
		{
			"scrolls to get the last row to the bottom", "\x1b[5;3H" + sixelBlank(25, 45),
			ImagePlacement{Source: image.Rect(0, 0, 30, 60), Bounds: image.Rect(2, 3, 5, 6)},
			image.Pt(2, 5),
		},
		{
			"scrolls a row", "\x1b[6;3H" + sixelBlank(25, 25),
			ImagePlacement{Source: image.Rect(0, 0, 30, 40), Bounds: image.Rect(2, 4, 5, 6)},
			image.Pt(2, 5),
		},
		{
			"ends at the bottom", "\x1b[4;3H" + sixelBlank(25, 45),
			ImagePlacement{Source: image.Rect(0, 0, 30, 60), Bounds: image.Rect(2, 3, 5, 6)},
			image.Pt(2, 5),
		},
		{
			"taller than the screen", "\x1b[3;3H" + sixelBlank(10, 200),
			ImagePlacement{Source: image.Rect(0, 0, 10, 200), Bounds: image.Rect(2, -4, 3, 6)},
			image.Pt(2, 5),
		},
		{
			"cut at the right of the screen", "\x1b[2;9H" + sixelDCS("0;1", "#1!100~"),
			ImagePlacement{Source: image.Rect(0, 0, 20, 20), Bounds: image.Rect(8, 1, 10, 2)},
			image.Pt(8, 1),
		},
		{
			"raster cut at the right of the screen", "\x1b[2;9H" + sixelDCS("0;1", "\"1;1;100;40#1~"),
			ImagePlacement{Source: image.Rect(0, 0, 20, 40), Bounds: image.Rect(8, 1, 10, 3)},
			image.Pt(8, 2),
		},
		{
			"scrolls with the region", "\x1b[1;5r\x1b[5;1H" + sixelBlank(10, 60),
			ImagePlacement{Source: image.Rect(0, 0, 10, 60), Bounds: image.Rect(0, 2, 1, 5)},
			image.Pt(0, 4),
		},
		{
			"taller than the region", "\x1b[2;4r\x1b[4;1H" + sixelBlank(10, 100),
			ImagePlacement{Source: image.Rect(0, 0, 10, 100), Bounds: image.Rect(0, -1, 1, 4)},
			image.Pt(0, 3),
		},
		{
			"newline after the last band", "\x1b[2;3H" + sixelDCS("0;1", "\"1;1;10;20#1;2;100;0;0#1~-"),
			ImagePlacement{Source: image.Rect(0, 0, 10, 20), Bounds: image.Rect(2, 1, 3, 2)},
			image.Pt(2, 1),
		},
		{
			"newline of a band at the bottom scrolls", "\x1b[6;3H" + sixelDCS("0;1", "#1;2;100;0;0#1~-"),
			ImagePlacement{Source: image.Rect(0, 0, 10, 20), Bounds: image.Rect(2, 4, 3, 5)},
			image.Pt(2, 4),
		},
		{
			"display mode", "\x1b[?80h\x1b[3;4H" + sixelBlank(25, 45),
			ImagePlacement{Source: image.Rect(0, 0, 30, 60), Bounds: image.Rect(0, 0, 3, 3)},
			image.Pt(3, 2),
		},
		{
			"display mode clips to the screen", "\x1b[?80h\x1b[3;4H" + sixelDCS("0;1", "#1"+strings.Repeat("!300~-", 50)),
			ImagePlacement{Source: image.Rect(0, 0, 100, 120), Bounds: image.Rect(0, 0, 10, 6)},
			image.Pt(3, 2),
		},
		{
			"display mode does not scroll", "\x1b[?80h\x1b[6;4H" + sixelBlank(25, 45),
			ImagePlacement{Source: image.Rect(0, 0, 30, 60), Bounds: image.Rect(0, 0, 3, 3)},
			image.Pt(3, 5),
		},
		{
			"display mode reset", "\x1b[?80h\x1b[?80l\x1b[2;3H" + sixelBlank(10, 20),
			ImagePlacement{Source: image.Rect(0, 0, 10, 20), Bounds: image.Rect(2, 1, 3, 2)},
			image.Pt(2, 1),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			e.WriteString(tt.input)
			images := e.Images()
			if len(images) != 1 {
				t.Fatalf("got %d images", len(images))
			}
			got := images[0]
			if got.Source != tt.want.Source || got.Bounds != tt.want.Bounds || got.Z != 0 || got.Offset != (image.Point{}) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if x, y := e.CursorPosition().X, e.CursorPosition().Y; image.Pt(x, y) != tt.wantCursor {
				t.Errorf("cursor at %d,%d, want %v", x, y, tt.wantCursor)
			}
		})
	}
}

func TestSixelNoImage(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"no data", sixelDCS("", "")},
		{"raster only", sixelDCS("", "\"1;1;10;20")},
		{"colors only", sixelDCS("", "#1;2;100;0;0")},
		{"blank sixel", sixelDCS("", "?")},
		{"new lines only", sixelDCS("", "---")},
		{"display mode", "\x1b[?80h" + sixelDCS("", "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			e.WriteString("\x1b[3;4H" + tt.input)
			if got := e.Images(); len(got) != 0 {
				t.Errorf("got %v", got)
			}
			if got := e.CursorPosition(); got.X != 3 || got.Y != 2 {
				t.Errorf("cursor at %v", got)
			}
			if len(e.scr.gfx.images) != 0 {
				t.Error("left an image")
			}
		})
	}
}

func TestSixelCursorOutsideMargins(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		bounds     image.Rectangle
		wantCursor image.Point
	}{
		{
			"fits the region", "\x1b[2;4r\x1b[2;1H" + sixelBlank(10, 60),
			image.Rect(0, 1, 1, 4), image.Pt(0, 3),
		},
		{
			"scrolls the region by what is missing", "\x1b[2;4r\x1b[4;1H" + sixelBlank(10, 20),
			image.Rect(0, 3, 1, 4), image.Pt(0, 3),
		},
		{
			"right of the margin", "\x1b[?69h\x1b[3;5s\x1b[2;6H" + sixelBlank(10, 20),
			image.Rect(5, 1, 6, 2), image.Pt(2, 2),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			e.WriteString(tt.input)
			images := e.Images()
			if len(images) != 1 || images[0].Bounds != tt.bounds {
				t.Fatalf("got %+v, want %v", images, tt.bounds)
			}
			if got := e.CursorPosition(); got != tt.wantCursor {
				t.Errorf("cursor at %v, want %v", got, tt.wantCursor)
			}
		})
	}
}

func TestSixelMovesOtherImages(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
	putAt(t, e, 5, 2, "i=1")
	e.WriteString("\x1b[5;1H" + sixelBlank(10, 60))
	if got := placed(e); !slices.Equal(got, []string{"(0,3)-(1,6)", "(5,1)-(6,2)"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSixelAlternateScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelBlank(10, 20))
	e.WriteString("\x1b[?1049h\x1b[3;1H" + sixelBlank(20, 20))
	if got := placed(e); !slices.Equal(got, []string{"(0,2)-(2,3)"}) {
		t.Fatalf("alternate screen: got %v", got)
	}
	e.WriteString("\x1b[?1049l")
	if got := placed(e); !slices.Equal(got, []string{"(0,0)-(1,1)"}) {
		t.Fatalf("main screen: got %v", got)
	}
	e.WriteString("\x1b[?1049h")
	if got := placed(e); len(got) != 0 {
		t.Fatalf("alternate screen again: got %v", got)
	}
}

func TestSixelClear(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"erase screen", "\x1b[2J"},
		{"reset", "\x1bc"},
		{"erase below from the corner", "\x1b[1;1H\x1b[J"},
		{"erase above up to the last cell", "\x1b[6;10H\x1b[1J"},
		{"alignment test", "\x1b#8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			e.WriteString("\x1b[2;3H" + sixelBlank(30, 60))
			e.WriteString(tt.input)
			if got := e.Images(); len(got) != 0 {
				t.Fatalf("got %v", got)
			}
			if g := &e.scr.gfx; len(g.images) != 0 || g.sixels != 0 || g.used != 0 {
				t.Fatalf("left %+v", g)
			}
		})
	}
}

func TestSixelReset(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString("\x1b[?80h\x1b[?1049h" + sixelBlank(10, 20) + "\x1b[?1049l")
	e.WriteString("\x1bc" + sixelBlank(10, 20))
	if got := placed(e); !slices.Equal(got, []string{"(0,0)-(1,1)"}) {
		t.Fatalf("got %v", got)
	}
	e.WriteString("\x1b[?1049h")
	if got := placed(e); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// sixelCut is a sixel of 3 by 3 cells at (2,1) in a screen of 10 by 6 cells,
// with the cursor at (4,5).
const sixelCut = "\x1b[2;3H\x1bP0;1q\"1;1;30;60?\x1b\\\x1b[6;5H"

// pieces returns the bounds and source of each image, sorted.
func pieces(e *Emulator) []string {
	var got []string
	for _, im := range e.Images() {
		got = append(got, fmt.Sprintf("%v %v", im.Bounds, im.Source))
	}
	slices.Sort(got)
	return got
}

func TestSixelCut(t *testing.T) {
	const (
		whole  = "(2,1)-(5,4) (0,0)-(30,60)"
		top    = "(2,1)-(5,2) (0,0)-(30,20)"
		bottom = "(2,3)-(5,4) (0,40)-(30,60)"
	)
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"outside", "\x1b[1;1Habc\x1b[6;1Hdef\x1b[3;7Hxyz", []string{whole}},
		{"on the middle", "\x1b[3;4Hx", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"on the top left corner", "\x1b[2;3Hx", []string{
			"(2,2)-(5,4) (0,20)-(30,60)", "(3,1)-(5,2) (10,0)-(30,20)",
		}},
		{"on the bottom right corner", "\x1b[4;5Hx", []string{
			"(2,1)-(5,3) (0,0)-(30,40)", "(2,3)-(4,4) (0,40)-(20,60)",
		}},
		{"on the left edge", "\x1b[3;3Hx", []string{top, bottom, "(3,2)-(5,3) (10,20)-(30,40)"}},
		{"on the right edge", "\x1b[3;5Hx", []string{top, bottom, "(2,2)-(4,3) (0,20)-(20,40)"}},
		{"on the top edge", "\x1b[2;4Hx", []string{
			"(2,2)-(5,4) (0,20)-(30,60)", "(2,1)-(3,2) (0,0)-(10,20)", "(4,1)-(5,2) (20,0)-(30,20)",
		}},
		{"on the bottom edge", "\x1b[4;4Hx", []string{
			"(2,1)-(5,3) (0,0)-(30,40)", "(2,3)-(3,4) (0,40)-(10,60)", "(4,3)-(5,4) (20,40)-(30,60)",
		}},
		{"a wide character", "\x1b[3;4H日", []string{top, bottom, "(2,2)-(3,3) (0,20)-(10,40)"}},
		{"a wide character past the image", "\x1b[3;5H日", []string{top, bottom, "(2,2)-(4,3) (0,20)-(20,40)"}},
		{"a run of ASCII", "\x1b[3;3Habc", []string{top, bottom}},
		{"a longer run", "\x1b[3;1Habcdefghij", []string{top, bottom}},
		{"two lines", "\x1b[2;3Habc\r\n  def", []string{bottom}},
		{"every cell", "\x1b[2;3Habc\r\n  def\x1b[4;3Hghi", nil},
		{"a combining mark", "\x1b[3;4He\u0301", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"a space", "\x1b[3;4H ", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"a repeated character", "\x1b[3;3Hx\x1b[2b", []string{top, bottom}},
		{"insert mode", "\x1b[4h\x1b[3;4Hx", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"a character set", "\x1b(0\x1b[3;4Hq", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"a line wrapping", "\x1b[3;10Hxyzabc", []string{"(2,1)-(5,3) (0,0)-(30,40)"}},

		{"erase below", "\x1b[3;4H\x1b[J", []string{"(2,1)-(5,3) (0,0)-(30,40)"}},
		{"erase below keeps the line of the cursor", "\x1b[2;1H\x1b[J", []string{top}},
		{"erase below from the corner", "\x1b[1;1H\x1b[J", nil},
		{"erase above", "\x1b[3;4H\x1b[1J", []string{"(2,2)-(5,4) (0,20)-(30,60)"}},
		{"erase above keeps the line of the cursor", "\x1b[3;1H\x1b[1J", []string{"(2,2)-(5,4) (0,20)-(30,60)"}},
		{"erase above to the last cell", "\x1b[6;10H\x1b[1J", nil},
		{"erase screen", "\x1b[2J", nil},
		{"erase rectangle", "\x1b[3;4;3;4$z", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"erase rectangle on two lines", "\x1b[2;4;3;4$z", []string{
			bottom, "(2,1)-(3,3) (0,0)-(10,40)", "(4,1)-(5,3) (20,0)-(30,40)",
		}},
		{"erase rectangle over the image", "\x1b[1;1;6;10$z", nil},
		{"fill rectangle", "\x1b[88;3;4;3;4$x", []string{
			top, bottom, "(2,2)-(3,3) (0,20)-(10,40)", "(4,2)-(5,3) (20,20)-(30,40)",
		}},
		{"alignment test", "\x1b#8", nil},

		{"erase in line", "\x1b[3;4H\x1b[K\x1b[1K\x1b[2K", []string{whole}},
		{"erase characters", "\x1b[3;3H\x1b[9X", []string{whole}},
		{"insert characters", "\x1b[3;3H\x1b[3@", []string{whole}},
		{"delete characters", "\x1b[3;3H\x1b[3P", []string{whole}},
		{"copy a rectangle", "\x1b[1;1;1;3;1;1;3;3$v", []string{whole}},
		{"erase below keeps the images in the line", "\x1b[4;1H\x1b[J", []string{"(2,1)-(5,4) (0,0)-(30,60)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			e.WriteString(sixelCut + tt.input)
			slices.Sort(tt.want)
			if got := pieces(e); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			g := &e.scr.gfx
			if g.sixels != len(tt.want) {
				t.Errorf("counted %d sixel placements", g.sixels)
			}
			if len(tt.want) == 0 && (len(g.images) != 0 || g.used != 0) {
				t.Errorf("left an image behind: %d, %d", len(g.images), g.used)
			}
			if len(tt.want) > 0 && (len(g.images) != 1 || g.images[g.last.key()].refs != len(tt.want)) {
				t.Errorf("got %d images with %d refs", len(g.images), g.last.refs)
			}
		})
	}
}

func TestSixelCutKeepsImage(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelCut)
	img := e.Images()[0].Image
	e.WriteString("\x1b[3;4Hx")
	for _, im := range e.Images() {
		if im.Image != img {
			t.Fatal("the image was copied")
		}
	}
	if img.Bounds() != image.Rect(0, 0, 30, 60) {
		t.Fatalf("the image changed to %v", img.Bounds())
	}
}

func TestSixelCutKeepsKitty(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
	putAt(t, e, 2, 2, "i=1,c=3,r=1")
	e.WriteString(sixelCut + "\x1b[3;4Hx\x1b[3;1H\x1b[K\x1b[1;1H\x1b[B\x1b[2K\x1b[3;3;3;3$z")
	var kitty, sixel int
	for _, im := range e.Images() {
		if _, ok := im.Image.(*image.RGBA); ok && im.Source.Dx() > 1 {
			sixel++
		} else {
			kitty++
			if im.Bounds != image.Rect(2, 2, 5, 3) {
				t.Errorf("the kitty image is at %v", im.Bounds)
			}
		}
	}
	if kitty != 1 || sixel != 3 {
		t.Fatalf("got %d kitty images and %d sixel images", kitty, sixel)
	}
}

func TestSixelCutScrolls(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelCut + "\x1b[3;4Hx\x1b[2;1H\x1b[L")
	want := []string{
		"(2,2)-(5,3) (0,0)-(30,20)", "(2,4)-(5,5) (0,40)-(30,60)",
		"(2,3)-(3,4) (0,20)-(10,40)", "(4,3)-(5,4) (20,20)-(30,40)",
	}
	slices.Sort(want)
	if got := pieces(e); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	e.WriteString("\x1b[6;1H\n\n")
	want = []string{
		"(2,0)-(5,1) (0,0)-(30,20)", "(2,2)-(5,3) (0,40)-(30,60)",
		"(2,1)-(3,2) (0,20)-(10,40)", "(4,1)-(5,2) (20,20)-(30,40)",
	}
	slices.Sort(want)
	if got := pieces(e); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSixelCutLimit(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString("\x1b[?80h")
	for range maxPlacements - 1 {
		e.WriteString(sixelBlank(10, 20))
	}
	e.WriteString("\x1b[?80l" + sixelBlank(30, 60))
	if len(e.scr.gfx.placements) != maxPlacements {
		t.Fatalf("got %d placements", len(e.scr.gfx.placements))
	}
	e.WriteString("\x1b[3;4Hx")
	g := &e.scr.gfx
	if len(g.placements) != maxPlacements {
		t.Fatalf("got %d placements, want %d", len(g.placements), maxPlacements)
	}
	sixels, refs := 0, 0
	for _, p := range g.placements {
		if p.sixel {
			sixels++
		}
		refs += p.img.refs
	}
	if g.sixels != sixels || sixels != maxPlacements {
		t.Fatalf("counted %d sixel placements, there are %d", g.sixels, sixels)
	}
	for _, im := range g.images {
		n := 0
		for _, p := range g.placements {
			if p.img == im {
				n++
			}
		}
		if im.refs != n {
			t.Fatalf("image %d has %d refs and %d placements", im.seq, im.refs, n)
		}
	}
}

func TestSixelCutOldestAtLimit(t *testing.T) {
	// The images that are cut have the oldest placements, which make room for
	// their pieces.
	for _, n := range []int{1, 2} {
		e := newTestTerminal(t, 20, 6)
		e.WriteString("\x1b[?80h" + strings.Repeat(sixelBlank(30, 60), n) + "\x1b[?80l\x1b[1;10H")
		for range maxPlacements - n {
			e.WriteString(sixelBlank(10, 20))
		}
		e.WriteString("\x1b[2;2Hx")
		g := &e.scr.gfx
		for _, p := range g.placements {
			if g.images[p.img.key()] != p.img {
				t.Fatalf("with %d images cut, image %d is placed but not stored", n, p.img.seq)
			}
		}
	}
}

func TestSixelCutDropsPiecesOffScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelBlank(10, 80) + "\x1b[2S\x1b[Hx")
	if got, want := pieces(e), []string{"(0,1)-(1,2) (0,60)-(10,80)"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSixelLongData(t *testing.T) {
	// The image is drawn on both sides of more data than the parser keeps.
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelDCS("0;1", "!30~"+strings.Repeat("$", 5<<20)+"----!20~"))
	if got, want := pieces(e), []string{"(0,0)-(3,2) (0,0)-(30,40)"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSixelDataLimit(t *testing.T) {
	defer func(n int) { sixelMaxData = n }(sixelMaxData)
	sixelMaxData = 10
	// Of the data, "#1" and 8 sixels are kept.
	data := sixelDCS("0;1", "#1"+strings.Repeat("~", 30))
	for _, n := range []int{len(data), 1} {
		e := newTestTerminal(t, 10, 6)
		e.SetCellSize(1, 1)
		for i := 0; i < len(data); i += n {
			e.WriteString(data[i:min(i+n, len(data))])
		}
		if got, want := pieces(e), []string{"(0,0)-(8,6) (0,0)-(8,6)"}; !slices.Equal(got, want) {
			t.Errorf("written %d bytes at a time, got %v, want %v", n, got, want)
		}
	}
}

func TestSixelStorage(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelBlank(100, 100))
	g := &e.scr.gfx
	if g.used != 100*100*4 {
		t.Fatalf("used %d", g.used)
	}
	defer func(n int) { maxImageStorage = n }(maxImageStorage)
	maxImageStorage = 100*100*4 + 1
	e.WriteString(sixelBlank(100, 100))
	if len(g.images) != 1 || len(g.placements) != 1 {
		t.Fatalf("got %d images and %d placements", len(g.images), len(g.placements))
	}
}

func TestSixelCellSize(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.SetCellSize(8, 16)
	e.WriteString(sixelBlank(17, 17))
	images := e.Images()
	if len(images) != 1 || images[0].Source != image.Rect(0, 0, 24, 32) || images[0].Bounds != image.Rect(0, 0, 3, 2) {
		t.Fatalf("got %+v", images)
	}
	e.WriteString("\x1b[2J")
	e.SetCellSize(1, 1)
	e.WriteString(sixelDCS("0;1", "#1!17~"))
	images = e.Images()
	if len(images) != 1 || images[0].Source != image.Rect(0, 0, 10, 6) || images[0].Bounds != image.Rect(0, 0, 10, 6) {
		t.Fatalf("got %+v", images)
	}
}

func TestSixelHugeCells(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.SetCellSize(1<<30, 1<<30)
	e.WriteString(sixelDCS("0;1", "#1!9999~"))
	images := e.Images()
	if len(images) != 1 || images[0].Source != image.Rect(0, 0, 4096, 4096) || images[0].Bounds != image.Rect(0, 0, 1, 1) {
		t.Fatalf("got %+v", images)
	}
}

func TestSixelSynchronizedOutput(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(sixelBlank(10, 20) + "\x1b[?2026h\x1b[3;4H" + sixelBlank(10, 20) + "\x1b[1;1Hx")
	if got := placed(e); !slices.Equal(got, []string{"(0,0)-(1,1)"}) {
		t.Fatalf("got %v", got)
	}
	e.WriteString("\x1b[?2026l")
	if got := placed(e); !slices.Equal(got, []string{"(3,2)-(4,3)"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSixelSafeEmulator(t *testing.T) {
	e := NewSafeEmulator(10, 6)
	t.Cleanup(func() { _ = e.Close() })
	e.WriteString(sixelCut + "\x1b[3;4Hx")
	if got := len(e.Images()); got != 4 {
		t.Fatalf("got %d images", got)
	}
}

func TestSixelXTSMGRAPHICS(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"read the registers", "\x1b[?1;1;0S", "\x1b[?1;0;1024S"},
		{"read the registers with a value", "\x1b[?1;1;99S", "\x1b[?1;0;1024S"},
		{"set the registers", "\x1b[?1;3;256S", "\x1b[?1;0;256S"},
		{"set the registers and read them", "\x1b[?1;3;256S\x1b[?1;1;0S", "\x1b[?1;0;256S\x1b[?1;0;256S"},
		{"set the maximum", "\x1b[?1;3;1024S", "\x1b[?1;0;1024S"},
		{"set two registers", "\x1b[?1;3;2S", "\x1b[?1;0;2S"},
		{"set one register", "\x1b[?1;3;1S", "\x1b[?1;3S"},
		{"set no register", "\x1b[?1;3;0S", "\x1b[?1;3S"},
		{"set too many registers", "\x1b[?1;3;1025S", "\x1b[?1;3S"},
		{"failed set leaves the registers", "\x1b[?1;3;256S\x1b[?1;3;5000S\x1b[?1;1;0S", "\x1b[?1;0;256S\x1b[?1;3S\x1b[?1;0;256S"},
		{"reset the registers", "\x1b[?1;3;256S\x1b[?1;2;0S\x1b[?1;1;0S", "\x1b[?1;0;256S\x1b[?1;0;1024S\x1b[?1;0;1024S"},
		{"read the maximum of registers", "\x1b[?1;3;256S\x1b[?1;4;0S", "\x1b[?1;0;256S\x1b[?1;0;1024S"},
		{"unknown action for the registers", "\x1b[?1;5;0S", "\x1b[?1;2S"},
		{"read the geometry", "\x1b[?2;1;0S", "\x1b[?2;0;100;120S"},
		{"read the maximum geometry", "\x1b[?2;4;0S", "\x1b[?2;0;4090;4080S"},
		{"reset the geometry", "\x1b[?2;2;0S", "\x1b[?2;3S"},
		{"set the geometry", "\x1b[?2;3;800S", "\x1b[?2;3S"},
		{"unknown action for the geometry", "\x1b[?2;5;0S", "\x1b[?2;2S"},
		{"regis", "\x1b[?3;1;0S", "\x1b[?3;1S"},
		{"unknown item", "\x1b[?4;1;0S", "\x1b[?4;1S"},
		{"no item", "\x1b[?;1;0S", "\x1b[?0;1S"},
		{"too few parameters", "\x1b[?1;1S", ""},
		{"too many parameters", "\x1b[?1;1;0;0S", ""},
		{"set the geometry with a size", "\x1b[?2;3;800;600S", ""},
		{"no parameters", "\x1b[?S", ""},
		{"scroll up is not it", "\x1b[3S", ""},
		{"reset clears the registers", "\x1b[?1;3;256S\x1bc\x1b[?1;1;0S", "\x1b[?1;0;256S\x1b[?1;0;1024S"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			if got := send(t, e, tt.input); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSixelGeometryFollowsCellSize(t *testing.T) {
	e := newTestTerminal(t, 100, 50)
	e.SetCellSize(50, 50)
	if got, want := send(t, e, "\x1b[?2;1;0S"), "\x1b[?2;0;4050;2500S"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSixelColorRegistersLimitImages(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	send(t, e, "\x1b[?1;3;2S")
	e.WriteString(sixelDCS("0;1", "#2;2;100;0;0#1;2;0;100;0#0~"))
	e.WriteString("\x1b[H")
	got := e.Images()[0].Image.(*image.RGBA).RGBAAt(0, 0) //nolint:forcetypeassert
	if got != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("got %v", got)
	}
}

func TestSixelModes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"display mode", "\x1b[?80$p", "\x1b[?80;2$y"},
		{"display mode set", "\x1b[?80h\x1b[?80$p", "\x1b[?80;1$y"},
		{"display mode reset", "\x1b[?80h\x1b[?80l\x1b[?80$p", "\x1b[?80;2$y"},
		{"display mode and RIS", "\x1b[?80h\x1bc\x1b[?80$p", "\x1b[?80;2$y"},
		{"private registers", "\x1b[?1070$p", "\x1b[?1070;3$y"},
		{"private registers reset", "\x1b[?1070l\x1b[?1070$p", "\x1b[?1070;3$y"},
		{"private registers set", "\x1b[?1070h\x1b[?1070$p", "\x1b[?1070;3$y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			if got := send(t, e, tt.input); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSixelDeviceAttributes(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	if got, want := send(t, e, "\x1b[c"), "\x1b[?62;1;4;22;28c"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSixelHostileInput(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	start := time.Now()
	for _, s := range []string{
		"#99999999999999999999;2;100;0;0~",
		"!999999999~",
		"\"1;1;99999;99999~",
		strings.Repeat("-", 1<<20) + "~",
		"#1;2;10",
		"!",
		"\"1;1;",
	} {
		e.WriteString(sixelDCS("", s))
		e.WriteString(sixelDCS("0;1;9999999999999", s))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	if len(e.scr.gfx.images) > 16 {
		t.Fatalf("kept %d images", len(e.scr.gfx.images))
	}
}

func BenchmarkSixel(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("\"1;1;400;300")
	for band := range 50 {
		for c := range 8 {
			fmt.Fprintf(&sb, "#%d;2;%d;%d;%d", c, band, c*10, 100-band)
			sb.WriteString("$#" + fmt.Sprint(c))
			for range 40 {
				sb.WriteString("!5~!5?")
			}
		}
		sb.WriteString("-")
	}
	input := sixelDCS("0;1", sb.String())
	e := NewEmulator(80, 24)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		e.WriteString(input)
	}
}
