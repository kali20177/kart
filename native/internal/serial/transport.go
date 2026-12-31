package serial

import (
	"context"
	"time"
)

// Transport is the unified transport boundary: context-aware blocking I/O
// and Close. Blocking platform calls live on dedicated goroutines; canceling
// ctx or calling Close wakes blocked Read/Write without waiting for data.
type Transport interface {
	Read(ctx context.Context, p []byte) (int, error)
	Write(ctx context.Context, p []byte) (int, error)
	Close() error
}

// Port is a serial port: a Transport plus serial control lines.
type Port interface {
	Transport

	// SetSignals sets both output lines. DTR is applied first, then RTS.
	SetSignals(ctx context.Context, signals Signals) error
	// ModemStatus reads the input status lines (CTS/DSR/DCD/RI).
	ModemStatus(ctx context.Context) (ModemStatus, error)
	// BreakPulse sends exactly one 250 ms break pulse and releases it. It is
	// never replayed by the reconnect state machine. Overlapping pulses are
	// rejected with ErrBreakInProgress.
	BreakPulse(ctx context.Context) error
	// Path is the port path this Port was opened with.
	Path() string
}

// BreakPulseDuration is the fixed duration of a break pulse.
const BreakPulseDuration = 250 * time.Millisecond

// rawModemStatus is the platform-independent modem status shape.
type rawModemStatus struct {
	CTS bool
	DSR bool
	DCD bool
	RI  bool
}

// rawPort is the thin platform seam (satisfied by go.bug.st/serial.Port).
type rawPort interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Close() error
	SetDTR(dtr bool) error
	SetRTS(rts bool) error
	Break(d time.Duration) error
	GetModemStatusBits() (rawModemStatus, error)
}

// rawPortInfo is one entry from the OS enumeration before normalization.
type rawPortInfo struct {
	Name         string
	Manufacturer string
	Product      string
	SerialNumber string
	VID          string
	PID          string
}

// backend is the real go.bug.st/serial implementation seam. Tests inject a
// fake backend to cover enumeration, probing and open error classification.
type backend interface {
	Open(path string, cfg Config) (rawPort, error)
	List() ([]rawPortInfo, error)
}
