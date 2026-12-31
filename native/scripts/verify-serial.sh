#!/usr/bin/env bash
# Verify ticket 05 (serial transport, signals, auto-reconnect):
# unit + PTY integration tests, race detector, go vet, viva vet, full module
# tests, real-hardware parameter/occupancy/signal measurements when a USB
# serial adapter is present, and the self-contained virtual PTY reconnect
# harness. Artifacts go to build/verification/ticket-05 by default; set
# KART_ARTIFACT_DIR to archive them (the ticket doc uses
# docs/m0/artifacts/ticket-05).
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification/ticket-05}"
# Other tickets' e2e/vivahead tests also honor KART_ARTIFACT_DIR; keep it out
# of their environment so only this ticket's logs land in $OUT.
unset KART_ARTIFACT_DIR
mkdir -p "$OUT"
BIN="$ROOT/build/proto-serial"

fail() { echo "FAIL: $*" >&2; exit 1; }

echo '== gofmt check =='
test -z "$(gofmt -l internal/serial cmd/proto-serial)" || fail "gofmt found unformatted files"
echo 'gofmt clean'

echo '== go test ./internal/serial =='
go test ./internal/serial -count=1 -v 2>&1 | tee "$OUT/go-test-serial.log" | tail -5
# tee masks go test's exit status under pipefail? pipefail is on (set -o pipefail
# via set -uo pipefail), so a failing go test fails the pipeline.
test "${PIPESTATUS[0]}" -eq 0 || fail "internal/serial tests failed"

echo '== go test -race ./internal/serial =='
go test -race ./internal/serial -count=1 2>&1 | tee "$OUT/go-test-serial-race.log" | tail -5
test "${PIPESTATUS[0]}" -eq 0 || fail "internal/serial race tests failed"

echo '== go test ./... =='
go test ./... -count=1 2>&1 | tee "$OUT/go-test-all.log" | tail -8
test "${PIPESTATUS[0]}" -eq 0 || fail "go test ./... failed"

echo '== go vet ./... =='
go vet ./... 2>&1 | tee "$OUT/go-vet.log"
test "${PIPESTATUS[0]}" -eq 0 || fail "go vet failed"

echo '== go tool viva vet ./... =='
go tool viva vet ./... 2>&1 | tee "$OUT/viva-vet.log"
test "${PIPESTATUS[0]}" -eq 0 || fail "viva vet failed"

echo '== cross build serial package (linux/windows) =='
{
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./internal/serial && echo 'linux serial build ok'
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./internal/serial && echo 'windows serial build ok'
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/proto-serial && echo 'linux proto-serial build ok'
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/proto-serial && echo 'windows proto-serial build ok'
} 2>&1 | tee "$OUT/cross-build.log"
test "${PIPESTATUS[0]}" -eq 0 || fail "cross build failed"

echo '== build proto-serial =='
go build -o "$BIN" ./cmd/proto-serial || fail "build proto-serial"

echo '== virtual PTY reconnect measurement =='
"$BIN" vpty --timeout 20s 2>&1 | tee "$OUT/vpty.log"
test "${PIPESTATUS[0]}" -eq 0 || fail "vpty measurement failed"
grep -q 'VPTY roundtrip-before ok' "$OUT/vpty.log" || fail "vpty roundtrip before missing"
grep -q 'VPTY roundtrip-after ok' "$OUT/vpty.log" || fail "vpty roundtrip after missing"

echo '== error classification (no hardware needed) =='
"$BIN" probe /dev/kart-no-such-port > "$OUT/probe-missing.log" 2>&1 || true
touch /tmp/kart-t05-noperm && chmod 000 /tmp/kart-t05-noperm
"$BIN" probe /tmp/kart-t05-noperm > "$OUT/probe-permission.log" 2>&1 || true
chmod 600 /tmp/kart-t05-noperm && rm -f /tmp/kart-t05-noperm
printf 'not a serial device\n' > /tmp/kart-t05-regular
"$BIN" probe /tmp/kart-t05-regular > "$OUT/probe-invalid-port.log" 2>&1 || true
rm -f /tmp/kart-t05-regular
grep -q 'kind=not-found' "$OUT/probe-missing.log" || fail "missing port not classified not-found"
grep -q 'kind=permission' "$OUT/probe-permission.log" || fail "permission error not classified permission"
grep -q 'kind=invalid-port' "$OUT/probe-invalid-port.log" || fail "regular file not classified invalid-port"

echo '== enumerate ports =='
"$BIN" list 2>&1 | tee "$OUT/list.log"
"$BIN" list --json > "$OUT/list.json" 2> "$OUT/list-json.err" || true

HW="${KART_SERIAL_HW:-}"
if [ -z "$HW" ]; then
  for p in /dev/cu.usbserial-* /dev/cu.usbmodem* /dev/ttyUSB* /dev/ttyACM*; do
    if [ -e "$p" ]; then HW="$p"; break; fi
  done
fi
echo "== real hardware target: ${HW:-<none>} =="
if [ -n "$HW" ] && [ -e "$HW" ]; then
  echo '-- parameter matrix --'
  "$BIN" matrix "$HW" 2>&1 | tee "$OUT/matrix.log" || true
  echo '-- DTR/RTS + modem status --'
  {
    "$BIN" signals --dtr on --rts off --modem "$HW"
    echo "exit=$?"
    "$BIN" signals --dtr off --rts on --modem "$HW"
    echo "exit=$?"
  } 2>&1 | tee "$OUT/signals.log" || true
  echo '-- break pulse timing --'
  "$BIN" break "$HW" 2>&1 | tee "$OUT/break.log" || true
  echo '-- write at 115200 / 921600 --'
  "$BIN" probe --write "KART-PROBE-115200" "$HW" 2>&1 | tee "$OUT/probe-write-115200.log" || true
  "$BIN" probe --baud 921600 --write "KART-PROBE-921600" "$HW" 2>&1 | tee "$OUT/probe-write-921600.log" || true
  echo '-- echo (only expected to pass with a loopback/peer; without one it times out) --'
  "$BIN" echo --timeout 300ms --payload 'KART-ECHO' "$HW" 2>&1 | tee "$OUT/echo-hw.log" || true
  echo '-- cross-process busy snapshot + refresh after release --'
  "$BIN" hold --seconds 2.5 "$HW" > "$OUT/hold.log" 2>&1 &
  HPID=$!
  sleep 0.5
  "$BIN" list 2>&1 | tee "$OUT/list-busy.log" || true
  "$BIN" probe "$HW" 2>&1 | tee "$OUT/probe-busy.log" || true
  wait "$HPID" || true
  "$BIN" list 2>&1 | tee "$OUT/list-after-release.log" || true
  grep -q 'busy' "$OUT/list-busy.log" || echo "WARN: port was not reported busy while held"
  grep -q 'kind=busy' "$OUT/probe-busy.log" || echo "WARN: second open was not classified busy"
  grep -q 'available' "$OUT/list-after-release.log" || echo "WARN: port not available after release"
else
  echo 'no USB serial adapter found; real-hardware measurements skipped (mark unverified)'
fi

echo "DONE; artifacts in $OUT"
