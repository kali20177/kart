package mcp_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kali20177/kart/native/internal/mcp"
)

func waitForGoroutines(t *testing.T, max int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		runtime.GC()
		if n := runtime.NumGoroutine(); n <= max {
			return
		}
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<20)
			n := runtime.Stack(buf, true)
			t.Fatalf("goroutine count stayed above %d; stacks:\n%s", max, buf[:n])
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStartFailsOnBusyPortThenRetrySucceeds(t *testing.T) {
	blocker, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	port := blocker.Addr().(*net.TCPAddr).Port
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	srv, err := mcp.New(mcp.Options{Port: port, Token: testToken})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if srv.Addr() != "" || srv.URL() != "" {
		t.Fatalf("address before Start = %q / %q, want empty", srv.Addr(), srv.URL())
	}
	err = srv.Start()
	if err == nil {
		t.Fatal("Start on a busy port succeeded; want a visible failure")
	}
	if !strings.Contains(err.Error(), addr) {
		t.Errorf("busy-port error = %q, want it to name %s", err, addr)
	}
	if srv.Addr() != "" {
		t.Errorf("Addr after failed Start = %q, want empty", srv.Addr())
	}
	// Free the port and retry on the same Server instance (the P1 "retry
	// start from settings" behavior).
	if err := blocker.Close(); err != nil {
		t.Fatalf("close blocker: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start retry: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	if srv.Addr() != addr {
		t.Fatalf("Addr after retry = %q, want %q (no silent port change)", srv.Addr(), addr)
	}
	oldURL := srv.URL()
	if err := srv.Start(); err == nil {
		t.Error("second Start on a running server succeeded; want an error")
	}

	session := connectClient(t, srv.URL(), testToken)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}}); err != nil || res.IsError {
		t.Fatalf("ping on retried server: err=%v result=%+v", err, res)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("session.Close: %v", err)
	}

	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if srv.Addr() != "" || srv.URL() != "" {
		t.Errorf("Addr/URL after Shutdown = %q / %q, want empty", srv.Addr(), srv.URL())
	}
	// Port is free again after shutdown.
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("port %s not released after Shutdown: %v", addr, err)
	}
	_ = ln.Close()
	// And nothing is accepting requests on the old URL.
	client := &http.Client{Timeout: 500 * time.Millisecond}
	if resp, err := client.Get(oldURL); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("old URL %s still answered with %d after Shutdown", oldURL, resp.StatusCode)
	}
	// Shutdown is idempotent and a stopped server refuses to start again.
	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("second Shutdown: %v", err)
	}
	if err := srv.Start(); err == nil {
		t.Error("Start after Shutdown succeeded; want an error")
	}
}

func TestShutdownReleasesPortAndNoGoroutineLeak(t *testing.T) {
	baseline := runtime.NumGoroutine()

	srv, logs := startServer(t, mcp.Options{Token: testToken})
	addr := srv.Addr()
	session := connectClient(t, srv.URL(), testToken)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}}); err != nil || res.IsError {
		t.Fatalf("ping: err=%v result=%+v", err, res)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("session.Close: %v", err)
	}
	// The DELETE that closed the session and ended its standalone SSE stream
	// must have been fully handled before Shutdown is judged.
	waitForLog(t, logs.String, "method=DELETE")

	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("port %s not released: %v", addr, err)
	}
	_ = ln.Close()
	waitForGoroutines(t, baseline+1)
}

func TestShutdownWithInFlightToolAndConnectedClient(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken, ToolTimeout: 15 * time.Second})
	addr := srv.Addr()
	session := connectClient(t, srv.URL(), testToken)

	callCtx, callCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer callCancel()
	callDone := make(chan error, 1)
	go func() {
		_, err := session.CallTool(callCtx, &sdkmcp.CallToolParams{
			Name:      "echo",
			Arguments: map[string]any{"text": "in flight", "delay_ms": 5000},
		})
		callDone <- err
	}()
	time.Sleep(150 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown with in-flight tool and open SSE client: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed > 1500*time.Millisecond {
		t.Errorf("Shutdown took %s, want the in-flight tool canceled promptly", elapsed)
	}
	select {
	case err := <-callDone:
		if err == nil {
			t.Error("in-flight CallTool succeeded after Shutdown; want an error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight CallTool did not return after Shutdown")
	}

	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("port %s not released: %v", addr, err)
	}
	_ = ln.Close()
}

func TestShutdownIsIdempotentAndConcurrent(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	// Two concurrent Shutdown calls both observe success.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- srv.Shutdown(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Shutdown: %v", err)
		}
	}
	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown after Shutdown: %v", err)
	}

	// A never-started server shuts down as a no-op.
	unstarted, err := mcp.New(mcp.Options{Token: testToken})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := unstarted.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown of never-started server: %v", err)
	}
}

func TestListenerNotReachableOnNonLoopbackInterface(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	_, port, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		t.Fatalf("Addr: %v", err)
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Skipf("cannot list interfaces: %v", err)
	}
	var target string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
				continue
			}
			target = ipNet.IP.String()
			break
		}
		if target != "" {
			break
		}
	}
	if target == "" {
		t.Skip("no non-loopback IPv4 interface available to probe")
	}
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort(target, port), 500*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		t.Fatalf("server is reachable via non-loopback %s:%s; it must bind 127.0.0.1 only", target, port)
	}
}

func TestSlowHeaderAndOversizedHeaderRejected(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{
		Token:             testToken,
		ReadHeaderTimeout: 150 * time.Millisecond,
		ReadTimeout:       2 * time.Second,
		MaxHeaderBytes:    2048,
	})

	// A TCP client that sends a partial header line must be disconnected by
	// ReadHeaderTimeout.
	conn, err := net.DialTimeout("tcp4", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	partial := "POST /mcp HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: Bearer " + testToken + "\r\n"
	if _, err := conn.Write([]byte(partial)); err != nil {
		t.Fatalf("write partial header: %v", err)
	}
	start := time.Now()
	data, err := io.ReadAll(conn)
	elapsed := time.Since(start)
	t.Logf("slow-header connection ended after %s: readErr=%v response=%q", elapsed, err, data)
	if elapsed > 1500*time.Millisecond {
		t.Errorf("slow-header connection closed after %s, want near the 150ms ReadHeaderTimeout", elapsed)
	}

	// Headers over MaxHeaderBytes (+ net/http's 4 KiB slack) get Go's 431 response.
	resp := doRaw(t, http.MethodOptions, srv.URL(), "", map[string]string{
		"Authorization": "Bearer " + testToken,
		"X-Pad":         strings.Repeat("a", 16<<10),
	})
	if resp.Status != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("oversized header: status = %d, want 431; body=%q", resp.Status, resp.Body)
	}
}

func TestRawClientDisconnectMidCall(t *testing.T) {
	srv, logs := startServer(t, mcp.Options{Token: testToken, ToolTimeout: 10 * time.Second})
	sid, _ := rawInitializeSession(t, srv.URL(), testToken)

	// Start a slow tool call over plain HTTP, then abort the HTTP request so
	// the TCP connection is closed mid-call.
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL(),
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"disconnect","delay_ms":300}}}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range sessionHeaders(sid, testToken, "2025-11-25") {
		req.Header.Set(k, v)
	}
	doErr := make(chan error, 1)
	go func() {
		resp, err := (&http.Client{}).Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		doErr <- err
	}()
	time.Sleep(60 * time.Millisecond)
	cancel()
	select {
	case err := <-doErr:
		if err == nil {
			t.Error("aborted raw request returned no error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("aborted raw request did not return")
	}

	// The legacy stateful streamable handler does not observe a raw HTTP
	// disconnect; record what actually happens: the tool call runs to
	// completion and is logged. Either way it must finish (no stuck handler).
	got := waitForLog(t, logs.String, "tool=echo")
	t.Logf("raw disconnect outcome log: %s", lastLine(got, "mcp tool call"))

	// The session still works after the aborted call.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	req2, err := http.NewRequestWithContext(ctx2, http.MethodPost, srv.URL(),
		strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ping","arguments":{}}}`))
	if err != nil {
		t.Fatalf("new ping request: %v", err)
	}
	for k, v := range sessionHeaders(sid, testToken, "2025-11-25") {
		req2.Header.Set(k, v)
	}
	resp2, err := (&http.Client{}).Do(req2)
	if err != nil {
		t.Fatalf("ping after disconnect: %v", err)
	}
	body, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(body), `"pong":true`) {
		t.Fatalf("ping after disconnect: status=%d body=%q", resp2.StatusCode, body)
	}
}

func lastLine(logs, substr string) string {
	var last string
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, substr) {
			last = line
		}
	}
	return last
}

func TestActiveSessionsCloseCleanly(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	if got := srv.ActiveSessions(); got != 0 {
		t.Fatalf("sessions after start = %d, want 0", got)
	}
	first := connectClient(t, srv.URL(), testToken)
	second := connectClient(t, srv.URL(), testToken)
	if got := srv.ActiveSessions(); got != 2 {
		t.Fatalf("sessions after two connects = %d, want 2", got)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first.Close: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for srv.ActiveSessions() != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("sessions after first.Close = %d, want 1", srv.ActiveSessions())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second.Close: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for srv.ActiveSessions() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("sessions after second.Close = %d, want 0", srv.ActiveSessions())
		}
		time.Sleep(5 * time.Millisecond)
	}

	// A session left open when Shutdown starts is closed as part of shutdown.
	leftover := connectClient(t, srv.URL(), testToken)
	_ = leftover
	if got := srv.ActiveSessions(); got != 1 {
		t.Fatalf("sessions after reconnect = %d, want 1", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := srv.ActiveSessions(); got != 0 {
		t.Errorf("sessions after Shutdown = %d, want 0", got)
	}
}
