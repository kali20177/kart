package m0soak

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshal %s: %v", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeSamplesFile(t *testing.T, path string, samples []Sample, tail string) {
	t.Helper()
	var b strings.Builder
	for _, s := range samples {
		line, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("marshal sample: %v", err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	b.WriteString(tail)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write samples: %v", err)
	}
}

func TestSummarizePartialRunWithoutFinalIsNotComplete(t *testing.T) {
	dir := t.TempDir()
	writeJSONFile(t, filepath.Join(dir, MetaFile), Meta{
		PID:              4242,
		StartedAt:        "2026-12-31T23:00:00+08:00",
		PlannedEndAt:     "2027-01-01T07:00:00+08:00",
		RequestedSeconds: RequiredSoakSeconds,
	})
	samples := []Sample{
		{Seq: 1, Kind: "baseline", Timestamp: "2026-12-31T22:59:59+08:00", ElapsedSeconds: 0, HeapAllocBytes: 100, FootprintBytes: 1000, FootprintAvailable: true, RSSBytes: 2000, RSSAvailable: true, Goroutines: 4, OpenFDs: 10, OpenFDsAvailable: true, StoreLen: 0, ConservationOK: true, FedBytes: 0},
		{Seq: 2, Kind: "periodic", Timestamp: "2026-12-31T23:01:00+08:00", ElapsedSeconds: 60, HeapAllocBytes: 120, FootprintBytes: 1010, FootprintAvailable: true, RSSBytes: 2010, RSSAvailable: true, Goroutines: 4, OpenFDs: 10, OpenFDsAvailable: true, StoreLen: 5000, ConservationOK: true, FedBytes: 62914560, WindowFeedCalls: 3000, FeedP95Ms: 0.2, FeedMaxMs: 21, LatenessMaxMs: 3, FeedOver16Ms: 1},
		{Seq: 3, Kind: "periodic", Timestamp: "2026-12-31T23:02:00+08:00", ElapsedSeconds: 120, HeapAllocBytes: 130, FootprintBytes: 1020, FootprintAvailable: true, RSSBytes: 2020, RSSAvailable: true, Goroutines: 5, OpenFDs: 12, OpenFDsAvailable: true, StoreLen: 5000, ConservationOK: true, FedBytes: 125829120, WindowFeedCalls: 3000, FeedP95Ms: 0.3, FeedMaxMs: 2, LatenessMaxMs: 4, FeedOver16Ms: 0},
	}
	// A crash can leave a truncated trailing JSON line; it must be counted,
	// not fail the whole summary and not be treated as a sample.
	writeSamplesFile(t, filepath.Join(dir, SamplesFile), samples, `{"seq":4,"kind":"period`)

	summary, err := Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if summary.Complete8h || summary.Status != "partial_no_final" {
		t.Fatalf("status = %q complete8h=%v, want partial_no_final/false", summary.Status, summary.Complete8h)
	}
	if summary.SampleCount != 3 || summary.MalformedLines != 1 {
		t.Fatalf("samples=%d malformed=%d, want 3/1", summary.SampleCount, summary.MalformedLines)
	}
	if summary.ObservedSeconds != 120 {
		t.Fatalf("observed = %v s, want 120", summary.ObservedSeconds)
	}
	if summary.FinalPresent {
		t.Fatal("final.json should be absent")
	}
	var heap *MetricSummary
	for i := range summary.Metrics {
		if summary.Metrics[i].Name == "heap_alloc_bytes" {
			heap = &summary.Metrics[i]
		}
	}
	if heap == nil {
		t.Fatal("heap_alloc_bytes metric missing")
	}
	if heap.First != 100 || heap.Last != 130 || heap.Delta != 30 || !heap.DeltaPctDefined || heap.DeltaPct != 30 {
		t.Fatalf("heap metric = %+v", heap)
	}
	if heap.Last4Hours == nil || heap.Last4Hours.Covers4Hours {
		t.Fatalf("last 4h trend = %+v, want computed but not covering 4h", heap.Last4Hours)
	}
	if summary.Gate.DurationMet || summary.Gate.Complete8h {
		t.Fatalf("gate = %+v, want incomplete", summary.Gate)
	}
	if summary.Gate.ConservationOK != true || summary.Gate.UnexpectedLostBytes != 0 {
		t.Fatalf("conservation gate = %+v", summary.Gate)
	}
	if summary.Gate.MaxWindowFeedMaxMs != 21 || summary.Gate.WindowsWithFeedMaxOver100Ms != 0 {
		t.Fatalf("latency gate = %+v", summary.Gate)
	}
	if !strings.Contains(summary.Text(), "complete_8h: false") || !strings.Contains(summary.Text(), "partial_no_final") {
		t.Fatalf("text summary missing status:\n%s", summary.Text())
	}
}

func TestSummarizeComplete8hWithLast4HourTrend(t *testing.T) {
	dir := t.TempDir()
	writeJSONFile(t, filepath.Join(dir, MetaFile), Meta{
		PID:              77,
		StartedAt:        "2026-12-31T23:00:00+08:00",
		PlannedEndAt:     "2027-01-01T07:00:00+08:00",
		RequestedSeconds: RequiredSoakSeconds,
	})
	var samples []Sample
	// One sample per minute for 8 hours plus the baseline; footprint and heap
	// grow until 4 h and then rise strictly for the last 4 h.
	for i := 0; i <= 480; i++ {
		elapsed := float64(i) * 60
		growth := elapsed / 60
		s := Sample{
			Seq:                 i + 1,
			Timestamp:           "2027-01-01T00:00:00+08:00",
			ElapsedSeconds:      elapsed,
			HeapAllocBytes:      uint64(1000 + growth*10),
			FootprintBytes:      int64(10000 + growth*100),
			FootprintAvailable:  true,
			Goroutines:          7,
			OpenFDs:             20,
			OpenFDsAvailable:    true,
			ConservationOK:      true,
			UnexpectedLostBytes: 0,
			FedBytes:            int64(elapsed) * (1 << 20),
		}
		if i == 0 {
			s.Kind = "baseline"
		} else if i == 480 {
			s.Kind = "final"
		} else {
			s.Kind = "periodic"
		}
		samples = append(samples, s)
	}
	writeSamplesFile(t, filepath.Join(dir, SamplesFile), samples, "")
	writeJSONFile(t, filepath.Join(dir, FinalFile), Final{
		Status:              "complete",
		StartedAt:           "2026-12-31T23:00:00+08:00",
		EndedAt:             "2027-01-01T07:00:00+08:00",
		RequestedSeconds:    RequiredSoakSeconds,
		ActualSeconds:       RequiredSoakSeconds,
		ConservationOK:      true,
		UnexpectedLostBytes: 0,
		HeapProfiles:        []string{HeapProfileFile},
	})

	summary, err := Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if !summary.Complete8h || summary.Status != "complete_8h" {
		t.Fatalf("status=%q complete8h=%v, want complete_8h/true", summary.Status, summary.Complete8h)
	}
	if !summary.Gate.DurationMet || !summary.Gate.Complete8h {
		t.Fatalf("gate = %+v", summary.Gate)
	}
	var heap, footprint *MetricSummary
	for i := range summary.Metrics {
		switch summary.Metrics[i].Name {
		case "heap_alloc_bytes":
			heap = &summary.Metrics[i]
		case "footprint_bytes":
			footprint = &summary.Metrics[i]
		}
	}
	if heap == nil || footprint == nil {
		t.Fatal("heap_alloc_bytes or footprint_bytes metric missing")
	}
	if heap.Last4Hours == nil || footprint.Last4Hours == nil {
		t.Fatal("last 4h trend missing")
	}
	if !heap.Last4Hours.Covers4Hours {
		t.Fatalf("heap last4h window does not cover 4h: %+v", heap.Last4Hours)
	}
	if !heap.Last4Hours.StrictlyIncreasing {
		t.Fatalf("heap last4h should be strictly increasing: %+v", heap.Last4Hours)
	}
	if want := 600.0; abs(heap.Last4Hours.SlopePerHour-want) > 1e-6 {
		t.Fatalf("heap slope/hour = %v, want %v", heap.Last4Hours.SlopePerHour, want)
	}
	// Steady baseline is the first sample at/after 5 min: growth=5 => 1050.
	if heap.SteadyBaseline != 1050 {
		t.Fatalf("steady baseline = %v, want 1050", heap.SteadyBaseline)
	}
	if abs(heap.LastVsSteadyPct-(5800.0-1050.0)/1050.0*100) > 1e-9 {
		t.Fatalf("last vs steady = %v", heap.LastVsSteadyPct)
	}
	if heap.Last4Hours.First != 3400 || heap.Last4Hours.Last != 5800 {
		t.Fatalf("heap last4h first/last = %v/%v, want 3400/5800", heap.Last4Hours.First, heap.Last4Hours.Last)
	}
}

func TestSummarizeCompleteShortRunIsNot8h(t *testing.T) {
	dir := t.TempDir()
	writeJSONFile(t, filepath.Join(dir, MetaFile), Meta{PID: 1, StartedAt: "2026-12-31T23:00:00+08:00", RequestedSeconds: 60})
	writeSamplesFile(t, filepath.Join(dir, SamplesFile), []Sample{
		{Seq: 1, Kind: "baseline", Timestamp: "2026-12-31T23:00:00+08:00", ElapsedSeconds: 0, ConservationOK: true},
		{Seq: 2, Kind: "final", Timestamp: "2026-12-31T23:01:00+08:00", ElapsedSeconds: 60, ConservationOK: true},
	}, "")
	writeJSONFile(t, filepath.Join(dir, FinalFile), Final{
		Status:           "complete",
		StartedAt:        "2026-12-31T23:00:00+08:00",
		EndedAt:          "2026-12-31T23:01:00+08:00",
		RequestedSeconds: 60,
		ActualSeconds:    60,
		ConservationOK:   true,
	})
	summary, err := Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if summary.Complete8h || summary.Status != "complete_shorter_than_8h" {
		t.Fatalf("status=%q complete8h=%v, want complete_shorter_than_8h/false", summary.Status, summary.Complete8h)
	}
}

func TestSummarizeStoppedRun(t *testing.T) {
	dir := t.TempDir()
	writeJSONFile(t, filepath.Join(dir, MetaFile), Meta{PID: 1, StartedAt: "2026-12-31T23:00:00+08:00", RequestedSeconds: RequiredSoakSeconds})
	writeSamplesFile(t, filepath.Join(dir, SamplesFile), []Sample{
		{Seq: 1, Kind: "baseline", Timestamp: "2026-12-31T23:00:00+08:00", ElapsedSeconds: 0},
		{Seq: 2, Kind: "final", Timestamp: "2026-12-31T23:10:00+08:00", ElapsedSeconds: 600},
	}, "")
	writeJSONFile(t, filepath.Join(dir, FinalFile), Final{Status: "stopped", ActualSeconds: 600, ConservationOK: true})
	summary, err := Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if summary.Complete8h || summary.Status != "stopped" {
		t.Fatalf("status=%q complete8h=%v, want stopped/false", summary.Status, summary.Complete8h)
	}
	if summary.Gate.DurationMet {
		t.Fatal("duration gate should not be met")
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
