#!/usr/bin/env bash
# Shared helpers for scripts/package-*.sh. Source this file; do not run it.
#
# Environment:
#   KART_PACKAGE_OUT       where finished packages and evidence go (default native/build/packages)
#   KART_PACKAGE_EVIDENCE  where logs, manifests and verification output go (default $KART_PACKAGE_OUT/evidence)

set -euo pipefail

PACKAGE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PACKAGE_REPO="$(cd "$PACKAGE_ROOT/.." && pwd)"
PACKAGE_OUT="${KART_PACKAGE_OUT:-$PACKAGE_ROOT/build/packages}"
PACKAGE_EVIDENCE="${KART_PACKAGE_EVIDENCE:-$PACKAGE_OUT/evidence}"
PACKAGE_WORK=""

# Python is python3 on macOS/Linux; Windows Git Bash with setup-python may only
# provide `python`. Scripts invoke "$PACKAGE_PYTHON"; package_require_tools
# accepts the logical name python3.
if command -v python3 >/dev/null 2>&1; then
  PACKAGE_PYTHON="python3"
else
  PACKAGE_PYTHON="python"
fi

package_die() {
  printf 'package: %s\n' "$*" >&2
  exit 2
}

package_require_tools() {
  local tool
  for tool in "$@"; do
    if [[ "$tool" == "python3" ]]; then
      if ! command -v "$PACKAGE_PYTHON" >/dev/null 2>&1; then
        package_die "missing required tool 'python3' (or 'python') on PATH"
      fi
      continue
    fi
    if ! command -v "$tool" >/dev/null 2>&1; then
      package_die "missing required tool '$tool' on PATH"
    fi
  done
}

# toml_value SECTION KEY prints the string value for KEY in [SECTION] of
# native/viva.toml. It is a deliberately small reader: the release metadata is
# validated by internal/app/packaging_test.go and viva.toml is parsed strictly
# by `viva` itself, so this only needs to read plain string values.
toml_value() {
  "$PACKAGE_PYTHON" - "$PACKAGE_ROOT/viva.toml" "$1" "$2" <<'PY'
import re
import sys

path, section, key = sys.argv[1:4]
text = open(path, encoding="utf-8").read()
match = re.search(r"(?ms)^\[" + re.escape(section) + r"\]\s*\n(.*?)(?=^\[|\Z)", text)
if not match:
    sys.exit(f"viva.toml has no [{section}] table")
value = re.search(r'(?m)^\s*' + re.escape(key) + r'\s*=\s*"([^"]*)"', match.group(1))
if not value:
    sys.exit(f"viva.toml [{section}] has no string {key}")
print(value.group(1))
PY
}

package_prepare() {
  if [[ ! -f "$PACKAGE_REPO/LICENSE" ]]; then
    package_die "missing $PACKAGE_REPO/LICENSE"
  fi
  mkdir -p "$PACKAGE_OUT" "$PACKAGE_EVIDENCE"
  PACKAGE_WORK="$(mktemp -d "${TMPDIR:-/tmp}/kart-package.XXXXXX")"
  trap 'package_cleanup' EXIT
}

package_cleanup() {
  # Only remove a directory this script created with mktemp; never a path from elsewhere.
  case "${PACKAGE_WORK:-}" in
    */kart-package.*) rm -rf "$PACKAGE_WORK" ;;
  esac
}

# package_record FILE CMD...: run CMD, append its stdout/stderr and exit status
# to FILE, and never fail the caller. Used for facts like `spctl --assess` that
# are expected to reject an unsigned or ad-hoc-signed package.
package_record() {
  local out="$1"
  shift
  {
    printf '$'
    printf ' %q' "$@"
    printf '\n'
  } > "$out"
  set +e
  "$@" >> "$out" 2>&1
  local status=$?
  set -e
  printf '[exit %d]\n' "$status" >> "$out"
}

# package_sign_adhoc_app APP re-signs a macOS .app bundle in place with an
# ad-hoc signature: no developer certificate, no notarisation, valid only
# locally. Viva's own `--sign-identity -` cannot be used at build time because
# LICENSE and THIRD_PARTY_NOTICES.md are injected into Contents/Resources
# afterwards, which invalidates a signature taken before the injection; this
# helper therefore signs the final bundle. The flags match what Viva uses for
# an ad-hoc identity (hardened runtime, no timestamp). A quarantined copy then
# carries a valid bundle signature and macOS offers the standard "unidentified
# developer / Open Anyway" path instead of reporting it as damaged. Gatekeeper
# still blocks other Macs until the user approves that first launch.
package_sign_adhoc_app() {
  local app="$1"
  [[ -d "$app/Contents" ]] || package_die "not a macOS .app bundle: $app"
  package_require_tools codesign
  codesign --force --timestamp=none --options runtime --sign - "$app"
  codesign --verify --deep --strict "$app"
}

package_sha256() {
  "$PACKAGE_PYTHON" - "$1" <<'PY'
import hashlib
import sys

digest = hashlib.sha256()
with open(sys.argv[1], "rb") as handle:
    for chunk in iter(lambda: handle.read(1 << 20), b""):
        digest.update(chunk)
print(digest.hexdigest())
PY
}

# package_packaging runs the Python helper from the module root, where `go`
# and the module cache are available to `collect-notices`.
package_packaging() {
  ( cd "$PACKAGE_ROOT" && "$PACKAGE_PYTHON" scripts/packaging.py "$@" )
}
