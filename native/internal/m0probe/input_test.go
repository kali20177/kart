package m0probe_test

import (
	"bytes"
	"testing"

	"github.com/kali20177/kart/native/internal/m0probe"
)

func TestInputPathConservesBytesAcrossPartialFramesAndStoreEviction(t *testing.T) {
	path := m0probe.NewInputPath(m0probe.InputOptions{StoreLimit: 2, MaxFrameBytes: 16})
	batches := [][]byte{
		[]byte("alpha\nbe"),
		[]byte("ta\ngamma\ndelta"),
		[]byte("\n"),
	}
	for _, b := range batches {
		path.Feed(b, 1000)
	}
	if got := path.Frames(); got != 4 {
		t.Fatalf("frames = %d, want 4", got)
	}
	if got := path.FedBytes(); got != 23 {
		t.Fatalf("fed bytes = %d, want 23", got)
	}
	if got := path.FramedBytes(); got != 23 {
		t.Fatalf("framed bytes = %d, want 23", got)
	}
	if got := path.PendingBytes(); got != 0 {
		t.Fatalf("pending bytes = %d, want 0", got)
	}
	if got := path.EvictedBytes(); got != 11 {
		t.Fatalf("policy evicted bytes = %d, want 11 (alpha\\n + beta\\n)", got)
	}
	if got := path.RetainedBytes(); got != 12 {
		t.Fatalf("retained bytes = %d, want 12 (gamma\\n + delta\\n)", got)
	}
	if got := path.PolicyDroppedBytes(); got != 11 {
		t.Fatalf("policy dropped bytes = %d, want 11", got)
	}
	if got := path.UnexpectedLostBytes(); got != 0 {
		t.Fatalf("unexpected lost bytes = %d, want 0", got)
	}
	for i, want := range []string{"gamma\n", "delta\n"} {
		m, ok := path.Store().At(i)
		if !ok || string(m.Raw) != want {
			t.Fatalf("store.At(%d) = %q (ok=%v), want %q", i, m.Raw, ok, want)
		}
		if m.Kind != m0probe.KindLine || m.TimestampMs != 1000 {
			t.Fatalf("stored frame metadata = %+v", m)
		}
	}
}

func TestInputPathDropsOverlongFrameAsCountedPolicyDrop(t *testing.T) {
	path := m0probe.NewInputPath(m0probe.InputOptions{StoreLimit: 10, MaxFrameBytes: 8})
	path.Feed([]byte("123456789"), 1)
	path.Feed([]byte("ab\n"), 2) // "ab\n" continues the same overlong frame until its newline
	path.Feed([]byte("ok\n"), 3)

	if got := path.OverlongDrops(); got != 1 {
		t.Fatalf("overlong dropped frames = %d, want 1", got)
	}
	if got := path.Frames(); got != 1 {
		t.Fatalf("frames = %d, want 1", got)
	}
	m, ok := path.Store().At(0)
	if !ok || string(m.Raw) != "ok\n" {
		t.Fatalf("store = %q (ok=%v), want ok", m.Raw, ok)
	}
	if got := path.OverlongDropBytes(); got != 12 {
		t.Fatalf("overlong drop bytes = %d, want 12", got)
	}
	if got := path.FedBytes(); got != 15 {
		t.Fatalf("fed = %d, want 15", got)
	}
	if got := path.FramedBytes(); got != 3 {
		t.Fatalf("framed = %d, want 3", got)
	}
	if got := path.PendingBytes(); got != 0 {
		t.Fatalf("pending = %d, want 0", got)
	}
	if got := path.UnexpectedLostBytes(); got != 0 {
		t.Fatalf("unexpected lost = %d, want 0", got)
	}
}

func TestInputPathGeneratesDeterministicOneMiBStream(t *testing.T) {
	gen := m0probe.NewLineStream(1 << 20)
	var first []byte
	for i := 0; i < 5; i++ {
		batch := gen.Next(20972)
		if len(batch) != 20972 {
			t.Fatalf("batch %d len = %d", i, len(batch))
		}
		first = append(first, batch...)
	}
	again := m0probe.NewLineStream(1 << 20)
	var second []byte
	for i := 0; i < 5; i++ {
		second = append(second, again.Next(20972)...)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("stream generator is not deterministic")
	}
	if gen.Bytes() != int64(5*20972) {
		t.Fatalf("generator bytes = %d, want %d", gen.Bytes(), 5*20972)
	}
	if gen.FramesEmitted() == 0 {
		t.Fatal("generator emitted no complete frames")
	}
	if first[0] != 'R' {
		t.Fatalf("first stream byte = %q, want payload start", first[0])
	}
}
