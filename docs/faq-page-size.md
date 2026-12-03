# FAQ: How do I set the paper size and orientation?

[日本語版](faq-page-size-ja.md)

## With the CLI

```sh
asagao render -format pdf -page-size B5 in.html            # named size
asagao render -format pdf -page-width 100 -page-height 148 in.html   # millimetres
asagao render -format pdf -page-size A5 -landscape in.html # swap width and height
```

Named sizes: `A4`, `A5`, `A3`, `A6`, `B4`, `B5`, `B6` (JIS),
`Letter`, `Legal`, `Tabloid`, `Executive`. An unknown name fails with
`unknown page size`. `-page-width` / `-page-height` are in
millimetres and override the matching dimension of `-page-size`.

## In CSS

```css
@page { size: A5; }
@page { size: 210mm 297mm; }
@page { size: A4 landscape; }
```

Only the unnamed `@page` rule is read; page selectors (`:left`,
`:first`, …) and margin boxes (`@top-center`, …) are skipped.

## From Go

```go
opts := html2pdf.Options{PageSize: "B5", Landscape: true}
```

## Priority

An explicit CLI flag or `Options` value wins over `@page`, which wins
over the default (A4, portrait). Note that the CLI tells "the user
passed `-page-size`" apart from its default, so a document with
`@page { size: A5 }` really does come out as A5 unless you pass
`-page-size` yourself.

Custom sizes that no name covers — business cards, tickets — are
easiest with `-page-width` / `-page-height` (or
`Options.PageWidth` / `PageHeight`).

See also: [Support reference](reference.md), sections 8 and 11.
