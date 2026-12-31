package waveform

import "math"

const (
	// DefaultMaxPoints is the default rolling visible window, in samples.
	DefaultMaxPoints = 5000
	// MinViewPoints is the deepest zoom, in samples.
	MinViewPoints = 2
)

// View is the pure view-state machine of the waveform chart: rolling window
// size (viewSize), how many samples back from the latest the window ends
// (viewOffset), zoom flag, pause state and the resume breakpoint X.
//
// The window is expressed in sample counts like the old uPlot chart: the
// visible slice is history[end-size:end] with end = histLen-offset. When not
// paused the offset is always zero, so the view follows the newest sample.
type View struct {
	MaxPoints    int
	Size         int
	Offset       int
	Zoomed       bool
	Paused       bool
	ResumeBreakX float64
}

// NewView creates a view with the rolling window at maxPoints (non-positive
// selects DefaultMaxPoints).
func NewView(maxPoints int) *View {
	if maxPoints <= 0 {
		maxPoints = DefaultMaxPoints
	}
	return &View{
		MaxPoints:    maxPoints,
		Size:         maxPoints,
		ResumeBreakX: -1,
	}
}

func (v *View) clamp(histLen int) {
	if histLen < 0 {
		histLen = 0
	}
	if v.MaxPoints <= 0 {
		v.MaxPoints = DefaultMaxPoints
	}
	minSize := MinViewPoints
	if minSize > v.MaxPoints {
		minSize = v.MaxPoints
	}
	if v.Size < minSize {
		v.Size = minSize
	}
	if v.Size > v.MaxPoints {
		v.Size = v.MaxPoints
	}
	maxOffset := histLen - v.Size
	if maxOffset < 0 {
		maxOffset = 0
	}
	if v.Offset < 0 {
		v.Offset = 0
	}
	if v.Offset > maxOffset {
		v.Offset = maxOffset
	}
}

// Window clamps the view to histLen and returns the visible index range
// [start,end) over the history buffer.
func (v *View) Window(histLen int) (start, end int) {
	v.clamp(histLen)
	end = histLen - v.Offset
	if end < 0 {
		end = 0
	}
	start = end - v.Size
	if start < 0 {
		start = 0
	}
	return start, end
}

// SetOffset moves the window back from the latest sample (positive = older)
// and returns whether the clamped offset changed.
func (v *View) SetOffset(offset, histLen int) bool {
	before := v.Offset
	v.Offset = offset
	v.clamp(histLen)
	return v.Offset != before
}

// ResetOffset returns the window to the newest samples.
func (v *View) ResetOffset(histLen int) bool {
	return v.SetOffset(0, histLen)
}

// Zoom multiplies the visible window size by factor (factor < 1 zooms in).
// With a nil anchorFraction the view keeps following the latest sample
// (offset 0). With an anchor fraction (paused review) the sample under that
// fraction of the window stays at the same fraction. Zooming back to
// maxPoints clears Zoomed.
func (v *View) Zoom(factor float64, anchorFraction *float64, histLen int) bool {
	if math.IsNaN(factor) || factor <= 0 {
		return false
	}
	v.clamp(histLen)
	oldSize := v.Size
	newSize := int(math.Round(float64(oldSize) * factor))
	minSize := MinViewPoints
	if minSize > v.MaxPoints {
		minSize = v.MaxPoints
	}
	if newSize < minSize {
		newSize = minSize
	}
	if newSize > v.MaxPoints {
		newSize = v.MaxPoints
	}
	if newSize == oldSize {
		return false
	}
	if anchorFraction != nil && histLen > 0 {
		f := *anchorFraction
		if f < 0 {
			f = 0
		} else if f > 1 {
			f = 1
		}
		oldEnd := float64(histLen - v.Offset)
		anchorIdx := oldEnd - (1-f)*float64(oldSize)
		newEnd := anchorIdx + (1-f)*float64(newSize)
		v.Offset = int(math.Round(float64(histLen) - newEnd))
	} else {
		v.Offset = 0
	}
	v.Size = newSize
	v.Zoomed = newSize < v.MaxPoints
	v.clamp(histLen)
	return true
}

// ResetZoom returns the window to maxPoints, keeping the current offset
// clamped.
func (v *View) ResetZoom(histLen int) {
	v.Zoomed = false
	v.Size = v.MaxPoints
	v.clamp(histLen)
}

// SetPaused transitions pause state. Resuming (paused -> running) returns to
// the latest samples and records the last pre-pause sample X as the resume
// breakpoint to draw (or -1 when history is empty).
func (v *View) SetPaused(paused bool, histLen int, lastX float64) {
	if v.Paused == paused {
		return
	}
	if v.Paused && !paused {
		if histLen > 0 {
			v.ResumeBreakX = lastX
		} else {
			v.ResumeBreakX = -1
		}
		v.Offset = 0
		v.clamp(histLen)
	}
	v.Paused = paused
}

// ClearView resets zoom, offset and the resume breakpoint while preserving the
// pause state and maxPoints (the waveform clear semantics).
func (v *View) ClearView() {
	v.Offset = 0
	v.Size = v.MaxPoints
	v.Zoomed = false
	v.ResumeBreakX = -1
}

// SetMaxPoints changes the rolling window limit. An unzoomed view follows the
// new limit; a zoomed view keeps its span clamped into the new range.
func (v *View) SetMaxPoints(maxPoints, histLen int) {
	if maxPoints <= 0 {
		maxPoints = DefaultMaxPoints
	}
	v.MaxPoints = maxPoints
	if !v.Zoomed {
		v.Size = maxPoints
	}
	v.clamp(histLen)
}
