//go:build !race

package waveformui_test

import (
	"runtime"
	"sort"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"

	"github.com/kali20177/kart/native/internal/waveform"
	"github.com/kali20177/kart/native/internal/waveformui"
)

type paintStats struct {
	frames     int
	mean       time.Duration
	p50        time.Duration
	p95        time.Duration
	max        time.Duration
	bytesPer   uint64
	allocsPer  uint64
	totalAlloc uint64
}

func measureDriverPaint(t *testing.T, proto *waveformui.Proto, frames int) paintStats {
	t.Helper()
	driver, err := vivaapp.NewDriver(waveformui.NewConfig(proto), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	samples := make([]time.Duration, 0, frames)
	start := time.Now()
	for i := 0; i < frames; i++ {
		f := time.Now()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		samples = append(samples, time.Since(f))
	}
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	stats := paintStats{
		frames:     frames,
		mean:       elapsed / time.Duration(frames),
		p50:        samples[frames*50/100],
		p95:        samples[frames*95/100],
		max:        samples[frames-1],
		bytesPer:   (after.TotalAlloc - before.TotalAlloc) / uint64(frames),
		allocsPer:  (after.Mallocs - before.Mallocs) / uint64(frames),
		totalAlloc: after.TotalAlloc - before.TotalAlloc,
	}
	return stats
}

// TestMeasureDriverPaint measures a full-page repaint through the Viva app
// driver (page declaration + layout + canvas recording, without GPU raster):
// once with a full 200000-point ring and the default 5000-sample window, once
// with a small 5000-point ring as a baseline, and once with the 200000-sample
// span visible (worst case). It records bytes and objects allocated per frame.
func TestMeasureDriverPaint(t *testing.T) {
	const frames = 60

	// Full 200k ring, default 5000-sample window.
	protoFull := waveformui.New()
	ingestDemo(t, protoFull, waveform.DefaultMaxHistoryPoints)
	if protoFull.Buffer().Len() != 200000 {
		t.Fatalf("precondition ring len=%d", protoFull.Buffer().Len())
	}
	full := measureDriverPaint(t, protoFull, frames)
	t.Logf("driver.Paint 200k ring / 5000-window: frames=%d mean=%v p50=%v p95=%v max=%v bytes/frame=%d allocs/frame=%d",
		full.frames, full.mean.Round(time.Microsecond), full.p50.Round(time.Microsecond), full.p95.Round(time.Microsecond), full.max.Round(time.Microsecond), full.bytesPer, full.allocsPer)

	// Small 5000-point ring baseline: per-frame allocations must not scale
	// with the ring's history size.
	protoSmall := waveformui.New()
	ingestDemo(t, protoSmall, 5000)
	small := measureDriverPaint(t, protoSmall, frames)
	t.Logf("driver.Paint 5000 ring / 5000-window: frames=%d mean=%v p50=%v p95=%v max=%v bytes/frame=%d allocs/frame=%d",
		small.frames, small.mean.Round(time.Microsecond), small.p50.Round(time.Microsecond), small.p95.Round(time.Microsecond), small.max.Round(time.Microsecond), small.bytesPer, small.allocsPer)
	if full.bytesPer > 256*1024 {
		t.Fatalf("200k-ring frame allocated %d bytes; expected only small page text/path overhead", full.bytesPer)
	}
	if full.bytesPer > small.bytesPer+32*1024 {
		t.Fatalf("per-frame bytes grew with ring history: 200k=%d vs 5000=%d", full.bytesPer, small.bytesPer)
	}
	if full.p95 > 16*time.Millisecond {
		t.Fatalf("200k-ring p95 frame time %v exceeds the 16.6ms 60Hz budget", full.p95)
	}

	// Worst case: the entire 200000-point ring visible at once.
	protoFull.SetMaxPoints(waveform.DefaultMaxHistoryPoints)
	span := measureDriverPaint(t, protoFull, 30)
	t.Logf("driver.Paint full 200k-sample span: frames=%d mean=%v p50=%v p95=%v max=%v bytes/frame=%d allocs/frame=%d",
		span.frames, span.mean.Round(time.Microsecond), span.p50.Round(time.Microsecond), span.p95.Round(time.Microsecond), span.max.Round(time.Microsecond), span.bytesPer, span.allocsPer)
	if span.bytesPer > 256*1024 {
		t.Fatalf("full-span frame allocated %d bytes; expected small page overhead", span.bytesPer)
	}
	if span.p95 > 16*time.Millisecond {
		t.Fatalf("full 200k-span p95 frame time %v exceeds the 16.6ms 60Hz budget", span.p95)
	}
}

// TestDemoLoadFirstFrameBudget locks in the fix for the 200k demo-load stall.
// Clicking the "载入演示数据" button used to generate and parse 200000 text
// lines on the window thread before the next frame could paint, so the first
// frame after the click took ~140 ms of CPU work. This measures the same
// click-to-first-chart-frame path through app.Driver (page declaration, layout,
// canvas recording and the demo data load, without GPU present).
func TestDemoLoadFirstFrameBudget(t *testing.T) {
	proto := waveformui.New()
	driver, err := vivaapp.NewDriver(waveformui.NewConfig(proto), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	var bx, by, bw, bh float32
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "载入演示数据" && !hit.IsLabel {
			bx, by, bw, bh = hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height
			break
		}
	}
	if bw == 0 || bh == 0 {
		t.Fatal("demo load button not hit-testable in the painted toolbar")
	}

	// Cold path: no chart frame has been painted yet, so this includes the
	// first chart layout and path tessellation as well as the data load.
	start := time.Now()
	if err := driver.Click(bx+bw/2, by+bh/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	if proto.Buffer().Len() != waveform.DefaultMaxHistoryPoints {
		t.Fatalf("buffer len=%d after demo click, want %d", proto.Buffer().Len(), waveform.DefaultMaxHistoryPoints)
	}
	t.Logf("demo click + first painted chart frame: %v", elapsed.Round(time.Microsecond))
	// The real-window G10 budget is 100 ms input-to-present. Leave headroom
	// for the platform present; the old text round-trip alone was ~134 ms.
	if elapsed > 80*time.Millisecond {
		t.Fatalf("demo click + first frame took %v, want <= 80ms (old text round-trip was ~134ms)", elapsed)
	}
}

// BenchmarkLoadDemoData measures the synthetic 200k-sample demo load itself,
// independent of Viva layout and rendering.
func BenchmarkLoadDemoData(b *testing.B) {
	proto := waveformui.New()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proto.LoadDemoData()
	}
}
