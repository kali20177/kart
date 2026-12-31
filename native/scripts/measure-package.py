#!/usr/bin/env python3
"""Measure the packaged KART app on macOS: launch to visible window, idle memory, idle CPU.

Two launch kinds are recorded, because "cold" and "hot" here are about the app
copy, not the kernel's page cache (we cannot flush that without root):

  cold  the first launch of a fresh copy of the .app (copied with ditto into a
        new temporary directory); no process of that copy ran before
  hot   a later launch of the copy whose cold launch has already run

Launch latency is `launch_to_window_ms`: from just before Popen of the app's
executable to the moment the WindowServer's on-screen window list first shows
a layer-0 window owned by that pid (scripts/window-ready.swift polls every
2 ms). It is a real visible-window measurement, unlike the first-Paint callback
number in scripts/measure.py, and includes the probe's start-up time.

Idle memory is the macOS physical footprint (`footprint -p` and `vmmap
-summary`), never ps RSS alone; ps RSS is kept only for comparison. CPU is
`ps -o %cpu=` after the idle wait.

Usage: measure-package.py --app KART.app --window-ready BIN --out DIR
       [--cold 3] [--hot 3] [--idle-seconds 3]
"""
from __future__ import annotations

import argparse
import json
import os
import platform
import re
import shutil
import signal
import statistics
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path


def run(cmd, timeout=60):
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout).stdout
    except Exception as exc:  # a missing tool or a failed sampler is recorded, never invented
        return f"ERROR: {exc}"


def parse_size_mb(text):
    match = re.search(r"([0-9]+(?:\.[0-9]+)?)\s*([KMG])B?", text)
    if not match:
        return None
    value = float(match.group(1))
    unit = match.group(2)
    if unit == "K":
        value /= 1024.0
    elif unit == "G":
        value *= 1024.0
    return round(value, 2)


def parse_footprint(text):
    footprint = peak = None
    match = re.search(r"Footprint:\s*([0-9.]+\s*[KMG]B?)", text)
    if match:
        footprint = parse_size_mb(match.group(1))
    match = re.search(r"phys_footprint_peak:\s*([0-9.]+\s*[KMG]B?)", text)
    if match:
        peak = parse_size_mb(match.group(1))
    return footprint, peak


def parse_vmmap(text):
    footprint = peak = None
    match = re.search(r"Physical footprint:\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if match:
        footprint = parse_size_mb(match.group(1))
    match = re.search(r"Physical footprint \(peak\):\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if match:
        peak = parse_size_mb(match.group(1))
    return footprint, peak


def median(values):
    values = sorted(v for v in values if v is not None)
    if not values:
        return None
    middle = len(values) // 2
    if len(values) % 2:
        return values[middle]
    return round((values[middle - 1] + values[middle]) / 2.0, 3)


def sample_once(app_dir: Path, bundle: Path, window_ready: Path, kind: str, trial: int, idle_seconds: float):
    binary = bundle / "Contents" / "MacOS" / "kart"
    env = dict(os.environ)
    for key in ("VIVA_HEADLESS", "VIVA_HEADLESS_SCALE", "VIVA_SOFTWARE_RENDERING", "KART_TRACE_STARTUP"):
        env.pop(key, None)
    env["KART_TRACE_STARTUP"] = "1"

    stderr_lines: list[tuple[float, str]] = []
    started = time.monotonic()
    proc = subprocess.Popen([str(binary)], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, env=env)

    def read_stderr():
        try:
            for raw in iter(proc.stderr.readline, b""):
                stderr_lines.append((time.monotonic() - started, raw.decode("utf-8", "replace").rstrip()))
        except Exception:
            pass

    reader = threading.Thread(target=read_stderr, daemon=True)
    reader.start()
    try:
        probe = subprocess.run(
            [str(window_ready), str(proc.pid), "20"], capture_output=True, text=True, timeout=25
        )
        detected = time.monotonic()
        launch_to_window_ms = round((detected - started) * 1000.0, 2)
        if probe.returncode != 0:
            raise RuntimeError(f"window probe failed: {probe.stderr.strip()}")
        window = json.loads(probe.stdout.strip().splitlines()[-1])

        remaining = idle_seconds - (time.monotonic() - started)
        if remaining > 0:
            time.sleep(remaining)
        if proc.poll() is not None:
            raise RuntimeError(f"window process exited during idle wait (code {proc.returncode})")

        ps = run(["ps", "-o", "rss=,%cpu=", "-p", str(proc.pid)])
        rss_kb = cpu_pct = None
        fields = ps.split()
        if len(fields) >= 2:
            rss_kb = int(fields[0])
            cpu_pct = float(fields[1])
        footprint_mb, footprint_peak_mb = parse_footprint(run(["footprint", "-p", str(proc.pid)], timeout=90))
        vmmap_mb, vmmap_peak_mb = parse_vmmap(run(["vmmap", "-summary", str(proc.pid)], timeout=90))
        paint_external = paint_internal = None
        for elapsed, line in stderr_lines:
            match = re.search(r"first-paint ([0-9.]+)(ns|µs|us|ms|s)", line)
            if match:
                paint_external = round(elapsed * 1000.0, 2)
                unit = {"ns": 1e-6, "µs": 1e-3, "us": 1e-3, "ms": 1.0, "s": 1000.0}[match.group(2)]
                paint_internal = round(float(match.group(1)) * unit, 3)
                break
        return {
            "kind": kind,
            "trial": trial,
            "copy": str(app_dir),
            "launch_to_window_ms": launch_to_window_ms,
            "probe_ready_ms": window.get("probe_ready_ms"),
            "window_width": window.get("width"),
            "window_height": window.get("height"),
            "window_name": window.get("name"),
            "first_paint_external_ms": paint_external,
            "first_paint_internal_ms": paint_internal,
            "idle_seconds": idle_seconds,
            "ps_rss_kb": rss_kb,
            "ps_cpu_pct": cpu_pct,
            "footprint_mb": footprint_mb,
            "footprint_peak_mb": footprint_peak_mb,
            "vmmap_footprint_mb": vmmap_mb,
            "vmmap_peak_mb": vmmap_peak_mb,
        }
    finally:
        if proc.poll() is None:
            proc.send_signal(signal.SIGTERM)
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)
        reader.join(timeout=1)
        if proc.stderr:
            proc.stderr.close()


def summarize(group):
    return {
        "samples": len(group),
        "launch_to_window_ms": median([s["launch_to_window_ms"] for s in group]),
        "launch_to_window_ms_min": min((s["launch_to_window_ms"] for s in group), default=None),
        "launch_to_window_ms_max": max((s["launch_to_window_ms"] for s in group), default=None),
        "first_paint_external_ms": median([s["first_paint_external_ms"] for s in group]),
        "first_paint_internal_ms": median([s["first_paint_internal_ms"] for s in group]),
        "footprint_mb": median([s["footprint_mb"] for s in group]),
        "footprint_peak_mb": median([s["footprint_peak_mb"] for s in group]),
        "vmmap_footprint_mb": median([s["vmmap_footprint_mb"] for s in group]),
        "vmmap_peak_mb": median([s["vmmap_peak_mb"] for s in group]),
        "ps_rss_mb": round(statistics.median([s["ps_rss_kb"] for s in group if s["ps_rss_kb"]]) / 1024.0, 1) if any(s["ps_rss_kb"] for s in group) else None,
        "ps_cpu_pct": median([s["ps_cpu_pct"] for s in group]),
        "window_width": median([s["window_width"] for s in group]),
        "window_height": median([s["window_height"] for s in group]),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--app", required=True, type=Path)
    parser.add_argument("--window-ready", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--cold", type=int, default=3)
    parser.add_argument("--hot", type=int, default=3)
    parser.add_argument("--idle-seconds", type=float, default=3.0)
    args = parser.parse_args()

    app = args.app.resolve()
    if not (app / "Contents" / "MacOS" / "kart").is_file():
        print(f"not an app bundle with Contents/MacOS/kart: {app}", file=sys.stderr)
        return 2
    args.out.mkdir(parents=True, exist_ok=True)

    work = Path(tempfile.mkdtemp(prefix="kart-measure-package."))
    samples = []
    try:
        for trial in range(1, args.cold + 1):
            # A fresh copy for every cold trial: the first launch of this copy is cold.
            copy = work / f"cold-{trial}" / "KART.app"
            copy.parent.mkdir(parents=True, exist_ok=True)
            subprocess.run(["ditto", str(app), str(copy)], check=True)
            sample = sample_once(copy.parent, copy, args.window_ready, "cold", trial, args.idle_seconds)
            samples.append(sample)
            print(json.dumps(sample, ensure_ascii=False), flush=True)
            for hot in range(1, args.hot + 1):
                sample = sample_once(copy.parent, copy, args.window_ready, "hot", trial * 100 + hot, args.idle_seconds)
                samples.append(sample)
                print(json.dumps(sample, ensure_ascii=False), flush=True)
    finally:
        shutil.rmtree(work, ignore_errors=True)

    groups = {kind: [s for s in samples if s["kind"] == kind] for kind in ("cold", "hot")}
    report = {
        "measured_at": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "platform": platform.platform(),
        "machine": platform.machine(),
        "mac_version": platform.mac_ver()[0],
        "app": str(app),
        "definitions": {
            "cold": "first launch of a fresh copy of the .app made with ditto for this trial (page cache not flushed; no root)",
            "hot": "later launch of the same copy after its cold launch",
            "launch_to_window_ms": "Popen of Contents/MacOS/kart until CoreGraphics lists an on-screen layer-0 window for that pid (2 ms polling probe, includes probe startup)",
            "footprint": "macOS physical footprint after the idle wait: footprint -p (Footprint, phys_footprint_peak) and vmmap -summary (Physical footprint, peak)",
            "ps_rss": "ps -o rss=, includes shared pages; only for comparison, not the 80 MiB gate",
            "window": "CGWindowList bounds in points, including the title bar",
        },
        "idle_seconds": args.idle_seconds,
        "cold_trials": args.cold,
        "hot_trials_per_copy": args.hot,
        "modes": {kind: summarize(group) for kind, group in groups.items()},
        "samples": samples,
        "notes": [
            "The probe sees the window in the WindowServer list, not a screenshot; it does not prove pixels were painted.",
            "Cold is relative to the app copy, not the kernel page cache: flushing that needs root and was not done.",
            "Window minimum is configured in internal/app (MinWidth 520, MinHeight 420); OS-level enforcement is not asserted by this script.",
        ],
    }
    (args.out / "measure-package.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    lines = [
        "# KART 打包产物实测（macOS arm64，自动生成）",
        "",
        f"- 时间：{report['measured_at']}",
        f"- 机器：{report['machine']}，macOS {report['mac_version']}，{report['platform']}",
        f"- 应用：`{report['app']}`",
        f"- 冷启动 {args.cold} 个新副本各 1 次；热启动每个副本再启动 {args.hot} 次；启动后等待 {args.idle_seconds:g}s 采样。",
        "",
        "| 启动 | n | 启动→窗口在屏（中位数 ms） | 范围 ms | 首次 Paint（内部 ms） | footprint MB | footprint peak MB | vmmap MB | ps RSS MB | ps %CPU | 窗口 points |",
        "|---|---|---|---|---|---|---|---|---|---|---|",
    ]
    for kind in ("cold", "hot"):
        summary = report["modes"][kind]
        lines.append(
            f"| {kind} | {summary['samples']} | {summary['launch_to_window_ms']} | "
            f"{summary['launch_to_window_ms_min']}–{summary['launch_to_window_ms_max']} | "
            f"{summary['first_paint_internal_ms']} | {summary['footprint_mb']} | {summary['footprint_peak_mb']} | "
            f"{summary['vmmap_footprint_mb']} | {summary['ps_rss_mb']} | {summary['ps_cpu_pct']} | "
            f"{summary['window_width']}×{summary['window_height']} |"
        )
    lines += [
        "",
        "逐次样本：",
        "",
        "| 启动 | 次序 | 启动→窗口 ms | 首次 Paint 外部 ms | 首次 Paint 内部 ms | footprint MB | peak MB | vmmap MB | ps RSS KB | %CPU | 窗口 |",
        "|---|---|---|---|---|---|---|---|---|---|---|",
    ]
    for sample in samples:
        lines.append(
            f"| {sample['kind']} | {sample['trial']} | {sample['launch_to_window_ms']} | {sample['first_paint_external_ms']} | "
            f"{sample['first_paint_internal_ms']} | {sample['footprint_mb']} | {sample['footprint_peak_mb']} | "
            f"{sample['vmmap_footprint_mb']} | {sample['ps_rss_kb']} | {sample['ps_cpu_pct']} | "
            f"{sample['window_width']}×{sample['window_height']} |"
        )
    lines += [
        "",
        "口径与边界：",
        "",
        "- `launch_to_window_ms`：父进程 Popen `Contents/MacOS/kart` 之前到 CoreGraphics 在屏窗口列表首次出现该 pid 的 layer-0 窗口（2 ms 轮询探针，含探针启动开销）。",
        "- 冷启动 = 本次用 `ditto` 新复制出的 `.app` 副本的第一次启动；热启动 = 同一副本冷启动之后的再次启动。未清内核页缓存（需要 root），因此不是“重启后第一次”。",
        "- 内存取 `footprint -p` 与 `vmmap -summary` 的物理足迹；`ps RSS` 含共享页，仅对照，不能用于 80 MiB 门禁。",
        "- 探针只证明窗口进入 WindowServer 在屏列表，不证明像素内容；离屏像素与可访问性仍由 ticket 01/02 的 vivahead 测试覆盖。",
        "- 最小窗口尺寸由 `internal/app` 的 `MinWidth=520`、`MinHeight=420` 配置；本脚本不验证系统层面的最小尺寸拦截。",
        "",
    ]
    (args.out / "measure-package.md").write_text("\n".join(lines), encoding="utf-8")
    print("\n".join(lines))
    return 0


if __name__ == "__main__":
    sys.exit(main())
