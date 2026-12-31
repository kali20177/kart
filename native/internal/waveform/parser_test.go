package waveform_test

import (
	"math"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func wireClock(over func(*waveform.WireClockConfig)) waveform.WireClockConfig {
	cfg := waveform.WireClockConfig{
		Domain:   waveform.ClockDomainWire,
		BaudRate: 115200,
		DataBits: 8,
		Parity:   "none",
		StopBits: 1,
	}
	if over != nil {
		over(&cfg)
	}
	return cfg
}

const byteMs115200 = (10.0 / 115200.0) * 1000.0

func TestTextLineParserArrivalClock(t *testing.T) {
	p := waveform.NewTextLineParser(nil, nil)
	r := p.Ingest([]byte("1\n2\n"), 1000)
	assertFloatSlice(t, r.Xs, []float64{1000, 1001})
	r = p.Ingest([]byte("3\n"), 1000)
	assertFloatSlice(t, r.Xs, []float64{1002})

	// Arrival timestamp earlier than the previous sample never moves X back.
	r = p.Ingest([]byte("4\n"), 10)
	assertFloatSlice(t, r.Xs, []float64{1003})

	// An arrival-domain config behaves the same as the unwrapped fallback.
	cfg := wireClock(func(c *waveform.WireClockConfig) { c.Domain = waveform.ClockDomainArrival })
	p2 := waveform.NewTextLineParser(func() waveform.WireClockConfig { return cfg }, nil)
	r = p2.Ingest([]byte("1\n2\n"), 1710000000000)
	assertFloatSlice(t, r.Xs, []float64{1710000000000, 1710000000001})
}

func TestTextLineParserWireBatchStep(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	r := p.Ingest([]byte("10\n20\n30\n"), 1000)
	if len(r.Xs) != 3 {
		t.Fatalf("xs=%v, want 3 samples", r.Xs)
	}
	step := (9 * byteMs115200) / 3
	if !almost(r.Xs[0], 1000+step) || !almost(r.Xs[1]-r.Xs[0], step) || !almost(r.Xs[2]-r.Xs[1], step) {
		t.Fatalf("xs=%v, want step %v from 1000", r.Xs, step)
	}
}

func TestTextLineParserWireCountsCompleteLineBytesOnly(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	r := p.Ingest([]byte("1\n2"), 1000)
	if len(r.Xs) != 1 || !almost(r.Xs[0], 1000+2*byteMs115200) {
		t.Fatalf("xs=%v, want one sample at 1000+2 byte times", r.Xs)
	}
}

func TestTextLineParserWireCarryoverByteAttribution(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	if r := p.Ingest([]byte("1."), 1000); len(r.Xs) != 0 {
		t.Fatalf("partial line produced samples %v", r.Xs)
	}
	r := p.Ingest([]byte("5\n"), 1001)
	if len(r.PerChannel[0]) != 1 || r.PerChannel[0][0] != 1.5 {
		t.Fatalf("sample=%v, want 1.5", r.PerChannel)
	}
	if len(r.Xs) != 1 || !almost(r.Xs[0], 1001+4*byteMs115200) {
		t.Fatalf("xs=%v, want 1001 + 4 byte times", r.Xs)
	}
}

func TestTextLineParserWirePreservesGap(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	p.Ingest([]byte("1\n"), 1000)
	r := p.Ingest([]byte("2\n"), 3000)
	if len(r.Xs) != 1 || r.Xs[0] <= 2999 {
		t.Fatalf("xs=%v, want >2999 after a 2s pause", r.Xs)
	}
}

func TestTextLineParserStrictlyMonotonicWithinSameMillisecond(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	a := p.Ingest([]byte("1\n"), 1000)
	b := p.Ingest([]byte("2\n"), 1000)
	if !(b.Xs[0] > a.Xs[0]) {
		t.Fatalf("same-ms batch did not increase: %v then %v", a.Xs, b.Xs)
	}
}

func TestTextLineParserBaudChangeAppliesToNextBatch(t *testing.T) {
	baud := 115200.0
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig {
		return wireClock(func(c *waveform.WireClockConfig) { c.BaudRate = baud })
	}, nil)
	a := p.Ingest([]byte("1\n"), 1000)
	if !almost(a.Xs[0], 1000+2*byteMs115200) {
		t.Fatalf("first batch x=%v", a.Xs[0])
	}
	baud = 9600
	b := p.Ingest([]byte("2\n"), 2000)
	if want := 2000 + 2*(10.0/9600.0)*1000.0; !almost(b.Xs[0], want) {
		t.Fatalf("next batch x=%v, want %v", b.Xs[0], want)
	}
	// Serial parameters changed at runtime also apply to the next batch.
	p2 := waveform.NewTextLineParser(func() waveform.WireClockConfig {
		return wireClock(func(c *waveform.WireClockConfig) {
			c.BaudRate = 9600
			c.Parity = "even"
			c.StopBits = 1.5
		})
	}, nil)
	r := p2.Ingest([]byte("1\n"), 1000)
	bits := 1 + 8 + 1 + 1.5
	if want := 1000 + 2*(bits/9600.0)*1000.0; !almost(r.Xs[0], want) {
		t.Fatalf("8E1.5 x=%v, want %v", r.Xs[0], want)
	}
}

func TestTextLineParserClockDomainSwitchKeepsMonotonic(t *testing.T) {
	cfg := wireClock(nil)
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return cfg }, nil)
	w := p.Ingest([]byte("1\n"), 1_710_000_000_000)
	cfg.Domain = waveform.ClockDomainArrival
	a := p.Ingest([]byte("2\n"), 1000)
	if !(a.Xs[0] > w.Xs[0]) {
		t.Fatalf("arrival domain moved backwards: %v then %v", w.Xs, a.Xs)
	}
	cfg.Domain = waveform.ClockDomainWire
	w2 := p.Ingest([]byte("3\n"), 1000)
	if !(w2.Xs[0] > a.Xs[0]) {
		t.Fatalf("wire domain moved backwards: %v then %v", a.Xs, w2.Xs)
	}
	// Epoch milliseconds are preserved through both domains.
	if w.Xs[0] < 1_000_000_000_000 || w2.Xs[0] < 1_000_000_000_000 {
		t.Fatalf("X is not epoch milliseconds: wire=%v wire2=%v", w.Xs, w2.Xs)
	}
}

func TestTextLineParserEmptyOrInvalidBatchDoesNotAdvanceAnchor(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	first := p.Ingest([]byte("1\n"), 1000)
	if r := p.Ingest(nil, 5000); len(r.Xs) != 0 {
		t.Fatalf("empty batch produced %v", r.Xs)
	}
	if r := p.Ingest([]byte("no numbers here\n"), 5000); len(r.Xs) != 0 {
		t.Fatalf("line without samples produced %v", r.Xs)
	}
	next := p.Ingest([]byte("2\n"), 1001)
	want := 1001 + 2*byteMs115200
	if !almost(next.Xs[0], want) || next.Xs[0] >= 4000 {
		t.Fatalf("anchor advanced on empty batch: first=%v next=%v want=%v", first.Xs, next.Xs, want)
	}

	// A non-positive baud rate yields an illegal (infinite) step: the batch
	// produces no samples and the anchor stays where it was. After the
	// configuration is fixed, the next batch continues from the old anchor.
	baud := 115200.0
	bad := waveform.NewTextLineParser(func() waveform.WireClockConfig {
		return wireClock(func(c *waveform.WireClockConfig) { c.BaudRate = baud })
	}, nil)
	firstBad := bad.Ingest([]byte("1\n"), 1000)
	baud = 0
	if r := bad.Ingest([]byte("2\n"), 5000); len(r.Xs) != 0 {
		t.Fatalf("illegal baud produced %v", r.Xs)
	}
	baud = 115200
	after := bad.Ingest([]byte("3\n"), 1001)
	if len(after.Xs) != 1 || !almost(after.Xs[0], 1001+2*byteMs115200) || after.Xs[0] > firstBad.Xs[0]+2 {
		t.Fatalf("anchor after illegal baud = %v, first=%v, want ~%v", after.Xs, firstBad.Xs, 1001+2*byteMs115200)
	}
}

func TestTextLineParserReset(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	p.Ingest([]byte("1."), 9000)
	p.Reset()
	r := p.Ingest([]byte("2\n"), 1000)
	if len(r.PerChannel[0]) != 1 || r.PerChannel[0][0] != 2 {
		t.Fatalf("sample after reset = %v, want 2", r.PerChannel)
	}
	if want := 1000 + 2*byteMs115200; !almost(r.Xs[0], want) {
		t.Fatalf("anchor after reset = %v, want %v", r.Xs[0], want)
	}
	if got := p.Issues(); got != (waveform.Issues{}) {
		t.Fatalf("issues after reset = %+v, want zero", got)
	}
	if len(p.Labels()) != 0 {
		t.Fatalf("labels after reset = %v", p.Labels())
	}
}

func TestTextLineParserCarryoverBytesTrackedEvenWithoutSamples(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	p.Ingest([]byte("1234"), 1000)     // 4 bytes carried
	r := p.Ingest([]byte("5\n"), 1001) // complete line '12345\n' = 6 bytes
	if len(r.Xs) != 1 || !almost(r.Xs[0], 1001+6*byteMs115200) {
		t.Fatalf("xs=%v, want 1001 + 6 byte times", r.Xs)
	}
}

func TestTextLineParserMarkerModeAndIssues(t *testing.T) {
	prefix := ""
	p := waveform.NewTextLineParser(nil, func() string { return prefix })
	r := p.Ingest([]byte("[W25Q64] 8 MB, 128 blocks\n"), 1000)
	if got := nonNaN(t, r.PerChannel); !floats(got, []float64{8, 128}) {
		t.Fatalf("loose log samples = %v", got)
	}
	prefix = ">"
	r = p.Ingest([]byte("[W25Q64] 8 MB, 128 blocks\n"), 1001)
	if got := nonNaN(t, r.PerChannel); len(got) != 0 {
		t.Fatalf("marker log produced %v", got)
	}
	if got := p.Issues(); got.UnmarkedLines != 1 || got.Rejected != 0 {
		t.Fatalf("issues=%+v, want unmarked 1 rejected 0", got)
	}
	r = p.Ingest([]byte(">T:28.05\n"), 1002)
	if got := nonNaN(t, r.PerChannel); !floats(got, []float64{28.05}) {
		t.Fatalf("marker sample = %v", got)
	}

	p2 := waveform.NewTextLineParser(nil, func() string { return ">" })
	p2.Ingest([]byte(">T:28.05,mark\n>ok\n"), 1000)
	issues := p2.Issues()
	if issues.Rejected != 2 || issues.LastRejected != ">ok" {
		t.Fatalf("issues=%+v, want rejected 2 last >ok", issues)
	}
	p2.Reset()
	if got := p2.Issues(); got != (waveform.Issues{}) {
		t.Fatalf("issues after reset=%+v", got)
	}

	p3 := waveform.NewTextLineParser(nil, func() string { return ">" })
	p3.Ingest([]byte("  >T:28.05\nlog a\nlog b\n"), 1000)
	if got := p3.Issues(); got.UnmarkedLines != 3 || got.Rejected != 0 {
		t.Fatalf("issues=%+v, want unmarked 3", got)
	}
	p3.Ingest([]byte(">T:28.10\n"), 1001)
	if got := p3.Issues(); got.UnmarkedLines != 3 {
		t.Fatalf("unmarked changed after valid marked line: %+v", got)
	}

	p4 := waveform.NewTextLineParser(nil, func() string { return ">" })
	p4.Ingest([]byte(strings.Repeat("x", waveform.MaxRemainder+1)), 1000)
	if got := p4.Issues(); got.Truncated != 1 || got.Rejected != 0 {
		t.Fatalf("issues=%+v, want truncated 1 rejected 0", got)
	}
}

func TestTextLineParserMarkerModeXMonotonic(t *testing.T) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, func() string { return ">" })
	r := p.Ingest([]byte("log line 1 2 3\n>T:1\nlog 4 5\n>T:2\n"), 1000)
	if got := nonNaN(t, r.PerChannel); !floats(got, []float64{1, 2}) {
		t.Fatalf("samples=%v, want [1 2]", got)
	}
	if len(r.Xs) != 2 || !(r.Xs[1] > r.Xs[0]) {
		t.Fatalf("xs=%v, want 2 strictly increasing samples", r.Xs)
	}
}

func TestTextLineParserLabels(t *testing.T) {
	p := waveform.NewTextLineParser(nil, nil)
	p.Ingest([]byte("Sin:0.5,Cos:0.86\n"), 1000)
	labels := p.Labels()
	if len(labels) != 2 || labels[0] != "Sin" || labels[1] != "Cos" {
		t.Fatalf("labels=%v", labels)
	}
	// Labels are copied out: mutating the returned slice does not change the parser.
	labels[0] = "mutated"
	if got := p.Labels()[0]; got != "Sin" {
		t.Fatalf("parser labels mutated through returned slice: %q", got)
	}
	p.Reset()
	if len(p.Labels()) != 0 {
		t.Fatalf("labels after reset=%v", p.Labels())
	}
}

func TestTextLineParserSlidingWindowEnvelopeWatch(t *testing.T) {
	// Sanity: X is finite, epoch-ms and strictly increasing across many batches.
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig { return wireClock(nil) }, nil)
	now := 1710000000000.0
	prev := math.Inf(-1)
	for i := 0; i < 100; i++ {
		r := p.Ingest([]byte("1,2\n"), now+float64(i))
		for _, x := range r.Xs {
			if math.IsNaN(x) || math.IsInf(x, 0) || x <= prev {
				t.Fatalf("sample %d: x=%v not strictly after %v", i, x, prev)
			}
			prev = x
		}
	}
}
