package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/m0window"
)

type durationInfo struct {
	RequestedSeconds  float64 `json:"requested_seconds"`
	PlannedSeconds    float64 `json:"planned_seconds"`
	ScheduledTicks    int64   `json:"scheduled_ticks"`
	ActualSeconds     float64 `json:"actual_seconds"`
	PlannedBytes      int64   `json:"planned_bytes"`
	FedBytes          int64   `json:"fed_bytes"`
	ActualVsRequested float64 `json:"actual_vs_requested_ratio"`
}

type throughputInfo struct {
	ActualMiBPerSecond   float64 `json:"actual_mib_per_second"`
	ActualBytesPerSecond float64 `json:"actual_bytes_per_second"`
	TargetMiBPerSecond   float64 `json:"target_mib_per_second"`
	FramesPerSecond      float64 `json:"frames_per_second"`
}

type slowFeedTick struct {
	Tick       int64   `json:"tick"`
	ElapsedS   float64 `json:"elapsed_seconds"`
	LatenessMs float64 `json:"lateness_ms"`
	HandlerMs  float64 `json:"handler_ms"`
	Goroutines int     `json:"goroutines"`
	HeapAlloc  uint64  `json:"heap_alloc_bytes"`
}

type runtimeSample struct {
	Phase               string  `json:"phase,omitempty"`
	ElapsedSeconds      float64 `json:"elapsed_seconds"`
	HeapAlloc           uint64  `json:"heap_alloc_bytes"`
	HeapInuse           uint64  `json:"heap_inuse_bytes"`
	HeapObjects         uint64  `json:"heap_objects"`
	TotalAlloc          uint64  `json:"total_alloc_bytes"`
	NumGC               uint32  `json:"num_gc"`
	Goroutines          int     `json:"goroutines"`
	RSSBytes            int64   `json:"rss_bytes"`
	RSSAvailable        bool    `json:"rss_available"`
	CPUPercent          float64 `json:"ps_cpu_percent"`
	CPUSeconds          float64 `json:"process_cpu_seconds"`
	CPUSecondsAvailable bool    `json:"process_cpu_seconds_available"`
	FootprintBytes      int64   `json:"footprint_bytes"`
	FootprintPeakBytes  int64   `json:"footprint_peak_bytes"`
	FootprintAvailable  bool    `json:"footprint_available"`
}

type runtimeSummary struct {
	Samples             int    `json:"samples"`
	HeapAllocMinBytes   uint64 `json:"heap_alloc_min_bytes"`
	HeapAllocMaxBytes   uint64 `json:"heap_alloc_max_bytes"`
	HeapAllocLastBytes  uint64 `json:"heap_alloc_last_bytes"`
	HeapInuseMaxBytes   uint64 `json:"heap_inuse_max_bytes"`
	RSSMinBytes         int64  `json:"rss_min_bytes"`
	RSSMaxBytes         int64  `json:"rss_max_bytes"`
	RSSLastBytes        int64  `json:"rss_last_bytes"`
	FootprintMaxBytes   int64  `json:"footprint_max_bytes"`
	FootprintPeakBytes  int64  `json:"footprint_peak_max_bytes"`
	NumGCLast           uint32 `json:"num_gc_last"`
	TotalAllocLastBytes uint64 `json:"total_alloc_last_bytes"`
	GoroutinesMax       int    `json:"goroutines_max"`
}

type runtimeInfo struct {
	Baseline          runtimeSample     `json:"baseline"`
	End               runtimeSample     `json:"end"`
	AverageCPUPercent float64           `json:"average_cpu_percent"`
	FinalAfterGC      m0probe.MemSample `json:"final_after_gc"`
	Samples           []runtimeSample   `json:"samples"`
	Summary           runtimeSummary    `json:"summary"`
}

type feedOutcome struct {
	Err                 error                   `json:"-"`
	StartedAt           time.Time               `json:"-"`
	EndedAt             time.Time               `json:"-"`
	StartedUnixNano     int64                   `json:"started_unix_nano"`
	EndedUnixNano       int64                   `json:"ended_unix_nano"`
	Duration            durationInfo            `json:"duration"`
	Throughput          throughputInfo          `json:"throughput"`
	FedBytes            int64                   `json:"fed_bytes"`
	Conservation        m0window.Conservation   `json:"conservation"`
	FeedHandler         m0probe.DurationSummary `json:"feed_handler"`
	FeedLateness        m0probe.DurationSummary `json:"feed_lateness_vs_schedule"`
	HandlerExceedances  map[string]int          `json:"handler_exceedances"`
	LatenessExceedances map[string]int          `json:"lateness_exceedances"`
	MaxHandlerMs        float64                 `json:"max_handler_ms"`
	MaxHandlerTick      int64                   `json:"max_handler_tick"`
	MaxLatenessMs       float64                 `json:"max_lateness_ms"`
	MaxLatenessTick     int64                   `json:"max_lateness_tick"`
	SlowFeedTicks       []slowFeedTick          `json:"slow_feed_ticks"`
	Baseline            runtimeSample           `json:"baseline"`
	EndProc             runtimeSample           `json:"end_process"`
	FinalMemory         m0probe.MemSample       `json:"final_after_gc"`
	Samples             []runtimeSample         `json:"samples"`
}

// runFeed waits for the first paint, then feeds the deterministic stream at
// the requested schedule in 20 ms batches. It runs on its own goroutine, never
// on the window thread. probe.Feed is the only cross-goroutine call into the
// live input path.
func runFeed(probe *m0window.Probe, cfg config, cancel <-chan struct{}) feedOutcome {
	var out feedOutcome
	out.HandlerExceedances = map[string]int{}
	out.LatenessExceedances = map[string]int{}
	out.SlowFeedTicks = []slowFeedTick{}

	select {
	case <-probe.Ready():
	case <-cancel:
		out.Err = errors.New("cancelled before the first window paint")
		return out
	case <-time.After(cfg.readyTimeout):
		out.Err = fmt.Errorf("first window paint did not occur within %v", cfg.readyTimeout)
		return out
	}
	if !sleepInterruptible(cfg.settle, cancel) {
		out.Err = errors.New("cancelled while settling the window")
		return out
	}

	out.Baseline = sampleRuntime("before_feed", 0, true)
	out.FedBytes = 0
	out.StartedAt = time.Now()
	out.StartedUnixNano = out.StartedAt.UnixNano()
	start := out.StartedAt

	ticks := int64(cfg.duration / cfg.batch)
	planned := time.Duration(ticks) * cfg.batch
	plannedBytes := int64(cfg.rate) * planned.Nanoseconds() / int64(time.Second)
	gen := m0probe.NewLineStream(cfg.seed)
	maxBatch := int(int64(cfg.rate)*cfg.batch.Nanoseconds()/int64(time.Second)) + 2
	if maxBatch < 1 {
		maxBatch = 1
	}
	batch := make([]byte, maxBatch)
	latenessSamples := make([]time.Duration, 0, min(ticks, 1<<20))
	handlerSamples := make([]time.Duration, 0, min(ticks, 1<<20))
	slowCap := 64
	nextProgress := start.Add(cfg.progressEvery)

	sampler := newSampler(start, cfg.sampleEvery, cfg.footprintEvery)
	sampler.start()

	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	var lastEmitted int64
feedLoop:
	for i := int64(1); i <= ticks; i++ {
		scheduled := start.Add(time.Duration(i) * cfg.batch)
		if wait := time.Until(scheduled); wait > 0 {
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-cancel:
				out.Err = errors.New("cancelled during feed")
				break feedLoop
			}
		}
		lat := time.Since(scheduled)
		latenessSamples = append(latenessSamples, lat)
		if latMs := float64(lat) / float64(time.Millisecond); latMs > out.MaxLatenessMs {
			out.MaxLatenessMs = latMs
			out.MaxLatenessTick = i
		}
		target := int64(cfg.rate) * (time.Duration(i) * cfg.batch).Nanoseconds() / int64(time.Second)
		n := int(target - lastEmitted)
		lastEmitted = target
		if n > len(batch) {
			batch = make([]byte, n)
		}
		chunk := batch[:n]
		gen.Fill(chunk)
		feedStart := time.Now()
		probe.Feed(chunk, m0probe.SyntheticEpochMs+(time.Duration(i)*cfg.batch).Milliseconds())
		handler := time.Since(feedStart)
		handlerSamples = append(handlerSamples, handler)
		if h := float64(handler) / float64(time.Millisecond); h > out.MaxHandlerMs {
			out.MaxHandlerMs = h
			out.MaxHandlerTick = i
		}
		for _, th := range []struct {
			key string
			d   time.Duration
		}{
			{"over_4ms", 4 * time.Millisecond}, {"over_8ms", 8 * time.Millisecond},
			{"over_16ms", 16 * time.Millisecond}, {"over_100ms", 100 * time.Millisecond},
		} {
			if lat >= th.d {
				out.LatenessExceedances[th.key]++
			}
			if handler >= th.d {
				out.HandlerExceedances[th.key]++
			}
		}
		if (lat >= 100*time.Millisecond || handler >= 16*time.Millisecond) && len(out.SlowFeedTicks) < slowCap {
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			out.SlowFeedTicks = append(out.SlowFeedTicks, slowFeedTick{
				Tick: i, ElapsedS: (time.Duration(i) * cfg.batch).Seconds(),
				LatenessMs: float64(lat) / float64(time.Millisecond),
				HandlerMs:  float64(handler) / float64(time.Millisecond),
				Goroutines: runtime.NumGoroutine(), HeapAlloc: ms.HeapAlloc,
			})
		}
		if now := time.Now(); !now.Before(nextProgress) {
			c := probe.Conservation()
			fmt.Fprintf(os.Stderr, "g9: %.0fs/%.0fs fed=%.1f MiB frames=%d evicted=%.1f MiB pending=%d elapsed=%.2fs\n",
				(time.Duration(i) * cfg.batch).Seconds(), planned.Seconds(), float64(c.FedBytes)/(1<<20),
				c.Frames, float64(c.EvictedBytes)/(1<<20), c.PendingBytes, time.Since(start).Seconds())
			nextProgress = nextProgress.Add(cfg.progressEvery)
		}
	}
	timer.Stop()

	end := time.Now()
	out.EndedAt = end
	out.EndedUnixNano = end.UnixNano()
	actual := end.Sub(start)
	out.Samples = sampler.stop()
	out.EndProc = sampleRuntime("after_feed", actual, true)
	out.FinalMemory = m0probe.SampleMemory("after_feed_after_gc")
	out.Conservation = probe.Conservation()
	out.FedBytes = out.Conservation.FedBytes
	out.FeedHandler = probe.FeedHandlerSummary()
	out.FeedLateness = m0probe.SummarizeDurations(latenessSamples)
	_ = handlerSamples
	out.Duration = durationInfo{
		RequestedSeconds:  cfg.duration.Seconds(),
		PlannedSeconds:    planned.Seconds(),
		ScheduledTicks:    ticks,
		ActualSeconds:     actual.Seconds(),
		PlannedBytes:      plannedBytes,
		FedBytes:          out.FedBytes,
		ActualVsRequested: actual.Seconds() / cfg.duration.Seconds(),
	}
	actualS := actual.Seconds()
	out.Throughput = throughputInfo{
		ActualMiBPerSecond:   float64(out.FedBytes) / maxFloat(actualS, 0.001) / float64(1<<20),
		ActualBytesPerSecond: float64(out.FedBytes) / maxFloat(actualS, 0.001),
		TargetMiBPerSecond:   float64(cfg.rate) / float64(1<<20),
		FramesPerSecond:      float64(out.Conservation.Frames) / maxFloat(actualS, 0.001),
	}
	return out
}

func sleepInterruptible(d time.Duration, cancel <-chan struct{}) bool {
	if d <= 0 {
		select {
		case <-cancel:
			return false
		default:
			return true
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-cancel:
		return false
	}
}

// sampler observes runtime memory, RSS, CPU and (at footprintEvery) physical
// footprint from a background goroutine while the feed runs. It deliberately
// does not force a GC, so the heartbeat measurement is not perturbed by
// stop-the-world collections that a sampling helper would cause.
type sampler struct {
	startedAt      time.Time
	pid            int
	sampleEvery    time.Duration
	footprintEvery time.Duration
	stopCh         chan struct{}
	doneCh         chan struct{}
	samples        []runtimeSample
}

func newSampler(start time.Time, sampleEvery, footprintEvery time.Duration) *sampler {
	return &sampler{startedAt: start, pid: os.Getpid(), sampleEvery: sampleEvery,
		footprintEvery: footprintEvery, stopCh: make(chan struct{}), doneCh: make(chan struct{})}
}

func (s *sampler) start() {
	s.samples = make([]runtimeSample, 0, 64)
	go func() {
		defer close(s.doneCh)
		ticker := time.NewTicker(s.sampleEvery)
		defer ticker.Stop()
		lastFootprint := s.startedAt
		for {
			select {
			case <-s.stopCh:
				return
			case <-ticker.C:
				withFootprint := time.Since(lastFootprint) >= s.footprintEvery
				if withFootprint {
					lastFootprint = time.Now()
				}
				s.samples = append(s.samples, sampleRuntime("during_feed", time.Since(s.startedAt), withFootprint))
			}
		}
	}()
}

func (s *sampler) stop() []runtimeSample {
	close(s.stopCh)
	<-s.doneCh
	if s.samples == nil {
		return []runtimeSample{}
	}
	return s.samples
}

func sampleRuntime(phase string, elapsed time.Duration, withFootprint ...bool) runtimeSample {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := runtimeSample{
		Phase: phase, ElapsedSeconds: elapsed.Seconds(),
		HeapAlloc: ms.HeapAlloc, HeapInuse: ms.HeapInuse, HeapObjects: ms.HeapObjects,
		TotalAlloc: ms.TotalAlloc, NumGC: ms.NumGC, Goroutines: runtime.NumGoroutine(),
	}
	pid := os.Getpid()
	if rss, ok := m0probe.ProcessRSS(pid); ok {
		s.RSSBytes, s.RSSAvailable = rss, true
	}
	if cpuPct, cpuSec, ok := readProcessCPU(pid); ok {
		s.CPUPercent, s.CPUSeconds, s.CPUSecondsAvailable = cpuPct, cpuSec, true
	}
	if len(withFootprint) > 0 && withFootprint[0] {
		if fp, peak, ok := m0probe.ProcessFootprint(pid); ok {
			s.FootprintBytes, s.FootprintPeakBytes, s.FootprintAvailable = fp, peak, true
		}
	}
	return s
}

// readProcessCPU reads `ps -o %cpu=,cputime=` for the process. cputime is
// cumulative CPU time, so the caller can compute the average CPU over the run
// from the baseline and end samples.
func readProcessCPU(pid int) (percent float64, seconds float64, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "%cpu=,cputime=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, 0, false
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return 0, 0, false
	}
	pct, err1 := strconv.ParseFloat(fields[0], 64)
	sec, ok2 := parseCPUTime(fields[1])
	if err1 != nil || !ok2 {
		return 0, 0, false
	}
	return pct, sec, true
}

func parseCPUTime(value string) (float64, bool) {
	days := 0
	if i := strings.IndexByte(value, '-'); i >= 0 {
		d, err := strconv.Atoi(value[:i])
		if err != nil || d < 0 {
			return 0, false
		}
		days = d
		value = value[i+1:]
	}
	parts := strings.Split(value, ":")
	var h, m int
	var sec float64
	var err error
	switch len(parts) {
	case 3:
		if h, err = strconv.Atoi(parts[0]); err != nil {
			return 0, false
		}
		if m, err = strconv.Atoi(parts[1]); err != nil {
			return 0, false
		}
		if sec, err = strconv.ParseFloat(parts[2], 64); err != nil {
			return 0, false
		}
	case 2:
		if m, err = strconv.Atoi(parts[0]); err != nil {
			return 0, false
		}
		if sec, err = strconv.ParseFloat(parts[1], 64); err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return float64(days*86400+h*3600+m*60) + sec, true
}

func buildRuntimeInfo(out feedOutcome) runtimeInfo {
	info := runtimeInfo{
		Baseline: out.Baseline, End: out.EndProc, FinalAfterGC: out.FinalMemory,
		Samples: out.Samples,
	}
	if info.Samples == nil {
		info.Samples = []runtimeSample{}
	}
	actual := out.EndedAt.Sub(out.StartedAt)
	if out.Baseline.CPUSecondsAvailable && out.EndProc.CPUSecondsAvailable && actual > 0 {
		info.AverageCPUPercent = (out.EndProc.CPUSeconds - out.Baseline.CPUSeconds) / actual.Seconds() * 100
	}
	all := make([]runtimeSample, 0, len(info.Samples)+2)
	all = append(all, out.Baseline)
	all = append(all, info.Samples...)
	all = append(all, out.EndProc)
	sum := runtimeSummary{Samples: len(info.Samples)}
	first := true
	for _, s := range all {
		if s.Phase == "" && s.HeapAlloc == 0 {
			continue
		}
		if first {
			sum.HeapAllocMinBytes, sum.HeapAllocMaxBytes, sum.HeapAllocLastBytes = s.HeapAlloc, s.HeapAlloc, s.HeapAlloc
			sum.RSSMinBytes, sum.RSSMaxBytes, sum.RSSLastBytes = s.RSSBytes, s.RSSBytes, s.RSSBytes
			first = false
		} else {
			if s.HeapAlloc < sum.HeapAllocMinBytes {
				sum.HeapAllocMinBytes = s.HeapAlloc
			}
			if s.HeapAlloc > sum.HeapAllocMaxBytes {
				sum.HeapAllocMaxBytes = s.HeapAlloc
			}
			sum.HeapAllocLastBytes = s.HeapAlloc
			if s.RSSBytes > 0 {
				if sum.RSSMinBytes == 0 || s.RSSBytes < sum.RSSMinBytes {
					sum.RSSMinBytes = s.RSSBytes
				}
				if s.RSSBytes > sum.RSSMaxBytes {
					sum.RSSMaxBytes = s.RSSBytes
				}
				sum.RSSLastBytes = s.RSSBytes
			}
		}
		if s.HeapInuse > sum.HeapInuseMaxBytes {
			sum.HeapInuseMaxBytes = s.HeapInuse
		}
		if s.FootprintAvailable && s.FootprintBytes > sum.FootprintMaxBytes {
			sum.FootprintMaxBytes = s.FootprintBytes
		}
		if s.FootprintAvailable && s.FootprintPeakBytes > sum.FootprintPeakBytes {
			sum.FootprintPeakBytes = s.FootprintPeakBytes
		}
		sum.NumGCLast = s.NumGC
		sum.TotalAllocLastBytes = s.TotalAlloc
		if s.Goroutines > sum.GoroutinesMax {
			sum.GoroutinesMax = s.Goroutines
		}
	}
	info.Summary = sum
	return info
}
