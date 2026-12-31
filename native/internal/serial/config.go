// Package serial is the serial transport boundary: a unified context-aware
// transport, go.bug.st/serial backed ports, port enumeration with occupancy
// probing, DTR/RTS/Break control and the automatic reconnect state machine.
//
// The package is UI-free. Blocking platform I/O runs on dedicated goroutines;
// callers only observe ctx cancellation and Close through the Transport API.
package serial

import (
	"errors"
	"fmt"
	"strings"
)

// Limits mirror the legacy UI validation (src/utils/device/baud.ts).
const (
	MinBaudRate = 1
	MaxBaudRate = 10_000_000
)

// Parity is the line parity setting.
type Parity string

const (
	ParityNone  Parity = "none"
	ParityOdd   Parity = "odd"
	ParityEven  Parity = "even"
	ParityMark  Parity = "mark"
	ParitySpace Parity = "space"
)

// StopBits is the number of stop bits.
type StopBits string

const (
	StopBitsOne          StopBits = "1"
	StopBitsOnePointFive StopBits = "1.5"
	StopBitsTwo          StopBits = "2"
)

// FlowControl is the hardware flow control mode.
type FlowControl string

const (
	FlowControlNone     FlowControl = "none"
	FlowControlHardware FlowControl = "hardware"
)

// Signals are the output control lines the user wants asserted.
type Signals struct {
	DTR bool
	RTS bool
}

// ModemStatus are the input modem status lines reported by the port.
type ModemStatus struct {
	CTS bool
	DSR bool
	DCD bool
	RI  bool
}

// Config describes the line parameters for opening a serial port.
// Path is passed separately to Manager.Open / SessionOptions.
type Config struct {
	BaudRate    int
	DataBits    int
	StopBits    StopBits
	Parity      Parity
	FlowControl FlowControl

	// InitialSignals, when non-nil, is applied atomically while opening the
	// port (go.bug.st/serial's InitialStatusBits). nil leaves the output
	// lines untouched at open; PTYs on macOS reject modem-bit ioctls, so
	// virtual serial ports should leave it nil.
	InitialSignals *Signals
}

// DefaultConfig returns the application defaults: 115200 8N1, no flow
// control, output lines untouched at open.
func DefaultConfig() Config {
	return Config{
		BaudRate:    115200,
		DataBits:    8,
		StopBits:    StopBitsOne,
		Parity:      ParityNone,
		FlowControl: FlowControlNone,
	}
}

// ParseParity parses a parity name case-insensitively.
func ParseParity(s string) (Parity, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none":
		return ParityNone, nil
	case "odd":
		return ParityOdd, nil
	case "even":
		return ParityEven, nil
	case "mark":
		return ParityMark, nil
	case "space":
		return ParitySpace, nil
	default:
		return "", fmt.Errorf("unknown parity %q", s)
	}
}

// ParseStopBits parses 1, 1.5 or 2.
func ParseStopBits(s string) (StopBits, error) {
	switch strings.TrimSpace(s) {
	case "1":
		return StopBitsOne, nil
	case "1.5":
		return StopBitsOnePointFive, nil
	case "2":
		return StopBitsTwo, nil
	default:
		return "", fmt.Errorf("unknown stop bits %q", s)
	}
}

// ParseFlowControl parses "none" or "hardware".
func ParseFlowControl(s string) (FlowControl, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none":
		return FlowControlNone, nil
	case "hardware":
		return FlowControlHardware, nil
	default:
		return "", fmt.Errorf("unknown flow control %q", s)
	}
}

func (c Config) normalized() Config {
	if c.Parity == "" {
		c.Parity = ParityNone
	}
	if c.FlowControl == "" {
		c.FlowControl = FlowControlNone
	}
	return c
}

// Validate rejects values outside the documented ranges. It returns a
// structured *Error with KindInvalidConfig.
func (c Config) Validate() error {
	c = c.normalized()
	if c.BaudRate < MinBaudRate || c.BaudRate > MaxBaudRate {
		return invalidConfig(fmt.Sprintf("baud rate %d outside %d..%d", c.BaudRate, MinBaudRate, MaxBaudRate))
	}
	if c.DataBits < 5 || c.DataBits > 8 {
		return invalidConfig(fmt.Sprintf("data bits %d outside 5..8", c.DataBits))
	}
	switch c.StopBits {
	case StopBitsOne, StopBitsOnePointFive, StopBitsTwo:
	default:
		return invalidConfig(fmt.Sprintf("unsupported stop bits %q", c.StopBits))
	}
	switch c.Parity {
	case ParityNone, ParityOdd, ParityEven, ParityMark, ParitySpace:
	default:
		return invalidConfig(fmt.Sprintf("unsupported parity %q", c.Parity))
	}
	switch c.FlowControl {
	case FlowControlNone, FlowControlHardware:
	default:
		return invalidConfig(fmt.Sprintf("unsupported flow control %q", c.FlowControl))
	}
	return nil
}

func invalidConfig(msg string) error {
	return &Error{Kind: KindInvalidConfig, Op: "config", Err: errors.New(msg)}
}
