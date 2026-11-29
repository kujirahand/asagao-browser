# FAQ: How do I make a clean-looking table?

[日本語版](faq-tables-ja.md)

A table that reads well is mostly borders, cell padding and a shaded
header row:

```html
<style>
  table { width: 100%; }
  th, td { border-bottom: 0.5pt solid #999; padding: 4pt 6pt; }
  th { background-color: #eef; text-align: left; }
  td.num { text-align: right; }
</style>
<table>
  <thead><tr><th>Item</th><th class="num">Price</th></tr></thead>
  <tbody>
    <tr><td>Apples</td><td class="num">120</td></tr>
    <tr><td>Oranges</td><td class="num">98</td></tr>
  </tbody>
</table>
```

## Borders: no border-collapse

Each cell draws its own borders; `border-collapse` and
`border-spacing` are not supported, so a full `border` on every cell
shows as doubled lines between cells. The reliable pattern is the
one above: put only *bottom* borders on the cells (a ruled-line
look), or border the `table` itself plus bottom borders inside.

## Header rows repeat by themselves

Rows in the first `<thead>` are repeated on every continuation page
when the table breaks across pages. Turn it off with
`-repeat-thead=false` (or `Options.NoRepeatThead` in Go) if you do
not want it. Note that `<tfoot>` rows are laid out in source order —
they are not moved to the bottom.

## Spanning cells

`colspan` and `rowspan` work as in HTML:

```html
<td colspan="2">Total</td>
<td rowspan="3">Ships together</td>
```

Rows connected by `rowspan` are kept together as one block when the
table breaks. A `height` on a cell acts as a *minimum* row height.

## Widths and striping

- `width` on the table sets its overall width; `width` on cells of
  the first row guides the column widths.
- There is no `:nth-child`, so for zebra striping put a class on
  alternate rows yourself (`<tr class="alt">`).

See also: [Support reference](reference.md), sections 5–7.
