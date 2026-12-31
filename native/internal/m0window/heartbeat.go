// Package m0window is the G9 real-window load probe: a Viva page that renders
// a live 1 MiB/s newline-delimited input ring with the waveform and terminal
// resident loads, and measures window-thread blocking with an independent
// 60 Hz self-scheduled heartbeat.
//
// It is measurement scaffolding for docs/m0/g9-window-thread.md, not a P0
// product feature, and does not touch cmd/kart or the shipped shell.
package m0window

import (
	"sync"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
)

// HeartbeatSample is one window-thread paint observed by the self-scheduled
// heartbeat. All durations are wall clock.
type HeartbeatSample struct {
	// At is when the page's paint callback began on the window thread.
	At         time.Time `json:"-"`
	AtUnixNano int64     `json:"at_unix_nano"`
	// IntervalMs is the wall time since the previous in-window paint began.
	// Zero for the first sample of a measurement window.
	IntervalMs float64 `json:"interval_ms"`
	// LatenessMs is max(0, IntervalMs - target): how much later than the
	// self-scheduled 60 Hz deadline this paint actually started. Idle waiting
	// is excluded because the deadline is derived from the previous paint
	// start, which is how Viva's frame timer schedules the request.
	LatenessMs float64 `json:"lateness_ms"`
	// PageMs is the wall time spent inside this page's paint declaration.
	PageMs float64 `json:"page_ms"`
	// LockWaitMs is the part of PageMs spent waiting for the probe's shared
	// input snapshot lock (lock contention with the feeder, if any).
	LockWaitMs float64 `json:"lock_wait_ms"`
}

// HeartbeatSummary is the distribution of the heartbeat samples in a window.
type HeartbeatSummary struct {
	Samples         int                     `json:"samples"`
	TargetMs        float64                 `json:"target_ms"`
	TargetHz        float64                 `json:"target_hz"`
	Interval        m0probe.DurationSummary `json:"interval"`
	Lateness        m0probe.DurationSummary `json:"lateness"`
	Page            m0probe.DurationSummary `json:"page"`
	LockWait        m0probe.DurationSummary `json:"lock_wait"`
	Exceedances     map[string]int          `json:"exceedances"`
	MaxLatenessMs   float64                 `json:"max_lateness_ms"`
	MaxLatenessAt   string                  `json:"max_lateness_at"`
	MaxPageMs       float64                 `json:"max_page_ms"`
	MaxPageAt       string                  `json:"max_page_at"`
	FirstPaintAt    string                  `json:"first_paint_at"`
	LastPaintAt     string                  `json:"last_paint_at"`
	WindowStartUnix int64                   `json:"window_start_unix_nano"`
	WindowEndUnix   int64                   `json:"window_end_unix_nano"`
}

// Heartbeat records the start of every page paint and derives an independent
// 60 Hz self-scheduled deadline from the previous paint start. A page frame
// that is requested again with RequestFrameIn(target) is due at
// previousPaintStart+target because Viva's frame timer measures its delay from
// the start of the frame that asked (frame_timer.go: requests are measured
// from `last`, not from the end of the paint). A late start therefore means
// the window thread was unavailable at the deadline: busy in application work,
// stopped by GC, descheduled by the OS, or waiting on a lock.
type Heartbeat struct {
	target time.Duration
	mu     sync.Mutex
	last   time.Time
	cur    time.Time
	curOK  bool
	all    []HeartbeatSample
}

// NewHeartbeat creates a recorder with the given target interval (normally
// one 60 Hz frame, 16.666 ms).
func NewHeartbeat(target time.Duration) *Heartbeat {
	if target <= 0 {
		target = time.Second / 60
	}
	return &Heartbeat{target: target}
}

// Target is the heartbeat interval passed to Canvas.RequestFrameIn.
func (h *Heartbeat) Target() time.Duration { return h.target }

func (h *Heartbeat) beginPaint(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cur = at
	h.curOK = true
	s := HeartbeatSample{At: at, AtUnixNano: at.UnixNano()}
	if !h.last.IsZero() {
		iv := at.Sub(h.last)
		s.IntervalMs = float64(iv) / float64(time.Millisecond)
		if lat := iv - h.target; lat > 0 {
			s.LatenessMs = float64(lat) / float64(time.Millisecond)
		}
	}
	h.all = append(h.all, s)
}

func (h *Heartbeat) endPaint(at time.Time, lockWait time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.curOK {
		return
	}
	i := len(h.all) - 1
	if i >= 0 && h.all[i].At.Equal(h.cur) {
		h.all[i].PageMs = float64(at.Sub(h.cur)) / float64(time.Millisecond)
		h.all[i].LockWaitMs = float64(lockWait) / float64(time.Millisecond)
	}
	h.last = h.cur
	h.curOK = false
}

// Samples returns a copy of every recorded sample.
func (h *Heartbeat) Samples() []HeartbeatSample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]HeartbeatSample(nil), h.all...)
}

func sampleTime(s HeartbeatSample) time.Time {
	if !s.At.IsZero() {
		return s.At
	}
	if s.AtUnixNano != 0 {
		return time.Unix(0, s.AtUnixNano)
	}
	return time.Time{}
}

// SummarizeHeartbeat computes distributions for samples whose paint start
// lies in [start, end]. Intervals are only formed between two consecutive
// in-window samples; the first in-window sample contributes page/lock times
// but no interval. Exceedance counts use the frozen gate threshold 16 ms
// plus 4/8/100 ms buckets for diagnosis.
func SummarizeHeartbeat(samples []HeartbeatSample, target time.Duration, start, end time.Time) HeartbeatSummary {
	targetMs := float64(target) / float64(time.Millisecond)
	if targetMs <= 0 {
		targetMs = 1000.0 / 60.0
	}
	sum := HeartbeatSummary{
		TargetMs:        targetMs,
		TargetHz:        1000.0 / targetMs,
		Exceedances:     map[string]int{},
		WindowStartUnix: start.UnixNano(),
		WindowEndUnix:   end.UnixNano(),
	}
	var intervals, lateness, pages, locks []time.Duration
	ms := func(v float64) time.Duration { return time.Duration(v * float64(time.Millisecond)) }
	havePrev := false
	for _, s := range samples {
		at := sampleTime(s)
		if at.Before(start) || at.After(end) {
			continue
		}
		sum.Samples++
		if sum.FirstPaintAt == "" || at.Before(mustParseStored(sum.FirstPaintAt)) {
			sum.FirstPaintAt = at.Format(time.RFC3339Nano)
		}
		if at.After(mustParseStored(sum.LastPaintAt)) {
			sum.LastPaintAt = at.Format(time.RFC3339Nano)
		}
		if havePrev && s.IntervalMs > 0 {
			iv := ms(s.IntervalMs)
			intervals = append(intervals, iv)
			lat := ms(s.LatenessMs)
			if lat < 0 {
				lat = 0
			}
			lateness = append(lateness, lat)
		}
		havePrev = true
		pages = append(pages, ms(s.PageMs))
		locks = append(locks, ms(s.LockWaitMs))
		if s.PageMs >= 16 {
			sum.Exceedances["page_over_16ms"]++
		}
		if s.PageMs >= 100 {
			sum.Exceedances["page_over_100ms"]++
		}
		if s.IntervalMs >= 16.666 {
			sum.Exceedances["interval_over_16ms"]++
		}
		if s.LatenessMs >= 4 {
			sum.Exceedances["lateness_over_4ms"]++
		}
		if s.LatenessMs >= 8 {
			sum.Exceedances["lateness_over_8ms"]++
		}
		if s.LatenessMs >= 16 {
			sum.Exceedances["lateness_over_16ms"]++
		}
		if s.LatenessMs >= 100 {
			sum.Exceedances["lateness_over_100ms"]++
		}
		if s.PageMs >= 4 {
			sum.Exceedances["page_over_4ms"]++
		}
		if s.PageMs >= 8 {
			sum.Exceedances["page_over_8ms"]++
		}
		if s.LockWaitMs >= 1 {
			sum.Exceedances["lock_wait_over_1ms"]++
		}
		if s.PageMs > sum.MaxPageMs {
			sum.MaxPageMs = s.PageMs
			sum.MaxPageAt = at.Format(time.RFC3339Nano)
		}
		if s.LatenessMs > sum.MaxLatenessMs {
			sum.MaxLatenessMs = s.LatenessMs
			sum.MaxLatenessAt = at.Format(time.RFC3339Nano)
		}
	}
	sum.Interval = m0probe.SummarizeDurations(intervals)
	sum.Lateness = m0probe.SummarizeDurations(lateness)
	sum.Page = m0probe.SummarizeDurations(pages)
	sum.LockWait = m0probe.SummarizeDurations(locks)
	return sum
}

// mustParseStored parses the RFC3339Nano timestamps stored in the summary
// above; an empty string is the zero time.
func mustParseStored(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return t
}
