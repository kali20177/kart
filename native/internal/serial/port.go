package serial

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
)

type readResult struct {
	data []byte
	err  error
}

type writeRequest struct {
	ctx  context.Context
	data []byte
	done chan writeResult
}

type writeResult struct {
	n   int
	err error
}

// port wraps a raw platform port with dedicated read/write goroutines.
//
// Concurrency contract:
//   - raw.Read is only called by readLoop; raw.Write only by writeLoop, so
//     blocking platform calls never run on the caller's goroutine and writes
//     are strictly serialized (whole Write calls, never interleaved).
//   - Close marks the port closed, wakes Read/Write callers through closedCh,
//     then closes the raw port to wake the blocked platform calls, and waits
//     for both goroutines before returning. After Close returns nothing can
//     write to the raw port again.
//   - An in-flight Write that is canceled by ctx returns ctx.Err promptly, but
//     the platform call may still finish; later writes queue behind it to
//     preserve byte order.
//   - A break pulse is one 250 ms raw.Break call. Close waits for an active
//     pulse to release the line before closing the fd (bounded by 250 ms),
//     preventing release ioctls from racing with fd reuse.
type port struct {
	raw     rawPort
	path    string
	onClose func()

	closed    atomic.Bool
	closedCh  chan struct{}
	closeOnce sync.Once
	closeErr  error

	readCh         chan readResult
	readMu         sync.Mutex // guards leftover + terminal error; serializes Read
	leftover       []byte
	terminalErr    error
	readTerminated bool
	readDone       chan struct{}

	writeCh   chan *writeRequest
	writeDone chan struct{}

	breakMu sync.Mutex // held for the duration of one raw.Break pulse
}

// contextWriter is implemented by realRawPort on Unix. Transport writeAll
// prefers it over the blocking raw.Write so close/cancel can wake a stalled
// large write (output buffer full) without waiting for the peer to read.
type contextWriter interface {
	writeContext(ctx context.Context, data []byte, closed <-chan struct{}) (int, error)
}

var _ Port = (*port)(nil)

// newPort starts the read/write pumps for raw. onClose (optional) runs once
// after the raw port is closed.
func newPort(raw rawPort, path string, onClose func()) Port {
	p := &port{
		raw:       raw,
		path:      path,
		onClose:   onClose,
		closedCh:  make(chan struct{}),
		readCh:    make(chan readResult),
		readDone:  make(chan struct{}),
		writeCh:   make(chan *writeRequest),
		writeDone: make(chan struct{}),
	}
	go p.readLoop()
	go p.writeLoop()
	return p
}

func (p *port) Path() string { return p.path }

func (p *port) closedError(op string) error {
	return &Error{Kind: KindClosed, Op: op, Path: p.path, Err: ErrClosed}
}

func (p *port) readLoop() {
	defer close(p.readDone)
	buf := make([]byte, 4096)
	for {
		n, err := p.raw.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			select {
			case p.readCh <- readResult{data: data}:
			case <-p.closedCh:
				return
			}
		}
		if err != nil {
			if isWouldBlock(err) {
				// Spurious EAGAIN on the non-blocking descriptor; retry.
				continue
			}
			select {
			case p.readCh <- readResult{err: err}:
			case <-p.closedCh:
			}
			return
		}
	}
}

func (p *port) Read(ctx context.Context, out []byte) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(out) == 0 {
		return 0, nil
	}
	p.readMu.Lock()
	defer p.readMu.Unlock()
	for {
		if p.closed.Load() {
			return 0, p.closedError("read")
		}
		if len(p.leftover) > 0 {
			n := copy(out, p.leftover)
			p.leftover = p.leftover[n:]
			return n, nil
		}
		if p.readTerminated {
			return 0, p.terminalErr
		}
		// Prefer already-available data over ctx cancellation.
		select {
		case res := <-p.readCh:
			if done, n, err := p.handleReadResult(res, out); done {
				return n, err
			}
			continue
		default:
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-p.closedCh:
			return 0, p.closedError("read")
		case res := <-p.readCh:
			if done, n, err := p.handleReadResult(res, out); done {
				return n, err
			}
		}
	}
}

func (p *port) handleReadResult(res readResult, out []byte) (done bool, n int, err error) {
	if res.err != nil {
		if p.closed.Load() {
			return true, 0, p.closedError("read")
		}
		p.readTerminated = true
		p.terminalErr = res.err
		return true, 0, res.err
	}
	n = copy(out, res.data)
	if n < len(res.data) {
		p.leftover = res.data[n:]
	}
	return true, n, nil
}

func (p *port) writeLoop() {
	defer close(p.writeDone)
	for {
		select {
		case <-p.closedCh:
			return
		case req := <-p.writeCh:
			if p.closed.Load() {
				req.done <- writeResult{err: ErrClosed}
				continue
			}
			if err := req.ctx.Err(); err != nil {
				req.done <- writeResult{err: err}
				continue
			}
			n, err := p.writeAll(req)
			req.done <- writeResult{n: n, err: err}
		}
	}
}

func (p *port) writeAll(req *writeRequest) (int, error) {
	if cw, ok := p.raw.(contextWriter); ok {
		return cw.writeContext(req.ctx, req.data, p.closedCh)
	}
	total := 0
	for total < len(req.data) {
		if p.closed.Load() {
			return total, ErrClosed
		}
		if err := req.ctx.Err(); err != nil {
			return total, err
		}
		n, err := p.raw.Write(req.data[total:])
		if n > 0 {
			total += n
		}
		if err != nil {
			return total, err
		}
		if n <= 0 {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func (p *port) Write(ctx context.Context, data []byte) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.closed.Load() {
		return 0, p.closedError("write")
	}
	if len(data) == 0 {
		return 0, nil
	}
	req := &writeRequest{ctx: ctx, data: data, done: make(chan writeResult, 1)}
	select {
	case p.writeCh <- req:
	case <-p.closedCh:
		return 0, p.closedError("write")
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case res := <-req.done:
		if res.err != nil {
			if p.closed.Load() {
				return res.n, p.closedError("write")
			}
			return res.n, res.err
		}
		return res.n, nil
	case <-p.closedCh:
		return 0, p.closedError("write")
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (p *port) SetSignals(ctx context.Context, signals Signals) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.closed.Load() {
		return p.closedError("set-signals")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.raw.SetDTR(signals.DTR); err != nil {
		return wrapError("set-dtr", p.path, err)
	}
	if err := p.raw.SetRTS(signals.RTS); err != nil {
		return wrapError("set-rts", p.path, err)
	}
	return nil
}

func (p *port) ModemStatus(ctx context.Context) (ModemStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.closed.Load() {
		return ModemStatus{}, p.closedError("modem-status")
	}
	if err := ctx.Err(); err != nil {
		return ModemStatus{}, err
	}
	raw, err := p.raw.GetModemStatusBits()
	if err != nil {
		return ModemStatus{}, wrapError("modem-status", p.path, err)
	}
	return ModemStatus{CTS: raw.CTS, DSR: raw.DSR, DCD: raw.DCD, RI: raw.RI}, nil
}

func (p *port) BreakPulse(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.closed.Load() {
		return p.closedError("break")
	}
	if !p.breakMu.TryLock() {
		return &Error{Kind: KindIO, Op: "break", Path: p.path, Err: ErrBreakInProgress}
	}
	if p.closed.Load() {
		p.breakMu.Unlock()
		return p.closedError("break")
	}
	done := make(chan error, 1)
	go func() {
		defer p.breakMu.Unlock()
		done <- p.raw.Break(BreakPulseDuration)
	}()
	select {
	case err := <-done:
		if err != nil {
			if p.closed.Load() {
				return p.closedError("break")
			}
			return wrapError("break", p.path, err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-p.closedCh:
		return p.closedError("break")
	}
}

func (p *port) Close() error {
	p.closeOnce.Do(func() {
		p.closed.Store(true)
		close(p.closedCh)
		// Wait for a break pulse to release the line before closing the fd.
		p.breakMu.Lock()
		err := p.raw.Close()
		p.breakMu.Unlock()
		p.closeErr = err
		<-p.readDone
		<-p.writeDone
		if p.onClose != nil {
			p.onClose()
		}
	})
	return p.closeErr
}
