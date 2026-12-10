![asagao-browser](docs/logo-800.png)

# Asagao — a mini browser built entirely in Go, under 20 MB

[日本語 README](README-ja.md)

**A browser engine in pure Go — no Chromium, no WebView. Browse,
screenshot, export to PDF and scrape pages from a single binary under
20 MB (gzipped).**

`asagao` renders HTML, Markdown and SVG with its own rendering engine.
JavaScript runs on [sobek](https://github.com/grafana/sobek), a pure-Go
JS engine — the engine itself is not written by this project. The
download is under 20 MB gzipped; a Chromium download is over 170 MB.

![asagao opening a page](docs/screenshot-wikipedia-ja.png)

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

## By the numbers

- [html5lib-tests](https://github.com/html5lib/html5lib-tests):
**94.5%** of tree-construction tests and **86.1%** of tokenizer tests
pass.
- Layout time for a frozen GitHub page dropped from **29.5 s to
0.20 s** ([#658](https://github.com/kujirahand/asagao-browser/issues/658),
[#676](https://github.com/kujirahand/asagao-browser/pull/676)) —
layout only, not the whole page load, and the rendered output did
not change.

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
