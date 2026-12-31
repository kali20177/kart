package waveformui_test

import (
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/waveformui"
)

// TestAppDriverDrivesTheWaveformPage exercises the real page through
// app.Driver directly: snapshot hit testing, painted hit bounds, pointer
// press/move/release and scroll, without the headless.Session wrapper.
func TestAppDriverDrivesTheWaveformPage(t *testing.T) {
	proto := waveformui.New()
	driver, err := vivaapp.NewDriver(waveformui.NewConfig(proto), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	hitRect := func(label string) gfx.Rect {
		t.Helper()
		for _, h := range driver.Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return h.Bounds
			}
		}
		t.Fatalf("no hit labelled %q in the painted frame", label)
		return gfx.Rect{}
	}
	hasHit := func(label string) bool {
		for _, h := range driver.Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return true
			}
		}
		return false
	}
	click := func(label string) {
		t.Helper()
		b := hitRect(label)
		if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		for i := 0; i < 2; i++ {
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Empty state: buttons are painted, the chart control is absent.
	for _, label := range []string{"暂停回看", "清空波形", "载入演示数据", "追加数据"} {
		hitRect(label)
	}
	if hasHit("波形图") {
		t.Fatal("波形图 hit present before any data")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	// Feed data directly through the page's command seam, then paint.
	ingestDemo(t, proto, 12000)
	for i := 0; i < 2; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	chart := hitRect("波形图")
	if chart.Width < 200 || chart.Height < 200 {
		t.Fatalf("chart hit bounds too small: %+v", chart)
	}
	plot := proto.PlotRect()
	if plot.Width < 100 || plot.Height < 100 {
		t.Fatalf("plot rect after driver paint: %+v", plot)
	}
	for _, label := range []string{"通道 Sin", "通道 Cos", "通道 Pressure"} {
		hitRect(label)
	}

	// Raw scroll zooms the live view.
	before := proto.View()
	if err := driver.Scroll(gfx.ScrollEvent{X: plot.X + plot.Width/2, Y: plot.Y + plot.Height/2, DeltaY: -200}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if v := proto.View(); !v.Zoomed || v.Size >= before.Size || v.Offset != 0 {
		t.Fatalf("driver scroll zoom view=%+v, before=%+v", v, before)
	}
	if !hasHit("重置缩放") {
		t.Fatal("重置缩放 hit missing after zoom")
	}

	// Click pause, then raw press/move/release pans the paused window.
	click("暂停回看")
	if !proto.View().Paused {
		t.Fatal("clicking 暂停回看 did not pause")
	}
	cx, cy := plot.X+plot.Width/2, plot.Y+plot.Height/2
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(cx+40, cy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(cx+80, cy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(cx+80, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if proto.View().Offset <= 0 {
		t.Fatalf("driver drag did not pan the paused window: %+v", proto.View())
	}

	// Click a channel checkbox to hide it.
	click("通道 Cos")
	if proto.ChannelVisible(1) {
		t.Fatal("clicking 通道 Cos did not hide channel 1")
	}

	// Resume via the painted button, then clear through the toolbar.
	click("恢复实时")
	if proto.View().Paused || proto.View().Offset != 0 {
		t.Fatalf("resume through driver left view=%+v", proto.View())
	}
	click("清空波形")
	if proto.Buffer().Len() != 0 || hasHit("波形图") {
		t.Fatalf("clear through driver left len=%d chartHit=%v", proto.Buffer().Len(), hasHit("波形图"))
	}
	if !hasHit("暂停回看") {
		t.Fatal("暂停回看 hit missing after clear")
	}
}
