package waveform_test

import (
	"math"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func TestStreamAutoChannelDetectionLabelsAndIssues(t *testing.T) {
	prefix := ""
	cfg := wireClock(nil)
	now := 1_710_000_000_000.0
	clockCalls := 0
	s := waveform.NewStream(100, func() waveform.WireClockConfig { return cfg }, func() string { return prefix })
	if s.Buffer().Cap() != 100 {
		t.Fatalf("cap=%d, want 100", s.Buffer().Cap())
	}
	if s.ChannelCount() != 0 || len(s.Labels()) != 0 {
		t.Fatalf("empty stream channels=%d labels=%v", s.ChannelCount(), s.Labels())
	}

	r := s.Ingest([]byte("Sin:0.5,Cos:0.86\n"), now)
	if len(r.Xs) != 1 {
		t.Fatalf("xs=%v, want one sample", r.Xs)
	}
	if s.ChannelCount() != 2 {
		t.Fatalf("channels=%d, want 2 (auto-detected from labels)", s.ChannelCount())
	}
	if labels := s.Labels(); len(labels) != 2 || labels[0] != "Sin" || labels[1] != "Cos" {
		t.Fatalf("labels=%v", labels)
	}
	snap := s.Buffer().Snapshot()
	checkChannels(t, snap.Channels, [][]float64{{0.5}, {0.86}})
	if snap.X[0] < 1e12 {
		t.Fatalf("X=%v is not epoch milliseconds", snap.X[0])
	}

	// An unlabelled three-token line expands channels to 3; names stay for the
	// first two and the missing name is empty (the UI falls back to CH3).
	s.Ingest([]byte("1,2,3\n"), now+10)
	if s.ChannelCount() != 3 {
		t.Fatalf("channels=%d, want 3", s.ChannelCount())
	}
	labels := s.Labels()
	if len(labels) != 3 || labels[0] != "Sin" || labels[1] != "Cos" || labels[2] != "" {
		t.Fatalf("labels after expansion=%v", labels)
	}
	snap = s.Buffer().Snapshot()
	checkChannels(t, snap.Channels, [][]float64{{0.5, 1}, {0.86, 2}, {math.NaN(), 3}})

	// Marker mode: logs and indented markers are unmarked, bad marked lines are
	// rejected, and only the valid marked line reaches the buffer.
	prefix = ">"
	before := s.Buffer().Len()
	s.Ingest([]byte("[W25Q64] 8 MB, 128 blocks\n"), now+20)
	s.Ingest([]byte("  >Sin:1\n"), now+21)
	s.Ingest([]byte(">Sin:bad,Cos:2\n"), now+22)
	issues := s.Issues()
	if issues.UnmarkedLines != 2 || issues.Rejected != 1 || issues.LastRejected != ">Sin:bad,Cos:2" {
		t.Fatalf("issues=%+v, want unmarked=2 rejected=1", issues)
	}
	if s.Buffer().Len() != before {
		t.Fatalf("issues-only batches added samples: len=%d", s.Buffer().Len())
	}
	s.Ingest([]byte(">Sin:1.5,Cos:2.5\n"), now+30)
	if s.Buffer().Len() != before+1 {
		t.Fatalf("valid marked line did not append: len=%d", s.Buffer().Len())
	}
	snap = s.Buffer().Snapshot()
	last := len(snap.X) - 1
	if snap.Channels[0][last] != 1.5 || snap.Channels[1][last] != 2.5 {
		t.Fatalf("last sample = %v/%v, want 1.5/2.5", snap.Channels[0][last], snap.Channels[1][last])
	}

	// A later label expands channels; existing samples of the new channel are
	// backfilled with NaN in the ring buffer and history keeps alignment.
	s3 := waveform.NewStream(10, nil, nil)
	s3.Ingest([]byte("A:1\n"), now+40)
	s3.Ingest([]byte("B:2\n"), now+41)
	if s3.ChannelCount() != 2 {
		t.Fatalf("channels=%d, want 2 after new label", s3.ChannelCount())
	}
	snap3 := s3.Buffer().Snapshot()
	if len(snap3.Channels) != 2 || snap3.Channels[1][len(snap3.X)-1] != 2 {
		t.Fatalf("new channel data missing: channels=%d snapshot=%v", len(snap3.Channels), snap3.Channels)
	}
	if snap3.Channels[0][0] != 1 || !math.IsNaN(snap3.Channels[0][1]) || !math.IsNaN(snap3.Channels[1][0]) || snap3.Channels[1][1] != 2 {
		t.Fatalf("expanded channel history = %v, want ch0 [1 NaN], ch1 [NaN 2]", snap3.Channels)
	}

	// Switching the clock domain at runtime never moves X backwards.
	lastX := snap.X[len(snap.X)-1]
	cfg.Domain = waveform.ClockDomainArrival
	s.Ingest([]byte(">9\n"), 1000)
	snap = s.Buffer().Snapshot()
	newX := snap.X[len(snap.X)-1]
	if !(newX > lastX) {
		t.Fatalf("domain switch moved X backwards: %v -> %v", lastX, newX)
	}
	_ = clockCalls

	// Truncated lines are counted separately.
	prefix = ""
	s2 := waveform.NewStream(10, nil, func() string { return ">" })
	s2.Ingest([]byte(strings.Repeat("x", waveform.MaxRemainder+1)), 1000)
	if got := s2.Issues(); got.Truncated != 1 || got.Rejected != 0 {
		t.Fatalf("truncated issues=%+v", got)
	}
}

func TestStreamResetClearsParserBufferLabelsAndIssues(t *testing.T) {
	prefix := ">"
	s := waveform.NewStream(5, nil, func() string { return prefix })
	s.Ingest([]byte(">T:1,B:2\n"), 1000)
	s.Ingest([]byte("log line\n"), 1001)
	s.Ingest([]byte(">T:bad\n"), 1002)
	if s.Buffer().Len() != 1 || s.ChannelCount() != 2 || s.Issues().UnmarkedLines != 1 || s.Issues().Rejected != 1 {
		t.Fatalf("precondition failed: len=%d channels=%d issues=%+v", s.Buffer().Len(), s.ChannelCount(), s.Issues())
	}
	s.Ingest([]byte("T:3"), 1003) // half-line carryover
	s.Reset()
	if s.Buffer().Len() != 0 || s.Buffer().Channels() != 0 || s.Buffer().Dropped() != 0 ||
		s.ChannelCount() != 0 || len(s.Labels()) != 0 || s.Issues() != (waveform.Issues{}) {
		t.Fatalf("after reset: len=%d channels=%d dropped=%d labels=%v issues=%+v",
			s.Buffer().Len(), s.Buffer().Channels(), s.Buffer().Dropped(), s.Labels(), s.Issues())
	}
	// Carryover was cleared too, so "2\n" is a complete new line.
	prefix = ""
	r := s.Ingest([]byte("2\n"), 2000)
	if len(r.PerChannel) != 1 || len(r.PerChannel[0]) != 1 || r.PerChannel[0][0] != 2 {
		t.Fatalf("after reset ingest=%v, want sample 2", r.PerChannel)
	}
}

func TestStreamDefaultHistoryCapacity(t *testing.T) {
	s := waveform.NewStream(0, nil, nil)
	if s.Buffer().Cap() != waveform.DefaultMaxHistoryPoints {
		t.Fatalf("default stream cap=%d, want %d", s.Buffer().Cap(), waveform.DefaultMaxHistoryPoints)
	}
}

func TestStreamAppendSamplesKeepsLabelsAndAnchor(t *testing.T) {
	cfg := wireClock(nil)
	s := waveform.NewStream(10, func() waveform.WireClockConfig { return cfg }, nil)
	s.AppendSamples(
		[]float64{1000, 1001, 1002},
		[][]float64{{1, 2, 3}, {4, 5, 6}},
		[]string{"A", "B"},
	)
	if s.Buffer().Len() != 3 || s.ChannelCount() != 2 {
		t.Fatalf("after AppendSamples len=%d channels=%d, want 3/2", s.Buffer().Len(), s.ChannelCount())
	}
	if labels := s.Labels(); len(labels) != 2 || labels[0] != "A" || labels[1] != "B" {
		t.Fatalf("labels=%v, want [A B]", labels)
	}
	snap := s.Buffer().Snapshot()
	if len(snap.Labels) != 2 || snap.Labels[0] != "A" || snap.Labels[1] != "B" {
		t.Fatalf("buffer labels=%v, want [A B]", snap.Labels)
	}
	checkChannels(t, snap.Channels, [][]float64{{1, 2, 3}, {4, 5, 6}})

	// A later text ingest reuses the appended labels and continues after the
	// appended X anchor even when its arrival time is older.
	r := s.Ingest([]byte("A:10\n"), 1000)
	if len(r.Xs) != 1 || !(r.Xs[0] > 1002) {
		t.Fatalf("ingest X=%v, want continuation after appended anchor 1002", r.Xs)
	}
	snap = s.Buffer().Snapshot()
	last := len(snap.X) - 1
	if snap.Channels[0][last] != 10 || !math.IsNaN(snap.Channels[1][last]) {
		t.Fatalf("ingested last sample = %v/%v, want A=10 B=NaN", snap.Channels[0][last], snap.Channels[1][last])
	}
	if labels := s.Labels(); len(labels) != 2 || labels[0] != "A" || labels[1] != "B" {
		t.Fatalf("labels after ingest=%v, want [A B]", labels)
	}

	// An empty append is a no-op.
	before := s.Buffer().Len()
	s.AppendSamples(nil, nil, nil)
	if s.Buffer().Len() != before {
		t.Fatalf("empty AppendSamples changed len %d -> %d", before, s.Buffer().Len())
	}
}
