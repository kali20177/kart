// Package waveform is KART's pure waveform data plane: text line parsing,
// serial wire-clock synthesis, the per-channel columnar ring buffer and the
// min/max envelope query. Nothing here imports Viva or touches I/O; the clock,
// transport bytes and arrival timestamps are injected by the caller.
package waveform

import "math"

// ClockDomain selects how sample X timestamps are produced.
//
// wire is the synthetic cable clock of serial transports (serialport, webserial
// and a mock that paces bytes like a serial port). arrival uses the batch's
// arrival timestamp and is used by TCP, RTT and the local PTY.
type ClockDomain string

const (
	ClockDomainWire    ClockDomain = "wire"
	ClockDomainArrival ClockDomain = "arrival"
)

// WireClockConfig is the clock configuration read at every ingest, so baud rate
// and serial parameters changed at runtime take effect on the next batch.
type WireClockConfig struct {
	Domain   ClockDomain
	BaudRate float64
	DataBits int
	Parity   string
	StopBits float64
}

// BitsPerByte is 1 start bit + data bits + 1 parity bit when parity is enabled
// + stop bits (which may be 1.5).
func BitsPerByte(dataBits int, parity string, stopBits float64) float64 {
	parityBit := 0.0
	if parity != "" && parity != "none" {
		parityBit = 1
	}
	return 1 + float64(dataBits) + parityBit + stopBits
}

// ByteTimeMs is how long one byte occupies the wire, in milliseconds.
func ByteTimeMs(baudRate, bits float64) float64 {
	if baudRate == 0 {
		return math.Inf(1)
	}
	return bits / baudRate * 1000
}

// ResolveClockDomain maps a transport driver type to its clock domain: serial
// transports (and a serial-paced mock) synthesise wire time; everything else
// uses arrival time.
func ResolveClockDomain(driverType string) ClockDomain {
	switch driverType {
	case "serialport", "webserial", "mock":
		return ClockDomainWire
	default:
		return ClockDomainArrival
	}
}

// WireBatchResult is the X timestamps produced for one batch and the new
// monotonic anchor.
type WireBatchResult struct {
	Xs          []float64
	LastSampleX float64
}

// WireBatchXs advances the synthetic wire clock for a batch.
//
// base = max(now, lastSampleX), X_i = base + i*step (i=1..n). Within a batch X
// increases strictly; a following batch in the same millisecond continues from
// the previous sample instead of collapsing; an inter-batch idle gap is
// preserved because now overtakes lastSampleX. An empty batch, or a step that
// is not finite and positive, returns no samples and leaves the anchor
// untouched.
func WireBatchXs(now float64, n int, step, lastSampleX float64) WireBatchResult {
	if n <= 0 || !(step > 0) || math.IsInf(step, 0) || math.IsNaN(step) || math.IsNaN(now) {
		return WireBatchResult{LastSampleX: lastSampleX}
	}
	xs := make([]float64, n)
	x := math.Max(now, lastSampleX)
	for i := 0; i < n; i++ {
		x += step
		xs[i] = x
	}
	return WireBatchResult{Xs: xs, LastSampleX: x}
}
