# FAQ: How do I add links, bookmarks and document info?

[日本語版](faq-links-metadata-ja.md)

## Clickable links

Ordinary anchors become PDF links, with nothing extra to do:

```html
<a href="https://example.com/docs">Documentation</a>
<a href="#details">Jump to details</a>
...
<h2 id="details">Details</h2>
```

External URLs open in the reader's browser; a `#fragment` jumps to
the element with that `id` in the same document — including an `id`
inside an embedded frame document. Links are also drawn in PNG
output (as visible text; PNG has no link annotations, of course).

## Bookmarks (the PDF outline)

Headings `h1`–`h6` become the PDF's bookmark tree automatically,
nested by level. Turn it off with `-bookmarks=false` (or
`Options.NoBookmarks`).

## Title, author and other document info

The PDF's document information is filled from the document itself,
and the flags override it:

```sh
asagao render -format pdf -title "Monthly Report" -author "A. Example" \
  -subject "Sales" in.html
```

- Title: the `<title>` element, else `-title` / `Options.Title`.
  An explicit flag wins over `<title>`.
- `-author` / `-subject` map to `Options.Author` / `Options.Subject`;
  the library also has `Options.Keywords`.
- The producer string is set automatically. No creation date is
  embedded, so converting the same input twice produces the same
  bytes.

See also: [Support reference](reference.md), sections 5 and 11.
