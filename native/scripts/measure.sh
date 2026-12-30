#!/usr/bin/env bash
# Build the release binary with Viva and measure the real window:
# cold start to first paint, idle memory (macOS physical footprint) and idle CPU,
# for the default renderer and for the CPU fallback (VIVA_SOFTWARE_RENDERING=1).
#
# Usage: native/scripts/measure.sh
# Artifacts: native/build/verification/measure.{json,md}, native/build/kart
# This opens a real window for a few seconds per trial. Run it on a quiet machine.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${KART_ARTIFACT_DIR:-$ROOT/build/verification}"
mkdir -p "$OUT"

if [[ "${SKIP_BUILD:-0}" != "1" ]]; then
  echo "== go tool viva build =="
  go tool viva build 2>&1 | tee "$OUT/build.log"
fi

python3 "$ROOT/scripts/measure.py" "$ROOT/build/kart" "$OUT"
