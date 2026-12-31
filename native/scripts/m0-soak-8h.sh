#!/usr/bin/env bash
# KART M0 G11 8-hour soak harness.
#
#   ./scripts/m0-soak-8h.sh start   [--dir DIR] [--duration 8h] [--sample-every 60s] ...
#   ./scripts/m0-soak-8h.sh status  [--dir DIR]
#   ./scripts/m0-soak-8h.sh summary [--dir DIR]
#   ./scripts/m0-soak-8h.sh stop    [--dir DIR]
#
# `start` builds cmd/probe-load and launches `probe-load soak` in a new session
# (python3 start_new_session, equivalent to setsid; falls back to plain nohup)
# so the process keeps running after the invoking shell/agent exits. All
# state goes to DIR (default /tmp/kart-m0-soak-8h, outside the worktree):
#   soak-samples.jsonl  one JSON sample per sample interval (flushed per line)
#   soak-meta.json      pid/start/planned end/configuration
#   soak-final.json     written only at graceful exit (complete or stopped)
#   heap.pprof          final heap profile; heap-<time>.pprof periodically
#   soak.stdout.log / soak.stderr.log
#
# `summary` reads whatever exists (even after an interruption or a truncated
# last JSONL line) and writes DIR/soak-summary.json. A run is reported as
# complete_8h only when final.json says complete and >= 8 h elapsed.
#
# The probe is measurement scaffolding: it has no Viva window thread and does
# not exercise multi-session connect/disconnect/record/send or a real serial
# port, so it cannot certify G11 by itself.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

CMD="${1:-}"
if [ "$#" -gt 0 ]; then shift; fi

DIR="${KART_SOAK_DIR:-/tmp/kart-m0-soak-8h}"
DURATION="${KART_SOAK_DURATION:-8h}"
SAMPLE_EVERY="${KART_SOAK_SAMPLE_EVERY:-60s}"
RATE="${KART_SOAK_RATE:-1048576}"
INTERVAL="${KART_SOAK_INTERVAL:-20ms}"
HEAP_EVERY="${KART_SOAK_HEAP_EVERY:-1h}"
CHURN="${KART_SOAK_CHURN:-1000}"
LOAD_TERMINAL="${KART_SOAK_LOAD_TERMINAL:-true}"
STOP_TIMEOUT="${KART_SOAK_STOP_TIMEOUT:-30}"
BIN="${KART_PROBE_BINARY:-$ROOT/build/probe-load}"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --dir) DIR="$2"; shift 2 ;;
    --duration) DURATION="$2"; shift 2 ;;
    --sample-every) SAMPLE_EVERY="$2"; shift 2 ;;
    --rate) RATE="$2"; shift 2 ;;
    --interval) INTERVAL="$2"; shift 2 ;;
    --heap-profile-every) HEAP_EVERY="$2"; shift 2 ;;
    --churn) CHURN="$2"; shift 2 ;;
    --stop-timeout) STOP_TIMEOUT="$2"; shift 2 ;;
    --no-terminal) LOAD_TERMINAL=false; shift ;;
    -h|--help) CMD="help"; shift ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

usage() {
  sed -n '2,24p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

pid_file() { echo "$DIR/soak.pid"; }

read_pid() {
  if [ -f "$(pid_file)" ]; then cat "$(pid_file)"; fi
}

# pid_alive also checks the command line contains "soak" so a recycled PID is
# not mistaken for the soak process.
pid_alive() {
  local pid="$1" cmdline
  [ -n "$pid" ] || return 1
  kill -0 "$pid" 2>/dev/null || return 1
  cmdline="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  case "$cmdline" in
    *" soak "*|*" soak") return 0 ;;
    *) return 1 ;;
  esac
}

build_probe() {
  mkdir -p "$(dirname "$BIN")"
  go build -o "$BIN" ./cmd/probe-load
}

cmd_start() {
  local pid old_pid backup
  old_pid="$(read_pid || true)"
  if pid_alive "$old_pid"; then
    echo "a soak process is still running (pid $old_pid) for $DIR; stop it or choose another --dir" >&2
    exit 1
  fi
  if [ -d "$DIR" ] && [ -n "$(ls -A "$DIR" 2>/dev/null || true)" ]; then
    backup="${DIR}.prev-$(date +%Y%m%d-%H%M%S)"
    echo "existing output found; moving it aside to $backup"
    mv "$DIR" "$backup"
  fi
  mkdir -p "$DIR"
  build_probe

  {
    echo "utc: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "local_start: $(date '+%Y-%m-%d %H:%M:%S %Z')"
    echo "uname: $(uname -a)"
    (sw_vers 2>/dev/null || true)
    echo "go: $(go version)"
    echo "cpu: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true)"
    echo "mem_bytes: $(sysctl -n hw.memsize 2>/dev/null || true)"
    if command -v shasum >/dev/null 2>&1; then
      shasum -a 256 "$BIN"
    else
      sha256sum "$BIN"
    fi
  } > "$DIR/environment.txt"

  local args=(
    "soak"
    "-out-dir" "$DIR"
    "-duration" "$DURATION"
    "-sample-every" "$SAMPLE_EVERY"
    "-rate" "$RATE"
    "-interval" "$INTERVAL"
    "-heap-profile-every" "$HEAP_EVERY"
    "-waveform-churn" "$CHURN"
    "-load-terminal=$LOAD_TERMINAL"
    "-progress-every" "30s"
  )
  if command -v python3 >/dev/null 2>&1; then
    pid="$(python3 - "$BIN" "$DIR" "${args[@]}" <<'PY'
import os, subprocess, sys
bin_path, out_dir = sys.argv[1], sys.argv[2]
args = sys.argv[3:]
stdout_path = os.path.join(out_dir, "soak.stdout.log")
stderr_path = os.path.join(out_dir, "soak.stderr.log")
cmd = ["nohup", bin_path] + args
with open(stdout_path, "ab") as out, open(stderr_path, "ab") as err:
    p = subprocess.Popen(cmd, stdin=subprocess.DEVNULL, stdout=out, stderr=err,
                         start_new_session=True, close_fds=True)
print(p.pid)
PY
)"
  else
    nohup "$BIN" "${args[@]}" > "$DIR/soak.stdout.log" 2> "$DIR/soak.stderr.log" &
    pid=$!
  fi
  echo "$pid" > "$(pid_file)"

  local i
  for i in $(seq 1 150); do
    [ -s "$DIR/soak-meta.json" ] && break
    if ! kill -0 "$pid" 2>/dev/null; then
      echo "soak process exited before writing meta (pid $pid)" >&2
      tail -n 20 "$DIR/soak.stderr.log" >&2 || true
      exit 1
    fi
    sleep 0.1
  done
  if [ ! -s "$DIR/soak-meta.json" ]; then
    echo "soak-meta.json was not written within 15s; see $DIR/soak.stderr.log" >&2
    exit 1
  fi
  if ! pid_alive "$pid"; then
    echo "soak process is not alive after startup (pid $pid); see $DIR/soak.stderr.log" >&2
    exit 1
  fi

  echo "started soak pid=$pid dir=$DIR"
  python3 - "$DIR/soak-meta.json" <<'PY' || true
import json, sys
m = json.load(open(sys.argv[1]))
print("started_at:    %s" % m.get("started_at"))
print("planned_end:   %s" % m.get("planned_end_at"))
print("requested:     %s (%s s)" % (m.get("duration"), m.get("requested_seconds")))
print("sample_every:  %s s" % m.get("sample_every_seconds"))
print("rate:          %s B/s" % m.get("rate_bytes_per_second"))
PY
  echo "status:  $0 status --dir $DIR"
  echo "summary: $0 summary --dir $DIR"
  echo "stop:    $0 stop --dir $DIR"
}

cmd_status() {
  local pid alive="no"
  pid="$(read_pid || true)"
  if pid_alive "$pid"; then alive="yes"; fi
  echo "dir: $DIR"
  echo "pid: ${pid:-unknown} alive: $alive"
  if [ -s "$DIR/soak-meta.json" ]; then
    python3 - "$DIR/soak-meta.json" <<'PY' || true
import json, sys
m = json.load(open(sys.argv[1]))
print("started_at:  %s" % m.get("started_at"))
print("planned_end: %s" % m.get("planned_end_at"))
print("requested:   %s (%s s)" % (m.get("duration"), m.get("requested_seconds")))
print("sample_every: %s s" % m.get("sample_every_seconds"))
PY
  fi
  if [ -f "$DIR/soak-samples.jsonl" ]; then
    echo "samples: $(grep -c . "$DIR/soak-samples.jsonl" || true) line(s); last:"
    tail -n 1 "$DIR/soak-samples.jsonl" | cut -c1-400
  else
    echo "samples: (no soak-samples.jsonl yet)"
  fi
  if [ -f "$DIR/soak-final.json" ]; then
    echo "final: present ($DIR/soak-final.json)"
  else
    echo "final: absent (run not finished or stopped without finalizing)"
  fi
  if [ -f "$DIR/soak.stderr.log" ]; then
    echo "stderr tail:"
    tail -n 5 "$DIR/soak.stderr.log" || true
  fi
}

cmd_summary() {
  local pid alive="unknown"
  build_probe
  pid="$(read_pid || true)"
  if [ -n "$pid" ]; then
    if pid_alive "$pid"; then alive="true"; else alive="false"; fi
  fi
  "$BIN" soak-summary -dir "$DIR" -alive "$alive"
}

cmd_stop() {
  local pid i
  pid="$(read_pid || true)"
  if ! pid_alive "$pid"; then
    echo "no live soak process for $DIR (pid ${pid:-unknown})"
    return 0
  fi
  echo "sending SIGTERM to pid $pid (graceful stop: writes final sample/final.json/heap.pprof)"
  kill -TERM "$pid"
  for i in $(seq 1 "$((STOP_TIMEOUT * 10))"); do
    if ! pid_alive "$pid"; then
      echo "soak process stopped"
      [ -f "$DIR/soak-final.json" ] && echo "final: $DIR/soak-final.json" || echo "warning: soak-final.json was not written"
      return 0
    fi
    sleep 0.1
  done
  echo "soak process still alive after ${STOP_TIMEOUT}s; inspect $DIR/soak.stderr.log" >&2
  return 1
}

case "$CMD" in
  start) cmd_start ;;
  status) cmd_status ;;
  summary) cmd_summary ;;
  stop) cmd_stop ;;
  help|"") usage ;;
  *) echo "unknown command: $CMD (want start|status|summary|stop)" >&2; exit 2 ;;
esac
