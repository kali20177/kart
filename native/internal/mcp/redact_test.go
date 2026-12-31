package mcp

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactHandlerStripsTokenFromMessagesAndAttrs(t *testing.T) {
	const secret = "tok-0123456789abcdefghijklmnopqrstuv"
	var buf bytes.Buffer
	logger := slog.New(newRedactHandler(slog.NewTextHandler(&buf, nil), secret))
	logger.With("fixed", secret).Info("message leaks "+secret,
		"attr", "bearer "+secret,
		slog.Group("grp", "inner", secret, "safe", "kept"),
	)
	out := buf.String()
	if strings.Contains(out, secret) {
		t.Fatalf("redacted log still contains the token: %s", out)
	}
	if strings.Count(out, "[redacted]") < 4 {
		t.Fatalf("expected the token replaced in message, fixed attr, attr and group: %s", out)
	}
	if !strings.Contains(out, "safe=kept") {
		t.Fatalf("non-secret attr was dropped: %s", out)
	}
}
