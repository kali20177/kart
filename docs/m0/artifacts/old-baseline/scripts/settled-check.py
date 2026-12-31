#!/usr/bin/env python3
"""One launch of the old KART app with settled-state screenshots + OCR + memory samples.

Used after the main 5+5 run to show what the window actually contains once the
app has finished loading (the main run screenshots at +2 s, which only catches
the boot splash on this machine).
"""
from __future__ import annotations

import argparse
import importlib.util
import json
import os
import subprocess
import sys
import time
from pathlib import Path

BASE = Path("/tmp/kart-old-baseline")
spec = importlib.util.spec_from_file_location("measure_old", BASE / "scripts" / "measure-old.py")
mo = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mo)
PROBE = BASE / "bin" / "window-probe"
OCR = BASE / "bin" / "ocr"


def shot_and_ocr(window, raw_dir: Path, tag: str):
    png = raw_dir / f"idle-{tag}.png"
    num = window.get("window_number")
    sc = subprocess.run(["screencapture", "-x", "-o", f"-l{num}", str(png)],
                        capture_output=True, text=True, timeout=20)
    info = {"tag": tag, "tool": f"screencapture -l{num}", "rc": sc.returncode,
            "stderr": sc.stderr.strip(), "path": str(png),
            "bytes": png.stat().st_size if png.exists() else 0}
    if png.exists():
        ocr = subprocess.run([str(OCR), str(png)], capture_output=True, text=True, timeout=30)
        info["ocr_rc"] = ocr.returncode
        info["ocr"] = ocr.stdout.strip()
        (raw_dir / f"idle-{tag}.ocr.txt").write_text(ocr.stdout, encoding="utf-8")
    return info


def sample_now(root_pid, marker, raw_dir: Path, tag: str):
    rows = mo.app_pids(root_pid, marker)
    pids = [r["pid"] for r in rows]
    (raw_dir / f"ps-{tag}.txt").write_text(
        mo.run(["ps", "-o", "pid=,ppid=,rss=,%cpu=,etime=,command=", "-p", ",".join(map(str, pids))]),
        encoding="utf-8")
    inst = mo.top_cpu(pids)
    top_cmd = ["top", "-l", "2", "-s", "1", "-stats", "pid,cpu,command"]
    for p in pids:
        top_cmd += ["-pid", str(p)]
    (raw_dir / f"top-{tag}.txt").write_text(mo.run(top_cmd), encoding="utf-8")
    procs = []
    for row in rows:
        pid = row["pid"]
        role = mo.role_of(pid, root_pid, row["command"])
        fp_text = mo.run(["footprint", "-p", str(pid)], timeout=90)
        (raw_dir / f"footprint-{tag}-{role}-{pid}.txt").write_text(fp_text, encoding="utf-8")
        fp, peak = mo.parse_footprint(fp_text)
        entry = {"pid": pid, "ppid": row["ppid"], "role": role, "rss_kb": row["rss_kb"],
                 "ps_cpu_pct": row["ps_cpu_pct"], "cpu_instant_pct": inst.get(pid),
                 "footprint_mb": fp, "footprint_peak_mb": peak}
        if pid == root_pid:
            vm_text = mo.run(["vmmap", "-summary", str(pid)], timeout=90)
            (raw_dir / f"vmmap-{tag}-main.txt").write_text(vm_text, encoding="utf-8")
            vm, vm_peak = mo.parse_vmmap(vm_text)
            entry["vmmap_footprint_mb"] = vm
            entry["vmmap_peak_mb"] = vm_peak
        procs.append(entry)

    def total(key):
        vals = [p[key] for p in procs if p.get(key) is not None]
        return round(sum(vals), 2) if vals else None

    return {"processes": procs, "process_count": len(procs),
            "tree_rss_kb": total("rss_kb"), "tree_footprint_mb": total("footprint_mb"),
            "tree_footprint_peak_mb": total("footprint_peak_mb"),
            "tree_ps_cpu_pct": total("ps_cpu_pct"), "tree_cpu_instant_pct": total("cpu_instant_pct"),
            "main": next((p for p in procs if p["role"] == "main"), None)}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--label", required=True)
    ap.add_argument("--app", required=True, type=Path)
    ap.add_argument("--profile", required=True, type=Path)
    ap.add_argument("--home", required=True, type=Path)
    ap.add_argument("--tmp", required=True, type=Path)
    ap.add_argument("--out", required=True, type=Path)
    ap.add_argument("--feed", default=None)
    ap.add_argument("--times", default="15,30")
    args = ap.parse_args()
    out = args.out
    out.mkdir(parents=True, exist_ok=True)
    binary = args.app / "Contents" / "MacOS" / "KART"
    env = dict(os.environ)
    env.pop("ELECTRON_RUN_AS_NODE", None)
    env["HOME"] = str(args.home)
    env["TMPDIR"] = str(args.tmp)
    if args.feed is not None:
        env["KART_UPDATE_FEED"] = args.feed
    for d in (args.profile, args.home, args.tmp, out):
        d.mkdir(parents=True, exist_ok=True)
    marker = str(args.profile)
    load_before = mo.run(["uptime"]).strip()
    try:
        subprocess.run([str(PROBE), "999999", "0.01"], capture_output=True, timeout=5)
    except Exception:
        pass
    started_iso = time.strftime("%Y-%m-%dT%H:%M:%S%z")
    started = time.monotonic()
    stdout_f = open(out / "stdout.log", "wb")
    stderr_f = open(out / "stderr.log", "wb")
    proc = subprocess.Popen([str(binary), f"--user-data-dir={args.profile}"],
                            stdin=subprocess.DEVNULL, stdout=stdout_f, stderr=stderr_f,
                            env=env, start_new_session=True)
    result = {"label": args.label, "started_at": started_iso, "feed": args.feed,
              "load_before": load_before, "app": str(args.app), "profile": str(args.profile),
              "samples": []}
    try:
        probe = subprocess.run([str(PROBE), str(proc.pid), "25"], capture_output=True, text=True, timeout=30)
        detected = time.monotonic()
        result["launch_to_window_ms"] = round((detected - started) * 1000.0, 2)
        if probe.returncode != 0:
            result["error"] = f"window probe failed: {probe.stderr.strip()}"
        else:
            window = json.loads(probe.stdout.strip().splitlines()[-1])
            result["window"] = window
            for text in args.times.split(","):
                target = detected + float(text)
                while time.monotonic() < target:
                    if proc.poll() is not None:
                        raise RuntimeError(f"process exited (code {proc.returncode})")
                    time.sleep(min(0.25, max(0.0, target - time.monotonic())))
                at_s = round(time.monotonic() - detected, 2)
                shot = shot_and_ocr(window, out, text.strip())
                mem = sample_now(proc.pid, marker, out, text.strip())
                mem["screenshot"] = shot
                mem["window_after_s"] = at_s
                mem["sampled_at_window_after_s"] = round(time.monotonic() - detected, 2)
                result["samples"].append(mem)
                print(json.dumps({"label": args.label, "at": text.strip(),
                                  "tree_fp": mem["tree_footprint_mb"],
                                  "main_fp": mem["main"]["footprint_mb"] if mem["main"] else None,
                                  "ocr": shot.get("ocr", "").replace("\n", " | ")[:200]},
                                 ensure_ascii=False), flush=True)
        log_line, _ = mo.read_app_log(args.profile)
        result["app_log_startup_line"] = log_line
    except Exception as exc:
        result["error"] = f"{type(exc).__name__}: {exc}"
    finally:
        mo.kill_tree(proc.pid, marker, out)
        if proc.poll() is None:
            try:
                proc.kill()
                proc.wait(timeout=3)
            except Exception:
                pass
        stdout_f.close()
        stderr_f.close()
        result["stderr_tail"] = (out / "stderr.log").read_text(errors="replace")[-800:]
        (out / "settled.json").write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n")


if __name__ == "__main__":
    main()
