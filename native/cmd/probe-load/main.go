// Command probe-load is the M0 load probe for docs/m0/m0-load-probe.md. It is
// measurement scaffolding, not a P0 product feature: it loads the M0 message,
// waveform and terminal workloads, and runs the 1 MiB/s framed input probe.
//
// Usage:
//
//	probe-load messages [-trials N] [-out result.json]
//	probe-load combined [-out result.json]
//	probe-load input [-duration 10m] [-interval 20ms] [-rate 1048576] [-out result.json]
//	probe-load page [-out result.json]
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
)

type envInfo struct {
	GOOS       string `json:"goos"`
	GOARCH     string `json:"goarch"`
	GoVersion  string `json:"go_version"`
	NumCPU     int    `json:"num_cpu"`
	GOMAXPROCS int    `json:"gomaxprocs"`
	StartedAt  string `json:"started_at"`
}

func runtimeEnv() envInfo {
	return envInfo{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		GoVersion:  runtime.Version(),
		NumCPU:     runtime.NumCPU(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		StartedAt:  time.Now().Format(time.RFC3339Nano),
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: probe-load <messages|combined|input|page> [flags]")
		os.Exit(2)
	}
	mode := os.Args[1]
	args := os.Args[2:]
	var err error
	switch mode {
	case "messages":
		err = runMessages(args)
	case "combined":
		err = runCombined(args)
	case "input":
		err = runInput(args)
	case "page":
		err = runPage(args)
	default:
		err = fmt.Errorf("unknown mode %q (want messages, combined, input or page)", mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe-load:", err)
		os.Exit(1)
	}
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ---- messages -------------------------------------------------------------

type messageWorkloadInfo struct {
	Capacity              int   `json:"capacity"`
	Messages              int   `json:"messages"`
	RetainedBytes         int64 `json:"retained_bytes"`
	EvictedMessages       int64 `json:"evicted_messages"`
	EvictedBytes          int64 `json:"evicted_bytes"`
	TypicalMessageBytes   []int `json:"typical_message_bytes"`
	LongFrameIndex        int   `json:"long_frame_index"`
	LongFrameRawBytes     int   `json:"long_frame_raw_bytes"`
	LongFramePreviewBytes int   `json:"long_frame_preview_bytes"`
}

type messagesResult struct {
	Probe        string                             `json:"probe"`
	Env          envInfo                            `json:"env"`
	Workload     messageWorkloadInfo                `json:"workload"`
	Memory       []m0probe.MemSample                `json:"memory"`
	Operations   map[string]m0probe.DurationSummary `json:"operations"`
	SearchCounts map[string]int                     `json:"search_counts"`
}

func runMessages(args []string) error {
	fs := flag.NewFlagSet("messages", flag.ContinueOnError)
	trials := fs.Int("trials", 7, "append trials")
	opTrials := fs.Int("op-trials", 20, "search/derived-view/clear trials")
	out := fs.String("out", "", "output JSON file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *trials < 1 || *opTrials < 1 {
		return errors.New("-trials and -op-trials must be positive")
	}

	ops := map[string]m0probe.DurationSummary{}
	counts := map[string]int{}

	// Append of the full 5000-message workload, including payload allocation
	// (the store keeps the caller's raw slice as the one copy).
	appendSamples := make([]time.Duration, 0, *trials)
	for t := 0; t < *trials; t++ {
		store := m0probe.NewStore(m0probe.DefaultMessageLimit)
		start := time.Now()
		m0probe.LoadMessages(store)
		appendSamples = append(appendSamples, time.Since(start))
	}
	ops["append_5000_messages"] = m0probe.SummarizeDurations(appendSamples)

	// Build one store for search and derived-view timings. The search result
	// counts are asserted here as a sanity check of the workload.
	store := m0probe.NewStore(m0probe.DefaultMessageLimit)
	m0probe.LoadMessages(store)
	longMsg, ok := store.At(2500)
	if !ok || !longMsg.Collapsed() {
		return errors.New("workload is missing the 8192 B long frame at index 2500")
	}

	measure := func(name string, n int, fn func()) {
		for i := 0; i < 2; i++ { // warm up
			fn()
		}
		samples := make([]time.Duration, 0, n)
		for i := 0; i < n; i++ {
			start := time.Now()
			fn()
			samples = append(samples, time.Since(start))
		}
		ops[name] = m0probe.SummarizeDurations(samples)
	}

	measure("search_text_one_match", *opTrials, func() { counts["search_text_one_match"] = len(store.SearchText("frame-2500")) })
	measure("search_text_all_5000", *opTrials, func() { counts["search_text_all_5000"] = len(store.SearchText("frame-")) })
	measure("search_bytes_one_match", *opTrials, func() { counts["search_bytes_one_match"] = len(store.SearchBytes([]byte("frame-2500"))) })
	measure("ascii_view_long_8192b", *opTrials, func() { _ = m0probe.ASCIIView(longMsg.Raw) })
	measure("hex_view_long_8192b", *opTrials, func() { _ = m0probe.HexView(longMsg.Raw) })

	// Clear: build a full ring outside the timer, then time Clear alone.
	clearSamples := make([]time.Duration, 0, *opTrials)
	for t := 0; t < *opTrials; t++ {
		s := m0probe.NewStore(m0probe.DefaultMessageLimit)
		m0probe.LoadMessages(s)
		start := time.Now()
		s.Clear()
		clearSamples = append(clearSamples, time.Since(start))
		_ = s
	}
	ops["clear_ring_5000"] = m0probe.SummarizeDurations(clearSamples)

	// Memory: drop the timed stores, collect, then build the measured store.
	store = nil
	clearSamples = nil
	appendSamples = nil
	baseline := m0probe.SampleMemory("baseline_after_ops")
	measured := m0probe.NewStore(m0probe.DefaultMessageLimit)
	m0probe.LoadMessages(measured)
	after := m0probe.SampleMemory("messages_5000")
	if measured.Len() != 5000 || measured.Evicted() != 0 {
		return fmt.Errorf("measured store len=%d evicted=%d", measured.Len(), measured.Evicted())
	}

	result := messagesResult{
		Probe: "messages_5000",
		Env:   runtimeEnv(),
		Workload: messageWorkloadInfo{
			Capacity:              measured.Cap(),
			Messages:              measured.Len(),
			RetainedBytes:         measured.RetainedBytes(),
			EvictedMessages:       measured.Evicted(),
			EvictedBytes:          measured.EvictedBytes(),
			TypicalMessageBytes:   []int{32, 64, 96, 128},
			LongFrameIndex:        2500,
			LongFrameRawBytes:     m0probe.LongMessageBytes,
			LongFramePreviewBytes: m0probe.CollapsePreviewBytes,
		},
		Memory:       []m0probe.MemSample{baseline, after},
		Operations:   ops,
		SearchCounts: counts,
	}
	if err := writeJSON(*out, result); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "messages: heap=%d B (delta %d B) footprint=%d B (peak %d B) rss=%d B; append median=%.3f ms; search_text_all median=%.3f ms\n",
		after.HeapAlloc, int64(after.HeapAlloc)-int64(baseline.HeapAlloc), after.FootprintBytes, after.FootprintPeakBytes, after.RSSBytes,
		ops["append_5000_messages"].MedianMs, ops["search_text_all_5000"].MedianMs)
	return nil
}

// ---- combined -------------------------------------------------------------

type waveformInfo struct {
	Points      int      `json:"retained_points"`
	Capacity    int      `json:"capacity_per_channel"`
	Channels    int      `json:"channels"`
	Total       int64    `json:"appended_points"`
	Dropped     int64    `json:"dropped_points"`
	MemoryBytes int64    `json:"column_storage_bytes"`
	Labels      []string `json:"labels"`
}

type terminalInfo struct {
	Cols          int  `json:"cols"`
	Rows          int  `json:"rows"`
	ScrollbackLen int  `json:"scrollback_len"`
	ScrollbackCap int  `json:"scrollback_cap"`
	ColoredCJK    bool `json:"colored_cjk_emoji_payload"`
}

type combinedResult struct {
	Probe    string              `json:"probe"`
	Env      envInfo             `json:"env"`
	Memory   []m0probe.MemSample `json:"memory"`
	Messages messageWorkloadInfo `json:"messages"`
	Waveform waveformInfo        `json:"waveform"`
	Terminal terminalInfo        `json:"terminal"`
}

func runCombined(args []string) error {
	fs := flag.NewFlagSet("combined", flag.ContinueOnError)
	out := fs.String("out", "", "output JSON file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	env := runtimeEnv()
	baseline := m0probe.SampleMemory("baseline")

	messages := m0probe.NewStore(m0probe.DefaultMessageLimit)
	m0probe.LoadMessages(messages)
	afterMessages := m0probe.SampleMemory("messages_5000")

	waveBuf := m0probe.LoadWaveform()
	afterWaveform := m0probe.SampleMemory("messages_5000_waveform_200k_x3")

	kernel := m0probe.LoadTerminal()
	defer kernel.Close()
	afterAll := m0probe.SampleMemory("combined_messages_waveform_terminal")
	snap := kernel.Snapshot()
	if messages.Len() != 5000 || waveBuf.Len() != 200000 || waveBuf.Channels() != 3 || snap.ScrollbackLen != 5000 {
		return fmt.Errorf("combined preconditions failed: messages=%d waveform=%d/%d channels scrollback=%d",
			messages.Len(), waveBuf.Len(), waveBuf.Channels(), snap.ScrollbackLen)
	}

	result := combinedResult{
		Probe:  "combined_5000_messages_200k_waveform_5000_terminal_lines",
		Env:    env,
		Memory: []m0probe.MemSample{baseline, afterMessages, afterWaveform, afterAll},
		Messages: messageWorkloadInfo{
			Capacity:              messages.Cap(),
			Messages:              messages.Len(),
			RetainedBytes:         messages.RetainedBytes(),
			EvictedMessages:       messages.Evicted(),
			EvictedBytes:          messages.EvictedBytes(),
			TypicalMessageBytes:   []int{32, 64, 96, 128},
			LongFrameIndex:        2500,
			LongFrameRawBytes:     m0probe.LongMessageBytes,
			LongFramePreviewBytes: m0probe.CollapsePreviewBytes,
		},
		Waveform: waveformInfo{
			Points:      waveBuf.Len(),
			Capacity:    waveBuf.Cap(),
			Channels:    waveBuf.Channels(),
			Total:       waveBuf.Total(),
			Dropped:     waveBuf.Dropped(),
			MemoryBytes: waveBuf.MemoryBytes(),
			Labels:      waveBuf.Labels(),
		},
		Terminal: terminalInfo{
			Cols:          snap.Cols,
			Rows:          snap.Rows,
			ScrollbackLen: snap.ScrollbackLen,
			ScrollbackCap: 5000,
			ColoredCJK:    true,
		},
	}
	if err := writeJSON(*out, result); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "combined: heap baseline=%d B messages=%d B +waveform=%d B +terminal=%d B; footprint=%d B (peak %d B) rss=%d B\n",
		baseline.HeapAlloc, afterMessages.HeapAlloc, afterWaveform.HeapAlloc, afterAll.HeapAlloc,
		afterAll.FootprintBytes, afterAll.FootprintPeakBytes, afterAll.RSSBytes)
	return nil
}

// ---- input (1 MiB/s) ------------------------------------------------------

type runtimeSample struct {
	ElapsedSeconds float64 `json:"elapsed_s"`
	HeapAlloc      uint64  `json:"heap_alloc_bytes"`
	HeapInuse      uint64  `json:"heap_inuse_bytes"`
	HeapSys        uint64  `json:"heap_sys_bytes"`
	TotalAlloc     uint64  `json:"total_alloc_bytes"`
	NumGC          uint32  `json:"num_gc"`
	Goroutines     int     `json:"goroutines"`
	RSSBytes       int64   `json:"rss_bytes"`
	FootprintBytes int64   `json:"footprint_bytes,omitempty"`
}

type sampler struct {
	every          time.Duration
	footprintEvery time.Duration
	start          time.Time
	mu             sync.Mutex
	samples        []runtimeSample
	stopCh         chan struct{}
	doneCh         chan struct{}
}

func newSampler(every time.Duration, start time.Time) *sampler {
	return &sampler{
		every:          every,
		footprintEvery: 30 * time.Second,
		start:          start,
		stopCh:         make(chan struct{}),
		doneCh:         make(chan struct{}),
	}
}

func (s *sampler) run() {
	defer close(s.doneCh)
	if s.every <= 0 {
		return
	}
	ticker := time.NewTicker(s.every)
	defer ticker.Stop()
	lastFootprint := time.Now()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			sample := runtimeSample{
				ElapsedSeconds: now.Sub(s.start).Seconds(),
				HeapAlloc:      ms.HeapAlloc,
				HeapInuse:      ms.HeapInuse,
				HeapSys:        ms.HeapSys,
				TotalAlloc:     ms.TotalAlloc,
				NumGC:          ms.NumGC,
				Goroutines:     runtime.NumGoroutine(),
			}
			if rss, ok := m0probe.ProcessRSS(os.Getpid()); ok {
				sample.RSSBytes = rss
			}
			if now.Sub(lastFootprint) >= s.footprintEvery {
				if fp, _, ok := m0probe.ProcessFootprint(os.Getpid()); ok {
					sample.FootprintBytes = fp
				}
				lastFootprint = now
			}
			s.mu.Lock()
			s.samples = append(s.samples, sample)
			s.mu.Unlock()
		}
	}
}

func (s *sampler) result() []runtimeSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]runtimeSample(nil), s.samples...)
}

type inputResult struct {
	Probe          string                             `json:"probe"`
	Env            envInfo                            `json:"env"`
	Configuration  map[string]any                     `json:"configuration"`
	Duration       map[string]any                     `json:"duration"`
	Throughput     map[string]any                     `json:"throughput"`
	Framing        map[string]any                     `json:"framing"`
	Latency        map[string]m0probe.DurationSummary `json:"latency_ms"`
	MemoryFinal    m0probe.MemSample                  `json:"memory_final"`
	MemorySamples  []runtimeSample                    `json:"memory_samples"`
	MemorySummary  map[string]any                     `json:"memory_summary"`
	ConservationOK bool                               `json:"conservation_ok"`
	UnexpectedLost int64                              `json:"unexpected_lost_bytes"`
}

func runInput(args []string) error {
	fs := flag.NewFlagSet("input", flag.ContinueOnError)
	duration := fs.Duration("duration", 10*time.Minute, "real-time feed duration")
	interval := fs.Duration("interval", 20*time.Millisecond, "feed batch cadence")
	rate := fs.Int("rate", m0probe.InputRateBytesPerSecond, "bytes per second (default 1 MiB/s)")
	storeLimit := fs.Int("store-limit", m0probe.DefaultMessageLimit, "newest-frame ring capacity")
	maxFrame := fs.Int("max-frame", m0probe.DefaultMaxFrameBytes, "max frame payload bytes before newline")
	sampleEvery := fs.Duration("sample-every", 5*time.Second, "memory sample interval (0 disables)")
	seed := fs.Int64("seed", 1, "deterministic stream seed")
	out := fs.String("out", "", "output JSON file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *duration <= 0 || *interval <= 0 || *rate <= 0 || *storeLimit <= 0 || *maxFrame <= 0 {
		return errors.New("duration, interval, rate, store-limit and max-frame must be positive")
	}
	ticks := int64(*duration / *interval)
	if ticks < 1 {
		return errors.New("duration must be at least one interval")
	}
	planned := time.Duration(ticks) * *interval
	plannedBytes := int64(*rate) * planned.Nanoseconds() / int64(time.Second)

	path := m0probe.NewInputPath(m0probe.InputOptions{StoreLimit: *storeLimit, MaxFrameBytes: *maxFrame})
	gen := m0probe.NewLineStream(*seed)
	start := time.Now()
	smp := newSampler(*sampleEvery, start)
	go smp.run()

	maxBatch := int(int64(*rate)*(*interval).Nanoseconds()/int64(time.Second)) + 2
	batch := make([]byte, maxBatch)
	handlerSamples := make([]time.Duration, 0, ticks)
	latenessSamples := make([]time.Duration, 0, ticks)
	var lastEmitted int64
	nextProgress := start.Add(30 * time.Second)
	timer := time.NewTimer(0)
	<-timer.C
	for i := int64(1); i <= ticks; i++ {
		scheduled := start.Add(time.Duration(i) * *interval)
		if d := time.Until(scheduled); d > 0 {
			timer.Reset(d)
			<-timer.C
		}
		latenessSamples = append(latenessSamples, time.Since(scheduled))
		target := int64(*rate) * (time.Duration(i) * *interval).Nanoseconds() / int64(time.Second)
		n := int(target - lastEmitted)
		lastEmitted = target
		if n > len(batch) {
			batch = make([]byte, n)
		}
		chunk := batch[:n]
		gen.Fill(chunk)
		frameStart := time.Now()
		path.Feed(chunk, m0probe.SyntheticEpochMs+(time.Duration(i)**interval).Milliseconds())
		handlerSamples = append(handlerSamples, time.Since(frameStart))
		if time.Now().After(nextProgress) {
			fmt.Fprintf(os.Stderr, "input: %.0fs/%.0fs fed=%.1f MiB frames=%d evicted=%.1f MiB elapsed=%.2fs\n",
				(time.Duration(i) * *interval).Seconds(), planned.Seconds(), float64(path.FedBytes())/(1<<20),
				path.Frames(), float64(path.EvictedBytes())/(1<<20), time.Since(start).Seconds())
			nextProgress = nextProgress.Add(30 * time.Second)
		}
	}
	actual := time.Since(start)
	close(smp.stopCh)
	<-smp.doneCh
	final := m0probe.SampleMemory("input_final_after_gc")
	samples := smp.result()

	handler := m0probe.SummarizeDurations(handlerSamples)
	lateness := m0probe.SummarizeDurations(latenessSamples)
	fed := path.FedBytes()
	rateMiB := float64(fed) / actual.Seconds() / float64(1<<20)
	result := inputResult{
		Probe: "input_1mib_s",
		Env:   runtimeEnv(),
		Configuration: map[string]any{
			"target_bytes_per_second": *rate,
			"target_mib_per_second":   float64(*rate) / float64(1<<20),
			"batch_interval_ms":       float64(*interval) / float64(time.Millisecond),
			"store_limit_messages":    *storeLimit,
			"max_frame_bytes":         *maxFrame,
			"sample_every_ms":         float64(*sampleEvery) / float64(time.Millisecond),
			"stream_seed":             *seed,
			"generator":               "newline-delimited ASCII frames cycling 32/48/64/80/96/112/128 B; batches split frames arbitrarily",
		},
		Duration: map[string]any{
			"requested_seconds":         duration.Seconds(),
			"planned_seconds":           planned.Seconds(),
			"scheduled_ticks":           ticks,
			"actual_seconds":            actual.Seconds(),
			"planned_bytes":             plannedBytes,
			"fed_bytes":                 fed,
			"actual_vs_requested_ratio": actual.Seconds() / duration.Seconds(),
		},
		Throughput: map[string]any{
			"actual_mib_per_second":   rateMiB,
			"actual_bytes_per_second": float64(fed) / actual.Seconds(),
			"target_mib_per_second":   float64(*rate) / float64(1<<20),
			"frames_per_second":       float64(path.Frames()) / actual.Seconds(),
		},
		Framing: map[string]any{
			"frames":               path.Frames(),
			"pending_bytes":        path.PendingBytes(),
			"retained_frames":      path.Store().Len(),
			"retained_bytes":       path.RetainedBytes(),
			"evicted_frames":       path.Store().Evicted(),
			"evicted_bytes":        path.EvictedBytes(),
			"overlong_drops":       path.OverlongDrops(),
			"overlong_drop_bytes":  path.OverlongDropBytes(),
			"policy_dropped_bytes": path.PolicyDroppedBytes(),
			"framed_bytes":         path.FramedBytes(),
		},
		Latency: map[string]m0probe.DurationSummary{
			"handler_block_approximation": handler,
			"feed_lateness_vs_schedule":   lateness,
		},
		MemoryFinal:    final,
		MemorySamples:  samples,
		MemorySummary:  summarizeMemorySamples(samples),
		ConservationOK: path.ConservationOK(),
		UnexpectedLost: path.UnexpectedLostBytes(),
	}
	if err := writeJSON(*out, result); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "input: planned=%.0fs actual=%.2fs fed=%d B (%.4f MiB/s) frames=%d handler p95=%.4f ms max=%.4f ms lateness max=%.4f ms evicted=%.1f MiB overlong=%.1f MiB pending=%d conservation=%v unexpected=%d heap=%d B footprint=%d B peak=%d B rss=%d B\n",
		planned.Seconds(), actual.Seconds(), fed, rateMiB, path.Frames(),
		handler.P95Ms, handler.MaxMs, lateness.MaxMs, float64(path.EvictedBytes())/(1<<20), float64(path.OverlongDropBytes())/(1<<20),
		path.PendingBytes(), path.ConservationOK(), path.UnexpectedLostBytes(),
		final.HeapAlloc, final.FootprintBytes, final.FootprintPeakBytes, final.RSSBytes)
	if !path.ConservationOK() || path.UnexpectedLostBytes() != 0 {
		return fmt.Errorf("byte conservation failed: unexpected lost=%d conservation=%v", path.UnexpectedLostBytes(), path.ConservationOK())
	}
	return nil
}

func summarizeMemorySamples(samples []runtimeSample) map[string]any {
	if len(samples) == 0 {
		return map[string]any{"samples": 0}
	}
	minHeap, maxHeap := samples[0].HeapAlloc, samples[0].HeapAlloc
	minRSS, maxRSS := samples[0].RSSBytes, samples[0].RSSBytes
	maxFoot := int64(0)
	maxGC := samples[0].NumGC
	maxG := samples[0].Goroutines
	for _, s := range samples {
		minHeap = min(minHeap, s.HeapAlloc)
		maxHeap = max(maxHeap, s.HeapAlloc)
		minRSS = min(minRSS, s.RSSBytes)
		maxRSS = max(maxRSS, s.RSSBytes)
		maxFoot = max(maxFoot, s.FootprintBytes)
		maxGC = max(maxGC, s.NumGC)
		maxG = max(maxG, s.Goroutines)
	}
	last := samples[len(samples)-1]
	return map[string]any{
		"samples":               len(samples),
		"heap_alloc_min_bytes":  minHeap,
		"heap_alloc_max_bytes":  maxHeap,
		"heap_alloc_end_bytes":  last.HeapAlloc,
		"rss_min_bytes":         minRSS,
		"rss_max_bytes":         maxRSS,
		"rss_end_bytes":         last.RSSBytes,
		"footprint_max_bytes":   maxFoot,
		"num_gc_end":            last.NumGC,
		"goroutines_max":        maxG,
		"total_alloc_end_bytes": last.TotalAlloc,
	}
}
