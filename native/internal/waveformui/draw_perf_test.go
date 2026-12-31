//go:build !race

package waveformui

import (
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"

	"github.com/kali20177/kart/native/internal/waveform"
)

func fillDemo(p *Proto, total int) {
	for start := 0; start < total; start += 1000 {
		n := 1000
		if start+n > total {
			n = total - start
		}
		var sb strings.Builder
		for i := start; i < start+n; i++ {
			sb.WriteString("Sin:")
			sb.WriteString(ftoa(math.Sin(float64(i)/40.0) * 10))
			sb.WriteString(",Cos:")
			sb.WriteString(ftoa(math.Cos(float64(i)/55.0) * 5))
			sb.WriteString(",Pressure:")
			sb.WriteString(ftoa(1000 + float64(i%97)))
			sb.WriteByte('\n')
		}
		p.Ingest([]byte(sb.String()), 1_710_000_000_000)
	}
}

func ftoa(v float64) string {
	// small fixed formatter to keep demo generation cheap; values here are
	// ordinary floats and the exact format is irrelevant to the benchmark.
	neg := v < 0
	if neg {
		v = -v
	}
	whole := int64(v)
	frac := int64((v - float64(whole)) * 1000)
	b := make([]byte, 0, 12)
	if neg {
		b = append(b, '-')
	}
	b = appendInt(b, whole)
	b = append(b, '.')
	if frac < 100 {
		b = append(b, '0')
	}
	if frac < 10 {
		b = append(b, '0')
	}
	b = appendInt(b, frac)
	return string(b)
}

func appendInt(b []byte, v int64) []byte {
	if v == 0 {
		return append(b, '0')
	}
	var tmp [20]byte
	i := len(tmp)
	for v > 0 {
		i--
		tmp[i] = byte('0' + v%10)
		v /= 10
	}
	return append(b, tmp[i:]...)
}

// TestDrawChartAllocationsAndCost measures the chart paint alone (canvas reset
// plus drawing, no Viva page layout) on a full 200000-point, 3-channel ring.
// The default window is 5000 samples; the full-span case zooms the window to
// all 200000 samples to bound the worst case as well.
func TestDrawChartAllocationsAndCost(t *testing.T) {
	p := New()
	fillDemo(p, waveform.DefaultMaxHistoryPoints)
	rect := gfx.Rect{X: 0, Y: 112, Width: WindowWidth, Height: WindowHeight - 112}
	var canvas gfx.Canvas
	draw := func() {
		canvas.Reset()
		p.drawChart(&vui.DrawContext{Canvas: &canvas, Theme: &p.theme, Rect: rect, Opacity: 1})
	}
	draw() // warm up measurer and scratch buffers

	allocs := testing.AllocsPerRun(30, draw)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	const runs = 100
	start := time.Now()
	for i := 0; i < runs; i++ {
		draw()
	}
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	bytesPer := (after.TotalAlloc - before.TotalAlloc) / runs
	per := elapsed / runs
	// 960x528 plot, 200k buffer, 5000-sample window (width 880 buckets x 3).
	t.Logf("drawChart 200k buffer / 5000-sample window: time=%v allocs=%.1f bytes=%d", per, allocs, bytesPer)
	if allocs > 120 {
		t.Fatalf("drawChart allocated %.1f objects per frame, want <= 120", allocs)
	}
	if bytesPer > 32*1024 {
		t.Fatalf("drawChart allocated %d bytes per frame, want <= 32768", bytesPer)
	}
	if per > 8*time.Millisecond {
		t.Fatalf("drawChart took %v per frame The at 60Hz budget is 16.6ms; want <= 8ms headroom", per)
	}

	// Worst case: the window shows the entire 200000-sample ring.
	p.SetMaxPoints(waveform.DefaultMaxHistoryPoints)
	draw() // warm
	start = time.Now()
	for i := 0; i < 20; i++ {
		draw()
	}
	elapsed = time.Since(start)
	allocsFull := testing.AllocsPerRun(10, draw)
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < 20; i++ {
		draw()
	}
	runtime.ReadMemStats(&after)
	bytesFull := (after.TotalAlloc - before.TotalAlloc) / 20
	perFull := elapsed / 20
	t.Logf("drawChart full 200k-sample span: time=%v allocs=%.1f bytes=%d", perFull, allocsFull, bytesFull)
	if allocsFull > 120 {
		t.Fatalf("full-span drawChart allocated %.1f objects per frame, want <= 120", allocsFull)
	}
	if bytesFull > 32*1024 {
		t.Fatalf("full-span drawChart allocated %d bytes per frame, want <= 32768", bytesFull)
	}
	if perFull > 16*time.Millisecond {
		t.Fatalf("full-span drawChart took %v per frame, want under the 16.6ms 60Hz budget", perFull)
	}
}

func BenchmarkDrawChartWindow5000(b *testing.B) {
	p := New()
	fillDemo(p, waveform.DefaultMaxHistoryPoints)
	rect := gfx.Rect{X: 0, Y: 112, Width: WindowWidth, Height: WindowHeight - 112}
	var canvas gfx.Canvas
	d := &vui.DrawContext{Canvas: &canvas, Theme: &p.theme, Rect: rect, Opacity: 1}
	canvas.Reset()
	p.drawChart(d)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		canvas.Reset()
		p.drawChart(d)
	}
}

func BenchmarkDrawChartFullSpan200k(b *testing.B) {
	p := New()
	fillDemo(p, waveform.DefaultMaxHistoryPoints)
	p.SetMaxPoints(waveform.DefaultMaxHistoryPoints)
	rect := gfx.Rect{X: 0, Y: 112, Width: WindowWidth, Height: WindowHeight - 112}
	var canvas gfx.Canvas
	d := &vui.DrawContext{Canvas: &canvas, Theme: &p.theme, Rect: rect, Opacity: 1}
	canvas.Reset()
	p.drawChart(d)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		canvas.Reset()
		p.drawChart(d)
	}
}
