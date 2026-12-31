//go:build darwin || linux

package serial

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/creack/pty"
)

func openTestPTY(t *testing.T) (master *os.File, slavePath string) {
	t.Helper()
	m, s, err := pty.Open()
	if err != nil {
		t.Skipf("pty.Open unavailable: %v", err)
	}
	slavePath = s.Name()
	_ = s.Close() // serial.Open opens the slave itself; keep only the master peer
	t.Cleanup(func() { _ = m.Close() })
	return m, slavePath
}

func readMasterReply(t *testing.T, master *os.File, want int) []byte {
	t.Helper()
	type res struct {
		data []byte
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		buf := make([]byte, want)
		n, err := master.Read(buf)
		ch <- res{data: buf[:n], err: err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("master read: %v", r.err)
		}
		return r.data
	case <-time.After(2 * time.Second):
		t.Fatal("timed out reading from PTY master")
		return nil
	}
}

func TestPTYRoundTripWithParameters(t *testing.T) {
	type testCase struct {
		name string
		cfg  Config
	}
	cases := []testCase{
		{"115200 8N1", Config{BaudRate: 115200, DataBits: 8, StopBits: StopBitsOne, Parity: ParityNone, FlowControl: FlowControlNone}},
		{"230400 8N1", Config{BaudRate: 230400, DataBits: 8, StopBits: StopBitsOne, Parity: ParityNone, FlowControl: FlowControlNone}},
		{"115200 7E2", Config{BaudRate: 115200, DataBits: 7, StopBits: StopBitsTwo, Parity: ParityEven, FlowControl: FlowControlNone}},
		{"115200 5O1", Config{BaudRate: 115200, DataBits: 5, StopBits: StopBitsOne, Parity: ParityOdd, FlowControl: FlowControlNone}},
		{"115200 6N2 hardware flow", Config{BaudRate: 115200, DataBits: 6, StopBits: StopBitsTwo, Parity: ParityNone, FlowControl: FlowControlHardware}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			master, path := openTestPTY(t)
			mgr := NewManager()
			serPort, err := mgr.Open(context.Background(), path, tc.cfg)
			if err != nil {
				t.Fatalf("Open(%+v): %v", tc.cfg, err)
			}
			defer serPort.Close()
			fp := serPort.(*port)
			// Parameters reached the kernel termios structure.
			sum, err := termiosSummaryForTest(fp)
			if err != nil {
				t.Fatalf("read termios: %v", err)
			}
			if sum.DataBits != tc.cfg.DataBits {
				t.Errorf("termios data bits = %d, want %d", sum.DataBits, tc.cfg.DataBits)
			}
			wantStop := 1
			if tc.cfg.StopBits == StopBitsTwo {
				wantStop = 2
			}
			if sum.StopBits != wantStop {
				t.Errorf("termios stop bits = %d, want %d", sum.StopBits, wantStop)
			}
			if sum.Parity != string(tc.cfg.Parity) {
				t.Errorf("termios parity = %q, want %q", sum.Parity, tc.cfg.Parity)
			}
			flow, err := flowControlEnabled(fp.raw)
			if err != nil {
				t.Fatalf("flowControlEnabled: %v", err)
			}
			wantFlow := tc.cfg.FlowControl == FlowControlHardware
			if flow != wantFlow {
				t.Errorf("CRTSCTS = %v, want %v", flow, wantFlow)
			}

			// Port -> peer.
			payload := []byte(fmt.Sprintf("kart-%s-out", tc.name))
			n, err := serPort.Write(context.Background(), payload)
			if err != nil || n != len(payload) {
				t.Fatalf("Write = %d, %v; want %d, nil", n, err, len(payload))
			}
			gotOut := readMasterReply(t, master, len(payload))
			if !bytes.Equal(gotOut, payload) {
				t.Fatalf("peer received %q, want %q", gotOut, payload)
			}

			// Peer -> port.
			reply := []byte(fmt.Sprintf("kart-%s-in", tc.name))
			if _, err := master.Write(reply); err != nil {
				t.Fatalf("master write: %v", err)
			}
			readCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			buf := make([]byte, len(reply)+8)
			total := 0
			for total < len(reply) {
				n, err := serPort.Read(readCtx, buf[total:])
				if err != nil {
					t.Fatalf("Read after %d bytes: %v", total, err)
				}
				total += n
			}
			if !bytes.Equal(buf[:total], reply) {
				t.Fatalf("port read %q, want %q", buf[:total], reply)
			}
		})
	}
}

func TestPTYInvalidStopBits15ReportsInvalidConfig(t *testing.T) {
	_, path := openTestPTY(t)
	cfg := DefaultConfig()
	cfg.StopBits = StopBitsOnePointFive
	mgr := NewManager()
	_, err := mgr.Open(context.Background(), path, cfg)
	if err == nil {
		t.Fatal("Open with 1.5 stop bits succeeded, want error")
	}
	if KindOf(err) != KindInvalidConfig {
		t.Fatalf("KindOf(%v) = %q, want invalid-config (library rejects 1.5 stop bits on Unix)", err, KindOf(err))
	}
}

func TestPTYRealCloseWakesBlockedRead(t *testing.T) {
	master, path := openTestPTY(t)
	_ = master
	mgr := NewManager()
	serPort, err := mgr.Open(context.Background(), path, DefaultConfig())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	readDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		_, err := serPort.Read(context.Background(), buf)
		readDone <- err
	}()
	// Let the read pump block in the platform read.
	time.Sleep(30 * time.Millisecond)
	start := time.Now()
	if err := serPort.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Close took %v with a blocked read, want < 1s", elapsed)
	}
	select {
	case err := <-readDone:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("blocked Read returned %v, want ErrClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked Read was not woken by Close")
	}
}

func TestPTYRealCloseWakesBlockedWrite(t *testing.T) {
	master, path := openTestPTY(t)
	_ = master // never read: the slave output buffer fills up
	mgr := NewManager()
	serPort, err := mgr.Open(context.Background(), path, DefaultConfig())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data := make([]byte, 1<<20)
	writeDone := make(chan error, 1)
	go func() {
		_, err := serPort.Write(context.Background(), data)
		writeDone <- err
	}()
	// Let the writer fill the output buffer and enter the writable wait.
	time.Sleep(80 * time.Millisecond)
	start := time.Now()
	closeDone := make(chan error, 1)
	go func() { closeDone <- serPort.Close() }()
	select {
	case err := <-writeDone:
		if !errors.Is(err, ErrClosed) && !errors.Is(err, context.Canceled) {
			t.Fatalf("blocked Write returned %v, want ErrClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Write was not woken by Close (non-blocking write path missing?)")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not return after waking blocked write")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Close took %v, want prompt wakeup", elapsed)
	}
}

func TestPTYRealContextCancelWakesBlockedWrite(t *testing.T) {
	master, path := openTestPTY(t)
	_ = master
	mgr := NewManager()
	serPort, err := mgr.Open(context.Background(), path, DefaultConfig())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer serPort.Close()
	ctx, cancel := context.WithCancel(context.Background())
	data := make([]byte, 1<<20)
	writeDone := make(chan error, 1)
	go func() {
		_, err := serPort.Write(ctx, data)
		writeDone <- err
	}()
	time.Sleep(80 * time.Millisecond)
	cancel()
	select {
	case err := <-writeDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Write after cancel = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("context cancel did not wake blocked Write")
	}
	// Deferred Close must not hang: cancel returned to the caller while the
	// writer goroutine was waiting for writable space; it must have stopped
	// waiting too (Close also wakes it via closedCh).
}
