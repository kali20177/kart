#!/usr/bin/env bash
# Build the unsigned KART Windows x64 NSIS installer.
#
# `viva package --target windows --arch amd64 --format nsis --no-sign` needs
# makensis (NSIS 3). Viva documents that the Homebrew makensis crashes on Apple
# Silicon, so this script refuses that host; build on Linux or Windows. LICENSE
# and THIRD_PARTY_NOTICES.md are shipped beside the program with viva's
# Windows-only --file option (also installed by the uninstaller).
#
# This script was NOT run on this ticket's macOS arm64 host (no makensis, and
# the Homebrew build is known to crash). See docs/m0/ticket-07-platform-packaging.md.
#
# Usage: native/scripts/package-windows.sh
# Host:  Linux or Windows with `makensis` on PATH and Go 1.26+.
# Out:   $KART_PACKAGE_OUT/kart-<version>-windows-amd64-setup.exe
#        $KART_PACKAGE_EVIDENCE/windows-* (logs, manifest)
set -euo pipefail

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=package-lib.sh
source "$SELF_DIR/package-lib.sh"

if [[ "$(uname -s)" == "Darwin" && "$(uname -m)" == "arm64" ]]; then
  package_die "Viva documents that the Homebrew makensis crashes on Apple Silicon; build the NSIS installer on Linux or Windows (Ubuntu: sudo apt-get install nsis; Windows: winget install NSIS.NSIS)"
fi
package_require_tools go python3
if ! command -v makensis >/dev/null 2>&1; then
  package_die "makensis (NSIS) is not installed; Linux: sudo apt-get install nsis; Windows: winget install NSIS.NSIS"
fi
package_prepare

EVIDENCE="$PACKAGE_EVIDENCE"
VERSION="$(toml_value app version)"
ID="$(toml_value app id)"
EXE="$PACKAGE_ROOT/build/kart-windows-amd64.exe"
INSTALLER="$PACKAGE_ROOT/build/kart-$VERSION-windows-amd64-setup.exe"
FINAL="$PACKAGE_OUT/kart-$VERSION-windows-amd64-setup.exe"
TMP="$PACKAGE_WORK/windows"
mkdir -p "$TMP"

echo "== go tool viva build --target windows --arch amd64 =="
(
  cd "$PACKAGE_ROOT"
  go tool viva build --target windows --arch amd64
) 2>&1 | tee "$EVIDENCE/windows-build.log"
# viva names the program with the target suffix only for a cross build; on a
# Windows host the same command writes build/kart.exe.
if [[ ! -f "$EXE" ]]; then
  EXE="$PACKAGE_ROOT/build/kart.exe"
fi
[[ -f "$EXE" ]] || package_die "expected $PACKAGE_ROOT/build/kart-windows-amd64.exe or build/kart.exe was not produced"

"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" collect-notices --binary "$EXE" \
  --license "$PACKAGE_REPO/LICENSE" --output "$TMP/THIRD_PARTY_NOTICES.md" 2>&1 | tee -a "$EVIDENCE/windows-build.log"
cp "$PACKAGE_REPO/LICENSE" "$TMP/LICENSE.txt"
rm -f "$INSTALLER" "$FINAL"

echo "== go tool viva package --target windows --arch amd64 --format nsis --no-sign =="
(
  cd "$PACKAGE_ROOT"
  go tool viva package --target windows --arch amd64 --format nsis --no-sign \
    --file "$TMP/LICENSE.txt=LICENSE.txt" \
    --file "$TMP/THIRD_PARTY_NOTICES.md=THIRD_PARTY_NOTICES.md"
) 2>&1 | tee -a "$EVIDENCE/windows-build.log"
[[ -f "$INSTALLER" ]] || package_die "expected $INSTALLER was not produced"
cp "$INSTALLER" "$FINAL"

# Optional content checks with tools that may exist on the build host.
if command -v 7z >/dev/null 2>&1; then
  package_record "$EVIDENCE/windows-7z-list.txt" 7z l "$FINAL"
elif command -v 7zz >/dev/null 2>&1; then
  package_record "$EVIDENCE/windows-7z-list.txt" 7zz l "$FINAL"
fi
if command -v powershell.exe >/dev/null 2>&1; then
  package_record "$EVIDENCE/windows-authenticode.txt" powershell.exe -NoProfile -Command \
    "Get-AuthenticodeSignature -LiteralPath '$(cygpath -w "$FINAL" 2>/dev/null || printf '%s' "$FINAL")' | Format-List"
fi

"$PACKAGE_PYTHON" - "$EVIDENCE/windows-manifest.json" "$FINAL" "$EXE" "$VERSION" "$ID" <<'PY'
import hashlib
import json
import platform
import subprocess
import sys
from pathlib import Path

out, installer, program, version, app_id = sys.argv[1:6]
installer, program = Path(installer), Path(program)


def sha256(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def command(*args):
    try:
        return subprocess.run(args, capture_output=True, text=True, timeout=20).stdout.strip()
    except Exception as exc:
        return f"unavailable: {exc}"


manifest = {
    "target": "windows/amd64",
    "platform": "Windows 10/11 x64",
    "signed": False,
    "version": version,
    "appId": app_id,
    "installer": {"file": installer.name, "bytes": installer.stat().st_size, "sha256": sha256(installer)},
    "program": {"file": program.name, "bytes": program.stat().st_size, "sha256": sha256(program)},
    "builtOn": platform.platform(),
    "go": command("go", "version"),
    "extraFiles": ["LICENSE.txt", "THIRD_PARTY_NOTICES.md"],
    "verified": "built by viva package; runtime, SmartScreen and installation are NOT verified by this script",
    "instructions": "Build: native/scripts/package-windows.sh. Run the installer; Windows SmartScreen warns because it is unsigned.",
}
Path(out).write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(json.dumps(manifest, ensure_ascii=False, indent=2))
PY

echo "Windows installer: $FINAL"
