package cvt

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
)

// gfx returns a graphics command with the data base64 encoded.
func gfx(ctrl string, data []byte) string {
	return "\x1b_G" + ctrl + ";" + base64.StdEncoding.EncodeToString(data) + "\x1b\\"
}

// gfxReply returns the reply to a graphics command.
func gfxReply(ctrl string) string {
	return "\x1b_G" + ctrl + "\x1b\\"
}

// send writes input and returns what the emulator replied to it. A report
// requested after the input marks the end of the replies, since the reply
// blocks until it is read.
func send(t *testing.T, e *Emulator, input string) string {
	t.Helper()
	const end = "\x1b[?0n"
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := e.WriteString(input + "\x1b[5n"); err != nil {
			t.Error(err)
		}
	}()
	var got string
	for !strings.HasSuffix(got, end) {
		got += readInputs(t, e, 1)
	}
	<-done
	return strings.TrimSuffix(got, end)
}

// pixels returns the data of an image of w by h pixels, each one with the
// color of the given bytes.
func pixels(w, h int, px ...byte) []byte {
	return bytes.Repeat(px, w*h)
}

func deflate(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngImage returns a PNG of w by h pixels with the color c.
func pngImage(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(m.Pix); i += 4 {
		copy(m.Pix[i:], []byte{c.R, c.G, c.B, c.A})
	}
	return encodePNG(t, m)
}

// firstPixel returns the color of the top-left pixel of the image.
func firstPixel(m image.Image) color.NRGBA {
	return color.NRGBAModel.Convert(m.At(m.Bounds().Min.X, m.Bounds().Min.Y)).(color.NRGBA) //nolint:forcetypeassert
}

func TestGraphicsTransmit(t *testing.T) {
	tests := []struct {
		name  string
		ctrl  string
		data  []byte
		want  string // the reply
		size  image.Point
		color color.NRGBA
	}{
		{"rgba", "a=T,i=1,f=32,s=2,v=2", pixels(2, 2, 1, 2, 3, 128), gfxReply("i=1;OK"), image.Pt(2, 2), color.NRGBA{1, 2, 3, 128}},
		{"rgba is the default", "a=T,i=1,s=2,v=2", pixels(2, 2, 1, 2, 3, 128), gfxReply("i=1;OK"), image.Pt(2, 2), color.NRGBA{1, 2, 3, 128}},
		{"rgb", "a=T,i=1,f=24,s=3,v=2", pixels(3, 2, 1, 2, 3), gfxReply("i=1;OK"), image.Pt(3, 2), color.NRGBA{1, 2, 3, 255}},
		{"png", "a=T,i=1,f=100", pngImage(t, 4, 3, color.NRGBA{9, 8, 7, 100}), gfxReply("i=1;OK"), image.Pt(4, 3), color.NRGBA{9, 8, 7, 100}},
		{"zlib rgba", "a=T,i=1,s=2,v=2,o=z", deflate(t, pixels(2, 2, 1, 2, 3, 4)), gfxReply("i=1;OK"), image.Pt(2, 2), color.NRGBA{1, 2, 3, 4}},
		{"zlib rgb", "a=T,i=1,f=24,s=2,v=2,o=z", deflate(t, pixels(2, 2, 1, 2, 3)), gfxReply("i=1;OK"), image.Pt(2, 2), color.NRGBA{1, 2, 3, 255}},
		{"zlib png", "a=T,i=1,f=100,o=z", deflate(t, pngImage(t, 2, 2, color.NRGBA{5, 6, 7, 255})), gfxReply("i=1;OK"), image.Pt(2, 2), color.NRGBA{5, 6, 7, 255}},
		{"with a placement id", "a=T,i=1,p=4,s=1,v=1", pixels(1, 1, 1, 2, 3, 4), gfxReply("i=1,p=4;OK"), image.Pt(1, 1), color.NRGBA{1, 2, 3, 4}},
		{"with a number", "a=T,I=9,s=1,v=1", pixels(1, 1, 1, 2, 3, 4), gfxReply("i=1,I=9;OK"), image.Pt(1, 1), color.NRGBA{1, 2, 3, 4}},
		{"without an id", "a=T,s=1,v=1", pixels(1, 1, 1, 2, 3, 4), "", image.Pt(1, 1), color.NRGBA{1, 2, 3, 4}},
		{"quiet", "a=T,i=1,s=1,v=1,q=1", pixels(1, 1, 1, 2, 3, 4), "", image.Pt(1, 1), color.NRGBA{1, 2, 3, 4}},
		{"quiet 2", "a=T,i=1,s=1,v=1,q=2", pixels(1, 1, 1, 2, 3, 4), "", image.Pt(1, 1), color.NRGBA{1, 2, 3, 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 10)
			if got := send(t, e, gfx(tt.ctrl, tt.data)); got != tt.want {
				t.Fatalf("reply: got %q, want %q", got, tt.want)
			}
			images := e.Images()
			if len(images) != 1 {
				t.Fatalf("got %d images, want 1", len(images))
			}
			if got := images[0].Image.Bounds().Size(); got != tt.size {
				t.Errorf("size: got %v, want %v", got, tt.size)
			}
			if got := firstPixel(images[0].Image); got != tt.color {
				t.Errorf("color: got %v, want %v", got, tt.color)
			}
		})
	}
}

func TestGraphicsTransmitOnly(t *testing.T) {
	e := newTestTerminal(t, 20, 10)
	if got := send(t, e, gfx("a=t,i=1,s=1,v=1", pixels(1, 1, 1, 2, 3, 4))); got != gfxReply("i=1;OK") {
		t.Fatalf("got %q", got)
	}
	if n := len(e.Images()); n != 0 {
		t.Fatalf("got %d placements before a=p", n)
	}
	if got := send(t, e, "\x1b_Ga=p,i=1\x1b\\"); got != gfxReply("i=1;OK") {
		t.Fatalf("got %q", got)
	}
	if n := len(e.Images()); n != 1 {
		t.Fatalf("got %d placements after a=p", n)
	}
	// Sending an image again replaces it and its placements.
	send(t, e, gfx("a=t,i=1,s=2,v=1", pixels(2, 1, 5, 6, 7, 8)))
	if n := len(e.Images()); n != 0 {
		t.Fatalf("got %d placements after the image was replaced", n)
	}
	send(t, e, "\x1b_Ga=p,i=1\x1b\\")
	if images := e.Images(); len(images) != 1 || images[0].Image.Bounds().Dx() != 2 {
		t.Fatalf("got %v", images)
	}
}

func TestGraphicsChunked(t *testing.T) {
	data := pixels(2, 2, 1, 2, 3, 4)
	b64 := base64.StdEncoding.EncodeToString(data) // 24 bytes
	chunk := func(ctrl, s string) string { return "\x1b_G" + ctrl + ";" + s + "\x1b\\" }
	tests := []struct {
		name   string
		input  string
		want   string
		images int
	}{
		{
			"chunks", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("m=1", b64[8:16]) + chunk("m=0", b64[16:]),
			gfxReply("i=1;OK"), 1,
		},
		{
			"the last chunk can name the action", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("a=T,m=0", b64[8:]),
			gfxReply("i=1;OK"), 1,
		},
		{
			"an unfinished transfer has no image", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("m=1", b64[8:16]),
			"", 0,
		},
		{
			"the quiet mode of a later chunk", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("m=0,q=1", b64[8:]),
			"", 1,
		},
		{
			"an error is replied once", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("m=0", b64[8:16]),
			gfxReply("i=1;ENODATA:Insufficient image data: 12 < 16"), 0,
		},
		{
			"a delete aborts the transfer", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + "\x1b_Ga=d\x1b\\" + chunk("a=T,i=2,s=2,v=2", b64),
			gfxReply("i=2;OK"), 1,
		},
		{
			"a query does not disturb the transfer", chunk("a=T,i=1,s=2,v=2,m=1", b64[:8]) + chunk("a=q,i=2,s=2,v=2", b64) + chunk("m=0", b64[8:]),
			gfxReply("i=2;OK") + gfxReply("i=1;OK"), 1,
		},
		{
			"bad base64 aborts", chunk("a=T,i=1,s=2,v=2,m=1", "!!!!") + chunk("a=T,i=2,s=2,v=2", b64),
			gfxReply("i=1;EINVAL:Failed to decode base64 data") + gfxReply("i=2;OK"), 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 10)
			if got := send(t, e, tt.input); got != tt.want {
				t.Fatalf("reply: got %q, want %q", got, tt.want)
			}
			if got := len(e.Images()); got != tt.images {
				t.Fatalf("got %d images, want %d", got, tt.images)
			}
		})
	}
}

func TestGraphicsReplies(t *testing.T) {
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"query", gfx("a=q,i=31,s=1,v=1,f=24", rgb), gfxReply("i=31;OK")},
		{"query png", gfx("a=q,i=31,f=100", pngImage(t, 2, 2, color.NRGBA{})), gfxReply("i=31;OK")},
		{"query without an id", gfx("a=q,s=1,v=1,f=24", rgb), ""},
		{"query with a number", gfx("a=q,I=5,s=1,v=1,f=24", rgb), ""},
		{"query quiet", gfx("a=q,i=31,s=1,v=1,f=24,q=1", rgb), ""},
		{"query error", gfx("a=q,i=31,s=1,v=2,f=24", rgb), gfxReply("i=31;ENODATA:Insufficient image data: 3 < 6")},
		{"query error quiet 1", gfx("a=q,i=31,s=1,v=2,f=24,q=1", rgb), gfxReply("i=31;ENODATA:Insufficient image data: 3 < 6")},
		{"query error quiet 2", gfx("a=q,i=31,s=1,v=2,f=24,q=2", rgb), ""},
		{"error", gfx("a=t,i=3,s=1,v=2,f=24", rgb), gfxReply("i=3;ENODATA:Insufficient image data: 3 < 6")},
		{"error with a number", gfx("a=t,I=4,s=1,v=2,f=24", rgb), gfxReply("i=1,I=4;ENODATA:Insufficient image data: 3 < 6")},
		{"error without an id", gfx("a=t,s=1,v=2,f=24", rgb), ""},
		{"error quiet 1", gfx("a=t,i=3,s=1,v=2,f=24,q=1", rgb), gfxReply("i=3;ENODATA:Insufficient image data: 3 < 6")},
		{"error quiet 2", gfx("a=t,i=3,s=1,v=2,f=24,q=2", rgb), ""},
		{"too much data", gfx("a=t,i=3,s=1,v=1,f=24", pixels(2, 1, 1, 2, 3)), gfxReply("i=3;EINVAL:Image dimensions: 1x1 do not match data size: 6, expected size: 3")},
		{"zero size", gfx("a=t,i=3,f=24", rgb), gfxReply("i=3;EINVAL:Zero width/height not allowed")},
		{"too wide", gfx("a=t,i=3,s=10001,v=1", rgb), gfxReply("i=3;EINVAL:Image too large, width or height greater than 10000")},
		{"too large for the storage", gfx("a=t,i=3,s=10000,v=10000", rgb), gfxReply("i=3;ENOSPC:Failed to store image data in cache")},
		{"unknown format", gfx("a=t,i=3,s=1,v=1,f=8", rgb), gfxReply("i=3;EINVAL:Unknown image format: 8")},
		{"unknown compression", gfx("a=t,i=3,s=1,v=1,f=24,o=x", rgb), gfxReply("i=3;EINVAL:Unknown image compression: x")},
		{"unknown medium", gfx("a=t,i=3,s=1,v=1,t=x", rgb), gfxReply("i=3;EINVAL:Unknown transmission type: x")},
		{"file", gfx("a=t,i=3,s=1,v=1,t=f", []byte("/etc/passwd")), gfxReply("i=3;EBADF:Failed to read image file")},
		{"temporary file", gfx("a=T,i=3,f=100,t=t", []byte("/tmp/x")), gfxReply("i=3;EBADF:Failed to read image file")},
		{"shared memory", gfx("a=q,i=3,s=1,v=1,t=s", []byte("name")), gfxReply("i=3;EBADF:Failed to read image file")},
		{"bad base64", "\x1b_Ga=t,i=3,s=1,v=1,f=24;@@@@\x1b\\", gfxReply("i=3;EINVAL:Failed to decode base64 data")},
		{"bad zlib", gfx("a=t,i=3,s=1,v=1,f=24,o=z", rgb), gfxReply("i=3;EINVAL:Failed to inflate image data with error: zlib: invalid header")},
		{"zlib of the wrong size", gfx("a=t,i=3,s=2,v=1,f=24,o=z", deflate(t, rgb)), gfxReply("i=3;EINVAL:Image data size post inflation does not match expected size")},
		{"bad png", gfx("a=t,i=3,f=100", []byte("this is not a png")), gfxReply("i=3;EBADPNG:png: invalid format: not a PNG file")},
		{"id and number", gfx("a=t,i=3,I=4,s=1,v=1,f=24", rgb), gfxReply("i=3,I=4;EINVAL:Must not specify both image id and image number")},
		{"id out of range", gfx("a=t,i=4294967296,s=1,v=1,f=24", rgb), ""},
		{"negative size", gfx("a=t,i=3,s=-1,v=1,f=24", rgb), ""},
		{"put", gfx("a=T,i=3,p=2,s=1,v=1,f=24", rgb) + "\x1b_Ga=p,i=3,p=5\x1b\\", gfxReply("i=3,p=2;OK") + gfxReply("i=3,p=5;OK")},
		{"put quiet", gfx("a=t,i=3,s=1,v=1,f=24", rgb) + "\x1b_Ga=p,i=3,q=1\x1b\\", gfxReply("i=3;OK")},
		{"put with a number", gfx("a=t,I=3,s=1,v=1,f=24", rgb) + "\x1b_Ga=p,I=3\x1b\\", gfxReply("i=1,I=3;OK") + gfxReply("i=1,I=3;OK")},
		{"put of an unknown image", "\x1b_Ga=p,i=9\x1b\\", gfxReply("i=9;ENOENT:Put command refers to non-existent image with id: 9 and number: 0")},
		{"put of an unknown number", "\x1b_Ga=p,I=9\x1b\\", gfxReply("I=9;ENOENT:Put command refers to non-existent image with id: 0 and number: 9")},
		{"put without an id", "\x1b_Ga=p\x1b\\", ""},
		{"put outside of the image", gfx("a=t,i=3,s=1,v=1,f=24", rgb) + "\x1b_Ga=p,i=3,x=1\x1b\\", gfxReply("i=3;OK") + gfxReply("i=3;EINVAL:The source rectangle is outside of the image")},
		{"unicode placeholder", gfx("a=T,i=3,s=1,v=1,f=24,U=1", rgb), gfxReply("i=3;EINVAL:Unicode placeholders and relative placements are not supported")},
		{"relative placement", gfx("a=T,i=3,s=1,v=1,f=24,P=2", rgb), gfxReply("i=3;EINVAL:Unicode placeholders and relative placements are not supported")},
		{"animation frame", "\x1b_Ga=f,i=3\x1b\\", gfxReply("i=3;EINVAL:Animation is not supported")},
		{"animation control", "\x1b_Ga=a,i=3\x1b\\", gfxReply("i=3;EINVAL:Animation is not supported")},
		{"composition", "\x1b_Ga=c,i=3,q=2\x1b\\", ""},
		{"unknown action", "\x1b_Ga=z,i=3\x1b\\", ""},
		{"delete", "\x1b_Ga=d,d=a\x1b\\", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 10)
			if got := send(t, e, tt.input); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGraphicsQueryStoresNothing(t *testing.T) {
	e := newTestTerminal(t, 20, 10)
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	send(t, e, gfx("a=t,i=1,s=1,v=1,f=24", pixels(1, 1, 1, 2, 3)[:3]))
	send(t, e, gfx("a=q,i=1,s=2,v=1,f=24", pixels(2, 1, 4, 5, 6)[:6]))
	send(t, e, gfx("a=q,i=2,s=1,v=1,f=24", rgb))
	if got := send(t, e, "\x1b_Ga=p,i=2\x1b\\"); !strings.Contains(got, "ENOENT") {
		t.Fatalf("a query stored an image: %q", got)
	}
	send(t, e, "\x1b_Ga=p,i=1\x1b\\")
	if images := e.Images(); len(images) != 1 || images[0].Image.Bounds().Dx() != 1 {
		t.Fatalf("a query replaced an image: %v", images)
	}
}

func TestGraphicsNumbers(t *testing.T) {
	e := newTestTerminal(t, 20, 10)
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	for _, want := range []string{gfxReply("i=1,I=7;OK"), gfxReply("i=2,I=7;OK")} {
		if got := send(t, e, gfx("a=t,I=7,s=1,v=1,f=24", rgb)); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	send(t, e, gfx("a=t,i=3,s=1,v=1,f=24", rgb)) // takes the next id of the free ones
	if got, want := send(t, e, gfx("a=t,I=8,s=1,v=1,f=24", rgb)), gfxReply("i=4,I=8;OK"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// The newest image with the number is used.
	send(t, e, "\x1b_Ga=p,I=7,C=1,z=1\x1b\\")
	send(t, e, "\x1b_Ga=d,d=N,I=7\x1b\\")
	if got := send(t, e, "\x1b_Ga=p,i=2\x1b\\"); !strings.Contains(got, "ENOENT") {
		t.Fatalf("image 2 should be freed: %q", got)
	}
	if got := send(t, e, "\x1b_Ga=p,i=1\x1b\\"); !strings.Contains(got, "OK") {
		t.Fatalf("image 1 should exist: %q", got)
	}
}

func TestGraphicsPlacement(t *testing.T) {
	// The image is 25x45 pixels, and the cells 10x20.
	img := func(extra string) string {
		return gfx("a=T,i=1,f=24,s=25,v=45,"+extra, pixels(25, 45, 1, 2, 3))
	}
	tests := []struct {
		name       string
		input      string
		want       ImagePlacement
		wantCursor image.Point
	}{
		{
			"size from pixels", img(""),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 6, 5)},
			image.Pt(6, 4),
		},
		{
			"size from pixels and offset", img("X=5,Y=15"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 6, 5), Offset: image.Pt(5, 15)},
			image.Pt(6, 4),
		},
		{
			"size from pixels and offset that adds a cell", img("X=6,Y=16"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 7, 6), Offset: image.Pt(6, 16)},
			image.Pt(7, 5),
		},
		{
			"offset is less than a cell", img("X=10,Y=99"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 7, 6), Offset: image.Pt(9, 19)},
			image.Pt(7, 5),
		},
		{
			"columns", img("c=5"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 8, 7)},
			image.Pt(8, 6),
		},
		{
			"rows", img("r=4"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 8, 6)},
			image.Pt(8, 5),
		},
		{
			"columns and rows", img("c=2,r=7"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 5, 9)},
			image.Pt(5, 8),
		},
		{
			"source", img("x=5,y=10,w=10,h=20"),
			ImagePlacement{Source: image.Rect(5, 10, 15, 30), Bounds: image.Rect(3, 2, 4, 3)},
			image.Pt(4, 2),
		},
		{
			"source is cut to the image", img("x=20,y=40,w=100,h=100"),
			ImagePlacement{Source: image.Rect(20, 40, 25, 45), Bounds: image.Rect(3, 2, 4, 3)},
			image.Pt(4, 2),
		},
		{
			"z index", img("z=-3"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 6, 5), Z: -3},
			image.Pt(6, 4),
		},
		{
			"cursor stays", img("C=1"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 6, 5)},
			image.Pt(3, 2),
		},
		{
			"cursor wraps at the end of the line", img("c=17,r=1"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, 2, 20, 3)},
			image.Pt(0, 3),
		},
		{
			"taller than the screen", img("c=2,r=30"),
			ImagePlacement{Source: image.Rect(0, 0, 25, 45), Bounds: image.Rect(3, -20, 5, 10)},
			image.Pt(5, 9),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 10)
			e.WriteString("\x1b[3;4H")
			if got := send(t, e, tt.input); got != gfxReply("i=1;OK") {
				t.Fatalf("reply %q", got)
			}
			images := e.Images()
			if len(images) != 1 {
				t.Fatalf("got %d placements", len(images))
			}
			got := images[0]
			if got.Image == nil || got.Image.Bounds() != image.Rect(0, 0, 25, 45) {
				t.Errorf("image: got %v", got.Image)
			}
			got.Image = nil
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if pos := e.CursorPosition(); pos != tt.wantCursor {
				t.Errorf("cursor: got %v, want %v", pos, tt.wantCursor)
			}
		})
	}
}

func TestGraphicsPlacementScrollsTextPastImage(t *testing.T) {
	e := newTestTerminal(t, 10, 5)
	e.SetCellSize(10, 10)
	e.WriteString("top\x1b[5;1H")
	send(t, e, gfx("a=T,i=1,f=24,s=10,v=30", pixels(10, 30, 1, 2, 3)))
	// The image has three rows and ends on the last line: the text scrolled up.
	images := e.Images()
	if len(images) != 1 || images[0].Bounds != image.Rect(0, 2, 1, 5) {
		t.Fatalf("got %+v", images)
	}
	if pos := e.CursorPosition(); pos != image.Pt(1, 4) {
		t.Fatalf("cursor at %v", pos)
	}
	if got := e.CellAt(0, 0).Content; got != " " && got != "" {
		t.Fatalf("text was not scrolled out, got %q", got)
	}
}

func TestGraphicsPlacementCellSize(t *testing.T) {
	e := newTestTerminal(t, 20, 10)
	e.SetCellSize(8, 16)
	send(t, e, gfx("a=T,i=1,f=24,s=17,v=17", pixels(17, 17, 1, 2, 3)))
	if images := e.Images(); len(images) != 1 || images[0].Bounds != image.Rect(0, 0, 3, 2) {
		t.Fatalf("got %+v", images)
	}
}

func TestGraphicsReplacePlacement(t *testing.T) {
	tests := []struct {
		name  string
		puts  []string
		cells []image.Point // the top-left cells of the placements, in order of Z
	}{
		{
			"same placement id",
			[]string{"p=1,z=1", "p=1,z=1"},
			[]image.Point{{1, 1}},
		},
		{
			"another placement id",
			[]string{"p=1,z=1", "p=2,z=2"},
			[]image.Point{{1, 0}, {1, 1}},
		},
		{
			"without a placement id",
			[]string{"z=1", "z=2"},
			[]image.Point{{1, 0}, {1, 1}},
		},
		{
			"the same placement id replaces the options",
			[]string{"p=1,z=1", "p=1,z=-1,c=2"},
			[]image.Point{{1, 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 20, 10)
			send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)))
			for i, put := range tt.puts {
				e.WriteString(fmt.Sprintf("\x1b[%d;2H", i+1))
				send(t, e, "\x1b_Ga=p,i=1,C=1,"+put+"\x1b\\")
			}
			images := e.Images()
			if len(images) != len(tt.cells) {
				t.Fatalf("got %d placements: %+v", len(images), images)
			}
			for i, got := range images {
				if got.Bounds.Min != tt.cells[i] && got.Bounds.Min != image.Pt(1, tt.cells[i].Y) {
					t.Errorf("placement %d at %v, want %v", i, got.Bounds.Min, tt.cells[i])
				}
			}
			if tt.name == "the same placement id replaces the options" && (images[0].Z != -1 || images[0].Bounds.Dx() != 2) {
				t.Errorf("got %+v", images[0])
			}
		})
	}
}

func TestGraphicsImagesOrder(t *testing.T) {
	e := newTestTerminal(t, 20, 10)
	send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)))
	send(t, e, gfx("a=t,i=2,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)))
	for _, put := range []string{"i=2,z=0", "i=1,z=0", "i=1,z=5", "i=2,z=-5"} {
		send(t, e, "\x1b_Ga=p,C=1,"+put+"\x1b\\")
	}
	var zs []int
	for _, im := range e.Images() {
		zs = append(zs, im.Z)
	}
	if want := []int{-5, 0, 0, 5}; !slices.Equal(zs, want) {
		t.Fatalf("got %v, want %v", zs, want)
	}
	// Images with the same Z are drawn in the order they were sent.
	if e.Images()[1].Image == e.Images()[2].Image {
		t.Fatal("images with the same Z are not in order")
	}
}

// storedImages returns the ids of the images of the active screen.
func storedImages(e *Emulator) []int {
	var ids []int
	for id := range e.scr.gfx.images {
		if id > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// placed returns the bounds of the placements on the screen.
func placed(e *Emulator) []string {
	var got []string
	for _, im := range e.Images() {
		got = append(got, im.Bounds.String())
	}
	slices.Sort(got)
	return got
}

// putAt puts a stored image with the control data ctrl at a position.
func putAt(t *testing.T, e *Emulator, x, y int, ctrl string) {
	t.Helper()
	e.WriteString(fmt.Sprintf("\x1b[%d;%dH", y+1, x+1))
	send(t, e, "\x1b_Ga=p,C=1,"+ctrl+"\x1b\\")
}

func TestGraphicsDelete(t *testing.T) {
	// Four 1x1 cell placements: A and B of image 1 at (0,0) and (5,0), C of
	// image 2 at (5,3) and D of image 3 at (2,3) with z=-1. Image 4 has no
	// placements.
	const A, B, C, D = "(0,0)-(1,1)", "(5,0)-(6,1)", "(5,3)-(6,4)", "(2,3)-(3,4)"
	tests := []struct {
		name  string
		ctrl  string
		cur   image.Point // the cursor position
		left  []string    // the placements left
		freed []int       // the images freed by the upper case
	}{
		{"all", "d=a", image.Pt(0, 0), nil, []int{1, 2, 3}},
		{"id", "d=i,i=1", image.Pt(0, 0), []string{C, D}, []int{1}},
		{"id and placement", "d=i,i=1,p=2", image.Pt(0, 0), []string{A, C, D}, nil},
		{"id of an image without placements", "d=i,i=4", image.Pt(0, 0), []string{A, B, C, D}, []int{4}},
		{"unknown id", "d=i,i=9", image.Pt(0, 0), []string{A, B, C, D}, nil},
		{"range", "d=r,x=2,y=3", image.Pt(0, 0), []string{A, B}, []int{2, 3}},
		{"range with unplaced images", "d=r,x=3,y=4", image.Pt(0, 0), []string{A, B, C}, []int{3, 4}},
		{"cursor", "d=c", image.Pt(5, 3), []string{A, B, D}, []int{2}},
		{"cursor misses", "d=c", image.Pt(6, 3), []string{A, B, C, D}, nil},
		{"cell", "d=p,x=6,y=1", image.Pt(0, 0), []string{A, C, D}, nil},
		{"cell of the screen's end", "d=p,x=1,y=1", image.Pt(9, 9), []string{B, C, D}, nil},
		{"cell and z", "d=q,x=3,y=4,z=-1", image.Pt(0, 0), []string{A, B, C}, []int{3}},
		{"cell and another z", "d=q,x=3,y=4,z=0", image.Pt(0, 0), []string{A, B, C, D}, nil},
		{"column", "d=x,x=6", image.Pt(0, 0), []string{A, D}, []int{2}},
		{"row", "d=y,y=4", image.Pt(0, 0), []string{A, B}, []int{2, 3}},
		{"z", "d=z,z=-1", image.Pt(0, 0), []string{A, B, C}, []int{3}},
		{"z of text", "d=z,z=0", image.Pt(0, 0), []string{D}, []int{1, 2}},
		{"unknown", "d=k", image.Pt(0, 0), []string{A, B, C, D}, nil},
	}
	for _, tt := range tests {
		for _, upper := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/upper=%v", tt.name, upper), func(t *testing.T) {
				e := newTestTerminal(t, 10, 10)
				for i := 1; i <= 4; i++ {
					send(t, e, gfx(fmt.Sprintf("a=t,i=%d,f=24,s=1,v=1", i), pixels(1, 1, 1, 2, 3)[:3]))
				}
				putAt(t, e, 0, 0, "i=1,p=1")
				putAt(t, e, 5, 0, "i=1,p=2")
				putAt(t, e, 5, 3, "i=2")
				putAt(t, e, 2, 3, "i=3,z=-1")

				ctrl := tt.ctrl
				if upper {
					ctrl = strings.Replace(ctrl, ctrl[2:3], strings.ToUpper(ctrl[2:3]), 1)
				}
				e.WriteString(fmt.Sprintf("\x1b[%d;%dH", tt.cur.Y+1, tt.cur.X+1))
				if got := send(t, e, "\x1b_Ga=d,"+ctrl+"\x1b\\"); got != "" {
					t.Fatalf("unexpected reply %q", got)
				}
				slices.Sort(tt.left)
				if got := placed(e); !slices.Equal(got, tt.left) {
					t.Errorf("placements: got %v, want %v", got, tt.left)
				}
				var want []int
				for id := 1; id <= 4; id++ {
					if !upper || !slices.Contains(tt.freed, id) {
						want = append(want, id)
					}
				}
				if got := storedImages(e); !slices.Equal(got, want) {
					t.Errorf("images: got %v, want %v", got, want)
				}
			})
		}
	}
}

func TestGraphicsDeleteByNumber(t *testing.T) {
	tests := []struct {
		name string
		ctrl string
		left int
		ids  []int
	}{
		{"placements", "d=n,I=5", 1, []int{1, 2}},
		{"one placement", "d=n,I=5,p=1", 2, []int{1, 2}},
		{"and the image", "d=N,I=5", 1, []int{1}},
		{"unknown", "d=N,I=6", 3, []int{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 10)
			send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
			send(t, e, gfx("a=t,I=5,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
			putAt(t, e, 0, 0, "i=1")
			putAt(t, e, 1, 0, "i=2,p=1")
			putAt(t, e, 2, 0, "i=2,p=2")
			send(t, e, "\x1b_Ga=d,"+tt.ctrl+"\x1b\\")
			if got := len(e.Images()); got != tt.left {
				t.Errorf("got %d placements, want %d", got, tt.left)
			}
			if got := storedImages(e); !slices.Equal(got, tt.ids) {
				t.Errorf("images: got %v, want %v", got, tt.ids)
			}
		})
	}
}

func TestGraphicsDeleteUnplacedWithoutID(t *testing.T) {
	e := newTestTerminal(t, 10, 10)
	send(t, e, gfx("a=T,s=1,v=1,f=24", pixels(1, 1, 1, 2, 3)[:3]))
	send(t, e, "\x1b_Ga=d\x1b\\")
	if n := len(e.scr.gfx.images); n != 0 {
		t.Fatalf("an image without an id is left with %d images", n)
	}
}

// TestGraphicsScroll tests the placements when lines scroll. The image is one
// cell large, unless the placement says otherwise.
func TestGraphicsScroll(t *testing.T) {
	const (
		w, h  = 10, 6
		below = "\x1b[6;1H"
	)
	tests := []struct {
		name  string
		setup string   // sets the margins, run before the placements
		puts  []string // each is a position, x;y, and control data
		input string
		want  []string
	}{
		{"line feed", "", []string{"0;2;i=1"}, below + "\n", []string{"(0,1)-(1,2)"}},
		{"line feed in the middle", "", []string{"0;2;i=1"}, "\x1b[3;1H\n", []string{"(0,2)-(1,3)"}},
		{"index", "", []string{"0;2;i=1"}, below + "\x1bD", []string{"(0,1)-(1,2)"}},
		{"scroll up", "", []string{"0;4;i=1"}, "\x1b[3S", []string{"(0,1)-(1,2)"}},
		{"scroll up drops", "", []string{"0;1;i=1", "0;4;i=1"}, "\x1b[2S", []string{"(0,2)-(1,3)"}},
		{"leaves the screen", "", []string{"0;0;i=1"}, below + "\n", nil},
		{"partly off the screen", "", []string{"0;0;i=1,c=1,r=3"}, below + "\n", []string{"(0,-1)-(1,2)"}},
		{"partly off the screen and back", "", []string{"0;0;i=1,c=1,r=3"}, below + "\n\x1b[1;1H\x1bM", []string{"(0,0)-(1,3)"}},
		{"reverse index", "", []string{"0;2;i=1"}, "\x1b[1;1H\x1bM", []string{"(0,3)-(1,4)"}},
		{"scroll down", "", []string{"0;2;i=1"}, "\x1b[2T", []string{"(0,4)-(1,5)"}},
		{"scroll down drops", "", []string{"0;4;i=1"}, "\x1b[2T", nil},
		{"insert line", "", []string{"0;3;i=1"}, "\x1b[3;1H\x1b[2L", []string{"(0,5)-(1,6)"}},
		{"insert line pushes off", "", []string{"0;5;i=1"}, "\x1b[1;1H\x1b[L", nil},
		{"insert line below the placement", "", []string{"0;1;i=1"}, "\x1b[3;1H\x1b[L", []string{"(0,1)-(1,2)"}},
		{"delete line", "", []string{"0;4;i=1"}, "\x1b[2;1H\x1b[2M", []string{"(0,2)-(1,3)"}},
		{"delete line drops", "", []string{"0;2;i=1"}, "\x1b[2;1H\x1b[3M", nil},
		{"delete line above the placement", "", []string{"0;1;i=1"}, "\x1b[3;1H\x1b[M", []string{"(0,1)-(1,2)"}},

		{"margins: line feed", "\x1b[2;4r", []string{"0;3;i=1"}, "\x1b[4;1H\n", []string{"(0,2)-(1,3)"}},
		{"margins: above the region", "\x1b[2;4r", []string{"0;0;i=1"}, "\x1b[4;1H\n", []string{"(0,0)-(1,1)"}},
		{"margins: below the region", "\x1b[2;4r", []string{"0;5;i=1"}, "\x1b[4;1H\n", []string{"(0,5)-(1,6)"}},
		{"margins: leaves the region", "\x1b[2;4r", []string{"0;1;i=1"}, "\x1b[4;1H\n", nil},
		{"margins: cut at the top", "\x1b[2;4r", []string{"0;1;i=1,c=1,r=3"}, "\x1b[4;1H\n", []string{"(0,1)-(1,3)"}},
		{"margins: cut at the bottom", "\x1b[2;4r", []string{"0;1;i=1,c=1,r=3"}, "\x1b[2;1H\x1bM", []string{"(0,2)-(1,4)"}},
		{"margins: straddling the top stays", "\x1b[2;4r", []string{"0;0;i=1,c=1,r=3"}, "\x1b[4;1H\n", []string{"(0,0)-(1,3)"}},
		{"margins: straddling the bottom stays", "\x1b[2;4r", []string{"0;3;i=1,c=1,r=3"}, "\x1b[4;1H\n", []string{"(0,3)-(1,6)"}},
		{"margins: reverse index", "\x1b[2;4r", []string{"0;2;i=1"}, "\x1b[2;1H\x1bM", []string{"(0,3)-(1,4)"}},
		{"margins: reverse index drops", "\x1b[2;4r", []string{"0;3;i=1"}, "\x1b[2;1H\x1bM", nil},
		{"margins: scroll up", "\x1b[2;4r", []string{"0;3;i=1"}, "\x1b[S", []string{"(0,2)-(1,3)"}},
		{"margins: insert line", "\x1b[2;4r", []string{"0;2;i=1"}, "\x1b[2;1H\x1b[L", []string{"(0,3)-(1,4)"}},
		{"margins: insert line drops", "\x1b[2;4r", []string{"0;3;i=1"}, "\x1b[2;1H\x1b[L", nil},
		{"margins: insert line below the cursor only", "\x1b[2;4r", []string{"0;2;i=1"}, "\x1b[4;1H\x1b[L", []string{"(0,2)-(1,3)"}},
		{"margins: delete line", "\x1b[2;4r", []string{"0;3;i=1"}, "\x1b[2;1H\x1b[M", []string{"(0,2)-(1,3)"}},
		{"margins: delete line drops", "\x1b[2;4r", []string{"0;1;i=1"}, "\x1b[2;1H\x1b[M", nil},

		{"column margins: inside", "\x1b[?69h\x1b[2;4r\x1b[2;5s", []string{"2;3;i=1"}, "\x1b[4;2H\n", []string{"(2,2)-(3,3)"}},
		{"column margins: outside", "\x1b[?69h\x1b[2;4r\x1b[2;5s", []string{"0;3;i=1"}, "\x1b[4;2H\n", []string{"(0,3)-(1,4)"}},
		{"column margins: partly outside", "\x1b[?69h\x1b[2;4r\x1b[2;5s", []string{"4;3;i=1,c=3,r=1"}, "\x1b[4;2H\n", []string{"(4,3)-(7,4)"}},
		{"column margins: full height", "\x1b[?69h\x1b[2;5s", []string{"2;3;i=1", "0;3;i=1"}, "\x1b[6;2H\n", []string{"(0,3)-(1,4)", "(2,2)-(3,3)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, w, h)
			send(t, e, gfx("a=t,i=1,f=24,s=10,v=20", pixels(10, 20, 1, 2, 3)[:600]))
			e.WriteString(tt.setup)
			for _, put := range tt.puts {
				var x, y int
				var ctrl string
				if _, err := fmt.Sscanf(strings.Replace(put, ";", " ", 2), "%d %d %s", &x, &y, &ctrl); err != nil {
					t.Fatal(err)
				}
				putAt(t, e, x, y, ctrl)
			}
			e.WriteString(tt.input)
			if got := placed(e); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGraphicsScrollCutsSource(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		bounds image.Rectangle
		source image.Rectangle
	}{
		{"top", "\x1b[4;1H\n", image.Rect(0, 1, 1, 3), image.Rect(0, 20, 10, 60)},
		{"bottom", "\x1b[2;1H\x1bM", image.Rect(0, 2, 1, 4), image.Rect(0, 0, 10, 40)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			send(t, e, gfx("a=t,i=1,f=24,s=10,v=60", pixels(10, 60, 1, 2, 3)[:1800]))
			e.WriteString("\x1b[2;4r")
			putAt(t, e, 0, 1, "i=1")
			e.WriteString(tt.input)
			images := e.Images()
			if len(images) != 1 || images[0].Bounds != tt.bounds || images[0].Source != tt.source {
				t.Fatalf("got %+v, want %v of %v", images, tt.bounds, tt.source)
			}
		})
	}
}

func TestGraphicsClear(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int // the placements left
	}{
		{"erase below", "\x1b[1;1H\x1b[J", 1},
		{"erase above", "\x1b[6;1H\x1b[1J", 1},
		{"erase line", "\x1b[2K", 1},
		{"erase screen", "\x1b[2J", 0},
		{"erase saved lines", "\x1b[3J", 1},
		{"soft reset", "\x1b[!p", 1},
		{"reset", "\x1bc", 0},
		{"alternate screen", "\x1b[?1049h", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			send(t, e, gfx("a=T,i=1,f=24,s=1,v=1,C=1", pixels(1, 1, 1, 2, 3)[:3]))
			e.WriteString(tt.input)
			if tt.name == "alternate screen" {
				e.WriteString("\x1b[?1049l")
			}
			if got := len(e.Images()); got != tt.want {
				t.Errorf("got %d placements, want %d", got, tt.want)
			}
			if tt.want == 0 {
				if got := storedImages(e); got != nil {
					t.Errorf("image %v was not freed", got)
				}
			}
		})
	}
}

func TestGraphicsClearTransfer(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString("\x1b_Ga=T,i=1,f=24,s=1,v=1,m=1;AQID\x1b\\\x1bc")
	send(t, e, gfx("a=T,i=2,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
	if got := storedImages(e); !slices.Equal(got, []int{2}) {
		t.Fatalf("got %v", got)
	}
}

func TestGraphicsAlternateScreen(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	send(t, e, gfx("a=T,i=1,f=24,s=1,v=1,C=1", rgb))
	e.WriteString("\x1b[?1049h")
	if n := len(e.Images()); n != 0 {
		t.Fatalf("the alternate screen has %d placements", n)
	}
	if got := send(t, e, "\x1b_Ga=p,i=1\x1b\\"); !strings.Contains(got, "ENOENT") {
		t.Fatalf("the alternate screen has the image of the main one: %q", got)
	}
	send(t, e, gfx("a=T,i=2,f=24,s=1,v=1,z=7,C=1", rgb))
	if images := e.Images(); len(images) != 1 || images[0].Z != 7 {
		t.Fatalf("got %+v", images)
	}
	e.WriteString("\x1b[?1049l")
	if images := e.Images(); len(images) != 1 || images[0].Z != 0 {
		t.Fatalf("got %+v", images)
	}
	if got := storedImages(e); !slices.Equal(got, []int{1}) {
		t.Fatalf("got %v", got)
	}
	// The images of the alternate screen go when it is entered again.
	e.WriteString("\x1b[?1049h")
	if n := len(e.Images()); n != 0 {
		t.Fatalf("the alternate screen has %d placements", n)
	}
}

func TestGraphicsQuota(t *testing.T) {
	// An image of 2x2 pixels uses 16 bytes.
	defer func(n int) { maxImageStorage = n }(maxImageStorage)
	maxImageStorage = 40
	e := newTestTerminal(t, 10, 6)
	add := func(id int, put bool) {
		ctrl := fmt.Sprintf("a=t,i=%d,f=24,s=2,v=2", id)
		if put {
			ctrl = fmt.Sprintf("a=T,C=1,i=%d,f=24,s=2,v=2", id)
		}
		send(t, e, gfx(ctrl, pixels(2, 2, 1, 2, 3)[:12]))
	}
	check := func(want ...int) {
		t.Helper()
		if got := storedImages(e); !slices.Equal(got, want) {
			t.Fatalf("got images %v, want %v", got, want)
		}
	}
	add(1, true)
	add(2, false)
	check(1, 2)
	// The oldest image without placements goes first.
	add(3, false)
	check(1, 3)
	add(4, false)
	check(1, 4)
	if n := len(e.Images()); n != 1 {
		t.Fatalf("got %d placements", n)
	}
}

func TestGraphicsQuotaPlaced(t *testing.T) {
	defer func(n int) { maxImageStorage = n }(maxImageStorage)
	maxImageStorage = 40
	e := newTestTerminal(t, 10, 6)
	for id := 1; id <= 3; id++ {
		send(t, e, gfx(fmt.Sprintf("a=T,C=1,i=%d,f=24,s=2,v=2", id), pixels(2, 2, 1, 2, 3)[:12]))
	}
	// All the images are placed, so the oldest goes with its placements.
	if got := storedImages(e); !slices.Equal(got, []int{2, 3}) {
		t.Fatalf("got %v", got)
	}
	if n := len(e.Images()); n != 2 {
		t.Fatalf("got %d placements", n)
	}
}

func TestGraphicsQuotaReplace(t *testing.T) {
	defer func(n int) { maxImageStorage = n }(maxImageStorage)
	maxImageStorage = 40
	e := newTestTerminal(t, 10, 6)
	for range 5 {
		send(t, e, gfx("a=t,i=1,f=24,s=2,v=2", pixels(2, 2, 1, 2, 3)[:12]))
	}
	if e.scr.gfx.used != 16 {
		t.Fatalf("used %d bytes", e.scr.gfx.used)
	}
}

func TestGraphicsTransferLimit(t *testing.T) {
	defer func(n int) { maxTransfer = n }(maxTransfer)
	maxTransfer = 16
	e := newTestTerminal(t, 10, 6)
	b64 := base64.StdEncoding.EncodeToString(pixels(2, 2, 1, 2, 3)[:12]) // 12 bytes
	chunk := func(ctrl string) string { return "\x1b_G" + ctrl + ";" + b64 + "\x1b\\" }
	got := send(t, e, chunk("a=T,i=1,f=24,s=2,v=2,m=1")+chunk("m=1")+chunk("m=1"))
	if want := gfxReply("i=1;EFBIG:Too much data"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if e.upload != nil {
		t.Fatal("the transfer was not dropped")
	}
	// The next transfer is not affected.
	if got := send(t, e, gfx("a=T,i=2,f=24,s=2,v=2", pixels(2, 2, 1, 2, 3)[:12])); got != gfxReply("i=2;OK") {
		t.Fatalf("got %q", got)
	}
}

func TestGraphicsImageLimits(t *testing.T) {
	tests := []struct {
		name string
		ctrl string
		want string
	}{
		{"largest", "s=10000,v=1", gfxReply("i=1;ENODATA:Insufficient image data: 3 < 30000")},
		{"too wide", "s=10001,v=1", gfxReply("i=1;EINVAL:Image too large, width or height greater than 10000")},
		{"too high", "s=1,v=10001", gfxReply("i=1;EINVAL:Image too large, width or height greater than 10000")},
		{"does not fit the storage", "s=10000,v=9000", gfxReply("i=1;ENOSPC:Failed to store image data in cache")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			got := send(t, e, gfx("a=T,i=1,f=24,"+tt.ctrl, pixels(1, 1, 1, 2, 3)[:3]))
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGraphicsInflateLimit(t *testing.T) {
	// 100 MiB of zeros are 100 KiB when deflated.
	big := deflate(t, make([]byte, 100<<20))
	e := newTestTerminal(t, 10, 6)
	got := send(t, e, gfx("a=t,i=1,f=24,s=2,v=2,o=z", big))
	if want := gfxReply("i=1;EINVAL:Image data size post inflation does not match expected size"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// The images move with their lines as the resize moves lines to the scrollback
// and back, like in kitty. The ones that leave the screen are dropped.
func TestGraphicsResize(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	send(t, e, gfx("a=t,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
	putAt(t, e, 2, 1, "i=1")
	putAt(t, e, 2, 5, "i=1")
	e.Resize(10, 3)
	if got := placed(e); !slices.Equal(got, []string{"(2,2)-(3,3)"}) {
		t.Fatalf("shorter: got %v", got)
	}
	e.Resize(10, 6)
	if got := placed(e); !slices.Equal(got, []string{"(2,5)-(3,6)"}) {
		t.Fatalf("taller: got %v", got)
	}
}

func TestSafeEmulatorImages(t *testing.T) {
	e := NewSafeEmulator(10, 6)
	defer e.Close()
	go func() {
		e.WriteString(gfx("a=T,i=1,f=24,s=1,v=1", pixels(1, 1, 1, 2, 3)[:3]))
	}()
	readInputs(t, e.Emulator, 1)
	if n := len(e.Images()); n != 1 {
		t.Fatalf("got %d placements", n)
	}
}

func TestGraphicsHugeValues(t *testing.T) {
	const huge = "2147483647"
	for _, ctrl := range []string{
		"c=" + huge + ",r=" + huge,
		"r=" + huge,
		"c=" + huge,
		"X=" + huge + ",Y=" + huge,
		"r=" + huge + ",X=" + huge,
		"c=" + huge + ",x=" + huge + ",w=" + huge,
		"x=" + huge + ",y=" + huge + ",w=" + huge + ",h=" + huge,
		"x=1,y=1,w=" + huge + ",h=" + huge,
		"r=100000000",
		"c=100000000,Y=" + huge,
	} {
		t.Run(ctrl, func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			e.SetCellSize(1000, 1000)
			e.WriteString(gfx("a=t,f=24,s=10000,v=2,i=1,q=2", pixels(10000, 2, 1, 2, 3)))
			e.WriteString("\x1b[5;20r\x1b[10;1H\x1b_Ga=p,i=1,q=2," + ctrl + "\x1b\\")
			for _, im := range e.Images() {
				if b := im.Bounds; b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > maxCells || b.Dy() > maxCells {
					t.Errorf("bounds %v", b)
				}
				if src := im.Source; src.Empty() || !src.In(im.Image.Bounds()) {
					t.Errorf("source %v", src)
				}
			}
			e.WriteString("\n\n\x1b[3L\x1b[30M\x1b[30S\x1b[30T")
			e.Resize(1, 1)
		})
	}
}

func TestGraphicsPlacementLimit(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	e.WriteString(gfx("a=t,f=24,s=1,v=1,i=1,q=2", pixels(1, 1, 1, 2, 3)[:3]))
	for z := range maxPlacements + 10 {
		e.WriteString(fmt.Sprintf("\x1b_Ga=p,i=1,C=1,z=%d,q=2\x1b\\", z))
	}
	images := e.Images()
	if len(images) != maxPlacements {
		t.Fatalf("got %d placements", len(images))
	}
	if images[0].Z != 10 {
		t.Fatalf("the oldest placements are not the ones dropped: %d", images[0].Z)
	}
	if got := e.scr.gfx.images[1].refs; got != maxPlacements {
		t.Fatalf("image has %d refs", got)
	}
	e.WriteString("\x1b_Ga=d,d=I,i=1,q=2\x1b\\")
	if len(e.Images()) != 0 || len(e.scr.gfx.images) != 0 {
		t.Fatal("deleting the image left something behind")
	}
}

func TestGraphicsImageLimit(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	e.WriteString(gfx("a=T,i=1,f=24,s=1,v=1,C=1,q=2", rgb))
	for id := 2; id <= maxImages+10; id++ {
		e.WriteString(gfx(fmt.Sprintf("a=t,i=%d,f=24,s=1,v=1,q=2", id), rgb))
	}
	ids := storedImages(e)
	if len(ids) != maxImages {
		t.Fatalf("got %d images", len(ids))
	}
	// The image with a placement stays, and the oldest of the others go.
	if ids[0] != 1 || ids[1] != 12 {
		t.Fatalf("got images %v...", ids[:3])
	}
}

func TestGraphicsTrimsImagesWithoutID(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	rgb := pixels(1, 1, 1, 2, 3)[:3]
	e.WriteString(gfx("a=t,I=5,f=24,s=1,v=1,q=2", rgb))
	e.WriteString(gfx("a=T,f=24,s=1,v=1,C=1,q=2", rgb))
	for range 100 {
		e.WriteString(gfx("a=t,f=24,s=1,v=1,q=2", rgb))
	}
	// The image of number 5 and the one with a placement are kept, and one
	// image without either, as it was the last.
	if got := len(e.scr.gfx.images); got != 3 {
		t.Fatalf("got %d images", got)
	}
	// Deleting the placement frees the image of it, as it has no id.
	e.WriteString("\x1b_Ga=d,d=a,q=2\x1b\\")
	if got := len(e.scr.gfx.images); got != 2 {
		t.Fatalf("got %d images", got)
	}
}

func TestGraphicsBase64Padding(t *testing.T) {
	rgba := []byte{1, 2, 3, 4}
	b64 := base64.StdEncoding.EncodeToString(rgba) // AQIDBA==
	tests := []struct {
		name  string
		input string
	}{
		{"padded", "\x1b_Ga=t,f=32,s=1,v=1,i=8;" + b64 + "\x1b\\"},
		{"unpadded", "\x1b_Ga=t,f=32,s=1,v=1,i=8;" + strings.TrimRight(b64, "=") + "\x1b\\"},
		{"chunked", "\x1b_Ga=t,f=32,s=1,v=1,i=8,m=1;AQID\x1b\\\x1b_Gm=0;BA\x1b\\"},
		{"chunked and padded", "\x1b_Ga=t,f=32,s=1,v=1,i=8,m=1;AQID\x1b\\\x1b_Gm=0;BA==\x1b\\"},
		{"padded in the middle", "\x1b_Ga=t,f=32,s=1,v=1,i=8;AQ==IDBA\x1b\\"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			want := gfxReply("i=8;OK")
			if tt.name == "padded in the middle" {
				want = gfxReply("i=8;EINVAL:Failed to decode base64 data")
			}
			if got := send(t, e, tt.input); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestGraphicsCursorBelowMargins(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  image.Point
	}{
		{"ends below the region", "\x1b[1;10r\x1b[9;1H\x1b_Ga=p,i=1,r=3,c=1,q=2\x1b\\", image.Pt(1, 10)},
		{"ends in the region", "\x1b[1;10r\x1b[8;1H\x1b_Ga=p,i=1,r=3,c=1,q=2\x1b\\", image.Pt(1, 9)},
		{"starts below the region", "\x1b[1;10r\x1b[15;1H\x1b_Ga=p,i=1,r=3,c=1,q=2\x1b\\", image.Pt(1, 16)},
		{"ends at the screen's end", "\x1b[1;10r\x1b[23;1H\x1b_Ga=p,i=1,r=5,c=1,q=2\x1b\\", image.Pt(1, 23)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			e.WriteString(gfx("a=t,f=24,s=1,v=1,i=1,q=2", pixels(1, 1, 1, 2, 3)[:3]))
			e.WriteString(tt.input)
			if got := e.CursorPosition(); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGraphicsPNG16Bit(t *testing.T) {
	defer func(n int) { maxImageStorage = n }(maxImageStorage)
	maxImageStorage = 60000 // 100x100 pixels are 40000 bytes, or 80000 in 16 bits
	tests := []struct {
		name string
		img  image.Image
		want string
	}{
		{"8 bit", image.NewNRGBA(image.Rect(0, 0, 100, 100)), gfxReply("i=1;OK")},
		{"16 bit", image.NewNRGBA64(image.Rect(0, 0, 100, 100)), gfxReply("i=1;ENOSPC:Failed to store image data in cache")},
		{"16 bit gray", image.NewGray16(image.Rect(0, 0, 100, 100)), gfxReply("i=1;ENOSPC:Failed to store image data in cache")},
		{"16 bit premultiplied", image.NewRGBA64(image.Rect(0, 0, 100, 100)), gfxReply("i=1;ENOSPC:Failed to store image data in cache")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 10, 6)
			if got := send(t, e, gfx("a=t,f=100,i=1", encodePNG(t, tt.img))); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGraphicsQuotaCountsCapacity(t *testing.T) {
	e := newTestTerminal(t, 10, 6)
	b64 := base64.StdEncoding.EncodeToString(pixels(10, 10, 1, 2, 3, 4)) // 400 bytes
	var input strings.Builder
	input.WriteString("\x1b_Ga=t,f=32,s=10,v=10,i=1,m=1;" + b64[:12] + "\x1b\\")
	for rest := b64[12:]; rest != ""; {
		n := min(len(rest), 12)
		fmt.Fprintf(&input, "\x1b_Gm=%d;%s\x1b\\", map[bool]int{true: 0, false: 1}[n == len(rest)], rest[:n])
		rest = rest[n:]
	}
	send(t, e, input.String())
	pix := e.scr.gfx.images[1].img.(*image.NRGBA).Pix //nolint:forcetypeassert
	if len(pix) == cap(pix) {
		t.Fatal("the test needs a buffer with spare capacity")
	}
	if e.scr.gfx.used != cap(pix) {
		t.Fatalf("used %d bytes, the image holds %d", e.scr.gfx.used, cap(pix))
	}
}
