package serial

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func newFakeTransport(t *testing.T) (*port, *fakeRawPort) {
	t.Helper()
	raw := newFakeRaw()
	p := newPort(raw, "/dev/fake", nil).(*port)
	t.Cleanup(func() { _ = p.Close() })
	return p, raw
}

func TestPortReadAndWriteBytes(t *testing.T) {
	p, raw := newFakeTransport(t)
	raw.send("hello")
	raw.send(" ")
	raw.send("world")

	var got []byte
	buf := make([]byte, 4)
	ctx := context.Background()
	// Read with a buffer smaller than the first chunk exercises leftover handling.
	for len(got) < len("hello world") {
		n, err := p.Read(ctx, buf)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if n == 0 {
			t.Fatal("Read returned 0 bytes with nil error")
		}
		got = append(got, buf[:n]...)
	}
	if string(got) != "hello world" {
		t.Fatalf("read %q, want %q", got, "hello world")
	}

	n, err := p.Write(ctx, []byte("ping"))
	if err != nil || n != 4 {
		t.Fatalf("Write = %d, %v; want 4, nil", n, err)
	}
	if w := raw.writes(); len(w) != 1 || w[0] != "ping" {
		t.Fatalf("raw writes = %q, want [ping]", w)
	}
}

func TestPortWriteLoopsUntilAllBytesWritten(t *testing.T) {
	raw := newFakeRaw()
	chunked := &chunkRawPort{fakeRawPort: raw, max: 2}
	p := newPort(chunked, "/dev/fake", nil).(*port)
	t.Cleanup(func() { _ = p.Close() })
	n, err := p.Write(context.Background(), []byte("abcdef"))
	if err != nil || n != 6 {
		t.Fatalf("Write = %d, %v; want 6, nil", n, err)
	}
	w := raw.writes()
	if len(w) != 3 || strings.Join(w, "") != "abcdef" {
		t.Fatalf("raw chunk writes = %q", w)
	}
	if w[0] != "ab" || w[1] != "cd" || w[2] != "ef" {
		t.Fatalf("unexpected chunk split: %q", w)
	}
}

// chunkRawPort limits each raw.Write to max bytes.
type chunkRawPort struct {
	*fakeRawPort
	max int
}

func (c *chunkRawPort) Write(p []byte) (int, error) {
	if len(p) > c.max {
		p = p[:c.max]
	}
	return c.fakeRawPort.Write(p)
}

func waitResult(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for transport call to return")
		return nil
	}
}

func TestPortReadReturnsTerminalErrorAfterQueuedData(t *testing.T) {
	p, raw := newFakeTransport(t)
	raw.send("first")
	raw.disconnect(errors.New("device unplugged"))

	buf := make([]byte, 32)
	n, err := p.Read(context.Background(), buf)
	if err != nil || string(buf[:n]) != "first" {
		t.Fatalf("first Read = %q, %v; want first, nil", buf[:n], err)
	}
	_, err = p.Read(context.Background(), buf)
	if err == nil || !strings.Contains(err.Error(), "device unplugged") {
		t.Fatalf("second Read err = %v, want terminal error", err)
	}
	if KindOf(err) != KindDisconnected {
		t.Fatalf("KindOf(terminal read error) = %q, want disconnected", KindOf(err))
	}
	// The terminal error is sticky; a later Read must not hang.
	_, err = p.Read(context.Background(), buf)
	if err == nil || !strings.Contains(err.Error(), "device unplugged") {
		t.Fatalf("third Read err = %v, want sticky terminal error", err)
	}
}

func TestPortContextCancelWakesBlockedRead(t *testing.T) {
	p, raw := newFakeTransport(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, 16)
		_, err := p.Read(ctx, buf)
		done <- err
	}()
	<-raw.readStart // the blocked platform Read is in flight
	cancel()
	if err := waitResult(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read after cancel = %v, want context.Canceled", err)
	}
	// The transport is still usable after a canceled read.
	raw.send("again")
	buf := make([]byte, 16)
	n, err := p.Read(context.Background(), buf)
	if err != nil || string(buf[:n]) != "again" {
		t.Fatalf("Read after cancel = %q, %v; want again, nil", buf[:n], err)
	}
}

func TestPortCloseWakesBlockedRead(t *testing.T) {
	p := newPort(newFakeRaw(), "/dev/fake", nil).(*port)
	raw := p.raw.(*fakeRawPort)
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, 16)
		_, err := p.Read(context.Background(), buf)
		done <- err
	}()
	<-raw.readStart
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := waitResult(t, done); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read after Close = %v, want ErrClosed", err)
	}
	if KindOf(waitResultErr(t, done)) != "" { // already drained; no-op
		_ = t
	}
	if !raw.isClosed() {
		t.Fatal("raw port was not closed")
	}
}

func waitResultErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	default:
		return nil
	}
}

func TestPortContextCancelWakesBlockedWrite(t *testing.T) {
	p, raw := newFakeTransport(t)
	gate := make(chan struct{})
	raw.setWriteGate(gate)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := p.Write(ctx, []byte("blocked"))
		done <- err
	}()
	<-raw.writeStart // raw.Write is blocked
	cancel()
	if err := waitResult(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("Write after cancel = %v, want context.Canceled", err)
	}
	// Release the platform write: bytes may still complete at the OS level,
	// and the next write must wait for the writer goroutine.
	close(gate)
	n, err := p.Write(context.Background(), []byte("next"))
	if err != nil || n != 4 {
		t.Fatalf("Write after release = %d, %v; want 4, nil", n, err)
	}
	// After the writer is done, we can assert writes are whole and ordered.
	w := raw.writes()
	joined := strings.Join(w, "|")
	if !strings.Contains(joined, "next") {
		t.Fatalf("writes = %q, want next", w)
	}
	if len(w) > 0 && w[len(w)-1] != "next" {
		t.Fatalf("last write = %q, want next (ordering)", w[len(w)-1])
	}
}

func TestPortQueuedWriteWithCanceledContextIsSkipped(t *testing.T) {
	p, raw := newFakeTransport(t)
	gate := make(chan struct{})
	raw.setWriteGate(gate)
	firstDone := make(chan error, 1)
	go func() {
		_, err := p.Write(context.Background(), []byte("first"))
		firstDone <- err
	}()
	<-raw.writeStart
	ctx, cancel := context.WithCancel(context.Background())
	secondDone := make(chan error, 1)
	go func() {
		_, err := p.Write(ctx, []byte("second"))
		secondDone <- err
	}()
	// Give the second Write a chance to enqueue; since the writer is blocked
	// in raw.Write it cannot have started the second write yet.
	cancel()
	if err := waitResult(t, secondDone); !errors.Is(err, context.Canceled) {
		t.Fatalf("second Write = %v, want context.Canceled", err)
	}
	close(gate)
	if err := waitResult(t, firstDone); err != nil {
		t.Fatalf("first Write = %v", err)
	}
	w := raw.writes()
	if len(w) != 1 || w[0] != "first" {
		t.Fatalf("raw writes = %q, want only [first]; canceled queued write must not reach platform", w)
	}
}

func TestPortCloseWakesBlockedWrite(t *testing.T) {
	p := newPort(newFakeRaw(), "/dev/fake", nil).(*port)
	raw := p.raw.(*fakeRawPort)
	gate := make(chan struct{})
	raw.setWriteGate(gate)
	done := make(chan error, 1)
	go func() {
		_, err := p.Write(context.Background(), []byte("blocked"))
		done <- err
	}()
	<-raw.writeStart
	closeDone := make(chan error, 1)
	go func() { closeDone <- p.Close() }()
	if err := waitResult(t, done); !errors.Is(err, ErrClosed) {
		t.Fatalf("Write after Close = %v, want ErrClosed", err)
	}
	if err := waitResult(t, closeDone); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := raw.writes(); len(got) != 0 {
		t.Fatalf("blocked write unexpectedly reached platform after close: %q", got)
	}
}

func TestPortNoWriteAfterCloseAndIdempotentClose(t *testing.T) {
	p, raw := newFakeTransport(t)
	if _, err := p.Write(context.Background(), []byte("one")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	before := raw.writeAttemptCount()
	n, err := p.Write(context.Background(), []byte("two"))
	if !errors.Is(err, ErrClosed) || n != 0 {
		t.Fatalf("Write after Close = %d, %v; want 0, ErrClosed", n, err)
	}
	if raw.writeAttemptCount() != before {
		t.Fatalf("raw Write called after Close returned")
	}
	if raw.closeCount() != 1 {
		t.Fatalf("raw Close calls = %d, want 1", raw.closeCount())
	}
	if _, err := p.Read(context.Background(), make([]byte, 4)); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read after Close = %v, want ErrClosed", err)
	}
}

func TestPortConcurrentWritesAreSerialized(t *testing.T) {
	raw := newFakeRaw()
	// Force each raw write to be a small chunk so interleaving would be visible.
	p := newPort(&chunkRawPort{fakeRawPort: raw, max: 5}, "/dev/fake", nil).(*port)
	t.Cleanup(func() { _ = p.Close() })
	const writers = 8
	const payloadLen = 64
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		ch := byte('A' + i)
		go func() {
			defer wg.Done()
			data := make([]byte, payloadLen)
			for j := range data {
				data[j] = ch
			}
			n, err := p.Write(context.Background(), data)
			if err != nil || n != payloadLen {
				t.Errorf("Write(%c) = %d, %v", ch, n, err)
			}
		}()
	}
	wg.Wait()
	chunks := raw.writes()
	total := 0
	for _, c := range chunks {
		total += len(c)
		for i := 1; i < len(c); i++ {
			if c[i] != c[0] {
				t.Fatalf("chunk %q mixes bytes from different writes", c)
			}
		}
	}
	if total != writers*payloadLen {
		t.Fatalf("total bytes = %d, want %d", total, writers*payloadLen)
	}
	// Reassemble runs of the same byte: each payload must appear once as a
	// contiguous run of payloadLen.
	var runs []byte
	var lens []int
	for _, c := range chunks {
		if len(runs) > 0 && runs[len(runs)-1] == c[0] {
			lens[len(lens)-1] += len(c)
		} else {
			runs = append(runs, c[0])
			lens = append(lens, len(c))
		}
	}
	if len(runs) != writers {
		t.Fatalf("payload runs = %d (%q), want %d; writes interleaved", len(runs), runs, writers)
	}
	seen := map[byte]bool{}
	for i, ch := range runs {
		if lens[i] != payloadLen {
			t.Fatalf("run %c length = %d, want %d", ch, lens[i], payloadLen)
		}
		if seen[ch] {
			t.Fatalf("payload %c written twice", ch)
		}
		seen[ch] = true
	}
}

func TestPortSequentialWritesPreserveOrder(t *testing.T) {
	p, raw := newFakeTransport(t)
	for _, s := range []string{"one", "two", "three"} {
		if _, err := p.Write(context.Background(), []byte(s)); err != nil {
			t.Fatalf("Write(%q): %v", s, err)
		}
	}
	w := raw.writes()
	if len(w) != 3 || w[0] != "one" || w[1] != "two" || w[2] != "three" {
		t.Fatalf("writes = %q, want [one two three]", w)
	}
}

func TestPortSignalsAndModemStatus(t *testing.T) {
	p, raw := newFakeTransport(t)
	if err := p.SetSignals(context.Background(), Signals{DTR: true, RTS: false}); err != nil {
		t.Fatalf("SetSignals: %v", err)
	}
	if err := p.SetSignals(context.Background(), Signals{DTR: false, RTS: true}); err != nil {
		t.Fatalf("SetSignals 2: %v", err)
	}
	dtr, rts := raw.signals()
	if len(dtr) != 2 || !dtr[0] || dtr[1] {
		t.Fatalf("dtr calls = %v, want [true false]", dtr)
	}
	if len(rts) != 2 || rts[0] || !rts[1] {
		t.Fatalf("rts calls = %v, want [false true]", rts)
	}
	raw.mu.Lock()
	raw.modem = rawModemStatus{CTS: true, DSR: true, DCD: false, RI: true}
	raw.mu.Unlock()
	ms, err := p.ModemStatus(context.Background())
	if err != nil {
		t.Fatalf("ModemStatus: %v", err)
	}
	if ms != (ModemStatus{CTS: true, DSR: true, DCD: false, RI: true}) {
		t.Fatalf("ModemStatus = %+v", ms)
	}
	raw.mu.Lock()
	raw.signalErr = errors.New("Permission denied")
	raw.mu.Unlock()
	err = p.SetSignals(context.Background(), Signals{DTR: true})
	if err == nil || KindOf(err) != KindPermission {
		t.Fatalf("SetSignals error = %v (kind %q), want permission", err, KindOf(err))
	}
}

func TestPortBreakPulseIsSingle250msAndSerialized(t *testing.T) {
	p, raw := newFakeTransport(t)
	if err := p.BreakPulse(context.Background()); err != nil {
		t.Fatalf("BreakPulse: %v", err)
	}
	calls, active, total, released := raw.breakSnap()
	if len(calls) != 1 || calls[0] != 250*time.Millisecond {
		t.Fatalf("break calls = %v, want [250ms]", calls)
	}
	if active != 0 || total != 1 || released != 1 {
		t.Fatalf("break state active=%d total=%d released=%d", active, total, released)
	}

	// Overlapping pulses: the second must be rejected without touching raw.
	drainFakeBreak(raw)
	gate := make(chan struct{})
	raw.setBreakGate(gate)
	first := make(chan error, 1)
	go func() { first <- p.BreakPulse(context.Background()) }()
	<-raw.breakStart
	if err := p.BreakPulse(context.Background()); !errors.Is(err, ErrBreakInProgress) {
		t.Fatalf("overlapping BreakPulse = %v, want ErrBreakInProgress", err)
	}
	close(gate)
	if err := waitResult(t, first); err != nil {
		t.Fatalf("first BreakPulse: %v", err)
	}
	_, active, total, released = raw.breakSnap()
	if active != 0 || total != 2 || released != 2 {
		t.Fatalf("after pulses active=%d total=%d released=%d", active, total, released)
	}
}

func TestPortCloseDuringBreakPulseReleasesBeforeRawClose(t *testing.T) {
	p := newPort(newFakeRaw(), "/dev/fake", nil).(*port)
	raw := p.raw.(*fakeRawPort)
	drainFakeBreak(raw)
	gate := make(chan struct{})
	raw.setBreakGate(gate)
	pulseDone := make(chan error, 1)
	go func() { pulseDone <- p.BreakPulse(context.Background()) }()
	<-raw.breakStart

	closeDone := make(chan error, 1)
	go func() { closeDone <- p.Close() }()
	// The BreakPulse caller is woken by Close immediately.
	if err := waitResult(t, pulseDone); !errors.Is(err, ErrClosed) {
		t.Fatalf("BreakPulse after Close = %v, want ErrClosed", err)
	}
	// raw.Close waits for the pulse to release the line.
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned (%v) while break pulse was still active", err)
	case <-time.After(20 * time.Millisecond):
	}
	if raw.isClosed() {
		t.Fatal("raw.Close called before break pulse released the line")
	}
	close(gate)
	if err := waitResult(t, closeDone); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, active, total, released := raw.breakSnap()
	if active != 0 || total != 1 || released != 1 {
		t.Fatalf("break state active=%d total=%d released=%d; want released 1", active, total, released)
	}
}

func TestPortBreakErrorAndContext(t *testing.T) {
	p, raw := newFakeTransport(t)
	raw.mu.Lock()
	raw.breakErr = errors.New("Input/output error")
	raw.mu.Unlock()
	if err := p.BreakPulse(context.Background()); err == nil || KindOf(err) != KindDisconnected {
		t.Fatalf("BreakPulse error = %v (kind %q), want disconnected", err, KindOf(err))
	}

	// Context cancellation returns promptly even while the pulse keeps its
	// 250 ms release guarantee in the background.
	drainFakeBreak(raw)
	gate := make(chan struct{})
	raw.setBreakGate(gate)
	raw.mu.Lock()
	raw.breakErr = nil
	raw.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.BreakPulse(ctx) }()
	<-raw.breakStart
	cancel()
	if err := waitResult(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("BreakPulse after cancel = %v, want context.Canceled", err)
	}
	close(gate)
	// Wait until the background pulse releases, then a follow-up pulse must
	// be accepted.
	select {
	case <-raw.breakReleaseCh:
	case <-time.After(2 * time.Second):
		t.Fatal("background break pulse did not release")
	}
	if err := p.BreakPulse(context.Background()); err != nil {
		t.Fatalf("follow-up BreakPulse: %v", err)
	}
}

func TestPortBreakOnClosedReturnsClosed(t *testing.T) {
	p, _ := newFakeTransport(t)
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.BreakPulse(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("BreakPulse after Close = %v, want ErrClosed", err)
	}
}
