package serial

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"testing"
	"time"

	goserial "go.bug.st/serial"
)

func portInfo(name string, extra ...string) rawPortInfo {
	info := rawPortInfo{Name: name}
	if len(extra) > 0 {
		info.Manufacturer = extra[0]
	}
	if len(extra) > 1 {
		info.VID = extra[1]
	}
	if len(extra) > 2 {
		info.PID = extra[2]
	}
	return info
}

func withTimeout[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for value")
		var zero T
		return zero
	}
}

func TestCanonicalCalloutPath(t *testing.T) {
	cases := []struct{ in, goos, want string }{
		{"/dev/tty.usbserial-2430", "darwin", "/dev/cu.usbserial-2430"},
		{"/dev/cu.usbserial-2430", "darwin", "/dev/cu.usbserial-2430"},
		{"/dev/ttyUSB0", "linux", "/dev/ttyUSB0"},
		{"/dev/tty.usbserial-2430", "linux", "/dev/tty.usbserial-2430"},
		{"COM5", "windows", "COM5"},
	}
	for _, tc := range cases {
		if got := canonicalCalloutPath(tc.in, tc.goos); got != tc.want {
			t.Errorf("canonicalCalloutPath(%q, %q) = %q, want %q", tc.in, tc.goos, got, tc.want)
		}
	}
}

func TestIsMacOSPseudoTerminal(t *testing.T) {
	cases := []struct {
		path string
		goos string
		want bool
	}{
		{"/dev/tty.debug-console", "darwin", true},
		{"/dev/cu.debug-console", "darwin", true},
		{"/dev/tty.Bluetooth-Incoming-Port", "darwin", true},
		{"/dev/cu.Bluetooth-Incoming-Port", "darwin", true},
		{"/dev/tty.usbserial-2430", "darwin", false},
		{"/dev/tty.usbmodem2303", "darwin", false},
		{"/dev/tty.debug-console", "linux", false},
		{"/dev/tty.Bluetooth-Incoming-Port", "linux", false},
		{"/dev/tty.Bluetooth-Incoming-Port", "windows", false},
	}
	for _, tc := range cases {
		if got := isMacOSPseudoTerminal(tc.path, tc.goos); got != tc.want {
			t.Errorf("isMacOSPseudoTerminal(%q, %q) = %v, want %v", tc.path, tc.goos, got, tc.want)
		}
	}
}

func TestEnumerateNormalizesFiltersAndDedupes(t *testing.T) {
	b := newFakeBackend()
	b.setList(func() ([]rawPortInfo, error) {
		return []rawPortInfo{
			portInfo("/dev/tty.usbserial-2430", "QinHeng", "1a86", "7523"),
			portInfo("/dev/tty.usbmodem2303", "STMicroelectronics"),
			portInfo("/dev/tty.debug-console"),
			portInfo("/dev/tty.Bluetooth-Incoming-Port"),
			portInfo("/dev/cu.usbserial-2430", "duplicate"),
		}, nil
	})
	m := newManagerWithBackend(b, time.Second, "darwin")
	ports, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	if len(ports) != 2 {
		t.Fatalf("Enumerate returned %d ports (%+v), want 2", len(ports), ports)
	}
	if ports[0].Path != "/dev/cu.usbserial-2430" || ports[0].VID != "1a86" || ports[0].PID != "7523" {
		t.Fatalf("ports[0] = %+v", ports[0])
	}
	if ports[0].Manufacturer != "QinHeng" {
		t.Fatalf("duplicate entry overwrote detailed metadata: %+v", ports[0])
	}
	if ports[1].Path != "/dev/cu.usbmodem2303" || ports[1].Manufacturer != "STMicroelectronics" {
		t.Fatalf("ports[1] = %+v", ports[1])
	}

	// Non-darwin: no pseudo filtering and no tty->cu conversion.
	linux := newManagerWithBackend(b, time.Second, "linux")
	lports, err := linux.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("linux Enumerate: %v", err)
	}
	if len(lports) != 5 {
		t.Fatalf("linux Enumerate returned %d ports (%+v), want 5 (no darwin filtering/dedupe)", len(lports), lports)
	}
}

func TestEnumerateProbeStatusesOnlyLockClassIsBusy(t *testing.T) {
	b := newFakeBackend()
	b.setList(func() ([]rawPortInfo, error) {
		return []rawPortInfo{
			portInfo("/dev/busy"), portInfo("/dev/perm"), portInfo("/dev/missing"),
			portInfo("/dev/invalid"), portInfo("/dev/free"),
		}, nil
	})
	b.setOpen(func(path string, cfg Config) (rawPort, error) {
		switch path {
		case "/dev/busy":
			return nil, fakePortError{code: goserial.PortBusy}
		case "/dev/perm":
			return nil, fakePortError{code: goserial.PermissionDenied}
		case "/dev/missing":
			return nil, syscall.ENOENT
		case "/dev/invalid":
			return nil, fakePortError{code: goserial.InvalidSerialPort}
		default:
			return newFakeRaw(), nil
		}
	})
	m := newManagerWithBackend(b, time.Second, "linux")
	ports, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	want := []struct {
		path       string
		status     PortStatus
		busy       bool
		selectable bool
	}{
		{"/dev/busy", PortStatusBusy, true, false},
		{"/dev/perm", PortStatusPermissionDenied, false, true},
		{"/dev/missing", PortStatusNotFound, false, true},
		{"/dev/invalid", PortStatusUnknown, false, true},
		{"/dev/free", PortStatusAvailable, false, true},
	}
	if len(ports) != len(want) {
		t.Fatalf("ports = %+v", ports)
	}
	for i, w := range want {
		p := ports[i]
		if p.Path != w.path || p.Status != w.status || p.Busy != w.busy || p.Selectable() != w.selectable {
			t.Errorf("port[%d] = %+v (selectable=%v), want path=%s status=%s busy=%v selectable=%v", i, p, p.Selectable(), w.path, w.status, w.busy, w.selectable)
		}
	}
	// All probes use 9600 8N1 with DTR/RTS requested low so opening does not
	// disturb the device lines.
	calls := b.openCalls()
	if len(calls) != len(want) {
		t.Fatalf("probe open calls = %d, want %d", len(calls), len(want))
	}
	for _, c := range calls {
		if c.cfg.BaudRate != 9600 || c.cfg.DataBits != 8 || c.cfg.StopBits != StopBitsOne || c.cfg.Parity != ParityNone {
			t.Errorf("probe %s config = %+v, want 9600 8N1", c.path, c.cfg)
		}
		if c.cfg.InitialSignals == nil || c.cfg.InitialSignals.DTR || c.cfg.InitialSignals.RTS {
			t.Errorf("probe %s InitialSignals = %+v, want non-nil false/false", c.path, c.cfg.InitialSignals)
		}
	}
}

func TestEnumerateReProbesEveryCall(t *testing.T) {
	b := newFakeBackend()
	b.setList(func() ([]rawPortInfo, error) { return []rawPortInfo{portInfo("/dev/x")}, nil })
	busy := true
	b.setOpen(func(path string, cfg Config) (rawPort, error) {
		if busy {
			return nil, fakePortError{code: goserial.PortBusy}
		}
		return newFakeRaw(), nil
	})
	m := newManagerWithBackend(b, time.Second, "linux")
	first, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate 1: %v", err)
	}
	if !first[0].Busy || first[0].Status != PortStatusBusy {
		t.Fatalf("first snapshot = %+v, want busy", first[0])
	}
	busy = false
	second, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate 2: %v", err)
	}
	if second[0].Busy || second[0].Status != PortStatusAvailable {
		t.Fatalf("second snapshot = %+v, want available (refresh must re-probe)", second[0])
	}
	if calls := b.openCalls(); len(calls) != 2 {
		t.Fatalf("probe calls = %d, want 2 (no cached occupancy)", len(calls))
	}
}

func TestManagerOpenRejectsSecondOpenAndSkipsOwnProbe(t *testing.T) {
	b := newFakeBackend()
	b.setList(func() ([]rawPortInfo, error) { return []rawPortInfo{portInfo("/dev/x")}, nil })
	m := newManagerWithBackend(b, time.Second, "linux")
	p1, err := m.Open(context.Background(), "/dev/x", DefaultConfig())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := m.Open(context.Background(), "/dev/x", DefaultConfig()); err == nil || KindOf(err) != KindAlreadyOpen || !errors.Is(err, ErrAlreadyOpen) {
		t.Fatalf("second Open = %v (kind %q), want already-open", err, KindOf(err))
	}
	if calls := b.openCalls(); len(calls) != 1 {
		t.Fatalf("backend opens = %d, want 1", len(calls))
	}

	// Enumerate skips probing ports owned by this manager (even if another
	// process would report busy); the port stays selectable for app-level UI.
	ports, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	if len(ports) != 1 || ports[0].Busy || ports[0].Status != PortStatusAvailable || !ports[0].Selectable() {
		t.Fatalf("own port snapshot = %+v, want available and not busy", ports[0])
	}
	for _, c := range b.openCalls() {
		if c.cfg.InitialSignals != nil && c.cfg.InitialSignals.DTR == false && c.cfg.InitialSignals.RTS == false {
			t.Fatalf("probe opened own port: %+v", c)
		}
	}
	if err := p1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	p2, err := m.Open(context.Background(), "/dev/x", DefaultConfig())
	if err != nil {
		t.Fatalf("Open after Close: %v", err)
	}
	_ = p2.Close()
}

func TestManagerOpenAliasesCollideOnDarwin(t *testing.T) {
	b := newFakeBackend()
	m := newManagerWithBackend(b, time.Second, "darwin")
	p, err := m.Open(context.Background(), "/dev/tty.usbserial-2430", DefaultConfig())
	if err != nil {
		t.Fatalf("Open tty: %v", err)
	}
	defer p.Close()
	if _, err := m.Open(context.Background(), "/dev/cu.usbserial-2430", DefaultConfig()); !errors.Is(err, ErrAlreadyOpen) {
		t.Fatalf("Open cu alias = %v, want ErrAlreadyOpen", err)
	}
}

func TestManagerOpenWrapsClassifiedErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		kind ErrorKind
	}{
		{"busy", fakePortError{code: goserial.PortBusy}, KindBusy},
		{"permission", fakePortError{code: goserial.PermissionDenied}, KindPermission},
		{"not found", syscall.ENOENT, KindNotFound},
		{"invalid port", fakePortError{code: goserial.InvalidSerialPort}, KindInvalidPort},
		{"invalid baud", fakePortError{code: goserial.InvalidSpeed}, KindInvalidConfig},
		{"unsupported", ErrFlowControlUnsupported, KindUnsupported},
		{"io", errors.New("driver exploded"), KindIO},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBackend()
			b.setOpen(func(path string, cfg Config) (rawPort, error) { return nil, tc.err })
			m := newManagerWithBackend(b, time.Second, "linux")
			_, err := m.Open(context.Background(), "/dev/x", DefaultConfig())
			if err == nil {
				t.Fatal("Open succeeded, want error")
			}
			if got := KindOf(err); got != tc.kind {
				t.Errorf("KindOf(%v) = %q, want %q", err, got, tc.kind)
			}
			var serr *Error
			if !errors.As(err, &serr) {
				t.Errorf("error %T is not *Error", err)
			} else if serr.Path != "/dev/x" || serr.Op != "open" {
				t.Errorf("structured error = %+v", serr)
			}
			if !strings.Contains(err.Error(), "/dev/x") {
				t.Errorf("error %q does not name the path", err)
			}
		})
	}
}

func TestManagerOpenRejectsInvalidConfigBeforeBackend(t *testing.T) {
	b := newFakeBackend()
	m := newManagerWithBackend(b, time.Second, "linux")
	cfg := DefaultConfig()
	cfg.BaudRate = 0
	if _, err := m.Open(context.Background(), "/dev/x", cfg); KindOf(err) != KindInvalidConfig {
		t.Fatalf("Open invalid config = %v, want invalid-config", err)
	}
	if len(b.openCalls()) != 0 {
		t.Fatal("backend called for invalid config")
	}
	// A failed backend open must release the in-process reservation.
	b.setOpen(func(path string, cfg Config) (rawPort, error) { return nil, syscall.EACCES })
	if _, err := m.Open(context.Background(), "/dev/x", DefaultConfig()); KindOf(err) != KindPermission {
		t.Fatalf("Open permission = %v, want permission", err)
	}
	b.setOpen(func(path string, cfg Config) (rawPort, error) { return newFakeRaw(), nil })
	if p, err := m.Open(context.Background(), "/dev/x", DefaultConfig()); err != nil {
		t.Fatalf("Open after failed attempt: %v", err)
	} else {
		_ = p.Close()
	}
}

func TestManagerOpenHonorsCanceledContext(t *testing.T) {
	b := newFakeBackend()
	m := newManagerWithBackend(b, time.Second, "linux")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Open(ctx, "/dev/x", DefaultConfig()); KindOf(err) != KindCanceled {
		t.Fatalf("Open canceled = %v, want canceled", err)
	}
	if len(b.openCalls()) != 0 {
		t.Fatal("backend called with canceled context")
	}
}

func TestManagerOpenEmptyPathRejected(t *testing.T) {
	b := newFakeBackend()
	m := newManagerWithBackend(b, time.Second, "linux")
	if _, err := m.Open(context.Background(), "", DefaultConfig()); KindOf(err) != KindInvalidConfig {
		t.Fatalf("Open empty path = %v, want invalid-config", err)
	}
}

func TestEnumerateProbeTimeoutIsNotBusyAndClosesLatePort(t *testing.T) {
	b := newFakeBackend()
	b.closes = make(chan string, 4)
	b.setList(func() ([]rawPortInfo, error) {
		return []rawPortInfo{portInfo("/dev/slow"), portInfo("/dev/fast")}, nil
	})
	release := make(chan struct{})
	slowRaw := newFakeRaw()
	slowRaw.closeHook = func() {
		select {
		case b.closes <- "/dev/slow":
		default:
		}
	}
	fastRaw := newFakeRaw()
	b.setOpen(func(path string, cfg Config) (rawPort, error) {
		if path == "/dev/slow" {
			<-release
			return slowRaw, nil
		}
		return fastRaw, nil
	})
	m := newManagerWithBackend(b, 30*time.Millisecond, "linux")
	start := time.Now()
	ports, err := m.Enumerate(context.Background())
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Enumerate blocked for %v on a hung probe", elapsed)
	}
	if len(ports) != 2 {
		t.Fatalf("ports = %+v", ports)
	}
	if ports[0].Path != "/dev/slow" || ports[0].Status != PortStatusUnknown || ports[0].Busy {
		t.Fatalf("slow port = %+v, want unknown/not busy", ports[0])
	}
	if ports[1].Path != "/dev/fast" || ports[1].Status != PortStatusAvailable {
		t.Fatalf("fast port = %+v, want available", ports[1])
	}
	// Release the hung probe; its late port must be closed, not leaked.
	close(release)
	select {
	case path := <-b.closes:
		if path != "/dev/slow" {
			t.Fatalf("closed late probe path = %q, want /dev/slow", path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("late probe port was not closed")
	}
}

func TestEnumerateListErrorIsReported(t *testing.T) {
	b := newFakeBackend()
	b.setList(func() ([]rawPortInfo, error) { return nil, syscall.EACCES })
	m := newManagerWithBackend(b, time.Second, "linux")
	if _, err := m.Enumerate(context.Background()); err == nil || KindOf(err) != KindPermission {
		t.Fatalf("Enumerate error = %v (kind %q), want permission", err, KindOf(err))
	}
}

func TestManagerSatisfiesConnector(t *testing.T) {
	var _ Connector = (*Manager)(nil)
}
