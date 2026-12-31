//go:build vivahead

package waveformui_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/waveformui"
)

func openProtoRender(t *testing.T, scale int) (*waveformui.Proto, *headless.Session) {
	t.Helper()
	proto := waveformui.New()
	session, err := headless.Open(waveformui.NewConfig(proto), nil, headless.Options{Scale: float64(scale)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return proto, session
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

func decodePNG(t *testing.T, path string) (width, height, colours int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("screenshot %s: %v", path, err)
	}
	if len(data) < 4_000 {
		t.Fatalf("screenshot %s is only %d bytes; expected a painted window", path, len(data))
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s is not a PNG: %v", path, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s cannot be decoded: %v", path, err)
	}
	seen := map[uint32]struct{}{}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y && len(seen) < 64; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			seen[uint32(r)<<16|uint32(g)<<8|uint32(b)^uint32(a)] = struct{}{}
		}
	}
	return config.Width, config.Height, len(seen)
}

func differingPixels(a, b *image.RGBA) int {
	if a.Bounds() != b.Bounds() {
		return -1
	}
	count := 0
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}

type shot struct {
	name  string
	img   *image.RGBA
	paint int
}

func take(t *testing.T, session *headless.Session, name string) shot {
	t.Helper()
	if session.Transitioning() {
		if err := session.Rest(); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	path := artifactPath(t, name)
	if err := session.Screenshot(path); err != nil {
		t.Fatal(err)
	}
	w, h, colours := decodePNG(t, path)
	if w != waveformui.WindowWidth || h != waveformui.WindowHeight {
		t.Fatalf("%s is %dx%d, want %dx%d at scale 1", name, w, h, waveformui.WindowWidth, waveformui.WindowHeight)
	}
	if colours < 8 {
		t.Fatalf("%s has only %d distinct colours; looks blank", name, colours)
	}
	img, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	return shot{name: name, img: img, paint: len(session.Texts())}
}

func TestRenderedWalkthroughSavesEvidence(t *testing.T) {
	// 1. Empty state.
	_, emptySession := openProtoRender(t, 1)
	frame(t, emptySession)
	emptyShot := take(t, emptySession, "01-empty.png")
	if !emptySession.HasText("空数据：尚未收到可解析的采样") {
		t.Fatalf("empty-state text missing; texts=%v", emptySession.Texts())
	}
	if problems := headless.CheckLayout(emptySession.Snapshot()); len(problems) > 0 {
		t.Fatalf("empty layout problems: %+v", problems)
	}

	// 2. Parse-error empty state in marker mode.
	errorProto, errorSession := openProtoRender(t, 1)
	errorProto.SetLinePrefix(">")
	errorProto.Ingest([]byte(">Temp:28.05,mark\nplain log line\n"), demoNow)
	frame(t, errorSession)
	errorShot := take(t, errorSession, "02-parse-error.png")
	if !errorSession.HasText("解析错误：没有可绘制的波形数据") {
		t.Fatalf("parse-error state text missing; texts=%v", errorSession.Texts())
	}
	if !errorSession.HasText("最近被拒：>Temp:28.05,mark") {
		t.Fatalf("parse-error rejected line missing; texts=%v", errorSession.Texts())
	}
	if changed := differingPixels(emptyShot.img, errorShot.img); changed < 1000 {
		t.Fatalf("parse-error state changed only %d pixels from empty", changed)
	}
	if problems := headless.CheckLayout(errorSession.Snapshot()); len(problems) > 0 {
		t.Fatalf("parse-error layout problems: %+v", problems)
	}

	// 3. Main walkthrough: channels + labels, cursor, zoom, hidden channel,
	// paused pan, resume breakpoint, full 200k ring.
	proto, session := openProtoRender(t, 1)
	ingestDemo(t, proto, 12000)
	frame(t, session)
	channelsShot := take(t, session, "03-channels.png")
	if !session.HasText("点数：12000 / 200000  丢弃：0") {
		t.Fatalf("channel state text missing; texts=%v", session.Texts())
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("channel layout problems: %+v", problems)
	}
	plot := proto.PlotRect()
	if plot.Width < 100 || plot.Height < 100 {
		t.Fatalf("plot rect=%+v", plot)
	}

	// Single cursor over a real sample.
	cx, cy := plot.X+plot.Width*0.62, plot.Y+plot.Height*0.4
	if err := session.Move(cx, cy); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	cursor := proto.Cursor()
	if !cursor.Active {
		t.Fatal("cursor did not activate over the plot")
	}
	cursorShot := take(t, session, "04-cursor.png")
	if !session.HasText("游标 ") {
		t.Fatalf("cursor readout text missing; texts=%v", session.Texts())
	}
	if changed := differingPixels(channelsShot.img, cursorShot.img); changed < 100 {
		t.Fatalf("cursor changed only %d pixels; cursor not painted", changed)
	}

	// Wheel zoom in at the pointer.
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: -300}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if !proto.View().Zoomed {
		t.Fatalf("wheel zoom did not zoom: %+v", proto.View())
	}
	zoomShot := take(t, session, "05-zoomed.png")
	if changed := differingPixels(cursorShot.img, zoomShot.img); changed < 500 {
		t.Fatalf("zoom changed only %d pixels", changed)
	}

	// Hide a channel through its legend checkbox.
	clickControl(t, session, "通道 Cos")
	hiddenShot := take(t, session, "06-hidden-channel.png")
	if hidden := proto.HiddenNames(); len(hidden) != 1 || hidden[0] != "Cos" {
		t.Fatalf("hidden names=%v, want [Cos]", hidden)
	}
	if changed := differingPixels(zoomShot.img, hiddenShot.img); changed < 100 {
		t.Fatalf("hiding a channel changed only %d pixels", changed)
	}
	clickControl(t, session, "通道 Cos") // restore

	// Pause and drag-pan the paused window.
	clickControl(t, session, "暂停回看")
	if !proto.View().Paused {
		t.Fatal("pause button did not pause")
	}
	driver := session.Driver()
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(cx+60, cy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(cx+120, cy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(cx+120, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	pausedView := proto.View()
	if !pausedView.Paused || pausedView.Offset <= 0 {
		t.Fatalf("paused drag pan view=%+v", pausedView)
	}
	pausedShot := take(t, session, "07-paused-pan.png")
	if !session.HasText("状态：已暂停（回看中）") {
		t.Fatalf("paused state text missing; texts=%v", session.Texts())
	}
	if changed := differingPixels(hiddenShot.img, pausedShot.img); changed < 500 {
		t.Fatalf("paused pan changed only %d pixels", changed)
	}

	// Resume: the pre-pause sample becomes the dashed breakpoint line; new
	// live samples arrive after it.
	clickControl(t, session, "恢复实时")
	if proto.View().Paused || proto.View().ResumeBreakX <= 0 {
		t.Fatalf("resume view=%+v", proto.View())
	}
	breakX := proto.View().ResumeBreakX
	ingestDemo(t, proto, 300)
	frame(t, session)
	v := proto.View()
	if v.Paused || v.Offset != 0 || v.ResumeBreakX != breakX {
		t.Fatalf("after live ingest view=%+v, want break %v", v, breakX)
	}
	start, _ := v.Window(proto.Buffer().Len())
	startX, _ := proto.Buffer().SampleAt(start, nil)
	endX, _ := proto.Buffer().SampleAt(proto.Buffer().Len()-1, nil)
	if !(breakX >= startX && breakX <= endX) {
		t.Fatalf("break X %v not in visible [%v,%v]", breakX, startX, endX)
	}
	// Reset zoom so the break line is visible in the default window.
	clickControl(t, session, "重置缩放")
	resumeShot := take(t, session, "08-resumed-break.png")
	if changed := differingPixels(pausedShot.img, resumeShot.img); changed < 500 {
		t.Fatalf("resume changed only %d pixels", changed)
	}
	// The breakpoint label is painted on the canvas; Viva's text list includes
	// canvas labels, so it must be present.
	if !session.HasText("恢复断点") {
		t.Fatalf("resume breakpoint label missing from painted texts; texts=%v", session.Texts())
	}

	// 4. Dense full 200000-point ring via the demo button.
	clickControl(t, session, "载入演示数据")
	if proto.Buffer().Len() != 200000 {
		t.Fatalf("demo ring len=%d, want 200000", proto.Buffer().Len())
	}
	if !session.HasText("点数：200000 / 200000  丢弃：0") {
		t.Fatalf("dense state count missing; texts=%v", session.Texts())
	}
	denseShot := take(t, session, "09-dense-200k.png")
	if changed := differingPixels(emptyShot.img, denseShot.img); changed < 20000 {
		t.Fatalf("dense state changed only %d pixels from empty", changed)
	}
	if changed := differingPixels(resumeShot.img, denseShot.img); changed < 2000 {
		t.Fatalf("dense demo changed only %d pixels from test data", changed)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("dense layout problems: %+v", problems)
	}
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
	_ = errorShot
	_ = cursor
}
