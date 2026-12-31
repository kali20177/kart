package m0probe_test

import (
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/waveform"
)

func TestMessageWorkloadLoadsFiveThousandWithTypicalAndLongFrames(t *testing.T) {
	store := m0probe.NewStore(m0probe.DefaultMessageLimit)
	m0probe.LoadMessages(store)
	if store.Len() != 5000 || store.Evicted() != 0 {
		t.Fatalf("len=%d evicted=%d, want 5000/0", store.Len(), store.Evicted())
	}
	var (
		longFrames int
		small      int
		rx, tx     int
		lastTS     int64
	)
	for i := 0; i < store.Len(); i++ {
		m, _ := store.At(i)
		if m.TimestampMs <= lastTS {
			t.Fatalf("timestamps not strictly increasing at %d: %d <= %d", i, m.TimestampMs, lastTS)
		}
		lastTS = m.TimestampMs
		switch m.Direction {
		case m0probe.DirectionRX:
			rx++
		case m0probe.DirectionTX:
			tx++
		default:
			t.Fatalf("unknown direction %v", m.Direction)
		}
		if m.Collapsed() {
			longFrames++
			if len(m.Raw) <= m0probe.CollapseThreshold {
				t.Fatalf("collapsed message raw len = %d", len(m.Raw))
			}
			if len(m.DisplayBytes()) != m0probe.CollapsePreviewBytes {
				t.Fatalf("collapsed preview len = %d", len(m.DisplayBytes()))
			}
		} else {
			if len(m.Raw) < 32 || len(m.Raw) > 128 {
				t.Fatalf("typical message %d raw len = %d, want 32..128", i, len(m.Raw))
			}
			small++
		}
	}
	if longFrames < 1 {
		t.Fatal("workload must contain at least one >4096 B long frame")
	}
	if small != 5000-longFrames {
		t.Fatalf("typical messages = %d, want %d", small, 5000-longFrames)
	}
	if rx == 0 || tx == 0 {
		t.Fatalf("direction mix rx=%d tx=%d", rx, tx)
	}
	if store.RetainedBytes() <= 5000*32 {
		t.Fatalf("retained bytes = %d, implausibly small", store.RetainedBytes())
	}
	if got := store.SearchText("frame-0001"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("SearchText(frame-0001) = %v, want [1]", got)
	}
}

func TestWaveformWorkloadFillsThreeChannelTwoHundredThousandRing(t *testing.T) {
	buf := m0probe.LoadWaveform()
	if buf.Len() != 200000 {
		t.Fatalf("len = %d, want 200000", buf.Len())
	}
	if buf.Channels() != 3 {
		t.Fatalf("channels = %d, want 3", buf.Channels())
	}
	if buf.Cap() != waveform.DefaultMaxHistoryPoints {
		t.Fatalf("cap = %d", buf.Cap())
	}
	if buf.Dropped() != 50000 || buf.Total() != 250000 {
		t.Fatalf("dropped=%d total=%d, want 50000/250000", buf.Dropped(), buf.Total())
	}
	if got := buf.MemoryBytes(); got != 6_400_000 {
		t.Fatalf("MemoryBytes = %d, want 6,400,000", got)
	}
	labels := buf.Labels()
	if len(labels) != 3 || labels[0] != "Sin" || labels[1] != "Cos" || labels[2] != "Pressure" {
		t.Fatalf("labels = %v", labels)
	}
	// The five newest samples are all finite and exactly 200000..249999 in X.
	snap := buf.Snapshot()
	if snap.X[0] != 50000 || snap.X[len(snap.X)-1] != 249999 {
		t.Fatalf("X span = %v..%v, want 50000..249999", snap.X[0], snap.X[len(snap.X)-1])
	}
}

func TestTerminalWorkloadFillsFiveThousandLineScrollback(t *testing.T) {
	kernel := m0probe.LoadTerminal()
	defer kernel.Close()
	snap := kernel.Snapshot()
	if snap.Cols != 98 || snap.Rows != 34 {
		t.Fatalf("grid = %dx%d, want 98x34", snap.Cols, snap.Rows)
	}
	if snap.ScrollbackLen != 5000 {
		t.Fatalf("scrollback len = %d, want 5000", snap.ScrollbackLen)
	}
	all := kernel.AllText()
	if !strings.Contains(all, "line-5039") || !strings.Contains(all, "中文数据 こんにちは 😀") {
		t.Fatalf("scrollback text missing expected colored CJK/emoji line")
	}
}
