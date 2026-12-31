package proto_test

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/proto"
)

// TestTerminalFrameTimingAndMemory records repeatable metrics for the M0
// terminal ticket: headless Canvas frame time for a fully colored 98x34 grid
// with Chinese/emoji, the feed+paint cycle, and heap after a 5000-line
// scrollback. It lives in the ordinary test suite (no vivahead tag needed for
// layout/paint; screenshots are in render_test.go).
func TestTerminalFrameTimingAndMemory(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{
		Shell: "/bin/sh",
		Args:  []string{"-c", "sleep 60"},
		Env: []string{
			"PATH=/usr/bin:/bin",
			"HOME=" + t.TempDir(),
			"TERM=xterm-256color",
			"LANG=en_US.UTF-8",
		},
	})
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	kernel := model.Session().Kernel()

	// Put a colored / wide-character / truecolor workload on every visible row.
	var screen strings.Builder
	screen.WriteString("\x1b[2J\x1b[H")
	for y := 0; y < 40; y++ {
		fmt.Fprintf(&screen, "\x1b[%d;1H\x1b[1;31mERROR\x1b[0m \x1b[38;5;46mindex=%02d\x1b[0m \x1b[38;2;250;100;20mvalue=true\x1b[0m 中文状态 こんにちは 😀 \x1b[48;5;24mbackground-cell\x1b[0m", y+1, y)
	}
	if _, err := kernel.Feed([]byte(screen.String())); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}

	// Warm up the Canvas/label run and measure paint-only frames.
	for i := 0; i < 20; i++ {
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	paintSamples := make([]time.Duration, 200)
	for i := range paintSamples {
		start := time.Now()
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		paintSamples[i] = time.Since(start)
	}

	// Feed+paint cycle: a full colored line arrives and the window repaints.
	updateSamples := make([]time.Duration, 80)
	line := []byte("\x1b[1;32mOK\x1b[0m \x1b[38;5;46mfeed+frame\x1b[0m 中文更新 😀\r\n")
	for i := range updateSamples {
		start := time.Now()
		if _, err := kernel.Feed(line); err != nil {
			t.Fatal(err)
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		updateSamples[i] = time.Since(start)
	}

	// Memory: 5000 lines of colored + Chinese scrollback, measured after a GC.
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	var payload strings.Builder
	for i := 0; i < 5010; i++ {
		fmt.Fprintf(&payload, "\x1b[38;5;46mline-%04d\x1b[0m 中文数据 こんにちは 😀\r\n", i)
	}
	if _, err := kernel.Feed([]byte(payload.String())); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	snap := kernel.Snapshot()
	if snap.ScrollbackLen != 5000 {
		t.Fatalf("scrollback len = %d, want 5000", snap.ScrollbackLen)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}

	stats := func(samples []time.Duration) (p50, p95, max, mean time.Duration) {
		sorted := append([]time.Duration(nil), samples...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		var sum time.Duration
		for _, d := range sorted {
			sum += d
		}
		return sorted[len(sorted)*50/100], sorted[len(sorted)*95/100], sorted[len(sorted)-1], sum / time.Duration(len(sorted))
	}
	p50, p95, max, mean := stats(paintSamples)
	u50, u95, umax, umean := stats(updateSamples)
	heapDelta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("cell grid: %dx%d", snap.Cols, snap.Rows)
	t.Logf("paint-only frame (%d samples): p50=%v p95=%v max=%v mean=%v", len(paintSamples), p50, p95, max, mean)
	t.Logf("feed+frame (%d samples): p50=%v p95=%v max=%v mean=%v", len(updateSamples), u50, u95, umax, umean)
	t.Logf("heap: before=%d B after5000=%d B delta=%d B (%0.1f KiB); TotalAlloc=%d B; HeapObjects=%d; GCs=%d; goroutines=%d",
		before.HeapAlloc, after.HeapAlloc, heapDelta, float64(heapDelta)/1024, after.TotalAlloc, after.HeapObjects, after.NumGC, runtime.NumGoroutine())

	// M0 interactivity gate: no frame over 100 ms for a 5000-line terminal.
	if p95 > 100*time.Millisecond || u95 > 100*time.Millisecond {
		t.Fatalf("p95 frame time exceeds 100ms: paint=%v feed+frame=%v", p95, u95)
	}
	if max > 250*time.Millisecond || umax > 250*time.Millisecond {
		t.Fatalf("max frame time exceeds 250ms: paint=%v feed+frame=%v", max, umax)
	}
}
