package m0probe_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/kali20177/kart/native/internal/m0probe"
)

func payload(i int) []byte {
	sizes := []int{32, 64, 96, 128}
	size := sizes[i%len(sizes)]
	prefix := fmt.Sprintf("frame-%04d value=", i)
	b := make([]byte, size)
	copy(b, prefix)
	for j := len(prefix); j < size-1; j++ {
		b[j] = 'a' + byte((i+j)%26)
	}
	b[size-1] = '\n'
	return b
}

func TestStoreRetainsFiveThousandMessagesWithOneRawCopy(t *testing.T) {
	store := m0probe.NewStore(0)
	if store.Cap() != m0probe.DefaultMessageLimit || store.Cap() != 5000 {
		t.Fatalf("default capacity = %d, want 5000", store.Cap())
	}

	const total = 5000
	long := bytes.Repeat([]byte("0123456789abcdef"), 512) // 8192 B, over the 4096 B collapse threshold
	for i := 0; i < total; i++ {
		raw := payload(i)
		if i == 2500 {
			raw = append([]byte(nil), long...)
		}
		dir := m0probe.DirectionRX
		if i%2 == 1 {
			dir = m0probe.DirectionTX
		}
		store.Append(m0probe.Message{
			Direction:   dir,
			TimestampMs: int64(i) * 20,
			Kind:        m0probe.KindFrame,
			Raw:         raw,
		})
	}
	if store.Len() != total || store.Evicted() != 0 || store.EvictedBytes() != 0 {
		t.Fatalf("len=%d evicted=%d evictedBytes=%d, want 5000/0/0", store.Len(), store.Evicted(), store.EvictedBytes())
	}

	for i := 0; i < total; i++ {
		m, ok := store.At(i)
		if !ok {
			t.Fatalf("At(%d) missing", i)
		}
		if m.TimestampMs != int64(i)*20 {
			t.Fatalf("At(%d).TimestampMs = %d", i, m.TimestampMs)
		}
		wantDir := m0probe.DirectionRX
		if i%2 == 1 {
			wantDir = m0probe.DirectionTX
		}
		if m.Direction != wantDir {
			t.Fatalf("At(%d).Direction = %v, want %v", i, m.Direction, wantDir)
		}
		if m.Kind != m0probe.KindFrame {
			t.Fatalf("At(%d).Kind = %v", i, m.Kind)
		}
	}

	// The long frame is retained in full (one raw copy) and only its preview is
	// collapsed to 512 bytes; the preview must not allocate a second copy.
	longMsg, _ := store.At(2500)
	if len(longMsg.Raw) != len(long) {
		t.Fatalf("long raw len = %d, want %d", len(longMsg.Raw), len(long))
	}
	if !longMsg.Collapsed() {
		t.Fatal("8192 B frame should report Collapsed")
	}
	preview := longMsg.DisplayBytes()
	if len(preview) != m0probe.CollapsePreviewBytes || m0probe.CollapsePreviewBytes != 512 {
		t.Fatalf("long preview len = %d, want 512", len(preview))
	}
	if &preview[0] != &longMsg.Raw[0] {
		t.Fatal("collapsed preview is a copy; it must be a subslice of the one raw buffer")
	}
	short, _ := store.At(0)
	if short.Collapsed() || !bytes.Equal(short.DisplayBytes(), short.Raw) {
		t.Fatal("a 32 B frame must not collapse and must display its raw bytes")
	}
}

func TestStoreEvictsOldestAtCapacityAndCountsBytes(t *testing.T) {
	store := m0probe.NewStore(3)
	raws := [][]byte{[]byte("one\n"), []byte("two\n"), []byte("three\n")}
	for i, raw := range raws {
		store.Append(m0probe.Message{Direction: m0probe.DirectionRX, TimestampMs: int64(i), Kind: m0probe.KindFrame, Raw: raw})
	}
	store.Append(m0probe.Message{Direction: m0probe.DirectionTX, TimestampMs: 3, Kind: m0probe.KindFrame, Raw: []byte("four\n")})
	if store.Len() != 3 {
		t.Fatalf("len = %d, want 3", store.Len())
	}
	if store.Evicted() != 1 || store.EvictedBytes() != int64(len(raws[0])) {
		t.Fatalf("evicted=%d bytes=%d, want 1/%d", store.Evicted(), store.EvictedBytes(), len(raws[0]))
	}
	first, _ := store.At(0)
	if string(first.Raw) != "two\n" {
		t.Fatalf("oldest retained = %q, want two", first.Raw)
	}
	last, _ := store.At(2)
	if string(last.Raw) != "four\n" {
		t.Fatalf("newest = %q, want four", last.Raw)
	}
}

func TestStoreClearResetsAndReuses(t *testing.T) {
	store := m0probe.NewStore(0)
	store.Append(m0probe.Message{Direction: m0probe.DirectionRX, TimestampMs: 1, Kind: m0probe.KindFrame, Raw: []byte("hello\n")})
	store.Clear()
	if store.Len() != 0 || store.Evicted() != 0 || store.EvictedBytes() != 0 {
		t.Fatalf("after Clear: len=%d evicted=%d bytes=%d", store.Len(), store.Evicted(), store.EvictedBytes())
	}
	if _, ok := store.At(0); ok {
		t.Fatal("At(0) still readable after Clear")
	}
	if got := store.SearchText("hello"); len(got) != 0 {
		t.Fatalf("search after Clear = %v, want none", got)
	}
	store.Append(m0probe.Message{Direction: m0probe.DirectionTX, TimestampMs: 2, Kind: m0probe.KindFrame, Raw: []byte("again\n")})
	if store.Len() != 1 {
		t.Fatalf("append after Clear: len = %d", store.Len())
	}
}

func TestStoreSearchTextAndBytesAreCaseInsensitiveOrExact(t *testing.T) {
	store := m0probe.NewStore(0)
	store.Append(m0probe.Message{Raw: []byte("Hello world\n")})
	store.Append(m0probe.Message{Raw: []byte("nothing here\n")})
	store.Append(m0probe.Message{Raw: []byte{0xDE, 0xAD, 0x00, 0x48, 0x65, 0x4C, 0x4C, 0x4F}})

	// Text search is case-insensitive over the derived ASCII view; both the
	// plain-text message and the byte message (ASCII "..HELLO") match.
	if got := store.SearchText("hello"); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("SearchText(hello) = %v, want [0 2]", got)
	}
	if got := store.SearchText(""); len(got) != 0 {
		t.Fatalf("SearchText(empty) = %v, want none", got)
	}
	// Hex search is a byte-subsequence match on the raw bytes, so the ASCII
	// spelling "Hello" does not match the binary message's bytes 0xDE 0xAD.
	if got := store.SearchBytes([]byte{0xDE, 0xAD}); len(got) != 1 || got[0] != 2 {
		t.Fatalf("SearchBytes(DE AD) = %v, want [2]", got)
	}
	if got := store.SearchBytes([]byte("Hello")); len(got) != 1 || got[0] != 0 {
		t.Fatalf("SearchBytes(Hello) = %v, want [0]", got)
	}
	if got := store.SearchBytes(nil); len(got) != 0 {
		t.Fatalf("SearchBytes(nil) = %v, want none", got)
	}
}

func TestMessageDerivedViewsDoNotMutateRaw(t *testing.T) {
	m := m0probe.Message{Direction: m0probe.DirectionRX, TimestampMs: 7, Kind: m0probe.KindFrame, Raw: []byte("A\x00B\n")}
	if got := m0probe.ASCIIView(m.Raw); got != "A.B." {
		t.Fatalf("ASCIIView = %q, want %q", got, "A.B.")
	}
	if got := m0probe.HexView(m.Raw); got != "41 00 42 0A" {
		t.Fatalf("HexView = %q", got)
	}
	if string(m.Raw) != "A\x00B\n" {
		t.Fatalf("derived views mutated raw: %q", m.Raw)
	}
}
