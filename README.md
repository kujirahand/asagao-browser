![asagao-browser](docs/logo-800.png)

# asagao-browser - A mini browser written in Go

[日本語 README](README-ja.md)

`asagao` is a mini browser written in Go. It supports displaying HTML, Markdown and SVG.

It can be used as a web browser and is useful for exporting pages as images or PDFs. It can also scrape using CSS queries and work as a linter.

It is pure Go and uses neither Chromium nor WebView. Its JavaScript engine is [sobek](https://github.com/grafana/sobek). The distribution is under 20 MB (gzip), compared with over 170 MB for Chromium, although asagao does not support all HTML, CSS and JavaScript.

## Compared with Chrome

Our goal is to compare asagao with Chrome (headless) under the same conditions and publish the memory usage, processing time and binary size. The measurements use local fixture pages and a script you can run yourself; see [docs/benchmark.md](docs/benchmark.md) for the method and results.

- **Binary size**: the asagao binary is 35.4 MB (17.9 MB gzip), compared with 197.9 MB for the Chrome headless shell binary alone (271.9 MB for its whole directory) — about **1/6 the size**. See [docs/binary_size.md](docs/binary_size.md) for details.
- **Memory and time**: in the measured results below (local fixtures, 2026-12-10; peak memory is PSS summed over the whole process tree), asagao used about **1/2 to 1/3 of Chrome's memory**. Processing time was close to Chrome's on three pages and slower on the JavaScript-built page. See [docs/benchmark.md](docs/benchmark.md) for the method and caveats.

<!-- BENCHMARK-TABLE -->
| Page | Asagao time | Asagao peak memory | Chrome time | Chrome peak memory | Chrome/Asagao |
|---|---|---|---|---|---|
| 01-simple.html | 381 ms | 66.7 MB | 414 ms | 217.9 MB | 1.1x time / 3.3x memory |
| 02-text.html | 528 ms | 104.2 MB | 577 ms | 200.3 MB | 1.1x time / 1.9x memory |
| 03-table.html | 517 ms | 79.9 MB | 574 ms | 219.0 MB | 1.1x time / 2.7x memory |
| 04-js.html | 567 ms | 87.7 MB | 434 ms | 198.7 MB | 0.8x time / 2.3x memory |
<!-- /BENCHMARK-TABLE -->

## Installation

Open a terminal (PowerShell on Windows, or a terminal on macOS/Linux) and run:

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh

# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex

# If Go is installed (command line only)
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest
```

See the [tutorial](https://github.com/kujirahand/asagao-browser/blob/main/docs/tutorial.md) for usage details.

## Using the app version as a "simple browser"

The installer above also installs the app version, so you can browse without a terminal:

- **macOS**: `Asagao.app` in `~/Applications` — open it from Launchpad or the Applications folder.
- **Linux**: an "Asagao" entry with the app icon is added to your application launcher.
- **Windows**: double-click `asagao.exe` (with the app icon) in `%LOCALAPPDATA%\Programs\asagao`.

Launching the app opens the start page. From there, type a URL into the address bar and browse as with an ordinary browser — tabs, bookmarks and history are all there.

Note: asagao renders pages with its own mini engine, so there are limits to what sites it can show. Pages that depend on heavy JavaScript, or sites with strict server-side bot checks, may not display correctly.

## Current status

- It renders a reasonable range of HTML, CSS and JavaScript.
- It can open Markdown and SVG files directly in the graphical viewer.
- It achieves reasonable results on the html5lib-tests shared test suite (94.5% tree construction, 86.1% tokenizer, and 76.7% linter).
- It supports GET/POST form submissions, cookies and forms, and can run web applications.
- It supports [automation](docs/selenium-webdriver.md) with Selenium WebDriver.
- It also speaks a minimal [Chrome DevTools Protocol (CDP)](docs/cdp.md): run `gao cdp` and drive it from a CDP client over WebSocket (page navigation, JavaScript evaluation, DOM queries and screenshots).

See [docs/unsupported.md](docs/unsupported.md) for a detailed list of unsupported HTML tags, CSS properties and JavaScript objects.

## Running

Run commands such as these to start the browser:

```sh
# Open the local file sample/sample.html
./asagao browser sample/sample.html
# Open a web page
./asagao browser https://kujirahand.com/
```

The argument can be a local HTML file or an http/https URL. If the first argument to `asagao` starts with `http://` or `https://`, is an existing file, or ends in `.html`, `.htm` or `.md`, it is treated as a page to open.

## Headless rendering (asagao render)

`asagao render` loads a page without opening a window, runs JavaScript, waits for it to settle, and writes the result. Scripts and AI agents can use it to see how a page built by scripts actually looks.

```sh
go build -tags asagao_js -o bin/asagao ./cmd/asagao
```

Add `-verbose` to `asagao render` or `asagao query` to print debug information (fetches, JavaScript console messages, a summary) to stderr. Errors and warnings are colored (red / yellow) only when stderr is a terminal; `NO_COLOR` or `TERM=dumb` turns the color off, and piped output is never colored.

See the [command guide](docs/command.md) for render examples, browser automation, and how the browser works.

## License

MIT
