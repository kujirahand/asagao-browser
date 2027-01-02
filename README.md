![asagao-browser](docs/logo-800.png)

# Asagao — a mini browser built entirely in Go, under 20 MB

[日本語 README](README-ja.md)

**A browser engine in pure Go — no Chromium, no WebView. Browse,
screenshot, export to PDF and scrape pages from a single binary under
20 MB (gzipped).**

`asagao` renders HTML, Markdown and SVG with its own rendering engine.
It comes as two commands: **`asagao`**, a portable mini browser, and
**`gao`**, a headless build for the terminal.
The headless version is handy for AI agents and custom scripts.

Committed to pure Go for JavaScript as well, it ships with the
[jswani](https://github.com/kujirahand/jswani-go) JS engine.
The download is under 20 MB gzipped (a Chromium download is over 170 MB).

With asagao, you can browse a fair number of websites.
Its real strength, however, is working with AI agents and automation.

That strength comes from how light it is. The download is small and
memory use stays modest, so asagao works as a true mini browser:
drop it onto a small machine such as a Raspberry Pi and run it just
when you need it. In our headless benchmark rendering small HTML
pages, it used roughly **one-half to one-third of Chrome's memory**.

It is just as handy as a tool as it is as a browser. Render HTML/CSS
to PDF, capture a page as an image after its JavaScript has run, or
turn it into Markdown that an AI can read.

Convert web app output (HTML/JS) to Markdown to feed into an AI agent,
or write charts and documents in HTML/Markdown and export them as PDFs or images — how you use it is up to you.

![asagao opening a page](docs/asagao-preview.png)

## Quick start

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh

# Windows (PowerShell)
irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex

# If Go is installed (command line only)
go install -tags asagao_js github.com/kujirahand/asagao-browser/cmd/asagao@latest

# Open a page in the app
asagao browser https://example.com

# Or render to PNG without opening a window
asagao render https://example.com -o out.png
```

See [Installation](#installation) below for the full install options.

## asagao and gao

| Command | Used by | What it is |
|---|---|---|
| `asagao` | People, on screen | The GUI browser. It also includes the headless subcommands |
| `gao` | AI agents, scripts, servers and CI | Headless only: no window and no GUI libraries needed (`render` / `query` / `lint` / `run` / `serve` / `cdp` / `mcp`) |

## What you can do with it

- **Browse** — tabs, bookmarks and history in the app version, on
macOS, Linux and Windows.
- **Export pages** — `asagao render` turns a page into PNG, PDF, SVG,
text, DOM, JSON, Markdown or `structured` data, after JavaScript has run.
- **Scrape and automate** — `asagao query` extracts elements by CSS
selector, with coordinates. A WebDriver server (`gao serve`; `gao` is
the command-line-only build) and a subset of CDP let basic Puppeteer /
Playwright scripts drive it, so scripts and AI agents can see how a
page actually looks. See the docs for what is supported.
- **Check compatibility** — `asagao lint` tells you not just whether
the syntax is valid, but whether a page will display correctly *in
asagao*.
- **Japanese pages just work** — if no suitable Japanese font is
installed, the browser build can download a fallback font
automatically (network required), so Japanese pages display correctly.

## gao: turn HTML, Markdown and SVG into something to read or see

```text
Input:  HTML / CSS / JavaScript / SVG / Markdown (file or URL)
          |  gao render
Output: HTML / Markdown / PNG / SVG / JSON / PDF
```

- **AI can read a web page as Markdown.** You get just the body, after scripts have run.
- **HTML and Markdown can become PNG or PDF**, to check how a page looks or to produce documents.

```sh
gao render -format markdown -o - https://example.com/   # read the page as Markdown
gao render -o shot.png https://example.com/             # screenshot
gao render -o report.pdf report.md                      # Markdown to PDF
gao render -format structured -o - page.html            # title, OpenGraph, JSON-LD etc. as JSON
gao query 'h1' page.html                                # extract elements by CSS selector, as JSON
gao lint page.html                                      # check for things that will not display correctly
```

`-format dom` gives the HTML after scripts have run, and `-format json` lists the painted items. PDF output does not run JavaScript.

## Automation as a headless browser

`gao` supports the standard ways of automating a browser (a subset of each).

- **WebDriver**: run `gao serve` and [drive it from a Selenium client](docs/selenium-webdriver.md).
- **Chrome DevTools Protocol (CDP)**: run `gao cdp` and [drive it from a CDP client](docs/cdp.md) (page navigation, JavaScript evaluation, DOM queries and screenshots).
- **Model Context Protocol (MCP)**: run `gao mcp` to [connect AI agents over stdio](docs/mcp.md) (navigation, clicks, typing, CSS queries with layout coordinates, Markdown/text extraction and PNG/SVG screenshots).
- **Scripts**: `gao run script.js` drives it from JavaScript with a [Selenium-like API](docs/driver.md). Node.js is not needed.

## By the numbers

- The `gao` release archive is about **10 MB** (the GUI browser archive is under **20 MB** gzipped).
- [html5lib-tests](https://github.com/html5lib/html5lib-tests): **94.5%** of tree-construction tests and **86.1%** of tokenizer tests pass.
- [web-platform-tests](https://github.com/web-platform-tests/wpt) (DOM Traversal subset): **all 1,595 subtests pass (100%)**, excluding 3 cross-realm files that need a separate browsing context.
- [web-platform-tests](https://github.com/web-platform-tests/wpt) (DOM Events subset): **all 663 subtests pass (100%)**, excluding 13 files that need testdriver, a secure context or the WPT server.
- [web-platform-tests](https://github.com/web-platform-tests/wpt) (DOM Ranges subset): **all 35,072 subtests pass (100%)**, excluding 8 files that always exceed the session resource limit or are support files for other tests.
- [web-platform-tests](https://github.com/web-platform-tests/wpt) (DOM Lists subset): **all 189 subtests pass (100%)**.
- [web-platform-tests](https://github.com/web-platform-tests/wpt) (DOM Collections subset): **all 56 subtests pass (100%)**.
- On small local pages rendered headlessly, peak memory use was roughly **one-half to one-third of Chrome's** (Linux, PSS) — light enough for small machines and AI agent automation (see the [benchmark](docs/benchmark.md) for the comparison with Chrome).

## What it cannot do (yet)

Not every site renders correctly. Pages that depend on heavy JavaScript,
or sites with strict server-side bot checks, may not display. The full
list is in [docs/unsupported.md](docs/unsupported.md). Closing that gap
is what this project is about.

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

The scripts above install `asagao`. For `gao`, extract a `gao_*` archive from the [releases page](https://github.com/kujirahand/asagao-browser/releases/latest). Markdown and structured output and `gao cdp` are not in v0.0.5; until the next release, build from source with `go build -tags 'asagao_js asagao_websocket' -o gao ./cmd/asagao`.

See the [tutorial](docs/tutorial.md) for usage details. To remove asagao, see [Uninstalling](#uninstalling).

## Using the app version as a "simple browser"

The installer above also installs the app version, so you can browse without a terminal:

- **macOS**: `Asagao.app` in `~/Applications` — open it from Launchpad or the Applications folder.
- **Linux**: an "Asagao" entry with the app icon is added to your application launcher.
- **Windows**: double-click `asagao.exe` (with the app icon) in `%LOCALAPPDATA%\Programs\asagao`.

Launching the app opens the start page. From there, type a URL into the address bar and browse as with an ordinary browser — tabs, bookmarks and history are all there.

Note: asagao renders pages with its own mini engine, so there are limits to what sites it can show. Pages that depend on heavy JavaScript, or sites with strict server-side bot checks, may not display correctly.

## Uninstalling

Run the same install command with `--uninstall` (`-Uninstall` on Windows):

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh -s -- --uninstall

# Windows (PowerShell)
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1))) -Uninstall
```

This removes what the installer put in place: the `asagao` binary (`~/.local/bin/asagao` — on macOS a symlink to `Asagao.app/Contents/MacOS/asagao` — or `%LOCALAPPDATA%\Programs\asagao\asagao.exe` on Windows), `Asagao.app` in `~/Applications` on macOS, and the launcher entry and icon under `~/.local/share` on Linux. If you installed with `ASAGAO_INSTALL_DIR` or `ASAGAO_APP_DIR`, set the same variables when you uninstall.

Your settings, cookies, bookmarks, history and caches are kept, and the uninstaller prints where they are. To remove them as well, add `--purge` (`-Purge` on Windows):

```sh
curl -fsSL https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.sh | sh -s -- --uninstall --purge
```

| OS | Settings, cookies, bookmarks and history | Caches |
|---|---|---|
| Linux | `~/.config/asagao-browser` | `~/.cache/asagao-browser` |
| macOS | `~/.config/asagao-browser` (config.toml and history) and `~/Library/Application Support/asagao-browser` | `~/Library/Caches/asagao-browser` |
| Windows | `%APPDATA%\asagao-browser` | `%LOCALAPPDATA%\asagao-browser` |

`--purge` does not touch files you moved elsewhere with environment variables such as `ASAGAO_CACHE_DIR` or `ASAGAO_COOKIE_FILE`; delete those yourself.

If you installed with `go install`, delete the binary with `rm "$(go env GOPATH)/bin/asagao"`. `gao` is not installed by the scripts, so delete it from wherever you extracted it.

## Current status

- It renders a reasonable range of HTML, CSS and JavaScript.
- It can open Markdown and SVG files directly in the graphical viewer.
- It achieves reasonable results on the html5lib-tests shared test suite.
- It supports GET/POST form submissions, cookies and forms, and can run web applications.

## Starting the browser

```sh
asagao                                  # open the start page
asagao browser sample/sample.html       # open a local file
asagao https://kujirahand.com/          # open a web page
```

## Manuals

- [Tutorial](docs/tutorial.md)
- [Command guide](docs/command.md)
- [Driver API (gao run)](docs/driver.md) / [Selenium WebDriver](docs/selenium-webdriver.md) / [CDP](docs/cdp.md) / [MCP](docs/mcp.md)
- [Markdown conversion](docs/markdown.md)
- [Go library](docs/library.md)
- [Supported HTML and CSS](docs/reference.md) / [Unsupported features](docs/unsupported.md)
- [Docker](docs/docker.md) / [Building](docs/build.md)
- [FAQ](docs/faq.md)
- [Architecture](docs/architecture.md) / [Development](docs/development.md)
- [Benchmark results](docs/benchmark.md)

## License

MIT
