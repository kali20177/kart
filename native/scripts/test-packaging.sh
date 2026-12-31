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
go test ./internal/app -run 'TestReleaseManifest|TestReleaseIcon|TestMinimumPlatforms|TestLinuxPackageMetadata|TestWindowSizeBaseline' -count=1

echo "== helper syntax =="
for script in scripts/package-lib.sh scripts/package-macos.sh scripts/package-linux.sh scripts/package-windows.sh \
              scripts/verify-macos-gatekeeper.sh scripts/measure-package.sh scripts/test-packaging.sh; do
  bash -n "$script"
done
"$PYTHON" -m py_compile scripts/packaging.py scripts/measure-package.py

echo "packaging checks ok"
