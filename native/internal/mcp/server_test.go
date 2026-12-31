package mcp_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kali20177/kart/native/internal/mcp"
)

// safeBuffer collects server logs from concurrent handlers.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startServer starts a prototype server on a system-assigned loopback port.
func startServer(t *testing.T, opts mcp.Options) (*mcp.Server, *safeBuffer) {
	t.Helper()
	logs := &safeBuffer{}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	srv, err := mcp.New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			buf := make([]byte, 1<<20)
			n := runtime.Stack(buf, true)
			t.Errorf("Shutdown: %v\nlogs:\n%s\nstacks:\n%s", err, logs.String(), buf[:n])
		}
	})
	return srv, logs
}

// authTransport injects the Bearer token into every SDK client request
// (POST, standalone GET SSE stream and DELETE).
type authTransport struct {
	token string
	base  http.RoundTripper
}

func (a *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+a.token)
	base := a.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

// connectClient opens a real streamable HTTP MCP session using the official
// SDK client and the given bearer token.
func connectClient(t *testing.T, url, token string) *sdkmcp.ClientSession {
	t.Helper()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "kart-mcp-test", Version: "0.0.1"}, nil)
	httpTransport := &http.Transport{}
	transport := &sdkmcp.StreamableClientTransport{
		Endpoint:   url,
		HTTPClient: &http.Client{Transport: &authTransport{token: token, base: httpTransport}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		httpTransport.CloseIdleConnections()
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		httpTransport.CloseIdleConnections()
	})
	return session
}

func contentText(res *sdkmcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*sdkmcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestPingViaOfficialClient(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Port: 0})

	host, port, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		t.Fatalf("Addr %q: %v", srv.Addr(), err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("host = %q, want 127.0.0.1", host)
	}
	if port == "0" || port == "" {
		t.Fatalf("port = %q, want a concrete assigned port", port)
	}
	if want := "http://127.0.0.1:" + port + "/mcp"; srv.URL() != want {
		t.Fatalf("URL() = %q, want %q", srv.URL(), want)
	}

	token := srv.Token()
	if len(token) != 32 {
		t.Fatalf("generated token length = %d, want 32", len(token))
	}
	if _, err := base64.RawURLEncoding.DecodeString(token); err != nil {
		t.Fatalf("generated token %q is not base64url: %v", token, err)
	}

	session := connectClient(t, srv.URL(), token)

	init := session.InitializeResult()
	if init == nil || init.ServerInfo == nil {
		t.Fatal("InitializeResult has no ServerInfo")
	}
	if init.ServerInfo.Name != "kart-mcp-prototype" {
		t.Fatalf("server name = %q, want kart-mcp-prototype", init.ServerInfo.Name)
	}
	if init.ProtocolVersion != "2025-11-25" {
		t.Fatalf("negotiated protocol = %q, want 2025-11-25 (newest legacy version for a stateful handler)", init.ProtocolVersion)
	}
	if init.Capabilities == nil || init.Capabilities.Tools == nil {
		t.Fatalf("server capabilities do not advertise tools: %+v", init.Capabilities)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"ping", "echo"} {
		if !names[want] {
			t.Errorf("ListTools missing %q; got %v", want, names)
		}
	}
	// The prototype must not expose P1 session tools.
	for _, forbidden := range []string{"send_bytes", "send_string", "connect_serial", "get_recent_messages", "clear_messages"} {
		if names[forbidden] {
			t.Errorf("prototype unexpectedly exposes session tool %q", forbidden)
		}
	}

	res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "ping", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("CallTool ping: %v", err)
	}
	if res.IsError {
		t.Fatalf("ping returned tool error: %s", contentText(res))
	}
	if got := contentText(res); !strings.Contains(got, "pong") {
		t.Fatalf("ping text = %q, want to contain pong", got)
	}
	var structured map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &structured); err != nil {
		t.Fatalf("ping text is not JSON: %v", err)
	}
	if structured["pong"] != true {
		t.Fatalf("structured pong = %v, want true", structured["pong"])
	}
}

var _ = io.Discard
