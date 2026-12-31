package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/mcp"
)

// sseData extracts the JSON payload of the single SSE event in body.
func sseData(t *testing.T, body string) string {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "data:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	t.Fatalf("no SSE data line in %q", body)
	return ""
}

func decodeJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode JSON %q: %v", body, err)
	}
	return out
}

func sessionHeaders(sessionID, token, protocolVersion string) map[string]string {
	h := jsonHeaders(map[string]string{
		"Authorization":  "Bearer " + token,
		"Mcp-Session-Id": sessionID,
	})
	if protocolVersion != "" {
		h["MCP-Protocol-Version"] = protocolVersion
	}
	return h
}

// rawInitializeSession performs initialize + notifications/initialized with
// plain HTTP and returns the issued session id and raw initialize response.
func rawInitializeSession(t *testing.T, url, token string) (string, rawResponse) {
	t.Helper()
	resp := doRaw(t, http.MethodPost, url, rawInitialize, jsonHeaders(map[string]string{
		"Authorization": "Bearer " + token,
	}))
	if resp.Status != http.StatusOK {
		t.Fatalf("initialize: status = %d, want 200; body=%q", resp.Status, resp.Body)
	}
	sid := resp.Header.Get("Mcp-Session-Id")
	if sid == "" {
		t.Fatal("initialize response has no Mcp-Session-Id header")
	}
	notif := doRaw(t, http.MethodPost, url, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, sessionHeaders(sid, token, "2025-11-25"))
	if notif.Status != http.StatusAccepted {
		t.Fatalf("notifications/initialized: status = %d, want 202; body=%q", notif.Status, notif.Body)
	}
	return sid, resp
}

func TestRawStreamableHTTPSessionWalkthrough(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})

	// initialize: SSE response, session id header, negotiated legacy version.
	sid, initResp := rawInitializeSession(t, srv.URL(), testToken)
	t.Logf("initialize response headers: Content-Type=%q Mcp-Session-Id-present=%v",
		initResp.Header.Get("Content-Type"), initResp.Header.Get("Mcp-Session-Id") != "")
	if ct := initResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("initialize Content-Type = %q, want text/event-stream", ct)
	}
	initJSON := decodeJSON(t, sseData(t, initResp.Body))
	result, ok := initJSON["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize response has no result: %s", initResp.Body)
	}
	if got := result["protocolVersion"]; got != "2025-11-25" {
		t.Errorf("negotiated protocolVersion = %v, want 2025-11-25", got)
	}
	serverInfo, _ := result["serverInfo"].(map[string]any)
	if serverInfo["name"] != "kart-mcp-prototype" {
		t.Errorf("serverInfo = %v", serverInfo)
	}
	t.Logf("initialize result: protocolVersion=%v serverInfo=%v capabilities=%v",
		result["protocolVersion"], result["serverInfo"], result["capabilities"])

	// tools/list over the session: SSE response containing ping and echo.
	listResp := doRaw(t, http.MethodPost, srv.URL(),
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		sessionHeaders(sid, testToken, "2025-11-25"))
	if listResp.Status != http.StatusOK {
		t.Fatalf("tools/list: status = %d, want 200; body=%q", listResp.Status, listResp.Body)
	}
	if ct := listResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("tools/list Content-Type = %q, want text/event-stream", ct)
	}
	listJSON := decodeJSON(t, sseData(t, listResp.Body))
	listResult, _ := listJSON["result"].(map[string]any)
	tools, _ := listResult["tools"].([]any)
	names := map[string]bool{}
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		if name, ok := tool["name"].(string); ok {
			names[name] = true
		}
	}
	if !names["ping"] || !names["echo"] || len(names) != 2 {
		t.Errorf("tools/list = %v, want exactly ping and echo", names)
	}

	// tools/call ping.
	callResp := doRaw(t, http.MethodPost, srv.URL(),
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ping","arguments":{}}}`,
		sessionHeaders(sid, testToken, "2025-11-25"))
	if callResp.Status != http.StatusOK {
		t.Fatalf("tools/call ping: status = %d, want 200; body=%q", callResp.Status, callResp.Body)
	}
	callBody := sseData(t, callResp.Body)
	callJSON := decodeJSON(t, callBody)
	callResult, ok := callJSON["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/call ping result missing: %s", callBody)
	}
	if isErr, _ := callResult["isError"].(bool); isErr {
		t.Fatalf("ping isError = true: %s", callBody)
	}
	if !strings.Contains(callBody, `"pong":true`) {
		t.Errorf("ping result has no pong:true: %s", callBody)
	}
	t.Logf("tools/call ping raw SSE data: %s", callBody)

	// Unknown tool: protocol-level JSON-RPC error, not a tool result.
	unknownResp := doRaw(t, http.MethodPost, srv.URL(),
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"send_bytes","arguments":{}}}`,
		sessionHeaders(sid, testToken, "2025-11-25"))
	unknownBody := sseData(t, unknownResp.Body)
	unknownJSON := decodeJSON(t, unknownBody)
	errObj, hasErr := unknownJSON["error"].(map[string]any)
	if !hasErr {
		t.Fatalf("unknown tool returned no JSON-RPC error: %s", unknownBody)
	}
	t.Logf("unknown tool call error: %v", errObj)
	if unknownJSON["result"] != nil {
		t.Errorf("unknown tool returned a result as well: %s", unknownBody)
	}

	// Bad argument type: the SDK's input schema validation rejects it.
	badArgResp := doRaw(t, http.MethodPost, srv.URL(),
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"text":123}}}`,
		sessionHeaders(sid, testToken, "2025-11-25"))
	badArgBody := sseData(t, badArgResp.Body)
	badArgJSON := decodeJSON(t, badArgBody)
	badArgResult, hasResult := badArgJSON["result"].(map[string]any)
	if !hasResult {
		t.Errorf("invalid echo argument returned no tool result: %s", badArgBody)
	} else if isErr, _ := badArgResult["isError"].(bool); !isErr {
		t.Errorf("invalid echo argument isError = false: %s", badArgBody)
	}
	t.Logf("invalid echo argument response (SDK schema validation -> tool result isError): %s", badArgBody)

	// Unsupported MCP-Protocol-Version header on a session request: 400.
	badVersion := doRaw(t, http.MethodPost, srv.URL(),
		`{"jsonrpc":"2.0","id":6,"method":"tools/list"}`,
		sessionHeaders(sid, testToken, "1999-01-01"))
	if badVersion.Status != http.StatusBadRequest {
		t.Errorf("bad MCP-Protocol-Version: status = %d, want 400; body=%q", badVersion.Status, badVersion.Body)
	}

	// Standalone SSE stream: GET with the session id stays open until the
	// session is deleted, then terminates.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	getReq, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL(), nil)
	if err != nil {
		t.Fatalf("new GET: %v", err)
	}
	getReq.Header.Set("Authorization", "Bearer "+testToken)
	getReq.Header.Set("Accept", "text/event-stream")
	getReq.Header.Set("Mcp-Session-Id", sid)
	getReq.Header.Set("MCP-Protocol-Version", "2025-11-25")
	type getOutcome struct {
		status int
		ct     string
		eof    bool
		err    error
	}
	getCh := make(chan getOutcome, 1)
	go func() {
		resp, err := (&http.Client{}).Do(getReq)
		if err != nil {
			getCh <- getOutcome{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		// Read until the server ends the stream. The handler should not send
		// anything on its own, so this blocks until DELETE closes the session.
		_, readErr := io.Copy(io.Discard, resp.Body)
		out := getOutcome{status: resp.StatusCode, ct: resp.Header.Get("Content-Type"), err: readErr}
		if readErr == nil {
			out.eof = true
		}
		getCh <- out
	}()

	// Give the GET request time to establish, then verify it is still open.
	select {
	case out := <-getCh:
		t.Fatalf("standalone GET ended before DELETE: %+v", out)
	case <-time.After(150 * time.Millisecond):
	}

	delResp := doRaw(t, http.MethodDelete, srv.URL(), "", map[string]string{
		"Authorization":  "Bearer " + testToken,
		"Mcp-Session-Id": sid,
	})
	if delResp.Status != http.StatusNoContent {
		t.Fatalf("DELETE session: status = %d, want 204; body=%q", delResp.Status, delResp.Body)
	}

	select {
	case out := <-getCh:
		if out.err != nil {
			t.Fatalf("standalone GET after DELETE: %v", out.err)
		}
		if out.status != http.StatusOK || !strings.HasPrefix(out.ct, "text/event-stream") {
			t.Errorf("standalone GET response = %d %q, want 200 text/event-stream", out.status, out.ct)
		}
		if !out.eof {
			t.Error("standalone GET did not reach EOF after DELETE")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("standalone GET did not end after DELETE")
	}

	// The deleted session is gone for POST, GET and DELETE.
	for _, m := range []struct {
		method string
		body   string
	}{
		{http.MethodPost, `{"jsonrpc":"2.0","id":9,"method":"tools/list"}`},
		{http.MethodGet, ""},
		{http.MethodDelete, ""},
	} {
		headers := sessionHeaders(sid, testToken, "2025-11-25")
		if m.method == http.MethodGet {
			headers["Accept"] = "text/event-stream"
		}
		resp := doRaw(t, m.method, srv.URL(), m.body, headers)
		if resp.Status != http.StatusNotFound {
			t.Errorf("%s deleted session: status = %d, want 404; body=%q", m.method, resp.Status, resp.Body)
		}
	}
}

func TestDNSRebindingHostHeaderRejected(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	req, err := http.NewRequest(http.MethodPost, srv.URL(), strings.NewReader(rawInitialize))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Host = "evil.example"
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("POST with foreign Host: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign Host: status = %d, want 403; body=%q", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "invalid Host header") {
		t.Logf("foreign Host 403 body: %q", body)
	}
}
