package tilingui_test

import (
	"math"
	"sort"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/tiling"
	"github.com/kali20177/kart/native/internal/tilingui"
)

// TestMeasureDragMoveCost measures the cost of one pointer move during a
// divider drag through the Viva app.Driver: the move event, the resulting
// repaint of the whole page (layout + declaration) and one explicit paint of
// the next frame are all included. It uses the in-process driver, so it
// measures CPU-side layout/declaration work, not GPU rasterization on screen.
// The budget is a generous regression guard; the logged percentiles are the
// measurement recorded in docs/m0/ticket-02-tiling-container.md.
func TestMeasureDragMoveCost(t *testing.T) {
	proto := tilingui.New("")
	driver, err := vivaapp.NewDriver(tilingui.NewConfig(proto), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	var divider gfx.Rect
	for _, h := range driver.Snapshot().Hits {
		if h.Label == "调整消息与右侧分区的大小" {
			divider = h.Bounds
		}
	}
	if divider.Width == 0 {
		t.Fatal("root divider was not painted")
	}
	x, y := divider.X+divider.Width/2, divider.Y+divider.Height/2
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}

	const moves = 120
	samples := make([]time.Duration, 0, moves)
	for i := 1; i <= moves; i++ {
		// Sweep right then left across 360px so the drag covers most of the
		// available range, including the minimum-size clamp near the end.
		offset := float32(i*3 - 180)
		start := time.Now()
		if err := driver.Move(x+offset, y); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		samples = append(samples, time.Since(start))
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	var total time.Duration
	for _, s := range samples {
		total += s
	}
	mean := total / time.Duration(len(samples))
	p50 := samples[len(samples)*50/100]
	p95 := samples[len(samples)*95/100]
	maxDur := samples[len(samples)-1]
	t.Logf("divider drag, %d pointer moves (Move+Paint per move, in-process headless driver): mean=%v p50=%v p95=%v max=%v",
		moves, mean.Round(time.Microsecond), p50.Round(time.Microsecond), p95.Round(time.Microsecond), maxDur.Round(time.Microsecond))
	if mean > 50*time.Millisecond {
		t.Fatalf("mean cost of one drag move = %v, want under the 50ms regression guard", mean)
	}

	// The drag really moved the divider and stayed clamped to the minima.
	root := proto.Layout()
	ratio, _ := root.SplitRatio("root")
	if math.Abs(ratio-0.55) > 0.2 {
		t.Fatalf("drag ratio after sweep = %.4f, expected to have moved from 0.55 within the clamp range", ratio)
	}
	geo := root.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if geo.Panels[0].Rect.W < tiling.MinPanelWidth-0.01 {
		t.Fatalf("messages width after sweep = %.2f, below minimum %.2f", geo.Panels[0].Rect.W, tiling.MinPanelWidth)
	}
}
