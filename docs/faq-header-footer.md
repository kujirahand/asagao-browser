# FAQ: How do I add page numbers, a header or a footer?

[日本語版](faq-header-footer-ja.md)

Use a template string. It is drawn centered, on one line, on every
page — in PDF and in PNG output alike.

```sh
asagao render -format pdf -footer "{page} / {pages}" in.html
asagao render -format pdf -header "{title}" -footer "{page}" in.html
```

| Placeholder | Replaced with |
|---|---|
| `{page}` | the current page number |
| `{pages}` | the total number of pages |
| `{title}` | the document title (`<title>`, or `-title`) |
| `{date}` | the conversion date |
| `{file}` | the input file name (empty for stdin and `-e`) |

From Go, the same strings are `Options.Header` and `Options.Footer`.

## Give them room

Headers and footers are drawn inside the top and bottom page
margins. With the default margin of 0 they sit at the very edge of
the paper and can touch the content, so set a margin:

```sh
asagao render -format pdf -margin 36 -margin-top 54 -margin-bottom 54 \
  -header "{title}" -footer "{page} / {pages}" in.html
```

## Notes

- The template is plain text, not HTML; styling is fixed (one
  centered line, small gray type).
- For a title on the *first page only*, or different headers per
  section, put a normal block in the HTML instead — headers and
  footers are the same on every page by design.
- This is separate from `@page` margin boxes (`@top-center`, …),
  which are not supported.

See also: [Support reference](reference.md), section 11.
