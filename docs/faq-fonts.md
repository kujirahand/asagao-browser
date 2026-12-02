# FAQ: How do I specify fonts?

[日本語版](faq-fonts-ja.md)

## Just name the family

```css
body { font-family: "Noto Sans CJK JP", sans-serif; }
```

Families are resolved against the fonts installed on the machine.
With no specification at all, a Japanese font is auto-detected, so
plain Japanese documents work out of the box.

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
