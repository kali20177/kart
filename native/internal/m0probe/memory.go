package m0probe

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MemSample is one memory observation. Heap values come from
// runtime.ReadMemStats after runtime.GC (so HeapAlloc is the live heap after a
// collection, not the peak); RSS comes from `ps -o rss=`; Footprint and
// FootprintPeak come from macOS `footprint --noCategories -f bytes <pid>`
// (phys_footprint / phys_footprint_peak). RSS and footprint are process-wide
// and include the Go runtime and, later, the Viva page when a headless page
// is open.
type MemSample struct {
	Phase              string `json:"phase"`
	HeapAlloc          uint64 `json:"heap_alloc_bytes"`
	HeapInuse          uint64 `json:"heap_inuse_bytes"`
	HeapSys            uint64 `json:"heap_sys_bytes"`
	HeapObjects        uint64 `json:"heap_objects"`
	StackInuse         uint64 `json:"stack_inuse_bytes"`
	TotalAlloc         uint64 `json:"total_alloc_bytes"`
	Mallocs            uint64 `json:"mallocs"`
	NumGC              uint32 `json:"num_gc"`
	NumGoroutine       int    `json:"goroutines"`
	RSSBytes           int64  `json:"rss_bytes"`
	RSSAvailable       bool   `json:"rss_available"`
	FootprintBytes     int64  `json:"footprint_bytes"`
	FootprintPeakBytes int64  `json:"footprint_peak_bytes"`
	FootprintAvailable bool   `json:"footprint_available"`
}

// SampleMemory forces two GC cycles, reads the Go heap and samples process
// RSS and physical footprint. A missing `ps`/`footprint` leaves the
// corresponding Available flag false instead of failing the probe.
func SampleMemory(phase string) MemSample {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	sample := MemSample{
		Phase:        phase,
		HeapAlloc:    ms.HeapAlloc,
		HeapInuse:    ms.HeapInuse,
		HeapSys:      ms.HeapSys,
		HeapObjects:  ms.HeapObjects,
		StackInuse:   ms.StackInuse,
		TotalAlloc:   ms.TotalAlloc,
		Mallocs:      ms.Mallocs,
		NumGC:        ms.NumGC,
		NumGoroutine: runtime.NumGoroutine(),
	}
	pid := os.Getpid()
	if rss, ok := readRSS(pid); ok {
		sample.RSSBytes = rss
		sample.RSSAvailable = true
	}
	if fp, peak, ok := readFootprint(pid); ok {
		sample.FootprintBytes = fp
		sample.FootprintPeakBytes = peak
		sample.FootprintAvailable = true
	}
	return sample
}

// ProcessRSS returns the process RSS in bytes from `ps -o rss=` (KiB on
// macOS/Linux, converted to bytes).
func ProcessRSS(pid int) (int64, bool) { return readRSS(pid) }

// ProcessFootprint returns the macOS physical footprint and its process-lifetime
// peak in bytes from `footprint --noCategories -f bytes`.
func ProcessFootprint(pid int) (int64, int64, bool) { return readFootprint(pid) }

func readRSS(pid int) (int64, bool) {
	out, err := runExternal("ps", "-o", "rss=", "-p", strconv.Itoa(pid))
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return 0, false
	}
	kb, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || kb <= 0 {
		return 0, false
	}
	return kb * 1024, true // ps reports KiB on macOS and Linux
}

func readFootprint(pid int) (int64, int64, bool) {
	out, err := runExternal("footprint", "--noCategories", "-f", "bytes", strconv.Itoa(pid))
	if err != nil {
		return 0, 0, false
	}
	return parseFootprintOutput(out)
}

func runExternal(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// parseFootprintOutput extracts phys_footprint and phys_footprint_peak from
// `footprint --noCategories -f bytes` output. Both values must be present.
func parseFootprintOutput(out string) (footprint, peak int64, ok bool) {
	var haveFP, havePeak bool
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if rest, found := strings.CutPrefix(line, "phys_footprint:"); found {
			if v, okv := parseByteValue(rest); okv {
				footprint, haveFP = v, true
			}
		} else if rest, found := strings.CutPrefix(line, "phys_footprint_peak:"); found {
			if v, okv := parseByteValue(rest); okv {
				peak, havePeak = v, true
			}
		}
	}
	return footprint, peak, haveFP && havePeak
}

func parseByteValue(rest string) (int64, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, false
	}
	v, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// DurationSummary is the distribution of one measured operation or frame.
// Percentiles use the same nearest-rank index as the ticket 02/04 perf tests:
// sorted[len*50/100], sorted[len*95/100], with the max as the last sample.
type DurationSummary struct {
	Trials   int     `json:"trials"`
	MinMs    float64 `json:"min_ms"`
	MedianMs float64 `json:"median_ms"`
	P95Ms    float64 `json:"p95_ms"`
	P99Ms    float64 `json:"p99_ms"`
	MaxMs    float64 `json:"max_ms"`
	MeanMs   float64 `json:"mean_ms"`
	TotalMs  float64 `json:"total_ms"`
}

// SummarizeDurations sorts a copy of samples and reports milliseconds.
func SummarizeDurations(samples []time.Duration) DurationSummary {
	if len(samples) == 0 {
		return DurationSummary{}
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	n := len(sorted)
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	return DurationSummary{
		Trials:   n,
		MinMs:    ms(sorted[0]),
		MedianMs: ms(sorted[n*50/100]),
		P95Ms:    ms(sorted[n*95/100]),
		P99Ms:    ms(sorted[min(n-1, n*99/100)]),
		MaxMs:    ms(sorted[n-1]),
		MeanMs:   ms(total / time.Duration(n)),
		TotalMs:  ms(total),
	}
}
