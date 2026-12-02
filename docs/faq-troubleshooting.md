# FAQ: My CSS is ignored, or characters render as boxes. Why?

[日本語版](faq-troubleshooting-ja.md)

html2pdf-go implements a subset of HTML and CSS. Anything outside
the subset is **silently ignored** — the conversion still succeeds.
Two flags tell you what happened.

## What was skipped: -warn

```sh
asagao render -format pdf -warn in.html
```

reports, grouped and counted, on standard error:

- unsupported CSS properties and unsupported values of supported
  ones (`display: flex`, `position`, …),
- skipped `@` rules (`@media`, `@font-face`, …) — note `@page`'s
  `size` / `margin` *are* read,
- attributes that are read but have no effect,
- images that were remote, unreadable or undecodable,
- characters with no glyph in the chosen font.

From Go, the same reports go to the `Options.OnWarning` callback.
Warnings never change the exit code.

The most common unsupported features are layout ones: there is no
flexbox, grid, float or absolute positioning, and no `calc()` /
`var()`. Section 10 of the [Support reference](reference.md) lists
what is not supported; if your page depends on it, restructure it
into blocks and tables, which are fully laid out.

## Boxes instead of characters: fonts

An empty box (tofu) means the font in use has no glyph for that
character. Run with `-warn` to see which characters are missing,
and with `-verbose` to see which fonts were searched and chosen.
Then either install a font that covers them, or point at one:

```sh
asagao render -format pdf -font-dirs /path/to/fonts -verbose in.html
```

See the [fonts FAQ](faq-fonts.md).

## Other things that look like bugs

- **Everything touches the paper edge** — the default margin is 0.
  Set `-margin` or `@page { margin: ... }` (see the
  [margins FAQ](faq-margins.md)).
- **A very tall block is cut off** — a block taller than one page
  (an unbreakable image, a `page-break-inside: avoid` box, rows
  joined by `rowspan`) cannot be split and is clipped at the page
  end. Let it split, or scale the content down (`-scale 0.9`).
- **A remote image or stylesheet is missing** — network resources
  are never fetched. Save them next to the HTML, or use `data:`
  URIs (see the [images FAQ](faq-images.md)).
- **A file outside the document folder is refused** — that is the
  default sandbox. `-allow-external-files` opens it, for trusted
  documents only.
