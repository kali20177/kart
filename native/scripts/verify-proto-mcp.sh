#!/usr/bin/env bash
# Verify the ticket-06 MCP prototype: package tests (including -race), go vet,
# viva vet, the proto-mcp build, and a raw curl walkthrough of the real binary
# listening on a system-assigned loopback port. Artifacts go to
# build/verification/ticket-06 by default; set KART_ARTIFACT_DIR to archive
# them (the ticket doc uses docs/m0/artifacts/ticket-06).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification/ticket-06}"
mkdir -p "$OUT"
TMP="$(mktemp -d)"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill -TERM "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

echo '== go test ./internal/mcp =='
go test ./internal/mcp -count=1 -v | tee "$OUT/go-test-mcp.txt"

echo '== go test -race ./internal/mcp =='
go test -race ./internal/mcp -count=1 | tee "$OUT/go-test-race-mcp.txt"

echo '== go vet ./... =='
go vet ./... | tee "$OUT/go-vet.txt"

echo '== go tool viva vet ./... =='
go tool viva vet ./... | tee "$OUT/viva-vet.txt"

echo '== build ./cmd/proto-mcp =='
go build -o "$ROOT/build/proto-mcp" ./cmd/proto-mcp

# Throwaway token for this run only. It is passed with -token so the transcript
# stays reproducible, and the final grep asserts that no artifact contains it.
SMOKE_TOKEN="smoke-token-$(date +%s)-$$-not-a-secret"
"$ROOT/build/proto-mcp" -port 0 -token "$SMOKE_TOKEN" >/dev/null 2>"$OUT/proto-mcp-server.log" &
SERVER_PID=$!

ADDR=""
for _ in $(seq 1 200); do
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "proto-mcp exited before it started listening" >&2
    cat "$OUT/proto-mcp-server.log" >&2
    exit 1
  fi
  ADDR=$(sed -n 's/.*msg="mcp prototype server started".*addr=\(127\.0\.0\.1:[0-9][0-9]*\).*/\1/p' "$OUT/proto-mcp-server.log" | head -n 1)
  [ -n "$ADDR" ] && break
  sleep 0.05
done
if [ -z "$ADDR" ]; then
  echo "no loopback listen address in the server log" >&2
  cat "$OUT/proto-mcp-server.log" >&2
  exit 1
fi
URL="http://$ADDR/mcp"
echo "proto-mcp listening at $URL (system-assigned loopback port)"

SMOKE="$OUT/smoke.txt"
: > "$SMOKE"
{
  echo "proto-mcp raw HTTP smoke (net/http via curl, no SDK client)"
  echo "Endpoint: $URL"
  echo "The throwaway token is deliberately absent from this transcript and from all artifacts."
  echo
} >> "$SMOKE"

# --- Unauthenticated requests: 401 for every method, including OPTIONS. ---
{
  echo "### OPTIONS /mcp without Authorization (expect 401)"
  curl -sS -i -X OPTIONS "$URL" || true
  echo; echo
  echo "### GET /mcp without Authorization (expect 401)"
  curl -sS -i -H 'Accept: text/event-stream' "$URL" || true
  echo; echo
  echo "### POST /mcp without Authorization (expect 401)"
  RAW_INIT='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"curl-smoke","version":"0.0.1"}}}'
  curl -sS -i -X POST -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' --data-binary "$RAW_INIT" "$URL" || true
  echo; echo
  echo "### DELETE /mcp without Authorization (expect 401)"
  curl -sS -i -X DELETE -H 'Mcp-Session-Id: whatever' "$URL" || true
  echo; echo
  echo "### OPTIONS /mcp with Authorization (expect 204 and Allow)"
  curl -sS -i -X OPTIONS -H "Authorization: Bearer $SMOKE_TOKEN" "$URL" || true
  echo; echo
  echo "### PUT /mcp with Authorization (expect 405 and Allow)"
  curl -sS -i -X PUT -H "Authorization: Bearer $SMOKE_TOKEN" -H 'Content-Type: application/json' --data-binary '{}' "$URL" || true
  echo; echo
} >> "$SMOKE"

# --- Initialize without a session id; expect SSE response and a session id. ---
INIT_HDR="$TMP/init.hdr"
INIT_BODY="$TMP/init.body"
INIT_STATUS=$(curl -sS -D "$INIT_HDR" -o "$INIT_BODY" -w '%{http_code}' -X POST "$URL" \
  -H "Authorization: Bearer $SMOKE_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  --data-binary "$RAW_INIT")
SID=$(sed -n 's/^[Mm][Cc][Pp]-[Ss]ession-[Ii][Dd]:[[:space:]]*//p' "$INIT_HDR" | tr -d '\r' | head -n 1)
if [ "$INIT_STATUS" != "200" ] || [ -z "$SID" ]; then
  echo "initialize failed: status=$INIT_STATUS session-id='$SID'" >&2
  exit 1
fi
{
  echo "### POST /mcp initialize (expect 200, text/event-stream, Mcp-Session-Id)"
  echo "HTTP status: $INIT_STATUS"
  sed 's/\r$//' "$INIT_HDR"
  cat "$INIT_BODY"
  echo; echo
} >> "$SMOKE"
echo "initialized session id: $SID"

# session_post LABEL BODY EXPECTED_STATUS NEEDLE
# Posts one JSON-RPC message on the session, appends the raw response to the
# transcript, and asserts the HTTP status and (optional) body substring.
session_post() {
  local label="$1" body="$2" expected="$3" needle="${4:-}"
  local hdr="$TMP/resp.hdr" out="$TMP/resp.body" status
  status=$(curl -sS -D "$hdr" -o "$out" -w '%{http_code}' -X POST "$URL" \
    -H "Authorization: Bearer $SMOKE_TOKEN" \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -H "Mcp-Session-Id: $SID" \
    -H 'MCP-Protocol-Version: 2025-11-25' \
    --data-binary "$body")
  {
    echo "### $label (expect $expected)"
    echo "HTTP status: $status"
    sed 's/\r$//' "$hdr"
    cat "$out"
    echo; echo
  } >> "$SMOKE"
  if [ "$status" != "$expected" ]; then
    echo "FAIL: $label: status $status, want $expected" >&2
    exit 1
  fi
  if [ -n "$needle" ] && ! grep -q -- "$needle" "$out"; then
    echo "FAIL: $label: response body lacks $needle" >&2
    cat "$out" >&2
    exit 1
  fi
}

session_post "POST notifications/initialized" \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' 202
session_post "POST tools/list" \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' 200 '"ping"'
if ! grep -q '"echo"' "$TMP/resp.body"; then
  echo "FAIL: tools/list lacks echo" >&2
  exit 1
fi
session_post "POST tools/call ping" \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ping","arguments":{}}}' 200 '"pong":true'
session_post "POST tools/call echo" \
  '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hello from curl"}}}' 200 'hello from curl'
session_post "POST tools/call unknown tool send_bytes (JSON-RPC error)" \
  '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"send_bytes","arguments":{}}}' 200 '"code":-32602'

# --- DELETE ends the session and its SSE stream; the id is then gone. ---
DEL_STATUS=$(curl -sS -o "$TMP/delete.body" -w '%{http_code}' -X DELETE "$URL" \
  -H "Authorization: Bearer $SMOKE_TOKEN" \
  -H "Mcp-Session-Id: $SID")
{
  echo "### DELETE /mcp with session (expect 204, empty body)"
  echo "HTTP status: $DEL_STATUS"
  cat "$TMP/delete.body"
  echo; echo
} >> "$SMOKE"
if [ "$DEL_STATUS" != "204" ]; then
  echo "FAIL: DELETE: status $DEL_STATUS, want 204" >&2
  exit 1
fi

session_post "POST tools/list with the deleted session" \
  '{"jsonrpc":"2.0","id":6,"method":"tools/list"}' 404 'session not found'

# --- Graceful stop via SIGTERM, then prove the port no longer answers. ---
kill -TERM "$SERVER_PID"
wait "$SERVER_PID" || true
SERVER_PID=""
{
  echo "### After SIGTERM: curl the old endpoint (expect connection failure)"
  curl -sS --max-time 2 "$URL" 2>&1 | sed 's/^/  /' || true
  echo
  echo "### Server log (stderr)"
  cat "$OUT/proto-mcp-server.log"
} >> "$SMOKE"

if ! grep -q 'mcp prototype server stopped' "$OUT/proto-mcp-server.log"; then
  echo "FAIL: server did not log its graceful stop" >&2
  exit 1
fi
if ! grep -q 'msg="mcp tool call" tool=echo' "$OUT/proto-mcp-server.log"; then
  echo "FAIL: server log lacks the echo tool call record" >&2
  exit 1
fi
if grep -R -q -- "$SMOKE_TOKEN" "$OUT"; then
  echo "FAIL: the throwaway token leaked into artifacts under $OUT" >&2
  exit 1
fi

echo '== all verification steps passed =='
echo "artifacts in $OUT"
