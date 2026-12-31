#!/usr/bin/env bash
# Verify the ticket-04 waveform prototype: pure data-plane tests and
# benchmarks, Viva page/interaction tests through app.Driver and headless.Open,
# vivahead pixel snapshots, vet checks, allocation/frame measurements and the
# race detector. Artifacts go to build/verification/ticket-04 by default; set
# KART_ARTIFACT_DIR to archive them (the ticket doc uses
# docs/m0/artifacts/ticket-04).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification/ticket-04}"
# Other tickets' vivahead tests use the same KART_ARTIFACT_DIR variable; keep
# it out of their environment so only this ticket's snapshots land in $OUT.
unset KART_ARTIFACT_DIR
mkdir -p "$OUT"

echo '== go test ./... =='
go test ./... -count=1

echo '== go vet ./... =='
go vet ./...

echo '== go tool viva vet ./... =='
go tool viva vet ./...

echo '== go test -tags vivahead ./... =='
go test -tags vivahead ./... -count=1

echo '== waveformui vivahead walkthrough snapshots (artifacts -> '"$OUT"') =='
KART_ARTIFACT_DIR="$OUT" go test -tags vivahead ./internal/waveformui -run TestRenderedWalkthrough -count=1

echo '== waveform data-plane measurements =='
go test ./internal/waveform -run 'TestBufferDefaultCapacityAndMemoryBound|TestEnvelopeReusedScratchAllocsAndLatency' -v -count=1 | tee "$OUT/measure-waveform.txt"

echo '== waveform data-plane benchmarks =='
go test ./internal/waveform -run '^$' -bench . -benchmem -count=1 | tee "$OUT/bench-waveform.txt"

echo '== waveform chart draw/frame measurements =='
go test ./internal/waveformui -run 'TestDemoLoadFirstFrameBudget|TestDrawChartAllocationsAndCost|TestMeasureDriverPaint' -v -count=1 | tee "$OUT/measure-waveformui.txt"

echo '== waveform chart benchmarks =='
go test ./internal/waveformui -run '^$' -bench . -benchmem -count=1 | tee "$OUT/bench-waveformui.txt"

echo '== go test -race (waveform packages; perf budgets are build-tagged !race) =='
go test -race ./internal/waveform ./internal/waveformui -count=1

echo '== build prototype binaries =='
go build -o "$ROOT/build/proto-waveform" ./cmd/proto-waveform
go build -tags vivahead -o "$ROOT/build/proto-waveform-vivahead" ./cmd/proto-waveform
echo "DONE; artifacts in $OUT"
