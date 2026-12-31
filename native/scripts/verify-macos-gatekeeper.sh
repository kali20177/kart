#!/usr/bin/env bash
# Record what macOS actually does with the ad-hoc signed DMG and app: the
# bundle's codesign facts, a LaunchServices launch of a freshly copied bundle
# (no quarantine) and, on a second copy carrying com.apple.quarantine, the
# Gatekeeper assessment and an attempted LaunchServices open. Nothing here
# forges a result: if Gatekeeper blocks the quarantined copy, the log says so;
# if it launches, the log says that and the process is terminated. The ad-hoc
# signature is local only; approving the first launch is interactive.
#
# The "Open Anyway" / right-click override is an interactive GUI action and is
# NOT performed by this script; see docs/m0/ticket-07-platform-packaging.md
# for the manual steps.
#
# Usage: native/scripts/verify-macos-gatekeeper.sh [path/to/kart-<version>-darwin-arm64.dmg]
# Out:   $KART_PACKAGE_EVIDENCE/macos-gatekeeper*.txt
set -euo pipefail

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=package-lib.sh
source "$SELF_DIR/package-lib.sh"

[[ "$(uname -s)" == "Darwin" ]] || package_die "Gatekeeper checks need macOS"
package_require_tools python3 hdiutil xattr codesign spctl open pgrep
mkdir -p "$PACKAGE_EVIDENCE"

VERSION="$(toml_value app version)"
DMG="${1:-$PACKAGE_OUT/kart-$VERSION-darwin-arm64.dmg}"
[[ -f "$DMG" ]] || package_die "missing DMG $DMG (run scripts/package-macos.sh first)"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/kart-gatekeeper.XXXXXX")"
MOUNT="$WORK/mount"
PLAIN="$WORK/plain/KART.app"
QUAR="$WORK/quarantined/KART.app"
mkdir -p "$MOUNT" "$WORK/plain" "$WORK/quarantined"
cleanup() {
  if [[ -n "${PLAIN_PID:-}" ]] && kill -0 "$PLAIN_PID" 2>/dev/null; then kill "$PLAIN_PID" 2>/dev/null || true; fi
  if [[ -n "${QUAR_PID:-}" ]] && kill -0 "$QUAR_PID" 2>/dev/null; then kill "$QUAR_PID" 2>/dev/null || true; fi
  hdiutil detach "$MOUNT" >/dev/null 2>&1 || true
  case "$WORK" in */kart-gatekeeper.*) rm -rf "$WORK" ;; esac
}
trap cleanup EXIT

hdiutil attach "$DMG" -nobrowse -readonly -mountpoint "$MOUNT" -quiet
ditto "$MOUNT/KART.app" "$PLAIN"
ditto "$MOUNT/KART.app" "$QUAR"

OUT="$PACKAGE_EVIDENCE"
package_record "$OUT/macos-gatekeeper-dmg-xattr.txt" xattr -l "$DMG"
package_record "$OUT/macos-gatekeeper-dmg-spctl.txt" spctl --assess --type open --context context:primary-signature --verbose=4 "$DMG"
# Signature facts for the shipped bundle: a valid ad-hoc signature (Identifier
# dev.kart.native, hardened runtime) is what turns the "damaged" dialog into
# the "unidentified developer / Open Anyway" path. spctl still rejects it
# because there is no Developer ID certificate.
package_record "$OUT/macos-gatekeeper-codesign-app.txt" codesign -dv --verbose=4 "$PLAIN"
package_record "$OUT/macos-gatekeeper-codesign-verify.txt" codesign --verify --deep --strict --verbose=2 "$PLAIN"

# kart_pids lists this app's processes. /var is a symlink to /private/var on
# macOS and a quarantined copy runs from AppTranslocation, so match the bundle
# suffix instead of the temporary path the copy was made under.
kart_pids() {
  pgrep -f 'KART\.app/Contents/MacOS/kart' 2>/dev/null | sort -n || true
}
# launch_and_record LOG LABEL: open the bundle with LaunchServices, wait, and
# report the process that this open created (none if Gatekeeper refused).
# It records the actual command line, which for a quarantined copy may point
# into AppTranslocation.
launch_and_record() {
  local log="$1" label="$2" before after new pid command
  before="$(kart_pids)"
  if ! open -n "$3" >> "$log" 2>&1; then
    printf '[open exited non-zero]\n' >> "$log"
  fi
  sleep 3
  after="$(kart_pids)"
  new="$(comm -13 <(printf '%s\n' "$before") <(printf '%s\n' "$after") | head -1)"
  if [[ -n "$new" ]]; then
    pid="$new"
    command="$(ps -o command= -p "$pid" 2>/dev/null | sed 's/^ *//' || true)"
    printf 'launched=yes pid=%s command=%s\n' "$pid" "$command" >> "$log"
    kill "$pid" 2>/dev/null || true
  else
    printf 'launched=no (%s; see spctl result above; existing pids: %s)\n' "$label" "${before:-none}" >> "$log"
  fi
  sleep 1
}

# 1. A locally copied bundle has no quarantine attribute: LaunchServices opens it.
package_record "$OUT/macos-gatekeeper-plain-xattr.txt" xattr -l "$PLAIN"
package_record "$OUT/macos-gatekeeper-plain-spctl.txt" spctl --assess --type execute --verbose=4 "$PLAIN"
: > "$OUT/macos-gatekeeper-plain-open.txt"
launch_and_record "$OUT/macos-gatekeeper-plain-open.txt" "opened with open -n, no quarantine attribute" "$PLAIN"

# 2. A downloaded bundle carries com.apple.quarantine; Gatekeeper evaluates it.
xattr -w com.apple.quarantine "0083;$(date +%s);KART-ticket07;" "$QUAR"
package_record "$OUT/macos-gatekeeper-quarantined-xattr.txt" xattr -l "$QUAR"
package_record "$OUT/macos-gatekeeper-quarantined-codesign-verify.txt" codesign --verify --deep --strict --verbose=2 "$QUAR"
package_record "$OUT/macos-gatekeeper-quarantined-spctl.txt" spctl --assess --type execute --verbose=4 "$QUAR"
: > "$OUT/macos-gatekeeper-quarantined-open.txt"
launch_and_record "$OUT/macos-gatekeeper-quarantined-open.txt" "quarantined copy opened with open -n" "$QUAR"

echo "Gatekeeper evidence written to $OUT/macos-gatekeeper-*.txt"
