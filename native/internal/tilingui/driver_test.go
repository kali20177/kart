package tilingui_test

import (
	"math"
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/tiling"
	"github.com/kali20177/kart/native/internal/tilingui"
)

// TestAppDriverDrivesThePrototypePage exercises the real page through
// app.Driver directly (no headless.Session wrapper): snapshot hit testing,
// pointer press/move/release and clicks by painted control bounds.
func TestAppDriverDrivesThePrototypePage(t *testing.T) {
	proto := tilingui.New("")
	driver, err := vivaapp.NewDriver(tilingui.NewConfig(proto), nil)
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

	// Three blocks and two focusable dividers are painted.
	for _, label := range []string{"消息内容", "波形内容", "终端内容", "关闭消息", "关闭波形", "关闭终端",
		"调整消息与右侧分区的大小", "调整波形与终端的大小"} {
		hitRect(label)
	}

	// Drag the root divider 80px right through raw pointer events.
	divider := hitRect("调整消息与右侧分区的大小")
	x, y := divider.X+divider.Width/2, divider.Y+divider.Height/2
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+80, y); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(x+80, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	ratio, _ := proto.Layout().SplitRatio("root")
	if want := 0.55 + 80.0/952.0; math.Abs(ratio-want) > 0.001 {
		t.Fatalf("driver-dragged root ratio = %.5f, want %.5f", ratio, want)
	}
	moved := hitRect("调整消息与右侧分区的大小")
	if diff := moved.X - divider.X; diff < 79 || diff > 81 {
		t.Fatalf("driver-dragged divider moved %.2fpx, want 80px", diff)
	}

	// Close waveform by clicking its painted close button, then reopen it from
	// the toolbar's reopen button.
	click("关闭波形")
	if !proto.Layout().IsClosed(tiling.Waveform) {
		t.Fatal("clicking 关闭波形 did not close the view")
	}
	if hasHit("波形内容") || hasHit("关闭波形") {
		t.Fatal("closed waveform is still painted")
	}
	if !hasHit("重开波形") {
		t.Fatal("toolbar reopen button for the hidden view is missing")
	}
	click("重开波形")
	if proto.Layout().IsClosed(tiling.Waveform) {
		t.Fatal("clicking 重开波形 did not reopen the view")
	}
	if !hasHit("波形内容") {
		t.Fatal("reopened waveform is not painted")
	}
	if proto.Layout().Active() != tiling.Waveform {
		t.Fatalf("active after reopening = %q, want waveform", proto.Layout().Active())
	}
}
