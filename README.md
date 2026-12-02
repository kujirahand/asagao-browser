<p align="center">
  <img src="docs/logo-800.png" alt="asagao-browser logo" width="800">
</p>

# asagao-browser

A small web browser written in pure Go.

[日本語版はこちら](README-ja.md)

asagao-browser is an experimental browser built on the
[html2pdf-go](https://github.com/kujirahand/html2pdf-go) layout engine.
The engine lays out an HTML document, and the result is drawn as vector
graphics with [Gio](https://gioui.org) — no Chromium, no WebView, no C
libraries for rendering. Everything from parsing to pixels is Go.

## Current status

Working:

- Vector rendering: text is drawn from glyph outlines, so pages stay
  crisp at any window size
- Mouse-wheel scrolling
- Clickable links: links navigate to the target page (local or web),
  in-page `#fragment` links jump to their target, and Alt+Left goes
  back in history. Clicked links are also recorded in `clicked.log`
- Networking: http/https pages are fetched together with their
  stylesheets and images and rendered
- Japanese text rendering, and Japanese IME input verified with Gio's
  Editor widget (to be used for the address bar)

Not yet:

- HTTP cache and cookies
- Forms and text input inside pages
- JavaScript (planned as an optional build-time feature)
- Rendering coverage follows the html2pdf-go engine; some elements and
  CSS are not supported yet

## Build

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

## Run

```sh
./asagao-browser sample/sample.html
./asagao-browser https://example.com/
```

Pass a local HTML file or an http/https URL as the argument. Clicked
links are appended to `clicked.log` in the working directory.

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
