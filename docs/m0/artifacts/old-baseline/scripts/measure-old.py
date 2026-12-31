#!/usr/bin/env python3
"""Measure the old Electron/Vue KART 0.1.0 app bundle on macOS.

Why this script exists: the shipped KART-0.1.0-arm64.zip app does not start on
macOS 27.3.1 (AMFI/ASP reject the linker-signed bundle: "no CMS blob",
"notarization indicates this code has been revoked"), so each fresh copy made
for a trial is ad-hoc re-signed (codesign --force --deep --sign - --entitlements
entitlements.plist) before launch. app.asar / dist / dist-electron are not
touched. The shell for this session also exports ELECTRON_RUN_AS_NODE=1, which
makes any Electron binary behave as plain Node; it is removed from the child env.

Method mirrors native/scripts/measure-package.py of the new Go+Viva app:
  * cold = first launch of a fresh `ditto` copy of the .app with a fresh
    --user-data-dir profile and a fresh HOME; no kernel page-cache flush.
  * hot  = the second launch of that same copy, right after the cold trial.
  * launch_to_window_ms = just before Popen(Contents/MacOS/KART) until the
    CoreGraphics on-screen layer-0 window list first shows a window for that
    pid (window-probe, 2 ms polling, includes probe startup).
  * after the window appears, wait IDLE_SECONDS, then sample the whole process
    tree of the app: ps RSS/%CPU, `footprint -p` physical footprint for every
    process, `vmmap -summary` for the main process, and an instantaneous CPU%
    from `top -l 2`.
"""
from __future__ import annotations

import argparse
import collections
import json
import os
import platform
import re
import shutil
import signal
import statistics
import subprocess
import sys
import time
from pathlib import Path

BASE = Path("/tmp/kart-old-baseline")
ORIG_APP = BASE / "app" / "KART.app"
ENTITLEMENTS = BASE / "entitlements.plist"
PROBE = BASE / "bin" / "window-probe"


def run(cmd, timeout=60):
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout).stdout
    except Exception as exc:  # never invent a number
        return f"ERROR: {exc}"


def parse_size_mb(text):
    m = re.search(r"([0-9]+(?:\.[0-9]+)?)\s*([KMG])B?", text)
    if not m:
        return None
    value = float(m.group(1))
    unit = m.group(2)
    if unit == "K":
        value /= 1024.0
    elif unit == "G":
        value *= 1024.0
    return round(value, 2)


def parse_footprint(text):
    footprint = peak = None
    m = re.search(r"Footprint:\s*([0-9.]+\s*[KMG]B?)", text)
    if m:
        footprint = parse_size_mb(m.group(1))
    m = re.search(r"phys_footprint_peak:\s*([0-9.]+\s*[KMG]B?)", text)
    if m:
        peak = parse_size_mb(m.group(1))
    return footprint, peak


def parse_vmmap(text):
    footprint = peak = None
    m = re.search(r"Physical footprint:\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if m:
        footprint = parse_size_mb(m.group(1))
    m = re.search(r"Physical footprint \(peak\):\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if m:
        peak = parse_size_mb(m.group(1))
    return footprint, peak


def median(values):
    values = sorted(v for v in values if v is not None)
    if not values:
        return None
    mid = len(values) // 2
    if len(values) % 2:
        return values[mid]
    return round((values[mid - 1] + values[mid]) / 2.0, 3)


def process_table():
    out = run(["ps", "-axo", "pid=,ppid=,rss=,%cpu=,etime=,command="], timeout=20)
    rows = {}
    for line in out.splitlines():
        parts = line.strip().split(None, 5)
        if len(parts) < 6:
            continue
        try:
            pid, ppid = int(parts[0]), int(parts[1])
            rss_kb = int(parts[2])
            cpu = float(parts[3])
        except ValueError:
            continue
        rows[pid] = {"pid": pid, "ppid": ppid, "rss_kb": rss_kb, "ps_cpu_pct": cpu,
                     "etime": parts[4], "command": parts[5]}
    return rows


def self_and_ancestors():
    out = run(["ps", "-axo", "pid=,ppid="], timeout=10)
    parent = {}
    for line in out.splitlines():
        parts = line.split()
        if len(parts) == 2 and parts[0].isdigit() and parts[1].isdigit():
            parent[int(parts[0])] = int(parts[1])
    seen, pid = set(), os.getpid()
    while pid and pid not in seen:
        seen.add(pid)
        pid = parent.get(pid, 0)
    return seen


def marker_process(row):
    cmd = row["command"]
    return "kart-old-baseline" in cmd and ("Contents/MacOS/KART" in cmd or "KART Helper" in cmd)


def app_pids(root_pid, marker):
    rows = process_table()
    excluded = self_and_ancestors()
    children = collections.defaultdict(list)
    for pid, row in rows.items():
        children[row["ppid"]].append(pid)
    seen = set()
    stack = [root_pid]
    while stack:
        pid = stack.pop()
        if pid in seen:
            continue
        seen.add(pid)
        stack.extend(children.get(pid, []))
    # catch helpers that lost their parent but still carry the unique profile path
    for pid, row in rows.items():
        if marker in row["command"] and marker_process(row) and pid not in excluded:
            seen.add(pid)
    return [rows[p] for p in sorted(seen) if p in rows]


def role_of(pid, root_pid, command):
    if pid == root_pid:
        return "main"
    for key, name in (("--type=gpu-process", "gpu"), ("--type=renderer", "renderer"),
                      ("--type=utility", "utility"), ("--type=zygote", "zygote")):
        if key in command:
            return name
    return "other"


def top_cpu(pids):
    """Instantaneous CPU% per pid from the second `top` sample."""
    if not pids:
        return {}
    for attempt in range(2):
        live = [p for p in pids if process_alive(p)]
        if not live:
            return {}
        cmd = ["top", "-l", "2", "-s", "1", "-stats", "pid,cpu,command"]
        for p in live:
            cmd += ["-pid", str(p)]
        try:
            res = subprocess.run(cmd, capture_output=True, text=True, timeout=15)
        except Exception:
            return {}
        if res.returncode == 0 and res.stdout.strip():
            out, rc = res.stdout, 0
        else:
            out, rc = res.stdout, res.returncode
        samples = collections.defaultdict(list)
        for line in out.splitlines():
            m = re.match(r"^\s*(\d+)\s+([0-9.]+)\s+(\S.*)$", line)
            if m and int(m.group(1)) in live:
                samples[int(m.group(1))].append(float(m.group(2)))
        if samples:
            return {pid: values[-1] for pid, values in samples.items()}
        time.sleep(0.2)
    return {}


def process_alive(pid):
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True


def read_app_log(profile):
    logs = sorted((Path(profile) / "logs").glob("*.log")) if (Path(profile) / "logs").exists() else []
    if not logs:
        return None, None
    text = logs[-1].read_text(errors="replace")
    lines = [line for line in text.splitlines() if "应用启动" in line]
    return (lines[-1] if lines else None), str(logs[-1])


def _leftover(rows, session_pid, marker, excluded):
    return [p for p, r in rows.items()
            if p == session_pid or (marker in r["command"] and marker_process(r) and p not in excluded)]


def kill_tree(session_pid, marker, raw_dir):
    notes = []
    excluded = self_and_ancestors()
    try:
        os.killpg(session_pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    deadline = time.monotonic() + 6
    while time.monotonic() < deadline:
        left = _leftover(process_table(), session_pid, marker, excluded)
        if not left:
            break
        time.sleep(0.2)
    left = _leftover(process_table(), session_pid, marker, excluded)
    if left:
        notes.append(f"SIGKILL leftovers: {left}")
        for p in left:
            try:
                os.kill(p, signal.SIGKILL)
            except ProcessLookupError:
                pass
        time.sleep(0.5)
    left = _leftover(process_table(), session_pid, marker, excluded)
    if left:
        notes.append(f"still present after SIGKILL: {left}")
    (Path(raw_dir) / "cleanup.txt").write_text("\n".join(notes) or "all app processes gone after SIGTERM\n")


def sample_once(kind, trial, copy, profile, home, tmp, idle_seconds, raw_dir, screenshot=False, feed=None):
    raw_dir = Path(raw_dir)
    raw_dir.mkdir(parents=True, exist_ok=True)
    binary = copy / "Contents" / "MacOS" / "KART"
    env = dict(os.environ)
    env.pop("ELECTRON_RUN_AS_NODE", None)  # harness shell exports this; it would turn Electron into Node
    env["HOME"] = str(home)
    env["TMPDIR"] = str(tmp)
    if feed is not None:
        env["KART_UPDATE_FEED"] = feed
    stdout_path = raw_dir / "stdout.log"
    stderr_path = raw_dir / "stderr.log"
    marker = str(profile)
    load_before = run(["uptime"]).strip()

    # warm the probe binary/dyld so its startup overhead stays small under load
    try:
        subprocess.run([str(PROBE), "999999", "0.01"], capture_output=True, timeout=5)
    except Exception:
        pass
    started_iso = time.strftime("%Y-%m-%dT%H:%M:%S%z")
    started = time.monotonic()
    with open(stdout_path, "wb") as out_f, open(stderr_path, "wb") as err_f:
        proc = subprocess.Popen(
            [str(binary), f"--user-data-dir={profile}"],
            stdin=subprocess.DEVNULL, stdout=out_f, stderr=err_f,
            env=env, start_new_session=True,
        )
        probe_out = ""
        probe_err = ""
        error = None
        window = None
        try:
            probe = subprocess.run([str(PROBE), str(proc.pid), "25"],
                                   capture_output=True, text=True, timeout=30)
            detected = time.monotonic()
            launch_to_window_ms = round((detected - started) * 1000.0, 2)
            if probe.returncode != 0:
                raise RuntimeError(f"window probe failed: {probe.stderr.strip()}")
            window = json.loads(probe.stdout.strip().splitlines()[-1])
            probe_out, probe_err = probe.stdout.strip(), probe.stderr.strip()

            # screenshot of the very window the probe saw (needs screen-recording permission)
            shot = None
            if screenshot:
                time.sleep(2.0)
                png = raw_dir / f"screenshot-{kind}-{trial}.png"
                num = window.get("window_number")
                sc = subprocess.run(["screencapture", "-x", "-o", f"-l{num}", str(png)],
                                    capture_output=True, text=True, timeout=20)
                shot = {"tool": f"screencapture -l{num}", "rc": sc.returncode,
                        "stderr": sc.stderr.strip(), "path": str(png),
                        "exists": png.exists(), "bytes": png.stat().st_size if png.exists() else 0}
                if sc.returncode != 0 or not png.exists():
                    full = raw_dir / f"screenshot-full-{kind}-{trial}.png"
                    sc2 = subprocess.run(["screencapture", "-x", str(full)],
                                         capture_output=True, text=True, timeout=20)
                    shot["fallback"] = {"tool": "screencapture -x", "rc": sc2.returncode,
                                        "stderr": sc2.stderr.strip(), "path": str(full),
                                        "exists": full.exists(),
                                        "bytes": full.stat().st_size if full.exists() else 0}
                (raw_dir / "screenshot.json").write_text(json.dumps(shot, ensure_ascii=False, indent=2) + "\n")

            # idle wait measured from the moment the window was on screen
            target = detected + idle_seconds
            while time.monotonic() < target:
                if proc.poll() is not None:
                    raise RuntimeError(f"process exited during idle wait (code {proc.returncode})")
                time.sleep(min(0.25, max(0.0, target - time.monotonic())))
            if proc.poll() is not None:
                raise RuntimeError(f"process exited during idle wait (code {proc.returncode})")
            sampled = time.monotonic()

            rows = app_pids(proc.pid, marker)
            pids = [r["pid"] for r in rows]
            (raw_dir / "ps.txt").write_text(
                run(["ps", "-o", "pid=,ppid=,rss=,%cpu=,etime=,command=", "-p", ",".join(map(str, pids))]),
                encoding="utf-8")
            inst = top_cpu(pids)
            top_cmd = ["top", "-l", "2", "-s", "1", "-stats", "pid,cpu,command"]
            for p in pids:
                top_cmd += ["-pid", str(p)]
            (raw_dir / "top.txt").write_text(run(top_cmd), encoding="utf-8")

            processes = []
            for row in rows:
                pid = row["pid"]
                role = role_of(pid, proc.pid, row["command"])
                fp_text = run(["footprint", "-p", str(pid)], timeout=90)
                (raw_dir / f"footprint-{role}-{pid}.txt").write_text(fp_text, encoding="utf-8")
                fp_mb, fp_peak = parse_footprint(fp_text)
                entry = {
                    "pid": pid, "ppid": row["ppid"], "role": role,
                    "rss_kb": row["rss_kb"], "ps_cpu_pct": row["ps_cpu_pct"],
                    "cpu_instant_pct": inst.get(pid),
                    "footprint_mb": fp_mb, "footprint_peak_mb": fp_peak,
                    "command": row["command"][:300],
                }
                if pid == proc.pid:
                    vm_text = run(["vmmap", "-summary", str(pid)], timeout=90)
                    (raw_dir / "vmmap-main.txt").write_text(vm_text, encoding="utf-8")
                    vm_mb, vm_peak = parse_vmmap(vm_text)
                    entry["vmmap_footprint_mb"] = vm_mb
                    entry["vmmap_peak_mb"] = vm_peak
                processes.append(entry)
            (raw_dir / "footprint-all.txt").write_text(
                "\n".join(f"{p['role']} {p['pid']} footprint={p['footprint_mb']} peak={p['footprint_peak_mb']}"
                          for p in processes) + "\n", encoding="utf-8")

            def total(key):
                vals = [p[key] for p in processes if p.get(key) is not None]
                return round(sum(vals), 2) if vals else None

            main = next(p for p in processes if p["role"] == "main")
            log_line, log_path = read_app_log(profile)
            sample = {
                "kind": kind, "trial": trial, "started_at": started_iso,
                "copy": str(copy), "profile": str(profile),
                "launch_to_window_ms": launch_to_window_ms,
                "probe_ready_ms": window.get("probe_ready_ms"),
                "probe_spawn_gap_ms": round(launch_to_window_ms - (window.get("probe_ready_ms") or 0), 2),
                "window_number": window.get("window_number"),
                "window_width": window.get("width"), "window_height": window.get("height"),
                "window_name": window.get("name"),
                "idle_seconds_after_window": idle_seconds,
                "footprint_sampled_after_window_s": round(time.monotonic() - detected, 2),
                "processes": processes,
                "totals": {
                    "process_count": len(processes),
                    "rss_kb": total("rss_kb"),
                    "footprint_mb": total("footprint_mb"),
                    "footprint_peak_mb": total("footprint_peak_mb"),
                    "ps_cpu_pct_sum": total("ps_cpu_pct"),
                    "cpu_instant_pct_sum": total("cpu_instant_pct"),
                },
                "main": main,
                "app_log_startup_line": log_line,
                "update_feed": feed,
                "load_before": load_before,
                "stderr_tail": stderr_path.read_text(errors="replace")[-1000:],
            }
            sample["error"] = error
            return sample, proc, raw_dir
        except Exception as exc:  # recorded, never replaced by invented numbers
            error = f"{type(exc).__name__}: {exc}"
            rows = process_table()
            pids = [p for p, r in rows.items() if p == proc.pid or marker in r["command"]]
            detail = {str(p): {k: rows[p][k] for k in ("rss_kb", "ps_cpu_pct", "etime", "command")} for p in pids}
            (raw_dir / "error.txt").write_text(
                f"{error}\nprobe_out={probe_out!r}\nprobe_err={probe_err!r}\nprocesses={json.dumps(detail, ensure_ascii=False, indent=2)}\n"
                f"stderr={stderr_path.read_text(errors='replace')[-2000:]}\n", encoding="utf-8")
            sample = {"kind": kind, "trial": trial, "started_at": started_iso, "error": error,
                      "probe_ready_ms": None, "window": window, "processes_seen": detail,
                      "stderr_tail": stderr_path.read_text(errors="replace")[-1000:]}
            return sample, proc, raw_dir
        finally:
            kill_tree(proc.pid, marker, raw_dir)
            if proc.poll() is None:
                try:
                    proc.kill()
                    proc.wait(timeout=3)
                except Exception:
                    pass


def summarize(group):
    ok = [s for s in group if s.get("error") is None]

    def med(key, source="totals"):
        vals = []
        for s in ok:
            v = s.get(key) if source is None else s.get(source, {}).get(key)
            if v is not None:
                vals.append(v)
        return median(vals)

    def mn(key, source="totals"):
        vals = [s[source][key] for s in ok if s.get(source, {}).get(key) is not None]
        return min(vals) if vals else None

    def mx(key, source="totals"):
        vals = [s[source][key] for s in ok if s.get(source, {}).get(key) is not None]
        return max(vals) if vals else None

    return {
        "samples": len(group), "ok": len(ok),
        "launch_to_window_ms_median": med("launch_to_window_ms", None),
        "launch_to_window_ms_min": mn("launch_to_window_ms", None),
        "launch_to_window_ms_max": mx("launch_to_window_ms", None),
        "main_footprint_mb_median": med("footprint_mb", "main"),
        "main_footprint_peak_mb_median": med("footprint_peak_mb", "main"),
        "main_vmmap_footprint_mb_median": med("vmmap_footprint_mb", "main"),
        "main_vmmap_peak_mb_median": med("vmmap_peak_mb", "main"),
        "main_rss_mb_median": round(med("rss_kb", "main") / 1024.0, 1) if med("rss_kb", "main") else None,
        "main_ps_cpu_pct_median": med("ps_cpu_pct", "main"),
        "main_cpu_instant_pct_median": med("cpu_instant_pct", "main"),
        "tree_footprint_mb_median": med("footprint_mb", "totals"),
        "tree_footprint_peak_mb_median": med("footprint_peak_mb", "totals"),
        "tree_rss_mb_median": round(med("rss_kb", "totals") / 1024.0, 1) if med("rss_kb", "totals") else None,
        "tree_ps_cpu_pct_median": med("ps_cpu_pct_sum", "totals"),
        "tree_cpu_instant_pct_median": med("cpu_instant_pct_sum", "totals"),
        "processes_median": med("process_count", "totals"),
        "window_size": f"{med('window_width', None)}x{med('window_height', None)}",
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True, type=Path)
    ap.add_argument("--work", required=True, type=Path)
    ap.add_argument("--cold", type=int, default=5)
    ap.add_argument("--hot", type=int, default=1)
    ap.add_argument("--idle-seconds", type=float, default=15.0)
    ap.add_argument("--source-app", type=Path, default=ORIG_APP)
    ap.add_argument("--update-feed", default=None,
                    help="KART_UPDATE_FEED passed to the old app; e.g. http://127.0.0.1:9/ to fail the check fast")
    args = ap.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    args.work.mkdir(parents=True, exist_ok=True)

    samples = []
    for trial in range(1, args.cold + 1):
        copy_root = args.work / f"cold-{trial}"
        copy_root.mkdir(parents=True, exist_ok=True)
        copy = copy_root / "KART.app"
        subprocess.run(["ditto", str(args.source_app), str(copy)], check=True)
        # ad-hoc re-sign this temporary copy only; app.asar / dist unchanged
        subprocess.run(["codesign", "--force", "--deep", "--sign", "-", "--entitlements", str(ENTITLEMENTS),
                        str(copy)], check=True, capture_output=True)
        profile = copy_root / "profile"
        home = copy_root / "home"
        tmp = copy_root / "tmp"
        for d in (profile, home, tmp):
            d.mkdir(parents=True, exist_ok=True)
        raw = args.out / "raw" / f"cold-{trial}"
        sample, _, _ = sample_once("cold", trial, copy, profile, home, tmp, args.idle_seconds, raw,
                                   screenshot=(trial == 1), feed=args.update_feed)
        samples.append(sample)
        (args.out / "samples.json").write_text(json.dumps(samples, ensure_ascii=False, indent=2) + "\n")
        print(json.dumps({k: sample.get(k) for k in ("kind", "trial", "launch_to_window_ms", "error")}), flush=True)
        time.sleep(2)
        for hot in range(1, args.hot + 1):
            raw = args.out / "raw" / f"hot-{trial}-{hot}"
            sample, _, _ = sample_once("hot", trial * 100 + hot, copy, profile, home, tmp,
                                       args.idle_seconds, raw, screenshot=(trial == 1 and hot == 1),
                                       feed=args.update_feed)
            samples.append(sample)
            (args.out / "samples.json").write_text(json.dumps(samples, ensure_ascii=False, indent=2) + "\n")
            print(json.dumps({k: sample.get(k) for k in ("kind", "trial", "launch_to_window_ms", "error")}), flush=True)
            time.sleep(2)

    # archive app log of the last trial for provenance
    last_log = args.work / f"cold-{args.cold}" / "profile" / "logs"
    if last_log.exists():
        for f in sorted(last_log.glob("*.log")):
            shutil.copy2(f, args.out / f"app-log-cold-{args.cold}-{f.name}")

    report = {
        "measured_at": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "platform": platform.platform(), "machine": platform.machine(),
        "mac_version": platform.mac_ver()[0], "hostname": platform.node(),
        "source_app": str(args.source_app),
        "note": "source app is the unmodified KART-0.1.0-arm64.zip extraction; each measured copy is ad-hoc re-signed",
        "idle_seconds_after_window": args.idle_seconds,
        "update_feed": args.update_feed,
        "cold_trials": args.cold, "hot_trials_per_copy": args.hot,
        "modes": {kind: summarize([s for s in samples if s["kind"] == kind]) for kind in ("cold", "hot")},
        "samples": samples,
    }
    (args.out / "measure-old.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps(report["modes"], ensure_ascii=False, indent=2))


if __name__ == "__main__":
    sys.exit(main())
