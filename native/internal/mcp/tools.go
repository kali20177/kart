package mcp

import (
	"context"
	"errors"
	"fmt"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxEchoDelay bounds the prototype's optional delay so a test client cannot
// park a handler for an arbitrary time.
const maxEchoDelay = 10 * time.Second

// errToolTimeout marks the deadline this package installs itself, as opposed
// to a deadline or cancellation inherited from the caller.
var errToolTimeout = errors.New("tool deadline exceeded")

type pingInput struct{}

type pingOutput struct {
	Pong bool   `json:"pong"`
	Note string `json:"note,omitempty"`
}

type echoInput struct {
	Text string `json:"text" jsonschema:"text echoed back unchanged"`
	// DelayMS exists only to exercise concurrency, cancellation and deadline
	// behavior in the prototype; it performs no session work.
	DelayMS int `json:"delay_ms,omitempty" jsonschema:"optional prototype-only delay in milliseconds (0-10000), used to test timeout and cancellation"`
}

type echoOutput struct {
	Text    string `json:"text"`
	DelayMS int    `json:"delay_ms,omitempty"`
}

// registerPrototypeTools registers only the two diagnostic prototype tools.
// No P1 session tool is registered here.
func (s *Server) registerPrototypeTools() {
	sdkmcp.AddTool(s.sdkServer, &sdkmcp.Tool{
		Name:        "ping",
		Description: "Prototype liveness check; returns pong. Does not touch any session.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ pingInput) (*sdkmcp.CallToolResult, pingOutput, error) {
		start := time.Now()
		out, err := s.runPing(ctx)
		s.logToolCall("ping", start, err)
		return nil, out, err
	})

	sdkmcp.AddTool(s.sdkServer, &sdkmcp.Tool{
		Name:        "echo",
		Description: "Prototype echo tool; returns the text unchanged. Optional delay_ms is test-only. Does not touch any session.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in echoInput) (*sdkmcp.CallToolResult, echoOutput, error) {
		start := time.Now()
		out, err := s.runEcho(ctx, in)
		s.logToolCall("echo", start, err)
		return nil, out, err
	})
}

func (s *Server) runPing(ctx context.Context) (pingOutput, error) {
	callCtx, cancel := s.callContext(ctx)
	defer cancel()
	if err := callCtx.Err(); err != nil {
		return pingOutput{}, s.contextError("ping", callCtx)
	}
	return pingOutput{Pong: true, Note: "kart mcp prototype"}, nil
}

func (s *Server) runEcho(ctx context.Context, in echoInput) (echoOutput, error) {
	callCtx, cancel := s.callContext(ctx)
	defer cancel()

	delay := time.Duration(in.DelayMS) * time.Millisecond
	if in.DelayMS < 0 || delay > maxEchoDelay {
		return echoOutput{}, fmt.Errorf("echo: delay_ms must be between 0 and %d", int(maxEchoDelay/time.Millisecond))
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-callCtx.Done():
			return echoOutput{}, s.contextError("echo", callCtx)
		}
	}
	if err := callCtx.Err(); err != nil {
		return echoOutput{}, s.contextError("echo", callCtx)
	}
	return echoOutput{Text: in.Text, DelayMS: in.DelayMS}, nil
}

// logToolCall records the tool name, outcome and duration. Errors are logged,
// arguments are not, so session data and credentials never enter the log.
func (s *Server) logToolCall(tool string, start time.Time, err error) {
	attrs := []any{
		"tool", tool,
		"duration", time.Since(start).Round(time.Microsecond),
	}
	if err != nil {
		attrs = append(attrs, "result", "error", "error", err.Error())
	} else {
		attrs = append(attrs, "result", "ok")
	}
	s.logger.Info("mcp tool call", attrs...)
}

// callContext bounds one tool call by ToolTimeout and ties it to server
// shutdown. The SDK detaches handler contexts from the HTTP request, so the
// server base context is attached explicitly with AfterFunc.
func (s *Server) callContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeoutCause(parent, s.opts.ToolTimeout, errToolTimeout)
	stop := context.AfterFunc(s.baseCtx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// contextError converts a canceled or expired tool context into a descriptive
// error without leaking anything about the request or the token.
func (s *Server) contextError(tool string, ctx context.Context) error {
	cause := context.Cause(ctx)
	switch {
	case errors.Is(cause, errToolTimeout):
		return fmt.Errorf("%s: tool deadline exceeded after %s", tool, s.opts.ToolTimeout)
	case s.baseCtx.Err() != nil:
		return fmt.Errorf("%s: server shutting down", tool)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%s: deadline exceeded", tool)
	default:
		return fmt.Errorf("%s: canceled", tool)
	}
}
