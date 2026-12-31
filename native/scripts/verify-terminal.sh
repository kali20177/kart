#!/usr/bin/env bash
# Ticket 03 (M0) repeatable verification: cvt terminal, PTY, vim/nano and the
# Viva Canvas prototype.
#
# Runs gofmt, the ordinary test suite, the race detector on the new packages,
# both vet passes, the frame/memory metric test, the vivahead pixel snapshot
# test and the vivahead e2e prototype script (real shell, vim, nano, IME,
# screenshots). macOS arm64 is the certified target; Windows/Linux are not
# certified by this script.
#
# Usage: native/scripts/verify-terminal.sh
# Artifacts: build/terminal-verification/ (git-ignored); override with
#            KART_ARTIFACT_DIR=/some/dir (e.g. docs/m0/artifacts/ticket-03).
# Requires: Go 1.26+, vim and nano on PATH for the e2e script (skipped if
#           missing), Unix /bin/sh PTY.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/terminal-verification}"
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

echo "== go test -race ./internal/terminal ./internal/proto =="
go test -race ./internal/terminal ./internal/proto -count=1

echo "== go vet ./... =="
go vet ./...

echo "== go tool viva vet ./... =="
go tool viva vet ./...

echo "== frame timing and memory metrics =="
go test ./internal/proto -run TestTerminalFrameTimingAndMemory -count=1 -v

echo "== kernel benchmarks =="
go test ./internal/terminal -run '^$' -bench 'BenchmarkKernel' -benchmem -count=1

echo "== vivahead pixel snapshots (cvt grid, colors, wide Chinese, cursor, selection, alt-screen) =="
KART_ARTIFACT_DIR="$OUT" go test -tags vivahead ./internal/proto -run TestCanvasPixelsCoverColoredOutputWideChineseCursorAndSelection -count=1 -v

echo "== vivahead terminal e2e (real PTY shell, vim, nano, IME, screenshots) =="
KART_ARTIFACT_DIR="$OUT" go test ./e2e -run TestVivaheadTerminalPrototype -count=1 -v

echo
echo "verify-terminal: PASS"
echo "artifacts:"
ls -lh "$OUT"
