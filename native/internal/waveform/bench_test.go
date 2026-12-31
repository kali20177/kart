package waveform_test

import (
	"math"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func benchBuffer(n int, channels int) *waveform.Buffer {
	b := waveform.NewBuffer(waveform.DefaultMaxHistoryPoints)
	xs := make([]float64, n)
	ch := make([][]float64, channels)
	for c := range ch {
		ch[c] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		xs[i] = float64(i)
		for c := 0; c < channels; c++ {
			ch[c][i] = math.Sin(float64(i)/(float64(c+1)*37)) + float64(c)
		}
	}
	b.Append(xs, ch)
	return b
}

func BenchmarkBufferAppend1000x3(b *testing.B) {
	buf := waveform.NewBuffer(waveform.DefaultMaxHistoryPoints)
	const n = 1000
	xs := make([]float64, n)
	ch := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
	for i := 0; i < n; i++ {
		xs[i] = 1_700_000_000_000 + float64(i)
		ch[0][i], ch[1][i], ch[2][i] = float64(i), float64(i)*2, float64(i)*3
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		xs[0]++
		buf.Append(xs, ch)
	}
}

func BenchmarkEnvelope200k3chFullWidth1000(b *testing.B) {
	buf := benchBuffer(200000, 3)
	var env waveform.Envelope
	env.Run(buf, 0, 199999, 1000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env.Run(buf, 0, 199999, 1000)
	}
}

func BenchmarkEnvelope200k3chWindow5000Width1000(b *testing.B) {
	buf := benchBuffer(200000, 3)
	var env waveform.Envelope
	env.Run(buf, 194999, 199999, 1000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env.Run(buf, 194999, 199999, 1000)
	}
}

func BenchmarkEnvelopeWindow5000Width1000(b *testing.B) {
	buf := benchBuffer(5000, 3)
	var env waveform.Envelope
	env.Run(buf, 0, 4999, 1000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env.Run(buf, 0, 4999, 1000)
	}
}

func BenchmarkIngestWireBatch100Lines2ch(b *testing.B) {
	p := waveform.NewTextLineParser(func() waveform.WireClockConfig {
		return waveform.WireClockConfig{Domain: waveform.ClockDomainWire, BaudRate: 115200, DataBits: 8, Parity: "none", StopBits: 1}
	}, nil)
	line := []byte("12.5,34.75\n")
	payload := make([]byte, 0, len(line)*100)
	for i := 0; i < 100; i++ {
		payload = append(payload, line...)
	}
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Ingest(payload, float64(i))
	}
}
