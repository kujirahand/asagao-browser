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

Add the `asagao_js` tag to build a viewer with JavaScript (the jswani engine).

Running `asagao browser` requires a build with the `browser` tag. A build
without it (for example, `go build ./cmd/asagao` in a plain checkout) still
supports `render` and `lint`, while `asagao browser` reports that browser
mode is not included in the build.

`just build` builds both `bin/asagao` and `bin/gao` (with JavaScript and
WebSocket enabled); `just build-asagao` and `just build-gao` build each
one individually. JavaScript execution requires the `asagao_js`
tag. Without it, the command still works but renders the HTML as it is
(`JS: disabled` is printed to stderr, or `JS: enabled` when enabled).
With `-nojs`, even a build with JavaScript skips scripts and the wait for
the page to settle. `-js` (the default) does the opposite.

## Release packaging: icon and app bundle

`scripts/build-release.sh` packages the browser build app-like:

- Windows: the icon is embedded in the executable. The resources are
  the `.syso` files in `cmd/asagao`, generated from
  `assets/icon/asagao.ico` with the `rsrc` tool
  (`rsrc -ico assets/icon/asagao.ico -o cmd/asagao/resource_windows_amd64.syso -arch amd64`,
  and the same with `-arch arm64` for the arm64 file). Regenerate them
  whenever the icon changes.
- macOS: the archive contains only `Asagao.app` as its executable
  (alongside the READMEs and LICENSE), assembled by
  `scripts/make-app-bundle.sh` (the binary, `assets/icon/asagao.icns`
  and a generated `Info.plist`). `scripts/install.sh` installs it into
  `~/Applications` and creates `~/.local/bin/asagao` as a symlink to
  `Asagao.app/Contents/MacOS/asagao`.
- Linux: the archive contains `assets/icon/asagao.png` and
  `assets/linux/asagao.desktop`; `scripts/install.sh` installs them
  under `~/.local/share` (the icon in `icons/hicolor/512x512/apps`,
  the entry in `applications`, with `Exec` pointing at the installed
  binary).

The icon design source is `assets/icon/asagao.svg`;
`scripts/make-icons.py` (Pillow) redraws the same design and writes
the PNG, ICO and ICNS files.

For a local app build without a full release, `just build-app`
(optionally with a version, `just build-app v0.1.0`) builds the
browser into `bin/` in the same app-like shape: `bin/Asagao.app` on
macOS, `bin/asagao` with the icon and desktop file on Linux, and the
icon-carrying `bin/asagao.exe` on Windows.

### Linux amd64: x86-64 baseline

The Linux amd64 browser binary is built to run on any x86-64 CPU
(the `x86-64` baseline). A CGO binary's ELF "x86 ISA needed" note
inherits the ISA level marked on the build environment's toolchain
startup objects, so building on a distribution variant compiled for
x86-64-v3 (such as the Ubuntu 26.04 cloud images, which ship the
amd64v3 variant by default) marks the binary as requiring x86-64-v3,
and the glibc loader refuses to start it on older CPUs
(Issue #433). To prevent that, the release workflow builds the
Linux amd64 browser on Ubuntu 24.04, `scripts/build-release.sh`
compiles the C objects with `-march=x86-64` (and pins
`GOAMD64=v1` for the Go objects), and
`scripts/check-isa-level.sh` fails the release build if the
resulting binary's ISA needed exceeds the baseline.

## Verifying the DejaVu-only environment in Docker (Issue #434)

The `Dockerfile` at the repository root is the practical image: it
bundles fonts and runs `gao render` (see the [Docker guide](docker.md)).
The verification image moved to `testdata/Dockerfile`, and
`just docker-test` builds it with `-f testdata/Dockerfile`. It builds a
Linux image whose only fonts are the DejaVu family
(`fonts-dejavu-core`) — no Japanese font at all — and prebuilds the
headless command. Running it executes
`scripts/docker-test.sh`, which checks that an English page renders
without `no usable font found`, that a Japanese page renders as tofu
with a missing-glyph warning instead of an error, and that rendering
also works when DejaVu exists only in `~/.local/share/fonts`.

```sh
just docker-test
# equivalent to:
docker build -f testdata/Dockerfile -t asagao-browser:docker-test .
docker run --rm asagao-browser:docker-test
```

Podman is used instead when Docker is not installed. An extra URL
argument (`just docker-test https://example.com/`) also renders that
page as an additional check; it needs network access. The default
run works offline, using local test pages only.
