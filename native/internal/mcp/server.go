// Package mcp is the M0 ticket 06 prototype of KART's inbound MCP server.
//
// It verifies that the official Go SDK (github.com/modelcontextprotocol/go-sdk)
// can serve the streamable HTTP transport on the loopback interface, be
// discovered by a real MCP client, and execute a prototype tool. It does not
// expose any session capability: the only tools are the diagnostic ping and
// echo, and the P1 tool set is deliberately not registered yet.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// ServerName is the MCP implementation name reported during initialize.
	ServerName = "kart-mcp-prototype"
	// ServerVersion is the prototype version reported during initialize.
	ServerVersion = "0.0.1"

	// TokenBytes is the entropy of a generated token: 24 bytes encode to 32
	// base64url characters, matching the P1 rule.
	TokenBytes = 24

	// DefaultToolTimeout bounds a single prototype tool call, mirroring the
	// old renderer bridge's 15 second limit.
	DefaultToolTimeout = 15 * time.Second
	// DefaultSessionTimeout closes MCP sessions that receive no HTTP request
	// for this long.
	DefaultSessionTimeout = 30 * time.Minute

	// DefaultMaxRequestBodyBytes caps one HTTP request body. The SDK default is
	// 4 MiB; the prototype uses a smaller 1 MiB ceiling.
	DefaultMaxRequestBodyBytes = 1 << 20
	// DefaultReadHeaderTimeout bounds reading request headers.
	DefaultReadHeaderTimeout = 5 * time.Second
	// DefaultReadTimeout bounds reading the entire request including body.
	DefaultReadTimeout = 15 * time.Second
	// DefaultIdleTimeout bounds keep-alive connections sitting idle.
	DefaultIdleTimeout = 60 * time.Second
	// DefaultMaxHeaderBytes caps request header size.
	DefaultMaxHeaderBytes = 64 << 10
)

// Options configures the prototype server. The zero value is usable: a random
// token, a system-assigned loopback port and no log output.
type Options struct {
	// Port is the loopback TCP port. 0 lets the OS assign one; any other value
	// is used verbatim and a busy port makes Start fail (never silently
	// rebound to another port).
	Port int
	// Token is the static Bearer token. Empty means a fresh 24-byte random
	// base64url token is generated for this server and never persisted.
	Token string
	// ToolTimeout bounds each tool call. Zero selects DefaultToolTimeout.
	ToolTimeout time.Duration
	// ReadHeaderTimeout, ReadTimeout, IdleTimeout and MaxHeaderBytes bound the
	// HTTP server. Zero selects the Default* constants; tests use shorter
	// values to exercise slow-client rejection.
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	// Logger receives request and tool call records. It never receives the
	// token or Authorization header; a redacting wrapper additionally strips
	// the token from any message an inner handler might emit.
	Logger *slog.Logger
}

// Server is a loopback-only streamable HTTP MCP prototype server.
type Server struct {
	opts      Options
	token     string
	tokenHash [32]byte
	logger    *slog.Logger

	mu           sync.Mutex
	sdkServer    *sdkmcp.Server
	httpServer   *http.Server
	listener     net.Listener
	started      bool
	shutdownDone chan struct{}
	shutdownErr  error
	serveDone    chan struct{}

	baseCtx    context.Context
	cancelBase context.CancelFunc

	// conns tracks accepted HTTP connections so Shutdown can close fresh
	// StateNew connections that would otherwise keep http.Server.Shutdown
	// waiting for its 5 second StateNew grace period.
	connsMu sync.Mutex
	conns   map[net.Conn]http.ConnState
}

// New validates options and builds the server without opening a socket.
func New(opts Options) (*Server, error) {
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, fmt.Errorf("mcp: invalid port %d", opts.Port)
	}
	token := strings.TrimSpace(opts.Token)
	if token == "" {
		buf := make([]byte, TokenBytes)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("mcp: generate token: %w", err)
		}
		token = base64.RawURLEncoding.EncodeToString(buf)
	}
	if strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("mcp: token must not contain whitespace")
	}
	if opts.ToolTimeout <= 0 {
		opts.ToolTimeout = DefaultToolTimeout
	}
	if opts.ReadHeaderTimeout <= 0 {
		opts.ReadHeaderTimeout = DefaultReadHeaderTimeout
	}
	if opts.ReadTimeout <= 0 {
		opts.ReadTimeout = DefaultReadTimeout
	}
	if opts.IdleTimeout <= 0 {
		opts.IdleTimeout = DefaultIdleTimeout
	}
	if opts.MaxHeaderBytes <= 0 {
		opts.MaxHeaderBytes = DefaultMaxHeaderBytes
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	s := &Server{
		opts:   opts,
		token:  token,
		logger: slog.New(newRedactHandler(opts.Logger.Handler(), token)),
	}
	s.tokenHash = tokenHash(token)
	s.build()
	return s, nil
}

// build wires the SDK server, prototype tools and HTTP handler.
func (s *Server) build() {
	s.sdkServer = sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    ServerName,
		Version: ServerVersion,
	}, &sdkmcp.ServerOptions{
		Capabilities: &sdkmcp.ServerCapabilities{},
	})
	s.registerPrototypeTools()

	streamable := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return s.sdkServer
	}, &sdkmcp.StreamableHTTPOptions{
		Logger:              s.logger,
		SessionTimeout:      DefaultSessionTimeout,
		MaxRequestBodyBytes: DefaultMaxRequestBodyBytes,
	})

	mux := http.NewServeMux()
	mux.Handle("/mcp", s.mcpRoute(streamable))
	// Browser cross-origin requests are refused even with a valid token; MCP
	// clients are not browsers and do not send an Origin header.
	handler := http.NewCrossOriginProtection().Handler(mux)
	s.httpServer = &http.Server{
		Handler:           s.withRequestLog(s.withAuth(handler)),
		ReadHeaderTimeout: s.opts.ReadHeaderTimeout,
		ReadTimeout:       s.opts.ReadTimeout,
		IdleTimeout:       s.opts.IdleTimeout,
		MaxHeaderBytes:    s.opts.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelWarn),
	}
	s.conns = make(map[net.Conn]http.ConnState)
	s.httpServer.ConnState = func(c net.Conn, st http.ConnState) {
		s.connsMu.Lock()
		if st == http.StateClosed || st == http.StateHijacked {
			delete(s.conns, c)
		} else {
			s.conns[c] = st
		}
		s.connsMu.Unlock()
	}
	s.baseCtx, s.cancelBase = context.WithCancel(context.Background())
}

// mcpRoute handles the /mcp path: OPTIONS explicitly, GET/POST/DELETE through
// the SDK streamable handler, everything else 405 with an Allow header.
func (s *Server) mcpRoute(streamable http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodOptions:
			w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet, http.MethodPost, http.MethodDelete:
			streamable.ServeHTTP(w, r)
		default:
			w.Header().Set("Allow", "GET, POST, DELETE, OPTIONS")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	})
}

// Start listens on 127.0.0.1 and serves HTTP in a background goroutine.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return errors.New("mcp: server already started")
	}
	if s.shutdownDone != nil {
		return errors.New("mcp: server already stopped")
	}

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(s.opts.Port))
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("mcp: listen on %s: %w", addr, err)
	}
	if tcp, ok := ln.Addr().(*net.TCPAddr); !ok || !tcp.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		_ = ln.Close()
		return fmt.Errorf("mcp: listener bound to %v instead of 127.0.0.1", ln.Addr())
	}

	s.listener = ln
	s.httpServer.Addr = ln.Addr().String()
	s.serveDone = make(chan struct{})
	s.started = true
	s.logger.Info("mcp prototype server started",
		"addr", ln.Addr().String(),
		"path", "/mcp")

	go func() {
		defer close(s.serveDone)
		err := s.httpServer.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error("mcp http server stopped unexpectedly", "error", err.Error())
		}
	}()
	return nil
}

// Addr returns the actual listening address ("127.0.0.1:port"), or "" before
// Start and once Shutdown has begun.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil || s.shutdownDone != nil {
		return ""
	}
	return s.listener.Addr().String()
}

// URL returns the streamable HTTP endpoint, or "" before Start and once
// Shutdown has begun.
func (s *Server) URL() string {
	if addr := s.Addr(); addr != "" {
		return "http://" + addr + "/mcp"
	}
	return ""
}

// Token returns the active Bearer token. Callers display it to the local user;
// it must never be written to logs.
func (s *Server) Token() string { return s.token }

// Shutdown stops accepting new connections, cancels in-flight tool work,
// closes every MCP session (ending standalone SSE streams) and releases the
// listening port. It is idempotent and safe to call concurrently; a second
// call waits for the first and returns its result. The context bounds the
// graceful phase; when it expires the HTTP server is force-closed so the port
// is always released.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.shutdownDone != nil {
		done := s.shutdownDone
		s.mu.Unlock()
		select {
		case <-done:
			s.mu.Lock()
			err := s.shutdownErr
			s.mu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if !s.started {
		// Shutting down a server that never started is a no-op, but it is
		// final: a later Start must not use a canceled base context.
		s.cancelBase()
		stopped := make(chan struct{})
		close(stopped)
		s.shutdownDone = stopped
		s.mu.Unlock()
		return nil
	}
	done := make(chan struct{})
	s.shutdownDone = done
	httpSrv := s.httpServer
	sdkSrv := s.sdkServer
	cancel := s.cancelBase
	s.mu.Unlock()

	var err error
	defer func() {
		s.mu.Lock()
		s.shutdownErr = err
		close(done)
		s.mu.Unlock()
	}()

	// Cancel tool contexts first so in-flight handlers stop and session Close
	// does not wait for their full deadline.
	cancel()

	// Close MCP sessions so standalone SSE GET streams end before
	// http.Server.Shutdown waits for active handlers.
	closeSessions(sdkSrv, ctx)

	// Shutdown closes the listener immediately, then waits for active
	// connections to become idle. GET streams are ended by closing sessions
	// above. Idle connections are closed by Shutdown, but a fresh StateNew
	// connection (the SDK client may dial one while closing) makes Shutdown
	// wait out its 5 second grace period; close those empty connections
	// ourselves while Shutdown runs. Anything still stuck when ctx expires is
	// force-closed so the port is always released.
	shutdownCh := make(chan error, 1)
	go func() { shutdownCh <- httpSrv.Shutdown(ctx) }()
	reap := time.NewTicker(2 * time.Millisecond)
	defer reap.Stop()
wait:
	for {
		select {
		case err = <-shutdownCh:
			break wait
		case <-ctx.Done():
			_ = httpSrv.Close()
			err = <-shutdownCh
			if err == nil {
				err = ctx.Err()
			}
			break wait
		case <-reap.C:
			s.closeNewConns()
		}
	}
	<-s.serveDone

	// A session created concurrently with the start of shutdown may have
	// missed the first pass; close anything left now that the listener is gone.
	closeSessions(sdkSrv, ctx)
	s.logger.Info("mcp prototype server stopped", "addr", httpSrv.Addr)
	return err
}

// closeNewConns closes connections that have not sent a request yet. They
// carry no in-flight work and, left open, delay http.Server.Shutdown.
func (s *Server) closeNewConns() {
	s.connsMu.Lock()
	var fresh []net.Conn
	for c, st := range s.conns {
		if st == http.StateNew {
			fresh = append(fresh, c)
		}
	}
	s.connsMu.Unlock()
	for _, c := range fresh {
		_ = c.Close()
	}
}

// closeSessions closes every MCP session known to srv and waits until done or
// ctx expires. Sessions are snapshotted by the SDK before closing.
func closeSessions(srv *sdkmcp.Server, ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for session := range srv.Sessions() {
			wg.Add(1)
			go func(session *sdkmcp.ServerSession) {
				defer wg.Done()
				_ = session.Close()
			}(session)
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// ActiveSessions reports how many MCP sessions the SDK currently tracks. It is
// a diagnostic seam for lifecycle tests and the future settings status view.
func (s *Server) ActiveSessions() int {
	n := 0
	for range s.sdkServer.Sessions() {
		n++
	}
	return n
}
