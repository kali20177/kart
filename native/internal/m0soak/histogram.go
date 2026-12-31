package m0soak

import (
	"math"
	"runtime/metrics"
	"time"
)

// HistogramBucket is one non-empty bucket of a runtime/metrics float64
// histogram. LowerS/UpperS are seconds; UpperS may be +Inf.
type HistogramBucket struct {
	LowerS float64 `json:"lower_s"`
	UpperS float64 `json:"upper_s"`
	Count  uint64  `json:"count"`
}

// Histogram is the cumulative runtime/metrics histogram at one point in time.
// Quantiles are approximated by the bucket upper bound (conservative, in ms);
// they are not exact pause durations.
type Histogram struct {
	Metric    string            `json:"metric"`
	Available bool              `json:"available"`
	Count     uint64            `json:"count"`
	P50Ms     float64           `json:"p50_ms"`
	P95Ms     float64           `json:"p95_ms"`
	MaxMs     float64           `json:"max_ms"`
	Buckets   []HistogramBucket `json:"buckets,omitempty"`
}

// ReadHistogram reads one runtime/metrics float64 histogram (for example
// "/gc/pauses:seconds" or "/sched/pauses/stopping/gc:seconds").
func ReadHistogram(name string) Histogram {
	h := Histogram{Metric: name}
	sample := []metrics.Sample{{Name: name}}
	metrics.Read(sample)
	if sample[0].Value.Kind() != metrics.KindFloat64Histogram {
		return h
	}
	fh := sample[0].Value.Float64Histogram()
	h.Available = true
	for i, count := range fh.Counts {
		h.Count += count
		if count == 0 {
			continue
		}
		lower, upper := 0.0, 0.0
		if i < len(fh.Buckets) {
			lower = fh.Buckets[i]
		}
		if i+1 < len(fh.Buckets) {
			upper = fh.Buckets[i+1]
		} else {
			upper = math.Inf(1)
		}
		h.Buckets = append(h.Buckets, HistogramBucket{LowerS: lower, UpperS: upper, Count: count})
	}
	if h.Count > 0 {
		h.P50Ms = histogramQuantileMs(fh.Counts, fh.Buckets, 0.50)
		h.P95Ms = histogramQuantileMs(fh.Counts, fh.Buckets, 0.95)
		h.MaxMs = histogramMaxMs(fh.Counts, fh.Buckets)
	}
	return h
}

// HistogramValues returns the convenience p50/p95/max/count fields for a
// sample; missing metrics yield zero values.
func HistogramValues(h Histogram) (p50Ms, p95Ms, maxMs float64, count uint64) {
	return h.P50Ms, h.P95Ms, h.MaxMs, h.Count
}

func histogramQuantileMs(counts []uint64, buckets []float64, q float64) float64 {
	var total uint64
	for _, c := range counts {
		total += c
	}
	if total == 0 {
		return 0
	}
	target := uint64(math.Ceil(q * float64(total)))
	if target == 0 {
		target = 1
	}
	var acc uint64
	for i, c := range counts {
		acc += c
		if acc < target {
			continue
		}
		return bucketUpperMs(buckets, i)
	}
	return 0
}

func histogramMaxMs(counts []uint64, buckets []float64) float64 {
	for i := len(counts) - 1; i >= 0; i-- {
		if counts[i] > 0 {
			return bucketUpperMs(buckets, i)
		}
	}
	return 0
}

func bucketUpperMs(buckets []float64, i int) float64 {
	if i+1 < len(buckets) {
		upper := buckets[i+1]
		if math.IsInf(upper, 1) {
			if i < len(buckets) && !math.IsInf(buckets[i], 0) {
				return buckets[i] * 1000
			}
			return 0
		}
		return upper * 1000
	}
	if i < len(buckets) {
		return buckets[i] * 1000
	}
	return 0
}

// SoakReadHistogramForTest is not needed; ReadHistogram is exported already.

// DurationToMs converts a duration to milliseconds as float64.
func DurationToMs(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
