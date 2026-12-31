// Command probe-window-load is the G9 real-window load probe for
// docs/m0/g9-window-thread.md. It is measurement scaffolding, not a P0 product
// feature: a real Viva window (or, with -headless, the CPU-side driver) paints
// the live m0window probe page at 60 Hz while a background goroutine feeds
// 1 MiB/s through the m0probe newline-framed input path and updates the
// resident waveform/terminal loads.
//
// Usage:
//
//	VIVA_TRACE=1 probe-window-load -duration 10m -out result.json -trace-file trace.log
//	probe-window-load -headless -duration 15s -out headless.json
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/m0window"
	"github.com/kali20177/kart/native/internal/waveform"
)

const (
	probeVersion = "g9-window-thread-v1"
	gateDuration = 10 * time.Minute
)

type config struct {
	duration       time.Duration
	rate           int
	batch          time.Duration
	heartbeat      time.Duration
	seed           int64
	out            string
	traceFile      string
	settle         time.Duration
	sampleEvery    time.Duration
	footprintEvery time.Duration
	progressEvery  time.Duration
	readyTimeout   time.Duration
	headless       bool
}

func parse() (config, error) {
	var c config
	fs := flag.NewFlagSet("probe-window-load", flag.ContinueOnError)
	fs.DurationVar(&c.duration, "duration", 10*time.Minute, "real-time feed duration (G9 requires 10m)")
	fs.IntVar(&c.rate, "rate", m0probe.InputRateBytesPerSecond, "bytes per second (default 1 MiB/s)")
	fs.DurationVar(&c.batch, "batch", 20*time.Millisecond, "feed batch cadence")
	fs.DurationVar(&c.heartbeat, "heartbeat", time.Second/60, "window-thread heartbeat target interval")
	fs.Int64Var(&c.seed, "seed", 1, "deterministic stream seed")
	fs.StringVar(&c.out, "out", "", "output JSON file (default stdout)")
	fs.StringVar(&c.traceFile, "trace-file", "", "capture VIVA_TRACE stderr lines to this file and summarize them (needs VIVA_TRACE=1 in the environment)")
	fs.DurationVar(&c.settle, "settle", 2*time.Second, "idle window settle time after first paint before feeding")
	fs.DurationVar(&c.sampleEvery, "sample-every", 10*time.Second, "runtime/RSS/CPU sample interval")
	fs.DurationVar(&c.footprintEvery, "footprint-every", 60*time.Second, "macOS footprint sample interval")
	fs.DurationVar(&c.progressEvery, "progress-every", 30*time.Second, "progress log interval")
	fs.DurationVar(&c.readyTimeout, "ready-timeout", 30*time.Second, "wait for first paint before giving up")
	fs.BoolVar(&c.headless, "headless", false, "use app.Driver CPU-side painting (not a real window; never certifies G9)")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return c, err
	}
	if fs.NArg() != 0 {
		return c, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	switch {
	case c.duration <= 0:
		return c, errors.New("-duration must be positive")
	case c.rate <= 0:
		return c, errors.New("-rate must be positive")
	case c.batch <= 0 || c.duration < c.batch:
		return c, errors.New("-batch must be positive and <= -duration")
	case c.heartbeat <= 0:
		return c, errors.New("-heartbeat must be positive")
	case c.settle < 0 || c.sampleEvery <= 0 || c.footprintEvery <= 0 || c.progressEvery <= 0 || c.readyTimeout <= 0:
		return c, errors.New("settle must be >= 0 and the other intervals positive")
	}
	return c, nil
}

func main() {
	// macOS window backends need the main goroutine on the main thread.
	runtime.LockOSThread()
	cfg, err := parse()
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe-window-load:", err)
		os.Exit(2)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "probe-window-load:", err)
		os.Exit(1)
	}
}

// lockedWriter serializes writes from the window-thread trace and the feeder's
// progress messages into stderr and the trace file.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// setupTrace tees os.Stderr into path. frametrace captures os.Stderr when the
// window opens, and os.Stderr is an *os.File, so the tee is a pipe drained by
// a copier goroutine. The returned restore is idempotent and waits until the
// trace file is complete, after which the caller can open and parse it.
func setupTrace(path string) (restore func(), err error) {
	if path == "" {
		return func() {}, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	orig := os.Stderr
	os.Stderr = pw
	copyDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(&lockedWriter{w: io.MultiWriter(orig, f)}, pr)
		close(copyDone)
	}()
	var once sync.Once
	restore = func() {
		once.Do(func() {
			os.Stderr = orig
			_ = pw.Close()
			<-copyDone
			_ = pr.Close()
			_ = f.Sync()
			_ = f.Close()
		})
	}
	return restore, nil
}

type envInfo struct {
	GOOS       string `json:"goos"`
	GOARCH     string `json:"goarch"`
	GoVersion  string `json:"go_version"`
	NumCPU     int    `json:"num_cpu"`
	GOMAXPROCS int    `json:"gomaxprocs"`
	StartedAt  string `json:"started_at"`
	Host       string `json:"host"`
	OSVersion  string `json:"os_version"`
}

func runtimeEnv() envInfo {
	return envInfo{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		GoVersion:  runtime.Version(),
		NumCPU:     runtime.NumCPU(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		StartedAt:  time.Now().Format(time.RFC3339Nano),
		Host:       runtimeHost(),
		OSVersion:  runtimeOSVersion(),
	}
}

func configInfo(c config, mode string) map[string]any {
	return map[string]any{
		"probe_version":             probeVersion,
		"mode":                      mode,
		"duration_seconds":          c.duration.Seconds(),
		"rate_bytes_per_second":     c.rate,
		"rate_mib_per_second":       float64(c.rate) / float64(1<<20),
		"batch_interval_seconds":    c.batch.Seconds(),
		"heartbeat_interval_ms":     float64(c.heartbeat) / float64(time.Millisecond),
		"heartbeat_target_hz":       1 / c.heartbeat.Seconds(),
		"sleep_settle_seconds":      c.settle.Seconds(),
		"sample_every_seconds":      c.sampleEvery.Seconds(),
		"footprint_every_seconds":   c.footprintEvery.Seconds(),
		"seed":                      c.seed,
		"store_limit_messages":      m0probe.DefaultMessageLimit,
		"max_frame_bytes":           m0probe.DefaultMaxFrameBytes,
		"waveform_resident_points":  waveform.DefaultMaxHistoryPoints,
		"terminal_resident_lines":   5000,
		"window_title":              m0window.WindowTitle,
		"window_width":              m0window.WindowWidth,
		"window_height":             m0window.WindowHeight,
		"viva_trace_env":            os.Getenv("VIVA_TRACE") != "" && os.Getenv("VIVA_TRACE") != "0",
		"trace_file_requested":      c.traceFile != "",
		"generator":                 "m0probe.LineStream newline-delimited ASCII frames cycling 32/48/64/80/96/112/128 B; 20 ms batches split frames arbitrarily",
		"waveform_update_per_batch": 32,
		"terminal_line_per_batch":   1,
		"trace_capture_note":        "VIVA_TRACE=1 must be present in the environment before process start; frametrace reads it at package init",
	}
}

type result struct {
	Probe            string                    `json:"probe"`
	Env              envInfo                   `json:"env"`
	Configuration    map[string]any            `json:"configuration"`
	StartedAt        string                    `json:"started_at"`
	FinishedAt       string                    `json:"finished_at"`
	TotalWallSeconds float64                   `json:"total_wall_seconds"`
	Feed             feedOutcome               `json:"feed"`
	Conservation     m0window.Conservation     `json:"conservation"`
	Heartbeat        m0window.HeartbeatSummary `json:"heartbeat"`
	Trace            m0window.TraceSummary     `json:"trace"`
	WindowThread     windowThreadBlock         `json:"window_thread_block"`
	Runtime          runtimeInfo               `json:"runtime"`
	Assessment       assessment                `json:"assessment"`
	Notes            []string                  `json:"notes"`
}

type windowThreadBlock struct {
	Definition             string  `json:"definition"`
	HeartbeatLatenessMaxMs float64 `json:"heartbeat_lateness_max_ms"`
	HeartbeatPageMaxMs     float64 `json:"heartbeat_page_max_ms"`
	TraceFrameWorkMaxMs    float64 `json:"trace_frame_work_max_ms"`
	TracePaintMaxMs        float64 `json:"trace_paint_max_ms"`
	TracePublishMaxMs      float64 `json:"trace_publish_max_ms"`
	MaxMs                  float64 `json:"max_ms"`
	Source                 string  `json:"source"`
	Under16ms              bool    `json:"under_16ms"`
	Certifiable            bool    `json:"certifiable"`
}

type assessment struct {
	Mode               string   `json:"mode"`
	RealWindow         bool     `json:"real_window"`
	RequestedDurationS float64  `json:"requested_duration_seconds"`
	FullDuration       bool     `json:"full_10_minute_duration"`
	WindowThreadPass   bool     `json:"window_thread_block_under_16ms"`
	LossPass           bool     `json:"no_unclaimed_loss"`
	DurationPass       bool     `json:"duration_pass"`
	G9Pass             bool     `json:"g9_pass"`
	Reasons            []string `json:"reasons"`
}

func run(cfg config) error {
	probe := m0window.New()
	defer probe.Close()

	restore, err := setupTrace(cfg.traceFile)
	if err != nil {
		return err
	}
	defer restore()

	startedAll := time.Now()
	mode := "real_window"
	if cfg.headless {
		mode = "headless_cpu"
	}
	var out feedOutcome
	if cfg.headless {
		out = runHeadless(probe, cfg)
	} else {
		out = runReal(probe, cfg)
	}

	restore()
	var traceSummary m0window.TraceSummary
	if cfg.traceFile != "" {
		if tf, err := os.Open(cfg.traceFile); err == nil {
			traceSummary = m0window.ParseTrace(tf)
			_ = tf.Close()
		}
	}

	hb := probe.HeartbeatSummary(out.StartedAt, out.EndedAt)
	conservation := out.Conservation
	if conservation == (m0window.Conservation{}) && out.Err == nil {
		conservation = probe.Conservation()
	}

	block := windowThreadBlock{
		Definition:             "max(heartbeat lateness versus the 60 Hz self-scheduled deadline, VIVA_TRACE frame work = paint+publish, in-page paint time); present is display wait and is excluded",
		HeartbeatLatenessMaxMs: hb.Lateness.MaxMs,
		HeartbeatPageMaxMs:     hb.Page.MaxMs,
		TraceFrameWorkMaxMs:    traceSummary.FrameWork.MaxMs,
		TracePaintMaxMs:        traceSummary.Paint.MaxMs,
		TracePublishMaxMs:      traceSummary.Publish.MaxMs,
	}
	block.MaxMs = maxFloat(block.HeartbeatLatenessMaxMs, block.HeartbeatPageMaxMs)
	block.Source = "max(heartbeat_lateness_max, heartbeat_page_max) without VIVA_TRACE; not certifiable"
	if traceSummary.Available && traceSummary.Frames > 0 {
		block.MaxMs = maxFloat(block.MaxMs, block.TraceFrameWorkMaxMs)
		block.Source = "max(heartbeat_lateness_max, heartbeat_page_max, trace_paint_plus_publish_max)"
	}
	block.Certifiable = traceSummary.Available && traceSummary.Frames > 0
	block.Under16ms = block.MaxMs < 16.0

	runtimeResult := buildRuntimeInfo(out)
	fullDuration := cfg.duration >= gateDuration && !out.StartedAt.IsZero() &&
		out.EndedAt.Sub(out.StartedAt) >= gateDuration-100*time.Millisecond &&
		out.FedBytes >= int64(cfg.rate)*int64(gateDuration)/int64(time.Second)
	lossPass := conservation.ConservationOK && conservation.UnexpectedLostBytes == 0 && conservation.FedBytes > 0
	windowThreadPass := !cfg.headless && block.Certifiable && hb.Samples > 0 && block.Under16ms
	assess := assessment{
		Mode:               mode,
		RealWindow:         !cfg.headless,
		RequestedDurationS: cfg.duration.Seconds(),
		FullDuration:       fullDuration,
		WindowThreadPass:   windowThreadPass,
		LossPass:           lossPass,
		DurationPass:       fullDuration,
		Reasons:            []string{},
	}
	if !assess.RealWindow {
		assess.Reasons = append(assess.Reasons, "headless_cpu mode is CPU-side paint only and cannot certify the window thread")
	}
	if !block.Certifiable {
		assess.Reasons = append(assess.Reasons, "VIVA_TRACE frames are missing; the window-thread block cannot be certified")
	}
	if hb.Samples == 0 {
		assess.Reasons = append(assess.Reasons, "no window-thread heartbeat samples were recorded")
	}
	if !block.Under16ms {
		assess.Reasons = append(assess.Reasons, fmt.Sprintf("window-thread block max %.4f ms >= 16 ms", block.MaxMs))
	}
	if !lossPass {
		assess.Reasons = append(assess.Reasons, fmt.Sprintf("byte conservation failed or lost bytes: ok=%v unexpected=%d", conservation.ConservationOK, conservation.UnexpectedLostBytes))
	}
	if !fullDuration {
		assess.Reasons = append(assess.Reasons, fmt.Sprintf("not a full 10-minute 1 MiB/s run: requested=%.1fs actual=%.3fs fed=%d", cfg.duration.Seconds(), out.EndedAt.Sub(out.StartedAt).Seconds(), out.FedBytes))
	}
	assess.G9Pass = assess.RealWindow && block.Certifiable && hb.Samples > 0 && block.Under16ms && lossPass && fullDuration
	if out.Err != nil {
		assess.Reasons = append(assess.Reasons, "probe error: "+out.Err.Error())
	}

	res := result{
		Probe:            probeVersion,
		Env:              runtimeEnv(),
		Configuration:    configInfo(cfg, mode),
		StartedAt:        startedAll.Format(time.RFC3339Nano),
		FinishedAt:       time.Now().Format(time.RFC3339Nano),
		TotalWallSeconds: time.Since(startedAll).Seconds(),
		Feed:             out,
		Conservation:     conservation,
		Heartbeat:        hb,
		Trace:            traceSummary,
		WindowThread:     block,
		Runtime:          runtimeResult,
		Assessment:       assess,
		Notes: []string{
			"G9 window-thread block is the largest single contiguous window-thread busy/unavailable interval: heartbeat lateness past the 60 Hz self-scheduled deadline, VIVA_TRACE frame work (paint+publish), and in-page paint time. present is display wait and is excluded.",
			"VIVA_TRACE present/present-interval are reported for display pacing context only; present-interval includes V-Sync and idle gaps and is not the block metric.",
			"Feeder handler and feed lateness are background-goroutine diagnostics; they are not the window-thread block measurement.",
			"m0window is measurement scaffolding (live m0probe InputPath + resident waveform/terminal loads), not the P0 integrated application.",
			"VIVA_TRACE=1 adds per-frame stderr writes on the window thread; it is part of the measured configuration and adds overhead.",
		},
	}

	if err := writeJSON(cfg.out, res); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "g9: mode=%s requested=%.1fs actual=%.3fs fed=%d B (%.4f MiB/s) conservation=%v unexpected=%d heartbeats=%d trace_frames=%d block_max=%.4f ms (heartbeat_lateness=%.4f page=%.4f trace_work=%.4f) pass=%v reasons=%v\n",
		mode, cfg.duration.Seconds(), out.EndedAt.Sub(out.StartedAt).Seconds(), out.FedBytes,
		float64(out.FedBytes)/maxFloat(out.EndedAt.Sub(out.StartedAt).Seconds(), 0.001)/float64(1<<20),
		conservation.ConservationOK, conservation.UnexpectedLostBytes, hb.Samples, traceSummary.Frames,
		block.MaxMs, block.HeartbeatLatenessMaxMs, block.HeartbeatPageMaxMs, block.TraceFrameWorkMaxMs,
		assess.G9Pass, assess.Reasons)
	if out.Err != nil {
		return out.Err
	}
	if !conservation.ConservationOK || conservation.UnexpectedLostBytes != 0 {
		return fmt.Errorf("byte conservation failed: ok=%v unexpected=%d", conservation.ConservationOK, conservation.UnexpectedLostBytes)
	}
	return nil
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

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
