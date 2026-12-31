package serial

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
)

// PortStatus is the enumeration snapshot status of one port.
type PortStatus string

const (
	PortStatusAvailable        PortStatus = "available"
	PortStatusBusy             PortStatus = "busy"
	PortStatusPermissionDenied PortStatus = "permission-denied"
	PortStatusNotFound         PortStatus = "not-found"
	PortStatusUnknown          PortStatus = "unknown"
)

// PortInfo is one enumerated port with metadata and a point-in-time probe
// snapshot. Busy is true only for lock-class errors; permission, missing and
// unplugged devices stay selectable so connecting reports the real error.
type PortInfo struct {
	Path         string
	Manufacturer string
	Product      string
	SerialNumber string
	VID          string
	PID          string
	Busy         bool
	Status       PortStatus
}

// Selectable reports whether the port should remain selectable in the UI.
func (p PortInfo) Selectable() bool { return !p.Busy }

// Connector is the seam used by Session: open a port and refresh the port
// list. *Manager is the production implementation; tests inject fakes.
type Connector interface {
	Open(ctx context.Context, path string, cfg Config) (Port, error)
	Enumerate(ctx context.Context) ([]PortInfo, error)
}

// Manager opens serial ports through go.bug.st/serial and enumerates ports
// with an occupancy probe. It rejects a second open of the same physical port
// (canonical callout alias) within this process and remembers open ports so
// enumeration skips probing them.
type Manager struct {
	mu           sync.Mutex
	open         map[string]struct{}
	backend      backend
	probeTimeout time.Duration
	goos         string
}

// NewManager returns the production manager backed by go.bug.st/serial.
func NewManager() *Manager {
	return newManagerWithBackend(serialBackend{}, time.Second, runtime.GOOS)
}

func newManagerWithBackend(b backend, probeTimeout time.Duration, goos string) *Manager {
	if probeTimeout <= 0 {
		probeTimeout = time.Second
	}
	return &Manager{
		open:         make(map[string]struct{}),
		backend:      b,
		probeTimeout: probeTimeout,
		goos:         goos,
	}
}

var _ Connector = (*Manager)(nil)

// Open validates cfg and opens path. A second in-process open of the same
// canonical port (e.g. /dev/tty.X and /dev/cu.X on macOS) fails with
// KindAlreadyOpen. Errors are wrapped with operation and path and keep a
// stable Kind for UI classification.
func (m *Manager) Open(ctx context.Context, path string, cfg Config) (Port, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := cfg.Validate(); err != nil {
		var e *Error
		if errors.As(err, &e) && e.Err != nil {
			return nil, &Error{Kind: e.Kind, Op: "open", Path: path, Err: e.Err}
		}
		return nil, wrapError("open", path, err)
	}
	if strings.TrimSpace(path) == "" {
		return nil, &Error{Kind: KindInvalidConfig, Op: "open", Path: path, Err: errors.New("empty port path")}
	}
	if err := ctx.Err(); err != nil {
		return nil, wrapError("open", path, err)
	}
	cfg = cfg.normalized()
	key := canonicalCalloutPath(path, m.goos)

	m.mu.Lock()
	if _, busy := m.open[key]; busy {
		m.mu.Unlock()
		return nil, &Error{Kind: KindAlreadyOpen, Op: "open", Path: path, Err: ErrAlreadyOpen}
	}
	m.open[key] = struct{}{}
	m.mu.Unlock()

	raw, err := m.backend.Open(path, cfg)
	if err != nil {
		m.mu.Lock()
		delete(m.open, key)
		m.mu.Unlock()
		return nil, wrapError("open", path, err)
	}
	if err := ctx.Err(); err != nil {
		_ = raw.Close()
		m.mu.Lock()
		delete(m.open, key)
		m.mu.Unlock()
		return nil, wrapError("open", path, err)
	}
	port := newPort(raw, path, func() {
		m.mu.Lock()
		delete(m.open, key)
		m.mu.Unlock()
	})
	return port, nil
}

// Enumerate returns the current port list with fresh probe snapshots. It
// never caches occupancy: every call probes all ports not owned by this
// manager, so a port that became free is reported available after refresh.
func (m *Manager) Enumerate(ctx context.Context) ([]PortInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, wrapError("enumerate", "", err)
	}
	infos, err := m.backend.List()
	if err != nil {
		return nil, wrapError("enumerate", "", err)
	}
	ports := normalizePortInfos(infos, m.goos)
	var wg sync.WaitGroup
	for i := range ports {
		if m.isOpen(ports[i].Path) {
			ports[i].Busy = false
			ports[i].Status = PortStatusAvailable
			continue
		}
		wg.Add(1)
		go func(i int, path string) {
			defer wg.Done()
			status := m.probe(ctx, path)
			ports[i].Status = status
			ports[i].Busy = status == PortStatusBusy
		}(i, ports[i].Path)
	}
	wg.Wait()
	return ports, nil
}

func (m *Manager) isOpen(path string) bool {
	key := canonicalCalloutPath(path, m.goos)
	m.mu.Lock()
	_, ok := m.open[key]
	m.mu.Unlock()
	return ok
}

func probeConfig() Config {
	return Config{
		BaudRate:       9600,
		DataBits:       8,
		StopBits:       StopBitsOne,
		Parity:         ParityNone,
		FlowControl:    FlowControlNone,
		InitialSignals: &Signals{},
	}
}

// probe opens the port briefly with 9600 8N1 and DTR/RTS requested low. A
// probe never reports busy for non-lock errors; timeout and cancel are
// unknown/not busy. A late open after timeout is closed by its goroutine.
func (m *Manager) probe(ctx context.Context, path string) PortStatus {
	timeout := m.probeTimeout
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		raw, err := m.backend.Open(path, probeConfig())
		if err == nil {
			_ = raw.Close()
		}
		result <- err
	}()
	select {
	case err := <-result:
		return probeStatus(err)
	case <-probeCtx.Done():
		return PortStatusUnknown
	}
}

func probeStatus(err error) PortStatus {
	if err == nil {
		return PortStatusAvailable
	}
	switch ClassifyError(err) {
	case KindBusy:
		return PortStatusBusy
	case KindPermission:
		return PortStatusPermissionDenied
	case KindNotFound:
		return PortStatusNotFound
	default:
		return PortStatusUnknown
	}
}

func canonicalCalloutPath(path, goos string) string {
	if goos == "darwin" && strings.HasPrefix(path, "/dev/tty.") {
		return "/dev/cu." + strings.TrimPrefix(path, "/dev/tty.")
	}
	return path
}

// isMacOSPseudoTerminal reports whether path is one of the macOS pseudo
// terminals that IOKit exposes but users cannot connect to as real serial.
func isMacOSPseudoTerminal(path, goos string) bool {
	if goos != "darwin" {
		return false
	}
	lower := strings.ToLower(path)
	return strings.Contains(lower, "debug-console") || strings.Contains(lower, "bluetooth-incoming-port")
}

func normalizePortInfos(infos []rawPortInfo, goos string) []PortInfo {
	out := make([]PortInfo, 0, len(infos))
	index := make(map[string]int, len(infos))
	for _, in := range infos {
		if in.Name == "" || isMacOSPseudoTerminal(in.Name, goos) {
			continue
		}
		path := canonicalCalloutPath(in.Name, goos)
		if i, ok := index[path]; ok {
			fillEmptyMetadata(&out[i], in)
			continue
		}
		index[path] = len(out)
		out = append(out, PortInfo{
			Path:         path,
			Manufacturer: in.Manufacturer,
			Product:      in.Product,
			SerialNumber: in.SerialNumber,
			VID:          in.VID,
			PID:          in.PID,
		})
	}
	return out
}

func fillEmptyMetadata(p *PortInfo, in rawPortInfo) {
	if p.Manufacturer == "" {
		p.Manufacturer = in.Manufacturer
	}
	if p.Product == "" {
		p.Product = in.Product
	}
	if p.SerialNumber == "" {
		p.SerialNumber = in.SerialNumber
	}
	if p.VID == "" {
		p.VID = in.VID
	}
	if p.PID == "" {
		p.PID = in.PID
	}
}
