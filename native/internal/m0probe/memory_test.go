package m0probe

import (
	"testing"
	"time"
)

func TestParseFootprintOutputReadsBothValues(t *testing.T) {
	out := `======================================================================
kart [12345]: 64-bit    Footprint: 28 MB (16384 bytes per page)
======================================================================

Auxiliary data:
    phys_footprint: 29360128 B
    phys_footprint_peak: 32505856 B
`
	fp, peak, ok := parseFootprintOutput(out)
	if !ok || fp != 29360128 || peak != 32505856 {
		t.Fatalf("parse = %d/%d ok=%v, want 29360128/32505856 true", fp, peak, ok)
	}
	if _, _, ok := parseFootprintOutput("no footprint here"); ok {
		t.Fatal("malformed footprint output reported ok")
	}
}

func TestSummarizeDurationsUsesNearestRankPercentiles(t *testing.T) {
	samples := make([]time.Duration, 100)
	for i := range samples {
		samples[i] = time.Duration(i+1) * time.Millisecond
	}
	s := SummarizeDurations(samples)
	if s.Trials != 100 || s.MinMs != 1 || s.MaxMs != 100 || s.MedianMs != 51 {
		t.Fatalf("summary = %+v", s)
	}
	if s.P95Ms != 96 {
		t.Fatalf("p95 = %v ms, want 96 (index 95 of 100)", s.P95Ms)
	}
	if s.MeanMs < 50.4 || s.MeanMs > 50.6 {
		t.Fatalf("mean = %v ms, want 50.5", s.MeanMs)
	}
	if empty := SummarizeDurations(nil); empty.Trials != 0 {
		t.Fatalf("empty summary = %+v", empty)
	}
}
