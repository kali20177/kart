package waveform_test

import (
	"math"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func TestViewDefaultsAndWindow(t *testing.T) {
	v := waveform.NewView(0)
	if v.MaxPoints != waveform.DefaultMaxPoints {
		t.Fatalf("default MaxPoints=%d, want %d", v.MaxPoints, waveform.DefaultMaxPoints)
	}
	if waveform.DefaultMaxPoints != 5000 {
		t.Fatalf("DefaultMaxPoints=%d, want 5000", waveform.DefaultMaxPoints)
	}
	if v.Size != 5000 || v.Offset != 0 || v.Zoomed || v.Paused || v.ResumeBreakX != -1 {
		t.Fatalf("default view = %+v", v)
	}

	// Fewer samples than the window: show all of them.
	if s, e := v.Window(3); s != 0 || e != 3 {
		t.Fatalf("Window(3)=[%d,%d), want [0,3)", s, e)
	}
	// More samples than the window: show the newest maxPoints.
	if s, e := v.Window(12000); s != 7000 || e != 12000 {
		t.Fatalf("Window(12000)=[%d,%d), want [7000,12000)", s, e)
	}
	if s, e := v.Window(0); s != 0 || e != 0 {
		t.Fatalf("Window(0)=[%d,%d), want [0,0)", s, e)
	}
}

func TestViewZoomAnchorsAndLimits(t *testing.T) {
	v := waveform.NewView(5000)
	// Running zoom anchors the latest sample: offset stays 0.
	if !v.Zoom(0.5, nil, 10000) {
		t.Fatal("zoom in did not change")
	}
	if v.Size != 2500 || v.Offset != 0 || !v.Zoomed {
		t.Fatalf("after zoom in: %+v", v)
	}
	// Zoom out to or past maxPoints clamps to maxPoints and clears zoomed.
	if !v.Zoom(100, nil, 10000) {
		t.Fatal("zoom out did not change")
	}
	if v.Size != 5000 || v.Zoomed || v.Offset != 0 {
		t.Fatalf("after zoom out: %+v", v)
	}
	// Zoom in until the minimum view size; further zoom in does nothing.
	v.Zoom(1e-9, nil, 10000)
	if v.Size != waveform.MinViewPoints {
		t.Fatalf("minimum size=%d, want %d", v.Size, waveform.MinViewPoints)
	}
	if v.Zoom(0.5, nil, 10000) {
		t.Fatal("zoom below the minimum should not report a change")
	}

	// Paused zoom keeps the sample under the cursor at the same fraction.
	paused := waveform.NewView(5000)
	paused.SetPaused(true, 10000, 10000)
	paused.SetOffset(1000, 10000)
	if paused.Offset != 1000 {
		t.Fatalf("paused offset=%d, want 1000", paused.Offset)
	}
	anchor := 0.5
	if !paused.Zoom(0.5, &anchor, 10000) {
		t.Fatal("paused zoom did not change")
	}
	if paused.Size != 2500 {
		t.Fatalf("paused size=%d, want 2500", paused.Size)
	}
	// old window [4000,9000); anchor sample 6500 should stay at fraction 0.5
	// in the new window, which starts at 5250.
	start, end := paused.Window(10000)
	if end-start != 2500 || start != 5250 || end != 7750 {
		t.Fatalf("paused window after anchored zoom = [%d,%d), want [5250,7750)", start, end)
	}
	fraction := (6500 - float64(start)) / float64(end-start)
	if math.Abs(fraction-0.5) > 1e-9 {
		t.Fatalf("anchor fraction drifted to %v", fraction)
	}
}

func TestViewPanAndClamping(t *testing.T) {
	v := waveform.NewView(100)
	v.SetOffset(100000, 1000)
	// offset max = histLen - size = 900
	if v.Offset != 900 {
		t.Fatalf("clamped offset=%d, want 900", v.Offset)
	}
	if s, e := v.Window(1000); s != 0 || e != 100 {
		t.Fatalf("window after max pan=[%d,%d), want [0,100)", s, e)
	}
	v.SetOffset(-5, 1000)
	if v.Offset != 0 {
		t.Fatalf("negative offset clamped to %d, want 0", v.Offset)
	}
	// If history shrinks, an existing offset is clamped.
	v.SetOffset(500, 1000)
	if s, e := v.Window(200); s != 0 || e != 100 || v.Offset != 100 {
		t.Fatalf("shrunk history window=[%d,%d) offset=%d, want [0,100) offset=100", s, e, v.Offset)
	}
}

func TestViewPauseResumeBreakAndClear(t *testing.T) {
	v := waveform.NewView(5000)
	v.SetPaused(true, 10000, 12345)
	if !v.Paused || v.ResumeBreakX != -1 || v.Offset != 0 {
		t.Fatalf("pausing changed view unexpectedly: %+v", v)
	}
	v.SetOffset(2000, 10000)
	lastX := 1_700_000_012_345.0
	v.SetPaused(false, 10000, lastX)
	if v.Paused || v.ResumeBreakX != lastX || v.Offset != 0 {
		t.Fatalf("resume view = %+v, want paused=false break=%v offset=0", v, lastX)
	}
	// Resuming with empty history has no breakpoint.
	v2 := waveform.NewView(5000)
	v2.SetPaused(true, 0, 0)
	v2.SetPaused(false, 0, 0)
	if v2.ResumeBreakX != -1 {
		t.Fatalf("empty resume break=%v, want -1", v2.ResumeBreakX)
	}

	// Clear resets zoom/offset/breakpoint but preserves pause and maxPoints.
	v.Zoom(0.5, nil, 10000)
	v.SetPaused(true, 10000, lastX)
	v.ClearView()
	if v.Offset != 0 || v.Size != 5000 || v.Zoomed || v.ResumeBreakX != -1 || !v.Paused || v.MaxPoints != 5000 {
		t.Fatalf("ClearView result=%+v", v)
	}
}

func TestViewSetMaxPoints(t *testing.T) {
	v := waveform.NewView(1000)
	v.Zoom(0.5, nil, 10000)
	// Unzoomed view follows a new maxPoints.
	v2 := waveform.NewView(1000)
	v2.SetMaxPoints(2000, 10000)
	if v2.Size != 2000 || v2.Zoomed {
		t.Fatalf("unzoomed after maxPoints change: %+v", v2)
	}
	// Zoomed view keeps its size, clamped into the new range.
	v.SetMaxPoints(400, 10000)
	if v.Size != 400 || !v.Zoomed {
		t.Fatalf("zoomed 1000->400 maxPoints: %+v", v)
	}
	v.SetMaxPoints(0, 10000) // zero selects the default
	if v.MaxPoints != waveform.DefaultMaxPoints {
		t.Fatalf("SetMaxPoints(0) MaxPoints=%d, want default", v.MaxPoints)
	}
}
