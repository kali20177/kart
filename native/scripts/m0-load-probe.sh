#!/usr/bin/env bash
# M0 load probe: run the message, combined-workload, headless-page and 1 MiB/s
# input probes and archive their JSON/logs. Defaults write to
# build/verification/m0-load-probe; set KART_ARTIFACT_DIR to archive into
# docs/m0/artifacts/m0-load-probe.
#
# The input probe is a REAL-TIME run: the default duration is 10m (600 MiB at
# 1 MiB/s). For a quick smoke set e.g. KART_INPUT_DURATION=30s; the output
# filename then records that shorter duration and must not be reported as the
# 10-minute gate.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification/m0-load-probe}"
BIN="${KART_PROBE_BINARY:-$ROOT/build/probe-load}"
INPUT_DURATION="${KART_INPUT_DURATION:-10m}"
INPUT_TAG="${INPUT_DURATION//[^A-Za-z0-9]/}"
INPUT_JSON="$OUT/input-1mib-${INPUT_TAG}.json"
PAGE_FRAMES="${KART_PAGE_FRAMES:-60}"
SCROLL_STEPS="${KART_SCROLL_STEPS:-240}"
mkdir -p "$OUT"

echo "== environment =="
{
  echo "utc: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "uname: $(uname -a)"
  sw_vers
  echo "go: $(go version)"
  echo "cpu: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true)"
  echo "mem_bytes: $(sysctl -n hw.memsize 2>/dev/null || true)"
} | tee "$OUT/environment.txt"

echo "== build probe-load =="
go build -o "$BIN" ./cmd/probe-load
if command -v shasum >/dev/null 2>&1; then
  shasum -a 256 "$BIN" | tee -a "$OUT/environment.txt"
else
  sha256sum "$BIN" | tee -a "$OUT/environment.txt"
fi

echo "== messages (5000 messages, append/search/clear, heap/footprint/RSS) =="
"$BIN" messages -out "$OUT/messages-5000.json" \
  > "$OUT/messages-5000.stdout.log" 2> "$OUT/messages-5000.stderr.log"
cat "$OUT/messages-5000.stderr.log"

echo "== combined (5000 messages + 200k x 3 waveform ring + 5000-line terminal, one process) =="
"$BIN" combined -out "$OUT/combined.json" \
  > "$OUT/combined.stdout.log" 2> "$OUT/combined.stderr.log"
cat "$OUT/combined.stderr.log"

echo "== headless Viva page (virtual message list + waveform + terminal, one page) =="
"$BIN" page -frames "$PAGE_FRAMES" -scroll-steps "$SCROLL_STEPS" \
  -out "$OUT/page-headless.json" \
  > "$OUT/page-headless.stdout.log" 2> "$OUT/page-headless.stderr.log"
cat "$OUT/page-headless.stderr.log"

echo "== 1 MiB/s framed input probe (real-time ${INPUT_DURATION}; JSON -> $INPUT_JSON) =="
"$BIN" input -duration "$INPUT_DURATION" -interval 20ms -rate 1048576 \
  -store-limit 5000 -sample-every 5s \
  -out "$INPUT_JSON" > "$OUT/input-1mib-${INPUT_TAG}.stdout.log" 2> "$OUT/input-1mib-${INPUT_TAG}.stderr.log"
tail -n 1 "$OUT/input-1mib-${INPUT_TAG}.stderr.log"

echo "DONE; artifacts in $OUT"
