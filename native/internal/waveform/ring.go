package waveform

import (
	"math"
	"sync"
)

// DefaultMaxHistoryPoints is the per-channel history capacity of a waveform
// buffer when no capacity is configured.
const DefaultMaxHistoryPoints = 200000

// Snapshot is a consistent, independent copy of a buffer's contents. The UI
// does not use it per frame; it exists for tests, exports and diagnostics.
type Snapshot struct {
	X        []float64
	Channels [][]float64
	Labels   []string
	Dropped  int64
	Total    int64
}

// Buffer is a bounded columnar ring buffer: one shared float64 X column and
// one compact float64 column per channel. Appending beyond the capacity evicts
// the oldest sample; Dropped counts every evicted sample, so
// Dropped == Total - Len.
type Buffer struct {
	mu       sync.RWMutex
	capacity int
	times    []float64
	cols     [][]float64
	head     int
	size     int
	dropped  int64
	total    int64
	labels   []string
}

// NewBuffer creates a ring buffer with maxHistory samples per channel. A
// non-positive maxHistory selects DefaultMaxHistoryPoints.
func NewBuffer(maxHistory int) *Buffer {
	if maxHistory <= 0 {
		maxHistory = DefaultMaxHistoryPoints
	}
	return &Buffer{capacity: maxHistory}
}

// Cap is the configured history capacity per channel.
func (b *Buffer) Cap() int { return b.capacity }

// Len is the number of retained samples.
func (b *Buffer) Len() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.size
}

// Channels is the number of channels discovered so far.
func (b *Buffer) Channels() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.cols)
}

// Dropped is the cumulative number of samples evicted because the buffer was
// full (or skipped by capacity on append).
func (b *Buffer) Dropped() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.dropped
}

// Total is the cumulative number of samples appended since the last Reset.
func (b *Buffer) Total() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.total
}

// MemoryBytes is the retained column storage: (1 + channels) float64 columns
// of capacity elements. It stays constant once channels exist.
func (b *Buffer) MemoryBytes() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	bytes := int64(len(b.times)) * 8
	for _, col := range b.cols {
		bytes += int64(len(col)) * 8
	}
	return bytes
}

// Labels returns a copy of the channel labels assigned by SetLabels.
func (b *Buffer) Labels() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]string(nil), b.labels...)
}

// SetLabels replaces the channel label list. The caller supplies names in
// channel order; the UI falls back to CH1, CH2, ... for missing names.
func (b *Buffer) SetLabels(labels []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.labels = append([]string(nil), labels...)
}

// Reset empties the buffer, clears channels and labels and zeroes the sample
// counters. Retained storage is released.
func (b *Buffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.times = nil
	b.cols = nil
	b.head = 0
	b.size = 0
	b.dropped = 0
	b.total = 0
	b.labels = nil
}

// Append adds one batch. len(xs) samples are stored; each channel of
// perChannel supplies values for the batch. A channel shorter than the batch
// (a channel that first appeared late in the batch) is aligned at the end:
// its leading missing samples become NaN. Channels missing from perChannel
// receive NaN for the whole batch.
func (b *Buffer) Append(xs []float64, perChannel [][]float64) {
	n := len(xs)
	if n == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.times == nil {
		b.times = make([]float64, b.capacity)
	}
	channelCount := len(b.cols)
	if len(perChannel) > channelCount {
		channelCount = len(perChannel)
	}
	for len(b.cols) < channelCount {
		col := make([]float64, b.capacity)
		for i := range col {
			col[i] = math.NaN()
		}
		b.cols = append(b.cols, col)
	}

	for s := 0; s < n; s++ {
		var pos int
		if b.size < b.capacity {
			pos = (b.head + b.size) % b.capacity
			b.size++
		} else {
			pos = b.head
			b.head = (b.head + 1) % b.capacity
			b.dropped++
		}
		b.total++
		b.times[pos] = xs[s]
		for c := 0; c < channelCount; c++ {
			value := math.NaN()
			if c < len(perChannel) {
				values := perChannel[c]
				idx := s - (n - len(values))
				if idx >= 0 && idx < len(values) {
					value = values[idx]
				}
			}
			b.cols[c][pos] = value
		}
	}
}

// Snapshot returns an independent copy of the retained samples.
func (b *Buffer) Snapshot() Snapshot {
	b.mu.RLock()
	defer b.mu.RUnlock()
	snap := Snapshot{
		X:       make([]float64, b.size),
		Dropped: b.dropped,
		Total:   b.total,
		Labels:  append([]string(nil), b.labels...),
	}
	if len(b.cols) > 0 {
		snap.Channels = make([][]float64, len(b.cols))
		for c := range b.cols {
			snap.Channels[c] = make([]float64, b.size)
		}
	}
	for i := 0; i < b.size; i++ {
		pos := (b.head + i) % b.capacity
		snap.X[i] = b.times[pos]
		for c := range b.cols {
			snap.Channels[c][i] = b.cols[c][pos]
		}
	}
	return snap
}

// timeAt returns the X of logical index i; the caller holds the lock.
func (b *Buffer) timeAt(i int) float64 {
	return b.times[(b.head+i)%b.capacity]
}

// lowerBound is the first logical index whose X is >= x.
func (b *Buffer) lowerBound(x float64) int {
	lo, hi := 0, b.size
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if b.timeAt(mid) < x {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// upperBound is the first logical index whose X is > x.
func (b *Buffer) upperBound(x float64) int {
	lo, hi := 0, b.size
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if b.timeAt(mid) <= x {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// IndexAt returns the logical index of the sample whose X is nearest to x, or
// -1 when the buffer is empty. A tie selects the earlier sample.
func (b *Buffer) IndexAt(x float64) int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.size == 0 {
		return -1
	}
	lo := b.lowerBound(x)
	if lo == 0 {
		return 0
	}
	if lo >= b.size {
		return b.size - 1
	}
	if math.Abs(b.timeAt(lo)-x) < math.Abs(b.timeAt(lo-1)-x) {
		return lo
	}
	return lo - 1
}

// SampleAt copies the sample at logical index i into dst (up to len(dst)
// values) and returns its X. It reports false for an out-of-range index.
func (b *Buffer) SampleAt(i int, dst []float64) (float64, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if i < 0 || i >= b.size {
		return 0, false
	}
	pos := (b.head + i) % b.capacity
	for c := 0; c < len(b.cols) && c < len(dst); c++ {
		dst[c] = b.cols[c][pos]
	}
	return b.times[pos], true
}

// Bucket is one min/max envelope column for a channel. Valid is false when
// the bucket contains no non-NaN sample. Count is the number of non-NaN
// samples aggregated into Min/Max.
type Bucket struct {
	Min   float64
	Max   float64
	Count int
	Valid bool
}

// Envelope is a reusable min/max envelope query. Call Run with a buffer, a
// visible time window and a bucket count; Buckets is [channel][bucket]. The
// slices are reused between calls, so a query from the render callback does
// not allocate once the working size is established.
type Envelope struct {
	Start        float64
	End          float64
	Width        int
	Buckets      [][]Bucket
	YMin         []float64
	YMax         []float64
	ChannelValid []bool
	Min          float64
	Max          float64
	AnyValid     bool
}

// Run executes the envelope query. Samples with start <= X <= end are
// partitioned into Width time buckets; every sample contributes to its
// bucket's Min/Max, so spikes are preserved. The sample at end belongs to the
// last bucket. Width < 1 is treated as 1. A window with end <= start puts all
// visible samples into bucket 0.
func (e *Envelope) Run(b *Buffer, start, end float64, width int) {
	if width < 1 {
		width = 1
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	channelCount := len(b.cols)
	e.Start = start
	e.End = end
	e.Width = width
	e.Min = 0
	e.Max = 0
	e.AnyValid = false

	if cap(e.Buckets) < channelCount {
		e.Buckets = make([][]Bucket, channelCount)
	} else {
		e.Buckets = e.Buckets[:channelCount]
	}
	for c := 0; c < channelCount; c++ {
		if cap(e.Buckets[c]) < width {
			e.Buckets[c] = make([]Bucket, width)
		} else {
			e.Buckets[c] = e.Buckets[c][:width]
		}
		clear(e.Buckets[c])
	}
	if cap(e.YMin) < channelCount {
		e.YMin = make([]float64, channelCount)
		e.YMax = make([]float64, channelCount)
		e.ChannelValid = make([]bool, channelCount)
	} else {
		e.YMin = e.YMin[:channelCount]
		e.YMax = e.YMax[:channelCount]
		e.ChannelValid = e.ChannelValid[:channelCount]
	}
	clear(e.YMin)
	clear(e.YMax)
	clear(e.ChannelValid)

	if channelCount == 0 || b.size == 0 {
		return
	}
	lo := b.lowerBound(start)
	hi := b.upperBound(end)
	if lo >= hi {
		return
	}
	span := end - start
	for i := lo; i < hi; i++ {
		x := b.timeAt(i)
		bucket := 0
		if span > 0 {
			bucket = int(math.Floor((x - start) / span * float64(width)))
			if bucket < 0 {
				bucket = 0
			} else if bucket >= width {
				bucket = width - 1
			}
		}
		pos := (b.head + i) % b.capacity
		for c := 0; c < channelCount; c++ {
			v := b.cols[c][pos]
			if math.IsNaN(v) {
				continue
			}
			bk := &e.Buckets[c][bucket]
			if !bk.Valid {
				bk.Valid = true
				bk.Min = v
				bk.Max = v
				bk.Count = 1
			} else {
				if v < bk.Min {
					bk.Min = v
				}
				if v > bk.Max {
					bk.Max = v
				}
				bk.Count++
			}
			if !e.ChannelValid[c] {
				e.ChannelValid[c] = true
				e.YMin[c] = v
				e.YMax[c] = v
			} else {
				if v < e.YMin[c] {
					e.YMin[c] = v
				}
				if v > e.YMax[c] {
					e.YMax[c] = v
				}
			}
			if !e.AnyValid {
				e.AnyValid = true
				e.Min = v
				e.Max = v
			} else {
				if v < e.Min {
					e.Min = v
				}
				if v > e.Max {
					e.Max = v
				}
			}
		}
	}
}

// Envelope returns a fresh envelope query for the window. Use Envelope.Run on
// a long-lived Envelope to avoid allocating per frame.
func (b *Buffer) Envelope(start, end float64, width int) *Envelope {
	env := &Envelope{}
	env.Run(b, start, end, width)
	return env
}
