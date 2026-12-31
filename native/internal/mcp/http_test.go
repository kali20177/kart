package mcp_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/mcp"
)

const (
	testToken = "kart-test-token-0123456789abcdefgh"
	// rawInitialize is an initialize request as a stock MCP client sends it.
	rawInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"raw-probe","version":"0.0.1"}}}`
)

type rawResponse struct {
	Status int
	Header http.Header
	Body   string
}

// doRaw performs one plain net/http request (no SDK client) and returns the
// complete response. It must only be used for requests that terminate on
// their own.
func doRaw(t *testing.T, method, url, body string, headers map[string]string) rawResponse {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return rawResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: string(data)}
}

func jsonHeaders(extra map[string]string) map[string]string {
	h := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json, text/event-stream",
	}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

func assertUnauthorized(t *testing.T, resp rawResponse, label string) {
	t.Helper()
	if resp.Status != http.StatusUnauthorized {
		t.Fatalf("%s: status = %d, want 401; body=%q", label, resp.Status, resp.Body)
	}
	if got := resp.Header.Get("WWW-Authenticate"); !strings.Contains(got, "Bearer") {
		t.Errorf("%s: WWW-Authenticate = %q, want to contain Bearer", label, got)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("%s: Content-Type = %q, want application/json", label, ct)
	}
	if !strings.Contains(resp.Body, "unauthorized") {
		t.Errorf("%s: body = %q, want an unauthorized error", label, resp.Body)
	}
}

func TestAuthRejectsMissingAndWrongBearerOnAllMethods(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})

	type methodCase struct {
		name    string
		method  string
		body    string
		headers map[string]string
	}
	methods := []methodCase{
		{"POST", http.MethodPost, rawInitialize, jsonHeaders(nil)},
		{"GET", http.MethodGet, "", map[string]string{"Accept": "text/event-stream"}},
		{"DELETE", http.MethodDelete, "", map[string]string{"Mcp-Session-Id": "no-such-session"}},
		{"OPTIONS", http.MethodOptions, "", nil},
	}
	badAuth := []struct {
		name   string
		header string
	}{
		{"missing", ""},
		{"wrong-same-length", "Bearer " + strings.Repeat("y", len(testToken))},
		{"wrong-short", "Bearer x"},
		{"wrong-scheme", "Basic " + testToken},
		{"empty-bearer", "Bearer "},
		{"token-only", testToken},
	}
	for _, m := range methods {
		for _, a := range badAuth {
			headers := map[string]string{}
			for k, v := range m.headers {
				headers[k] = v
			}
			if a.header != "" {
				headers["Authorization"] = a.header
			}
			resp := doRaw(t, m.method, srv.URL(), m.body, headers)
			assertUnauthorized(t, resp, m.name+"/"+a.name)
		}
	}

	// The token is only accepted in the Authorization header, not the query.
	resp := doRaw(t, http.MethodOptions, srv.URL()+"?token="+testToken, "", nil)
	assertUnauthorized(t, resp, "OPTIONS/token-in-query")

	// Auth covers paths outside /mcp too.
	resp = doRaw(t, http.MethodGet, "http://"+srv.Addr()+"/other", "", nil)
	assertUnauthorized(t, resp, "GET /other without token")
}

func TestAuthorizedControlRequests(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	withAuth := func(extra map[string]string) map[string]string {
		h := map[string]string{}
		for k, v := range extra {
			h[k] = v
		}
		for k, v := range auth {
			h[k] = v
		}
		return h
	}

	// Authorized OPTIONS: 204 with Allow, no body.
	resp := doRaw(t, http.MethodOptions, srv.URL(), "", withAuth(nil))
	if resp.Status != http.StatusNoContent {
		t.Fatalf("OPTIONS: status = %d, want 204; body=%q", resp.Status, resp.Body)
	}
	if allow := resp.Header.Get("Allow"); allow != "GET, POST, DELETE, OPTIONS" {
		t.Errorf("OPTIONS Allow = %q", allow)
	}
	if resp.Body != "" {
		t.Errorf("OPTIONS body = %q, want empty", resp.Body)
	}

	// Unsupported method on /mcp: 405 with Allow.
	resp = doRaw(t, http.MethodPut, srv.URL(), "{}", withAuth(jsonHeaders(nil)))
	if resp.Status != http.StatusMethodNotAllowed {
		t.Fatalf("PUT /mcp: status = %d, want 405; body=%q", resp.Status, resp.Body)
	}
	if allow := resp.Header.Get("Allow"); allow != "GET, POST, DELETE, OPTIONS" {
		t.Errorf("PUT Allow = %q", allow)
	}

	// Unknown paths are 404 once authenticated.
	resp = doRaw(t, http.MethodGet, "http://"+srv.Addr()+"/other", "", withAuth(nil))
	if resp.Status != http.StatusNotFound {
		t.Fatalf("GET /other: status = %d, want 404", resp.Status)
	}

	// SDK validation errors on /mcp: malformed JSON, wrong content type,
	// missing Accept, body over the limit, invalid JSON-RPC.
	resp = doRaw(t, http.MethodPost, srv.URL(), "{not json", withAuth(jsonHeaders(nil)))
	if resp.Status != http.StatusBadRequest {
		t.Errorf("malformed JSON: status = %d, want 400; body=%q", resp.Status, resp.Body)
	}
	resp = doRaw(t, http.MethodPost, srv.URL(), rawInitialize, withAuth(map[string]string{"Content-Type": "text/plain", "Accept": "application/json, text/event-stream"}))
	if resp.Status != http.StatusUnsupportedMediaType {
		t.Errorf("wrong content type: status = %d, want 415; body=%q", resp.Status, resp.Body)
	}
	resp = doRaw(t, http.MethodPost, srv.URL(), rawInitialize, withAuth(map[string]string{"Content-Type": "application/json", "Accept": "application/json"}))
	if resp.Status != http.StatusBadRequest {
		t.Errorf("missing SSE in Accept: status = %d, want 400; body=%q", resp.Status, resp.Body)
	}
	big := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"` + strings.Repeat("a", mcp.DefaultMaxRequestBodyBytes+1) + `"}}`
	resp = doRaw(t, http.MethodPost, srv.URL(), big, withAuth(jsonHeaders(nil)))
	if resp.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: status = %d, want 413; body=%q", resp.Status, strings.TrimSpace(resp.Body))
	}

	// Existing-session endpoints without a session id, and a bogus id.
	resp = doRaw(t, http.MethodGet, srv.URL(), "", withAuth(map[string]string{"Accept": "text/event-stream"}))
	if resp.Status != http.StatusBadRequest {
		t.Errorf("GET without session: status = %d, want 400; body=%q", resp.Status, resp.Body)
	}
	resp = doRaw(t, http.MethodDelete, srv.URL(), "", withAuth(nil))
	if resp.Status != http.StatusBadRequest {
		t.Errorf("DELETE without session: status = %d, want 400; body=%q", resp.Status, resp.Body)
	}
	resp = doRaw(t, http.MethodPost, srv.URL(), rawInitialize, withAuth(jsonHeaders(map[string]string{"Mcp-Session-Id": "does-not-exist"})))
	if resp.Status != http.StatusNotFound {
		t.Errorf("POST unknown session: status = %d, want 404; body=%q", resp.Status, resp.Body)
	}
}

func TestCrossOriginBrowserRequestsRejected(t *testing.T) {
	srv, _ := startServer(t, mcp.Options{Token: testToken})
	headers := jsonHeaders(map[string]string{
		"Authorization": "Bearer " + testToken,
		"Origin":        "http://evil.example",
	})
	resp := doRaw(t, http.MethodPost, srv.URL(), rawInitialize, headers)
	if resp.Status != http.StatusForbidden {
		t.Fatalf("cross-origin POST with valid token: status = %d, want 403; body=%q", resp.Status, resp.Body)
	}
}
