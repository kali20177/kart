#!/usr/bin/env bash
# Measure the packaged macOS app as shipped: mount the ad-hoc signed DMG, copy
# KART.app out, then record launch-to-on-screen-window, idle physical footprint,
# idle CPU and the default window size for cold and hot launches.
#
# Usage: native/scripts/measure-package.sh [path/to/kart-<version>-darwin-arm64.dmg]
# Out:   $KART_PACKAGE_EVIDENCE/measure-package.{json,md,log}
# Env:   KART_COLD_TRIALS (3), KART_HOT_TRIALS (3), KART_IDLE_SECONDS (3)
set -euo pipefail

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=package-lib.sh
source "$SELF_DIR/package-lib.sh"

[[ "$(uname -s)" == "Darwin" ]] || package_die "the packaged-app measurement needs macOS (CGWindowList, footprint, vmmap)"
package_require_tools python3 hdiutil ditto swiftc
mkdir -p "$PACKAGE_EVIDENCE"

VERSION="$(toml_value app version)"
DMG="${1:-$PACKAGE_OUT/kart-$VERSION-darwin-arm64.dmg}"
[[ -f "$DMG" ]] || package_die "missing DMG $DMG (run scripts/package-macos.sh first)"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/kart-measure.XXXXXX")"
MOUNT="$WORK/mount"
mkdir -p "$MOUNT" "$WORK/app"
cleanup() {
  hdiutil detach "$MOUNT" >/dev/null 2>&1 || true
  case "$WORK" in */kart-measure.*) rm -rf "$WORK" ;; esac
}
trap cleanup EXIT

hdiutil attach "$DMG" -nobrowse -readonly -mountpoint "$MOUNT" -quiet
ditto "$MOUNT/KART.app" "$WORK/app/KART.app"
hdiutil detach "$MOUNT" -quiet

swiftc -O -o "$WORK/window-ready" "$PACKAGE_ROOT/scripts/window-ready.swift" 2> "$PACKAGE_EVIDENCE/window-ready-build.log"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/measure-package.py" \
  --app "$WORK/app/KART.app" --window-ready "$WORK/window-ready" --out "$PACKAGE_EVIDENCE" \
  --cold "${KART_COLD_TRIALS:-3}" --hot "${KART_HOT_TRIALS:-3}" --idle-seconds "${KART_IDLE_SECONDS:-3}" \
  2>&1 | tee "$PACKAGE_EVIDENCE/measure-package.log"
