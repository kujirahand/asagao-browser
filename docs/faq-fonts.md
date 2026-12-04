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
