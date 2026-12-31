// Command proto-mcp is the M0 ticket 06 prototype: a loopback-only
// streamable HTTP MCP server built on the official Go SDK. It exposes only the
// diagnostic ping and echo tools; it never touches a KART session.
//
// The endpoint and the bearer token are printed once to stdout because a local
// operator needs them to configure a client. Server logs go to stderr and
// never contain the token.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/kali20177/kart/native/internal/mcp"
)

func main() {
	port := flag.Int("port", 0, "loopback TCP port; 0 lets the OS assign one (P1 will use a fixed configured port)")
	token := flag.String("token", "", "static Bearer token; empty generates a 24-byte random token for this run only")
	toolTimeout := flag.Duration("tool-timeout", mcp.DefaultToolTimeout, "deadline for a single prototype tool call")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srv, err := mcp.New(mcp.Options{Port: *port, Token: *token, ToolTimeout: *toolTimeout, Logger: logger})
	if err != nil {
		logger.Error("proto-mcp: invalid options", "error", err.Error())
		os.Exit(2)
	}
	if err := srv.Start(); err != nil {
		logger.Error("proto-mcp: start failed", "error", err.Error())
		os.Exit(1)
	}

	// Operator-facing configuration on stdout, not the log stream. This is the
	// only place the token is ever written.
	fmt.Printf("KART MCP prototype (server %s, official Go SDK %s)\n", mcp.ServerVersion, sdkVersion())
	fmt.Printf("Endpoint: %s\n", srv.URL())
	fmt.Printf("Authorization: Bearer %s\n", srv.Token())
	fmt.Println("Tools: ping, echo (prototype only; no session access)")
	fmt.Println("Press Ctrl-C to stop.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("proto-mcp: shutdown", "error", err.Error())
		os.Exit(1)
	}
}

// sdkVersion reads the MCP SDK version actually linked into this binary.
func sdkVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/modelcontextprotocol/go-sdk" {
				return dep.Version
			}
		}
	}
	return "unknown"
}
