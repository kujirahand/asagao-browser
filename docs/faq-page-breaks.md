# FAQ: How do I control page breaks?

[日本語版](faq-page-breaks-ja.md)

## Start a new page here

Use the `<page-break>` element, or CSS `page-break-before: always` on
the block that starts the new page:

```html
<page-break></page-break>
<h2>Chapter 2</h2>
```

```css
h2 { page-break-before: always; }
```

`break-before: page` is accepted as an alias. `left` and `right` act
like `always` (a left or right page is not chosen). A break before the
very first block does not create a blank first page.

To break *after* an element instead, use `page-break-after: always`
(the existing `<page-break>` element is exactly that).

## Keep a box on one page

```css
figure, .card { page-break-inside: avoid; }
```

If the box fits on one page but not in the space left on the current
page, it moves to the next page whole. A box taller than a full page
is split in place, so this never loops or leaves a blank page.

## Keep a heading with the text that follows it

Headings `h1`–`h6` already do this: the built-in stylesheet gives them
`page-break-after: avoid` and `page-break-inside: avoid`. A chain of
headings moves together with the first block that follows them.

To turn it off for a heading, or to apply it to your own blocks:

```css
h2 { page-break-after: auto; }        /* cancel the heading rule */
.toc-title { page-break-after: avoid; }
```

## Notes

- Break properties are ignored inside table cells, on inline
  elements, and on table rows.
- `page-break-before: avoid` does not glue blocks together; it only
  cancels a forced break.
- `widows` / `orphans` are not supported.

See also: [Support reference](reference.md), sections 7–8.
