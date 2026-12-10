# Benchmark: asagao vs. Chrome

Our goal is to compare asagao with Chrome (headless) under the same conditions and publish memory usage, processing time and binary size. This page describes the method and holds the results. The measurement script and fixture pages are in [scripts/benchmark/](../scripts/benchmark/), so anyone can reproduce them locally.

## Method

### Conditions

- Every page in `scripts/benchmark/fixtures/` is rendered to a PNG through `file://`. The fixtures are small, fully local pages with no external resources:
  - `01-simple.html`: a minimal page
  - `02-text.html`: text-heavy, with bold, italic and several font families (exercises font lookup)
  - `03-table.html`: tables plus flex and grid layout
  - `04-js.html`: a page whose DOM is built by JavaScript
- asagao: `asagao render -format png -scale 1.3333 -o out.png page.html` (JavaScript enabled, the default). The scale makes the 595.28 pt page 794 px wide, the same width as the Chrome window. asagao renders the full page height (176-2210 px for these fixtures), while Chrome screenshots only its 794x1000 window, so asagao's numbers cover an equal or larger rendered area. The comparison is therefore like-for-like in width and conservative for asagao in height, not pixel-identical.
- Chrome: `chrome --headless --disable-gpu --no-sandbox --hide-scrollbars --window-size=794,1000 --virtual-time-budget=10000 --screenshot=out.png file://page.html`.
- Lightpanda (optional): `lightpanda fetch --dump html file://page.html`.
- Each browser and page is run 3 times (configurable) after one unmeasured warm-up run. The median is reported. Every run is a fresh process with a fresh temporary profile (Chrome included), so no run inherits cache or state from an earlier one.

### Measurements

- **Time**: wall-clock time of the whole process, from launch to exit.
- **Peak memory**: the maximum memory use, **summed over the whole process tree** and polled every 10 ms. On Linux the sum uses PSS (`Pss` in `smaps_rollup`), which splits shared pages between the sharing processes; elsewhere it falls back to RSS. Chrome uses several processes, so counting only the parent would understate it.
- **Binary size**: the size of the asagao binary, its gzip size, and, when Chrome is `chrome-headless-shell`, the total size of its directory (`--sizes`).
- The report header records the OS, architecture, date and each browser's version string.

### Environment

Results are tied to the environment in which they were measured; see the header of each result.

## Results

### Results (measured 2026-12-10, macOS arm64, median of 5 runs)

Environment: Apple M4, macOS 27.2.1. asagao is `gao` built from main `f2fdcd2` (with JavaScript and WebSocket, `-trimpath -ldflags "-s -w"`); Chrome is the headless shell of Chrome for Testing 148.0.7778.97. Lightpanda could not load `file://` pages and is not measured.

<!-- BENCHMARK-TABLE -->
| Page | Asagao time | Asagao peak memory | Chrome time | Chrome peak memory | Chrome/Asagao |
|---|---|---|---|---|---|
| 01-simple.html | 356 ms | 29.3 MB | 240 ms | 324.5 MB | 0.7x time / 11.1x memory |
| 02-text.html | 392 ms | 68.2 MB | 214 ms | 330.5 MB | 0.5x time / 4.8x memory |
| 03-table.html | 375 ms | 57.0 MB | 187 ms | 333.6 MB | 0.5x time / 5.9x memory |
| 04-js.html | 401 ms | 66.8 MB | 190 ms | 333.6 MB | 0.5x time / 5.0x memory |
<!-- /BENCHMARK-TABLE -->

- **Reading the times**: asagao's time includes the default 300 ms it waits for scripts to settle (`-settle`). The same pages with `-settle 1ms` added to `render` took 92 / 137 / 139 / 138 ms.
- **Reading the memory**: on macOS the figure is RSS summed over the process tree, which counts pages shared between Chrome processes more than once, so the memory ratios are overstated. The Linux results below (PSS) are the fairer comparison.

### A layout-heavy page (Issue #658)

A GitHub repository page (golang/go) saved as static HTML with `scripts/benchmark/perf_snapshot.sh` (JavaScript removed), measured with `perf_bench.py`; median of 3 runs on the same machine and the same file.

| asagao | Total | of which layout | Max RSS |
|---|---|---|---|
| Before the speed-ups (`e9032ed`) | 9.89 s | 8.84 s | 369 MiB |
| After the speed-ups (`f2fdcd2`) | 1.19 s | 0.04 s | 336 MiB |

On the four small fixtures, the two versions differed only within measurement noise.

### Earlier results (measured 2026-12-10, Linux x86_64 VM, median of 5 runs)

Environment: a Linux (x86_64) virtual machine; asagao is `gao` built from main `e9032ed` (before the speed-ups); Chrome is the headless shell of Chrome for Testing 156.0.8078.4. Peak memory is summed PSS.

| Page | Asagao time | Asagao peak memory | Chrome time | Chrome peak memory | Chrome/Asagao |
|---|---|---|---|---|---|
| 01-simple.html | 381 ms | 66.7 MB | 414 ms | 217.9 MB | 1.1x time / 3.3x memory |
| 02-text.html | 528 ms | 104.2 MB | 577 ms | 200.3 MB | 1.1x time / 1.9x memory |
| 03-table.html | 517 ms | 79.9 MB | 574 ms | 219.0 MB | 1.1x time / 2.7x memory |
| 04-js.html | 567 ms | 87.7 MB | 434 ms | 198.7 MB | 0.8x time / 2.3x memory |

## Binary size

macOS arm64, the same build as the measurement above. See [binary_size.md](binary_size.md) for how the size of asagao is kept down.

| Binary | Size | gzip | Directory total |
|---|---|---|---|
| asagao (`gao`, with JavaScript) | 24.4 MB | 9.1 MB | - |
| Chrome headless shell (binary only / directory total) | 150.5 MB | - | 190.4 MB |

## Reproducing

```sh
just build
python3 scripts/benchmark/benchmark.py --asagao bin/gao --sizes --json out/benchmark.json
```

Point to a specific Chrome with `--chrome /path/to/chrome-headless-shell` (or the `CHROME` environment variable) and to Lightpanda with `--lightpanda`. If Chrome is not found it is skipped and the output says so. See [scripts/benchmark/README.md](../scripts/benchmark/README.md) for all options.

## Caveats

- This is a comparison on small local fixtures. On real sites, results will differ, and asagao does not support all HTML, CSS and JavaScript (see [unsupported.md](unsupported.md)).
- Chrome headless shell and regular Chrome differ in size and in memory use. State which one was measured when quoting a number.
- On non-Linux platforms the process-tree RSS can double-count pages shared between Chrome processes, and 10 ms polling can miss short spikes anywhere.
- Lightpanda does not lay out or paint pages, so its numbers are for reference and are not a like-for-like comparison.
- Absolute values depend on the machine; look at relative values from the same run.
