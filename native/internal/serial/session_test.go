package serial

import (
	"context"
	"errors"
	"sync"
	"syscall"
	"testing"
	"time"
)

func newTestSession(t *testing.T, auto bool, conn Connector, clk Clock) *Session {
	t.Helper()
	if conn == nil {
		conn = &fakeConnector{}
	}
	if clk == nil {
		clk = newFakeClock()
	}
	s, err := NewSession(SessionOptions{
		Path:          "/dev/testport",
		Config:        DefaultConfig(),
		AutoReconnect: auto,
		Clock:         clk,
		Connector:     conn,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	return s
}

func mustConnect(t *testing.T, s *Session) {
	t.Helper()
	if err := s.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if s.State() != StateConnected {
		t.Fatalf("state after Connect = %q, want connected", s.State())
	}
}

func TestReconnectIntervalIsFixedTwoSeconds(t *testing.T) {
	if ReconnectInterval != 2*time.Second {
		t.Fatalf("ReconnectInterval = %v, want 2s", ReconnectInterval)
	}
}

func TestSessionDefaultAutoReconnectOff(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s, err := NewSession(SessionOptions{Path: "/dev/testport", Config: DefaultConfig(), Clock: clk, Connector: conn})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	st := s.Status()
	if st.State != StateDisconnected || st.AutoReconnect {
		t.Fatalf("initial status = %+v, want disconnected and auto-reconnect off", st)
	}
	if s.AutoReconnect() {
		t.Fatal("AutoReconnect() = true by default")
	}
	mustConnect(t, s)
	port := conn.port(0)
	port.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	if _, err := s.Read(context.Background(), make([]byte, 8)); err == nil {
		t.Fatal("Read returned nil error")
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state after unexpected disconnect with auto off = %q, want disconnected", s.State())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0 with auto-reconnect off", clk.Pending())
	}
	clk.Advance(10 * time.Second)
	if conn.opens() != 1 {
		t.Fatalf("opens = %d after advancing clock, want 1", conn.opens())
	}
}

func TestSessionConnectFailureDoesNotRetry(t *testing.T) {
	conn := &fakeConnector{}
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		return nil, &Error{Kind: KindBusy, Op: "open", Path: path, Err: ErrAlreadyOpen}
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	err := s.Connect(context.Background())
	if err == nil || KindOf(err) != KindBusy {
		t.Fatalf("Connect error = %v (kind %q), want busy", err, KindOf(err))
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state = %q, want disconnected", s.State())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0 (initial connect failure must not schedule retry)", clk.Pending())
	}
	clk.Advance(10 * time.Second)
	if conn.opens() != 1 {
		t.Fatalf("opens = %d after advancing, want 1", conn.opens())
	}
	if len(conn.log()) != 1 {
		t.Fatalf("connector ops = %v, want only the initial open", conn.log())
	}
}

func TestSessionActiveDisconnectDoesNotReconnect(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	port := conn.port(0)
	if err := s.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state = %q, want disconnected", s.State())
	}
	if port.closeCount() != 1 {
		t.Fatalf("port close calls = %d, want 1", port.closeCount())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0", clk.Pending())
	}
	opensAfter := conn.opens()
	clk.Advance(10 * time.Second)
	if conn.opens() != opensAfter {
		t.Fatalf("opens after advancing = %d, want %d (active disconnect must not reconnect)", conn.opens(), opensAfter)
	}
	// Disconnect is idempotent and stays disconnected.
	if err := s.Disconnect(context.Background()); err != nil {
		t.Fatalf("second Disconnect: %v", err)
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state after second Disconnect = %q", s.State())
	}
}

func TestSessionUnexpectedReadErrorSchedulesFixedTwoSecondRetries(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	var opened *fakePort
	openAttempts := 0
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		openAttempts++
		if openAttempts == 2 {
			return nil, &Error{Kind: KindBusy, Op: "open", Path: path, Err: ErrAlreadyOpen}
		}
		opened = newFakePort(path)
		return opened, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	first := opened
	first.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })

	start := clk.Now()
	if _, err := s.Read(context.Background(), make([]byte, 4)); err == nil {
		t.Fatal("Read returned nil error")
	}
	if s.State() != StateReconnecting {
		t.Fatalf("state after unexpected read error = %q, want reconnecting", s.State())
	}
	st := s.Status()
	if st.NextRetryAt != start.Add(2*time.Second) {
		t.Fatalf("NextRetryAt = %v, want %v", st.NextRetryAt, start.Add(2*time.Second))
	}
	if clk.Pending() != 1 {
		t.Fatalf("pending timers = %d, want 1", clk.Pending())
	}
	if first.closeCount() != 1 {
		t.Fatalf("old port close calls = %d, want 1", first.closeCount())
	}
	if len(conn.log()) != 1 { // only the original explicit open
		t.Fatalf("connector ops before timer = %v, want [open]", conn.log())
	}

	// 1.999s: still waiting; nothing happens early.
	clk.Advance(1999 * time.Millisecond)
	if s.State() != StateReconnecting || len(conn.log()) != 1 {
		t.Fatalf("after 1.999s state=%q ops=%v, want still waiting", s.State(), conn.log())
	}
	// 1ms later: attempt 1 runs, refreshes first, then fails to open.
	clk.Advance(time.Millisecond)
	if s.State() != StateReconnecting {
		t.Fatalf("state after failed attempt 1 = %q, want reconnecting", s.State())
	}
	st = s.Status()
	if st.ReconnectAttempts != 1 {
		t.Fatalf("ReconnectAttempts = %d, want 1", st.ReconnectAttempts)
	}
	if !errors.Is(st.LastError, ErrAlreadyOpen) && KindOf(st.LastError) != KindBusy {
		t.Fatalf("LastError = %v, want busy open failure", st.LastError)
	}
	if st.NextRetryAt != clk.Now().Add(2*time.Second) {
		t.Fatalf("NextRetryAt after failed attempt = %v, want %v", st.NextRetryAt, clk.Now().Add(2*time.Second))
	}
	if got := conn.log(); len(got) != 3 || got[1] != "enumerate" || got[2] != "open" {
		t.Fatalf("ops after attempt 1 = %v, want [open enumerate open]", got)
	}
	// Another 2s: attempt 2 succeeds.
	clk.Advance(2 * time.Second)
	if s.State() != StateConnected {
		t.Fatalf("state after successful attempt 2 = %q, want connected", s.State())
	}
	if st := s.Status(); st.ReconnectAttempts != 0 || !st.NextRetryAt.IsZero() || st.LastError != nil {
		t.Fatalf("status after reconnect success = %+v", st)
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers after reconnect = %d, want 0", clk.Pending())
	}
	if opened == nil || opened.signals() == nil || len(opened.signals()) != 0 {
		// nil is fine here; just touch the reference for clarity
	}
	// The new port is active: reads/writes go to it.
	if _, err := s.Write(context.Background(), []byte("ok")); err != nil {
		t.Fatalf("Write after reconnect: %v", err)
	}
}

func TestSessionReconnectRefreshesBeforeEachAttempt(t *testing.T) {
	conn := &fakeConnector{}
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		return newFakePort(path), nil
	})
	portPresent := false
	enumCalls := 0
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		enumCalls++
		if !portPresent {
			return []PortInfo{{Path: "/dev/other", Status: PortStatusAvailable}}, nil
		}
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	first := conn.port(0)
	first.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	if s.State() != StateReconnecting {
		t.Fatalf("state = %q, want reconnecting", s.State())
	}

	// Attempt 1: refresh says port absent -> no open, retry scheduled.
	clk.Advance(2 * time.Second)
	if enumCalls != 1 || conn.opens() != 1 {
		t.Fatalf("after attempt 1: enumCalls=%d opens=%d, want 1 and 1 (no open when absent)", enumCalls, conn.opens())
	}
	if s.State() != StateReconnecting {
		t.Fatalf("state after absent-port attempt = %q", s.State())
	}
	if st := s.Status(); !errors.Is(st.LastError, ErrPortMissing) && KindOf(st.LastError) != KindNotFound {
		t.Fatalf("LastError after absent port = %v, want ErrPortMissing/not-found", st.LastError)
	}
	// Attempt 2: port present -> refresh then open succeeds.
	portPresent = true
	clk.Advance(2 * time.Second)
	if enumCalls != 2 || conn.opens() != 2 {
		t.Fatalf("after attempt 2: enumCalls=%d opens=%d, want 2 and 2", enumCalls, conn.opens())
	}
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want connected", s.State())
	}
	got := conn.log()
	want := []string{"open", "enumerate", "enumerate", "open"}
	if len(got) != len(want) {
		t.Fatalf("ops = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ops = %v, want %v", got, want)
		}
	}
}

func TestSessionRefreshErrorStillAttemptsOpen(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return nil, syscall.EACCES
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	first := conn.port(0)
	first.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	clk.Advance(2 * time.Second)
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want connected (refresh failure is not fatal)", s.State())
	}
	got := conn.log()
	if len(got) != 3 || got[1] != "enumerate" || got[2] != "open" {
		t.Fatalf("ops = %v, want [open enumerate open]", got)
	}
}

func TestSessionWriteFailureImmediatelyReconnects(t *testing.T) {
	for _, auto := range []bool{true, false} {
		name := "auto on"
		if !auto {
			name = "auto off"
		}
		t.Run(name, func(t *testing.T) {
			conn := &fakeConnector{}
			clk := newFakeClock()
			s := newTestSession(t, auto, conn, clk)
			mustConnect(t, s)
			port := conn.port(0)
			port.setWriteErr(syscall.EIO)
			if _, err := s.Write(context.Background(), []byte("data")); err == nil {
				t.Fatal("Write returned nil error")
			}
			// State transition is immediate; no polling interval is needed.
			if auto {
				if s.State() != StateReconnecting {
					t.Fatalf("state after write failure = %q, want reconnecting", s.State())
				}
				if clk.Pending() != 1 {
					t.Fatalf("pending timers = %d, want 1 (2s retry scheduled immediately)", clk.Pending())
				}
				st := s.Status()
				if st.NextRetryAt != clk.Now().Add(2*time.Second) {
					t.Fatalf("NextRetryAt = %v, want %v", st.NextRetryAt, clk.Now().Add(2*time.Second))
				}
			} else {
				if s.State() != StateDisconnected {
					t.Fatalf("state after write failure = %q, want disconnected", s.State())
				}
				if clk.Pending() != 0 {
					t.Fatalf("pending timers = %d, want 0", clk.Pending())
				}
			}
			if port.closeCount() != 1 {
				t.Fatalf("old port close calls = %d, want 1", port.closeCount())
			}
			if KindOf(s.Status().LastError) != KindDisconnected && s.Status().LastError == nil {
				t.Fatalf("LastError = %v, want write failure recorded", s.Status().LastError)
			}
		})
	}
}

func TestSessionCanceledWriteDoesNotDisconnect(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	port := conn.port(0)
	ctx, cancel := context.WithCancel(context.Background())
	port.mu.Lock()
	port.writeFn = func(ctx context.Context, p []byte) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	port.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := s.Write(ctx, []byte("x"))
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Write = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Write did not return after context cancel")
	}
	if s.State() != StateConnected {
		t.Fatalf("state after canceled write = %q, want connected", s.State())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0", clk.Pending())
	}
}

func TestSessionReconnectReplaysDTRRTSButNotBreak(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	first := conn.port(0)
	if err := s.SetSignals(context.Background(), Signals{DTR: true, RTS: true}); err != nil {
		t.Fatalf("SetSignals: %v", err)
	}
	if err := s.BreakPulse(context.Background()); err != nil {
		t.Fatalf("BreakPulse: %v", err)
	}
	if first.breakCount() != 1 {
		t.Fatalf("first port break calls = %d, want 1", first.breakCount())
	}
	first.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	// Desired signals survive the outage.
	if s.State() != StateReconnecting {
		t.Fatalf("state = %q, want reconnecting", s.State())
	}
	if got := s.DesiredSignals(); got != (Signals{DTR: true, RTS: true}) {
		t.Fatalf("DesiredSignals = %+v, want true/true", got)
	}
	clk.Advance(2 * time.Second)
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want connected", s.State())
	}
	second := conn.port(1)
	if second == nil {
		t.Fatal("no second port created")
	}
	wantSignals := []Signals{{DTR: true, RTS: true}}
	if got := second.signals(); len(got) != 1 || got[0] != wantSignals[0] {
		t.Fatalf("replayed signals on new port = %+v, want %+v", got, wantSignals)
	}
	if second.breakCount() != 0 {
		t.Fatalf("replayed break pulses = %d, want 0 (Break must never be replayed)", second.breakCount())
	}
	// The old port received the original signals and break only.
	if got := first.signals(); len(got) != 1 || got[0] != wantSignals[0] {
		t.Fatalf("first port signals = %+v", got)
	}
	if first.breakCount() != 1 {
		t.Fatalf("first port break calls = %d, want 1", first.breakCount())
	}
}

func TestSessionSignalsSetWhileDisconnectedAppliedOnConnect(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, false, conn, clk)
	if err := s.SetSignals(context.Background(), Signals{DTR: true, RTS: false}); err != nil {
		t.Fatalf("SetSignals while disconnected: %v", err)
	}
	if got := s.DesiredSignals(); got != (Signals{DTR: true, RTS: false}) {
		t.Fatalf("DesiredSignals = %+v", got)
	}
	if conn.opens() != 0 {
		t.Fatal("SetSignals while disconnected must not open a port")
	}
	mustConnect(t, s)
	port := conn.port(0)
	if got := port.signals(); len(got) != 1 || got[0] != (Signals{DTR: true, RTS: false}) {
		t.Fatalf("signals on initial connect = %+v, want [{true false}]", got)
	}
}

func TestSessionSignalsSetWhileReconnectingAppliedAfterReconnect(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	first := conn.port(0)
	first.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	if err := s.SetSignals(context.Background(), Signals{DTR: false, RTS: true}); err != nil {
		t.Fatalf("SetSignals while reconnecting: %v", err)
	}
	clk.Advance(2 * time.Second)
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want connected", s.State())
	}
	second := conn.port(1)
	if got := second.signals(); len(got) != 1 || got[0] != (Signals{DTR: false, RTS: true}) {
		t.Fatalf("signals after reconnect = %+v, want [{false true}]", got)
	}
}

func TestSessionSignalReplayFailureKeepsConnected(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	var p1, p2 *fakePort
	calls := 0
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		calls++
		if calls == 1 {
			p1 = newFakePort(path)
			return p1, nil
		}
		p2 = newFakePort(path)
		p2.setSignalErr(errors.New("Inappropriate ioctl for device"))
		return p2, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	if err := s.SetSignals(context.Background(), Signals{DTR: true}); err != nil {
		t.Fatalf("SetSignals: %v", err)
	}
	p1.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	clk.Advance(2 * time.Second)
	if s.State() != StateConnected {
		t.Fatalf("state after replay failure = %q, want connected", s.State())
	}
	if p2 == nil || len(p2.signals()) != 0 {
		t.Fatalf("replay should have been attempted and failed; signals=%v", p2.signals())
	}
}

func TestSessionSignalSetWhileConnectedFailureKeepsDesired(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, false, conn, clk)
	mustConnect(t, s)
	port := conn.port(0)
	if err := s.SetSignals(context.Background(), Signals{DTR: true, RTS: false}); err != nil {
		t.Fatalf("SetSignals: %v", err)
	}
	port.setSignalErr(errors.New("Resource busy"))
	if err := s.SetDTR(context.Background(), false); err == nil {
		t.Fatal("SetDTR = nil, want error")
	}
	if got := s.DesiredSignals(); got != (Signals{DTR: true, RTS: false}) {
		t.Fatalf("DesiredSignals after failed SetDTR = %+v, want unchanged true/false", got)
	}
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want connected", s.State())
	}
	port.setSignalErr(nil)
	if err := s.SetDTR(context.Background(), false); err != nil {
		t.Fatalf("SetDTR after clearing error: %v", err)
	}
	if got := s.DesiredSignals(); got != (Signals{DTR: false, RTS: false}) {
		t.Fatalf("DesiredSignals = %+v, want false/false", got)
	}
	if got := port.signals(); len(got) != 2 || got[1] != (Signals{DTR: false, RTS: false}) {
		t.Fatalf("port signal calls = %+v", got)
	}
}

func TestSessionDisableAutoReconnectCancelsPendingRetryImmediately(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	port := conn.port(0)
	port.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	if s.State() != StateReconnecting || clk.Pending() != 1 {
		t.Fatalf("state=%q pending=%d, want reconnecting with one timer", s.State(), clk.Pending())
	}
	s.SetAutoReconnect(false)
	if s.AutoReconnect() {
		t.Fatal("AutoReconnect() still true")
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state after disabling switch = %q, want disconnected", s.State())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers after disabling switch = %d, want 0", clk.Pending())
	}
	opsBefore := len(conn.log())
	clk.Advance(10 * time.Second)
	if len(conn.log()) != opsBefore {
		t.Fatalf("reconnect proceeded after switch off: ops=%v", conn.log())
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state after advancing = %q", s.State())
	}
	if !s.Status().NextRetryAt.IsZero() {
		t.Fatalf("NextRetryAt = %v, want zero after cancel", s.Status().NextRetryAt)
	}
}

func TestSessionDisableAutoReconnectWhileConnectedDoesNotDisconnect(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	s.SetAutoReconnect(false)
	if s.State() != StateConnected {
		t.Fatalf("state = %q, want still connected", s.State())
	}
	port := conn.port(0)
	port.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	if s.State() != StateDisconnected || clk.Pending() != 0 {
		t.Fatalf("state=%q pending=%d after later disconnect, want disconnected/0", s.State(), clk.Pending())
	}
	clk.Advance(5 * time.Second)
	if conn.opens() != 1 {
		t.Fatalf("opens = %d, want 1", conn.opens())
	}
}

func TestSessionDisableSwitchDuringInFlightAttemptClosesLatePort(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	openEntered := make(chan struct{})
	releaseOpen := make(chan struct{})
	var latePort *fakePort
	var latePortMu sync.Mutex
	first := true
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		if first {
			first = false
			return newFakePort(path), nil
		}
		latePortMu.Lock()
		latePort = newFakePort(path)
		p := latePort
		latePortMu.Unlock()
		close(openEntered)
		<-releaseOpen
		return p, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	firstPort := conn.port(0)
	firstPort.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))

	advanceDone := make(chan struct{})
	go func() {
		clk.Advance(2 * time.Second)
		close(advanceDone)
	}()
	<-openEntered
	if s.State() != StateReconnecting {
		t.Fatalf("state during attempt = %q, want reconnecting", s.State())
	}
	s.SetAutoReconnect(false)
	if s.State() != StateDisconnected {
		t.Fatalf("state after switch off mid-attempt = %q, want disconnected", s.State())
	}
	close(releaseOpen)
	select {
	case <-advanceDone:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight attempt did not finish")
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state after late open completed = %q, want disconnected", s.State())
	}
	latePortMu.Lock()
	p := latePort
	latePortMu.Unlock()
	if p == nil || p.closeCount() != 1 {
		t.Fatalf("late port close calls = %v, want 1 (must be closed, not attached)", p.closeCount())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers after late attempt = %d, want 0", clk.Pending())
	}
	clk.Advance(10 * time.Second)
	if s.State() != StateDisconnected {
		t.Fatalf("state after advancing = %q", s.State())
	}
}

func TestSessionDisconnectDuringInFlightAttemptCancelsIt(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	openEntered := make(chan struct{})
	releaseOpen := make(chan struct{})
	var latePort *fakePort
	var mu sync.Mutex
	first := true
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		if first {
			first = false
			return newFakePort(path), nil
		}
		p := newFakePort(path)
		mu.Lock()
		latePort = p
		mu.Unlock()
		close(openEntered)
		<-releaseOpen
		return p, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	firstPort := conn.port(0)
	firstPort.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	advanceDone := make(chan struct{})
	go func() {
		clk.Advance(2 * time.Second)
		close(advanceDone)
	}()
	<-openEntered
	if err := s.Disconnect(context.Background()); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state = %q, want disconnected", s.State())
	}
	close(releaseOpen)
	select {
	case <-advanceDone:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight attempt did not finish")
	}
	mu.Lock()
	p := latePort
	mu.Unlock()
	if p == nil || p.closeCount() != 1 {
		t.Fatalf("late port close calls = %v, want 1", p.closeCount())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0", clk.Pending())
	}
	clk.Advance(10 * time.Second)
	if s.State() != StateDisconnected {
		t.Fatalf("state after advancing = %q", s.State())
	}
}

func TestSessionNotConnectedOperations(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, false, conn, clk)
	if _, err := s.Read(context.Background(), make([]byte, 1)); !errors.Is(err, ErrNotConnected) || KindOf(err) != KindNotConnected {
		t.Fatalf("Read = %v, want ErrNotConnected", err)
	}
	if _, err := s.Write(context.Background(), []byte("x")); !errors.Is(err, ErrNotConnected) || KindOf(err) != KindNotConnected {
		t.Fatalf("Write = %v, want ErrNotConnected", err)
	}
	if err := s.BreakPulse(context.Background()); !errors.Is(err, ErrNotConnected) || KindOf(err) != KindNotConnected {
		t.Fatalf("BreakPulse = %v, want ErrNotConnected", err)
	}
	if _, err := s.ModemStatus(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("ModemStatus = %v, want ErrNotConnected", err)
	}
	if clk.Pending() != 0 {
		t.Fatal("unexpected timer scheduled")
	}
}

func TestSessionBreakPulseDelegatesAndDoesNotTouchState(t *testing.T) {
	conn := &fakeConnector{}
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	mustConnect(t, s)
	port := conn.port(0)
	if err := s.BreakPulse(context.Background()); err != nil {
		t.Fatalf("BreakPulse: %v", err)
	}
	if port.breakCount() != 1 {
		t.Fatalf("break calls = %d, want 1", port.breakCount())
	}
	if s.State() != StateConnected || clk.Pending() != 0 {
		t.Fatalf("state=%q pending=%d after BreakPulse", s.State(), clk.Pending())
	}
	if got := s.DesiredSignals(); got != (Signals{}) {
		t.Fatalf("BreakPulse changed desired signals: %+v", got)
	}
}

func TestSessionConnectCanceledWhileOpening(t *testing.T) {
	conn := &fakeConnector{}
	entered := make(chan struct{})
	conn.setOpen(func(ctx context.Context, path string, cfg Config) (Port, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Connect(ctx) }()
	<-entered
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Connect = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Connect did not return after cancel")
	}
	if s.State() != StateDisconnected {
		t.Fatalf("state = %q, want disconnected", s.State())
	}
	if clk.Pending() != 0 {
		t.Fatalf("pending timers = %d, want 0", clk.Pending())
	}
}

func TestSessionEventsReportTransitions(t *testing.T) {
	conn := &fakeConnector{}
	conn.setEnum(func(ctx context.Context) ([]PortInfo, error) {
		return []PortInfo{{Path: "/dev/testport", Status: PortStatusAvailable}}, nil
	})
	clk := newFakeClock()
	s := newTestSession(t, true, conn, clk)
	events := s.Events()
	drain := func() []Event {
		var out []Event
		for {
			select {
			case ev := <-events:
				out = append(out, ev)
			default:
				return out
			}
		}
	}
	mustConnect(t, s)
	evs := drain()
	foundConnected := false
	for _, ev := range evs {
		if ev.Type == EventStateChanged && ev.State == StateConnected {
			foundConnected = true
		}
	}
	if !foundConnected {
		t.Fatalf("events after connect = %+v, want state-changed connected", evs)
	}
	port := conn.port(0)
	if err := s.SetSignals(context.Background(), Signals{DTR: true}); err != nil {
		t.Fatalf("SetSignals: %v", err)
	}
	port.setReadFn(func(ctx context.Context, p []byte) (int, error) { return 0, syscall.EIO })
	_, _ = s.Read(context.Background(), make([]byte, 1))
	evs = drain()
	var sawReconnecting, sawScheduled bool
	for _, ev := range evs {
		if ev.Type == EventStateChanged && ev.State == StateReconnecting {
			sawReconnecting = true
		}
		if ev.Type == EventReconnectScheduled && ev.Attempt == 0 && !ev.NextRetryAt.IsZero() {
			sawScheduled = true
		}
	}
	if !sawReconnecting || !sawScheduled {
		t.Fatalf("events after disconnect = %+v, want reconnecting state + scheduled", evs)
	}
	clk.Advance(2 * time.Second)
	evs = drain()
	var sawAttempt, sawReplayed, sawConnected bool
	for _, ev := range evs {
		switch ev.Type {
		case EventReconnectAttempt:
			if ev.Attempt == 1 && ev.Err == nil {
				sawAttempt = true
			}
		case EventSignalsReplayed:
			sawReplayed = true
		case EventStateChanged:
			if ev.State == StateConnected {
				sawConnected = true
			}
		}
	}
	if !sawAttempt || !sawReplayed || !sawConnected {
		t.Fatalf("events after reconnect = %+v, want attempt + signals replayed + connected", evs)
	}
}
