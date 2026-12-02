![asagao-browser](docs/logo-800.png)

# asagao-browser

A small browser written in **pure Go**.

[日本語版はこちら](README-ja.md)

asagao-browser is a small, experimental browser written in Go.
The engine lays out an HTML document and renders the result as vector graphics with [Gio](https://gioui.org).
It displays HTML/CSS/JS and Markdown, and can easily export the displayed content as PDF or PNG.

It uses neither Chromium nor WebView, and no C libraries for rendering.
Everything from parsing HTML/CSS/JS/Markdown to rendering is written in Go.
For JavaScript, it uses [goja](https://github.com/dop251/goja).

So far, the distribution size (gzip) is **under 10 MB**.
Compared to Chromium's distribution size of 170–200 MB, it is a very small browser.
However, it does not support all of HTML/CSS/JS.

## Current status

Working:

- HTML/CSS/JS rendering and scripting
- Direct display of Markdown files
- GET/POST form submission
- Vector rendering: text is drawn from glyph outlines, so pages stay
  crisp at any window size
- Mouse-wheel scrolling
- Clickable links: links navigate to the target page (local or web),
  in-page `#fragment` links jump to their target, and Alt+Left goes
  back in history
- Networking: http/https pages are fetched together with their
  stylesheets and images and rendered (SVG images are rasterized
  and displayed)
- Cookies (persisted across runs) and an HTTP cache on disk
- Forms: text input, checkboxes, radio buttons, drop-downs and
  submission, including multipart forms
- JavaScript, as an optional build (see below): DOM reading and
  writing (including `innerHTML`), click and submit events,
  timers (`setTimeout` / `setInterval`), dynamically inserted
  scripts, `XMLHttpRequest` and `fetch`, `location`, and Web
  Storage (`localStorage` persists per origin; `sessionStorage`
  lasts for the run), plus the basic Web Crypto surface
  (`getRandomValues`, `randomUUID`, `subtle.digest`)
- A toolbar: a "←" back button, a URL field (Enter navigates; a bare
  host name gets https://), and a "≡" popup menu (Back, Reload, Copy
  URL, Save Page as PDF, Save Page as PNG). The window title shows the
  page's <title> or the result of a save. Each export creates a new
  folder in `~/Downloads` and saves the current document as one PDF
  or one PNG per A4 page.
- Japanese text rendering, and Japanese IME input verified with Gio's
  Editor widget (used by the address bar and forms)

Not yet:

- Some JavaScript APIs: most of SubtleCrypto beyond `digest`, the
  `Request` / `Response` / `Headers` constructors, and the
  `blob()` / `formData()` body readers
- Inline `<svg>` elements (an SVG referenced as an image works)
- Rendering coverage follows the html2pdf-go engine; some elements and
  CSS are not supported yet
- For a detailed list of unsupported HTML tags, CSS properties, and JS
  objects, see [docs/unsupported.md](docs/unsupported.md)

## Build and run

Requirements:

- Go (the version in `go.mod`)
- On Linux: the X11 / Wayland development libraries Gio needs
- A Japanese font if you want to read Japanese pages (the engine uses
  system fonts)

```sh
go build -tags 'novulkan browser' -o asagao-browser ./cmd/gio-viewer
```

The `novulkan` tag builds without the Vulkan headers and uses the
OpenGL renderer instead. The `browser` tag selects the GUI code: it is
kept out of the default build so that a plain `go test ./...` never
needs the GUI platform libraries.

Adding the `asagao_js` tag builds the viewer with JavaScript (the
goja engine linked in). Measured on linux/amd64 with Go 1.27.3 on
2026-12-02:

| Build | Binary | Stripped | Stripped + gzip |
| --- | ---: | ---: | ---: |
| Without JavaScript | 20.8 MB | 14.8 MB | 6.1 MB |
| With JavaScript | 33.1 MB | 24.0 MB | 9.2 MB |
| Difference | +12.3 MB | +9.2 MB | +3.1 MB |

The engine costs roughly 12 MB of binary, which is why it stays an
opt-in build tag rather than a default.

## Run

```sh
./asagao-browser sample/sample.html
./asagao-browser https://example.com/
```

Pass a local HTML file or an http/https URL as the argument.

## How it works

- The HTML/CSS layout engine is html2pdf-go, included as the base of
  this repository (Go's `internal` package rule requires the browser
  code to live in the same module as the engine; engine updates are
  merged in from upstream). If html2pdf-go grows a public layout API,
  this repository can shrink to just the UI.
- `internal/giobackend` translates the laid-out page (text, boxes,
  lines, images) into Gio drawing operations.
- `cmd/gio-viewer` is the viewer: it displays the pages, handles
  scrolling, and dispatches link clicks.

## License

MIT
