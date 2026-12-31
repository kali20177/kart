package m0window

import (
	"testing"
	"time"
)

func samplesAt(start time.Time, offsets ...time.Duration) []HeartbeatSample {
	out := make([]HeartbeatSample, 0, len(offsets))
	var last time.Time
	for i, off := range offsets {
		at := start.Add(off)
		s := HeartbeatSample{At: at, PageMs: 1, LockWaitMs: 0.1}
		if i > 0 {
			s.IntervalMs = float64(at.Sub(last)) / float64(time.Millisecond)
			if s.IntervalMs > 16.666 {
				s.LatenessMs = s.IntervalMs - 16.666
			}
		}
		last = at
		out = append(out, s)
	}
	return out
}

func TestSummarizeHeartbeatCountsOnlyDelayBeyondTarget(t *testing.T) {
	start := time.Unix(100, 0)
	target := 16666 * time.Microsecond
	// Starts at 0, 16.666ms (on time), 36.666ms (+3.334ms late),
	// 60.000ms (+6.668ms late), 126.666ms (+50.000ms late).
	samples := samplesAt(start, 0,
		16666*time.Microsecond,
		36666*time.Microsecond,
		60000*time.Microsecond,
		126666*time.Microsecond,
	)
	summary := SummarizeHeartbeat(samples, target, start.Add(-time.Second), start.Add(time.Second))
	if summary.Samples != 5 {
		t.Fatalf("samples = %d, want 5", summary.Samples)
	}
	if got := summary.Lateness.MaxMs; got < 49.9 || got > 50.1 {
		t.Fatalf("max lateness = %.4f ms, want ~50.0", got)
	}
	if got := summary.Interval.MaxMs; got < 66.5 || got > 66.8 {
		t.Fatalf("max interval = %.4f ms, want ~66.666", got)
	}
	if summary.Exceedances["lateness_over_16ms"] != 1 {
		t.Fatalf("lateness_over_16ms = %d, want 1", summary.Exceedances["lateness_over_16ms"])
	}
	if summary.Exceedances["lateness_over_8ms"] != 1 {
		t.Fatalf("lateness_over_8ms = %d, want 1", summary.Exceedances["lateness_over_8ms"])
	}
}

func TestSummarizeHeartbeatFiltersToMeasurementWindow(t *testing.T) {
	start := time.Unix(100, 0)
	samples := samplesAt(start, 0, 10*time.Millisecond, 30*time.Millisecond, 50*time.Millisecond)
	summary := SummarizeHeartbeat(samples, 16666*time.Microsecond, start.Add(15*time.Millisecond), start.Add(40*time.Millisecond))
	if summary.Samples != 1 {
		t.Fatalf("samples in window = %d, want 1", summary.Samples)
	}
	if summary.Interval.MaxMs != 0 {
		t.Fatalf("first in-window sample should have no interval, got %.3f", summary.Interval.MaxMs)
	}
}

func TestHeartbeatRecorderRecordsPageAndLockWait(t *testing.T) {
	hb := NewHeartbeat(16666 * time.Microsecond)
	t0 := time.Unix(200, 0)
	hb.beginPaint(t0)
	hb.endPaint(t0.Add(2*time.Millisecond), 100*time.Microsecond)
	hb.beginPaint(t0.Add(20 * time.Millisecond))
	hb.endPaint(t0.Add(22*time.Millisecond), 250*time.Microsecond)
	samples := hb.Samples()
	if len(samples) != 2 {
		t.Fatalf("samples = %d, want 2", len(samples))
	}
	if samples[1].IntervalMs < 19.9 || samples[1].IntervalMs > 20.1 {
		t.Fatalf("interval = %.3f ms, want 20", samples[1].IntervalMs)
	}
	if samples[1].LatenessMs < 3.3 || samples[1].LatenessMs > 3.4 {
		t.Fatalf("lateness = %.3f ms, want ~3.334", samples[1].LatenessMs)
	}
	if samples[0].PageMs < 1.9 || samples[0].PageMs > 2.1 {
		t.Fatalf("page = %.3f ms, want 2", samples[0].PageMs)
	}
	if samples[0].LockWaitMs < 0.09 || samples[0].LockWaitMs > 0.11 {
		t.Fatalf("lock wait = %.4f ms, want 0.1", samples[0].LockWaitMs)
	}
}

func TestHeartbeatRequestKeepsIndependentTarget(t *testing.T) {
	hb := NewHeartbeat(16666 * time.Microsecond)
	if hb.Target() != 16666*time.Microsecond {
		t.Fatalf("target = %v", hb.Target())
	}
}
