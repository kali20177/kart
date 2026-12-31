#!/usr/bin/env bash
# Verify the ticket-02 tiling prototype: pure-model tests, page/headless
# tests through app.Driver and headless.Open, vivahead line-protocol e2e with
# a real process restart, vet checks, layout benchmarks and drag cost.
# Screenshots and vivahead logs go to build/verification/ticket-02 by default.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification/ticket-02}"
mkdir -p "$OUT"

echo '== go test ./... =='
go test ./... -count=1

echo '== go vet ./... =='
go vet ./...

echo '== go tool viva vet ./... =='
go tool viva vet ./...

echo '== go test -tags vivahead ./... (artifacts -> '"$OUT"') =='
KART_ARTIFACT_DIR="$OUT" go test -tags vivahead ./... -count=1

echo '== layout / drag benchmarks =='
go test ./internal/tiling/ -bench . -benchmem -run '^$' -count=3

echo '== in-process drag move cost =='
go test ./internal/tilingui/ -run TestMeasureDragMoveCost -v -count=1
