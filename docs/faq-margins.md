# FAQ: How do I set page margins?

[日本語版](faq-margins-ja.md)

The default margin is **0** — content runs to the edge of the paper
unless you set a margin.

## With the CLI

Values are in points (72 pt = 1 inch, about 25.4 mm):

```sh
asagao render -format pdf -margin 36 in.html                 # all four sides
asagao render -format pdf -margin 36 -margin-left 72 in.html # left side wider
```

`-margin-top`, `-margin-right`, `-margin-bottom` and `-margin-left`
each override `-margin` on their own side.

## In CSS

```css
@page { margin: 20mm; }
@page { margin: 20mm 15mm; margin-left: 25mm; }
```

The `margin` shorthand and the four longhands of the unnamed `@page`
rule are read. Percentages are ignored.

## From Go

```go
opts := html2pdf.Options{Margin: 36, MarginLeft: 72}
```

`Options.MarginTop` / `MarginRight` / `MarginBottom` / `MarginLeft`
override `Options.Margin` per side, the same way as the CLI.

## Priority and the meaning of 0

Explicit CLI / `Options` values win over `@page`, which wins over
the default 0. A value of 0 means "not specified", so it never
overrides a lower-priority value: with `-margin 36` you cannot force
one side back to 0, and an `@page` margin survives a plain
`-margin 0`. Give the header and footer room by setting a top and
bottom margin (see the header/footer FAQ).

See also: [Support reference](reference.md), sections 8 and 11.
