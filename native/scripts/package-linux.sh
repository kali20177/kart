#!/usr/bin/env bash
# Build the unsigned KART Ubuntu amd64 .deb.
#
# `viva package --target linux --arch amd64 --format deb --no-sign` builds the
# amd64 program and the package; this script extracts the built program to read
# its module list (`go version -m`), generates THIRD_PARTY_NOTICES.md, injects
# the licence, notices and a Debian copyright file into the .deb, and verifies
# the archive structure, control fields and md5sums. It runs on macOS and Linux
# (the .deb is a pure ar + tar.gz archive, rewritten with the Python helper).
# It does not install or run the .deb: that needs an Ubuntu host (see
# docs/m0/ticket-07-platform-packaging.md).
#
# Usage: native/scripts/package-linux.sh
# Out:   $KART_PACKAGE_OUT/kart_<version>_amd64.deb
#        $KART_PACKAGE_EVIDENCE/linux-* (logs, verification JSON, control)
set -euo pipefail

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=package-lib.sh
source "$SELF_DIR/package-lib.sh"

package_require_tools go python3
package_prepare

EVIDENCE="$PACKAGE_EVIDENCE"
VERSION="$(toml_value app version)"
ID="$(toml_value app id)"
RAW="$PACKAGE_ROOT/build/kart_${VERSION}_amd64.deb"
FINAL="$PACKAGE_OUT/kart_${VERSION}_amd64.deb"
TMP="$PACKAGE_WORK/linux"
mkdir -p "$TMP"

echo "== go tool viva package --target linux --arch amd64 --format deb --no-sign =="
(
  cd "$PACKAGE_ROOT"
  go tool viva package --target linux --arch amd64 --format deb --no-sign
) 2>&1 | tee "$EVIDENCE/linux-build.log"
[[ -f "$RAW" ]] || package_die "expected $RAW was not produced"
RAW_SHA="$(package_sha256 "$RAW")"
printf '%s  %s\n' "$RAW_SHA" "$(basename "$RAW")" > "$EVIDENCE/linux-raw-deb-sha256.txt"

"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" extract-deb --deb "$RAW" --member usr/bin/kart \
  --output "$TMP/kart-linux-amd64" 2>&1 | tee -a "$EVIDENCE/linux-build.log"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" collect-notices --binary "$TMP/kart-linux-amd64" \
  --license "$PACKAGE_REPO/LICENSE" --output "$TMP/THIRD_PARTY_NOTICES.md" 2>&1 | tee -a "$EVIDENCE/linux-build.log"
rm -f "$FINAL"
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" inject-deb --input "$RAW" --output "$FINAL" \
  --license "$PACKAGE_REPO/LICENSE" --notices "$TMP/THIRD_PARTY_NOTICES.md" --package kart \
  2>&1 | tee -a "$EVIDENCE/linux-build.log"

"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" verify-deb --deb "$FINAL" --expect-package kart \
  --expect-version "$VERSION" --expect-arch amd64 --expect-depends "zenity | kdialog" \
  --require-notices "github.com/vivaui/viva v$(
    cd "$PACKAGE_ROOT" && go list -m -f '{{.Version}}' github.com/vivaui/viva
  )" --license "$PACKAGE_REPO/LICENSE" > "$EVIDENCE/linux-deb-verify.json"

# Human-readable copies of the facts that matter in review.
"$PACKAGE_PYTHON" - "$EVIDENCE/linux-deb-verify.json" > "$EVIDENCE/linux-deb-control.txt" <<'PY'
import json
import sys

facts = json.load(open(sys.argv[1], encoding="utf-8"))
for key in ("Package", "Version", "Architecture", "Maintainer", "Installed-Size", "Depends", "Recommends", "Section", "Priority", "Homepage", "Description"):
    if key in facts["fields"]:
        print(f"{key}: {facts['fields'][key]}")
PY
"$PACKAGE_PYTHON" "$PACKAGE_ROOT/scripts/packaging.py" extract-deb --deb "$FINAL" \
  --member usr/share/applications/dev.kart.native.desktop --output "$EVIDENCE/linux-desktop-entry.txt" >/dev/null
printf '%s\n' "--- files in data.tar.gz ---" > "$EVIDENCE/linux-deb-files.txt"
"$PACKAGE_PYTHON" - "$EVIDENCE/linux-deb-verify.json" >> "$EVIDENCE/linux-deb-files.txt" <<'PY'
import json
import sys

facts = json.load(open(sys.argv[1], encoding="utf-8"))
for entry in facts["files"]:
    print(f"{entry['mode']} {entry['size']:>10}  {entry['path']}")
PY
cp "$TMP/THIRD_PARTY_NOTICES.md" "$EVIDENCE/linux-third-party-notices.md"

if command -v dpkg-deb >/dev/null 2>&1; then
  package_record "$EVIDENCE/linux-dpkg-deb-info.txt" dpkg-deb --info "$FINAL"
  package_record "$EVIDENCE/linux-dpkg-deb-contents.txt" dpkg-deb --contents "$FINAL"
else
  printf '%s\n' "dpkg-deb is not installed on this host; structure and md5sums were checked by scripts/packaging.py only." \
    > "$EVIDENCE/linux-dpkg-deb-info.txt"
fi

"$PACKAGE_PYTHON" - "$EVIDENCE/linux-manifest.json" "$FINAL" "$VERSION" "$ID" "$RAW_SHA" <<'PY'
import hashlib
import json
import platform
import subprocess
import sys
from pathlib import Path

out, deb, version, app_id, raw_sha = sys.argv[1:6]
deb = Path(deb)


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
    "target": "linux/amd64",
    "platform": "Ubuntu 22.04, 24.04, 26.04 amd64",
    "signed": False,
    "version": version,
    "appId": app_id,
    "deb": {"file": deb.name, "bytes": deb.stat().st_size, "sha256": sha256(deb)},
    "rawDeb": {"file": f"kart_{version}_amd64.deb", "sha256": raw_sha},
    "builtOn": platform.platform(),
    "go": command("go", "version"),
    "verified": "archive structure, control fields, file list and md5sums (scripts/packaging.py verify-deb); install and launch on Ubuntu are NOT verified",
    "instructions": "Build: native/scripts/package-linux.sh. Install on Ubuntu: sudo apt install ./" + deb.name,
}
Path(out).write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(json.dumps(manifest, ensure_ascii=False, indent=2))
PY

echo "Linux package: $FINAL"
