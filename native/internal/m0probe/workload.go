package m0probe

import (
	"fmt"
	"math"
	"strings"

	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/waveform"
)

// SyntheticEpochMs is the fixed wall-clock epoch of the synthetic loads, so
// TimestampMs values are reproducible and never read the system clock.
const SyntheticEpochMs = 1_800_000_000_000

// LongMessageBytes is the size of the one over-4096 B frame in the message
// workload (8192 B, twice the legacy collapse threshold).
const LongMessageBytes = 8192

// LoadMessages fills store (capacity 5000 is expected) with a deterministic
// message workload: 4999 frames of 32/64/96/128 B and one 8192 B long frame
// at index 2500, RX/TX alternating, timestamps 20 ms apart. Every frame is
// allocated once and handed to the store; the store keeps that single raw
// copy.
func LoadMessages(store *Store) {
	sizes := []int{32, 64, 96, 128}
	for i := 0; i < store.Cap(); i++ {
		size := sizes[i%len(sizes)]
		if i == 2500 {
			size = LongMessageBytes
		}
		raw := make([]byte, size)
		prefix := fmt.Sprintf("frame-%04d ", i)
		copy(raw, prefix)
		for j := len(prefix); j < size; j++ {
			raw[j] = byte('a' + (i*7+j)%26)
		}
		if size > 1 {
			raw[size-1] = '\n'
		}
		dir := DirectionRX
		if i%2 == 1 {
			dir = DirectionTX
		}
		store.Append(Message{
			Direction:   dir,
			TimestampMs: SyntheticEpochMs + int64(i)*20,
			Kind:        KindFrame,
			Raw:         raw,
		})
	}
}

// LoadWaveform fills a default 200000-point ring with three channels by
// appending 250000 samples (1000 per batch) so the ring wraps and Dropped is
// 50000. It reuses waveform.Buffer, the ticket 04 data plane; the channel
// values are deterministic sin/cos/pressure patterns.
func LoadWaveform() *waveform.Buffer {
	const (
		total     = 250000
		batchSize = 1000
	)
	buf := waveform.NewBuffer(waveform.DefaultMaxHistoryPoints)
	for base := 0; base < total; base += batchSize {
		n := batchSize
		if base+n > total {
			n = total - base
		}
		xs := make([]float64, n)
		sinCol := make([]float64, n)
		cosCol := make([]float64, n)
		pressure := make([]float64, n)
		for i := 0; i < n; i++ {
			sample := base + i
			xs[i] = float64(sample)
			phase := float64(sample) * 0.01
			sinCol[i] = math.Sin(phase)
			cosCol[i] = math.Cos(phase)
			pressure[i] = 100 + 10*math.Sin(phase*0.25)
		}
		buf.Append(xs, [][]float64{sinCol, cosCol, pressure})
	}
	buf.SetLabels([]string{"Sin", "Cos", "Pressure"})
	return buf
}

// LoadTerminal creates a 98x34 terminal kernel with the 5000-line scrollback
// and feeds 5040 colored lines with Chinese/Japanese/emoji (the ticket 03
// workload payload). A fresh 34-row kernel scrolls ~5033 lines before the
// 5000-line scrollback is full (ticket 03's 5010-line feed started from a
// kernel that already held ~24 lines from its earlier screen updates), so 5040
// lines saturate the scrollback to exactly 5000. The caller owns Close.
func LoadTerminal() *terminal.Kernel {
	kernel := terminal.NewKernel(terminal.KernelOptions{
		Cols:       98,
		Rows:       34,
		Scrollback: terminal.DefaultScrollback,
	})
	var payload strings.Builder
	for i := 0; i < 5040; i++ {
		fmt.Fprintf(&payload, "\x1b[38;5;46mline-%04d\x1b[0m 中文数据 こんにちは 😀\r\n", i)
	}
	_, _ = kernel.Feed([]byte(payload.String()))
	return kernel
}
