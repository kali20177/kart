package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// redactString replaces every occurrence of secret in s with "[redacted]".
func redactString(s, secret string) string {
	if secret == "" || !strings.Contains(s, secret) {
		return s
	}
	return strings.ReplaceAll(s, secret, "[redacted]")
}

// redactHandler wraps a slog.Handler and strips the bearer token from every
// message and attribute before it reaches the sink. KART's own log records
// never include the token; this wrapper is defense in depth for SDK and
// net/http internal logging.
type redactHandler struct {
	next   slog.Handler
	secret string
}

func newRedactHandler(next slog.Handler, secret string) slog.Handler {
	if secret == "" {
		return next
	}
	return &redactHandler{next: next, secret: secret}
}

func (h *redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, redactString(r.Message, h.secret), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(h.redactAttr(a))
		return true
	})
	return h.next.Handle(ctx, nr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		redacted[i] = h.redactAttr(a)
	}
	return &redactHandler{next: h.next.WithAttrs(redacted), secret: h.secret}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{next: h.next.WithGroup(name), secret: h.secret}
}

func (h *redactHandler) redactAttr(a slog.Attr) slog.Attr {
	a.Value = a.Value.Resolve()
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(redactString(a.Value.String(), h.secret))
	case slog.KindGroup:
		attrs := a.Value.Group()
		redacted := make([]slog.Attr, len(attrs))
		for i, ga := range attrs {
			redacted[i] = h.redactAttr(ga)
		}
		a.Value = slog.GroupValue(redacted...)
	case slog.KindAny:
		// Arbitrary values can stringify to the token; only replace when the
		// rendered form actually contains it.
		if rendered := fmt.Sprint(a.Value.Any()); strings.Contains(rendered, h.secret) {
			a.Value = slog.StringValue(redactString(rendered, h.secret))
		}
	}
	return a
}
