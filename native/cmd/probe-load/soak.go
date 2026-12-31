package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/m0soak"
	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/waveform"
)

// ---- soak (G11 harness) ----------------------------------------------------

type soakConfig struct {
	outDir           string
	duration         time.Duration
	interval         time.Duration
	rate             int
	storeLimit       int
	maxFrame         int
	sampleEvery      time.Duration
	heapProfileEvery time.Duration
	progressEvery    time.Duration
	seed             int64
	waveformChurn    int
	loadTerminal     bool
	ticks            int64
	planned          time.Duration
	plannedBytes     int64
}

func parseSoakConfig(args []string) (*soakConfig, error) {
	fs := flag.NewFlagSet("soak", flag.ContinueOnError)
	cfg := &soakConfig{}
	fs.StringVar(&cfg.outDir, "out-dir", "build/verification/soak", "output directory for JSONL/meta/final/heap profiles")
	fs.DurationVar(&cfg.duration, "duration", 8*time.Hour, "real-time soak duration (use 8h for the G11 run)")
	fs.DurationVar(&cfg.interval, "interval", 20*time.Millisecond, "feed batch cadence")
	fs.IntVar(&cfg.rate, "rate", m0probe.InputRateBytesPerSecond, "bytes per second (default 1 MiB/s)")
	fs.IntVar(&cfg.storeLimit, "store-limit", m0probe.DefaultMessageLimit, "newest-frame input ring capacity")
	fs.IntVar(&cfg.maxFrame, "max-frame", m0probe.DefaultMaxFrameBytes, "max frame payload bytes before newline")
	fs.DurationVar(&cfg.sampleEvery, "sample-every", 60*time.Second, "JSONL sample interval")
	fs.DurationVar(&cfg.heapProfileEvery, "heap-profile-every", 0, "periodic heap profile interval (0 disables periodic; a final heap.pprof is always written)")
	fs.DurationVar(&cfg.progressEvery, "progress-every", 30*time.Second, "stderr progress interval (0 disables)")
	fs.Int64Var(&cfg.seed, "seed", 1, "deterministic stream seed")
	fs.IntVar(&cfg.waveformChurn, "waveform-churn", 1000, "waveform points appended per sample to keep the 200k x 3 ring wrapping (0 disables)")
	fs.BoolVar(&cfg.loadTerminal, "load-terminal", true, "keep a loaded 5000-line terminal kernel resident")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if cfg.duration <= 0 || cfg.interval <= 0 || cfg.rate <= 0 || cfg.storeLimit <= 0 || cfg.maxFrame <= 0 || cfg.sampleEvery <= 0 {
		return nil, errors.New("duration, interval, rate, store-limit, max-frame and sample-every must be positive")
	}
	if cfg.duration < cfg.interval {
		return nil, errors.New("duration must be at least one interval")
	}
	cfg.ticks = int64(cfg.duration / cfg.interval)
	if cfg.ticks < 1 {
		return nil, errors.New("duration/interval yields zero ticks")
	}
	cfg.planned = time.Duration(cfg.ticks) * cfg.interval
	cfg.plannedBytes = cumulativeBytes(cfg.rate, cfg.interval, cfg.ticks)
	return cfg, nil
}

// cumulativeBytes is the planned byte target after tick ticks at rate*interval
// per tick. It multiplies the per-tick amount first so an 8h run
// (rate*elapsedNs would overflow int64 if multiplied naively) stays exact.
func cumulativeBytes(rate int, interval time.Duration, tick int64) int64 {
	perTick := int64(rate) * interval.Nanoseconds()
	return (perTick/int64(time.Second))*tick + ((perTick%int64(time.Second))*tick)/int64(time.Second)
}

// soakWorker owns the input path and the per-window latency buffers. Feed
// runs under the same mutex that snapshots the window so the input counters
// and latency slices are read without a data race.
type soakWorker struct {
	mu          sync.Mutex
	path        *m0probe.InputPath
	handlers    []time.Duration
	lateness    []time.Duration
	windowStart time.Time
	cumOver16   int64
	cumOver100  int64
	cumLate100  int64
	feedCalls   int64
	totalFeed   time.Duration
	maxFeed     time.Duration
	maxFeedTick int64
	maxLateness time.Duration
	maxLateTick int64
}

func (w *soakWorker) feed(batch []byte, tsMs, tick int64, lateness time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	t0 := time.Now()
	w.path.Feed(batch, tsMs)
	handler := time.Since(t0)
	w.handlers = append(w.handlers, handler)
	w.lateness = append(w.lateness, lateness)
	w.feedCalls++
	w.totalFeed += handler
	if handler > w.maxFeed {
		w.maxFeed = handler
		w.maxFeedTick = tick
	}
	if lateness > w.maxLateness {
		w.maxLateness = lateness
		w.maxLateTick = tick
	}
	if handler > 16*time.Millisecond {
		w.cumOver16++
	}
	if handler > 100*time.Millisecond {
		w.cumOver100++
	}
	if lateness > 100*time.Millisecond {
		w.cumLate100++
	}
}

func (w *soakWorker) setWindowStart(t time.Time) {
	w.mu.Lock()
	w.windowStart = t
	w.mu.Unlock()
}

type soakWindow struct {
	handlers                           []time.Duration
	lateness                           []time.Duration
	seconds                            float64
	fedBytes, frames                   int64
	evictedFrames, evictedBytes        int64
	overlongDrops, overlongDropBytes   int64
	pendingBytes, policyDroppedBytes   int64
	retainedBytes, unexpectedLostBytes int64
	storeLen, storeCap                 int
	conservationOK                     bool
	cumOver16, cumOver100, cumLate100  int64
	feedCalls                          int64
	totalFeed, maxFeed, maxLateness    time.Duration
	maxFeedTick, maxLateTick           int64
}

func (w *soakWorker) progress() (fed, frames int64, conservation bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.path.FedBytes(), w.path.Frames(), w.path.ConservationOK()
}

func (w *soakWorker) snapshot(now time.Time) soakWindow {
	w.mu.Lock()
	defer w.mu.Unlock()
	snap := soakWindow{
		handlers:            append([]time.Duration(nil), w.handlers...),
		lateness:            append([]time.Duration(nil), w.lateness...),
		cumOver16:           w.cumOver16,
		cumOver100:          w.cumOver100,
		cumLate100:          w.cumLate100,
		feedCalls:           w.feedCalls,
		totalFeed:           w.totalFeed,
		maxFeed:             w.maxFeed,
		maxFeedTick:         w.maxFeedTick,
		maxLateness:         w.maxLateness,
		maxLateTick:         w.maxLateTick,
		fedBytes:            w.path.FedBytes(),
		frames:              w.path.Frames(),
		evictedFrames:       w.path.Store().Evicted(),
		evictedBytes:        w.path.EvictedBytes(),
		overlongDrops:       w.path.OverlongDrops(),
		overlongDropBytes:   w.path.OverlongDropBytes(),
		pendingBytes:        w.path.PendingBytes(),
		policyDroppedBytes:  w.path.PolicyDroppedBytes(),
		retainedBytes:       w.path.RetainedBytes(),
		unexpectedLostBytes: w.path.UnexpectedLostBytes(),
		storeLen:            w.path.Store().Len(),
		storeCap:            w.path.Store().Cap(),
		conservationOK:      w.path.ConservationOK(),
	}
	if len(snap.handlers) > 0 && !w.windowStart.IsZero() {
		snap.seconds = now.Sub(w.windowStart).Seconds()
	}
	w.windowStart = now
	w.handlers = w.handlers[:0]
	w.lateness = w.lateness[:0]
	return snap
}

type soakCollector struct {
	worker        *soakWorker
	wave          *waveform.Buffer
	kernel        *terminal.Kernel
	churn         int
	seq           int
	haveCPU       bool
	lastCPUTime   float64
	lastCPUTimeAt time.Time
	pid           int
}

func countOver(samples []time.Duration, threshold time.Duration) int {
	n := 0
	for _, d := range samples {
		if d > threshold {
			n++
		}
	}
	return n
}

func (c *soakCollector) sample(kind string, elapsed float64, now time.Time) m0soak.Sample {
	started := time.Now()
	win := c.worker.snapshot(now)
	if c.wave != nil && c.churn > 0 {
		appendWaveformChurn(c.wave, c.churn)
	}
	// Post-GC live heap: force two collections, then read the heap.
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	s := m0soak.Sample{
		Kind:                        kind,
		Timestamp:                   now.Format(time.RFC3339Nano),
		ElapsedSeconds:              elapsed,
		HeapAllocBytes:              ms.HeapAlloc,
		HeapInuseBytes:              ms.HeapInuse,
		HeapSysBytes:                ms.HeapSys,
		HeapObjects:                 ms.HeapObjects,
		StackInuseBytes:             ms.StackInuse,
		TotalAllocBytes:             ms.TotalAlloc,
		Mallocs:                     ms.Mallocs,
		NumGC:                       ms.NumGC,
		Goroutines:                  runtime.NumGoroutine(),
		FedBytes:                    win.fedBytes,
		Frames:                      win.frames,
		EvictedFrames:               win.evictedFrames,
		EvictedBytes:                win.evictedBytes,
		OverlongDrops:               win.overlongDrops,
		OverlongDropBytes:           win.overlongDropBytes,
		PendingBytes:                win.pendingBytes,
		PolicyDroppedBytes:          win.policyDroppedBytes,
		UnexpectedLostBytes:         win.unexpectedLostBytes,
		ConservationOK:              win.conservationOK,
		StoreLen:                    win.storeLen,
		StoreCapacity:               win.storeCap,
		RetainedBytes:               win.retainedBytes,
		WindowSeconds:               win.seconds,
		WindowFeedCalls:             len(win.handlers),
		CumulativeFeedOver16Ms:      win.cumOver16,
		CumulativeFeedOver100Ms:     win.cumOver100,
		CumulativeLatenessOver100Ms: win.cumLate100,
	}

	if len(win.handlers) > 0 {
		hs := m0probe.SummarizeDurations(win.handlers)
		s.FeedP50Ms, s.FeedP95Ms, s.FeedP99Ms, s.FeedMaxMs = hs.MedianMs, hs.P95Ms, hs.P99Ms, hs.MaxMs
		s.FeedOver16Ms = countOver(win.handlers, 16*time.Millisecond)
		s.FeedOver100Ms = countOver(win.handlers, 100*time.Millisecond)
	}
	if len(win.lateness) > 0 {
		ls := m0probe.SummarizeDurations(win.lateness)
		s.LatenessP50Ms, s.LatenessP95Ms, s.LatenessMaxMs = ls.MedianMs, ls.P95Ms, ls.MaxMs
		s.LatenessOver100Ms = countOver(win.lateness, 100*time.Millisecond)
	}

	// Process-level observations. Missing tools leave *Available false.
	if rss, psCPU, cpuTime, rssOK, psCPUOK, cpuTimeOK := readPSMetrics(c.pid); rssOK || psCPUOK || cpuTimeOK {
		if rssOK {
			s.RSSBytes, s.RSSAvailable = rss, true
		}
		if psCPUOK {
			s.PSCPUPercent, s.PSCPUAvailable = psCPU, true
		}
		if cpuTimeOK {
			s.ProcCPUSecondsTotal = cpuTime
			// CPU percent over this sampling interval from the cumulative
			// ps time= field (ps %cpu alone is a decaying lifetime average).
			if c.haveCPU && now.After(c.lastCPUTimeAt) && cpuTime >= c.lastCPUTime {
				s.ProcCPUPercentInterval = (cpuTime - c.lastCPUTime) / now.Sub(c.lastCPUTimeAt).Seconds() * 100
			}
			c.lastCPUTime, c.lastCPUTimeAt, c.haveCPU = cpuTime, now, true
		}
	}
	if fp, peak, ok := m0probe.ProcessFootprint(c.pid); ok {
		s.FootprintBytes, s.FootprintPeakBytes, s.FootprintAvailable = fp, peak, true
	}
	if n, ok := countOpenFDs(c.pid); ok {
		s.OpenFDs, s.OpenFDsAvailable = n, true
	}

	gcH := m0soak.ReadHistogram("/gc/pauses:seconds")
	stwH := m0soak.ReadHistogram("/sched/pauses/stopping/gc:seconds")
	s.GCPauseP50Ms, s.GCPauseP95Ms, s.GCPauseMaxMs, s.GCPauseCount = m0soak.HistogramValues(gcH)
	s.STWP50Ms, s.STWP95Ms, s.STWMaxMs, s.STWCount = m0soak.HistogramValues(stwH)

	if c.wave != nil {
		s.WaveformPoints = c.wave.Len()
		s.WaveformChannels = c.wave.Channels()
		s.WaveformDropped = c.wave.Dropped()
		s.WaveformTotalAppended = c.wave.Total()
	}
	if c.kernel != nil {
		s.TerminalScrollbackLen = c.kernel.Snapshot().ScrollbackLen
	}

	c.seq++
	s.Seq = c.seq
	s.SampleDurationMs = float64(time.Since(started)) / float64(time.Millisecond)
	return s
}

func appendWaveformChurn(buf *waveform.Buffer, n int) {
	if buf == nil || n <= 0 {
		return
	}
	base := buf.Total()
	xs := make([]float64, n)
	c0 := make([]float64, n)
	c1 := make([]float64, n)
	c2 := make([]float64, n)
	for i := 0; i < n; i++ {
		t := float64(base + int64(i))
		xs[i] = t
		phase := t * 0.01
		c0[i] = math.Sin(phase)
		c1[i] = math.Cos(phase)
		c2[i] = 100 + 10*math.Sin(phase*0.25)
	}
	buf.Append(xs, [][]float64{c0, c1, c2})
}

func runExternalQuiet(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// readPSMetrics reads rss, the decaying lifetime %cpu and the cumulative CPU
// time (ps -o time=) of pid. ps reports RSS in KiB; time is parsed to seconds
// so the caller can compute an interval CPU percent from the delta.
func readPSMetrics(pid int) (rss int64, psCPU, cpuTimeSeconds float64, rssOK, psCPUOK, cpuTimeOK bool) {
	out, err := runExternalQuiet("ps", "-o", "rss=,%cpu=,time=", "-p", strconv.Itoa(pid))
	if err != nil {
		return 0, 0, 0, false, false, false
	}
	fields := strings.Fields(string(out))
	if len(fields) >= 1 {
		if kb, err := strconv.ParseInt(fields[0], 10, 64); err == nil && kb > 0 {
			rss, rssOK = kb*1024, true // ps reports KiB
		}
	}
	if len(fields) >= 2 {
		if v, err := strconv.ParseFloat(fields[1], 64); err == nil {
			psCPU, psCPUOK = v, true
		}
	}
	if len(fields) >= 3 {
		if v, ok := parsePSTime(fields[2]); ok {
			cpuTimeSeconds, cpuTimeOK = v, true
		}
	}
	return rss, psCPU, cpuTimeSeconds, rssOK, psCPUOK, cpuTimeOK
}

// parsePSTime parses ps -o time= output: "M:SS.cc", "HH:MM:SS" or
// "DD-HH:MM:SS" as printed by macOS/BSD and Linux ps, into seconds.
func parsePSTime(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	days := 0.0
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		d, err := strconv.Atoi(s[:idx])
		if err != nil {
			return 0, false
		}
		days = float64(d)
		s = s[idx+1:]
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	sec, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil {
		return 0, false
	}
	total := days*86400 + sec
	mult := 60.0
	for i := len(parts) - 2; i >= 0; i-- {
		v, err := strconv.ParseFloat(parts[i], 64)
		if err != nil {
			return 0, false
		}
		total += v * mult
		mult *= 60
	}
	return total, true
}

func countOpenFDs(pid int) (int, bool) {
	out, err := runExternalQuiet("lsof", "-p", strconv.Itoa(pid), "-F", "f")
	if err != nil {
		return 0, false
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 2 || line[0] != 'f' {
			continue
		}
		if _, err := strconv.Atoi(line[1:]); err == nil {
			n++
		}
	}
	return n, true
}

func writeJSONAtomicFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeSampleLine(path string, s m0soak.Sample) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	line, err := json.Marshal(s)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	_, err = f.Write(line)
	return err
}

func writeHeapProfileFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := pprof.WriteHeapProfile(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func resetTimer(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

func runSoak(args []string) error {
	cfg, err := parseSoakConfig(args)
	if err != nil {
		return err
	}
	outDir, err := filepath.Abs(cfg.outDir)
	if err != nil {
		return err
	}
	cfg.outDir = outDir
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	samplesPath := filepath.Join(outDir, m0soak.SamplesFile)
	metaPath := filepath.Join(outDir, m0soak.MetaFile)
	finalPath := filepath.Join(outDir, m0soak.FinalFile)
	for _, stale := range []string{finalPath, filepath.Join(outDir, m0soak.SummaryFile), filepath.Join(outDir, m0soak.HeapProfileFile)} {
		if err := os.Remove(stale); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	// Truncate the samples file now so a stale run's samples never mix in.
	if err := os.WriteFile(samplesPath, nil, 0o644); err != nil {
		return err
	}

	hostname, _ := os.Hostname()
	pid := os.Getpid()

	// Graceful stop on Ctrl-C/SIGTERM: finish the current tick, write the
	// final sample/final.json/heap.pprof, and exit non-zero only on error.
	// Registered before any file is written so an operator can stop the run
	// as soon as soak-meta.json exists without hitting the default handler.
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	// Resident workloads (sampler goroutine owns these after startup):
	// the input path's newest-5000 ring is the live message store; the
	// waveform ring is loaded to 200k x 3 and rewrapped by churn each sample;
	// the terminal kernel keeps a 5000-line scrollback resident when enabled.
	path := m0probe.NewInputPath(m0probe.InputOptions{StoreLimit: cfg.storeLimit, MaxFrameBytes: cfg.maxFrame})
	gen := m0probe.NewLineStream(cfg.seed)
	waveBuf := m0probe.LoadWaveform()
	var kernel *terminal.Kernel
	if cfg.loadTerminal {
		kernel = m0probe.LoadTerminal()
		defer kernel.Close()
	}
	worker := &soakWorker{path: path, windowStart: time.Now()}
	collector := &soakCollector{worker: worker, wave: waveBuf, kernel: kernel, churn: cfg.waveformChurn, pid: pid}

	// Baseline sample before the feed clock starts (elapsed 0): post-GC heap,
	// process footprint/RSS/FDs, loaded resident workload.
	baselineNow := time.Now()
	baseline := collector.sample("baseline", 0, baselineNow)
	if err := writeSampleLine(samplesPath, baseline); err != nil {
		return err
	}

	start := time.Now()
	worker.setWindowStart(start)
	plannedEnd := start.Add(cfg.planned)
	meta := m0soak.Meta{
		Probe:                   m0soak.ProbeName,
		PID:                     pid,
		OutDir:                  outDir,
		StartedAt:               start.Format(time.RFC3339Nano),
		PlannedEndAt:            plannedEnd.Format(time.RFC3339Nano),
		RequestedSeconds:        cfg.duration.Seconds(),
		Duration:                cfg.duration.String(),
		IntervalMs:              float64(cfg.interval) / float64(time.Millisecond),
		RateBytesPerSecond:      cfg.rate,
		TargetMiBPerSecond:      float64(cfg.rate) / float64(1<<20),
		SampleEverySeconds:      cfg.sampleEvery.Seconds(),
		StoreLimit:              cfg.storeLimit,
		MaxFrameBytes:           cfg.maxFrame,
		StreamSeed:              cfg.seed,
		WaveformChurnPerSample:  cfg.waveformChurn,
		LoadTerminal:            cfg.loadTerminal,
		HeapProfileEverySeconds: cfg.heapProfileEvery.Seconds(),
		ResidentWorkload: fmt.Sprintf("input ring %d newest frames from the 1 MiB/s newline stream; waveform %d-point x %d-channel ring loaded by m0probe.LoadWaveform and rewrapped by %d points/sample; terminal scrollback %d lines (m0probe.LoadTerminal=%v)",
			cfg.storeLimit, waveform.DefaultMaxHistoryPoints, 3, cfg.waveformChurn, terminal.DefaultScrollback, cfg.loadTerminal),
		GoVersion: runtime.Version(),
		GOOS:      runtime.GOOS,
		GOARCH:    runtime.GOARCH,
		NumCPU:    runtime.NumCPU(),
		Hostname:  hostname,
		Note:      "measurement scaffolding for G11; no Viva window/UI thread, no multi-session connect/disconnect/record/send loop, no real serial port",
	}
	if err := writeJSONAtomicFile(metaPath, meta); err != nil {
		return err
	}

	samplerStop := make(chan struct{})
	samplerDone := make(chan struct{})
	samplerErrCh := make(chan error, 1)
	var heapProfiles []string
	go func() {
		defer close(samplerDone)
		ticker := time.NewTicker(cfg.sampleEvery)
		defer ticker.Stop()
		var lastProfile time.Time
		for {
			select {
			case <-samplerStop:
				return
			case now := <-ticker.C:
				elapsed := now.Sub(start).Seconds()
				s := collector.sample("periodic", elapsed, now)
				if err := writeSampleLine(samplesPath, s); err != nil {
					samplerErrCh <- fmt.Errorf("write sample: %w", err)
					return
				}
				if cfg.heapProfileEvery > 0 && (lastProfile.IsZero() || now.Sub(lastProfile) >= cfg.heapProfileEvery) {
					name := "heap-" + now.Format("20060102T150405") + ".pprof"
					if err := writeHeapProfileFile(filepath.Join(outDir, name)); err == nil {
						heapProfiles = append(heapProfiles, name)
						lastProfile = now
					}
				}
			}
		}
	}()

	maxBatch := int(int64(cfg.rate)*cfg.interval.Nanoseconds()/int64(time.Second)) + 2
	batch := make([]byte, maxBatch)
	var lastEmitted int64
	ticksCompleted := int64(0)
	stoppedBySignal := false
	var fatalErr error
	nextProgress := start.Add(cfg.progressEvery)

	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

loop:
	for i := int64(1); i <= cfg.ticks; i++ {
		scheduled := start.Add(time.Duration(i) * cfg.interval)
		if d := time.Until(scheduled); d > 0 {
			resetTimer(timer, d)
			select {
			case <-timer.C:
			case <-sigCh:
				stoppedBySignal = true
				break loop
			case err := <-samplerErrCh:
				fatalErr = err
				break loop
			}
		} else {
			select {
			case <-sigCh:
				stoppedBySignal = true
				break loop
			case err := <-samplerErrCh:
				fatalErr = err
				break loop
			default:
			}
		}
		lateness := time.Since(scheduled)
		target := cumulativeBytes(cfg.rate, cfg.interval, i)
		n := int(target - lastEmitted)
		lastEmitted = target
		if n > len(batch) {
			batch = make([]byte, n)
		}
		gen.Fill(batch[:n])
		tsMs := m0probe.SyntheticEpochMs + (time.Duration(i) * cfg.interval).Milliseconds()
		worker.feed(batch[:n], tsMs, i, lateness)
		ticksCompleted = i
		if cfg.progressEvery > 0 && time.Now().After(nextProgress) {
			fed, frames, conservation := worker.progress()
			fmt.Fprintf(os.Stderr, "soak: %.0fs/%.0fs elapsed fed=%.1f MiB frames=%d conservation=%v goroutines=%d\n",
				time.Since(start).Seconds(), cfg.planned.Seconds(), float64(fed)/(1<<20),
				frames, conservation, runtime.NumGoroutine())
			nextProgress = time.Now().Add(cfg.progressEvery)
		}
	}

	close(samplerStop)
	<-samplerDone
	select {
	case err := <-samplerErrCh:
		if fatalErr == nil {
			fatalErr = err
		}
	default:
	}

	end := time.Now()
	actual := end.Sub(start)
	finalSample := collector.sample("final", actual.Seconds(), end)
	if err := writeSampleLine(samplesPath, finalSample); err != nil && fatalErr == nil {
		fatalErr = err
	}

	finalProfile := m0soak.HeapProfileFile
	profileErr := writeHeapProfileFile(filepath.Join(outDir, finalProfile))
	if profileErr == nil {
		heapProfiles = append(heapProfiles, finalProfile)
	}

	win := worker.snapshot(end)
	status := "complete"
	if stoppedBySignal {
		status = "stopped"
	}
	if fatalErr != nil {
		status = "failed"
	}
	actualMiB := float64(path.FedBytes()) / actual.Seconds() / float64(1<<20)
	framing := m0soak.Framing{
		Frames:             path.Frames(),
		PendingBytes:       path.PendingBytes(),
		RetainedFrames:     path.Store().Len(),
		RetainedBytes:      path.RetainedBytes(),
		EvictedFrames:      path.Store().Evicted(),
		EvictedBytes:       path.EvictedBytes(),
		OverlongDrops:      path.OverlongDrops(),
		OverlongDropBytes:  path.OverlongDropBytes(),
		PolicyDroppedBytes: path.PolicyDroppedBytes(),
		FramedBytes:        path.FramedBytes(),
	}
	meanFeedMs := 0.0
	if win.feedCalls > 0 {
		meanFeedMs = float64(win.totalFeed) / float64(win.feedCalls) / float64(time.Millisecond)
	}
	final := m0soak.Final{
		Probe:               m0soak.ProbeName,
		Status:              status,
		StartedAt:           start.Format(time.RFC3339Nano),
		EndedAt:             end.Format(time.RFC3339Nano),
		RequestedSeconds:    cfg.duration.Seconds(),
		ActualSeconds:       actual.Seconds(),
		PlannedSeconds:      cfg.planned.Seconds(),
		ScheduledTicks:      cfg.ticks,
		TicksCompleted:      ticksCompleted,
		FedBytes:            path.FedBytes(),
		ActualMiBPerSecond:  actualMiB,
		Framing:             framing,
		ConservationOK:      path.ConservationOK(),
		UnexpectedLostBytes: path.UnexpectedLostBytes(),
		Latency: m0soak.Latency{
			FeedCalls:         win.feedCalls,
			MeanFeedMs:        meanFeedMs,
			TotalFeedMs:       float64(win.totalFeed) / float64(time.Millisecond),
			MaxFeedMs:         float64(win.maxFeed) / float64(time.Millisecond),
			MaxFeedTick:       win.maxFeedTick,
			MaxLatenessMs:     float64(win.maxLateness) / float64(time.Millisecond),
			MaxLatenessTick:   win.maxLateTick,
			Over16MsCount:     win.cumOver16,
			Over100MsCount:    win.cumOver100,
			LatenessOver100Ms: win.cumLate100,
		},
		Exceedances: map[string]int64{
			"feed_over_16ms":      win.cumOver16,
			"feed_over_100ms":     win.cumOver100,
			"lateness_over_100ms": win.cumLate100,
		},
		RuntimeHistograms: []m0soak.Histogram{
			m0soak.ReadHistogram("/gc/pauses:seconds"),
			m0soak.ReadHistogram("/sched/pauses/stopping/gc:seconds"),
			m0soak.ReadHistogram("/sched/latencies:seconds"),
		},
		FinalSample:  finalSample,
		HeapProfiles: heapProfiles,
		Note:         "probe-only: handler/feed latency is InputPath.Feed wall time, not a Viva UI thread; this run does not certify G11",
	}
	if fatalErr != nil {
		final.Error = fatalErr.Error()
	}
	if profileErr != nil && fatalErr == nil {
		final.Error = "heap profile: " + profileErr.Error()
	}
	if err := writeJSONAtomicFile(finalPath, final); err != nil {
		if fatalErr == nil {
			fatalErr = err
		}
	}
	fmt.Fprintf(os.Stderr, "soak: status=%s ticks=%d/%d actual=%.2fs fed=%d B (%.4f MiB/s) frames=%d conservation=%v unexpected=%d heap=%d B footprint=%d B peak=%d B rss=%d B goroutines=%d fds=%d\n",
		status, ticksCompleted, cfg.ticks, actual.Seconds(), path.FedBytes(), actualMiB, path.Frames(),
		path.ConservationOK(), path.UnexpectedLostBytes(), finalSample.HeapAllocBytes, finalSample.FootprintBytes,
		finalSample.FootprintPeakBytes, finalSample.RSSBytes, finalSample.Goroutines, finalSample.OpenFDs)
	if fatalErr != nil {
		return fatalErr
	}
	if !path.ConservationOK() || path.UnexpectedLostBytes() != 0 {
		return fmt.Errorf("byte conservation failed: unexpected lost=%d conservation=%v", path.UnexpectedLostBytes(), path.ConservationOK())
	}
	return nil
}

func runSoakSummary(args []string) error {
	fs := flag.NewFlagSet("soak-summary", flag.ContinueOnError)
	dir := fs.String("dir", "/tmp/kart-m0-soak-8h", "soak output directory")
	out := fs.String("out", "", "summary JSON path (default <dir>/"+m0soak.SummaryFile+")")
	alive := fs.String("alive", "unknown", "process liveness: true|false|unknown")
	if err := fs.Parse(args); err != nil {
		return err
	}
	summary, err := m0soak.Summarize(*dir, *alive)
	if err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = filepath.Join(*dir, m0soak.SummaryFile)
	}
	if err := writeJSONAtomicFile(path, summary); err != nil {
		return err
	}
	fmt.Print(summary.Text())
	return nil
}
