# Building

## How to build and run

Requirements:

- Go (see `go.mod` for the version)
- On Linux, the X11 / Wayland development libraries required by Gio
- A Japanese font to read Japanese pages (the engine uses system fonts)
- A `CGO` environment to build with Gio

```sh
go build -tags 'novulkan browser' -o asagao ./cmd/asagao
```

This produces a single `asagao` command. Its four subcommands are
`asagao browser` (the viewer window), `asagao render` (headless rendering
and PDF conversion), `asagao lint` (compatibility checks), and
`asagao query` (extract elements matching a CSS selector as JSON).

The `novulkan` tag allows building without Vulkan headers and uses OpenGL
for rendering instead. The `browser` tag selects the GUI code. It is
excluded from the default build, so ordinary `go test ./...` runs without
platform GUI libraries.

Add the `asagao_js` tag to build a viewer with JavaScript (the goja engine).

Running `asagao browser` requires a build with the `browser` tag. A build
without it (for example, `go build ./cmd/asagao` in a plain checkout) still
supports `render` and `lint`, while `asagao browser` reports that browser
mode is not included in the build.

`just build` also builds it. JavaScript execution requires the `asagao_js`
tag. Without it, the command still works but renders the HTML as it is
(`JS: disabled` is printed to stderr, or `JS: enabled` when enabled).
With `-nojs`, even a build with JavaScript skips scripts and the wait for
the page to settle. `-js` (the default) does the opposite.
