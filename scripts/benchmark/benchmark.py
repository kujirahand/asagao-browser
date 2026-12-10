#!/usr/bin/env python3
"""Compare asagao with headless Chrome (and optionally Lightpanda).

Renders every fixtures/*.html through file:// under the same conditions and
measures wall-clock time and peak memory (PSS summed over the whole process tree on Linux, RSS elsewhere).
Python 3 standard library only. See README.md in this directory.
"""

import argparse
import datetime
import glob
import gzip
import json
import os
import platform
import shutil
import statistics
import subprocess
from pathlib import Path
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
FIXTURES = os.path.join(HERE, "fixtures")

POLL_INTERVAL = 0.01  # seconds
RUN_TIMEOUT = 120  # seconds per run

CHROME_NAMES = [
    "google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
    "chrome-headless-shell", "chrome",
]
CHROME_MAC_PATHS = [
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
]


# ---------------------------------------------------------------- discovery

def is_exe(path):
    return bool(path) and os.path.isfile(path) and os.access(path, os.X_OK)


def find_asagao(explicit):
    if explicit:
        return explicit if is_exe(explicit) else None
    env = os.environ.get("ASAGAO")
    if is_exe(env):
        return env
    for name in ("gao", "asagao"):
        p = os.path.join(REPO, "bin", name)
        if is_exe(p):
            return p
    for name in ("gao", "asagao"):
        p = shutil.which(name)
        if p:
            return p
    return None


def find_chrome(explicit):
    if explicit:
        return explicit if is_exe(explicit) else None
    env = os.environ.get("CHROME")
    if is_exe(env):
        return env
    for name in CHROME_NAMES:
        p = shutil.which(name)
        if p:
            return p
    for p in CHROME_MAC_PATHS:
        if is_exe(p):
            return p
    home = os.path.expanduser("~")
    patterns = [
        os.path.join(home, ".cache", "puppeteer", "chrome-headless-shell", "*", "*", "chrome-headless-shell"),
        os.path.join(home, ".cache", "puppeteer", "chrome", "*", "*", "chrome"),
        os.path.join(home, ".cache", "ms-playwright", "chromium_headless_shell-*", "*", "chrome-headless-shell"),
        os.path.join(home, ".cache", "ms-playwright", "chromium-*", "*", "chrome"),
    ]
    for pat in patterns:
        hits = sorted(glob.glob(pat), reverse=True)
        for h in hits:
            if is_exe(h):
                return h
    return None


def find_lightpanda(explicit):
    if explicit:
        return explicit if is_exe(explicit) else None
    env = os.environ.get("LIGHTPANDA")
    if is_exe(env):
        return env
    return shutil.which("lightpanda")


def version_of(cmd, args):
    try:
        out = subprocess.run([cmd] + args, capture_output=True, text=True, timeout=20)
        text = (out.stdout or out.stderr).strip()
        return text.splitlines()[0] if text else "unknown"
    except Exception as e:  # noqa: BLE001 - best effort only
        return "unknown (%s)" % e


# ------------------------------------------------------------ process tree

def _snapshot_proc():
    """Return {pid: (ppid, rss_bytes)} using /proc (Linux)."""
    page = os.sysconf("SC_PAGE_SIZE")
    snap = {}
    for name in os.listdir("/proc"):
        if not name.isdigit():
            continue
        try:
            with open("/proc/%s/stat" % name) as f:
                stat = f.read()
            # The command name may contain spaces/parens; split after the last ')'.
            rest = stat[stat.rindex(")") + 2:].split()
            ppid = int(rest[1])
            with open("/proc/%s/statm" % name) as f:
                rss_pages = int(f.read().split()[1])
            snap[int(name)] = (ppid, rss_pages * page)
        except (OSError, ValueError, IndexError):
            continue  # process vanished or unreadable
    return snap


def _snapshot_ps():
    """Return {pid: (ppid, rss_bytes)} using ps (macOS and other POSIX)."""
    try:
        out = subprocess.run(["ps", "-A", "-o", "pid=,ppid=,rss="],
                             capture_output=True, text=True, timeout=5).stdout
    except Exception:  # noqa: BLE001
        return {}
    snap = {}
    for line in out.splitlines():
        parts = line.split()
        if len(parts) != 3:
            continue
        try:
            snap[int(parts[0])] = (int(parts[1]), int(parts[2]) * 1024)
        except ValueError:
            continue
    return snap


snapshot = _snapshot_proc if os.path.isdir("/proc/self") else _snapshot_ps


def _pss_bytes(pid):
    """Proportional set size of one process from smaps_rollup, or None.

    PSS splits shared pages between the processes that share them, so a
    summed PSS over a process tree does not double-count shared libraries
    the way a summed RSS does (Chrome runs many processes that share a lot).
    """
    try:
        with open("/proc/%d/smaps_rollup" % pid) as f:
            for line in f:
                if line.startswith("Pss:"):
                    return int(line.split()[1]) * 1024
    except (OSError, ValueError, IndexError):
        pass
    return None


def tree_rss(root_pid):
    """Peak memory of root_pid and all of its descendants, in bytes.

    On Linux this sums PSS (see _pss_bytes); elsewhere it sums RSS from ps,
    which over-counts shared pages for multi-process browsers.
    """
    snap = snapshot()
    children = {}
    for pid, (ppid, _) in snap.items():
        children.setdefault(ppid, []).append(pid)
    tree = []
    stack = [root_pid]
    seen = set()
    while stack:
        pid = stack.pop()
        if pid in seen:
            continue
        seen.add(pid)
        tree.append(pid)
        stack.extend(children.get(pid, []))
    total = 0
    for pid in tree:
        if pid not in snap:
            continue
        pss = _pss_bytes(pid) if snapshot is _snapshot_proc else None
        total += pss if pss is not None else snap[pid][1]
    return total


def run_measured(argv):
    """Run argv; return (ok, seconds, peak_rss_bytes, detail)."""
    start = time.perf_counter()
    try:
        proc = subprocess.Popen(argv, stdin=subprocess.DEVNULL,
                                stdout=subprocess.DEVNULL, stderr=subprocess.PIPE,
                                start_new_session=True)
    except OSError as e:
        return False, 0.0, 0, str(e)
    peak = 0
    timed_out = False
    while proc.poll() is None:
        peak = max(peak, tree_rss(proc.pid))
        if time.perf_counter() - start > RUN_TIMEOUT:
            timed_out = True
            try:
                os.killpg(proc.pid, 9)
            except OSError:
                proc.kill()
            break
        time.sleep(POLL_INTERVAL)
    elapsed = time.perf_counter() - start
    proc.wait()
    # Reap any leftovers (e.g. Chrome helper processes) in the process group
    # BEFORE reading stderr: a leftover child inherits the stderr pipe and
    # would keep read() waiting for EOF long after the parent has exited.
    try:
        os.killpg(proc.pid, 9)
    except OSError:
        pass
    err = proc.stderr.read().decode("utf-8", "replace").strip() if proc.stderr else ""
    if proc.stderr:
        proc.stderr.close()
    if timed_out:
        return False, elapsed, peak, "timeout after %ds" % RUN_TIMEOUT
    if proc.returncode != 0:
        return False, elapsed, peak, "exit %d: %s" % (proc.returncode, err[-300:])
    return True, elapsed, peak, ""


# ----------------------------------------------------------------- adapters

def asagao_cmd(exe, page, out, tmp):
    # The default page is 595.28 pt wide; scale 1.3333 renders it 794 px
    # wide, the same width as the Chrome window below (see docs/benchmark).
    return [exe, "render", "-format", "png", "-scale", "1.3333", "-o", out, page]


def chrome_cmd(exe, page, out, tmp):
    return [
        exe, "--headless", "--disable-gpu", "--no-sandbox", "--hide-scrollbars",
        "--window-size=794,1000", "--virtual-time-budget=10000",
        "--user-data-dir=" + os.path.join(tmp, "chrome-profile"),
        "--screenshot=" + out, Path(page).as_uri(),
    ]


def lightpanda_cmd(exe, page, out, tmp):
    return [exe, "fetch", "--dump", "html", Path(page).as_uri()]


ADAPTERS = {
    "asagao": (asagao_cmd, True),
    "chrome": (chrome_cmd, True),
    "lightpanda": (lightpanda_cmd, False),  # (builder, produces an image file)
}


def measure(name, exe, page, runs):
    build, makes_file = ADAPTERS[name]
    times, rss, errors = [], [], []
    for i in range(runs + 1):  # first run is a warm-up and is not recorded
        # A fresh temp dir per run: Chrome gets a fresh profile every run,
        # so no run inherits cache or state from the warm-up or prior runs.
        with tempfile.TemporaryDirectory(prefix="asagao-bench-") as tmp:
            out = os.path.join(tmp, "out.png")
            ok, sec, peak, detail = run_measured(build(exe, page, out, tmp))
            if ok and makes_file and (not os.path.isfile(out) or os.path.getsize(out) == 0):
                ok, detail = False, "no output file produced"
            if not ok:
                errors.append(detail)
                continue
            if i > 0:
                times.append(sec)
                rss.append(peak)
    return {"times": times, "peak_rss": rss, "errors": errors}


# ------------------------------------------------------------------- output

def fmt_time(sec):
    return "%.0f ms" % (sec * 1000) if sec < 1 else "%.2f s" % sec


def fmt_mb(b):
    return "%.1f MB" % (b / (1024 * 1024))


def summarize(res):
    if not res or not res["times"]:
        return None
    return {"time": statistics.median(res["times"]),
            "rss": statistics.median(res["peak_rss"])}


def cell(s, key, fmt):
    return fmt(s[key]) if s else "n/a"


def ratio(a, b):
    if not a or not b or not b["time"] or not b["rss"]:
        return "n/a"
    return "%.1fx time / %.1fx memory" % (a["time"] / b["time"], a["rss"] / b["rss"])


def dir_size(path):
    total = 0
    for root, _, files in os.walk(path):
        for f in files:
            try:
                total += os.path.getsize(os.path.join(root, f))
            except OSError:
                pass
    return total


def gzip_size(path):
    total = 0
    comp = gzip.GzipFile(fileobj=_Counter(), mode="wb", compresslevel=9)
    sink = comp.fileobj
    with open(path, "rb") as f:
        while True:
            chunk = f.read(1 << 20)
            if not chunk:
                break
            comp.write(chunk)
    comp.close()
    total = sink.n
    return total


class _Counter:
    def __init__(self):
        self.n = 0

    def write(self, data):
        self.n += len(data)
        return len(data)

    def flush(self):
        pass


def collect_sizes(asagao, chrome):
    sizes = {}
    if asagao:
        real = os.path.realpath(asagao)
        sizes["asagao"] = {"path": asagao, "bytes": os.path.getsize(real),
                           "gzip_bytes": gzip_size(real)}
    if chrome:
        real = os.path.realpath(chrome)
        entry = {"path": chrome, "bytes": os.path.getsize(real)}
        if "headless-shell" in os.path.basename(real):
            entry["dir_bytes"] = dir_size(os.path.dirname(real))
        sizes["chrome"] = entry
    return sizes


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--asagao", help="path to the asagao (or gao) binary")
    ap.add_argument("--chrome", help="path to Chrome / chrome-headless-shell")
    ap.add_argument("--lightpanda", help="path to the lightpanda binary")
    ap.add_argument("--runs", type=int, default=3, help="measured runs per browser and page (default 3; one extra warm-up run is not measured)")
    ap.add_argument("--fixtures", default=FIXTURES, help="directory of .html fixtures")
    ap.add_argument("--json", metavar="PATH", help="also write machine-readable results to PATH")
    ap.add_argument("--sizes", action="store_true", help="also report binary sizes")
    args = ap.parse_args()

    if args.runs < 1:
        ap.error("--runs must be at least 1")

    asagao = find_asagao(args.asagao)
    if not asagao:
        print("error: asagao binary not found (use --asagao, ASAGAO, or build into bin/)", file=sys.stderr)
        return 2
    chrome = find_chrome(args.chrome)
    lightpanda = find_lightpanda(args.lightpanda)

    pages = sorted(glob.glob(os.path.join(os.path.abspath(args.fixtures), "*.html")))
    if not pages:
        print("error: no .html fixtures in %s" % args.fixtures, file=sys.stderr)
        return 2

    targets = [("asagao", asagao)]
    if chrome:
        targets.append(("chrome", chrome))
    if lightpanda:
        targets.append(("lightpanda", lightpanda))

    env = {
        "date": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d %H:%M:%S UTC"),
        "os": platform.platform(),
        "arch": platform.machine(),
        "cpus": os.cpu_count(),
        "python": platform.python_version(),
        "runs": args.runs,
        "versions": {
            "asagao": version_of(asagao, ["version"]),
            "chrome": version_of(chrome, ["--version"]) if chrome else "skipped (not found)",
            "lightpanda": version_of(lightpanda, ["version"]) if lightpanda else "skipped (not found)",
        },
    }

    results = {}  # page -> browser -> measurement
    asagao_failed = False
    for page in pages:
        pname = os.path.basename(page)
        results[pname] = {}
        for name, exe in targets:
            print("measuring %s / %s ..." % (name, pname), file=sys.stderr)
            res = measure(name, exe, page, args.runs)
            results[pname][name] = res
            if res["errors"]:
                print("  %d failed run(s): %s" % (len(res["errors"]), res["errors"][0]), file=sys.stderr)
            if name == "asagao" and res["errors"]:
                asagao_failed = True

    sizes = collect_sizes(asagao, chrome) if args.sizes else None

    # Markdown report
    print("# Benchmark results\n")
    print("- Date: %s" % env["date"])
    print("- OS / arch: %s / %s (%s CPUs)" % (env["os"], env["arch"], env["cpus"]))
    print("- Runs: %d measured (+1 warm-up), median reported" % args.runs)
    for k, v in env["versions"].items():
        print("- %s: %s" % (k, v))
    if not chrome:
        print("- Chrome was not found and was skipped.")
    print("- Peak memory is summed over the whole process tree (PSS on Linux, RSS elsewhere).\n")

    print("| Page | Asagao time | Asagao peak memory | Chrome time | Chrome peak memory | Chrome/Asagao |")
    print("|---|---|---|---|---|---|")
    for pname, per in results.items():
        a = summarize(per.get("asagao"))
        c = summarize(per.get("chrome")) if chrome else None
        print("| %s | %s | %s | %s | %s | %s |" % (
            pname, cell(a, "time", fmt_time), cell(a, "rss", fmt_mb),
            cell(c, "time", fmt_time), cell(c, "rss", fmt_mb), ratio(c, a)))

    if lightpanda:
        print("\nLightpanda does not render; fetch + DOM dump only (reference values).\n")
        print("| Page | Lightpanda time | Lightpanda peak memory |")
        print("|---|---|---|")
        for pname, per in results.items():
            lp = summarize(per.get("lightpanda"))
            print("| %s | %s | %s |" % (pname, cell(lp, "time", fmt_time), cell(lp, "rss", fmt_mb)))

    if sizes:
        print("\n| Binary | Size | gzip | Directory total |")
        print("|---|---|---|---|")
        for name, s in sizes.items():
            print("| %s | %s | %s | %s |" % (
                name, fmt_mb(s["bytes"]),
                fmt_mb(s["gzip_bytes"]) if "gzip_bytes" in s else "-",
                fmt_mb(s["dir_bytes"]) if "dir_bytes" in s else "-"))

    if args.json:
        payload = {"environment": env, "results": results, "sizes": sizes}
        with open(args.json, "w") as f:
            json.dump(payload, f, indent=2)
            f.write("\n")

    return 1 if asagao_failed else 0


if __name__ == "__main__":
    sys.exit(main())
