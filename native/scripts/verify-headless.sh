#!/usr/bin/env bash
# Ticket 01 (M0) repeatable verification.
#
# Runs the unit/headless tests, both vet passes, the vivahead-tagged tests with
# the default renderer and with VIVA_SOFTWARE_RENDERING=1, then drives the
# built vivahead binary through the committed line-protocol scripts.
#
# Usage: native/scripts/verify-headless.sh
# Artifacts: native/build/verification/ (git-ignored); override with
#            KART_ARTIFACT_DIR=/some/dir.
# Requirements: macOS arm64 with Xcode CLT (cgo), Go 1.26+, Viva v0.7.3
# (fetched by the Go module system). Linux/Windows are not certified by this
# script.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification}"
mkdir -p "$OUT" "$ROOT/build/home"

echo "== gofmt -l . =="
unformatted="$(gofmt -l .)"
if [[ -n "$unformatted" ]]; then
  echo "gofmt reports unformatted files:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "== go test ./... =="
go test ./... -count=1

echo "== go vet ./... =="
go vet ./...

echo "== go tool viva vet ./... =="
go tool viva vet ./...

echo "== go test -tags vivahead ./... (default renderer) =="
KART_ARTIFACT_DIR="$OUT" go test -tags vivahead ./... -count=1

echo "== go test -tags vivahead ./... (VIVA_SOFTWARE_RENDERING=1) =="
VIVA_SOFTWARE_RENDERING=1 KART_ARTIFACT_DIR="$OUT" go test -tags vivahead ./... -count=1

echo "== go build -tags vivahead ./cmd/kart =="
go build -tags vivahead -o "$ROOT/build/kart-vivahead" ./cmd/kart

echo "== vivahead line protocol: default renderer (scale 2) =="
sed "s|@OUT@|$OUT|g" testdata/headless/full-protocol.txt \
  | HOME="$ROOT/build/home" VIVA_HEADLESS=1 "$ROOT/build/kart-vivahead" > "$OUT/vivahead-full.log"
if grep -q '^error' "$OUT/vivahead-full.log"; then
  echo "line protocol reported an error:" >&2
  cat "$OUT/vivahead-full.log" >&2
  exit 1
fi
grep -q '^ok bye$' "$OUT/vivahead-full.log"
grep -q '^ok 0 problems$' "$OUT/vivahead-full.log"
test -s "$OUT/vivahead-light-dark.png"
test -s "$OUT/vivahead-light-cycle.png"

echo "== vivahead line protocol: CPU rasterizer (VIVA_SOFTWARE_RENDERING=1, scale 1) =="
sed "s|@OUT@|$OUT|g" testdata/headless/cpu-raster.txt \
  | HOME="$ROOT/build/home" VIVA_HEADLESS=1 VIVA_SOFTWARE_RENDERING=1 VIVA_HEADLESS_SCALE=1 \
      "$ROOT/build/kart-vivahead" > "$OUT/vivahead-cpu.log"
if grep -q '^error' "$OUT/vivahead-cpu.log"; then
  echo "CPU line protocol reported an error:" >&2
  cat "$OUT/vivahead-cpu.log" >&2
  exit 1
fi
grep -q '^ok bye$' "$OUT/vivahead-cpu.log"
grep -q '^ok 0 problems$' "$OUT/vivahead-cpu.log"
test -s "$OUT/vivahead-cpu-raster.png"

echo
echo "verify-headless: PASS"
echo "artifacts:"
ls -lh "$OUT"
