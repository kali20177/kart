package serial

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ReconnectInterval is the fixed delay between automatic reconnect attempts.
const ReconnectInterval = 2 * time.Second

// Timer is the cancelable timer handle used by Clock.
type Timer interface {
	Stop() bool
}

// Clock is the injectable time source for the reconnect state machine.
// Tests use a fake clock and never sleep.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) Timer
}

type realTimer struct{ timer *time.Timer }

func (t realTimer) Stop() bool { return t.timer.Stop() }

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }
func (realClock) AfterFunc(d time.Duration, f func()) Timer {
	return realTimer{timer: time.AfterFunc(d, f)}
}

// State is the reconnect state machine state.
type State string

const (
	StateDisconnected State = "disconnected"
	StateConnected    State = "connected"
	StateReconnecting State = "reconnecting"
)

// EventType identifies Session events.
type EventType string

const (
	EventStateChanged       EventType = "state-changed"
	EventReconnectScheduled EventType = "reconnect-scheduled"
	EventReconnectAttempt   EventType = "reconnect-attempt"
	EventSignalsReplayed    EventType = "signals-replayed"
	EventSignalReplayFailed EventType = "signal-replay-failed"
)

// Event is a read-only notification from the state machine. Events are
// dropped if the subscriber does not keep up; state is always available from
// Status().
type Event struct {
	Type        EventType
	Time        time.Time
	State       State
	Attempt     int
	PortCount   int
	NextRetryAt time.Time
	Err         error
	Signals     Signals
}

// Status is an immutable snapshot of the session state.
type Status struct {
	State             State
	AutoReconnect     bool
	ReconnectAttempts int
	NextRetryAt       time.Time
	DesiredSignals    Signals
	SignalsConfigured bool
	LastError         error
	LastErrorKind     ErrorKind
}

// SessionOptions configures a Session.
type SessionOptions struct {
	Path          string
	Config        Config
	AutoReconnect bool
	Clock         Clock
	Connector     Connector
}

const eventBuffer = 64

var errStaleAttempt = errors.New("serial: stale reconnect attempt")

// Session owns one configured serial port and the automatic reconnect state
// machine:
//
//	Disconnected -> Connected: Connect succeeds
//	Disconnected -> Disconnected: initial connect fails/cancels (no retry)
//	Connected -> Disconnected: active Disconnect (no reconnect)
//	Connected -> Reconnecting: unexpected read/write failure with auto on
//	Reconnecting -> Reconnecting: refresh ports, retry every 2s
//	Reconnecting -> Connected: success, replay desired DTR/RTS (never Break)
//	Reconnecting -> Disconnected: switch off, or active Disconnect, immediately
//
// AutoReconnect defaults to false. The clock and connector are injected.
type Session struct {
	path      string
	cfg       Config
	clock     Clock
	connector Connector
	events    chan Event

	mu                sync.Mutex
	state             State
	port              Port
	autoReconnect     bool
	epoch             uint64
	timer             Timer
	attemptCancel     context.CancelFunc
	attempts          int
	nextRetryAt       time.Time
	lastErr           error
	desired           Signals
	signalsConfigured bool
}

// NewSession validates options and returns a disconnected Session. The
// default AutoReconnect value is false.
func NewSession(opts SessionOptions) (*Session, error) {
	if strings.TrimSpace(opts.Path) == "" {
		return nil, &Error{Kind: KindInvalidConfig, Op: "session", Path: opts.Path, Err: errors.New("empty port path")}
	}
	if err := opts.Config.Validate(); err != nil {
		return nil, err
	}
	if opts.Connector == nil {
		return nil, &Error{Kind: KindInvalidConfig, Op: "session", Path: opts.Path, Err: errors.New("nil connector")}
	}
	clk := opts.Clock
	if clk == nil {
		clk = realClock{}
	}
	return &Session{
		path:          opts.Path,
		cfg:           opts.Config.normalized(),
		clock:         clk,
		connector:     opts.Connector,
		events:        make(chan Event, eventBuffer),
		state:         StateDisconnected,
		autoReconnect: opts.AutoReconnect,
	}, nil
}

// Path is the configured port path.
func (s *Session) Path() string { return s.path }

// Events returns the event stream. The channel is buffered and best-effort.
func (s *Session) Events() <-chan Event { return s.events }

func (s *Session) emit(ev Event) {
	if ev.Time.IsZero() {
		ev.Time = s.clock.Now()
	}
	select {
	case s.events <- ev:
	default:
	}
}

// State returns the current state.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// AutoReconnect reports whether automatic reconnect is enabled.
func (s *Session) AutoReconnect() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoReconnect
}

// DesiredSignals returns the last accepted DTR/RTS intent. It survives
// disconnect/reconnect and is replayed after a successful reconnect.
func (s *Session) DesiredSignals() Signals {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.desired
}

// Status returns a snapshot of the state machine.
func (s *Session) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{
		State:             s.state,
		AutoReconnect:     s.autoReconnect,
		ReconnectAttempts: s.attempts,
		NextRetryAt:       s.nextRetryAt,
		DesiredSignals:    s.desired,
		SignalsConfigured: s.signalsConfigured,
		LastError:         s.lastErr,
		LastErrorKind:     KindOf(s.lastErr),
	}
}

func (s *Session) stopTimerLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

func (s *Session) cancelAttemptLocked() {
	if s.attemptCancel != nil {
		s.attemptCancel()
		s.attemptCancel = nil
	}
}

func (s *Session) scheduleLocked(epoch uint64) time.Time {
	next := s.clock.Now().Add(ReconnectInterval)
	s.nextRetryAt = next
	s.timer = s.clock.AfterFunc(ReconnectInterval, func() { s.reconnectDue(epoch) })
	return next
}

func (s *Session) notConnected(op string) error {
	return &Error{Kind: KindNotConnected, Op: op, Path: s.path, Err: ErrNotConnected}
}

func (s *Session) connectedPort(op string) (Port, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateConnected || s.port == nil {
		return nil, s.notConnected(op)
	}
	return s.port, nil
}

func canceledConnectError(path string, cause error) error {
	if cause == nil {
		cause = context.Canceled
	}
	kind := ClassifyError(cause)
	if kind != KindCanceled && kind != KindTimeout {
		kind = KindCanceled
		cause = context.Canceled
	}
	return &Error{Kind: kind, Op: "connect", Path: path, Err: cause}
}

// Connect performs an explicit connection attempt. Failures leave the
// session Disconnected and never schedule an automatic retry. If the session
// is already connected Connect is a no-op.
func (s *Session) Connect(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.state == StateConnected {
		s.mu.Unlock()
		return nil
	}
	prev := s.state
	s.epoch++
	epoch := s.epoch
	s.stopTimerLocked()
	s.cancelAttemptLocked()
	s.state = StateDisconnected
	s.attempts = 0
	s.nextRetryAt = time.Time{}
	s.lastErr = nil
	s.port = nil
	s.mu.Unlock()
	if prev != StateDisconnected {
		s.emit(Event{Type: EventStateChanged, State: StateDisconnected})
	}

	port, err := s.connector.Open(ctx, s.path, s.cfg)
	if err != nil {
		s.mu.Lock()
		stale := s.epoch != epoch
		if !stale {
			s.lastErr = err
		}
		s.mu.Unlock()
		if !stale {
			s.emit(Event{Type: EventStateChanged, State: StateDisconnected, Err: err})
		}
		return err
	}
	if s.connectStale(epoch) || ctx.Err() != nil {
		_ = port.Close()
		return canceledConnectError(s.path, ctx.Err())
	}
	applied, didApply, sigErr := s.applyDesiredBeforePublish(ctx, port, epoch)
	if errors.Is(sigErr, errStaleAttempt) {
		_ = port.Close()
		return canceledConnectError(s.path, context.Canceled)
	}
	if sigErr != nil && ctx.Err() != nil {
		_ = port.Close()
		return canceledConnectError(s.path, ctx.Err())
	}
	s.mu.Lock()
	if s.epoch != epoch || s.state != StateDisconnected {
		s.mu.Unlock()
		_ = port.Close()
		return canceledConnectError(s.path, context.Canceled)
	}
	s.port = port
	s.state = StateConnected
	s.attempts = 0
	s.nextRetryAt = time.Time{}
	s.lastErr = nil
	s.mu.Unlock()

	s.emit(Event{Type: EventStateChanged, State: StateConnected})
	if didApply {
		if sigErr != nil {
			s.emit(Event{Type: EventSignalReplayFailed, State: StateConnected, Err: sigErr, Signals: applied})
		} else {
			s.emit(Event{Type: EventSignalsReplayed, State: StateConnected, Signals: applied})
		}
	}
	return nil
}

func (s *Session) connectStale(epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch != epoch || s.state != StateDisconnected
}

// applyDesiredBeforePublish applies the desired DTR/RTS to port before the
// session becomes Connected. It re-applies if the desired values changed
// while the first apply was in flight. The returned error is the last
// hardware error; errStaleAttempt means the attempt was superseded.
func (s *Session) applyDesiredBeforePublish(ctx context.Context, port Port, epoch uint64) (Signals, bool, error) {
	for {
		s.mu.Lock()
		if s.epoch != epoch {
			s.mu.Unlock()
			return Signals{}, false, errStaleAttempt
		}
		desired := s.desired
		configured := s.signalsConfigured
		s.mu.Unlock()
		if !configured {
			return desired, false, nil
		}
		err := port.SetSignals(ctx, desired)
		if err != nil {
			return desired, true, err
		}
		s.mu.Lock()
		same := s.desired == desired
		stale := s.epoch != epoch
		s.mu.Unlock()
		if stale {
			return desired, true, errStaleAttempt
		}
		if same {
			return desired, true, nil
		}
	}
}

// Disconnect actively closes the port and immediately cancels any pending
// reconnect attempt or timer. Active disconnect never schedules a reconnect.
func (s *Session) Disconnect(ctx context.Context) error {
	s.mu.Lock()
	prev := s.state
	port := s.port
	s.port = nil
	s.epoch++
	s.stopTimerLocked()
	s.cancelAttemptLocked()
	s.state = StateDisconnected
	s.attempts = 0
	s.nextRetryAt = time.Time{}
	s.lastErr = nil
	s.mu.Unlock()
	var err error
	if port != nil {
		err = port.Close()
	}
	if prev != StateDisconnected {
		s.emit(Event{Type: EventStateChanged, State: StateDisconnected})
	}
	return err
}

// SetAutoReconnect enables or disables automatic reconnect. Disabling while
// Reconnecting immediately cancels the pending timer and any in-flight
// attempt and moves to Disconnected. Disabling while Connected does not
// disconnect the port.
func (s *Session) SetAutoReconnect(enabled bool) {
	s.mu.Lock()
	s.autoReconnect = enabled
	changed := false
	if !enabled && s.state == StateReconnecting {
		s.epoch++
		s.stopTimerLocked()
		s.cancelAttemptLocked()
		s.state = StateDisconnected
		s.attempts = 0
		s.nextRetryAt = time.Time{}
		changed = true
	}
	s.mu.Unlock()
	if changed {
		s.emit(Event{Type: EventStateChanged, State: StateDisconnected})
	}
}

// Read reads from the connected port. Context cancellation/deadline returns
// the context error without changing state. Any other read error is treated
// as an unexpected disconnect and enters Disconnected or Reconnecting.
func (s *Session) Read(ctx context.Context, p []byte) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, err := s.connectedPort("read")
	if err != nil {
		return 0, err
	}
	n, err := port.Read(ctx, p)
	if err != nil {
		if isContextError(err) || ctx.Err() != nil {
			return n, err
		}
		s.handleTransportFailure(port, err)
	}
	return n, err
}

// Write writes to the connected port. A non-context write error triggers the
// disconnect/reconnect transition immediately instead of waiting for a poll.
func (s *Session) Write(ctx context.Context, p []byte) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, err := s.connectedPort("write")
	if err != nil {
		return 0, err
	}
	n, err := port.Write(ctx, p)
	if err != nil {
		if isContextError(err) || ctx.Err() != nil {
			return n, err
		}
		s.handleTransportFailure(port, err)
	}
	return n, err
}

func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (s *Session) handleTransportFailure(port Port, err error) bool {
	s.mu.Lock()
	if s.state != StateConnected || s.port != port {
		s.mu.Unlock()
		return false
	}
	s.epoch++
	epoch := s.epoch
	s.port = nil
	s.lastErr = err
	s.cancelAttemptLocked()
	s.attempts = 0
	auto := s.autoReconnect
	var next time.Time
	if auto {
		s.state = StateReconnecting
		next = s.scheduleLocked(epoch)
	} else {
		s.state = StateDisconnected
		s.nextRetryAt = time.Time{}
		s.stopTimerLocked()
	}
	state := s.state
	s.mu.Unlock()
	_ = port.Close()
	s.emit(Event{Type: EventStateChanged, State: state, Err: err})
	if auto {
		s.emit(Event{Type: EventReconnectScheduled, State: state, Err: err, NextRetryAt: next})
	}
	return true
}

func (s *Session) attemptStale(epoch uint64, ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch != epoch || s.state != StateReconnecting || !s.autoReconnect
}

func (s *Session) reconnectDue(epoch uint64) {
	s.mu.Lock()
	if s.epoch != epoch || s.state != StateReconnecting || !s.autoReconnect {
		s.mu.Unlock()
		return
	}
	s.timer = nil
	s.nextRetryAt = time.Time{}
	s.attempts++
	attempt := s.attempts
	ctx, cancel := context.WithCancel(context.Background())
	s.attemptCancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		if s.epoch == epoch {
			s.attemptCancel = nil
		}
		s.mu.Unlock()
	}()

	// Refresh the port list before every attempt.
	ports, refreshErr := s.connector.Enumerate(ctx)
	portCount := len(ports)
	if s.attemptStale(epoch, ctx) {
		return
	}
	if refreshErr == nil && !containsPort(ports, s.path) {
		err := &Error{Kind: KindNotFound, Op: "reconnect", Path: s.path, Err: ErrPortMissing}
		s.failAttempt(epoch, attempt, err, portCount)
		return
	}
	// A refresh error is not fatal: still try to open the port (legacy gold).
	port, openErr := s.connector.Open(ctx, s.path, s.cfg)
	if openErr != nil {
		if s.attemptStale(epoch, ctx) {
			return
		}
		s.failAttempt(epoch, attempt, openErr, portCount)
		return
	}
	if s.attemptStale(epoch, ctx) {
		_ = port.Close()
		return
	}
	applied, didApply, sigErr := s.applyDesiredBeforePublish(ctx, port, epoch)
	if errors.Is(sigErr, errStaleAttempt) {
		_ = port.Close()
		return
	}
	if ctx.Err() != nil {
		_ = port.Close()
		return
	}
	s.mu.Lock()
	if s.epoch != epoch || s.state != StateReconnecting || !s.autoReconnect {
		s.mu.Unlock()
		_ = port.Close()
		return
	}
	s.port = port
	s.state = StateConnected
	s.attempts = 0
	s.nextRetryAt = time.Time{}
	s.lastErr = nil
	s.attemptCancel = nil
	s.mu.Unlock()

	s.emit(Event{Type: EventStateChanged, State: StateConnected})
	s.emit(Event{Type: EventReconnectAttempt, State: StateConnected, Attempt: attempt, PortCount: portCount})
	if didApply {
		if sigErr != nil {
			s.emit(Event{Type: EventSignalReplayFailed, State: StateConnected, Err: sigErr, Signals: applied, Attempt: attempt})
		} else {
			s.emit(Event{Type: EventSignalsReplayed, State: StateConnected, Signals: applied, Attempt: attempt})
		}
	}
}

func (s *Session) failAttempt(epoch uint64, attempt int, err error, portCount int) {
	s.mu.Lock()
	if s.epoch != epoch || s.state != StateReconnecting || !s.autoReconnect {
		s.mu.Unlock()
		return
	}
	s.lastErr = err
	next := s.scheduleLocked(epoch)
	state := s.state
	s.mu.Unlock()
	s.emit(Event{Type: EventReconnectAttempt, State: state, Attempt: attempt, PortCount: portCount, Err: err})
	s.emit(Event{Type: EventReconnectScheduled, State: state, Err: err, NextRetryAt: next})
}

func containsPort(ports []PortInfo, path string) bool {
	want := canonicalCalloutPath(path, runtime.GOOS)
	for _, p := range ports {
		if p.Path == path || canonicalCalloutPath(p.Path, runtime.GOOS) == want {
			return true
		}
	}
	return false
}

// SetSignals records the desired DTR/RTS intent and, when connected, applies
// it to the port. While disconnected/reconnecting it only records the intent;
// it is applied on the next successful connect/reconnect. A hardware failure
// while connected is returned and the previous intent is kept.
func (s *Session) SetSignals(ctx context.Context, signals Signals) error {
	if ctx == nil {
		ctx = context.Background()
	}
	port, err := s.connectedPort("set-signals")
	if err != nil {
		if KindOf(err) != KindNotConnected {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		s.mu.Lock()
		s.desired = signals
		s.signalsConfigured = true
		s.mu.Unlock()
		return nil
	}
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	if err := port.SetSignals(ctx, signals); err != nil {
		return err
	}
	s.mu.Lock()
	s.desired = signals
	s.signalsConfigured = true
	s.mu.Unlock()
	return nil
}

// SetDTR sets the DTR intent, preserving RTS.
func (s *Session) SetDTR(ctx context.Context, on bool) error {
	s.mu.Lock()
	next := s.desired
	next.DTR = on
	s.mu.Unlock()
	return s.SetSignals(ctx, next)
}

// SetRTS sets the RTS intent, preserving DTR.
func (s *Session) SetRTS(ctx context.Context, on bool) error {
	s.mu.Lock()
	next := s.desired
	next.RTS = on
	s.mu.Unlock()
	return s.SetSignals(ctx, next)
}

// BreakPulse sends one 250 ms break pulse on the connected port. Break is
// never recorded as desired state and therefore never replayed.
func (s *Session) BreakPulse(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	port, err := s.connectedPort("break")
	if err != nil {
		return err
	}
	return port.BreakPulse(ctx)
}

// ModemStatus reads the input modem status lines from the connected port.
func (s *Session) ModemStatus(ctx context.Context) (ModemStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, err := s.connectedPort("modem-status")
	if err != nil {
		return ModemStatus{}, err
	}
	return port.ModemStatus(ctx)
}
