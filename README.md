![asagao-browser](docs/logo-800.png)

# asagao-browser - A mini browser written in Go

[日本語 README](README-ja.md)

`asagao` is a mini browser written in Go. It comes as two commands: **`asagao`**, a browser you use on screen, and **`gao`**, a headless build for AI agents and scripts.

It is pure Go and uses neither Chromium nor WebView. Its JavaScript engine is [sobek](https://github.com/grafana/sobek). Note that asagao does not support all HTML, CSS and JavaScript.

## asagao and gao

| Command | Used by | What it is |
|---|---|---|
| `asagao` | People, on screen | The GUI browser. It also includes the headless subcommands |
| `gao` | AI agents, scripts, servers and CI | Headless only: no window and no GUI libraries needed (`render` / `query` / `lint` / `run` / `serve` / `cdp`) |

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
- **Scripts**: `gao run script.js` drives it from JavaScript with a [Selenium-like API](docs/driver.md). Node.js is not needed.

## Light weight

- The `gao` release archive is about 10 MB.
- Recent layout speed-ups took rendering a GitHub repository page (saved as static HTML) from 9.9 s to 1.2 s.

See the [benchmark](docs/benchmark.md) for the conditions and the comparison with Chrome.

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

See the [tutorial](docs/tutorial.md) for usage details.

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

## Starting the browser

```sh
asagao                                  # open the start page
asagao browser sample/sample.html       # open a local file
asagao https://kujirahand.com/          # open a web page
```

## Manuals

- [Tutorial](docs/tutorial.md)
- [Command guide](docs/command.md)
- [Driver API (gao run)](docs/driver.md) / [Selenium WebDriver](docs/selenium-webdriver.md) / [CDP](docs/cdp.md)
- [Markdown conversion](docs/markdown.md)
- [Go library](docs/library.md)
- [Supported HTML and CSS](docs/reference.md) / [Unsupported features](docs/unsupported.md)
- [Docker](docs/docker.md) / [Building](docs/build.md)
- [FAQ](docs/faq.md)
- [Architecture](docs/architecture.md) / [Development](docs/development.md)
- [Benchmark results](docs/benchmark.md)

## License

MIT
