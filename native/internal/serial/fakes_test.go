package serial

import (
	"context"
	"errors"
	"sync"
	"time"
)

var errFakeRawClosed = errors.New("fake raw port: closed")

// fakeRawPort is the platform seam used by transport tests. Blocking Read and
// Write can be parked and woken explicitly, or by Close, without real sleeps.
type fakeRawPort struct {
	mu sync.Mutex

	// read side
	dataCh    chan []byte
	peerErr   error
	peerGone  bool
	readGone  chan struct{} // closed on disconnect
	readStart chan struct{} // one token per blocking Read entry

	// write side
	writeGate     chan struct{}
	writeStart    chan struct{}
	writeCalls    []string
	writeAttempts int
	writeErr      error
	writeErrAfter int

	// signals / modem / break
	dtrCalls       []bool
	rtsCalls       []bool
	signalErr      error
	modem          rawModemStatus
	modemErr       error
	breakCalls     []time.Duration
	breakGate      chan struct{}
	breakStart     chan struct{}
	breakReleaseCh chan struct{}
	breakActive    int
	breakTotal     int
	breakRelease   int
	breakErr       error

	// close
	closed      bool
	closedCh    chan struct{}
	closeCalls  int
	closeErr    error
	closeHook   func()
	closedAtMu  sync.Mutex
	closedOrder int64
	order       *[]string
	orderMu     *sync.Mutex
}

func newFakeRaw() *fakeRawPort {
	return &fakeRawPort{
		dataCh:         make(chan []byte, 32),
		readGone:       make(chan struct{}),
		readStart:      make(chan struct{}, 64),
		writeStart:     make(chan struct{}, 64),
		breakStart:     make(chan struct{}, 8),
		breakReleaseCh: make(chan struct{}, 8),
		closedCh:       make(chan struct{}),
	}
}

func (f *fakeRawPort) send(data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.peerGone {
		panic("fakeRawPort.send after disconnect")
	}
	f.dataCh <- []byte(data)
}

// disconnect simulates the peer/device going away: already queued data is
// still delivered in order, after which err is returned.
func (f *fakeRawPort) disconnect(err error) {
	f.mu.Lock()
	if !f.peerGone {
		f.peerGone = true
		f.peerErr = err
		close(f.dataCh)
		close(f.readGone)
	}
	f.mu.Unlock()
}

func (f *fakeRawPort) recordOrder(what string) {
	if f.order != nil {
		f.orderMu.Lock()
		*f.order = append(*f.order, what)
		f.orderMu.Unlock()
	}
}

func (f *fakeRawPort) Read(p []byte) (int, error) {
	select {
	case f.readStart <- struct{}{}:
	default:
	}
	f.mu.Lock()
	dataCh, peerGone, peerErr := f.dataCh, f.peerGone, f.peerErr
	f.mu.Unlock()
	if peerGone {
		// drain buffered data first
		select {
		case data, ok := <-dataCh:
			if ok {
				return copy(p, data), nil
			}
			return 0, peerErr
		default:
			return 0, peerErr
		}
	}
	select {
	case data, ok := <-dataCh:
		if !ok {
			f.mu.Lock()
			err := f.peerErr
			f.mu.Unlock()
			return 0, err
		}
		return copy(p, data), nil
	case <-f.closedCh:
		return 0, errFakeRawClosed
	}
}

func (f *fakeRawPort) Write(p []byte) (int, error) {
	select {
	case f.writeStart <- struct{}{}:
	default:
	}
	f.mu.Lock()
	f.writeAttempts++
	gate := f.writeGate
	closed := f.closed
	f.mu.Unlock()
	if closed {
		return 0, errFakeRawClosed
	}
	if gate != nil {
		select {
		case <-gate:
		case <-f.closedCh:
			return 0, errFakeRawClosed
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, errFakeRawClosed
	}
	if f.writeErr != nil && (f.writeErrAfter == 0 || len(f.writeCalls) >= f.writeErrAfter) {
		return 0, f.writeErr
	}
	f.writeCalls = append(f.writeCalls, string(p))
	f.recordOrder("write:" + string(p))
	return len(p), nil
}

func (f *fakeRawPort) Close() error {
	f.mu.Lock()
	f.closeCalls++
	if !f.closed {
		f.closed = true
		f.recordOrder("raw-close")
		close(f.closedCh)
	}
	hook := f.closeHook
	err := f.closeErr
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}

func (f *fakeRawPort) SetDTR(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.signalErr != nil {
		return f.signalErr
	}
	if f.closed {
		return errFakeRawClosed
	}
	f.dtrCalls = append(f.dtrCalls, on)
	f.recordOrder("dtr")
	return nil
}

func (f *fakeRawPort) SetRTS(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.signalErr != nil {
		return f.signalErr
	}
	if f.closed {
		return errFakeRawClosed
	}
	f.rtsCalls = append(f.rtsCalls, on)
	f.recordOrder("rts")
	return nil
}

func (f *fakeRawPort) Break(d time.Duration) error {
	f.mu.Lock()
	f.breakActive++
	f.breakTotal++
	f.breakCalls = append(f.breakCalls, d)
	gate := f.breakGate
	f.recordOrder("break")
	f.mu.Unlock()
	select {
	case f.breakStart <- struct{}{}:
	default:
	}
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.breakActive--
	f.breakRelease++
	err := f.breakErr
	f.mu.Unlock()
	select {
	case f.breakReleaseCh <- struct{}{}:
	default:
	}
	return err
}

func (f *fakeRawPort) GetModemStatusBits() (rawModemStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.modem, f.modemErr
}

// snapshot helpers keep tests race-free.

func (f *fakeRawPort) writes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.writeCalls...)
}

func (f *fakeRawPort) writeAttemptCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.writeAttempts
}

func (f *fakeRawPort) signals() (dtr, rts []bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.dtrCalls...), append([]bool(nil), f.rtsCalls...)
}

func (f *fakeRawPort) breakSnap() (calls []time.Duration, active, total, released int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Duration(nil), f.breakCalls...), f.breakActive, f.breakTotal, f.breakRelease
}

func (f *fakeRawPort) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closeCalls
}

func (f *fakeRawPort) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *fakeRawPort) setWriteGate(gate chan struct{}) {
	f.mu.Lock()
	f.writeGate = gate
	f.mu.Unlock()
}

func drainFakeBreak(f *fakeRawPort) {
	for {
		select {
		case <-f.breakStart:
			continue
		default:
		}
		break
	}
	for {
		select {
		case <-f.breakReleaseCh:
			continue
		default:
		}
		break
	}
}

func (f *fakeRawPort) setBreakGate(gate chan struct{}) {
	f.mu.Lock()
	f.breakGate = gate
	f.mu.Unlock()
}

// fakeBackend is the enumeration/open seam for Manager tests.
type fakeBackend struct {
	mu     sync.Mutex
	listFn func() ([]rawPortInfo, error)
	openFn func(path string, cfg Config) (rawPort, error)
	opens  []fakeOpenCall
	raws   map[string]*fakeRawPort // created by default open/success
	closes chan string             // optional: receives path on raw close
}

type fakeOpenCall struct {
	path string
	cfg  Config
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{raws: map[string]*fakeRawPort{}}
}

func (b *fakeBackend) Open(path string, cfg Config) (rawPort, error) {
	b.mu.Lock()
	b.opens = append(b.opens, fakeOpenCall{path: path, cfg: cfg})
	openFn := b.openFn
	b.mu.Unlock()
	if openFn != nil {
		return openFn(path, cfg)
	}
	raw := newFakeRaw()
	if b.closes != nil {
		pathCopy := path
		raw.closeHook = func() {
			select {
			case b.closes <- pathCopy:
			default:
			}
		}
	}
	b.mu.Lock()
	b.raws[path] = raw
	b.mu.Unlock()
	return raw, nil
}

func (b *fakeBackend) List() ([]rawPortInfo, error) {
	b.mu.Lock()
	listFn := b.listFn
	b.mu.Unlock()
	if listFn != nil {
		return listFn()
	}
	return nil, nil
}

func (b *fakeBackend) openCalls() []fakeOpenCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]fakeOpenCall(nil), b.opens...)
}

func (b *fakeBackend) setList(fn func() ([]rawPortInfo, error)) {
	b.mu.Lock()
	b.listFn = fn
	b.mu.Unlock()
}

func (b *fakeBackend) setOpen(fn func(path string, cfg Config) (rawPort, error)) {
	b.mu.Lock()
	b.openFn = fn
	b.mu.Unlock()
}

func (b *fakeBackend) rawFor(path string) *fakeRawPort {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.raws[path]
}

// ── Session test fakes (fake clock, connector, port) ───────────────────────

type fakeTimer struct {
	clock *fakeClock
	due   time.Time
	fn    func()
	seq   int
	done  bool
}

func (t *fakeTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	if t.done {
		return false
	}
	t.done = true
	return true
}

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
	seq    int
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	t := &fakeTimer{clock: c, due: c.now.Add(d), fn: f, seq: c.seq}
	c.timers = append(c.timers, t)
	return t
}

// Advance moves fake time forward and synchronously runs all timers that
// become due (in due/sequence order). No sleeping or polling is involved.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
	for {
		c.mu.Lock()
		var next *fakeTimer
		for _, t := range c.timers {
			if t.done || t.due.After(c.now) {
				continue
			}
			if next == nil || t.due.Before(next.due) || (t.due.Equal(next.due) && t.seq < next.seq) {
				next = t
			}
		}
		if next != nil {
			next.done = true
		}
		c.mu.Unlock()
		if next == nil {
			return
		}
		next.fn()
	}
}

func (c *fakeClock) Pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, t := range c.timers {
		if !t.done {
			n++
		}
	}
	return n
}

func (c *fakeClock) NextDue() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var next time.Time
	found := false
	for _, t := range c.timers {
		if t.done {
			continue
		}
		if !found || t.due.Before(next) {
			next = t.due
			found = true
		}
	}
	return next, found
}

type fakePort struct {
	mu          sync.Mutex
	path        string
	signalCalls []Signals
	signalErr   error
	breakCalls  int
	breakErr    error
	modem       ModemStatus
	modemErr    error
	readFn      func(ctx context.Context, p []byte) (int, error)
	writeFn     func(ctx context.Context, p []byte) (int, error)
	writeErr    error
	writes      []string
	closeCalls  int
	closed      bool
	closeHook   func()
}

func newFakePort(path string) *fakePort { return &fakePort{path: path} }

func (p *fakePort) Path() string { return p.path }

func (p *fakePort) Read(ctx context.Context, out []byte) (int, error) {
	p.mu.Lock()
	fn := p.readFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, out)
	}
	<-ctx.Done()
	return 0, ctx.Err()
}

func (p *fakePort) Write(ctx context.Context, data []byte) (int, error) {
	p.mu.Lock()
	fn := p.writeFn
	writeErr := p.writeErr
	closed := p.closed
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, data)
	}
	if closed {
		return 0, ErrClosed
	}
	if writeErr != nil {
		return 0, writeErr
	}
	p.mu.Lock()
	p.writes = append(p.writes, string(data))
	p.mu.Unlock()
	return len(data), nil
}

func (p *fakePort) Close() error {
	p.mu.Lock()
	p.closeCalls++
	first := !p.closed
	p.closed = true
	hook := p.closeHook
	p.mu.Unlock()
	if first && hook != nil {
		hook()
	}
	return nil
}

func (p *fakePort) SetSignals(ctx context.Context, s Signals) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.closed {
		return ErrClosed
	}
	if p.signalErr != nil {
		return p.signalErr
	}
	p.signalCalls = append(p.signalCalls, s)
	return nil
}

func (p *fakePort) ModemStatus(ctx context.Context) (ModemStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.modem, p.modemErr
}

func (p *fakePort) BreakPulse(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	p.breakCalls++
	return p.breakErr
}

func (p *fakePort) signals() []Signals {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Signals(nil), p.signalCalls...)
}

func (p *fakePort) breakCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.breakCalls
}

func (p *fakePort) closeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closeCalls
}

func (p *fakePort) setReadFn(fn func(ctx context.Context, p []byte) (int, error)) {
	p.mu.Lock()
	p.readFn = fn
	p.mu.Unlock()
}

func (p *fakePort) setWriteErr(err error) {
	p.mu.Lock()
	p.writeErr = err
	p.mu.Unlock()
}

func (p *fakePort) setSignalErr(err error) {
	p.mu.Lock()
	p.signalErr = err
	p.mu.Unlock()
}

type fakeConnector struct {
	mu        sync.Mutex
	ops       []string
	enumFn    func(ctx context.Context) ([]PortInfo, error)
	openFn    func(ctx context.Context, path string, cfg Config) (Port, error)
	created   []*fakePort
	openCount int
}

func (c *fakeConnector) Enumerate(ctx context.Context) ([]PortInfo, error) {
	c.mu.Lock()
	c.ops = append(c.ops, "enumerate")
	fn := c.enumFn
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil, nil
}

func (c *fakeConnector) Open(ctx context.Context, path string, cfg Config) (Port, error) {
	c.mu.Lock()
	c.ops = append(c.ops, "open")
	c.openCount++
	fn := c.openFn
	c.mu.Unlock()
	if fn != nil {
		port, err := fn(ctx, path, cfg)
		if err == nil {
			if fp, ok := port.(*fakePort); ok {
				c.mu.Lock()
				c.created = append(c.created, fp)
				c.mu.Unlock()
			}
		}
		return port, err
	}
	p := newFakePort(path)
	c.mu.Lock()
	c.created = append(c.created, p)
	c.mu.Unlock()
	return p, nil
}

func (c *fakeConnector) log() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ops...)
}

func (c *fakeConnector) opens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.openCount
}

func (c *fakeConnector) port(i int) *fakePort {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i < len(c.created) {
		return c.created[i]
	}
	return nil
}

func (c *fakeConnector) setEnum(fn func(ctx context.Context) ([]PortInfo, error)) {
	c.mu.Lock()
	c.enumFn = fn
	c.mu.Unlock()
}

func (c *fakeConnector) setOpen(fn func(ctx context.Context, path string, cfg Config) (Port, error)) {
	c.mu.Lock()
	c.openFn = fn
	c.mu.Unlock()
}
