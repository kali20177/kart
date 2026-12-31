#!/usr/bin/env bash
# Fast checks for the packaging configuration and helpers. These do not build
# a package: they pin the release metadata, self-test the .deb rewriter, check
# the helpers compile and syntax-check the shell scripts.
#
# Usage: native/scripts/test-packaging.sh   (from any directory)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if command -v python3 >/dev/null 2>&1; then
  PYTHON=python3
else
  PYTHON=python
fi

echo "== packaging.py self-test =="
"$PYTHON" scripts/packaging.py self-test

echo "== Go release metadata tests =="
go test ./internal/app -run 'TestReleaseManifest|TestReleaseIcon|TestMinimumPlatforms|TestLinuxPackageMetadata|TestWindowSizeBaseline|TestMacOSPackageAdHocSignsFinalBundle' -count=1

# The ad-hoc signing helper is real codesign work, so its self-test only runs
# where codesign exists. It signs a throwaway bundle (never the product) and
# checks that the result is a valid bundle signature with the bundle's own
# identifier and the hardened runtime flag, not the linker's "a.out" stub.
echo "== macOS ad-hoc signing helper self-test =="
if [[ "$(uname -s)" == "Darwin" ]] && command -v codesign >/dev/null 2>&1; then
  # shellcheck source=package-lib.sh
  source scripts/package-lib.sh
  SIGN_TEST="$(mktemp -d "${TMPDIR:-/tmp}/kart-sign-selftest.XXXXXX")"
  trap 'rm -rf "$SIGN_TEST"' EXIT
  SIGN_APP="$SIGN_TEST/KART.app"
  mkdir -p "$SIGN_APP/Contents/MacOS" "$SIGN_APP/Contents/Resources"
  cp /bin/echo "$SIGN_APP/Contents/MacOS/kart"
  chmod +x "$SIGN_APP/Contents/MacOS/kart"
  cat > "$SIGN_APP/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key><string>kart</string>
  <key>CFBundleIdentifier</key><string>dev.kart.native.selftest</string>
  <key>CFBundleName</key><string>KART</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.0.0</string>
  <key>CFBundleVersion</key><string>0.0.0</string>
</dict>
</plist>
PLIST
  printf 'notice\n' > "$SIGN_APP/Contents/Resources/LICENSE"
  package_sign_adhoc_app "$SIGN_APP"
  facts="$(codesign -dv --verbose=4 "$SIGN_APP" 2>&1)"
  grep -q 'Identifier=dev.kart.native.selftest' <<<"$facts" || {
    printf 'ad-hoc signature did not bind the bundle identifier:\n%s\n' "$facts" >&2
    exit 1
  }
  grep -q 'Signature=adhoc' <<<"$facts" || {
    printf 'signature is not ad hoc:\n%s\n' "$facts" >&2
    exit 1
  }
  grep -q 'flags=.*runtime' <<<"$facts" || {
    printf 'hardened runtime flag is missing:\n%s\n' "$facts" >&2
    exit 1
  }
  grep -qE 'Sealed Resources version=2 .*files=[1-9]' <<<"$facts" || {
    printf 'resources were not sealed:\n%s\n' "$facts" >&2
    exit 1
  }
else
  echo "skipped: codesign is only available on macOS"
fi

echo "== helper syntax =="
for script in scripts/package-lib.sh scripts/package-macos.sh scripts/package-linux.sh scripts/package-windows.sh \
              scripts/verify-macos-gatekeeper.sh scripts/measure-package.sh scripts/test-packaging.sh; do
  bash -n "$script"
done
"$PYTHON" -m py_compile scripts/packaging.py scripts/measure-package.py

echo "packaging checks ok"
