#!/usr/bin/env python3
"""Repeatable render timing for one input (Issue #658).

Renders the same file N times with `render -profile` and records, per run,
the wall time, the load-breakdown phases and counters, and the peak RSS of
the process (from wait4, so no /usr/bin/time is needed). It prints the
median of each value and writes everything, plus the environment (git SHA,
OS, CPU, Go version, build tags), to JSON.

Usage:
  perf_bench.py --asagao bin/gao frozen.html [--runs 5] [--json out/perf/r.json]
                [--cpuprofile out/perf/cpu.prof] [--timeout 300] [-- extra render args]

A run that exceeds --timeout is sent SIGTERM so that render writes its
breakdown (and CPU profile) before exiting; it is recorded as timed out.
Not a test: no value is compared against a threshold.
"""
import argparse
import json
import os
import platform
import re
import signal
import statistics
import subprocess
import sys
import tempfile
import time

BREAKDOWN = re.compile(r"^load-breakdown\s+(.*)$")
TOTAL = re.compile(r"^total=(\S+)")
PHASE = re.compile(r"^(?:うち\s+)?(\S+) \((\w+)\): (\S+)(?: \(([\d.]+)%\))?$")
COUNT = re.compile(r"^count (\S+): (\d+)$")
DURATION = re.compile(r"([\d.]+)(ns|µs|us|ms|s|m|h)")
UNITS = {"ns": 1e-9, "µs": 1e-6, "us": 1e-6, "ms": 1e-3, "s": 1.0, "m": 60.0, "h": 3600.0}


def parse_duration(text):
    """Go Duration string (1m2.5s, 340ms) -> seconds."""
    return sum(float(n) * UNITS[u] for n, u in DURATION.findall(text))


def parse_breakdown(stderr_text):
    out = {"total": None, "phases": {}, "sub": {}, "counts": {}}
    for line in stderr_text.splitlines():
        m = BREAKDOWN.match(line)
        if not m:
            continue
        body = m.group(1).strip()
        t = TOTAL.match(body)
        if t:
            out["total"] = parse_duration(t.group(1))
            continue
        c = COUNT.match(body)
        if c:
            out["counts"][c.group(1)] = int(c.group(2))
            continue
        p = PHASE.match(body)
        if p:
            key = "sub" if body.startswith("うち") else "phases"
            out[key][p.group(2)] = parse_duration(p.group(3))
    return out


def run_once(binary, target, extra, timeout, cpuprofile):
    with tempfile.TemporaryDirectory() as tmp:
        cmd = [binary, "render", "-profile", "-format", "png", "-o", os.path.join(tmp, "out.png")]
        if cpuprofile:
            cmd += ["-cpuprofile", cpuprofile]
        cmd += extra + [target]
        errf = open(os.path.join(tmp, "stderr.txt"), "w+b")
        start = time.monotonic()
        proc = subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=errf)
        timed_out = False
        deadline = start + timeout
        while True:
            pid, status, ru = os.wait4(proc.pid, os.WNOHANG)
            if pid:
                break
            if not timed_out and time.monotonic() > deadline:
                timed_out = True
                try:
                    proc.send_signal(signal.SIGTERM)
                except ProcessLookupError:
                    pass  # exited right after the check
                deadline = time.monotonic() + 30
            elif timed_out and time.monotonic() > deadline:
                try:
                    proc.kill()
                except ProcessLookupError:
                    pass
                deadline = time.monotonic() + 30
            time.sleep(0.05)
        wall = time.monotonic() - start
        errf.seek(0)
        stderr_text = errf.read().decode("utf-8", errors="replace")
        errf.close()
        # ru_maxrss is KB on Linux and bytes on macOS.
        rss_kb = ru.ru_maxrss / 1024 if sys.platform == "darwin" else ru.ru_maxrss
        res = parse_breakdown(stderr_text)
        res.update(wall=wall, max_rss_kb=int(rss_kb), timed_out=timed_out,
                   exit=os.waitstatus_to_exitcode(status))
        return res


def sh(cmd, cwd=None):
    try:
        return subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=30).stdout.strip()
    except (OSError, subprocess.SubprocessError):
        return ""


def environment(binary):
    here = os.path.dirname(os.path.abspath(__file__))
    cpu = ""
    try:
        with open("/proc/cpuinfo") as f:
            for line in f:
                if line.startswith("model name"):
                    cpu = line.split(":", 1)[1].strip()
                    break
    except OSError:
        cpu = sh(["sysctl", "-n", "machdep.cpu.brand_string"]) or platform.processor()
    modinfo = sh(["go", "version", "-m", binary])
    tags = re.search(r"-tags=(\S+)", modinfo)
    return {
        "git_sha": sh(["git", "rev-parse", "HEAD"], cwd=here),
        "git_dirty": bool(sh(["git", "status", "--porcelain"], cwd=here)),
        "os": platform.platform(),
        "cpu": cpu,
        "cpu_count": os.cpu_count(),
        "go_version": sh(["go", "version"]) or (modinfo.splitlines()[0] if modinfo else ""),
        "build_tags": tags.group(1) if tags else "(unknown)",
        "viewport": "render default (render has no width flag)",
        "binary": os.path.abspath(binary),
    }


def median(values):
    values = [v for v in values if v is not None]
    return statistics.median(values) if values else None


def is_success(r):
    return r["exit"] == 0 and not r["timed_out"]


def summarize(runs):
    """Medians over the successful runs only; None when there are none."""
    runs = [r for r in runs if is_success(r)]
    if not runs:
        return None
    s = {"wall": median([r["wall"] for r in runs]),
         "total": median([r["total"] for r in runs]),
         "max_rss_kb": median([r["max_rss_kb"] for r in runs]),
         "phases": {}, "sub": {}, "counts": {}}
    for key in ("phases", "sub", "counts"):
        names = sorted({n for r in runs for n in r[key]})
        for n in names:
            s[key][n] = median([r[key].get(n) for r in runs])
    return s


def print_summary(s, n):
    print(f"median of {n} successful runs")
    print(f"  wall            {s['wall']:.3f}s")
    if s["total"] is not None:
        print(f"  load total      {s['total']:.3f}s")
    for name, v in sorted(s["phases"].items(), key=lambda kv: -kv[1]):
        print(f"  phase {name:<8} {v:.3f}s")
    for name, v in sorted(s["sub"].items()):
        print(f"    sub {name:<8} {v:.3f}s")
    print(f"  max RSS         {s['max_rss_kb'] / 1024:.1f} MiB")
    for name, v in s["counts"].items():
        print(f"  count {name}: {v:.0f}")


def main():
    argv = sys.argv[1:]
    extra = []
    if "--" in argv:
        i = argv.index("--")
        argv, extra = argv[:i], argv[i + 1:]
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("input", help="HTML file (e.g. out/perf/<host>/frozen.html) or URL")
    ap.add_argument("--asagao", default=os.environ.get("ASAGAO", "bin/gao"), help="asagao/gao binary")
    ap.add_argument("--runs", type=int, default=5)
    ap.add_argument("--timeout", type=float, default=300.0, help="seconds per run before SIGTERM")
    ap.add_argument("--json", help="write all runs and the environment here")
    ap.add_argument("--cpuprofile", help="also write a CPU profile of the last run here")
    args = ap.parse_args(argv)
    if args.runs < 1:
        ap.error("--runs must be at least 1")
    if not args.timeout > 0:
        ap.error("--timeout must be a positive number")

    runs = []
    for i in range(args.runs):
        cpu = args.cpuprofile if i == args.runs - 1 else None
        r = run_once(args.asagao, args.input, extra, args.timeout, cpu)
        runs.append(r)
        flag = " (timed out)" if r["timed_out"] else ""
        print(f"run {i + 1}/{args.runs}: wall {r['wall']:.3f}s rss {r['max_rss_kb'] / 1024:.0f} MiB exit {r['exit']}{flag}",
              file=sys.stderr)
    summary = summarize(runs)
    if summary is None:
        print(f"no successful run out of {len(runs)} (exit 0 and not timed out): no median to report")
    else:
        print_summary(summary, sum(1 for r in runs if is_success(r)))
    if args.json:
        os.makedirs(os.path.dirname(os.path.abspath(args.json)), exist_ok=True)
        with open(args.json, "w") as f:
            json.dump({"environment": environment(args.asagao), "input": args.input,
                       "extra_args": extra, "summary": summary, "runs": runs}, f, indent=2, ensure_ascii=False)
    return 1 if any(r["exit"] not in (0,) for r in runs) else 0


if __name__ == "__main__":
    sys.exit(main())
