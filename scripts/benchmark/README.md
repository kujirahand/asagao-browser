# Benchmark scripts

`benchmark.py` renders the pages in `fixtures/` with asagao and, when available, headless Chrome and Lightpanda, and reports wall-clock time and peak memory. See [docs/benchmark.md](../../docs/benchmark.md) for the background and published results.

## Requirements

- Python 3 (standard library only). POSIX systems (Linux, macOS).
- An `asagao` or `gao` binary built with JavaScript (`just build`), given with `--asagao`, the `ASAGAO` environment variable, or placed in `bin/`.
- Optional: Chrome or `chrome-headless-shell` (`--chrome`, the `CHROME` environment variable, `PATH`, or `~/.cache/puppeteer`). If it is not found, Chrome is skipped and the output says so.
- Optional: `lightpanda` (`--lightpanda`, the `LIGHTPANDA` environment variable, or `PATH`).

## Usage

```sh
just build
python3 scripts/benchmark/benchmark.py --asagao bin/gao --sizes --json out/benchmark.json
```

Options: `--runs N` (measured runs per browser and page, default 3; one extra warm-up run is not measured), `--fixtures DIR`, `--chrome PATH`, `--lightpanda PATH`, `--sizes`, `--json PATH`.

A Markdown table is printed to standard output; progress goes to standard error. The exit code is non-zero if asagao fails on any page. A missing Chrome is not a failure.

## What is measured

| Browser | Command |
|---|---|
| asagao | `asagao render -format png -o out.png page.html` |
| Chrome | `chrome --headless --disable-gpu --no-sandbox --hide-scrollbars --window-size=794,1000 --virtual-time-budget=10000 --screenshot=out.png file://page.html` |
| Lightpanda | `lightpanda fetch --dump html file://page.html` |

Each run is a fresh process with a fresh temporary profile (Chrome included), so no run inherits cache or state from an earlier one. The reported value is the median of the measured runs.

## Notes on the numbers

- **Peak memory is the sum over the whole process tree**, polled every 10 ms. Chrome is multi-process (browser, renderer, GPU/utility processes), so measuring only the parent would understate it. On Linux the script sums **PSS** (`Pss` in `/proc/<pid>/smaps_rollup`), which splits shared pages between the processes sharing them, so shared libraries are not counted several times. On other platforms it falls back to summed RSS, which can double-count shared pages and is an upper-bound style figure.
- Polling can miss very short spikes, and short-lived runs have few samples.
- Absolute numbers depend on the machine, OS and Chrome build. Compare relative values measured in the same run on the same machine.
- Chrome includes browser start-up in its time; so does asagao's process start. Both are one process launch per page.
- Lightpanda does not lay out or paint, so its values are for reference only.
- The fixtures are small local pages; results on real sites will differ.

## Layout performance on one page (Issue #658)

Two scripts measure a single slow page repeatably, without Chrome:

```sh
# 1. Freeze a page (curl + scripts/layout-diff/freeze.py). The output goes to
#    out/perf/<host>/ by default, which is git-ignored. Do not commit it.
scripts/benchmark/perf_snapshot.sh https://github.com/

# 2. Render the snapshot N times (default 5) with -profile; print medians and
#    write every run plus the environment (git SHA, OS, CPU, Go version, build
#    tags) to JSON. --cpuprofile keeps a CPU profile of the last run.
python3 scripts/benchmark/perf_bench.py --asagao bin/gao out/perf/github.com/frozen.html \
    --runs 5 --json out/perf/github.json --cpuprofile out/perf/github.cpu.prof
go tool pprof -top bin/gao out/perf/github.cpu.prof
```

`perf_bench.py` records wall time, the `-profile` phases and counters, and peak RSS (from `wait4`, no `/usr/bin/time` needed). A run longer than `--timeout` (default 300 s) gets SIGTERM, so the breakdown and CPU profile of a cut-off run are still written. Arguments after `--` are passed to `render`. The render viewport is the `render` default (there is no width flag). Medians use only successful runs (exit 0, not timed out); all runs stay in the JSON. `perf_bench.py` is Unix-only (it uses `os.wait4`). Nothing is compared against a threshold.

Synthetic nesting benchmarks for the layout engine (flex row/column, grid, table, inline-block, depth 2 to 12) live in `internal/layout/perf_bench_test.go`:

```sh
go test -run '^$' -bench BenchmarkNested -benchtime 1x ./internal/layout/
```

ns/op across depths shows linear versus exponential growth; `scratch/op` and `contentWidths/op` are the layout counters of one extra run.
