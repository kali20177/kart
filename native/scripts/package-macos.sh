#!/usr/bin/env bash
# Build the KART macOS arm64 DMG, ad-hoc signed for local first launch.
#
# `viva package --format app --no-sign` builds the bundle; this script then
# injects LICENSE and THIRD_PARTY_NOTICES.md into Contents/Resources (viva
# package has no extra-file option for macOS), re-signs the final bundle ad hoc
# so the signature seals the injected resources, builds the read-only DMG with
# hdiutil, mounts it, verifies the contents and launches a copy from a path
# containing spaces and Chinese characters to confirm an on-screen window.
# Ad hoc means no developer certificate and no notarisation: Gatekeeper still
# makes the user approve the first launch of a downloaded copy.
#
# Usage: native/scripts/package-macos.sh
# Host:  macOS arm64 with the Go toolchain and Xcode Command Line Tools.
# Out:   $KART_PACKAGE_OUT/kart-<version>-darwin-arm64.dmg
#        $KART_PACKAGE_EVIDENCE/macos-* (logs, verification JSON, checks)
set -euo pipefail

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=package-lib.sh
source "$SELF_DIR/package-lib.sh"

[[ "$(uname -s)" == "Darwin" ]] || package_die "macOS packaging needs macOS (hdiutil and the AppKit toolchain)"
[[ "$(uname -m)" == "arm64" ]] || package_die "the release target is macOS 12+ arm64; run this on an Apple Silicon Mac"
package_require_tools go python3 hdiutil codesign spctl
package_prepare

EVIDENCE="$PACKAGE_EVIDENCE"
VERSION="$(toml_value app version)"
ID="$(toml_value app id)"
STEM="kart-$VERSION-darwin-arm64"
APP="$PACKAGE_ROOT/build/KART.app"
STAGE="$PACKAGE_WORK/app"
DMG="$PACKAGE_OUT/$STEM.dmg"

echo "== go tool viva package --format app --no-sign =="
(
  cd "$PACKAGE_ROOT"
  go tool viva package --format app --no-sign
) 2>&1 | tee "$EVIDENCE/macos-build.log"
[[ -d "$APP" ]] || package_die "expected bundle $APP was not produced"

mkdir -p "$STAGE"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" collect-notices \
  --binary "$APP/Contents/MacOS/kart" --license "$PACKAGE_REPO/LICENSE" \
  --output "$STAGE/THIRD_PARTY_NOTICES.md" 2>&1 | tee -a "$EVIDENCE/macos-build.log"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" inject-app \
  --app "$APP" --license "$PACKAGE_REPO/LICENSE" --notices "$STAGE/THIRD_PARTY_NOTICES.md" \
  2>&1 | tee -a "$EVIDENCE/macos-build.log"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" verify-app \
  --app "$APP" --expect-version "$VERSION" --expect-id "$ID" --expect-min-system "12.0" \
  --license "$PACKAGE_REPO/LICENSE" > "$EVIDENCE/macos-app-verify.json"

# Ad-hoc sign the bundle *after* the notices are injected so the signature
# seals them, and before the DMG is built so the DMG ships the signed bundle.
# Without this the executable only has the linker's ad-hoc stub (Identifier
# a.out, Info.plist not bound) and macOS reports a quarantined copy as damaged.
echo "== ad-hoc sign and verify KART.app =="
package_sign_adhoc_app "$APP" 2>&1 | tee -a "$EVIDENCE/macos-build.log"

# The DMG holds the bundle and the conventional /Applications shortcut.
DMG_STAGE="$PACKAGE_WORK/dmg"
mkdir -p "$DMG_STAGE"
cp -R "$APP" "$DMG_STAGE/KART.app"
ln -s /Applications "$DMG_STAGE/Applications"
rm -f "$DMG"
hdiutil create -quiet -volname "KART" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG" 2>&1 | tee -a "$EVIDENCE/macos-build.log"
[[ -f "$DMG" ]] || package_die "hdiutil did not write $DMG"

MOUNT="$PACKAGE_WORK/mount"
COPY_ROOT="$PACKAGE_WORK/copy root 冒烟"
mkdir -p "$MOUNT" "$COPY_ROOT/安装 目录"
cleanup_mount() {
  hdiutil detach "$MOUNT" >/dev/null 2>&1 || true
}
trap 'cleanup_mount; package_cleanup' EXIT

hdiutil attach "$DMG" -nobrowse -readonly -mountpoint "$MOUNT" -quiet
( cd "$MOUNT" && find . -maxdepth 4 -print | sort ) > "$EVIDENCE/macos-dmg-contents.txt"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" verify-app \
  --app "$MOUNT/KART.app" --expect-version "$VERSION" --expect-id "$ID" --expect-min-system "12.0" \
  --license "$PACKAGE_REPO/LICENSE" > "$EVIDENCE/macos-dmg-app-verify.json"

# Copy to a directory whose name has spaces and Chinese characters, then launch
# the copied program directly (not through LaunchServices) and require an
# on-screen layer-0 window on the WindowServer.
ditto "$MOUNT/KART.app" "$COPY_ROOT/安装 目录/KART.app"
"$PACKAGE_ROOT/scripts/check-window.sh" "$COPY_ROOT/安装 目录/KART.app/Contents/MacOS/kart" \
  > "$EVIDENCE/macos-copy-window.txt" 2>&1
VIVA_SOFTWARE_RENDERING=1 "$PACKAGE_ROOT/scripts/check-window.sh" \
  "$COPY_ROOT/安装 目录/KART.app/Contents/MacOS/kart" > "$EVIDENCE/macos-copy-window-cpu.txt" 2>&1

# Gatekeeper and signature facts: the bundle carries a valid ad-hoc signature
# but no Developer ID, so spctl still rejects it on a machine other than the
# one that built it. These commands are read-only assessments; the first-launch
# approval is a user action and is not faked here.
package_record "$EVIDENCE/macos-codesign-app.txt" codesign -dv --verbose=4 "$COPY_ROOT/安装 目录/KART.app"
package_record "$EVIDENCE/macos-codesign-verify.txt" codesign --verify --deep --strict --verbose=2 "$COPY_ROOT/安装 目录/KART.app"
package_record "$EVIDENCE/macos-spctl-app.txt" spctl --assess --type execute --verbose=4 "$COPY_ROOT/安装 目录/KART.app"
package_record "$EVIDENCE/macos-spctl-dmg.txt" spctl --assess --type open --context context:primary-signature --verbose=4 "$DMG"

# Dump the plist and the resource listing as evidence.
plutil -p "$COPY_ROOT/安装 目录/KART.app/Contents/Info.plist" > "$EVIDENCE/macos-info-plist.txt"
( cd "$COPY_ROOT/安装 目录/KART.app" && find . -type f -print | sort ) > "$EVIDENCE/macos-app-files.txt"
( cd "$COPY_ROOT/安装 目录/KART.app/Contents/Resources" && shasum -a 256 LICENSE THIRD_PARTY_NOTICES.md AppIcon.icns ) \
  > "$EVIDENCE/macos-resource-sha256.txt"

# One JSON manifest: what was built, from which commit, and the hashes that
# identify the uploaded artifact (the DMG itself is not committed).
"$PACKAGE_PYTHON" - "$EVIDENCE/macos-manifest.json" "$DMG" "$APP" "$VERSION" "$ID" <<'PY'
import hashlib
import json
import os
import platform
import subprocess
import sys
from pathlib import Path

out, dmg, app, version, app_id = sys.argv[1:6]
dmg, app = Path(dmg), Path(app)


def sha256(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def tree_bytes(root):
    return sum(os.path.getsize(os.path.join(directory, name)) for directory, _, names in os.walk(root) for name in names)


def command(*args):
    try:
        return subprocess.run(args, capture_output=True, text=True, timeout=20).stdout.strip()
    except Exception as exc:  # a missing tool is recorded, never invented
        return f"unavailable: {exc}"


manifest = {
    "target": "darwin/arm64",
    "platform": "macOS 12+ (LSMinimumSystemVersion 12.0)",
    # signed=false: no Developer ID certificate and no notarisation. The final
    # bundle does carry an ad-hoc signature, recorded as signing=ad-hoc, so
    # Gatekeeper's first-launch dialog offers the user an approval path.
    "signed": False,
    "signing": "ad-hoc",
    "notarized": False,
    "version": version,
    "appId": app_id,
    "dmg": {"file": dmg.name, "bytes": dmg.stat().st_size, "sha256": sha256(dmg)},
    "app": {
        "file": app.name,
        "bytes": tree_bytes(app),
        "binaryBytes": (app / "Contents/MacOS/kart").stat().st_size,
        "binarySha256": sha256(app / "Contents/MacOS/kart"),
    },
    "host": {
        "machine": platform.machine(),
        "system": platform.platform(),
        "go": command("go", "version"),
    },
    "instructions": "Build: native/scripts/package-macos.sh. The DMG is produced by hdiutil from the bundle viva package built; LICENSE and THIRD_PARTY_NOTICES.md are injected into Contents/Resources first and the bundle is then re-signed ad hoc (codesign --sign -). Ad hoc is local only: Gatekeeper still requires the user to approve the first launch of a downloaded copy.",
}
Path(out).write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(json.dumps(manifest, ensure_ascii=False, indent=2))
PY

echo "macOS package: $DMG"
