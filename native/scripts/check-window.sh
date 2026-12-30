#!/usr/bin/env bash
# Confirm that the built app puts a real, on-screen native window on the macOS
# WindowServer (owner "kart", layer 0, is on screen). Reads the window list
# through CoreGraphics via swift; owner/pid/layer/bounds need no screen-recording
# permission. The window is opened for about two seconds.
#
# Usage: native/scripts/check-window.sh [path-to-kart]   (default build/kart)
#        Build first with `go tool viva build`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${1:-$ROOT/build/kart}"
if [[ ! -x "$BIN" ]]; then
  echo "missing executable: $BIN (run \`go tool viva build\` first)" >&2
  exit 2
fi
if ! command -v swift >/dev/null 2>&1; then
  echo "swift not found; cannot read the CoreGraphics window list on this machine" >&2
  exit 2
fi

"$BIN" &
app_pid=$!
trap 'kill "$app_pid" 2>/dev/null || true; wait "$app_pid" 2>/dev/null || true' EXIT
sleep 1.5
if ! kill -0 "$app_pid" 2>/dev/null; then
  echo "kart exited before the window check (pid $app_pid)" >&2
  exit 1
fi

KART_CHECK_PID="$app_pid" swift -e '
import CoreGraphics
import Foundation
let target = Int(ProcessInfo.processInfo.environment["KART_CHECK_PID"] ?? "-1") ?? -1
let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
var found = false
for window in list {
  guard (window[kCGWindowOwnerPID as String] as? Int ?? -1) == target else { continue }
  let owner = window[kCGWindowOwnerName as String] as? String ?? ""
  let name = window[kCGWindowName as String] as? String ?? ""
  let layer = window[kCGWindowLayer as String] as? Int ?? -1
  let onscreen = window[kCGWindowIsOnscreen as String] as? Int ?? 0
  let bounds = window[kCGWindowBounds as String] as? [String: Any] ?? [:]
  print("owner=\(owner) pid=\(target) name=\(name) layer=\(layer) onscreen=\(onscreen) width=\(bounds["Width"] ?? "") height=\(bounds["Height"] ?? "")")
  if layer == 0 && onscreen == 1 { found = true }
}
if !found {
  FileHandle.standardError.write(Data("no on-screen layer-0 window for pid \(target)\n".utf8))
  exit(1)
}
'
