package serial

import (
	goserial "go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// serialBackend is the production go.bug.st/serial implementation.
type serialBackend struct{}

func configToMode(cfg Config) *goserial.Mode {
	mode := &goserial.Mode{
		BaudRate: cfg.BaudRate,
		DataBits: cfg.DataBits,
		Parity:   toLibraryParity(cfg.Parity),
		StopBits: toLibraryStopBits(cfg.StopBits),
	}
	if cfg.InitialSignals != nil {
		mode.InitialStatusBits = &goserial.ModemOutputBits{
			DTR: cfg.InitialSignals.DTR,
			RTS: cfg.InitialSignals.RTS,
		}
	}
	return mode
}

func toLibraryParity(p Parity) goserial.Parity {
	switch p {
	case ParityOdd:
		return goserial.OddParity
	case ParityEven:
		return goserial.EvenParity
	case ParityMark:
		return goserial.MarkParity
	case ParitySpace:
		return goserial.SpaceParity
	default:
		return goserial.NoParity
	}
}

func toLibraryStopBits(s StopBits) goserial.StopBits {
	switch s {
	case StopBitsOnePointFive:
		return goserial.OnePointFiveStopBits
	case StopBitsTwo:
		return goserial.TwoStopBits
	default:
		return goserial.OneStopBit
	}
}

// realRawPort adapts go.bug.st/serial.Port to rawPort. Break(d) is the
// library's set/sleep/release pulse; the transport calls it exactly once per
// 250 ms pulse.
type realRawPort struct {
	goserial.Port
}

func (r *realRawPort) GetModemStatusBits() (rawModemStatus, error) {
	bits, err := r.Port.GetModemStatusBits()
	if err != nil {
		return rawModemStatus{}, err
	}
	return rawModemStatus{CTS: bits.CTS, DSR: bits.DSR, DCD: bits.DCD, RI: bits.RI}, nil
}

func (serialBackend) Open(path string, cfg Config) (rawPort, error) {
	cfg = cfg.normalized()
	libPort, err := goserial.Open(path, configToMode(cfg))
	if err != nil {
		return nil, err
	}
	if cfg.FlowControl == FlowControlHardware {
		// go.bug.st/serial v1.7.1 has no flow-control field and explicitly
		// clears CRTSCTS at open. Apply it on the same handle afterwards and
		// verify the driver retained the flag; fail loudly if it did not.
		if err := applyHardwareFlowControl(libPort); err != nil {
			_ = libPort.Close()
			return nil, err
		}
	}
	if err := setNonblocking(libPort); err != nil {
		_ = libPort.Close()
		return nil, err
	}
	return &realRawPort{Port: libPort}, nil
}

func (serialBackend) List() ([]rawPortInfo, error) {
	details, derr := enumerator.GetDetailedPortsList()
	var infos []rawPortInfo
	if derr == nil {
		for _, d := range details {
			if d == nil {
				continue
			}
			infos = append(infos, rawPortInfo{
				Name:         d.Name,
				Manufacturer: d.Manufacturer,
				Product:      d.Product,
				SerialNumber: d.SerialNumber,
				VID:          d.VID,
				PID:          d.PID,
			})
		}
	}
	// Fall back to the plain list when detailed enumeration is unavailable
	// or empty (some platforms/drivers).
	if derr != nil || len(infos) == 0 {
		names, nerr := goserial.GetPortsList()
		if nerr != nil {
			if derr != nil {
				return nil, derr
			}
			return nil, nerr
		}
		seen := make(map[string]bool, len(infos))
		for _, in := range infos {
			seen[in.Name] = true
		}
		for _, n := range names {
			if !seen[n] {
				infos = append(infos, rawPortInfo{Name: n})
			}
		}
	}
	return infos, nil
}
