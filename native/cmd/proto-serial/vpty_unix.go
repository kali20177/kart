//go:build darwin || linux

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/kali20177/kart/native/internal/serial"
)

// linkConnector is the virtual-serial harness connector: the port is a
// stable symlink to a PTY slave, and "refresh" reports it present only while
// the symlink resolves (simulating unplug/replug while keeping the same path,
// like a USB serial device that re-enumerates). Production uses
// serial.Manager's OS enumeration instead.
type linkConnector struct {
	mgr  *serial.Manager
	link string
}

func (c *linkConnector) Enumerate(ctx context.Context) ([]serial.PortInfo, error) {
	if _, err := os.Stat(c.link); err != nil {
		return nil, nil
	}
	return []serial.PortInfo{{Path: c.link, Status: serial.PortStatusAvailable}}, nil
}

func (c *linkConnector) Open(ctx context.Context, path string, cfg serial.Config) (serial.Port, error) {
	return c.mgr.Open(ctx, path, cfg)
}

// makePair creates a PTY pair, closes our slave fd (serial.Open opens the
// slave itself), and points link at the new slave atomically while keeping
// the master end open as the peer.
func makePair(link string) (*os.File, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	slavePath := slave.Name()
	_ = slave.Close()
	tmp := fmt.Sprintf("%s.new-%d", link, time.Now().UnixNano())
	if err := os.Symlink(slavePath, tmp); err != nil {
		_ = master.Close()
		return nil, err
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Remove(tmp)
		_ = master.Close()
		return nil, err
	}
	return master, nil
}

func waitForState(sess *serial.Session, want serial.State, timeout time.Duration) (time.Duration, error) {
	start := time.Now()
	for {
		if sess.State() == want {
			return time.Since(start), nil
		}
		if time.Since(start) > timeout {
			return time.Since(start), fmt.Errorf("timed out after %s waiting for state %s (currently %s, err=%v)", timeout, want, sess.State(), sess.Status().LastError)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitForAttempts(sess *serial.Session, want int, timeout time.Duration) (time.Duration, error) {
	start := time.Now()
	for {
		if sess.State() == serial.StateConnected {
			return time.Since(start), nil
		}
		if sess.Status().ReconnectAttempts >= want {
			return time.Since(start), nil
		}
		if time.Since(start) > timeout {
			return time.Since(start), fmt.Errorf("timed out after %s waiting for reconnect attempt %d (state=%s)", timeout, want, sess.State())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func readSessionText(ch <-chan []byte, want string, timeout time.Duration) error {
	deadline := time.After(timeout)
	var got strings.Builder
	for got.Len() < len(want) {
		select {
		case chunk := <-ch:
			got.Write(chunk)
		case <-deadline:
			return fmt.Errorf("timed out reading session text: got %q, want %q", got.String(), want)
		}
	}
	if got.String() != want {
		return fmt.Errorf("session text = %q, want %q", got.String(), want)
	}
	return nil
}

func vptyRoundtrip(sess *serial.Session, master *os.File, readCh <-chan []byte, payload string, timeout time.Duration) error {
	if _, err := sess.Write(context.Background(), []byte(payload)); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	gotOut, err := readFullWithTimeout(master, len(payload), timeout)
	if err != nil {
		return fmt.Errorf("peer read: %w", err)
	}
	if string(gotOut) != payload {
		return fmt.Errorf("peer got %q, want %q", gotOut, payload)
	}
	reply := "reply:" + payload
	if _, err := master.Write([]byte(reply)); err != nil {
		return fmt.Errorf("peer write: %w", err)
	}
	if err := readSessionText(readCh, reply, timeout); err != nil {
		return err
	}
	return nil
}

func runVPTY(args []string) int {
	fs := flag.NewFlagSet("vpty", flag.ContinueOnError)
	timeout := fs.Duration("timeout", 15*time.Second, "overall timeout")
	restoreDelay := fs.Duration("restore-delay", 0, "extra delay before restoring the peer after the first failed attempt")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir, err := os.MkdirTemp("", "kart-vpty-*")
	if err != nil {
		fmt.Printf("VPTY temp dir error: %v\n", err)
		return 1
	}
	defer os.RemoveAll(dir)
	link := filepath.Join(dir, "ttyKART")

	master1, err := makePair(link)
	if err != nil {
		fmt.Printf("VPTY make pair 1 error: %v\n", err)
		return 1
	}
	mgr := serial.NewManager()
	conn := &linkConnector{mgr: mgr, link: link}
	sess, err := serial.NewSession(serial.SessionOptions{
		Path:          link,
		Config:        serial.DefaultConfig(),
		AutoReconnect: true,
		Connector:     conn,
	})
	if err != nil {
		_ = master1.Close()
		fmt.Printf("VPTY session error: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	t0 := time.Now()

	eventsDone := make(chan struct{})
	go func() {
		defer close(eventsDone)
		for {
			select {
			case ev := <-sess.Events():
				fmt.Printf("VPTY EVENT t=%s type=%s state=%s attempt=%d ports=%d next=%s err=%v\n",
					time.Since(t0).Round(time.Millisecond), ev.Type, ev.State, ev.Attempt, ev.PortCount,
					formatRel(ev.NextRetryAt, t0), ev.Err)
			case <-ctx.Done():
				return
			}
		}
	}()

	openStart := time.Now()
	if err := sess.Connect(ctx); err != nil {
		_ = master1.Close()
		fmt.Printf("VPTY connect error: %v\n", err)
		return 1
	}
	fmt.Printf("VPTY connected open=%s\n", time.Since(openStart).Round(time.Microsecond))

	// A single reader loop mirrors the real app: it is always blocked in
	// Session.Read while connected, so a peer hangup is observed immediately.
	readCh := make(chan []byte, 32)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			if ctx.Err() != nil {
				return
			}
			if sess.State() != serial.StateConnected {
				select {
				case <-time.After(2 * time.Millisecond):
				case <-ctx.Done():
					return
				}
				continue
			}
			buf := make([]byte, 256)
			n, rerr := sess.Read(ctx, buf)
			if n > 0 {
				select {
				case readCh <- append([]byte(nil), buf[:n]...):
				case <-ctx.Done():
					return
				}
			}
			if rerr != nil {
				if ctx.Err() != nil {
					return
				}
				// Session.Read already moved the state machine; the loop
				// waits for Connected again and resumes reads.
				fmt.Printf("VPTY READ-ERROR t=%s kind=%s err=%v state=%s\n",
					time.Since(t0).Round(time.Millisecond), serial.KindOf(rerr), rerr, sess.State())
			}
		}
	}()

	if err := vptyRoundtrip(sess, master1, readCh, "before", time.Second); err != nil {
		fmt.Printf("VPTY roundtrip-before error: %v\n", err)
		_ = sess.Disconnect(context.Background())
		_ = master1.Close()
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	fmt.Println("VPTY roundtrip-before ok")

	// DTR/RTS are unsupported on macOS PTYs; this is expected and recorded.
	if err := sess.SetDTR(ctx, true); err != nil {
		fmt.Printf("VPTY signals-on-pty kind=%s err=%v (expected unsupported; not a failure)\n", serial.KindOf(err), err)
	} else {
		fmt.Println("VPTY signals-on-pty dtr ok")
		_ = sess.SetDTR(ctx, false)
	}

	// Simulate unplug: remove the path then hang up the peer.
	_ = os.Remove(link)
	tDisc := time.Now()
	_ = master1.Close()
	detect, err := waitForState(sess, serial.StateReconnecting, 2*time.Second)
	if err != nil {
		fmt.Printf("VPTY disconnect-detect error: %v\n", err)
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	tDetect := time.Now()
	fmt.Printf("VPTY disconnect-detected=%s state=%s\n", detect.Round(time.Microsecond), sess.State())

	// First retry must occur 2 s after the disconnect and see the port missing.
	if _, err := waitForAttempts(sess, 1, 4*time.Second); err != nil {
		fmt.Printf("VPTY attempt-1 error: %v\n", err)
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	st := sess.Status()
	fmt.Printf("VPTY attempt-1-at=%s attempts=%d refresh=%s kind=%s\n",
		time.Since(tDisc).Round(time.Millisecond), st.ReconnectAttempts, st.LastError, serial.KindOf(st.LastError))
	if *restoreDelay > 0 {
		time.Sleep(*restoreDelay)
	}

	// Re-enumerate/replug at the same path with a fresh PTY peer.
	master2, err := makePair(link)
	if err != nil {
		fmt.Printf("VPTY make pair 2 error: %v\n", err)
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	fmt.Printf("VPTY peer-restored-at=%s\n", time.Since(tDisc).Round(time.Millisecond))
	recoverWait, err := waitForState(sess, serial.StateConnected, 6*time.Second)
	if err != nil {
		fmt.Printf("VPTY recovery error: %v\n", err)
		_ = master2.Close()
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	tRecovered := time.Now()
	fmt.Printf("VPTY recovered-after-restore=%s recovery-total=%s (detect=%s)\n",
		recoverWait.Round(time.Millisecond), tRecovered.Sub(tDisc).Round(time.Millisecond), tDetect.Sub(tDisc).Round(time.Microsecond))

	if err := vptyRoundtrip(sess, master2, readCh, "after", time.Second); err != nil {
		fmt.Printf("VPTY roundtrip-after error: %v\n", err)
		_ = master2.Close()
		cancel()
		<-readerDone
		<-eventsDone
		return 1
	}
	fmt.Println("VPTY roundtrip-after ok")

	cancel()
	<-readerDone
	_ = sess.Disconnect(context.Background())
	_ = master2.Close()
	<-eventsDone
	fmt.Printf("VPTY done total=%s\n", time.Since(t0).Round(time.Millisecond))
	return 0
}
