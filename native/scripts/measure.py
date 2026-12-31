#!/usr/bin/env python3
"""Measure the real KART window: cold start to first paint, idle memory, idle CPU.

Named after the spec's guidance: on macOS the memory figure that matters is the
physical footprint (`footprint` / `vmmap`), not `ps` RSS, which counts shared
pages. The first-paint time is RENDER-CALLBACK time reported by the app's own
KART_TRACE_STARTUP hook (the first Config.Paint invocation), not the instant the
window becomes visible on screen.

Usage: python3 scripts/measure.py <path-to-kart-binary> <artifact-dir>
Environment: KART_MEASURE_TRIALS (default 3), KART_MEASURE_IDLE_SECONDS (3).
"""
import json
import os
import platform
import re
import select
import signal
import subprocess
import sys
import time
from pathlib import Path


def run(cmd, timeout=30):
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout).stdout
    except Exception as exc:  # tool missing or failed: record nothing, never invent a number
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
    # `footprint -p PID` prints "Footprint: 27 MB (16384 bytes per page)" in
    # its header and "phys_footprint: 27 MB" / "phys_footprint_peak: 31 MB"
    # under "Auxiliary data:".
    footprint = peak = None
    match = re.search(r"Footprint:\s*([0-9.]+\s*[KMG]B?)", text)
    if match:
        footprint = parse_size_mb(match.group(1))
    match = re.search(r"phys_footprint_peak:\s*([0-9.]+\s*[KMG]B?)", text)
    if match:
        peak = parse_size_mb(match.group(1))
    return footprint, peak


def parse_vmmap(text):
    # `vmmap -summary PID` prints "Physical footprint:         27.0M" and
    # "Physical footprint (peak):  30.5M" (no trailing B).
    footprint = peak = None
    match = re.search(r"Physical footprint:\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if match:
        footprint = parse_size_mb(match.group(1))
    match = re.search(r"Physical footprint \(peak\):\s*([0-9.]+\s*[KMG]B?)", text, re.I)
    if match:
        peak = parse_size_mb(match.group(1))
    return footprint, peak


DURATION = re.compile(r"first-paint ([0-9.]+)(ns|µs|us|ms|s)")
UNIT_MS = {"ns": 1e-6, "µs": 1e-3, "us": 1e-3, "ms": 1.0, "s": 1000.0}


def sample_once(binary, mode, trial, idle_seconds):
    env = dict(os.environ)
    for key in ("VIVA_HEADLESS", "VIVA_HEADLESS_SCALE", "VIVA_SOFTWARE_RENDERING", "KART_TRACE_STARTUP"):
        env.pop(key, None)
    env["KART_TRACE_STARTUP"] = "1"
    if mode == "cpu":
        env["VIVA_SOFTWARE_RENDERING"] = "1"

    started = time.monotonic()
    proc = subprocess.Popen([binary], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                            stderr=subprocess.PIPE, env=env)
    buffer = b""
    first_paint_internal_ms = None
    launch_to_first_paint_ms = None
    deadline = started + 20.0
    try:
        while time.monotonic() < deadline and launch_to_first_paint_ms is None:
            ready, _, _ = select.select([proc.stderr], [], [], 0.1)
            if ready:
                chunk = os.read(proc.stderr.fileno(), 4096)
                if not chunk:
                    break
                buffer += chunk
                text = buffer.decode("utf-8", "replace")
                match = DURATION.search(text)
                if match:
                    launch_to_first_paint_ms = round((time.monotonic() - started) * 1000.0, 2)
                    first_paint_internal_ms = round(float(match.group(1)) * UNIT_MS[match.group(2)], 3)
            if proc.poll() is not None and launch_to_first_paint_ms is None:
                break
        if launch_to_first_paint_ms is None:
            raise RuntimeError(f"no first-paint line within 20s; stderr={buffer.decode('utf-8', 'replace')!r}")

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

        footprint_text = run(["footprint", "-p", str(proc.pid)], timeout=60)
        footprint_mb, footprint_peak_mb = parse_footprint(footprint_text)
        vmmap_text = run(["vmmap", "-summary", str(proc.pid)], timeout=60)
        vmmap_mb, vmmap_peak_mb = parse_vmmap(vmmap_text)

        return {
            "mode": mode,
            "trial": trial,
            "launch_to_first_paint_ms": launch_to_first_paint_ms,
            "first_paint_internal_ms": first_paint_internal_ms,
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
        if proc.stderr:
            proc.stderr.close()


def median(values):
    values = sorted(v for v in values if v is not None)
    if not values:
        return None
    middle = len(values) // 2
    if len(values) % 2:
        return values[middle]
    return round((values[middle - 1] + values[middle]) / 2.0, 3)


def main():
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    binary = os.path.abspath(sys.argv[1])
    out_dir = Path(sys.argv[2])
    out_dir.mkdir(parents=True, exist_ok=True)
    if not os.path.exists(binary):
        print(f"binary not found: {binary}", file=sys.stderr)
        return 2
    trials = int(os.environ.get("KART_MEASURE_TRIALS", "3"))
    idle_seconds = float(os.environ.get("KART_MEASURE_IDLE_SECONDS", "3"))

    samples = []
    for mode in ("gpu", "cpu"):
        for trial in range(1, trials + 1):
            sample = sample_once(binary, mode, trial, idle_seconds)
            samples.append(sample)
            print(json.dumps(sample, ensure_ascii=False), flush=True)

    modes = {}
    for mode in ("gpu", "cpu"):
        group = [s for s in samples if s["mode"] == mode]
        modes[mode] = {
            "samples": group,
            "median": {
                "launch_to_first_paint_ms": median([s["launch_to_first_paint_ms"] for s in group]),
                "first_paint_internal_ms": median([s["first_paint_internal_ms"] for s in group]),
                "ps_rss_mb": round(median([s["ps_rss_kb"] for s in group]) / 1024.0, 1),
                "ps_cpu_pct": median([s["ps_cpu_pct"] for s in group]),
                "footprint_mb": median([s["footprint_mb"] for s in group]),
                "footprint_peak_mb": median([s["footprint_peak_mb"] for s in group]),
                "vmmap_footprint_mb": median([s["vmmap_footprint_mb"] for s in group]),
                "vmmap_peak_mb": median([s["vmmap_peak_mb"] for s in group]),
            },
        }

    go_version = run(["go", "version"]).strip()
    report = {
        "measured_at": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "binary": binary,
        "binary_bytes": os.path.getsize(binary),
        "platform": platform.platform(),
        "machine": platform.machine(),
        "mac_version": platform.mac_ver()[0],
        "go_version": go_version,
        "trials_per_mode": trials,
        "idle_seconds_before_sampling": idle_seconds,
        "notes": [
            "launch_to_first_paint_ms: parent perf_counter around Popen until the first-paint line is read.",
            "first_paint_internal_ms: app-side time.Since(package init) at the first Config.Paint callback.",
            "Neither is the instant the window becomes visible on screen; that is not certified.",
            "ps_rss_kb includes shared pages; footprint_mb / vmmap_footprint_mb are the macOS physical-footprint figures.",
            "gpu mode: default renderer selection (Metal on this Mac); cpu mode: VIVA_SOFTWARE_RENDERING=1.",
        ],
        "modes": modes,
    }
    (out_dir / "measure.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")

    lines = []
    lines.append("# KART M0 实测数据（自动生成）")
    lines.append("")
    lines.append(f"- 时间：{report['measured_at']}")
    lines.append(f"- 机器：{report['machine']}，macOS {report['mac_version']}，{report['go_version']}")
    lines.append(f"- 二进制：{binary}（{report['binary_bytes']} B）")
    lines.append(f"- 每模式 {trials} 次；启动后等待 {idle_seconds:g}s 再采样。")
    lines.append("")
    lines.append("| 模式 | 启动→首次 Paint（外部，ms） | 首次 Paint（内部，ms） | ps RSS（MB） | ps %CPU | footprint（MB） | footprint peak（MB） | vmmap footprint（MB） | vmmap peak（MB） |")
    lines.append("|---|---|---|---|---|---|---|---|---|")
    for mode in ("gpu", "cpu"):
        m = modes[mode]["median"]
        lines.append(
            f"| {mode} | {m['launch_to_first_paint_ms']} | {m['first_paint_internal_ms']} | {m['ps_rss_mb']} | "
            f"{m['ps_cpu_pct']} | {m['footprint_mb']} | {m['footprint_peak_mb']} | {m['vmmap_footprint_mb']} | {m['vmmap_peak_mb']} |"
        )
    lines.append("")
    lines.append("逐次样本（含首次启动的冷盘/冷缓存样本）：")
    lines.append("")
    lines.append("| 模式 | 次序 | 外部 ms | 内部 ms | footprint MB | footprint peak MB | vmmap MB | ps RSS KB | %CPU |")
    lines.append("|---|---|---|---|---|---|---|---|---|")
    for sample in samples:
        lines.append(
            f"| {sample['mode']} | {sample['trial']} | {sample['launch_to_first_paint_ms']} | {sample['first_paint_internal_ms']} | "
            f"{sample['footprint_mb']} | {sample['footprint_peak_mb']} | {sample['vmmap_footprint_mb']} | {sample['ps_rss_kb']} | {sample['ps_cpu_pct']} |"
        )
    lines.append("")
    lines.append("口径：`launch_to_first_paint_ms` 为父进程 Popen 到读到首次 Paint 回调打印的墙钟时间；")
    lines.append("`first_paint_internal_ms` 是应用内从包初始化到首次 `Config.Paint` 回调的时间；两者都不是窗口在屏幕上可见的时刻。")
    lines.append("`ps RSS` 含共享页，仅作对照；macOS 物理足迹以 `footprint`/`vmmap` 的物理足迹为准。")
    lines.append("")
    lines.append("完整机器可读样本见 `measure.json`。")
    (out_dir / "measure.md").write_text("\n".join(lines) + "\n")
    print("\n" + "\n".join(lines))
    return 0


if __name__ == "__main__":
    sys.exit(main())
