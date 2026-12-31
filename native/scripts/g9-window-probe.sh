#!/bin/sh
# g9-window-probe.sh — one-command G9 real-window load probe.
#
#   ./scripts/g9-window-probe.sh                 # real window, full 10 minutes (refuses when locked)
#   G9_DURATION=15s ./scripts/g9-window-probe.sh # short real-window smoke (still needs an unlocked desktop)
#   ./scripts/g9-window-probe.sh headless        # CPU-side headless smoke; never certifies G9
#
# Real mode refuses to start when macOS reports CGSSessionScreenIsLocked=Yes:
# a locked or covered window makes Viva skip paints, so the only honest result
# would be "did not run". Unlock the desktop first, then rerun.
set -eu

MODE="${1:-real}"
if [ "$#" -gt 0 ]; then
	shift
fi

case "$(uname -s)" in
Darwin) ;;
*)
	if [ "$MODE" = "real" ]; then
		echo "g9: real-window G9 certification is only supported on macOS here; use 'headless' for a CPU smoke" >&2
		exit 3
	fi
	;;
esac

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
NATIVE_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
OUT_DIR="${G9_ARTIFACT_DIR:-$NATIVE_DIR/../docs/m0/artifacts/g9}"
mkdir -p "$OUT_DIR"

lock_state() {
	if command -v ioreg >/dev/null 2>&1; then
		ioreg -n Root -d1 2>/dev/null | grep -o '"CGSSessionScreenIsLocked"=[A-Za-z]*' | head -1 || true
	fi
}

{
	echo "date: $(date '+%Y-%m-%d %H:%M:%S %z')"
	echo "mode: $MODE"
	echo "lock: $(lock_state)"
	echo "sw_vers: $(sw_vers 2>/dev/null | tr '\n' ' ' || true)"
	echo "go: $(go version)"
} | tee "$OUT_DIR/environment.txt"

if [ "$MODE" = "real" ]; then
	LOCK=$(lock_state)
	case "$LOCK" in
	*"=No") ;;
	*)
		echo "g9: refusing real-window run: desktop lock state is '${LOCK:-unknown}' (need CGSSessionScreenIsLocked=No)." >&2
		echo "g9: unlock the desktop and rerun ./scripts/g9-window-probe.sh; no window was opened." >&2
		exit 3
		;;
	esac
fi

cd "$NATIVE_DIR"
go build -o build/probe-window-load ./cmd/probe-window-load
shasum -a 256 build/probe-window-load 2>/dev/null | tee -a "$OUT_DIR/environment.txt" || true

if [ "$MODE" = "headless" ]; then
	DURATION="${G9_DURATION:-15s}"
	VIVA_TRACE=1 ./build/probe-window-load -headless \
		-duration "$DURATION" -settle "${G9_SETTLE:-1s}" \
		-sample-every "${G9_SAMPLE_EVERY:-5s}" \
		-out "$OUT_DIR/headless-${DURATION}.json" \
		-trace-file "$OUT_DIR/headless-${DURATION}-trace.log" "$@"
else
	VIVA_TRACE=1 ./build/probe-window-load \
		-duration "${G9_DURATION:-10m}" -settle "${G9_SETTLE:-2s}" \
		-sample-every "${G9_SAMPLE_EVERY:-10s}" \
		-out "$OUT_DIR/result.json" \
		-trace-file "$OUT_DIR/trace.log" "$@"
fi
