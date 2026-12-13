# Releases — How They Are Built and Published

[日本語版](dev-releases-ja.md)

A development note that gathers everything about asagao releases:
what is shipped, how the binaries are built, how publishing works,
and the checklist used for each release. Packaging details of the
browser archives themselves (app bundle, desktop entry, icon) are in
[build.md](build.md); this document covers the release process.

## What a release contains

Every release ships two commands, as 13 assets on GitHub Releases:

| Asset | Contents |
|---|---|
| `asagao_<version>_<os>_<arch>` × 6 | The browser build: command `asagao`. A CGO GUI binary (Gio) with JavaScript and WebSocket enabled. linux/darwin/windows × amd64/arm64 (`.tar.gz`, `.zip` for Windows) |
| `gao_<version>_<os>_<arch>` × 6 | The command-line build: command `gao`. No browser window, but JavaScript and WebSocket are built in, so `gao render` / `gao query` run page scripts. CGO-free |
| `checksums.txt` | SHA-256 sums of the 12 archives |

The version string is embedded at build time with
`-ldflags "-X main.version=<version>"`, so `asagao version` reports
the release tag.

## How the builds differ, and why

- `gao` is pure Go (`CGO_ENABLED=0`, tags `asagao_js asagao_websocket`),
  so one Linux machine cross-compiles all 6 targets.
- `asagao` needs CGO for the GUI, so it **cannot be cross-compiled**.
  Each platform is built on a native runner of that OS/arch.
  This is why the Windows binaries, for example, are made on real
  Windows runners (`windows-latest` / `windows-11-arm`), not on Linux.

`scripts/build-release.sh [version] [all|gao|browser]` is the single
build entry point, used both by CI and locally:

- `gao` mode: cross-compiles the 6 `gao_*` archives.
- `browser` mode: builds `asagao` for the host platform only and
  packages it app-like (see [build.md](build.md)).
- `all` (default): both of the above, for local release builds
  (`just release-binaries <version>`).

## The release workflow

`.github/workflows/release.yml` runs on a push of a `v*` tag, or
manually via `workflow_dispatch` with an existing tag. It has three
jobs:

1. **gao** (ubuntu-latest): installs test fonts, runs
   `go test ./...`, then builds the 6 `gao_*` archives.
2. **browser** (matrix, `fail-fast: false`): builds one `asagao_*`
   archive per platform on native runners —
   linux/amd64 on `ubuntu-24.04`, linux/arm64 on `ubuntu-24.04-arm`,
   darwin/amd64 on `macos-15-intel`, darwin/arm64 on `macos-latest`,
   windows/amd64 on `windows-latest`, windows/arm64 on
   `windows-11-arm`. Linux runners get the X11/Wayland/GL development
   libraries first; Windows runners just check `gcc --version`.
3. **publish**: collects all archives, regenerates `checksums.txt`,
   and either uploads the assets to the existing release for the tag
   (`gh release upload --clobber`) or creates the release with
   auto-generated notes (`gh release create --generate-notes`).

Two runner choices are deliberate and should not be "modernized"
without checking:

- **Linux amd64 uses `ubuntu-24.04`, not `ubuntu-latest`.**
  Ubuntu 26.04 images mark their packages for the x86-64-v3 ISA
  level, and a CGO binary linked there inherits
  "x86 ISA needed: x86-64-v3" and refuses to start on older CPUs
  (Issue #433). `build-release.sh` also pins `-march=x86-64` /
  `GOAMD64=v1` for this build and gates the result with
  `scripts/check-isa-level.sh`, so a runner change that raises the
  level fails the release instead of shipping a broken binary.
- The gao job runs the test suite before building, so a red main
  cannot be released by tagging alone.

## Release notes

The workflow creates the release with GitHub's auto-generated notes
(a list of merged PRs). For v0.0.2 and v0.0.3 these were then
replaced by hand with curated bilingual notes via
`gh release edit`:

- English first, then Japanese, with the same content.
- Sections: one-paragraph summary, **Highlights** / 主な変更,
  **Install** / インストール.
- The install commands in the notes name the release's own version
  (e.g. `install.sh | sh -s -- v0.0.3`,
  `go install .../cmd/asagao@v0.0.3`), because the notes are a
  snapshot of that release. This is the opposite of the README,
  whose install section is deliberately unpinned (see below).

## How users install a release

- `scripts/install.sh` (macOS/Linux) and `scripts/install.ps1`
  (Windows) download the `asagao_*` archive for the user's platform,
  verify its SHA-256 against `checksums.txt`, and install it.
  With no version argument they resolve the latest release through
  the GitHub API, falling back to the `/releases/latest` redirect
  when the API is rate-limited. A version can be pinned with an
  argument or the `ASAGAO_VERSION` environment variable.
- The same scripts uninstall with `--uninstall` (`-Uninstall` in
  `install.ps1`, run as a script block because `irm | iex` cannot
  pass parameters). They remove only what an install put in place
  (the binary, `Asagao.app` on macOS, the desktop entry and icon on
  Linux) and keep the per-user `asagao-browser` settings and cache
  directories unless `--purge` / `-Purge` is given (Issue #798).
- The README install section passes **no version**, so it always
  installs the latest release and never goes stale (PR #446;
  before that it pinned `v0.0.2` and had to be edited every
  release).
- `go install github.com/kujirahand/asagao-browser/cmd/asagao@latest`
  installs the command-line build only. Note that right after a
  release, the Go module proxy can briefly keep serving the
  previous version for `@latest` (observed with v0.0.3: the proxy
  answered v0.0.2 for a few minutes, then v0.0.3). This is proxy
  caching, not a failed release — check
  `https://proxy.golang.org/github.com/kujirahand/asagao-browser/@latest`
  before worrying.

## Checklist for the next release

1. Decide the version (tags so far: `v0.0.1`, `v0.0.2`, `v0.0.3`).
2. Make sure `main` is green and contains everything the release
   should ship. Note the commit count since the previous tag
   (`git rev-list --count v<prev>..main`) for the notes.
3. Create an **annotated** tag on the tip of `main` and push it:
   `git tag -a v0.0.4 -m "asagao v0.0.4"` (watch the spelling —
   the v0.0.2 tag message says "asago"), then `git push origin v0.0.4`.
   The tag push starts the release workflow.
4. Watch the workflow run to success (all gao/browser jobs and
   publish). Node.js 20 deprecation annotations are harmless.
5. Verify the published release: 13 assets, and `checksums.txt`
   with 12 lines.
6. Replace the auto-generated notes with curated bilingual notes
   (see above) and read them back.
7. Smoke-test installation: run `install.sh` with no version and
   confirm it installs the new version and `asagao version`
   reports it.
8. Comment on the release issue (e.g. Issue #445 for v0.0.3) with
   the release URL; closing the issue is the maintainer's call.

There is also a manual Windows path,
`just release-windows <version>` (`scripts/release-windows.ps1`),
which builds the browser natively on a Windows machine and uploads
it to an existing release. The workflow normally makes this
unnecessary; it remains for cases where a Windows build must be
redone by hand.

## Release history

| Version | Date (UTC) | Commits since previous | Notes |
|---|---|---|---|
| v0.0.1 | 2026-12-03 | — | First public release. Asset names were replaced the same day when the `asagao` / `gao` naming was settled |
| v0.0.2 | 2026-12-04 | 227 | Module renamed to `github.com/kujirahand/asagao-browser` (`go install` support), Canvas 2D, `position`, font foundation |
| v0.0.3 | 2026-12-06 | 166 | Tabs, KIOSK mode, start page, MutationObserver / IntersectionObserver, private-network blocking, ISA baseline fix (#433). Workflow run 47591479341, all jobs green; tracked in Issue #445 |
