package waveform_test

import (
	"math"
	"math/rand"
	"runtime"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/waveform"
)

func TestBufferAppendSnapshotOrderAndShape(t *testing.T) {
	b := waveform.NewBuffer(10)
	if b.Cap() != 10 {
		t.Fatalf("cap=%d, want 10", b.Cap())
	}
	b.Append([]float64{1, 2, 3}, [][]float64{{10, 20, 30}, {100, 200, 300}})
	if b.Len() != 3 || b.Dropped() != 0 || b.Total() != 3 || b.Channels() != 2 {
		t.Fatalf("len=%d dropped=%d total=%d channels=%d", b.Len(), b.Dropped(), b.Total(), b.Channels())
	}
	snap := b.Snapshot()
	assertFloatSlice(t, snap.X, []float64{1, 2, 3})
	checkChannels(t, snap.Channels, [][]float64{{10, 20, 30}, {100, 200, 300}})

	// Snapshot is a copy: mutating it or appending later cannot change it.
	snap.X[0] = 999
	snap.Channels[0][0] = -1
	b.Append([]float64{4}, [][]float64{{40}, {400}})
	if got := b.Snapshot().X[0]; got != 1 {
		t.Fatalf("buffer mutated through snapshot: x[0]=%v", got)
	}
	if got := b.Snapshot().Channels[0][0]; got != 10 {
		t.Fatalf("buffer mutated through snapshot: ch0[0]=%v", got)
	}
}

func TestBufferBoundedRingAndDroppedDifference(t *testing.T) {
	b := waveform.NewBuffer(5)
	b.Append([]float64{1, 2, 3}, [][]float64{{10, 20, 30}})
	b.Append([]float64{4, 5, 6, 7}, [][]float64{{40, 50, 60, 70}})
	if b.Len() != 5 || b.Dropped() != 2 || b.Total() != 7 {
		t.Fatalf("len=%d dropped=%d total=%d, want 5/2/7", b.Len(), b.Dropped(), b.Total())
	}
	snap := b.Snapshot()
	assertFloatSlice(t, snap.X, []float64{3, 4, 5, 6, 7})
	checkChannels(t, snap.Channels, [][]float64{{30, 40, 50, 60, 70}})

	// One batch larger than the capacity keeps only its last samples and the
	// dropped count grows by exactly the samples that left the buffer.
	b.Append([]float64{8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}, [][]float64{{80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190}})
	if b.Len() != 5 || b.Total() != 19 || b.Dropped() != 14 {
		t.Fatalf("len=%d dropped=%d total=%d, want 5/14/19", b.Len(), b.Dropped(), b.Total())
	}
	snap = b.Snapshot()
	assertFloatSlice(t, snap.X, []float64{15, 16, 17, 18, 19})
	checkChannels(t, snap.Channels, [][]float64{{150, 160, 170, 180, 190}})
}

func TestBufferChannelExpansionBackfillsNaN(t *testing.T) {
	b := waveform.NewBuffer(10)
	b.Append([]float64{1, 2}, [][]float64{{10, 20}})
	b.Append([]float64{3}, [][]float64{{30}, {300}})
	snap := b.Snapshot()
	if len(snap.Channels) != 2 {
		t.Fatalf("channels=%d, want 2", len(snap.Channels))
	}
	checkChannels(t, snap.Channels, [][]float64{{10, 20, 30}, {math.NaN(), math.NaN(), 300}})

	// A jagged result from the parser (new channel shorter than the batch) is
	// aligned at the end of the batch; leading missing samples become NaN.
	b2 := waveform.NewBuffer(10)
	b2.Append([]float64{1, 2}, [][]float64{{10, 20}})
	b2.Append([]float64{3, 4}, [][]float64{{30, 40}, {400}})
	checkChannels(t, b2.Snapshot().Channels, [][]float64{{10, 20, 30, 40}, {math.NaN(), math.NaN(), math.NaN(), 400}})
}

func TestBufferResetAndLabels(t *testing.T) {
	b := waveform.NewBuffer(4)
	b.Append([]float64{1}, [][]float64{{10}})
	b.SetLabels([]string{"Sin", "Cos"})
	labels := b.Labels()
	if len(labels) != 2 || labels[0] != "Sin" || labels[1] != "Cos" {
		t.Fatalf("labels=%v", labels)
	}
	labels[0] = "mutated"
	if b.Labels()[0] != "Sin" {
		t.Fatalf("labels mutable through returned slice: %v", b.Labels())
	}
	b.Reset()
	if b.Len() != 0 || b.Dropped() != 0 || b.Total() != 0 || b.Channels() != 0 || len(b.Labels()) != 0 {
		t.Fatalf("after reset: len=%d dropped=%d total=%d channels=%d labels=%v",
			b.Len(), b.Dropped(), b.Total(), b.Channels(), b.Labels())
	}
	b.Append([]float64{7}, [][]float64{{70}})
	assertFloatSlice(t, b.Snapshot().X, []float64{7})
}

func TestBufferDefaultCapacityAndMemoryBound(t *testing.T) {
	if waveform.DefaultMaxHistoryPoints != 200000 {
		t.Fatalf("DefaultMaxHistoryPoints=%d, want 200000", waveform.DefaultMaxHistoryPoints)
	}
	b := waveform.NewBuffer(0)
	if b.Cap() != waveform.DefaultMaxHistoryPoints {
		t.Fatalf("zero maxHistory did not select the default 200000 (cap=%d)", b.Cap())
	}

	// 3 channels, 250k samples: the ring keeps 200k and the retained storage is
	// exactly one compact float64 column per channel plus the X column.
	b = waveform.NewBuffer(waveform.DefaultMaxHistoryPoints)
	const batch = 1000
	xs := make([]float64, batch)
	ch := [][]float64{make([]float64, batch), make([]float64, batch), make([]float64, batch)}
	start := time.Now()
	for n := 0; n < 250000; n += batch {
		for i := 0; i < batch; i++ {
			x := float64(n + i + 1)
			xs[i] = x
			ch[0][i] = math.Sin(x / 100)
			ch[1][i] = math.Cos(x / 150)
			ch[2][i] = x
		}
		b.Append(xs, ch)
	}
	elapsed := time.Since(start)
	if b.Len() != 200000 || b.Dropped() != 50000 || b.Total() != 250000 || b.Channels() != 3 {
		t.Fatalf("len=%d dropped=%d total=%d channels=%d", b.Len(), b.Dropped(), b.Total(), b.Channels())
	}
	wantBytes := int64(200000 * 8 * (1 + 3))
	if got := b.MemoryBytes(); got != wantBytes {
		t.Fatalf("MemoryBytes=%d, want %d (compact float64 columns)", got, wantBytes)
	}
	// Extra appends keep memory constant.
	before := b.MemoryBytes()
	for i := 0; i < 10; i++ {
		b.Append([]float64{float64(300000 + i)}, [][]float64{{1}, {2}, {3}})
	}
	if b.MemoryBytes() != before {
		t.Fatalf("memory grew after extra appends: %d -> %d", before, b.MemoryBytes())
	}
	if elapsed > 5*time.Second {
		t.Fatalf("appending 250k samples took %v; expected well under 5s", elapsed)
	}
	t.Logf("200k ring, 3 channels: append 250k in %v, memory=%d bytes, dropped=%d",
		elapsed.Round(time.Millisecond), b.MemoryBytes(), b.Dropped())
	if b.Dropped() != b.Total()-int64(b.Len()) {
		t.Fatalf("dropped=%d, total-len=%d", b.Dropped(), b.Total()-int64(b.Len()))
	}
}

func TestIndexAtAndSampleAt(t *testing.T) {
	b := waveform.NewBuffer(10)
	if idx := b.IndexAt(5); idx != -1 {
		t.Fatalf("empty buffer IndexAt=%d, want -1", idx)
	}
	b.Append([]float64{10, 20, 30, 40}, [][]float64{{1, 2, 3, 4}})
	cases := []struct {
		x    float64
		want int
	}{
		{0, 0}, {12, 0}, {15, 0}, {16, 1}, {29, 2}, {35, 2}, {36, 3}, {100, 3},
	}
	for _, tc := range cases {
		if got := b.IndexAt(tc.x); got != tc.want {
			t.Errorf("IndexAt(%v)=%d, want %d", tc.x, got, tc.want)
		}
	}
	dst := make([]float64, 1)
	x, ok := b.SampleAt(2, dst)
	if !ok || x != 30 {
		t.Fatalf("SampleAt(2)=%v,%v want 30,true", x, ok)
	}
	if !floats(dst, []float64{3}) {
		t.Fatalf("SampleAt dst=%v, want [3]", dst)
	}
	if _, ok := b.SampleAt(-1, dst); ok {
		t.Fatal("SampleAt(-1) should fail")
	}
	if _, ok := b.SampleAt(4, dst); ok {
		t.Fatal("SampleAt(len) should fail")
	}
}

// bruteEnvelope computes the same contract independently: scan every visible
// sample, put it in its time bucket, aggregate min/max per channel.
func bruteEnvelope(snap waveform.Snapshot, start, end float64, width int) [][]waveform.Bucket {
	if width < 1 {
		width = 1
	}
	chs := len(snap.Channels)
	out := make([][]waveform.Bucket, chs)
	for c := range out {
		out[c] = make([]waveform.Bucket, width)
	}
	span := end - start
	for i, x := range snap.X {
		if x < start || x > end {
			continue
		}
		bucket := 0
		if span > 0 {
			bucket = int(math.Floor((x - start) / span * float64(width)))
			if bucket < 0 {
				bucket = 0
			}
			if bucket >= width {
				bucket = width - 1
			}
		}
		for c := 0; c < chs; c++ {
			v := snap.Channels[c][i]
			if math.IsNaN(v) {
				continue
			}
			cur := &out[c][bucket]
			if !cur.Valid {
				cur.Valid = true
				cur.Min = v
				cur.Max = v
				cur.Count = 1
			} else {
				if v < cur.Min {
					cur.Min = v
				}
				if v > cur.Max {
					cur.Max = v
				}
				cur.Count++
			}
		}
	}
	return out
}

func compareEnvelopes(t *testing.T, label string, got *waveform.Envelope, want [][]waveform.Bucket) {
	t.Helper()
	if len(got.Buckets) != len(want) {
		t.Fatalf("%s: channels=%d, want %d", label, len(got.Buckets), len(want))
	}
	for c := range want {
		if len(got.Buckets[c]) != len(want[c]) {
			t.Fatalf("%s: channel %d buckets=%d, want %d", label, c, len(got.Buckets[c]), len(want[c]))
		}
		for i := range want[c] {
			g, w := got.Buckets[c][i], want[c][i]
			if g.Valid != w.Valid || g.Count != w.Count {
				t.Fatalf("%s: c%d b%d valid=%v count=%d, want valid=%v count=%d", label, c, i, g.Valid, g.Count, w.Valid, w.Count)
			}
			if w.Valid && (g.Min != w.Min || g.Max != w.Max) {
				t.Fatalf("%s: c%d b%d min/max=%v/%v, want %v/%v", label, c, i, g.Min, g.Max, w.Min, w.Max)
			}
		}
	}
}

func TestEnvelopeMatchesBruteForceRandomAndBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	const n = 4321
	xs := make([]float64, n)
	ch := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
	x := 1_700_000_000_000.0
	for i := 0; i < n; i++ {
		x += float64(rng.Intn(20)) + 0.25
		xs[i] = x
		ch[0][i] = rng.Float64()*100 - 50
		ch[1][i] = float64(rng.Intn(7))
		if rng.Intn(17) == 0 {
			ch[1][i] = math.NaN()
		}
		ch[2][i] = -float64(i)
		if i%500 == 0 {
			ch[2][i] = 9999 // isolated spikes that decimation would lose
		}
	}
	b := waveform.NewBuffer(n + 10)
	b.Append(xs, ch)
	snap := b.Snapshot()
	start, end := xs[0], xs[len(xs)-1]

	windows := []struct {
		name       string
		start, end float64
		width      int
	}{
		{"full 800px", start, end, 800},
		{"full 1px", start, end, 1},
		{"full width > samples", start, end, 6000},
		{"zoomed middle", xs[1500], xs[2500], 333},
		{"zoomed single bucket", xs[2000], xs[2100], 10},
		{"before data", start - 1000, start - 1, 50},
		{"after data", end + 1, end + 1000, 50},
		{"partial left", start - 50, xs[1000], 100},
		{"partial right", xs[3000], end + 50, 100},
		{"exact sample point", xs[100], xs[100], 5},
		{"reverse/invalid window", end, start, 100},
		{"zero width", start, end, 0},
	}
	for _, wc := range windows {
		env := b.Envelope(wc.start, wc.end, wc.width)
		want := bruteEnvelope(snap, wc.start, wc.end, wc.width)
		compareEnvelopes(t, wc.name, env, want)

		// Reuse the same scratch object: identical results, no stale buckets.
		var scratch waveform.Envelope
		scratch.Run(b, wc.start, wc.end, wc.width)
		compareEnvelopes(t, wc.name+" reused", &scratch, want)
		scratch.Run(b, wc.start, wc.end, wc.width/2+1)
		compareEnvelopes(t, wc.name+" reused2", &scratch, bruteEnvelope(snap, wc.start, wc.end, wc.width/2+1))
	}

	// A spike inside a bucket must survive regardless of how many samples are
	// in that bucket.
	env := b.Envelope(start, end, 8)
	foundSpike := false
	for c := range env.Buckets {
		for _, bk := range env.Buckets[c] {
			if bk.Valid && bk.Max == 9999 {
				foundSpike = true
			}
		}
	}
	if !foundSpike {
		t.Fatal("isolated 9999 spike disappeared from the min/max envelope")
	}
}

func TestEnvelopeYRangeAndEmpty(t *testing.T) {
	b := waveform.NewBuffer(10)
	env := b.Envelope(0, 100, 10)
	for c := range env.Buckets {
		for _, bk := range env.Buckets[c] {
			if bk.Valid {
				t.Fatalf("empty buffer bucket valid: %+v", bk)
			}
		}
	}
	if env.AnyValid {
		t.Fatal("empty buffer reported AnyValid")
	}

	b.Append([]float64{1, 2, 3, 4}, [][]float64{{-5, 10, math.NaN(), 2}, {math.NaN(), 100, 50, 60}})
	env = b.Envelope(1, 4, 4)
	// Channel 0 valid values -5,10,2 => range [-5,10]; channel 1 => [50,100].
	if !env.ChannelValid[0] || env.YMin[0] != -5 || env.YMax[0] != 10 {
		t.Fatalf("channel 0 range = valid %v [%v,%v], want [-5,10]", env.ChannelValid[0], env.YMin[0], env.YMax[0])
	}
	if !env.ChannelValid[1] || env.YMin[1] != 50 || env.YMax[1] != 100 {
		t.Fatalf("channel 1 range = valid %v [%v,%v], want [50,100]", env.ChannelValid[1], env.YMin[1], env.YMax[1])
	}
	if env.Min != -5 || env.Max != 100 || !env.AnyValid {
		t.Fatalf("global range = [%v,%v] any=%v, want [-5,100] true", env.Min, env.Max, env.AnyValid)
	}
}

func TestEnvelopeReusedScratchAllocsAndLatency(t *testing.T) {
	b := waveform.NewBuffer(waveform.DefaultMaxHistoryPoints)
	const n = 200000
	xs := make([]float64, n)
	ch := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
	for i := 0; i < n; i++ {
		xs[i] = float64(i)
		ch[0][i] = math.Sin(float64(i) / 50)
		ch[1][i] = math.Cos(float64(i) / 90)
		ch[2][i] = float64(i % 1000)
	}
	b.Append(xs, ch)
	var env waveform.Envelope
	env.Run(b, 0, float64(n-1), 1000)
	allocs := testing.AllocsPerRun(20, func() {
		env.Run(b, 0, float64(n-1), 1000)
	})
	if allocs != 0 {
		t.Fatalf("reused envelope query allocated %.1f objects per run, want 0", allocs)
	}
	start := time.Now()
	const runs = 20
	for i := 0; i < runs; i++ {
		env.Run(b, 0, float64(n-1), 1000)
	}
	per := time.Since(start) / runs
	t.Logf("200k points x 3 channels, full-window envelope width 1000: %v/query", per)
	if per > 150*time.Millisecond {
		t.Fatalf("full 200k envelope query took %v, want under 150ms", per)
	}

	// A reused scratch query must not grow the heap across repeated calls.
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < 100; i++ {
		env.Run(b, 0, float64(n-1), 1000)
	}
	runtime.ReadMemStats(&after)
	if after.TotalAlloc-before.TotalAlloc > 16*1024 {
		t.Fatalf("100 reused envelope queries allocated %d bytes", after.TotalAlloc-before.TotalAlloc)
	}
}

func TestBufferConcurrentAppendAndQuery(t *testing.T) {
	b := waveform.NewBuffer(5000)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 500; i++ {
			b.Append([]float64{float64(i)}, [][]float64{{float64(i)}})
		}
	}()
	var env waveform.Envelope
	for {
		select {
		case <-done:
			env.Run(b, 0, 1000, 100)
			return
		default:
			env.Run(b, 0, 1000, 100)
			_ = b.Snapshot()
		}
	}
}
