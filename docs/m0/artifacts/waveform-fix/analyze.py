#!/usr/bin/env python3
"""Recompute the waveform first-frame fix numbers from the archived VIVA_TRACE logs.

Usage (from this directory): python3 analyze.py

Definitions follow Viva v0.7.3 internal/frametrace/frametrace.go and
app/painter.go:
- paint: sum of every page paint pass since the previous frame (event passes
  and their click callbacks included), including page declaration, layout,
  Canvas recording and CPU path tessellation; excludes publish/GPU/present.
- publish: painter.publish() after the paint passes (retained-frame reconcile).
- present: end of publish/handover to the platform's frame-presented callback.
- input-to-present: last input event -> frame presented (includes paint+publish+present).
- present-interval: previous presented non-empty frame -> this presented frame;
  includes idle/input waiting and vsync, so only active-window frames are
  compared and excluded >=100 ms intervals are reported explicitly.
"""
import math
import os
import re
import statistics

HERE = os.path.dirname(os.path.abspath(__file__))


def parse(name):
    rows = []
    with open(os.path.join(HERE, name), errors="replace") as f:
        for ln in f:
            if " frame " not in ln:
                continue
            d = {}
            for k in ["paint", "publish", "present", "present-interval", "input-to-present", "input-age"]:
                m = re.search(rf" {k}=([0-9.]+)ms", ln)
                if m:
                    d[k] = float(m.group(1))
            m = re.search(r" frame (\d+) ", ln)
            d["n"] = int(m.group(1))
            m = re.search(r"passes=(\d+)", ln)
            d["passes"] = int(m.group(1))
            m = re.search(r"instances=(\d+)", ln)
            d["instances"] = int(m.group(1))
            m = re.search(r"changed=(\S+)", ln)
            d["changed"] = m.group(1)
            m = re.search(r"reason=(\S+)", ln)
            d["reason"] = m.group(1)
            d["raw"] = ln.strip()
            rows.append(d)
    return rows


def st(values):
    s = sorted(values)
    n = len(s)
    if n == 0:
        return "n/a"
    p95 = s[min(n - 1, max(0, int(round(0.95 * n)) - 1))]
    return f"n={n} p50={statistics.median(s):.3f} p95={p95:.3f} max={max(s):.3f} mean={statistics.mean(s):.3f}"


def load_row(name):
    rows = parse(name)
    r = [r for r in rows if r["n"] == 7][0]
    return r


def report_metric(rows, key, suffix=""):
    vals = [r[key] for r in rows if key in r]
    print(f"  {key}{suffix}: {st(vals)}")


def report_group(title, rows):
    print(f"## {title}")
    print(f"  frames={len(rows)}")
    for k in ["paint", "publish", "present", "input-to-present"]:
        report_metric(rows, k)
    if rows and all("paint" in r and "publish" in r for r in rows):
        print(f"  paint+publish: {st([r['paint'] + r['publish'] for r in rows])}")
    iv = [r["present-interval"] for r in rows if "present-interval" in r]
    active = [v for v in iv if v < 100]
    excluded = [round(v, 1) for v in iv if v >= 100]
    print(f"  present-interval(<100ms): {st(active)}")
    print(f"  present-interval excluded >=100ms: {excluded}")
    print()


print("=========== 200k demo load, frame 7 (real window, VIVA_TRACE, 960x640) ===========")
for name in [
    "before-loadmotion.log", "before-load-1.log", "before-load-2.log", "before-full.log",
    "after-loadmotion.log", "after-load-1.log", "after-load-2.log", "after-load-3.log", "after-full.log",
]:
    r = load_row(name)
    print(f"{name}: paint={r.get('paint')}ms publish={r.get('publish')}ms present={r.get('present')}ms "
          f"input-to-present={r.get('input-to-present')}ms input-age={r.get('input-age')}ms "
          f"present-interval={r.get('present-interval')}ms passes={r.get('passes')} "
          f"instances={r.get('instances')} changed={r.get('changed')}")
print()

print("=========== steady 60 Hz pointer motion over the 200k chart (frames 9..247, changed=4) ===========")
for name in ["before-loadmotion.log", "after-loadmotion.log", "after-full.log"]:
    rows = [r for r in parse(name) if 9 <= r["n"] <= 247 and r["changed"] == "4"]
    report_group(f"{name} pointer-motion frames", rows)

print("=========== after-full: wheel-zoom coalesced frame and paused drag ===========")
rows = parse("after-full.log")
zoom = [r for r in rows if r["n"] == 248]
print("## after-full zoom frame 248 (20 scroll events coalesced into one changed frame)")
for r in zoom:
    print(f"  paint={r.get('paint')}ms publish={r.get('publish')}ms present={r.get('present')}ms "
          f"input-to-present={r.get('input-to-present')}ms changed={r.get('changed')} shrink={('shrink' in r['raw'])}")
print()
drag = [r for r in rows if 253 <= r["n"] <= 312 and r["changed"] not in ("0",) and r["instances"] > 20000]
report_group("after-full paused drag frames 253..312 (60 steps, chart path rebuilt)", drag)

print("=========== exceedance checks ===========")
for name in ["before-full.log", "after-full.log", "after-loadmotion.log"]:
    rows = parse(name)
    slow_paint = [(r["n"], r["paint"]) for r in rows if r["paint"] > 16.6]
    slow_input = [(r["n"], r.get("input-to-present")) for r in rows if r.get("input-to-present", 0) > 100]
    print(f"{name}: frames paint>16.6ms={slow_paint}; frames input-to-present>100ms={slow_input}")
