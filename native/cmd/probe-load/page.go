package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/m0probeui"
)

type frameStats struct {
	Frames         int                     `json:"frames"`
	Timing         m0probe.DurationSummary `json:"timing_ms"`
	BytesPerFrame  uint64                  `json:"bytes_per_frame"`
	AllocsPerFrame uint64                  `json:"allocs_per_frame"`
	TotalAlloc     uint64                  `json:"total_alloc_bytes"`
	TotalMallocs   uint64                  `json:"total_mallocs"`
}

type scrollStats struct {
	Steps         int                     `json:"steps"`
	DeltaYPerStep float32                 `json:"delta_y_per_step"`
	Timing        m0probe.DurationSummary `json:"timing_ms"`
	BytesPerStep  uint64                  `json:"bytes_per_step"`
	AllocsPerStep uint64                  `json:"allocs_per_step"`
	StartRow      int                     `json:"start_row"`
	EndRow        int                     `json:"end_row"`
	MaxScroll     int                     `json:"max_scroll"`
	VisibleRows   int                     `json:"visible_rows"`
	DrawnRows     int                     `json:"drawn_rows"`
}

type pageResult struct {
	Probe         string              `json:"probe"`
	Env           envInfo             `json:"env"`
	Memory        []m0probe.MemSample `json:"memory"`
	PageData      map[string]any      `json:"page_data"`
	PaintFull     frameStats          `json:"paint_full_page"`
	PaintAtEnd    frameStats          `json:"paint_after_scroll_to_end"`
	MessageScroll scrollStats         `json:"message_scroll_frames"`
	Notes         []string            `json:"notes"`
}

func runPage(args []string) error {
	fs := flag.NewFlagSet("page", flag.ContinueOnError)
	frames := fs.Int("frames", 60, "paint-only frames per phase")
	scrollSteps := fs.Int("scroll-steps", 240, "message scroll steps")
	scrollDelta := fs.Float64("scroll-delta-y", 48, "wheel DeltaY per scroll step (2 rows at 24px)")
	out := fs.String("out", "", "output JSON file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *frames < 1 || *scrollSteps < 1 {
		return fmt.Errorf("-frames and -scroll-steps must be positive")
	}

	baseline := m0probe.SampleMemory("baseline_before_page")
	proto := m0probeui.New()
	afterPage := m0probe.SampleMemory("page_data_loaded")
	driver, err := vivaapp.NewDriver(m0probeui.NewConfig(proto), nil)
	if err != nil {
		proto.Close()
		return err
	}
	defer driver.Close()
	defer proto.Close()
	afterDriver := m0probe.SampleMemory("driver_ready")

	// Determine the painted message pane bounds once.
	if err := driver.Paint(); err != nil {
		return err
	}
	var msgRect gfx.Rect
	found := false
	for _, h := range driver.Snapshot().Hits {
		if h.Label == "消息列表" && !h.IsLabel {
			msgRect, found = h.Bounds, true
			break
		}
	}
	if !found || msgRect.Width < 200 || msgRect.Height < 100 {
		return fmt.Errorf("painted message pane not found or too small: %+v (found=%v)", msgRect, found)
	}

	paint := func() error { return driver.Paint() }
	measureFrames := func(n int, op func() error) (frameStats, error) {
		for i := 0; i < 3; i++ {
			if err := op(); err != nil {
				return frameStats{}, err
			}
		}
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		samples := make([]time.Duration, 0, n)
		for i := 0; i < n; i++ {
			start := time.Now()
			if err := op(); err != nil {
				return frameStats{}, err
			}
			samples = append(samples, time.Since(start))
		}
		runtime.ReadMemStats(&after)
		fr := uint64(n)
		return frameStats{
			Frames:         n,
			Timing:         m0probe.SummarizeDurations(samples),
			BytesPerFrame:  (after.TotalAlloc - before.TotalAlloc) / fr,
			AllocsPerFrame: (after.Mallocs - before.Mallocs) / fr,
			TotalAlloc:     after.TotalAlloc - before.TotalAlloc,
			TotalMallocs:   after.Mallocs - before.Mallocs,
		}, nil
	}

	// Full-page paint with the message list at the top.
	proto.ScrollTo(0)
	full, err := measureFrames(*frames, paint)
	if err != nil {
		return err
	}

	// Scroll interaction: one wheel event + one full-page repaint per step.
	proto.ScrollTo(0)
	if err := driver.Paint(); err != nil {
		return err
	}
	startRow := proto.ScrollRow()
	cx, cy := msgRect.X+msgRect.Width/2, msgRect.Y+msgRect.Height/2
	for i := 0; i < 3; i++ {
		if err := driver.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: float32(*scrollDelta)}); err != nil {
			return err
		}
		if err := driver.Paint(); err != nil {
			return err
		}
	}
	proto.ScrollTo(0)
	if err := driver.Paint(); err != nil {
		return err
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	scrollSamples := make([]time.Duration, 0, *scrollSteps)
	for i := 0; i < *scrollSteps; i++ {
		start := time.Now()
		if err := driver.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: float32(*scrollDelta)}); err != nil {
			return err
		}
		if err := driver.Paint(); err != nil {
			return err
		}
		scrollSamples = append(scrollSamples, time.Since(start))
	}
	runtime.ReadMemStats(&after)
	first, visible := proto.VisibleRange()
	scroll := scrollStats{
		Steps:         *scrollSteps,
		DeltaYPerStep: float32(*scrollDelta),
		Timing:        m0probe.SummarizeDurations(scrollSamples),
		BytesPerStep:  (after.TotalAlloc - before.TotalAlloc) / uint64(*scrollSteps),
		AllocsPerStep: (after.Mallocs - before.Mallocs) / uint64(*scrollSteps),
		StartRow:      startRow,
		EndRow:        proto.ScrollRow(),
		MaxScroll:     proto.MaxScroll(),
		VisibleRows:   visible,
		DrawnRows:     proto.DrawnRows(),
	}
	if first != proto.ScrollRow() {
		return fmt.Errorf("VisibleRange first=%d differs from ScrollRow=%d", first, proto.ScrollRow())
	}
	if scroll.EndRow <= scroll.StartRow && scroll.MaxScroll > 0 {
		return fmt.Errorf("message scroll did not advance: start=%d end=%d", scroll.StartRow, scroll.EndRow)
	}

	// Paint-only at the end of the 5000-message virtual list.
	proto.ScrollTo(proto.MaxScroll())
	if err := driver.Paint(); err != nil {
		return err
	}
	atEnd, err := measureFrames(*frames, paint)
	if err != nil {
		return err
	}
	if firstEnd, countEnd := proto.VisibleRange(); firstEnd+countEnd != 5000 {
		return fmt.Errorf("at end VisibleRange = (%d,%d), want last rows through 5000", firstEnd, countEnd)
	}

	final := m0probe.SampleMemory("page_after_measurements")
	result := pageResult{
		Probe:  "headless_combined_page",
		Env:    runtimeEnv(),
		Memory: []m0probe.MemSample{baseline, afterPage, afterDriver, final},
		PageData: map[string]any{
			"messages":               proto.Messages().Len(),
			"message_retained_bytes": proto.Messages().RetainedBytes(),
			"waveform_points":        proto.Waveform().Len(),
			"waveform_channels":      proto.Waveform().Channels(),
			"waveform_column_bytes":  proto.Waveform().MemoryBytes(),
			"terminal_scrollback":    proto.Terminal().Snapshot().ScrollbackLen,
			"window_width":           m0probeui.WindowWidth,
			"window_height":          m0probeui.WindowHeight,
		},
		PaintFull:     full,
		PaintAtEnd:    atEnd,
		MessageScroll: scroll,
		Notes: []string{
			"In-process Viva app.Driver: page declaration + layout + Canvas recording on CPU; no GPU raster, no window, no real frame pacing.",
			"The message pane is a Canvas virtual list; only the visible rows are formatted and drawn per frame.",
			"The waveform pane reuses internal/waveform Buffer/Envelope (200k×3 ring, 5000-point window).",
			"The terminal pane draws a snapshot of the 98x34 kernel with the 5000-line scrollback; Snapshot allocates a copy of the visible grid per frame.",
			"Scroll frames include the wheel event handler and one full-page repaint (all three panes).",
		},
	}
	if err := writeJSON(*out, result); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "page: paint full p50=%.3f ms p95=%.3f ms max=%.3f ms bytes/frame=%d allocs/frame=%d; scroll p50=%.3f ms p95=%.3f ms max=%.3f ms rows %d..%d drawn=%d; heap=%d B footprint=%d B peak=%d B rss=%d B\n",
		full.Timing.MedianMs, full.Timing.P95Ms, full.Timing.MaxMs, full.BytesPerFrame, full.AllocsPerFrame,
		scroll.Timing.MedianMs, scroll.Timing.P95Ms, scroll.Timing.MaxMs, scroll.StartRow, scroll.EndRow, scroll.DrawnRows,
		final.HeapAlloc, final.FootprintBytes, final.FootprintPeakBytes, final.RSSBytes)
	return nil
}
