package tiling_test

import (
	"testing"

	"github.com/kali20177/kart/native/internal/tiling"
)

func TestPanelDataSurvivesClosingAndReopening(t *testing.T) {
	l := tiling.Default()
	data := tiling.NewData()

	if data.Get(tiling.Messages).Count != 0 {
		t.Fatalf("fresh messages count = %d", data.Get(tiling.Messages).Count)
	}
	if n := data.Record(tiling.Messages); n != 1 {
		t.Fatalf("first record = %d, want 1", n)
	}
	if n := data.Record(tiling.Messages); n != 2 {
		t.Fatalf("second record = %d, want 2", n)
	}
	data.Record(tiling.Waveform)
	if got := data.Get(tiling.Waveform).Count; got != 1 {
		t.Fatalf("waveform count = %d, want 1", got)
	}

	// Hiding a view never touches the data store; the counter is still there
	// when the view comes back.
	l.Close(tiling.Messages)
	if got := data.Get(tiling.Messages).Count; got != 2 {
		t.Fatalf("messages count after close = %d, want 2", got)
	}
	l.Reopen(tiling.Messages)
	if got := data.Get(tiling.Messages).Count; got != 2 {
		t.Fatalf("messages count after reopen = %d, want 2", got)
	}
	if got := data.Get(tiling.Terminal).Count; got != 0 {
		t.Fatalf("terminal count = %d, want 0", got)
	}
	if got := data.Get(tiling.Unknown).Count; got != 0 {
		t.Fatalf("unknown panel count = %d, want 0", got)
	}
}
