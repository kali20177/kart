// Package m0soak holds the long-running soak probe's sample record and the
// offline summary of a (possibly still running or interrupted) soak run.
// It is measurement scaffolding for docs/m0/go-no-go.md G11, not a P0 product
// package.
package m0soak

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// ProbeName identifies the soak probe in meta/final/summary files.
	ProbeName = "soak_1mib_s"
	// SamplesFile, MetaFile, FinalFile and SummaryFile are the stable file
	// names inside the output directory.
	SamplesFile = "soak-samples.jsonl"
	MetaFile    = "soak-meta.json"
	FinalFile   = "soak-final.json"
	SummaryFile = "soak-summary.json"
	// HeapProfileFile is the final pprof heap profile written at graceful exit.
	HeapProfileFile = "heap.pprof"

	// RequiredSoakSeconds is the frozen G11 duration: 8 hours.
	RequiredSoakSeconds = 8 * 60 * 60
	// SteadyBaselineSeconds is the first "settled" baseline used for the
	// +10% comparison: the first sample at or after 5 minutes.
	SteadyBaselineSeconds = 300.0
	// LastHoursWindowSeconds is the G11 "last 4 hours" trend window.
	LastHoursWindowSeconds = 4 * 60 * 60
)

// Sample is one JSONL observation of the soak process. Heap fields are read
// after two forced runtime.GC cycles; process RSS/footprint/FDs/CPU come from
// external tools when available and carry *Available flags otherwise. Window
// latency fields describe the feed calls since the previous sample; nothing
// here is a Viva UI frame or a real window thread measurement.
type Sample struct {
	Seq            int     `json:"seq"`
	Kind           string  `json:"kind"` // baseline | periodic | final
	Timestamp      string  `json:"timestamp"`
	ElapsedSeconds float64 `json:"elapsed_s"`

	HeapAllocBytes  uint64 `json:"heap_alloc_bytes"`
	HeapInuseBytes  uint64 `json:"heap_inuse_bytes"`
	HeapSysBytes    uint64 `json:"heap_sys_bytes"`
	HeapObjects     uint64 `json:"heap_objects"`
	StackInuseBytes uint64 `json:"stack_inuse_bytes"`
	TotalAllocBytes uint64 `json:"total_alloc_bytes"`
	Mallocs         uint64 `json:"mallocs"`
	NumGC           uint32 `json:"num_gc"`
	Goroutines      int    `json:"goroutines"`

	RSSBytes               int64   `json:"rss_bytes"`
	RSSAvailable           bool    `json:"rss_available"`
	FootprintBytes         int64   `json:"footprint_bytes"`
	FootprintPeakBytes     int64   `json:"footprint_peak_bytes"`
	FootprintAvailable     bool    `json:"footprint_available"`
	OpenFDs                int     `json:"open_fds"`
	OpenFDsAvailable       bool    `json:"open_fds_available"`
	PSCPUPercent           float64 `json:"ps_cpu_percent"`
	PSCPUAvailable         bool    `json:"ps_cpu_available"`
	ProcCPUSecondsTotal    float64 `json:"proc_cpu_seconds_total"`
	ProcCPUPercentInterval float64 `json:"proc_cpu_percent_interval"`

	GCPauseP50Ms float64 `json:"gc_pause_p50_ms"`
	GCPauseP95Ms float64 `json:"gc_pause_p95_ms"`
	GCPauseMaxMs float64 `json:"gc_pause_max_ms"`
	GCPauseCount uint64  `json:"gc_pause_count"`
	STWP50Ms     float64 `json:"stw_gc_pause_p50_ms"`
	STWP95Ms     float64 `json:"stw_gc_pause_p95_ms"`
	STWMaxMs     float64 `json:"stw_gc_pause_max_ms"`
	STWCount     uint64  `json:"stw_gc_pause_count"`

	FedBytes            int64 `json:"fed_bytes"`
	Frames              int64 `json:"frames"`
	EvictedFrames       int64 `json:"evicted_frames"`
	EvictedBytes        int64 `json:"evicted_bytes"`
	OverlongDrops       int64 `json:"overlong_drops"`
	OverlongDropBytes   int64 `json:"overlong_drop_bytes"`
	PendingBytes        int64 `json:"pending_bytes"`
	PolicyDroppedBytes  int64 `json:"policy_dropped_bytes"`
	UnexpectedLostBytes int64 `json:"unexpected_lost_bytes"`
	ConservationOK      bool  `json:"conservation_ok"`
	StoreLen            int   `json:"store_len"`
	StoreCapacity       int   `json:"store_capacity"`
	RetainedBytes       int64 `json:"retained_bytes"`

	WindowSeconds     float64 `json:"window_seconds"`
	WindowFeedCalls   int     `json:"window_feed_calls"`
	FeedP50Ms         float64 `json:"feed_p50_ms"`
	FeedP95Ms         float64 `json:"feed_p95_ms"`
	FeedP99Ms         float64 `json:"feed_p99_ms"`
	FeedMaxMs         float64 `json:"feed_max_ms"`
	FeedOver16Ms      int     `json:"window_feed_over_16ms"`
	FeedOver100Ms     int     `json:"window_feed_over_100ms"`
	LatenessP50Ms     float64 `json:"lateness_p50_ms"`
	LatenessP95Ms     float64 `json:"lateness_p95_ms"`
	LatenessMaxMs     float64 `json:"lateness_max_ms"`
	LatenessOver100Ms int     `json:"window_lateness_over_100ms"`

	CumulativeFeedOver16Ms      int64 `json:"cumulative_feed_over_16ms"`
	CumulativeFeedOver100Ms     int64 `json:"cumulative_feed_over_100ms"`
	CumulativeLatenessOver100Ms int64 `json:"cumulative_lateness_over_100ms"`

	WaveformPoints        int     `json:"waveform_points"`
	WaveformChannels      int     `json:"waveform_channels"`
	WaveformDropped       int64   `json:"waveform_dropped_points"`
	WaveformTotalAppended int64   `json:"waveform_appended_points"`
	TerminalScrollbackLen int     `json:"terminal_scrollback_len"`
	SampleDurationMs      float64 `json:"sample_duration_ms"`
}

// Meta is written once at start to soak-meta.json.
type Meta struct {
	Probe                   string  `json:"probe"`
	PID                     int     `json:"pid"`
	OutDir                  string  `json:"out_dir"`
	StartedAt               string  `json:"started_at"`
	PlannedEndAt            string  `json:"planned_end_at"`
	RequestedSeconds        float64 `json:"requested_seconds"`
	Duration                string  `json:"duration"`
	IntervalMs              float64 `json:"interval_ms"`
	RateBytesPerSecond      int     `json:"rate_bytes_per_second"`
	TargetMiBPerSecond      float64 `json:"target_mib_per_second"`
	SampleEverySeconds      float64 `json:"sample_every_seconds"`
	StoreLimit              int     `json:"store_limit"`
	MaxFrameBytes           int     `json:"max_frame_bytes"`
	StreamSeed              int64   `json:"stream_seed"`
	WaveformChurnPerSample  int     `json:"waveform_churn_per_sample"`
	LoadTerminal            bool    `json:"load_terminal"`
	HeapProfileEverySeconds float64 `json:"heap_profile_every_seconds"`
	ResidentWorkload        string  `json:"resident_workload"`
	GoVersion               string  `json:"go_version"`
	GOOS                    string  `json:"goos"`
	GOARCH                  string  `json:"goarch"`
	NumCPU                  int     `json:"num_cpu"`
	Hostname                string  `json:"hostname"`
	Note                    string  `json:"note"`
}

// Framing holds the cumulative input byte accounting at graceful exit.
type Framing struct {
	Frames             int64 `json:"frames"`
	PendingBytes       int64 `json:"pending_bytes"`
	RetainedFrames     int   `json:"retained_frames"`
	RetainedBytes      int64 `json:"retained_bytes"`
	EvictedFrames      int64 `json:"evicted_frames"`
	EvictedBytes       int64 `json:"evicted_bytes"`
	OverlongDrops      int64 `json:"overlong_drops"`
	OverlongDropBytes  int64 `json:"overlong_drop_bytes"`
	PolicyDroppedBytes int64 `json:"policy_dropped_bytes"`
	FramedBytes        int64 `json:"framed_bytes"`
}

// Latency holds cumulative feed-work extremes at graceful exit.
type Latency struct {
	FeedCalls         int64   `json:"feed_calls"`
	MeanFeedMs        float64 `json:"mean_feed_ms"`
	TotalFeedMs       float64 `json:"total_feed_ms"`
	MaxFeedMs         float64 `json:"max_feed_ms"`
	MaxFeedTick       int64   `json:"max_feed_tick"`
	MaxLatenessMs     float64 `json:"max_lateness_ms"`
	MaxLatenessTick   int64   `json:"max_lateness_tick"`
	Over16MsCount     int64   `json:"over_16ms_count"`
	Over100MsCount    int64   `json:"over_100ms_count"`
	LatenessOver100Ms int64   `json:"lateness_over_100ms_count"`
}

// Final is written once at graceful exit to soak-final.json.
type Final struct {
	Probe               string           `json:"probe"`
	Status              string           `json:"status"` // complete | stopped
	StartedAt           string           `json:"started_at"`
	EndedAt             string           `json:"ended_at"`
	RequestedSeconds    float64          `json:"requested_seconds"`
	ActualSeconds       float64          `json:"actual_seconds"`
	PlannedSeconds      float64          `json:"planned_seconds"`
	ScheduledTicks      int64            `json:"scheduled_ticks"`
	TicksCompleted      int64            `json:"ticks_completed"`
	FedBytes            int64            `json:"fed_bytes"`
	ActualMiBPerSecond  float64          `json:"actual_mib_per_second"`
	Framing             Framing          `json:"framing"`
	ConservationOK      bool             `json:"conservation_ok"`
	UnexpectedLostBytes int64            `json:"unexpected_lost_bytes"`
	Latency             Latency          `json:"latency"`
	Exceedances         map[string]int64 `json:"exceedances"`
	RuntimeHistograms   []Histogram      `json:"runtime_histograms"`
	FinalSample         Sample           `json:"final_sample"`
	HeapProfiles        []string         `json:"heap_profiles"`
	Error               string           `json:"error,omitempty"`
	Note                string           `json:"note"`
}

// MetricTrend summarizes one metric over a time window.
type MetricTrend struct {
	WindowStartSeconds     float64 `json:"window_start_seconds"`
	WindowEndSeconds       float64 `json:"window_end_seconds"`
	Covers4Hours           bool    `json:"covers_4h"`
	Samples                int     `json:"samples"`
	First                  float64 `json:"first"`
	Last                   float64 `json:"last"`
	Min                    float64 `json:"min"`
	Max                    float64 `json:"max"`
	Delta                  float64 `json:"delta"`
	DeltaPct               float64 `json:"delta_pct"`
	DeltaPctDefined        bool    `json:"delta_pct_defined"`
	MonotonicNonDecreasing bool    `json:"monotonic_non_decreasing"`
	StrictlyIncreasing     bool    `json:"strictly_increasing"`
	IncreasingSteps        int     `json:"increasing_steps"`
	DecreasingSteps        int     `json:"decreasing_steps"`
	SlopePerHour           float64 `json:"slope_per_hour"`
}

// MetricSummary is first/last/min/max/mean plus trend comparisons for one
// sampled resource metric.
type MetricSummary struct {
	Name                    string       `json:"name"`
	Unit                    string       `json:"unit"`
	Note                    string       `json:"note,omitempty"`
	Samples                 int          `json:"samples"`
	First                   float64      `json:"first"`
	Last                    float64      `json:"last"`
	Min                     float64      `json:"min"`
	Max                     float64      `json:"max"`
	Mean                    float64      `json:"mean"`
	MaxAtSeconds            float64      `json:"max_at_seconds"`
	LastAtSeconds           float64      `json:"last_at_seconds"`
	Delta                   float64      `json:"delta"`
	DeltaPct                float64      `json:"delta_pct"`
	DeltaPctDefined         bool         `json:"delta_pct_defined"`
	SteadyBaseline          float64      `json:"steady_baseline"`
	SteadyBaselineAtSeconds float64      `json:"steady_baseline_at_seconds"`
	LastVsSteadyPct         float64      `json:"last_vs_steady_pct"`
	LastVsSteadyPctDefined  bool         `json:"last_vs_steady_pct_defined"`
	Last4Hours              *MetricTrend `json:"last_4h,omitempty"`
}

// FeedSummary repeats the last sample's cumulative byte accounting.
type FeedSummary struct {
	FedBytes            int64 `json:"fed_bytes"`
	Frames              int64 `json:"frames"`
	EvictedBytes        int64 `json:"evicted_bytes"`
	OverlongDropBytes   int64 `json:"overlong_drop_bytes"`
	PendingBytes        int64 `json:"pending_bytes"`
	PolicyDroppedBytes  int64 `json:"policy_dropped_bytes"`
	RetainedBytes       int64 `json:"retained_bytes"`
	StoreLen            int   `json:"store_len"`
	StoreCapacity       int   `json:"store_capacity"`
	UnexpectedLostBytes int64 `json:"unexpected_lost_bytes"`
	ConservationOK      bool  `json:"conservation_ok"`
}

// GCSummary repeats GC and STW pause data from the last sample.
type GCSummary struct {
	NumGC           uint32  `json:"num_gc"`
	TotalAllocBytes uint64  `json:"total_alloc_bytes"`
	HeapAllocBytes  uint64  `json:"heap_alloc_bytes"`
	Goroutines      int     `json:"goroutines"`
	STWP50Ms        float64 `json:"stw_gc_pause_p50_ms"`
	STWP95Ms        float64 `json:"stw_gc_pause_p95_ms"`
	STWMaxMs        float64 `json:"stw_gc_pause_max_ms"`
	STWCount        uint64  `json:"stw_gc_pause_count"`
	GCPauseP50Ms    float64 `json:"gc_pause_p50_ms"`
	GCPauseP95Ms    float64 `json:"gc_pause_p95_ms"`
	GCPauseMaxMs    float64 `json:"gc_pause_max_ms"`
	GCPauseCount    uint64  `json:"gc_pause_count"`
}

// Gate holds the indicators the frozen G11 wording asks for. They are
// computed from probe samples only: this probe has no Viva window thread, no
// multi-session connect/disconnect/record/send loop and no real UI frames, so
// these indicators do not certify G11 by themselves.
type Gate struct {
	RequiredSeconds              float64 `json:"required_seconds"`
	ObservedSeconds              float64 `json:"observed_seconds"`
	DurationMet                  bool    `json:"duration_8h_met"`
	Complete8h                   bool    `json:"complete_8h"`
	ConservationOK               bool    `json:"conservation_ok"`
	UnexpectedLostBytes          int64   `json:"unexpected_lost_bytes"`
	MaxWindowFeedP95Ms           float64 `json:"max_window_feed_p95_ms"`
	MaxWindowFeedMaxMs           float64 `json:"max_window_feed_max_ms"`
	MaxWindowLatenessMaxMs       float64 `json:"max_window_lateness_max_ms"`
	WindowsWithFeedP95Over16Ms   int     `json:"windows_with_feed_p95_over_16ms"`
	WindowsWithFeedMaxOver16Ms   int     `json:"windows_with_feed_max_over_16ms"`
	WindowsWithFeedMaxOver100Ms  int     `json:"windows_with_feed_max_over_100ms"`
	WindowsWithLatenessOver100Ms int     `json:"windows_with_lateness_max_over_100ms"`
	Last4HoursCovered            bool    `json:"last_4h_covered"`
}

// Summary is the offline summary of one output directory.
type Summary struct {
	Probe               string          `json:"probe"`
	OutDir              string          `json:"out_dir"`
	Status              string          `json:"status"`
	Complete8h          bool            `json:"complete_8h"`
	RequiredSeconds     float64         `json:"required_seconds"`
	RequestedSeconds    float64         `json:"requested_seconds"`
	StartedAt           string          `json:"started_at"`
	EndedAt             string          `json:"ended_at"`
	PlannedEndAt        string          `json:"planned_end_at"`
	FirstSampleAt       string          `json:"first_sample_at"`
	LastSampleAt        string          `json:"last_sample_at"`
	ObservedSeconds     float64         `json:"observed_seconds"`
	SampleCount         int             `json:"sample_count"`
	MalformedLines      int             `json:"malformed_lines"`
	FinalPresent        bool            `json:"final_present"`
	FinalStatus         string          `json:"final_status,omitempty"`
	FinalActualSeconds  float64         `json:"final_actual_seconds,omitempty"`
	FinalConservationOK bool            `json:"final_conservation_ok"`
	HeapProfiles        []string        `json:"heap_profiles,omitempty"`
	MetaPresent         bool            `json:"meta_present"`
	PID                 int             `json:"pid,omitempty"`
	ProcessAlive        string          `json:"process_alive"`
	Metrics             []MetricSummary `json:"metrics"`
	Feed                FeedSummary     `json:"feed"`
	GC                  *GCSummary      `json:"gc,omitempty"`
	Gate                Gate            `json:"gate"`
	Notes               []string        `json:"notes,omitempty"`
}

// Summarize reads meta/final/samples from outDir and builds a summary. A
// missing meta or final file is tolerated (a run can be interrupted before
// it writes them); malformed JSONL lines are counted and skipped so a
// truncated trailing line does not lose the earlier samples.
func Summarize(outDir, processAlive string) (*Summary, error) {
	if processAlive == "" {
		processAlive = "unknown"
	}
	s := &Summary{
		Probe:           "soak_summary",
		OutDir:          outDir,
		RequiredSeconds: RequiredSoakSeconds,
		ProcessAlive:    processAlive,
		Gate:            Gate{RequiredSeconds: RequiredSoakSeconds},
	}
	s.RequestedSeconds = RequiredSoakSeconds

	var final *Final

	metaPath := filepath.Join(outDir, MetaFile)
	if data, err := os.ReadFile(metaPath); err == nil {
		var m Meta
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", metaPath, err)
		}
		s.MetaPresent = true
		s.PID = m.PID
		if m.StartedAt != "" {
			s.StartedAt = m.StartedAt
		}
		if m.PlannedEndAt != "" {
			s.PlannedEndAt = m.PlannedEndAt
		}
		if m.RequestedSeconds > 0 {
			s.RequestedSeconds = m.RequestedSeconds
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	finalPath := filepath.Join(outDir, FinalFile)
	if data, err := os.ReadFile(finalPath); err == nil {
		var f Final
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("parse %s: %w", finalPath, err)
		}
		final = &f
		s.FinalPresent = true
		s.FinalStatus = f.Status
		s.FinalActualSeconds = f.ActualSeconds
		s.FinalConservationOK = f.ConservationOK
		if f.StartedAt != "" {
			s.StartedAt = f.StartedAt
		}
		if f.EndedAt != "" {
			s.EndedAt = f.EndedAt
		}
		if f.RequestedSeconds > 0 {
			s.RequestedSeconds = f.RequestedSeconds
		}
		s.HeapProfiles = append([]string(nil), f.HeapProfiles...)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	samples, malformed, err := readSamples(filepath.Join(outDir, SamplesFile))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		s.Notes = append(s.Notes, SamplesFile+" is absent")
	}
	s.MalformedLines = malformed
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].Seq < samples[j].Seq })
	s.SampleCount = len(samples)

	if len(samples) > 0 {
		first := samples[0]
		last := samples[len(samples)-1]
		s.FirstSampleAt = first.Timestamp
		s.LastSampleAt = last.Timestamp
		if s.StartedAt == "" {
			s.StartedAt = first.Timestamp
		}
		if final == nil {
			s.ObservedSeconds = last.ElapsedSeconds
			s.EndedAt = last.Timestamp
		}
		s.Feed = FeedSummary{
			FedBytes:            last.FedBytes,
			Frames:              last.Frames,
			EvictedBytes:        last.EvictedBytes,
			OverlongDropBytes:   last.OverlongDropBytes,
			PendingBytes:        last.PendingBytes,
			PolicyDroppedBytes:  last.PolicyDroppedBytes,
			RetainedBytes:       last.RetainedBytes,
			StoreLen:            last.StoreLen,
			StoreCapacity:       last.StoreCapacity,
			UnexpectedLostBytes: last.UnexpectedLostBytes,
			ConservationOK:      last.ConservationOK,
		}
		s.GC = &GCSummary{
			NumGC:           last.NumGC,
			TotalAllocBytes: last.TotalAllocBytes,
			HeapAllocBytes:  last.HeapAllocBytes,
			Goroutines:      last.Goroutines,
			STWP50Ms:        last.STWP50Ms,
			STWP95Ms:        last.STWP95Ms,
			STWMaxMs:        last.STWMaxMs,
			STWCount:        last.STWCount,
			GCPauseP50Ms:    last.GCPauseP50Ms,
			GCPauseP95Ms:    last.GCPauseP95Ms,
			GCPauseMaxMs:    last.GCPauseMaxMs,
			GCPauseCount:    last.GCPauseCount,
		}
	}
	if final != nil {
		s.ObservedSeconds = final.ActualSeconds
		s.Gate.ConservationOK = final.ConservationOK
		s.Gate.UnexpectedLostBytes = final.UnexpectedLostBytes
		if final.FinalSample.ConservationOK || final.FinalSample.FedBytes > 0 {
			// The final sample is already reflected in the samples file; its
			// cumulative values are authoritative for conservation too.
			s.Gate.ConservationOK = final.FinalSample.ConservationOK
			s.Gate.UnexpectedLostBytes = final.FinalSample.UnexpectedLostBytes
		}
	} else if len(samples) > 0 {
		last := samples[len(samples)-1]
		s.Gate.ConservationOK = last.ConservationOK
		s.Gate.UnexpectedLostBytes = last.UnexpectedLostBytes
	}

	switch {
	case final != nil && final.Status == "complete" && final.ActualSeconds >= RequiredSoakSeconds:
		s.Status = "complete_8h"
		s.Complete8h = true
	case final != nil && final.Status == "complete":
		s.Status = "complete_shorter_than_8h"
	case final != nil && final.Status == "failed":
		s.Status = "failed"
	case final != nil:
		s.Status = "stopped"
	case len(samples) == 0:
		s.Status = "no_samples"
	case processAlive == "true":
		s.Status = "in_progress"
	default:
		s.Status = "partial_no_final"
	}
	s.Gate.ObservedSeconds = s.ObservedSeconds
	s.Gate.DurationMet = s.ObservedSeconds >= RequiredSoakSeconds
	s.Gate.Complete8h = s.Complete8h

	// Resource metrics: the leak indicators plus bounded-workload sizes.
	defs := []struct {
		name, unit, note string
		get              func(Sample) (float64, bool)
	}{
		{"heap_alloc_bytes", "bytes", "post-GC live heap (two forced GC cycles before read)", func(s Sample) (float64, bool) { return float64(s.HeapAllocBytes), true }},
		{"heap_inuse_bytes", "bytes", "post-GC heap in use", func(s Sample) (float64, bool) { return float64(s.HeapInuseBytes), true }},
		{"heap_objects", "objects", "post-GC heap objects", func(s Sample) (float64, bool) { return float64(s.HeapObjects), true }},
		{"footprint_bytes", "bytes", "macOS phys_footprint; not available on other platforms", func(s Sample) (float64, bool) {
			return float64(s.FootprintBytes), s.FootprintAvailable
		}},
		{"rss_bytes", "bytes", "ps -o rss= (includes shared pages; comparison only)", func(s Sample) (float64, bool) { return float64(s.RSSBytes), s.RSSAvailable }},
		{"goroutines", "goroutines", "runtime.NumGoroutine", func(s Sample) (float64, bool) { return float64(s.Goroutines), true }},
		{"open_fds", "fds", "lsof -p PID -F f numeric descriptors", func(s Sample) (float64, bool) { return float64(s.OpenFDs), s.OpenFDsAvailable }},
		{"retained_bytes", "bytes", "input ring retained raw bytes", func(s Sample) (float64, bool) { return float64(s.RetainedBytes), true }},
		{"store_len", "messages", "input ring retained frames", func(s Sample) (float64, bool) { return float64(s.StoreLen), true }},
		{"pending_bytes", "bytes", "incomplete trailing frame bytes", func(s Sample) (float64, bool) { return float64(s.PendingBytes), true }},
		{"waveform_points", "points", "resident waveform ring retained points (max over channels)", func(s Sample) (float64, bool) { return float64(s.WaveformPoints), true }},
	}
	for _, def := range defs {
		var pts []metricPoint
		for _, sample := range samples {
			if v, ok := def.get(sample); ok {
				pts = append(pts, metricPoint{elapsed: sample.ElapsedSeconds, value: v})
			}
		}
		if len(pts) == 0 {
			continue
		}
		m := MetricSummary{Name: def.name, Unit: def.unit, Note: def.note, Samples: len(pts)}
		m.First = pts[0].value
		m.Last = pts[len(pts)-1].value
		m.LastAtSeconds = pts[len(pts)-1].elapsed
		m.Min, m.Max = pts[0].value, pts[0].value
		var sum float64
		maxIdx := 0
		for i, p := range pts {
			sum += p.value
			if p.value < m.Min {
				m.Min = p.value
			}
			if p.value > m.Max {
				m.Max = p.value
				maxIdx = i
			}
		}
		m.MaxAtSeconds = pts[maxIdx].elapsed
		m.Mean = sum / float64(len(pts))
		m.Delta = m.Last - m.First
		if m.First != 0 {
			m.DeltaPct = m.Delta / m.First * 100
			m.DeltaPctDefined = true
		}
		// Steady baseline: first sample at or after 5 minutes, else the first
		// sample.
		steadyIdx := 0
		for i, p := range pts {
			if p.elapsed >= SteadyBaselineSeconds-1e-9 {
				steadyIdx = i
				break
			}
		}
		m.SteadyBaseline = pts[steadyIdx].value
		m.SteadyBaselineAtSeconds = pts[steadyIdx].elapsed
		if m.SteadyBaseline != 0 {
			m.LastVsSteadyPct = (m.Last - m.SteadyBaseline) / m.SteadyBaseline * 100
			m.LastVsSteadyPctDefined = true
		}
		// Last 4 hours: from the last elapsed value minus 4 h (clamped at 0)
		// through the last sample.
		lastElapsed := pts[len(pts)-1].elapsed
		windowStart := lastElapsed - LastHoursWindowSeconds
		if windowStart < 0 {
			windowStart = 0
		}
		var window []metricPoint
		for _, p := range pts {
			if p.elapsed >= windowStart-1e-9 {
				window = append(window, p)
			}
		}
		if len(window) >= 2 {
			m.Last4Hours = trendOf(window)
			s.Gate.Last4HoursCovered = s.Gate.Last4HoursCovered || m.Last4Hours.Covers4Hours
		}
		s.Metrics = append(s.Metrics, m)
	}

	// Per-window latency extremes. Feed values measure InputPath.Feed only
	// (the same handler definition as m0-load-probe input), never a UI frame.
	for _, sample := range samples {
		if sample.WindowFeedCalls == 0 {
			continue
		}
		if sample.FeedP95Ms > s.Gate.MaxWindowFeedP95Ms {
			s.Gate.MaxWindowFeedP95Ms = sample.FeedP95Ms
		}
		if sample.FeedMaxMs > s.Gate.MaxWindowFeedMaxMs {
			s.Gate.MaxWindowFeedMaxMs = sample.FeedMaxMs
		}
		if sample.LatenessMaxMs > s.Gate.MaxWindowLatenessMaxMs {
			s.Gate.MaxWindowLatenessMaxMs = sample.LatenessMaxMs
		}
		if sample.FeedP95Ms > 16 {
			s.Gate.WindowsWithFeedP95Over16Ms++
		}
		if sample.FeedMaxMs > 16 {
			s.Gate.WindowsWithFeedMaxOver16Ms++
		}
		if sample.FeedMaxMs > 100 {
			s.Gate.WindowsWithFeedMaxOver100Ms++
		}
		if sample.LatenessMaxMs > 100 {
			s.Gate.WindowsWithLatenessOver100Ms++
		}
	}

	if s.Gate.Last4HoursCovered {
		s.Notes = append(s.Notes, "last-4h window is covered by samples")
	} else {
		s.Notes = append(s.Notes, "observed span is shorter than 4h; last_4h trends cover the available span only")
	}
	if len(samples) > 0 {
		if last := samples[len(samples)-1]; last.ElapsedSeconds >= SteadyBaselineSeconds {
			s.Notes = append(s.Notes, "steady baseline is the first sample at/after 5 minutes")
		} else {
			s.Notes = append(s.Notes, "no sample at/after 5 minutes yet; steady baseline falls back to the first sample and is not a settled baseline")
		}
	}
	s.Notes = append(s.Notes,
		"probe-only summary: no Viva window thread, UI heartbeat, real frames, multi-session connect/disconnect/record/send loop or real serial port",
		"G11 is not certified by this summary; see docs/m0/soak-8h.md for scope and remaining evidence",
	)
	return s, nil
}

type metricPoint struct {
	elapsed float64
	value   float64
}

func trendOf(pts []metricPoint) *MetricTrend {
	if len(pts) < 2 {
		return nil
	}
	first, last := pts[0], pts[len(pts)-1]
	t := &MetricTrend{
		WindowStartSeconds: first.elapsed,
		WindowEndSeconds:   last.elapsed,
		Covers4Hours:       last.elapsed-first.elapsed >= LastHoursWindowSeconds-0.5,
		Samples:            len(pts),
		First:              first.value,
		Last:               last.value,
		Min:                first.value,
		Max:                first.value,
		Delta:              last.value - first.value,
	}
	if first.value != 0 {
		t.DeltaPct = t.Delta / first.value * 100
		t.DeltaPctDefined = true
	}
	t.MonotonicNonDecreasing = true
	t.StrictlyIncreasing = true
	var meanT, meanV float64
	for i, p := range pts {
		meanT += p.elapsed
		meanV += p.value
		if p.value < t.Min {
			t.Min = p.value
		}
		if p.value > t.Max {
			t.Max = p.value
		}
		if i > 0 {
			prev := pts[i-1].value
			switch {
			case p.value > prev:
				t.IncreasingSteps++
			case p.value < prev:
				t.DecreasingSteps++
				t.MonotonicNonDecreasing = false
			default:
				t.StrictlyIncreasing = false
			}
		}
	}
	n := float64(len(pts))
	meanT /= n
	meanV /= n
	var cov, varT float64
	for _, p := range pts {
		dt := p.elapsed - meanT
		cov += dt * (p.value - meanV)
		varT += dt * dt
	}
	if varT > 0 {
		t.SlopePerHour = cov / varT * 3600
	}
	if t.DecreasingSteps > 0 {
		t.StrictlyIncreasing = false
	}
	return t
}

func readSamples(path string) ([]Sample, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	var samples []Sample
	malformed := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var s Sample
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			malformed++
			continue
		}
		samples = append(samples, s)
	}
	if err := scanner.Err(); err != nil {
		return samples, malformed, err
	}
	return samples, malformed, nil
}

// Text renders the summary for human reading.
func (s *Summary) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "soak summary: %s\n", s.OutDir)
	fmt.Fprintf(&b, "status: %s\n", s.Status)
	fmt.Fprintf(&b, "complete_8h: %v\n", s.Complete8h)
	fmt.Fprintf(&b, "observed: %.1f s (%.2f h) of required %.0f s (8 h)\n", s.ObservedSeconds, s.ObservedSeconds/3600, s.RequiredSeconds)
	fmt.Fprintf(&b, "samples: %d (malformed lines skipped: %d)\n", s.SampleCount, s.MalformedLines)
	fmt.Fprintf(&b, "started_at: %s\n", s.StartedAt)
	fmt.Fprintf(&b, "last_sample_at: %s\n", s.LastSampleAt)
	fmt.Fprintf(&b, "ended_at: %s\n", s.EndedAt)
	fmt.Fprintf(&b, "planned_end_at: %s\n", s.PlannedEndAt)
	if s.FinalPresent {
		fmt.Fprintf(&b, "final.json: present (status=%s actual=%.1f s conservation_ok=%v)\n", s.FinalStatus, s.FinalActualSeconds, s.FinalConservationOK)
	} else {
		fmt.Fprintf(&b, "final.json: absent; process_alive=%s\n", s.ProcessAlive)
	}
	fmt.Fprintf(&b, "conservation: ok=%v unexpected_lost_bytes=%d fed_bytes=%d frames=%d evicted_bytes=%d overlong_drop_bytes=%d pending_bytes=%d\n",
		s.Gate.ConservationOK, s.Gate.UnexpectedLostBytes, s.Feed.FedBytes, s.Feed.Frames, s.Feed.EvictedBytes, s.Feed.OverlongDropBytes, s.Feed.PendingBytes)
	if s.GC != nil {
		fmt.Fprintf(&b, "gc: num_gc=%d total_alloc_bytes=%d stw_p50_ms=%.4f stw_p95_ms=%.4f stw_max_ms=%.4f gc_pause_p50_ms=%.4f gc_pause_p95_ms=%.4f gc_pause_max_ms=%.4f\n",
			s.GC.NumGC, s.GC.TotalAllocBytes, s.GC.STWP50Ms, s.GC.STWP95Ms, s.GC.STWMaxMs, s.GC.GCPauseP50Ms, s.GC.GCPauseP95Ms, s.GC.GCPauseMaxMs)
	}
	fmt.Fprintf(&b, "gate indicators (probe-only): duration_8h_met=%v complete_8h=%v max_window_feed_p95_ms=%.4f max_window_feed_max_ms=%.4f max_window_lateness_max_ms=%.4f windows_feed_max_over_16ms=%d windows_feed_max_over_100ms=%d windows_lateness_max_over_100ms=%d last_4h_covered=%v\n",
		s.Gate.DurationMet, s.Gate.Complete8h, s.Gate.MaxWindowFeedP95Ms, s.Gate.MaxWindowFeedMaxMs, s.Gate.MaxWindowLatenessMaxMs,
		s.Gate.WindowsWithFeedMaxOver16Ms, s.Gate.WindowsWithFeedMaxOver100Ms, s.Gate.WindowsWithLatenessOver100Ms, s.Gate.Last4HoursCovered)
	fmt.Fprintf(&b, "metrics:\n")
	for _, m := range s.Metrics {
		fmt.Fprintf(&b, "  %-20s first=%.6g last=%.6g delta=%.6g last_vs_first_pct=%.3f steady(+5m)=%.6g (at %.0fs) last_vs_steady_pct=%.3f\n",
			m.Name, m.First, m.Last, m.Delta, m.DeltaPct, m.SteadyBaseline, m.SteadyBaselineAtSeconds, m.LastVsSteadyPct)
		if t := m.Last4Hours; t != nil {
			fmt.Fprintf(&b, "    last4h: covers=%v first=%.6g last=%.6g delta=%.6g delta_pct=%.3f slope_per_hour=%.6g monotonic_non_decreasing=%v strictly_increasing=%v steps(up/down)=%d/%d\n",
				t.Covers4Hours, t.First, t.Last, t.Delta, t.DeltaPct, t.SlopePerHour, t.MonotonicNonDecreasing, t.StrictlyIncreasing, t.IncreasingSteps, t.DecreasingSteps)
		}
	}
	for _, n := range s.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	return b.String()
}
