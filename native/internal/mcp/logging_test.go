package mcp_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kali20177/kart/native/internal/mcp"
)

func waitForLog(t *testing.T, logs func() string, substr string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := logs()
		if strings.Contains(got, substr) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for log %q; logs:\n%s", substr, got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLogsIncludeToolAndRequestMetadataWithoutToken(t *testing.T) {
	const secret = "super-secret-kart-token-9f3a7c"
	srv, logs := startServer(t, mcp.Options{
		Token:       secret,
		ToolTimeout: 120 * time.Millisecond,
	})
	session := connectClient(t, srv.URL(), secret)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}}); err != nil {
		t.Fatalf("ping: %v", err)
	}
	if _, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "echo", Arguments: map[string]any{"text": "hi", "delay_ms": 5}}); err != nil {
		t.Fatalf("echo: %v", err)
	}
	// Tool-level timeout is logged as an error result.
	res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "echo", Arguments: map[string]any{"text": "slow", "delay_ms": 1000}})
	if err != nil {
		t.Fatalf("slow echo should return a tool result, not a protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("slow echo was not a tool error: %s", contentText(res))
	}
	// Auth rejection also logs without credentials.
	resp := doRaw(t, http.MethodOptions, srv.URL(), "", nil)
	if resp.Status != http.StatusUnauthorized {
		t.Fatalf("unauthorized OPTIONS status = %d", resp.Status)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("session.Close: %v", err)
	}

	waitForLog(t, logs.String, `status=401`)
	waitForLog(t, logs.String, "status=204") // DELETE from session.Close
	got := logs.String()

	for _, want := range []string{
		`msg="mcp http request"`,
		"method=POST",
		"path=/mcp",
		"status=200",
		"status=204", // DELETE from session.Close
		"status=401",
		`msg="mcp tool call"`,
		"tool=ping",
		"tool=echo",
		"result=ok",
		"result=error",
		"duration=",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("logs missing %q; logs:\n%s", want, got)
		}
	}
	for _, forbidden := range []string{secret, "Bearer", "Authorization", "secret"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("logs contain forbidden %q; logs:\n%s", forbidden, got)
		}
	}
}
