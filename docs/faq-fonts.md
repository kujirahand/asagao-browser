# FAQ: How do I specify fonts?

[日本語版](faq-fonts-ja.md)

## Just name the family

```css
body { font-family: "Noto Sans CJK JP", sans-serif; }
```

Families are resolved against the fonts installed on the machine.
With no specification at all, a Japanese font is auto-detected, so
plain Japanese documents work out of the box. When macOS selects its system
Hiragino Sans font, it uses W4 for regular text and W6 for bold. It falls
back to W3 for regular text if W4 is unavailable.

If no Japanese font is installed, Asagao falls back to a Latin font and still
starts, so English pages display, but Japanese text is drawn as missing glyphs
(tofu). To display Japanese, install a Japanese font such as Noto Sans CJK or
IPAex. The user font folders `~/.local/share/fonts` and `~/.fonts` are searched
too. When any page shown in the browser contained a character the font could
not draw, the browser prints a notice to standard error after the window
closes. The notice lists the distinct characters that could not be displayed,
each as a code point and the character itself (for example `U+3042 'あ'`),
showing at most the first 10 and counting any remaining ones as
`... and N more`.

## Configure browser fonts

The browser reads its configuration file at startup. The file lives in the
per-OS personal data folder: `%APPDATA%\asagao-browser\config.toml` on
Windows, and `~/.config/asagao-browser/config.toml` on macOS and Linux.
Create the file with installed family names:

```toml
[fonts]
default = "Hiragino Sans"
sans-serif = "Hiragino Sans"
monospace = "Osaka-Mono"
```

`default` applies when a page does not specify a family. The other keys map
CSS generic families. Supported keys are `serif`, `sans-serif`, `monospace`,
`cursive`, `fantasy`, `system-ui`, `ui-serif`, `ui-sans-serif`,
`ui-monospace`, and `ui-rounded`. CSS family lists are resolved in order, so
an installed explicitly named family takes precedence over a later generic.
Missing or empty mappings use automatic selection. Unavailable font names and
invalid configuration are reported on standard error and use automatic
selection. Restart the browser after editing the file. Browser page display
and PDF/PNG saving use these settings. Command-line rendering and the Go
library do not read this browser configuration.

## Default fonts by OS and language

You do not have to write `[fonts]` for the common cases. The browser picks a
default family for every generic name from a built-in table of OS × language
defaults (for example Yu Gothic on Windows, Hiragino Sans on macOS, and Noto
Sans CJK JP on Linux for Japanese), using the first candidate that is
installed. Mappings in `[fonts]` always win over the table. If no candidate is
installed, a note is written to standard error and automatic selection is used.
Set the environment variable `ASAGAO_FONT_DEBUG=1` to print the family chosen
for each generic name and why. In the browser, when none of the fonts a page
asks for is installed, the language's default family (`default`) is used before
the base font.

### Choose the language

The language comes from, in order: `[locale] language` in `config.toml`, the
environment variables `LC_ALL`, `LC_CTYPE` and `LANG`, and then the OS setting.
Set it explicitly to override the others:

```toml
[locale]
language = "ja-JP"
```

Use a BCP 47 style tag such as `ja-JP`, `en-US`, `zh-Hans-CN`, `zh-Hant-TW`, or
`ko-KR`. This is useful on Windows when a tool such as MSYS sets `LANG`: the
environment variable would otherwise take priority over the OS display
language, and `[locale] language` overrides it. A language with no entry in the
table uses the OS's general defaults and, when set in `config.toml`, is
reported on standard error.

The same language also drives the `Accept-Language` header sent with HTTP
requests and the values of JavaScript's `navigator.language` and
`navigator.languages`. For `ja-JP` the header is
`ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7`: the language, its base language, and
then English as a fallback (unless the language is already English).

### For developers: editing the table

The table is `internal/fontdefaults/defaults.json` in the repository. It is
embedded into the program with `go:embed`, so it is not a file to edit after
installing; changes take effect after rebuilding. To change only your own
machine, use `[fonts]` in `config.toml` instead.

- `profiles[<os>][<lang>][<generic>]` is a list of candidate family names,
  tried in order. `<os>` is a Go `GOOS` value (`windows`, `darwin`, `linux`) or
  `*` for any OS. `<lang>` is a language key such as `ja`, `en`, `zh-Hans`, or
  `zh-Hant`, or `*` for any language. `<generic>` is one of the keys listed
  above. A candidate list must not be empty or contain duplicates.
- Lookup order for each generic name: `[fonts]`, then `[os][lang]`,
  `["*"][lang]`, `[os]["*"]`, and `["*"]["*"]`. A language tag drops trailing
  subtags while looking up (`zh-Hant-HK` → `zh-Hant` → `zh`). `profiles["*"]["*"]`
  is required.
- To add a language, add a `<lang>` entry under each OS that needs it (and
  under `"*"`). To add an OS, add a new `<os>` entry; unknown OS names are
  allowed.
- `fallbackFonts[<lang>]` lists package IDs whose families are tried after a
  step's own candidates. `packages[<id>]` defines `families` (a name per
  generic), `license`, `licenseFile`, `homepage`, and optionally `download`
  (`url` over https, `sha256`, `size`, `format` of `file` or `zip`, and for zip
  the `files` with their `sha256`).
- After editing, run `go test ./internal/fontdefaults/`, which validates the
  file, and rebuild the browser.

## Automatic fallback-font download (browser only)

When the browser (`asagao`) has no suitable font, it can download one
fallback font package in the background. `gao`, the command line and the Go
library never download anything.

**When it triggers.** At startup, when either of these holds:

- loading the system fonts failed and the built-in Go font is being used, or
- for the detected language, `sans-serif` or `default` found no installed
  font from the table's own candidates (it resolved only through the
  fallback packages, or got no assignment at all),

and that language's package is not already downloaded. Only the package for
the detected language is downloaded (IPAex for Japanese). The browser does
not wait for the download, so an offline start is not slowed down.

**What is downloaded.** The fixed URL and SHA-256 recorded in
`defaults.json` for that package, over https only. The download is verified
before it is put in place. For Japanese this is the IPAex fonts, and their
license file is saved next to the fonts.

**Where it is stored.** `os.UserCacheDir()/asagao-browser/fonts/<package>/`:

| OS | Folder |
|---|---|
| Linux | `~/.cache/asagao-browser/fonts/` (`$XDG_CACHE_HOME` if set) |
| macOS | `~/Library/Caches/asagao-browser/fonts/` |
| Windows | `%LocalAppData%\asagao-browser\fonts\` |

**When it applies.** From the next start. On success, one line is printed to
stderr saying the font was downloaded and applies after restart; a failure
prints one line too. Downloaded packages are searched after the operating
system's font folders.

While the fallback font is being downloaded, a notice bar is shown at the top
of the browser window. When the download completes, the notice says that a
restart is needed; if it fails, the notice says it will be retried on the next
start.

**Turn it off.** In `config.toml`:

```toml
[fallback-fonts]
download = "off"   # "auto" (default) or "off"
```

Any other value is reported on stderr and treated as `"off"`.

**Delete it.** Remove the package folder (for example
`~/.cache/asagao-browser/fonts/ipaex`). It is downloaded again on a later
start unless `download = "off"`.

## Point at a folder of fonts

```sh
asagao render -format pdf -font-dirs /path/to/fonts,/another/dir in.html
```

Folders given with `-font-dirs` are searched first, then the
`HTML2PDF_FONT_DIRS` environment variable (same comma-separated
form), then the operating system's font folders. From Go, pass
`Options.FontDirs`. This is the way to make output reproducible
across machines: ship the font files with your project and name the
folder.

## Pin exact font files

```sh
asagao render -format pdf -font MyFont-Regular.ttf -font-bold MyFont-Bold.ttf \
  -font-italic MyFont-Italic.ttf \
  -font-bold-italic MyFont-BoldItalic.ttf in.html
```

Bold and italic use real font files when they exist. If a family has
no italic file, italic text is drawn with the upright face; if it has
no bold file, the regular face is used. From Go these are
`Options.FontFile`, `FontFileBold`, `FontFileItalic` and
`FontFileBoldItalic`.

## Check what was actually used

```sh
asagao render -format pdf -verbose in.html
```

prints the directories searched and the font chosen for each style
to standard error. If a character renders as an empty box (tofu),
the font in use has no glyph for it — see the troubleshooting FAQ.
Glyphs are substituted per character where possible, so a Latin font
without Japanese glyphs still gets Japanese text from a fallback
font.

See also: [Support reference](reference.md), sections 7 and 11, and
[My CSS is ignored, or characters render as boxes](faq-troubleshooting.md).
