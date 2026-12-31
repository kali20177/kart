package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kali20177/kart/native/internal/mcp"
)

func TestEchoRoundTripAndArgumentValidation(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	session := connectClient(t, srv.URL(), testToken)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	call := func(args map[string]any) *sdkmcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "echo", Arguments: args})
		if err != nil {
			t.Fatalf("CallTool echo %v: %v", args, err)
		}
		return res
	}
	textOf := func(res *sdkmcp.CallToolResult) echoResult {
		t.Helper()
		var out echoResult
		if err := json.Unmarshal([]byte(contentText(res)), &out); err != nil {
			t.Fatalf("echo content %q is not JSON: %v", contentText(res), err)
		}
		return out
	}

	// Plain echo (no delay parameter).
	res := call(map[string]any{"text": "hello 世界"})
	if res.IsError {
		t.Fatalf("echo returned error: %s", contentText(res))
	}
	if got := textOf(res); got.Text != "hello 世界" || got.DelayMS != 0 {
		t.Fatalf("echo result = %+v", got)
	}

	// With the prototype-only delay, the call still echoes and waits.
	start := time.Now()
	res = call(map[string]any{"text": "delayed", "delay_ms": 30})
	if res.IsError {
		t.Fatalf("delayed echo returned error: %s", contentText(res))
	}
	if elapsed := time.Since(start); elapsed < 25*time.Millisecond {
		t.Errorf("delayed echo returned after %s, want >= 25ms", elapsed)
	}
	if got := textOf(res); got.Text != "delayed" || got.DelayMS != 30 {
		t.Fatalf("delayed echo result = %+v", got)
	}

	// Delay bounds are validated by the handler and reported as tool errors.
	for _, delay := range []int{-1, 10001} {
		res = call(map[string]any{"text": "x", "delay_ms": delay})
		if !res.IsError || !strings.Contains(contentText(res), "delay_ms") {
			t.Errorf("delay_ms=%d: isError=%v text=%q, want a delay_ms tool error", delay, res.IsError, contentText(res))
		}
	}

	// SDK schema validation reports a tool error for a missing required field
	// or a wrongly typed one.
	res = call(map[string]any{})
	if !res.IsError {
		t.Errorf("missing text: isError=false, want true; content=%s", contentText(res))
	}
	res = call(map[string]any{"text": 12})
	if !res.IsError {
		t.Errorf("non-string text: isError=false, want true; content=%s", contentText(res))
	}
}

type echoResult struct {
	Text    string `json:"text"`
	DelayMS int    `json:"delay_ms"`
}

func TestToolDeadlineReturnsToolError(t *testing.T) {
	srv, logs := startServer(t, mcp.Options{Token: testToken, ToolTimeout: 150 * time.Millisecond})
	session := connectClient(t, srv.URL(), testToken)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "echo",
		Arguments: map[string]any{"text": "slow", "delay_ms": 1000},
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatalf("slow echo was not a tool error: %s", contentText(res))
	}
	if elapsed > 900*time.Millisecond {
		t.Errorf("tool deadline took %s, want it bounded near 150ms", elapsed)
	}
	text := contentText(res)
	if !strings.Contains(text, "tool deadline exceeded after 150ms") {
		t.Errorf("deadline error text = %q, want to mention the 150ms tool deadline", text)
	}
	waitForLog(t, logs.String, "tool=echo")
	if got := logs.String(); !strings.Contains(got, `result=error`) || !strings.Contains(got, "tool deadline exceeded after 150ms") {
		t.Errorf("tool timeout log missing; logs:\n%s", got)
	}

	// The session remains usable after a timed-out call.
	if res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}}); err != nil || res.IsError {
		t.Fatalf("ping after timeout: err=%v result=%+v", err, res)
	}
}

func TestClientCancellationStopsTool(t *testing.T) {
	srv, logs := startServer(t, mcp.Options{Token: testToken, ToolTimeout: 5 * time.Second})
	session := connectClient(t, srv.URL(), testToken)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "echo",
		Arguments: map[string]any{"text": "will be canceled", "delay_ms": 3000},
	})
	if err == nil {
		t.Fatal("CallTool with a 100ms deadline unexpectedly succeeded")
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Errorf("canceled CallTool returned after %s", elapsed)
	}

	got := waitForLog(t, logs.String, "tool=echo")
	if !strings.Contains(got, "result=error") {
		t.Errorf("canceled tool call was not logged as an error result; logs:\n%s", got)
	}
	if strings.Contains(got, "tool deadline exceeded") {
		t.Errorf("client cancellation was misreported as the server tool deadline; logs:\n%s", got)
	}
	if !strings.Contains(got, "canceled") && !strings.Contains(got, "deadline exceeded") {
		t.Errorf("canceled tool log has no cancellation reason; logs:\n%s", got)
	}
	t.Logf("client-canceled tool log: %s", lastLine(got, "mcp tool call"))

	// The session remains usable after the cancellation.
	okCtx, okCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer okCancel()
	res, err := session.CallTool(okCtx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("ping after cancellation: %v", err)
	}
	if res.IsError {
		t.Fatalf("ping after cancellation returned tool error: %s", contentText(res))
	}
}

func TestConcurrentToolCallsOnMultipleSessions(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken, ToolTimeout: 10 * time.Second})

	const (
		sessions = 3
		calls    = 12
	)
	clients := make([]*sdkmcp.ClientSession, 0, sessions)
	for i := 0; i < sessions; i++ {
		clients = append(clients, connectClient(t, srv.URL(), testToken))
	}

	errs := make(chan error, sessions*calls)
	var wg sync.WaitGroup
	for si, session := range clients {
		for ci := 0; ci < calls; ci++ {
			wg.Add(1)
			go func(si, ci int, session *sdkmcp.ClientSession) {
				defer wg.Done()
				want := fmt.Sprintf("session-%d-call-%d", si, ci)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if ci%3 == 0 {
					res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}})
					if err != nil {
						errs <- fmt.Errorf("%s ping: %w", want, err)
						return
					}
					if res.IsError || !strings.Contains(contentText(res), `"pong":true`) {
						errs <- fmt.Errorf("%s ping unexpected result: %s", want, contentText(res))
					}
					return
				}
				res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
					Name:      "echo",
					Arguments: map[string]any{"text": want, "delay_ms": 15},
				})
				if err != nil {
					errs <- fmt.Errorf("%s echo: %w", want, err)
					return
				}
				if res.IsError {
					errs <- fmt.Errorf("%s echo tool error: %s", want, contentText(res))
					return
				}
				var out echoResult
				if err := json.Unmarshal([]byte(contentText(res)), &out); err != nil {
					errs <- fmt.Errorf("%s echo content %q: %w", want, contentText(res), err)
					return
				}
				if out.Text != want {
					errs <- fmt.Errorf("%s echoed %q", want, out.Text)
				}
			}(si, ci, session)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
