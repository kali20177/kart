package waveform_test

import (
	"math"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func almost(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

func TestBitsPerByte(t *testing.T) {
	cases := []struct {
		name     string
		dataBits int
		parity   string
		stopBits float64
		want     float64
	}{
		{"8N1", 8, "none", 1, 10},
		{"8E1", 8, "even", 1, 11},
		{"7N1", 7, "none", 1, 9},
		{"8O2", 8, "odd", 2, 12},
		{"8N1.5", 8, "none", 1.5, 10.5},
		{"5N1", 5, "none", 1, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := waveform.BitsPerByte(tc.dataBits, tc.parity, tc.stopBits); got != tc.want {
				t.Fatalf("BitsPerByte(%d,%q,%v)=%v, want %v", tc.dataBits, tc.parity, tc.stopBits, got, tc.want)
			}
		})
	}
}

func TestByteTimeMs(t *testing.T) {
	if got := waveform.ByteTimeMs(115200, 10); !almost(got, 0.08680555555555555) {
		t.Fatalf("115200 8N1 byte time = %v", got)
	}
	if got := waveform.ByteTimeMs(9600, 10); !almost(got, 1.0416666666666667) {
		t.Fatalf("9600 8N1 byte time = %v", got)
	}
	ratio := waveform.ByteTimeMs(9600, 10) / waveform.ByteTimeMs(115200, 10)
	if !almost(ratio, 12) {
		t.Fatalf("baud ratio = %v, want 12", ratio)
	}
}

func TestResolveClockDomain(t *testing.T) {
	for _, d := range []string{"serialport", "webserial", "mock"} {
		if got := waveform.ResolveClockDomain(d); got != waveform.ClockDomainWire {
			t.Errorf("ResolveClockDomain(%q)=%q, want wire", d, got)
		}
	}
	for _, d := range []string{"tcp", "rtt", "pty", "unsupported", ""} {
		if got := waveform.ResolveClockDomain(d); got != waveform.ClockDomainArrival {
			t.Errorf("ResolveClockDomain(%q)=%q, want arrival", d, got)
		}
	}
}

func TestWireBatchXs(t *testing.T) {
	t.Run("batch advances strictly and first sample is after anchor", func(t *testing.T) {
		r := waveform.WireBatchXs(1000, 3, 2, math.Inf(-1))
		want := []float64{1002, 1004, 1006}
		assertFloatSlice(t, r.Xs, want)
		if r.LastSampleX != 1006 {
			t.Fatalf("last = %v, want 1006", r.LastSampleX)
		}
	})
	t.Run("same-millisecond batches do not collapse", func(t *testing.T) {
		a := waveform.WireBatchXs(1000, 2, 2, math.Inf(-1))
		b := waveform.WireBatchXs(1000, 1, 2, a.LastSampleX)
		assertFloatSlice(t, b.Xs, []float64{1006})
	})
	t.Run("inter-batch gap is preserved from arrival time", func(t *testing.T) {
		a := waveform.WireBatchXs(1000, 1, 2, math.Inf(-1))
		b := waveform.WireBatchXs(5000, 1, 2, a.LastSampleX)
		assertFloatSlice(t, b.Xs, []float64{5002})
	})
	t.Run("now behind last sample X never moves backwards", func(t *testing.T) {
		r := waveform.WireBatchXs(1000, 1, 2, 9002)
		assertFloatSlice(t, r.Xs, []float64{9004})
	})
	t.Run("empty batch or non-positive/NaN step does not advance anchor", func(t *testing.T) {
		cases := []struct {
			n    int
			step float64
		}{
			{0, 2}, {3, 0}, {3, -1}, {3, math.NaN()}, {3, math.Inf(1)},
		}
		for _, tc := range cases {
			r := waveform.WireBatchXs(1000, tc.n, tc.step, 777)
			if len(r.Xs) != 0 {
				t.Errorf("n=%d step=%v produced xs=%v, want empty", tc.n, tc.step, r.Xs)
			}
			if r.LastSampleX != 777 {
				t.Errorf("n=%d step=%v last=%v, want 777", tc.n, tc.step, r.LastSampleX)
			}
		}
	})
}

func assertFloatSlice(t *testing.T, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !almost(got[i], want[i]) {
			t.Fatalf("at %d: got %v, want %v (full got=%v)", i, got[i], want[i], got)
		}
	}
}
