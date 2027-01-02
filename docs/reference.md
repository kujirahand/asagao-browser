# Support Reference

[日本語版 / Japanese](reference-ja.md)

This manual lists what html2pdf-go supports. Everything here is taken from the source code; anything not listed should be treated as **unsupported**.

## 1. Overview

- Only the contents of `<body>` are rendered (or the frames, for a `<frameset>` document; see "Frames"). Everything else (`<head>`, `<title>`, `<meta>`, ...) is hidden.
- Styles come from three places:
  - `<style>` elements anywhere in the document (all of them, in document order).
  - `<link rel="stylesheet" href="...">` elements, in document order together with the `<style>` elements. Only local files are loaded, with relative paths resolved against the base directory; the file must lie inside it unless `AllowExternalFiles` is set (see the `BaseDir` and `AllowExternalFiles` options), must be a regular file, and may be at most 32 MiB. A link whose `href` contains `://` or starts with `data:` is ignored (remote CSS is not fetched), as is a `rel` containing `alternate`. A local file that cannot be read makes the conversion fail with an error.
  - The `style` attribute of an element.
- A top-level `@import "file.css"` or `@import url(file.css)` of a local file is loaded, in `<style>` elements and in external CSS files alike, relative to the file that contains it (at most 8 levels deep and 64 imported files per document, with the same directory confinement as `<link>`). Imported rules come before the importing sheet's own rules, and a media query list after the URL restricts them further: it is combined with the importing sheet's own media condition with AND (`layer(...)` and `supports(...)` conditions are dropped). A remote import (a URL) and an import that cannot be read are skipped, and `-warn` reports a remote one like a remote `<link>`. An `@import` that reaches the engine unresolved (for example, stylesheet text passed to the library without file resolution) is reported as an unsupported at-rule.
- `<script>` is dropped, and no JavaScript runs.
- CSS comments (`/* ... */`) are stripped. Unknown properties and invalid values are silently ignored.
- At-rule blocks are skipped entirely, including the rules nested inside them, except: `@media`, `@supports`, `@layer`, `@container` and `@scope` apply their rules when their condition holds (see "Media queries (`@media`)" and "At-rules" below). Top-level `@page` rules set print page dimensions, margins and margin boxes. See "Page box (`@page`)" below. `@font-face` loads fonts as described below; `@property` is parsed and recorded; `@keyframes` and `@counter-style` are parsed and have no effect (none of these four is warned about); any other at-rule is reported as unsupported.
- `!important` raises the priority of a declaration, and the keywords `inherit`, `initial`, `unset` and `revert` (as a whole declaration value) and the `all` shorthand are supported; see "Cascade" (section 5). Custom properties (`--name`), `var()`, `calc()`, `min()`, `max()`, `clamp()`, `attr()` and `env()` are supported; see "Custom properties (`var()`)", "`calc()`" and "`min()`, `max()`, `clamp()`, `attr()` and `env()`" below.
- In the GUI browser, `<meta http-equiv="refresh" content="0;URL=index.php">` navigates to a URL resolved against the document base. The leading number is a delay in seconds; specifying only the delay reloads the current page. JavaScript is not required. Headless commands do not follow these refresh directives.

### Page box (`@page`)

An unnamed `@page` rule sets the page size and the page margins when `Options` and the CLI do not set them.

It is simple to write: just put `@page` inside a `<style>` element in the HTML. The following example makes the pages A5 landscape with a 15mm margin on every side.

```html
<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  @page {
    size: A5 landscape;
    margin: 15mm;
  }
</style>
</head>
<body>
  <h1>Heading</h1>
  <p>This document is printed as A5 landscape with a 15mm margin.</p>
</body>
</html>
```

To set a margin for one side only, add a property such as `margin-top`.

```css
@page {
  size: A4;
  margin: 20mm 15mm;      /* 20mm top and bottom, 15mm left and right */
  margin-bottom: 25mm;    /* override just the bottom margin with 25mm */
}
```

`size` accepts:

- a named size, optionally with `landscape` or `portrait` in either order: `A4`, `A4 landscape`, `landscape A4`
- `landscape` or `portrait` alone, which uses A4 when no other size is set
- one length (a square page) or two lengths (width, then height), such as `10cm 20cm`

Lengths use the same units as other CSS lengths (`px`, `pt`, `mm`, `cm`, `in`, `em`, `rem`). Percentages and `auto` are ignored.

`margin` takes one to four values, like a CSS margin. `margin-top`, `margin-right`, `margin-bottom` and `margin-left` override one side. `auto` is 0. A percentage is ignored.

Priority, highest first:

1. An explicit `Options` value, or a CLI flag that was actually passed.
2. `@page`.
3. The default: A4, and a page margin of 0 (the `body` element's own margin is separate).

An empty `PageSize` and a margin of 0 are unspecified, not an explicit A4 or an explicit zero. On the CLI, omitting `-page-size` leaves the size unspecified, so `@page` can replace the default A4; passing `-page-size A4` overrides `@page`. `-page-width` and `-page-height`, when greater than 0, override that dimension. `MarginTop`, `MarginRight`, `MarginBottom` and `MarginLeft` (and `-margin-top`, `-margin-right`, `-margin-bottom`, `-margin-left`) override `Margin` on that side when they are not 0. A per-side value of 0 does not force that side to 0 while `Margin` or `@page` sets another value.

`Options.Landscape` / `-landscape` swaps the page once and wins over an `@page` `portrait` or `landscape` keyword. When it is left false, an `@page` `landscape` keyword still applies. Setting both `PageWidth` and `PageHeight` uses those dimensions as given and ignores `Landscape` and an `@page` `size`.

Named `@page` rules override the unnamed rule. Select a page type with a declaration such as `page: cover` on `html`, `body`, or an in-flow block (including nested normal-flow blocks). Names are case-sensitive. A change in page name starts a new page and reflows the content at the new page width. It does not insert a blank first page. If a name has no rule, it uses the unnamed settings. A block that crosses a page-type boundary keeps its top and bottom edges on its first and last fragments. Flex/grid items, the contents of tables and fieldsets, and descendants of definite-height blocks cannot switch page types independently. Print media queries are evaluated against the unnamed page's content area.

```css
@page {
  margin: 20mm;
  @bottom-center { content: counter(page) " / " counter(pages); }
}
@page cover {
  size: A5;
  @top-center { content: "Report"; color: navy; }
}
section.cover { page: cover; }
```

Margin boxes such as `@top-center` and `@bottom-left` accept `content` containing strings and the `counter(page)` and `counter(pages)` counters. Use `content: none` to suppress a box. Boxes on all four edges and at the corners draw one line with optional `color`, `font-family`, `font-size`, `font-style`, `font-weight` and `text-align`. Adjacent boxes share the strip equally, and text that does not fit is clipped. An explicit header or footer (`-header` / `-footer`) takes precedence over the CSS boxes on the same top or bottom edge.

Page pseudo-classes (`:left`, `:right`, `:first`, and `:blank`) and `@page` rules nested in at-rules such as `@media` do not apply. Custom counters, images and multiline layout in margin boxes are not supported. Frame documents and continuous screen layout do not use print page settings.

## Media queries (`@media`)

`@media` blocks are evaluated against the output medium and apply when they match; `@media` blocks may nest, and a stylesheet's `media` attribute is honored the same way. The environment is fixed per output path:

- PDF and paginated PNG / SVG output: type `print`, width and height of the page's content box (the page minus its margins) in CSS px.
- The GUI viewer: type `screen`, the window's page area in CSS px (1 CSS px per dp, at least 320px wide). The page is laid out again when the window size changes (Issue #347).
- A frame document: type `screen` in continuous layout, otherwise `print`, sized by the frame's cell.

Supported query syntax: media types (`screen`, `print`, `all`, and unknown types, which never match except under `not`), `only` and `not` prefixes, `and` chains, comma-separated lists, and the features `width`, `min-width`, `max-width`, `height`, `min-height`, `max-height` and `orientation`, including the Media Queries 4 range forms `(width >= 600px)` and `(400px <= width <= 800px)` (the range forms cover both width and height; a height feature matches only when the height is known). Lengths in `em` and `rem` use the initial font size of 16px. A length may also be a `calc()`, `min()`, `max()` or `clamp()` expression, as long as it contains no percentage term (a media feature has no percentage base); MediaWiki's breakpoints, written as `calc(1120px - 1px)`, evaluate this way. The features `prefers-color-scheme` and `prefers-reduced-motion` are also understood; the engine always renders the light scheme with no motion reduction, so `(prefers-color-scheme: dark)` and `(prefers-reduced-motion: reduce)` never match. Scripts can evaluate a query with `window.matchMedia()`, whose `MediaQueryList` fires `change` events when a viewport change flips its result. Any other feature makes its query never match, as CSS prescribes for unknown features.

## At-rules

- **`@supports`**: the condition is a declaration in parentheses, `(property: value)`, a `selector(...)` test, or a combination with `not`, `and` and `or` (mixing `and` and `or` needs parentheses, as in CSS). A declaration holds when the engine supports the property and the value, using the same checkers as `-warn` (so `@supports (display: grid)` is true). A custom property always holds. The block's rules apply only when the condition holds; blocks nest.
- **`@layer`**: `@layer a, b;` declares the order; named and anonymous blocks hold rules. Siblings are ordered by first declaration across all stylesheets, and a layer can be reopened. For normal declarations, later layers win and unlayered declarations beat all layers. For `!important`, earlier layers win and layered declarations beat unlayered ones. Nested layers resolve within their parent; declarations directly in the parent occupy its implicit last sublayer. Specificity and source order break ties within the same layer.
- **`@container`**: size queries (`min-width`, `max-width`, `width`, `height`, `min-height`, `max-height`, `inline-size`, `block-size` and their `min-` / `max-` forms, range forms of width, height, inline-size and block-size such as `(width >= 400px)` and `(height < 300px)`, bare `(inline-size)` / `(block-size)` forms, `and`, `not`) are evaluated against the nearest ancestor query container (`container-type: inline-size` or `size`), using the content box that layout settled on, so a container whose width is `auto` or depends on its parent is measured correctly. A named query (`@container card (...)`) skips containers whose `container-name` (or `container: card / ...` name) does not match, and a query with no matching container never applies: it does not fall back to the viewport. Supported conditions are `min-width`, `max-width`, `width`, `min-height`, `max-height`, `height`, `min-inline-size`, `max-inline-size`, `inline-size`, `min-block-size`, `max-block-size`, `block-size`, the range forms, `and` and `not`. An `inline-size` container answers width conditions only, and block-axis conditions skip it to an outer `size` container; a `size` container answers height conditions against its settled height (its specified height, or the contained auto height), including a settled height of 0. The cascade first evaluates each query against the container's specified width and height as an approximation (for a `size` container with an auto height, the contained height, i.e. 0 raised by `min-height`); layout then re-evaluates it with the real content box and re-styles the container's subtree when a result changes. `getComputedStyle` therefore sees the approximation until layout has run. `style()` and `scroll-state()` queries never match. Elements with in-flow inline, table, ruby, replaced-element, or form-control boxes are not eligible query containers (selection continues to an eligible ancestor); a button is eligible only when it has an in-flow block-level child, and an inline box in a blockified context (floated, absolutely positioned, or a flex / grid item) is eligible.
- **`@scope`**: `@scope (root) { ... }` and `@scope (root) to (limit) { ... }` apply their rules as if each selector were prefixed with the root selector as a descendant ancestor; `:scope` stands for the root itself. The limit is ignored, and only the first selector of a root list is used.
- **`@property`**: the `initial-value` of a registered custom property (`@property --name { syntax: ...; inherits: ...; initial-value: ... }`) is used when `var(--name)` refers to the property but no declaration sets it (even when the `var()` has a fallback, as in CSS). `syntax` and `inherits` are recorded but not enforced: values are not type-checked, and a property registered with `inherits: false` still inherits.
- **`@font-face`**: the first readable TTF / OTF / TTC file in a `src: url(...)` list is available under the declared `font-family` name only in that document. Relative paths resolve against the stylesheet directory (the HTML directory for an inline `<style>`); the `BaseDir` / `AllowExternalFiles` limits apply. Each file is limited to 32 MiB, and each layout (including its frames) attempts at most 64 distinct files and reads at most 64 MiB in total. Face selection uses fixed `font-weight` (`normal`, `bold`, or integers 1–1000) and `font-style` (`normal`, `italic`, `oblique`). If the font cannot load, normal font selection continues. `local()`, `data:`, WOFF / WOFF2, variable-weight ranges and `unicode-range` are not supported. Hints like `format()` are ignored; the loader detects the file format from its contents. To preserve glyph shapes in SVG, use `gao render -format svg -svg-text outline`.
- **`@keyframes`**: parsed; the names are recorded, and with JavaScript enabled an element naming one gets the animation events (see "Scripting: events"), but nothing is interpolated or painted. **`@counter-style`**: parsed and ignored (no custom counters).

## Custom properties (`var()`)

Declarations whose name starts with `--` define custom properties. They inherit like other inherited properties, can be set by any rule (including `:root`, which matches the `html` element) or an inline `style`, and their values may reference other custom properties. `var(--name)` and `var(--name, fallback)` in any declaration value are substituted before the value is applied; fallbacks may nest. Names are case-sensitive. A reference cycle makes every name in the cycle invalid, and a declaration whose substitution fails (an undefined or invalid name without a fallback) is dropped, leaving earlier declarations in place — an approximation of CSS's "invalid at computed-value time", which would use the `unset` value instead.

| Name | Width × height (pt) | Definition |
|---|---|---|
| `A3` | 841.89 × 1190.55 | 297 × 420 mm |
| `A4` | 595.28 × 841.89 | 210 × 297 mm |
| `A5` | 419.53 × 595.28 | 148 × 210 mm |
| `A6` | 297.64 × 419.53 | 105 × 148 mm |
| `B4` | 728.50 × 1031.81 | JIS 257 × 364 mm |
| `B5` | 515.91 × 728.50 | JIS 182 × 257 mm |
| `B6` | 362.83 × 515.91 | JIS 128 × 182 mm |
| `Letter` | 612 × 792 | 8.5 × 11 in |
| `Legal` | 612 × 1008 | 8.5 × 14 in |
| `Tabloid` | 792 × 1224 | 11 × 17 in |
| `Executive` | 522 × 756 | 7.25 × 10.5 in |

Points for the A sizes and the JIS B sizes are millimetres × 72 / 25.4, rounded to 0.01 pt. `Letter`, `Legal`, `Tabloid` and `Executive` are exact inch sizes. Names are case-insensitive. Any other name is an error.

## `calc()`

`calc()` is supported wherever a length is accepted in an ordinary declaration (`width`, `margin`, `padding`, `font-size`, `gap`, `flex-basis`, and so on), including after `var()` substitution. The operators are `+`, `-`, `*` and `/`, with parentheses and nested `calc()`. Absolute units (`px`, `pt`, `mm`, `cm`, `in`), `em`, `rem` and `%` can be mixed in one expression; each term is folded at parse time and the sum is resolved when the value is used (`em` against the element's font size, `%` against the same base a plain percentage uses for that property). Rules:

- `+` and `-` need operands of the same kind: length with length, or number with number. A length plus a bare number is invalid.
- In `*`, at least one side must be a bare number (length × length is invalid). In `/`, the right side must be a non-zero bare number.
- An expression that reduces to a bare number is treated like that number.
- A `calc()` containing a `%` term is treated like a percentage where a percentage is indefinite: it is ignored in an in-flow `height` when the parent height is indefinite (and resolves when it is definite), and a `%`-dependent `flex-basis` resolves only when the container height is definite. On a positioned box (`absolute` / `fixed`), a percentage `height` — including one inside `calc()` — instead resolves against the containing block's height.
- An invalid expression makes the whole declaration invalid, like any other invalid value.
- `calc()` is not accepted in `@page` or HTML attributes (media queries accept it; see "Media queries" above).
- `min()`, `max()` and `clamp()` are also accepted inside `calc()` as factors, including nested inside each other (see below); such a term is resolved with the same font size, viewport and percentage base as the rest of the expression.
- Viewport units, `ch`, `ex` and `pc` can be used inside `calc()` (see "Lengths" in section 6).

## `min()`, `max()`, `clamp()`, `attr()` and `env()`

**`min()`, `max()` and `clamp()`** are accepted wherever a length is in an ordinary declaration, including after `var()` substitution (not in `@page` or HTML attributes). `min(a, b, ...)` and `max(a, b, ...)` take one or more arguments, `clamp(lo, value, hi)` exactly three. Each argument is a length, a `calc()`, a bare calc expression such as `100% - 20px` (no `calc()` needed), or another `min()` / `max()` / `clamp()`. Arguments are resolved when the value is used, each against the same font size and percentage base, and the result is the smallest, the largest, or `max(lo, min(value, hi))`. Arguments that are all bare numbers fold into a number. A number cannot be mixed with lengths. For the guards that reject negative values (`width`, `font-size`, ...), `min()` counts as negative when any argument is, and `max()` when all are; `clamp()` is never judged negative.

**`attr()`** in a declaration value is replaced, before the value is applied, by the element's attribute text: `attr(data-w)` inserts the attribute as is, `attr(data-n px)` appends a unit keyword (`px`, `em`, `%`, ...) when the attribute is a bare number (a value such as `abc` or `3px` fails the conversion), and `attr(data-x, fallback)` uses the fallback when the attribute is absent or the typed conversion fails. The text before and after the call is kept, so `attr(data-n)pt` with `data-n="12"` is `12pt`. A reference with no usable value and no fallback makes the declaration invalid at computed-value time (the property takes its unset value). Attribute names are case-insensitive. The CSS Values 5 `type()` form is not supported.

**`env()`**: `env(safe-area-inset-top)` (and `-right`, `-bottom`, `-left`, and the `keyboard-inset-*` names) is `0px`. Any other name uses its fallback, `env(name, fallback)`, and without one makes the declaration invalid like a failed `var()`.

## 2. Supported HTML elements

Elements that are not listed here, and unknown elements, have `display: inline` and are drawn as inline text (their text content is shown; no special styling).

### Document structure

| Element | Rendering | Notes |
|---|---|---|
| `body` | block, margin 8px | The root of rendering. |
| `div`, `section`, `article`, `header`, `footer`, `address` | block | `address` is italic. |
| `center` | block, `text-align: center` | |
| `page-break` | block, forces a page break after it | Put `<page-break></page-break>` (or just `<page-break>`) where the next page should start. Anything written after an unclosed `<page-break>` is moved out to follow it. See section 9. |
| `frameset` | frame grid | See "Frames" below. |
| `frame` | one grid cell | See "Frames" below. `noframes` content is not drawn. |
| `iframe` | block-level embedded document | See "Inline frames" below. |
| `head`, `style`, `script`, `title`, `meta`, `link`, `noscript`, `template`, `object`, `embed` | hidden (`display: none`) | Not drawn at all, including children. |
| Any element with `hidden` | hidden (`display: none`) | Author CSS can override `display`. |
| `dialog` | hidden (`display: none`) without `open`; block with `open`; opened with `showModal()`, it is positioned `fixed` and centered in the viewport, with a `::backdrop` behind it | Author CSS can override `display` and, for a modal dialog, its position and insets. |

### Frames

A document that contains a `<frameset>` (the first one is used) is drawn as a single page of frames instead of `<body>`.

- `rows` and `cols` are comma-separated lists. Each token is a number of pixels (× 0.75 points), a percentage of the whole area (`30%`), or a relative length (`*` has weight 1, `2*` weight 2) that shares the space left by the other tokens. A missing attribute means `100%`. The area is the page inside the margins.
- The cells are rows × columns; `frame` elements are assigned to them in document order. Extra cells stay empty and extra frames are ignored.
- `src` of a `frame` is read as a local file relative to the base directory; an unreadable file leaves the cell empty and adds a `frame` warning. A `src` that is a URL (starts with `//` or a scheme such as `https:`, `data:`, `about:` or `blob:`), or a missing `src`, gives an empty cell.
- Each frame document is laid out on its own, with the cell size as the page size, no margin, and the same scale. Its own external CSS and images resolve relative to the directory of that file, and a frame document may itself be a frameset.
- Only the first page of a frame document is shown, and its content is clipped to the cell.
- If the `px` and `%` tracks add up to more than the area, they all shrink in proportion to fit it and relative tracks get 0.
- Exceeding the limits (8 nesting levels, 1000 frame documents in total, counting frames, iframes and `srcdoc`) makes the conversion fail.

### Inline frames

An `iframe` that appears as a block-level child is drawn as an embedded document box.

- The box size comes from the CSS `width` / `height`, then from the `width` / `height` attributes (pixels, or a percentage of the containing block's width for `width`; a percentage `height` falls back to the default), and finally from the HTML default of 300x150 px. Margins, padding and borders behave as for other blocks, and the frame document fills the content box.
- `srcdoc` is used as the document when present (it wins over `src`, as in HTML). A local `src` file is read relative to the base directory and an unreadable file leaves the box empty with a `frame` warning; a `src` that is a URL (see "Frames") or no source at all gives an empty box.
- When the page itself is loaded over http(s), the loader fetches an iframe's http(s) document like any other subresource, so the box shows that document instead of staying empty. At most 16 frame documents are fetched per load (nesting up to 8 levels); a frame past the limits, a failed fetch, or a non-HTML response leaves the box empty without failing the page, and a public page cannot frame a private-network document. In a JavaScript build, the frame's scripts run in the frame's own session before it is drawn, and changes its later jobs make are picked up at each layout; a `srcdoc` frame that a script inserts, or whose `srcdoc` a script changes, runs its scripts in the frame's own session and fires its `load` event, while the scripts of a `srcdoc` frame the parser inserted still do not run automatically. A frameset `frame` with an http(s) `src` is fetched the same way but drawn statically, without running its scripts.
- In the browser, a fetched frame is interactive: its text fields, textareas and buttons appear in the page like any other control, so they can be edited and clicked, and the input and click events run in the frame's own session. Its checkboxes, radio buttons, selects and range inputs are drawn but not yet operable. Submitting a form inside a frame and following a link inside a frame as frame navigation are not supported yet; a link inside a frame still navigates the whole tab, as before.
- The frame document is laid out at the content-box size and only its first page is shown, clipped to the box. Frames and iframes share the limits of 8 nesting levels and 1000 frame documents in total; exceeding either makes the conversion fail.
- An `iframe` inside an inline element such as `span` or `a` is drawn as a block too: the inline element becomes a block container around it (see `display`). An `iframe` that is a direct child of the block flow (including a direct child of `p`) is drawn as a block.
- In a table cell, an `iframe` counts with its resolved width (see the size rules above) when the column widths are computed.

### Block text

| Element | Rendering | Notes |
|---|---|---|
| `p` | block, margin `1em 0` | |
| `h1` – `h6` | block, bold, sized and spaced by the built-in defaults (section 8) | |
| `hr` | block, margin `0.5em auto`, border `1px inset #808080` | Horizontal rule. The `inset` style is drawn as a solid line. |
| `blockquote` | block, margin `1em 0` | No indentation. |
| `pre` | block, monospace | Uses a monospace font; whitespace and newlines are still collapsed. |
| `code`, `kbd`, `samp`, `tt` | inline, monospace, background `#f0f0f0` | |
| `i`, `em`, `cite`, `dfn`, `var` | italic | |
| `br` | forced line break | |
| `wbr` | optional line break | Zero width and not drawn. |
| `b`, `strong` | bold | |
| `u`, `ins` | underline | |
| `s`, `del`, `strike` | line-through | |
| `small` | smaller text (0.83em) | Nested elements are reduced relative to their parent. |
| `sub`, `sup` | smaller text (0.83em), baseline lowered / raised | Implemented with the user-agent rules `sub { vertical-align: sub }` and `sup { vertical-align: super }`; author CSS can override them (for example `sup { vertical-align: baseline }`). |
| `mark` | yellow highlight background | |
| `q` | inline quotation enclosed in quotation marks | Automatically adds `“…”` around the content (`‘…’` when nested). Language-specific quotes via `lang` and the CSS `quotes` property are not supported. |
| `ruby`, `rt`, `rp` | annotation above the base text | The annotation is set at half the base size; the line grows to fit it. `rp` fallback parentheses are not rendered. Annotations are distributed per base segment: each `rb` (or each base run between `rt` elements) forms a segment, each `rt` is centered over its own segment, and an `rbc`/`rtc` pair pairs in order. With a single base segment, several `rt` elements join into one group annotation. A nested `ruby` renders its own annotation inside the outer base. Ruby in vertical writing is not supported. |
| `a` | blue, underlined | Clickable `http`, `https`, `mailto`, and same-document fragment links in PDF. Other schemes are ignored; URLs are never fetched. |

### Lists

| Element | Rendering | Notes |
|---|---|---|
| `ul`, `ol` | block, margin `1em 0`, `padding-left: 40px` | Margin is 0 when nested in another list. |
| `li` | list item with a marker | See section 9 for marker rules. |

### Tables

| Element | Rendering | Notes |
|---|---|---|
| `table` | table | Nested tables work. |
| `thead`, `tbody`, `tfoot` | row group | Rows are laid out in source order (`tfoot` is not moved to the bottom). The first `thead` repeats on continuation pages. |
| `tr` | table row | |
| `td` | table cell, padding 1px | |
| `th` | table cell, padding 1px, bold, centered | |
| `caption` | — | Drawn above the table. |
| `colgroup`, `col` | — | Column widths are honored: the `width` attribute and CSS `width`, with `span`, seed the column sizing (a wider cell width wins). Other column-level styles are not applied. |

`table-cell` elements placed directly inside a table or a row group are wrapped in an anonymous row and drawn. Text or other non-row, non-cell elements placed directly inside `table`, a row group or `tr` are not drawn.

### Images

| Element | Rendering | Notes |
|---|---|---|
| `svg` | inline image | Rasterizes embedded vector shapes using the SVG image renderer. Presentation attributes with `currentColor` use the computed text color. Full SVG CSS and text rendering are outside this subset. |
| `img` | inline image | Uses `src`. PNG, JPEG, GIF and SVG (rasterized). See section 9. |
| `canvas` | inline image | Size from `width` / `height` (default 300 × 150 px) and CSS; shows what scripts draw with the Canvas 2D API, otherwise blank. See "Scripting: Canvas 2D". |

### Hidden elements

See the `display: none` list under "Document structure". Any element can also be hidden with `display: none` in CSS.

## 3. Supported attributes

Only these attributes are read by the implementation. All other attributes (`alt`, `align`, `border`, `cellpadding`, `cellspacing`, `start`, ...) have no effect. Attribute names are case-insensitive.

| Attribute | Applies to | Effect |
|---|---|---|
| `class` | any element | Matched by `.class` selectors (space-separated list). |
| `id` | any element | Matched by `#id` selectors (case-sensitive) and used as a PDF link destination where laid out. |
| `href` | `a` | PDF link target for supported URLs and fragments. |
| `style` | any element | Inline declarations; highest priority. |
| `src` | `iframe`, `frame` | Local HTML file path, relative to `BaseDir` and confined to it unless `AllowExternalFiles` is set (at most 32 MiB). A URL (starts with `//` or a scheme such as `https:`, `data:`, `about:`) is not loaded and gives an empty box or cell. An unreadable file gives an empty box or cell and a `frame` warning. When a page is loaded over http(s), a relative `src` is resolved against the page URL, and the loader fetches the resulting http(s) document (see "Inline frames"). For `iframe`, `srcdoc` takes precedence. |
| `srcdoc` | `iframe` | HTML source of the embedded document. Takes precedence over `src`. |
| `rows`, `cols` | `frameset` | Comma-separated track sizes: pixels, a percentage, or a relative length (`*`, `2*`). Tracks of `px` and `%` that exceed the area shrink in proportion to fit it. |
| `src` | `img` | Image file path, or a `data:` URI. Relative paths resolve against `BaseDir` and are confined to it unless `AllowExternalFiles` is set; paths starting with `//` or `\\` are never loaded. The decoded images of one PDF may total at most 100 million pixels; an image over that budget is skipped. `data:` URIs may be base64 (`data:image/png;base64,...`) or percent-encoded (`data:image/gif,...`); the media type, if given, must be `image/*`; PNG, JPEG and GIF are decoded, and SVG is rasterized at the intrinsic size taken from its width/height/viewBox. `http(s)://` URLs (anything containing `://`) are not loaded. |
| `bgcolor` | `body`, `table`, `thead`, `tbody`, `tfoot`, `tr`, `td`, `th` | Parsed as a CSS color (a color name, `#ff6600`, or a bare 3- or 6-digit hex value without `#`). Treated as the lowest-priority `background-color` (overridden by any CSS `background-color`). Invalid values are ignored. Not applied to `col` / `colgroup`. |
| `width` | any element (meaningful for `img`, `iframe`, `table`, `td`, `th`, block elements) | Parsed as a CSS length; a bare number means px. Treated as the lowest-priority `width` (overridden by any CSS `width`). Negative or invalid values are ignored. |
| `height` | `iframe`, `img` | Plain pixel number only (a percentage is ignored). Treated as the lowest-priority `height` (overridden by any CSS `height`). On `img`, see Images. |
| `rowspan` | `td`, `th` | Number of rows spanned. Values of 1 or less, or non-numeric values, mean 1. Capped at 1000 and at the remaining rows in the row group. |
| `colspan` | `td`, `th` | Number of columns spanned. Values of 1 or less, or non-numeric values, mean 1. Capped at 1000. |

## 4. CSS selectors

| Supported | Example |
|---|---|
| Universal | `*` |
| Element (case-insensitive) | `p` |
| Class (case-sensitive) | `.note` |
| Element + class | `p.note` |
| Multiple classes (compound) | `.a.b`, `td.a.b` |
| ID (case-sensitive; at most one per compound) | `#main` |
| Element + ID, class + ID | `div#main`, `.a#b`, `div.note#main` |
| Descendant (whitespace) | `.total td`, `div p span` |
| Selector list (comma) | `h1, h2, .title` |
| CSS escapes in identifiers (class, ID, tag, attribute name and attribute value; quoted values decode escapes too): a backslash plus a character, or 1-6 hex digits with an optional single terminating space | `.w-1\/2`, `.lg\:relative`, `.\31 23`, `#\31 23`, `[data-x=a\:b]` |
| Attribute selector: presence, `=`, `~=`, `\|=`, `^=`, `$=`, `*=`, with an optional `i` / `s` flag | `[type]`, `[type=text]`, `[title~="a b"]`, `[lang\|=en]`, `[href$=".pdf" i]` |
| Child, adjacent-sibling and general-sibling combinators | `ul > li`, `h1 + p`, `h1 ~ p` |
| Scope pseudo-class | `:scope` matches the element used for a DOM query, or the document root in a stylesheet. |
| Structural pseudo-classes | `:root`, `:first-child`, `:last-child`, `:only-child`, `:nth-child()`, `:nth-last-child()`, `:nth-of-type()`, `:nth-last-of-type()`, `:first-of-type`, `:last-of-type`, `:only-of-type`, `:empty`, `:defined` (a regular element always matches; a custom element — a tag name containing a hyphen — matches only once it is registered with `customElements.define()`; an approximation that ignores customized built-ins and reserved names) |
| Form state pseudo-classes | `:checked` (a checked `checkbox` / `radio` input or a selected `option`; a state changed by user or script wins over the `checked` / `selected` attribute), `:enabled` and `:disabled` (the HTML "actually disabled" rules over `button`, `input`, `select`, `textarea`, `optgroup`, `option` and `fieldset`: the element's own `disabled` attribute, an `option` in a disabled `optgroup` or `select`, or a descendant of a disabled `fieldset` — except inside that fieldset's first `legend` element child; the element set alone decides, so an `input` is not distinguished by `type`) |
| Negation | `:not(.a)`, `:not(.a, #b)` (compound selectors only) |
| Matches-any | `:is(.a, .b)`, `:where(.a, .b)`: the arguments are a selector list; each may be a complex selector with combinators (`:is(div > p, section p)`). The list is forgiving: an argument that cannot be parsed is dropped and the rest still match (the pseudo-class is invalid only when no argument parses) |
| Relational | `:has(b)`, `:has(> img)`, `:has(+ p)`, `:has(~ p)`, `:has(> p > b, em)`: relative selectors, each starting with an optional combinator (`>`, `+`, `~`; none means descendant). Forgiving like `:is()`: unparseable arguments are dropped. A `:has()` nested inside a `:has()` (at any depth) is invalid and its branch is dropped |
| `an+b of S` | `:nth-child(2 of .x)`, `:nth-last-child(odd of li:not(.hidden))`: the siblings are filtered by `S` first, and `an+b` counts within that list |

| Not supported | Example |
|---|---|
| Link pseudo-classes | `:any-link`, `:link` (an `a` or `area` element with `href`; no visit history is kept, so every link is unvisited) |
| Dynamic pseudo-classes (valid selectors; match only with document state) | `:hover`, `:active`, `:visited`, `:focus`, `:focus-visible`, `:focus-within`, `:target`, `:target-within`, `:autofill`, `:user-valid`, `:user-invalid`, `:popover-open`, `:modal`, `:fullscreen`. Style sheets have no such state, so in the cascade they never match, and inside `:not()` they exclude nothing (`.x:not(:focus)` matches every `.x`). In script queries (`querySelector`, `querySelectorAll`, `matches`, `closest`) `:target` / `:target-within` follow the URL fragment (the first element with that `id`, else the first `<a name>`), and `:focus` / `:focus-visible` / `:focus-within` follow the script focus (`document.activeElement`); the others never match |
| Other pseudo-classes (the selector is invalid) | `:lang()`, `:host`, ... |
| Other pseudo-elements (parsed, not drawn) | `::placeholder`, `::marker` |

A selector that uses unsupported syntax, is empty (`#`, `div#`, `a..b`), or is malformed (an unclosed `[`, a leading or trailing combinator) is **invalid** and never matches. Invalid selectors are not an error: in a comma list, the other selectors still work, and the rest of the rule is unaffected. The same selector engine serves stylesheets and `querySelector` (which rejects pseudo-elements).

The GUI viewer supports `::selection` with `color` and `background-color`. `::backdrop` is drawn for a dialog opened with `showModal()` and supports `background` / `background-color` (the default is `rgba(0, 0, 0, 0.1)`); other properties are ignored.
`user-select: none` excludes text and its descendants from viewer selection.
Use `user-select: text` on a descendant to make its text selectable again.

**Generated text.** `::before` and `::after` (including the legacy `:before` and `:after`) generate layout-only children immediately before or after the originating element's contents. Quoted CSS strings, `attr(name)`, `attr(name, "fallback")` and their concatenation are supported, for example `a::after { content: " (" attr(href) ")" }`. An absent attribute without a fallback contributes an empty string. An empty quoted string still creates a box; `content: none`, `content: normal` or `display: none` suppresses it. Generated boxes inherit from the originating element and use the normal cascade. They are not part of the DOM and do not change structural selector matches. The document root, replaced elements and native controls do not generate these boxes. Counters, quote keywords, images and alternative text in `content` are not supported.

Other pseudo-elements are parsed and counted (a pseudo-element adds to the element count of specificity) but are not drawn. `-warn` reports those pseudo-elements as `css-pseudo-element`. Vendor-prefixed pseudo-elements (such as `::-moz-focus-inner` and `::-webkit-search-cancel-button`) are not reported: they are written to be ignored by engines that do not know them. `::-moz-selection` is read as `::selection`.

The nth pseudo-classes count elements from 1, ignoring text and comments. The `-of-type` variants count siblings with the same tag. They accept `an+b` (for example `2n+1` or `-n+3`), integers, `odd` and `even`; `:nth-child()` and `:nth-last-child()` also accept `of <selector-list>` (the `-of-type` variants do not). `:empty` ignores comments and whitespace-only text (space, tab, LF, CR and form feed), following Selectors Level 4. Some browsers still treat whitespace-only text as content.

## 5. Cascade

Declarations are applied in this order; later steps override earlier ones:

1. The `width` attribute hint.
2. The built-in (UA) stylesheet (section 8), normal declarations.
3. Author stylesheets (`<style>` elements), normal declarations, sorted by cascade layer (unlayered rules beat layered ones; a later layer beats an earlier one), then by specificity, then by source order (a later rule wins on a tie). Any author rule beats any UA rule regardless of specificity.
4. The inline `style` attribute, normal declarations.
5. Author `!important` declarations (same ordering as step 3).
6. Inline `!important` declarations.
7. UA `!important` declarations (the built-in stylesheet has none).

Within one rule, later declarations win. `!important` (also written `! important`) is read from the end of the value and applies to custom properties and shorthands too. See "At-rules" for `@layer`.

**CSS-wide keywords.** A declaration whose whole value is `inherit`, `initial`, `unset`, `revert` or `revert-layer` (also produced by `var()`) is applied per longhand: `inherit` takes the parent's computed value (for any property), `initial` the property's initial value, `unset` is `inherit` for the inherited properties and `initial` for the rest, and `revert` returns to the value the user-agent stylesheet left (an author or inline `revert` ignores earlier author declarations; for inherited properties that value is the inherited one). `all: inherit | initial | unset | revert | revert-layer` applies the keyword to every property the engine supports. `revert-layer` rolls back the current layer for the property, including custom properties, to reveal the next eligible declaration. Custom properties are not affected by `all`. A keyword written inside a longer value (`margin: 0 inherit`) is invalid.

**Specificity** is a triple compared left to right:

1. The number of IDs in the selector (summed over all compounds).
2. The number of class names, attribute selectors and pseudo-classes (summed over all compounds). `:root` counts as one; `:not()`, `:is()` and `:has()` count as nothing themselves and are replaced by their most specific argument; `:where()` counts as nothing at all; `:nth-child(an+b of S)` counts as one pseudo-class plus its most specific `S`.
3. The number of element names (summed over all compounds). `*` counts as 0.

Example: `#a` = (1, 0, 0); `div#a.b` = (1, 1, 1); `td.a.b` = (0, 2, 1); `.total td` = (0, 1, 1); `p` = (0, 0, 1); `input[type=text]` = (0, 1, 1); `li:first-child` = (0, 1, 1); `p:not(#a)` = (1, 0, 1). An ID always beats any number of classes.

**Inheritance.** Only these properties are inherited: `font-size`, `font-weight`, `font-style`, `font-family`, `color`, `text-align`, `text-decoration`, `line-height`. All others start from their initial value on every element.

## 6. Values

### Lengths

| Unit | Meaning |
|---|---|
| `px` | 0.75pt (1/96 in) |
| `pt` | 1/72 in |
| `mm` | millimetre |
| `cm` | centimetre |
| `in` | inch (72pt) |
| `em` | The element's own `font-size`; for the `font-size` property, the parent's `font-size` |
| `rem` | The root element's computed `font-size` (the initial value, 16px = 12pt, when the root element does not set one). On the root element itself, `rem` in `font-size` uses the initial value |
| `pc` | pica, 12pt |
| `ch`, `ex` | `ch` is the advance of the "0" glyph in the element's font, read from the font (falling back to 0.5em when the glyph is unavailable). `ex` is approximated as half of the element's `font-size` (0.5em); the engine does not read the font's x-height. `font-size` and `line-height` are resolved before layout, where the font is not available, so `ch` in those two properties also uses the 0.5em approximation |
| `vw`, `vh`, `vmin`, `vmax` | 1% of the viewport width, height, smaller side and larger side. The viewport is the media environment (see "Media queries"): the content box of the page for PDF and PNG output, and the window's page area for the GUI viewer. A library call that does not pass a media environment uses the default (A4 with no margins). The small, dynamic and large variants (`svw`, `dvh`, `lvmin`, ...) are the same as the plain ones. |
| `cqw`, `cqh`, `cqi`, `cqb`, `cqmin`, `cqmax` | Container query units. `cqw` is 1% of the content width of the nearest ancestor query container; `cqi` is an alias for the inline size (`cqw`). `cqh` is 1% of the content height of the nearest size container; `cqb` is an alias for the block size (`cqh`). Only `container-type: size` establishes a container height; an `inline-size` container leaves the height axis to the enclosing container. `cqmin` and `cqmax` are the minimum or maximum of the two axes. Each axis falls back independently to the viewport when no container for that axis is in scope: `cqw` / `cqi` to `vw`, `cqh` / `cqb` to `vh`, `cqmin` to `vmin`, and `cqmax` to `vmax`. A container's own lengths resolve against its enclosing container. Lengths resolved during the cascade before layout, such as `font-size` and `line-height`, still resolve container units against the viewport. |
| `%` | Depends on the property: containing block width for `width`, `margin`, `padding` and border widths; parent `font-size` for `font-size`; the font size for `line-height`; the box width / height for `border-radius` (X / Y) |
| no unit | Treated as px (e.g. `margin: 5`), except where noted: `line-height` (multiplier), `font-weight` (weight), and `font-size` (rejected) |

Other units (`fr`, `vi`, `vb`, `lh`, `rlh`, `cap`, `ic`, `Q`, ...) are not supported; `fr` is not a length (it belongs to grid) and is always invalid. A leading `+` or `-` is accepted; malformed numbers such as `2.em` are rejected. Viewport units resolve against the media environment of the document being converted, which travels with its computed styles, so documents with different media environments can be converted concurrently. Inside `calc()`, `ch` and `ex` fold into the `em` term, `pc` into points and `vw` / `vh` / `vmin` / `vmax` / `cqw` / `cqh` / `cqmin` / `cqmax` into their own terms (`cqi` folds into the `cqw` term and `cqb` into the `cqh` term); `vmin` and `vmax` pick the smaller or larger side when the length is resolved, not when it is parsed. See also `min()`, `max()` and `clamp()` above.

### Colors

| Form | Notes |
|---|---|
| `#rgb`, `#rrggbb` | Hex. Opaque. |
| `#rgba`, `#rrggbbaa` | Hex with alpha. Each digit of `#rgba` is repeated (`#f008` is `#ff000088`). `00` is fully transparent and `ff` is opaque. |
| `rgb()` / `rgba()` | `rgb(r, g, b)`, `rgba(r, g, b, a)`, and the slash form `rgb(r g b / a)` (`rgba(...)` accepts the same forms). RGB components are 0–255 or percentages. Alpha is a number from 0 to 1 or a percentage (`0.5` or `50%`). Separators are commas, spaces, or `/`. Out-of-range values are clamped. Omitting alpha means opaque. |
| Named colors | All 148 CSS color keywords (`rebeccapurple`, `aliceblue`, `lightgoldenrodyellow`, ..., including both `gray` / `grey` spellings). All opaque. Case-insensitive. |
| `hsl()` / `hsla()` | `hsl(120, 100%, 50%)`, `hsl(120 100% 50% / 0.5)`, `hsla(...)` with a fourth argument. The hue is a number of degrees or an angle (`deg`, `grad`, `rad`, `turn`); saturation and lightness are percentages (or `none`); a bare number is invalid. |
| `hwb()` | `hwb(120 20% 20% / 50%)`: hue, whiteness, blackness. Whiteness and blackness are percentages (or `none`); a bare number is invalid. |
| `lab()`, `lch()` | CIE Lab / LCH (D50), converted to sRGB: `lab(54.29 80.8 69.89)`, `lch(54.29% 106.84 40.85 / 0.8)`. L is 0–100 (or a percentage); a percentage on `a` / `b` is 125 per 100%, on chroma 150 per 100%. |
| `oklab()`, `oklch()` | Oklab / Oklch converted to sRGB: `oklab(0.628 0.225 0.126)`, `oklch(62.8% 0.258 29.2)`. L is 0–1 (or a percentage); a percentage on `a`, `b` and chroma is 0.4 per 100%. |
| `color-mix()` | `color-mix(in srgb, red 30%, blue)`. The interpolation spaces are `srgb`, `srgb-linear`, `hsl`, `hwb`, `lab`, `lch`, `oklab` and `oklch`; the polar spaces (`hsl`, `hwb`, `lch`, `oklch`) also accept a hue interpolation method (`shorter hue` (the default), `longer hue`, `increasing hue`, `decreasing hue`). Each color has an optional percentage before or after it. When both are omitted they are 50% / 50%; when one is omitted it is the remainder of 100%; when both are given and do not sum to 100%, they are scaled to sum to 100%, and a sum below 100% multiplies the alpha by that sum. Channels are mixed premultiplied by alpha, except the hue, which is interpolated directly; a powerless hue (an `hsl` hue with zero saturation, an `hwb` hue whose whiteness and blackness sum to 100%, an `lch` / `oklch` hue with zero chroma) takes the other color's hue. A `none` component reads as 0 before mixing, as everywhere else, so it does not take the other color's value the way a missing component would in a browser. `currentColor` cannot be mixed. |
| `color()` | `color(display-p3 1 0 0)`, `color(xyz-d50 0.5 0.5 0.5 / 0.8)`. The predefined spaces are `srgb`, `srgb-linear`, `display-p3`, `display-p3-linear`, `a98-rgb`, `prophoto-rgb`, `rec2020`, `xyz`, `xyz-d50` and `xyz-d65` (`xyz` is `xyz-d65`). Components are numbers or percentages (100% is 1), with `none` reading as 0. Colors are converted to sRGB through CIE XYZ (D65) and clipped channel by channel, like `lab()` / `oklch()`; an unknown space name is invalid. |
| Relative colors | `rgb(from <color> r g b / alpha)`, and the same `from` form of `hsl()`, `hwb()`, `lab()`, `lch()`, `oklab()` and `oklch()`. The origin color is converted to the function's color space, and each component is that channel's keyword (any channel may appear in any position), a literal value, `none`, or a `calc()`. Inside a `calc()`, channel keywords are numbers in their natural scale (RGB channels 0–255, percentage channels as their percentage number, hues in degrees, `alpha` as 0–1), so `calc(s - 20)` and `calc(h + 90)` work; an angle-unit calc (`calc(h + 90deg)`) is not supported, as for absolute hues. Percentage channels also accept a bare number, read as the percentage value. An omitted alpha keeps the origin color's alpha. `currentColor` cannot be an origin color. |
| `currentColor` | The element's computed `color`; on the `color` property itself, the inherited color. Valid in `color`, `background-color`, the `border` colors and gradient stops, and resolved after all declarations of the element are applied (so the order of declarations does not matter). |
| `light-dark()` | `light-dark(<light color>, <dark color>)`. The engine always paints the light color scheme, so the first color is used; the second color must still be a valid color. Either argument may be any color, including a nested `light-dark()`. |
| System colors | The CSS system colors, with fixed light-theme values: `Canvas` `#ffffff`, `CanvasText` `#000000`, `ButtonFace` `#f0f0f0` (the same as the default button background), `ButtonText` `#000000`, `ButtonBorder` `#767676`, `Field` `#ffffff`, `FieldText` `#000000`, `Highlight` `#3390ff`, `HighlightText` `#ffffff`, `LinkText` `#0000ee`, `VisitedText` `#551a8b`, `ActiveText` `#ff0000`, `GrayText` `#6d6d6d`, `Mark` `#ffff00`, `MarkText` `#000000`, `AccentColor` `#0078d4`, `AccentColorText` `#ffffff`, `SelectedItem` `#3390ff`, `SelectedItemText` `#ffffff`. Case-insensitive, like the named colors. |

`lab()`, `lch()`, `oklab()` and `oklch()` colors outside the sRGB gamut are clipped channel by channel (no gamut mapping). `none` as a component reads as 0, in the hue position too. In the color functions, separators are commas, spaces or `/`, like `rgb()`.

A color component may be a `calc()`, `min()`, `max()` or `clamp()` expression that evaluates to a number or a percentage: `rgb(calc(255), 0, 0)`, `rgb(255 0 0 / calc(0.5))` and `hsl(calc(120) 100% 50%)` are all valid, and a hue written as a numeric calc() reads as degrees. An expression with length terms (`calc(1px)`) is invalid as a color component, and an angle-unit calc() in a hue position (`hsl(calc(0.5turn) ...)`) is not supported.

Alpha applies wherever a color is accepted (`color`, `background-color`, `border-color`, and the shorthands that take a color). It is composited over what has already been painted, in both PDF and PNG. An opaque color is painted the same way as a color written without an alpha.

`transparent` is a color value, the same as `rgba(0, 0, 0, 0)` (so `border: 1px solid transparent` draws nothing). As `background-color` it clears the color, as before. As a gradient stop color it is still rejected (see `background-image`). The default text color is black (the initial `color`).

## 7. Supported CSS properties

Any property not listed here is ignored.

**Vendor prefixes.** A vendor-prefixed property (`-webkit-`, `-moz-`, `-ms-`, `-o-`) whose unprefixed standard name is supported is read as the standard property, in both the cascade and warnings: `-webkit-user-select` and `-moz-user-select` act as `user-select`, `-webkit-mask-*` as `mask-*`, and `-webkit-column-break-*` as `break-*`. A prefixed property with no supported standard counterpart (such as `-webkit-tap-highlight-color`) is ignored silently, with no `css-property` warning, as other engines ignore prefixes they do not know.

| Property | Values | Notes |
|---|---|---|
| `display` | any keyword | Layout recognizes `none`, `block`, `list-item`, `table`, `table-row-group`, `table-row`, `table-cell`, `table-caption`, `grid`, `flex` and `inline-flex` (`inline-flex` takes part in the normal flow as an atomic inline box, a flex container whose inside keeps its flex layout; the other values are laid out as block-level boxes). Every other value (`inline`, `inline-block`, ...) is treated as inline. An `inline-block` whose in-flow content contains a block-level box is laid out as an atomic inline box, so such boxes flow side by side along the line. An `inline-block` whose background color is painted through a mask image (see the `mask-image` row) also takes the atomic box path, so the mask paints even when the element is empty. An `inline-block` with an explicit `width` or `height` also takes the atomic box path, so the specified size applies instead of the content size. An element with `display: inline` (the default of unknown and custom elements such as `<react-app>`) or `display: contents` whose in-flow content contains a block-level box is laid out as a block container, so the block keeps its own box (an approximation of CSS 2.2 §9.2.1.1 "block-level boxes inside inline boxes"; the inline element's own decorations are those of a block). Only known `display` values are accepted: an unknown value drops the whole declaration, so an earlier valid one stays in effect (as in CSS). The vendor aliases `-webkit-flex`, `-webkit-inline-flex`, `-ms-flexbox` and `-ms-inline-flexbox` are read as `flex` / `inline-flex`, so `display: flex; display: -webkit-flex` stays a flex container. |
| `grid-template`, `grid-template-areas`, `grid-area` | Quoted rectangular areas with explicit columns, and a single area name on the item | Named placement and spans. Columns accept simple lengths, `auto`, `min-content`, `max-content`, `<number>fr` (any nonnegative number, such as `2fr` or `0.5fr`), `minmax(0, auto)`, `minmax(0, max-content)` and `minmax(<length>, <number>fr)`. The free space is shared between the `fr` columns in proportion to their numbers (`2fr 5fr` splits it 2:5). The columns may also be set with `grid-template-columns`. Row heights follow their content unless the row sizes written after each area string in `grid-template`, or `grid-template-rows`, size them (see the `grid-template-rows` row). |
| `grid-template-columns` | `none`, `1fr`, `repeat(auto-fill, minmax(<length>, 1fr))`, `repeat(auto-fit, minmax(<length>, 1fr))`, or an explicit track list | Equal-width columns filled in document order, with content-sized rows. `auto-fit` collapses unused columns. The minimum accepts a nonnegative plain length or percentage. An explicit track list (up to 32 tracks of the kinds listed under `grid-template`) sizes each column separately; items without a named area fill the free cells in document order. A definite `grid-column` line or span past the explicit tracks creates implicit columns, sized as `auto` (the default `grid-auto-columns`), up to 32 columns in total; negative lines count from the end of the explicit grid, but a start line of `-1` sits at its end where no explicit track exists, so one implicit column follows it. A track list may use `repeat(<count>, <track list>)` with a positive integer count, expanded at parse time (nested `repeat()` is invalid). Without a column template or `repeat(auto-fill/auto-fit, ...)`, `grid-auto-flow: column` fills the implicit rows top to bottom and then adds a new column, so the grid grows sideways: there are as many rows as the largest `grid-row` span or end line needs (at least one), each column is as wide as its widest item's max-content width, and rows follow their content. Such a grid's intrinsic width is the sum of its columns and gaps. Other values of `grid-auto-flow` keep the default row placement. |
| `grid-template-rows` | `none`, or a track list of the same kinds as the columns | Not inherited. Sizes the explicit rows of a grid that has named areas or explicit columns (rows alone get a single `auto` column). A length fixes the row height; `auto` and the content keywords keep the content height; a `minmax(<length>, <flex>)` row floors at the length, which the content does not raise; a bare `<flex>` row floors at its content height. With a definite grid height, `<number>fr` rows share the space the non-flex rows and gaps leave, in proportion to their factors: a row whose floor exceeds its share is frozen at the floor while the rest share what is left, and a factor sum below 1 distributes only that fraction. With an indefinite height the flex rows keep their floors. Rows beyond the template are implicit and follow their content. Ignored with an auto-repeat column template and in a `grid-auto-flow: column` grid, whose rows follow their content. |
| `float` | `none`, `left`, `right` | Not inherited. A floated element is laid out as a block (an `img` as a box of its size; with no `width`, other elements shrink to fit their content) and moves to the left or right edge of its container, below earlier floats that leave it no room. Lines of following text and inline content narrow beside it; a line whose first word does not fit moves below the float. A float does not add to its parent's height, but it extends the page. Floats inside a table cell stay in that cell. Not supported: a floated `input`, `select`, `textarea`, `button` or `iframe` (laid out inline), and block boxes, tables and `iframe`s beside a float (they overlap it; only their text wraps). |
| `clear` | `none`, `left`, `right`, `both` | Not inherited. On a block-level element, moves it below the floats on the named side(s). Ignored on inline elements. |
| `container-type`, `container` | `normal`, `inline-size`, `size` (a space-separated list such as `inline-size block-size` counts as `inline-size`); `container: <name> / <type>` | Not inherited. `inline-size` and `size` make the element a query container whose content width is the base of `cqw` / `cqi` (and the width part of `cqmin` / `cqmax`) for its descendants; for `size`, the settled content height is also the base of `cqh` / `cqb` (and the height part of `cqmin` / `cqmax`) (see "Lengths"). Both `inline-size` and `size` apply inline-size containment: the width does not depend on the content. For `size`, block-axis containment also applies: an auto height does not depend on the content (it is the `contain-intrinsic-height` (0 when it is `none`) plus padding and border, raised by `min-height`), while a specified height is used as-is. The `container` shorthand reads the name and the type token (`container: sidebar / inline-size`, or `container: inline-size`); the name is what named `@container` queries match (`container-name` sets it on its own). `@container` width conditions are evaluated against the container's laid-out content width, and height conditions against its settled height (see "At-rules"). |
| `contain` | `none`, `size`, `inline-size`, `layout`, `style`, `paint`, `strict`, `content`, and combinations | Not inherited. `size` applies size containment on both axes, while `inline-size` applies it only on the inline axis; `strict` includes size containment. `layout`, `style`, and `paint` are parsed but have no effect, and `content` has no containment effect. This property does not make the element a query container; only `container-type` does. |
| `contain-intrinsic-width`, `contain-intrinsic-height`, `contain-intrinsic-size`, `contain-intrinsic-inline-size`, `contain-intrinsic-block-size` | `none`, length, `auto <length>`; `contain-intrinsic-size` accepts one length for both axes or two lengths for width then height | Not inherited. The length substitutes for the content size on a contained axis. `auto` is ignored because previously rendered sizes are not retained, so `auto <length>` behaves as the length. |
| `clip` | `auto`, empty `rect(top, right, bottom, left)` | Hides an absolute or fixed box and its descendants when the rectangle has equal horizontal or vertical edges. The document tree retains the text. |
| `clip-path` | `none`, a basic shape with no area: `rect()` with equal opposite edges (`rect(0 0 0 0)`), `inset()` whose opposite insets add up to 100% or more (`inset(50%)`), a zero-radius `circle()` / `ellipse()` | Not inherited. Hides the box and its descendants (the box keeps its space in the flow). Other shapes are not supported and draw the box unclipped. |
| `visibility` | `visible`, `hidden`, `collapse` | Inherited. A `hidden` (or `collapse`) box keeps its place in the layout, but its text, images and backgrounds are not drawn; a descendant with `visibility: visible` is drawn. Hidden absolute and fixed boxes are laid out as well (but not drawn), so scripts can measure their content, for example through `offsetHeight`. Borders and form controls of an in-flow hidden box are still drawn. |
| `fill`, `stroke` | `none`, a color, `currentColor`, or `url(...)` with an optional fallback color | Inherited. SVG presentation properties: they take effect on inline `<svg>` content, whose computed values are written into the serialized SVG when it is rasterized, so a stylesheet rule such as `button svg { fill: none; stroke: currentColor }` paints the shapes as outlines (Issue #823). A CSS declaration wins over a presentation attribute of the same name on the same element. On non-SVG elements the values are parsed and inherited but nothing is painted with them. |
| `stroke-width` | length or percentage | Inherited. The stroke width of inline SVG shapes, written into the serialized SVG with the other presentation properties (Issue #823). A percentage is passed through as written. |
| `stroke-linecap` | `butt`, `round`, `square` | Inherited. Written into the serialized inline SVG (Issue #823). |
| `stroke-linejoin` | `miter`, `round`, `bevel`, `miter-clip`, `arcs` | Inherited. Written into the serialized inline SVG (Issue #823). |
| `fill-opacity`, `stroke-opacity` | number or percentage | Inherited. Values are clamped to 0..1. Written into the serialized inline SVG; a paint color's own alpha is used when the matching opacity property is not set (Issue #823). |
| `opacity` | number or percentage | Not inherited. Values are clamped to 0..1. `opacity: 0` hides the box and its descendants but keeps their space and controls. A value between 0 and 1 is group opacity: what the element and its descendants paint is drawn into an offscreen layer that is composited once, so overlapping descendants show through each other as in a browser (PDF uses a transparency group, SVG a `<g opacity>`). An element that paints only one thing gets the opacity multiplied into that thing's alpha instead, which looks the same. Limits: the element does not create a stacking context, so a descendant painted out of tree order (positioned with a `z-index`, or pinned by `position: fixed`/`sticky`) and a group split across pages are composited as separate groups; form controls edited live in the browser window take the opacity in their text color; a color emoji that is the only thing its element paints is not affected. `getComputedStyle().opacity` is not affected. The property is ignored on an element that has a CSS animation, which does not run. |
| `overflow`, `overflow-x`, `overflow-y` | `visible`, `hidden`, `clip`, `scroll`, `auto` | Not inherited. A non-`visible` value clips the box's descendants (including absolutely positioned descendants whose containing block is the box) to its padding box. The axes follow the CSS computed-value adjustment: a `visible` axis next to a `hidden` / `scroll` / `auto` axis computes to `auto` (both axes clip), while a `visible` / `clip` pairing clips only the `clip` axis. A `fixed` or `sticky` subtree rooted inside the box moves in a different frame and is not clipped. `scroll` and `auto` render like `hidden`: no scrollbars are drawn. Only the painting is clipped — the other layout effects of a scroll container (block formatting context, margin collapsing) are not implemented, except that a clipping box with an automatic height does grow to contain floats placed inside it (Issue #832), and `border-radius` does not round the clip. |
| `position` | `static`, `relative`, `absolute`, `fixed`, `sticky` | Not inherited. `static` is normal flow. `relative` keeps the box in flow and shifts only its drawing by the insets (`left` wins over `right`, `top` over `bottom`; a percentage `top` / `bottom` resolves against the containing block's height when that height is definite — an explicit `height`, a flex stretch, or the initial containing block — and to 0 while it is indefinite). `absolute` removes the box from flow — following content closes up — and places it against the padding box of the nearest positioned ancestor, or the page's content box when there is none. `fixed` is the same against the page's content box; in paged output it is repeated on every page at the same page-relative position, and in the viewer it stays pinned to the viewport while scrolling. `sticky` keeps the box in flow at its natural position and, like the other positioned values, makes it the containing block for its positioned descendants; in the viewer it sticks to the `top` (or `bottom`) inset edge of the viewport while its containing block scrolls past, clamped to that block. Pinning applies to block-level boxes; links and form controls inside a pinned subtree follow it, including their hit areas. A pinned element nested inside another pinned subtree does not pin independently: the whole subtree moves rigidly with the outermost one. Horizontal sticking (`left` / `right`) is not applied: the viewer scrolls vertically only and fits the page to the window width. A positioned box is the containing block for its own positioned descendants. Painting follows `z-index` (see the `z-index` row). |
| `appearance` | `none`, `auto`, other keywords | Not inherited. Only `none` has an effect, and only on `checkbox` and `radio` inputs: no native box or circle is drawn, only the element's own `background-color` and explicitly set borders, and the checked state is left to author styling (see "Form controls"). Other values, and other controls, keep the native drawing. |
| `z-index` | integer, `auto` | Not inherited. Applies to positioned boxes and to flex and grid items, which need not be positioned. Painting is ordered in four layers: positioned boxes with a negative `z-index` (ascending, so the most negative paints first) behind in-flow content, in-flow non-positioned content, positioned boxes with `z-index: auto` or `0` in tree order, and positioned boxes with a positive `z-index` in ascending order. The nearest ancestor with an integer `z-index` that is positioned, or is a flex or grid item, governs its whole subtree as a stacking context (a simplified stacking model; no stacking contexts are formed for other reasons). On a `static` box that is not a flex or grid item the value has no effect. |
| `top`, `right`, `bottom`, `left` | length, percentage, `auto` | Not inherited. The insets of a positioned box. For `absolute` / `fixed`, `left` / `right` percentages refer to the containing block's width and `top` / `bottom` to its height. With both `left` and `right` set and an auto `width`, the box stretches between them; with one inset set, an auto width shrinks to fit the content; with both insets of an axis auto, the box takes the position it would have had in flow on that axis (for a child of a flex container, the position it would have had as the container's sole flex item, following `justify-content` and `align-items` / `align-self`). With both `top` and `bottom` set and an auto `height`, the box stretches between them, as it does horizontally. An explicit `height` applies to positioned boxes (growing to fit taller content). An absolutely positioned box nested inside inline elements is likewise taken out of flow; its static position is approximated by the origin of the inline run containing it. When the nearest positioned ancestor is an inline-level box, that box is the containing block, approximated by the union of its in-flow fragments (its padding and border are not included); an inline ancestor with no in-flow fragments collapses the containing block to a point at the run origin. |
| `inset` | 1–4 lengths / percentages / `auto` | Shorthand for `top`, `right`, `bottom`, `left`, expanded as for `margin`. Not inherited. |
| `flex-direction` | `row`, `row-reverse`, `column`, `column-reverse` | On a flex container. Not inherited. In the column direction, items stack at their natural heights. |
| `flex-wrap` | `nowrap`, `wrap`, `wrap-reverse` | On a flex container. Not inherited. |
| `flex-flow` | a direction and/or a wrap value | Shorthand for `flex-direction` and `flex-wrap`. Not inherited. |
| `flex` | `none`, `auto`, `initial`, or grow/shrink numbers and a basis | Shorthand for `flex-grow`, `flex-shrink` and `flex-basis`. A lone number sets the grow factor with basis `0%`. Not inherited. |
| `flex-grow`, `flex-shrink` | number | Free space is distributed in proportion to `flex-grow`; a deficit is taken in proportion to `flex-shrink` × basis, and no item shrinks below its min-content size (its min-content width in a row; in a column with a definite container height, its min-content height). Not inherited. |
| `flex-basis` | length, `auto`, `content` | The item's base size before flexing; `auto` uses the `width` or the content. Not inherited. |
| `justify-content` | `flex-start`, `flex-end`, `center`, `space-between`, `space-around`, `space-evenly` | `start`/`left` read as `flex-start`, `end`/`right` as `flex-end`. Row direction only; auto margins absorb free space first. Not inherited. |
| `align-items`, `align-self` | `stretch`, `flex-start`, `flex-end`, `center`, `baseline` | `baseline` reads as `flex-start`. `align-self: auto` uses the container's `align-items`. Not inherited. |
| `gap`, `row-gap`, `column-gap` | length, `normal` | Spacing between flex items and flex lines, or between grid rows and columns. A percentage grid row gap uses the definite content height and otherwise resolves to zero. Not inherited. |
| `font-size` | length, or `xx-small` `x-small` `small` `medium` `large` `x-large` `xx-large` `smaller` `larger` | Keywords: 9, 10, 13, 16, 18, 24, 32px; `smaller` = 0.8333em, `larger` = 1.2em. A unitless number or negative value is ignored. Inherited. |
| `font-weight` | `bold`, `bolder`, `normal`, `lighter`, number | `bold`/`bolder` = 700, `normal`/`lighter` = 400. A number of 700 or more is drawn bold, otherwise regular. Inherited. |
| `font-style` | `normal`, `italic`, `oblique` | Inherited. `oblique` uses the same face as `italic`. |
| `font-family` | comma-separated family names | Quotes (`'` or `"`) and surrounding whitespace are stripped from each name. Names are tried in order against document `@font-face` names or the family names of installed fonts (case-insensitive, name table only, not file names); the first match is used, in its bold, italic or bold italic face as the text requires (a style the family lacks falls back to its regular or bold face). The generic name `monospace` resolves the way a web browser's fixed-font default does, by OS and UI locale: MS Gothic on Japanese Windows, Courier New on English Windows, Osaka-Mono on Japanese macOS, Courier on English macOS, and on Linux the usual fontconfig choices (Noto Sans Mono CJK JP for Japanese; DejaVu Sans Mono or Liberation Mono otherwise). The locale is read from LC_ALL, LC_CTYPE, then LANG; when it cannot be determined, the Japanese and Western candidates for the OS are both tried. If none of those browser defaults is installed, any installed family whose name contains "Mono" is used (Japanese-capable ones preferred), and with no monospace font at all, the base font is used. Whatever font is resolved, a character it has no glyph for is drawn per character with the base font (same weight) when the base font has one, so Japanese text in `<pre>` or `<code>` still shows when the monospace font has no Japanese glyphs, and Japanese text in italic falls back the same way when the italic face has no Japanese glyphs; characters neither font covers are not drawn. The other generic names (`serif`, `sans-serif`, `cursive`, `fantasy`, `system-ui`, `ui-serif`, `ui-sans-serif`, `ui-monospace`, `ui-rounded`) are skipped. When none of the named families is installed, well-known Latin family names are substituted the way fontconfig and browsers do (for example Arial and Verdana to Liberation Sans, Times New Roman to Liberation Serif, Courier New to Liberation Mono); the substitutes are tried in order, and only then is the base font used. With no match, the base font is used. Inherited. |
| `color` | color | Inherited. Also the default border color. |
| `background-color` | color, `transparent`, `none` | Drawn on blocks, tables, rows (`tr`) and cells, and on table columns (`colgroup` and `col`, painted under the rows and cells in that order). Also drawn behind inline elements, per line. `transparent` and `none` clear it (`none` is an engine extension). A value that is not exactly one color (such as `red blue`) is invalid as a whole and the declaration is dropped. A background image is painted over this color. |
| `background-image` | `url(...)`, `linear-gradient(...)`, `radial-gradient(...)`, `conic-gradient(...)`, the `repeating-` forms, `none` | One image or one gradient. A `radial-gradient()` takes an optional `circle` or `ellipse` (default `ellipse`), a size (`closest-side`, `farthest-side`, `closest-corner`, `farthest-corner`; default `farthest-corner`; one length for a circle radius, two for an ellipse's radii, which may be percentages of the area) and `at <position>` (default `center`), then color stops. A `conic-gradient()` takes an optional `from <angle>` and `at <position>`, then color stops positioned by angle or percentage (of the full turn). `repeating-linear-gradient()`, `repeating-radial-gradient()` and `repeating-conic-gradient()` repeat the stops over the span from the first stop to the last. Color hints (a lone percentage between stops), double-position stops and the `transparent` keyword as a stop color (write `rgba(r, g, b, 0)`) are rejected. The rest of this row applies to all gradient kinds: they ignore `background-size`, `background-position` and `background-repeat` and fill the background-origin box (the padding box by default). A `linear-gradient()` takes an optional direction (an angle in `deg`, `grad`, `rad` or `turn`, a bare `0`, `to top` / `to right` / `to bottom` / `to left`, or a corner such as `to top right`; the default is `to bottom`) and two or more color stops, each a color with an optional position (a percentage or a length). Stops without a position are spaced evenly between their positioned neighbours (the first defaults to 0%, the last to 100%), and a stop that lies before the previous one is moved up to it. A stop with two positions, or any malformed argument, rejects the whole gradient. `background-size`, `background-position` and `background-repeat` do not apply to a gradient: it always fills the whole background-origin box and is clipped to the background-clip box (rounded when the box has a radius). A gradient and a `url(...)` exclude each other (the last one set wins). The rest of this row describes images: one image. PNG, JPEG, GIF and SVG (rasterized), loaded like `<img>` (including `data:` URIs; `BaseDir` / `AllowExternalFiles`; no remote fetch). The same URL is read once per document during layout, including when a repeated `thead` paints it on every page, and once more when the pages are drawn. Painted on blocks, tables, rows, cells and iframes, over the background color. A `url(...)` image is not painted on inline elements; a gradient is painted on inline elements too, over the text run's box instead of the padding box. `none` clears it. |
| `background-repeat` | `repeat`, `no-repeat`, `repeat-x`, `repeat-y`, or two of `repeat` / `no-repeat` | Initial value `repeat`. `space` and `round` are rejected. |
| `background-position` | one or two of `left` `right` `top` `bottom` `center` and lengths / percentages | Initial `0% 0%` (top left of the padding box). A single value sets the other axis to `center`. A percentage lines that point of the image up with the same point of the padding box. Keywords may be in either order (`top left`). The edge-offset form (`right 10px bottom 20px`, and `top 10px` as an inset) is rejected. |
| `background-clip` | `border-box`, `padding-box`, `content-box` | Initial value `border-box`. The box the background color fill and the background image / gradient are clipped to; corner radii shrink by the inset. `text` is not supported and is rejected. Not inherited. |
| `background-origin` | `border-box`, `padding-box`, `content-box` | Initial value `padding-box`. The box a background image or gradient is positioned and sized against. Not inherited. |
| `background-size` | `auto`, `cover`, `contain`, or one or two of a length / `auto` | Initial `auto` is the image's pixel size × 0.75, the same scale as `<img>`. `cover` and `contain` keep the aspect ratio against the padding box. One length sets the width and the height follows the aspect ratio; `auto` on one axis does the same. Percentages refer to the padding box. A negative length is rejected. |
| `box-shadow` | `none`, or a comma-separated list of shadows: `[inset] <x> <y> [blur] [spread] [color]` in any order for `inset` and the color | Painted behind the element's background on block-level, flex and table boxes, and on replaced elements (images), including in inline flow. An outset shadow is the border box expanded by the spread and offset; a blur is approximated with three translucent layers. An inset shadow is approximated by a rounded stroke inside the border box, without blur feathering. A shadow on a non-replaced inline element is not painted. |
| `background` | shorthand | Resets the color, image, repeat, position and size, then applies one layer. `url(...)` or a gradient function (`linear-gradient(...)`, `radial-gradient(...)`, `conic-gradient(...)`, or a `repeating-` form) is the image (not both). A `/` separates position and size (`center / cover` or `center/cover`). `transparent` and `none` leave the color clear; `none` also leaves the image clear. A comma-separated list is not supported (`-warn` reports the value); when one is written, only the first layer is used. `scroll`, `fixed` and `local` are ignored: painting is always `scroll`. A box keyword (`border-box`, `padding-box`, `content-box`) sets `background-origin` and `background-clip`: one keyword sets both, two set the origin then the clip, and three or more invalidate the value. |
| `mask-image` | `url(...)`, `none` | Only the icon pattern is supported: on an element whose only background paint is a `background-color` (no `background-image`, no gradient), the color is painted through the mask image's alpha channel, tinted with that color — the pattern icon systems such as Wikimedia Codex use. The `-webkit-mask-image` spelling is accepted as an alias. One layer only: a comma-separated list or a gradient leaves the declaration unsupported and the element keeps its ordinary painting. The mask is sized and positioned against the border box. If the mask image cannot be loaded, nothing is painted for the color (a solid fill is not used as a fallback). Masking of the element's content, `mask-mode`, `mask-origin`, `mask-clip` and luminance masks are not supported. |
| `mask-repeat` | `repeat`, `no-repeat`, `repeat-x`, `repeat-y`, or two of `repeat` / `no-repeat` | Initial value `repeat`. `space` and `round` are rejected. The `-webkit-` spelling is an alias. |
| `mask-position` | one or two of `left` `right` `top` `bottom` `center` and lengths / percentages | Initial `0% 0%` (top left of the border box). Rules match `background-position`, resolved against the border box. The `-webkit-` spelling is an alias. |
| `mask-size` | `auto`, `cover`, `contain`, or one or two of a length / `auto` | Initial `auto` is the image's pixel size × 0.75. Rules match `background-size`, resolved against the border box. The `-webkit-` spelling is an alias. |
| `mask` | shorthand | Resets the mask image, repeat, position and size, then applies one layer (`url(...)`, repeat, position, and size after a `/`). |
| `text-align` | `left`, `right`, `center` | `justify` and `start` become `left`; `end` becomes `right`. Inherited. Also centers a table narrower than its container. |
| `text-decoration`, `text-decoration-line` | `none`, or a combination of `underline` and `line-through` | `overline` is ignored. Inherited. |
| `text-indent` | length, percentage | Inherited. Shifts the first line of a block's inline content by the given amount (a percentage refers to the containing block width; a negative value moves the line to the left). The `each-line` and `hanging` keywords are ignored. Combined with `overflow: hidden` this supports the classic image-replacement technique of hiding link text with a large negative indent (Issue #832). |
| `transform` | `none`, or a list of translate functions | Not inherited. Only the translate functions `translate()`, `translateX()`, `translateY()` and `translate3d()` (the z component is ignored) are supported, and only when the whole list consists of them: the box's drawing (and its geometry) shifts by the translation, like a relative offset, without affecting flow. Percentages refer to the box's own border box. Two translations on the same axis (whose lengths could not be added across units) make the value unsupported. The shift applies to block-level, flex-item and positioned boxes; an inline-level replaced element is not shifted. A list containing any other function (`rotate`, `scale`, `matrix`, …) is ignored as a whole, as are `transform-origin` and the individual `translate` / `rotate` / `scale` properties (Issue #832). |
| `font` | `[style] [weight] [variant] [stretch] size[/line-height] family` | Shorthand for `font-style`, `font-weight`, `font-size`, `line-height` and `font-family`. `size` and `family` are required; `size` and `line-height` are read like the individual properties, and the family list may contain quoted names. Before the size, `italic`/`oblique`, `bold`/`bolder`/`lighter` or a number (1–1000) and `normal` are accepted; `font-variant` words (`small-caps`, ...) and `font-stretch` words (`condensed`, `expanded`, ...) are accepted and ignored. Sub-properties that are omitted are reset to their initial values (`normal`, weight 400, `line-height: normal`). An invalid value, or a system font name (`caption`, `menu`, ...), ignores the whole declaration. |
| `line-height` | `normal`, number, length | A number is a multiplier of the font size; a length (including `%`) is absolute. `normal` uses the font's line metrics, as browsers do: the OS/2 typo metrics for fonts that set USE_TYPO_METRICS, otherwise the hhea ascender, descender and lineGap (the gap is split evenly above and below). Inherited. |
| `vertical-align` | `baseline`, `sub`, `super`, `text-top`, `text-bottom`, `middle`, `top`, `bottom`, length, `%` | Inline elements, images and controls. A length raises (negative lowers) the box; `%` is relative to the element's own `line-height`. `sub` / `super` shift by 0.2 / 0.35 of the font size. `middle`, `text-top` and `text-bottom` are relative to the parent's font (`middle` approximates the x-height as half the parent font size). `top` / `bottom` align the box to the line box edge (approximation: the box is first counted like an ordinary one when sizing the line). Not inherited. Not applied to table cells. |
| `margin` | 1–4 lengths, `auto` | On a block in normal flow, auto left and right margins center a box narrower than its container (a `width` or `max-width`), and an auto left margin alone pushes it to the right; otherwise `auto` is treated as 0. In flex layout, auto margins absorb free space. Negative values allowed. |
| `margin-top`, `margin-right`, `margin-bottom`, `margin-left` | length, `auto` | Longhands of `margin`. |
| `padding` | 1–4 lengths | Negative values are treated as 0. |
| `padding-top`, `padding-right`, `padding-bottom`, `padding-left` | length | Longhands of `padding`. |
| `width` | length, `auto`, `max-content`, `min-content`, `fit-content` | The content width of a block (the border-box width with `box-sizing: border-box`); for a table it includes the table's padding and border. Percentages refer to the containing block width. On a block, `max-content` and `min-content` size the box to its content's max-content or min-content width, and `fit-content` uses the available width clamped between the two, still limited by `min-width` and `max-width`. |
| `min-width`, `max-width` | length, percentage; `auto` (min) / `none` (max) | Not inherited. Clamp the used width of blocks, floats, positioned boxes, grid items and flex items (`min-width` wins over `max-width`). On a flex item an explicit `min-width` replaces the min-content width as the shrink floor, so `min-width: 0` lets the item shrink below its content. A flex item that is a scroll container (`overflow-x: hidden`, `scroll` or `auto`) has an automatic minimum size of zero, so it can also shrink below its content, which is clipped or scrolled. Also clamp images and form controls; an image whose height is not set by CSS keeps its aspect ratio. Not applied to tables. |
| `min-height`, `max-height` | length, percentage; `auto` (min) / `none` (max) | Not inherited. Clamp the used height of blocks and flex containers, whether the height comes from `height` or from the content (`min-height` wins over `max-height`); positioned boxes and flex items share the same block layout path, so the clamp applies to them as well. A percentage resolves against the containing block's height only when that is definite; otherwise it is ignored. Also clamp images and form controls; an image whose width is not set by CSS keeps its aspect ratio. Not applied to table cells. |
| `box-sizing` | `content-box`, `border-box` | Not inherited. With `border-box`, `width`, `min-width` and `max-width` give the border-box width, and `height` and `flex-basis` give the border-box height and main size, of blocks, floats, positioned boxes and flex and grid items. |
| `aspect-ratio` | `auto`, `<ratio>`, `auto <ratio>`; each side of a ratio may also be a `calc()`, `min()` or `max()` expression that evaluates to a bare number (for example `calc(146 * 3) / calc(96 * 4)`) | Not inherited. Sets a preferred width/height ratio (`W / H` or a single positive number) on block boxes. When `height` is `auto` (including a percentage height that cannot resolve against an indefinite containing block), derives the height from the width (and exposes it as a definite height for percentage-height children); when `width` is `auto` and `height` is definite, derives the width from the height. Applies to the border box with `box-sizing: border-box`, and to the content box otherwise. Ignored when both `width` and `height` are specified. |
| Logical properties | `margin-inline` / `-block` (`-start` / `-end`), `padding-inline` / `-block` (...), `inset-inline` / `-block` (...), `border-inline` / `-block` (and their `-start` / `-end`, `-width`, `-style`, `-color` forms), `border-start-start-radius` etc., `inline-size`, `block-size`, `min-inline-size`, `max-inline-size`, `min-block-size`, `max-block-size` | Mapped to the physical properties for horizontal left-to-right text: inline start = left, inline end = right, block start = top, block end = bottom. A two-sided form takes one value (both sides) or two (start, end). |
| `height` | length, percentage, `auto` | On `img`, the image height (see Images): alone, the width follows the aspect ratio; with `width`, both are used. On `iframe`, the box height. On a table cell, a minimum row height (border box). On a positioned box (`absolute` / `fixed`), the box height, and a percentage resolves against the containing block's height. On a regular block, the content-box height: taller content overflows without growing the box. A percentage resolves against the containing block's content height when that height is definite (a specified height, a percentage itself resolved against a definite height, or an imposed height such as a flex stretch); with an indefinite containing block height it is ignored, as it is on other elements without a definite containing block. |
| `border` | width, style and color in any order | Sets all four sides. Missing width = `medium` (3px); missing color = the element's `color`; missing style = `none`, so **`border: 1px red` draws nothing**. |
| `border-top`, `border-right`, `border-bottom`, `border-left` | same as `border` | One side. |
| `border-width` | 1–4 of `thin` (1px), `medium` (3px), `thick` (5px), length | |
| `border-style` | 1–4 of `none`, `hidden`, `solid`, `dashed`, `dotted`, `double`, `groove`, `ridge`, `inset`, `outset` | `hidden` = `none`; `groove`, `ridge`, `inset`, `outset` are drawn as `solid`. If any value is invalid the whole declaration is ignored. |
| `border-color` | 1–4 colors | If any value is invalid the whole declaration is ignored. |
| `border-top-width`, `border-right-width`, `border-bottom-width`, `border-left-width` | width | Per-side longhands of `border-width`. |
| `border-top-style`, ... `border-left-style` | style | Per-side longhands of `border-style`. |
| `border-top-color`, ... `border-left-color` | color | Per-side longhands of `border-color`. |
| `border-radius` | 1–4 lengths, optionally `/` and 1–4 more | Horizontal radii, then vertical radii after `/` (default: same as horizontal). Order: top-left, top-right, bottom-right, bottom-left. Negative values are ignored. Percentages refer to the box width (X) and height (Y). |
| `border-top-left-radius`, `border-top-right-radius`, `border-bottom-right-radius`, `border-bottom-left-radius` | length [length] | Per-corner longhands of `border-radius`. |
| `page` | `auto` or a page name | Selects the print page type. See "Page box (`@page`)". |
| `page-break-before`, `break-before` | `always`, `page`, `left`, `right`, `auto`, `avoid` | The first four force a page break before the element. `left` and `right` are the same as `always` (they do not select a left or right page). `auto` and `avoid` cancel it. Other values are ignored. Not inherited. See section 9. |
| `page-break-after`, `break-after` | `always`, `page`, `left`, `right`, `auto`, `avoid` | The first four force a page break after the element. `left` and `right` are the same as `always`. `avoid` keeps the end of the element with the following content when the two fit on one page. `auto` cancels a forced break and that keeping. Other values are ignored. Not inherited. See section 9. |
| `page-break-inside`, `break-inside` | `auto`, `avoid` | `avoid` moves the box to the next page when it fits in one page's usable height but not in the space left on the current page. A taller box may split. `auto` cancels it. Other values are ignored. Not inherited. See section 9. |
| `list-style-type` | `none`, `disc`, `circle`, `square`, `decimal`, `decimal-leading-zero`, `lower-alpha`, `lower-latin`, `upper-alpha`, `upper-latin`, `lower-roman`, `upper-roman`, `lower-greek`, `cjk-decimal`, `hiragana`, `katakana`, `hiragana-iroha`, `katakana-iroha`, `japanese-informal`, `japanese-formal`, or a `<string>` | Inherited. Initial: `disc`. See section 9. |
| `list-style-position` | `outside`, `inside` | Inherited. Initial: `outside`. |
| `list-style-image` | `none`, `url(...)` | Inherited. Initial: `none`. Draws the image as the marker; falls back to `list-style-type` if the image cannot be loaded. |
| `list-style` | `none` or any combination of `list-style-type`, `list-style-position`, `list-style-image` | Shorthand; omitted longhands reset to their initial values. If any token is invalid the whole declaration is ignored. |

**Shorthand and longhand.** Shorthands that take 1–4 values (`margin`, `padding`, `border-width`, `border-style`, `border-color`) expand in the order top, right, bottom, left: one value for all sides; two = top/bottom, left/right; three = top, left/right, bottom. `border` sets width, style and color of all sides, overriding earlier longhands; a later longhand overrides one aspect of one side. `border-radius` expands in the order top-left, top-right, bottom-right, bottom-left in the same way.

**Border and radius drawing.** Each side is drawn as a line, centered in its border width. With a radius, a uniform border (same width and color on all four sides, all `solid`) is drawn as one rounded outline. If widths, colors or styles differ, or any side is `dashed`, `dotted` or `double`, the four straight lines are drawn and the radii only shape the background. `double` is drawn as two lines of one third of the width. Radii are scaled down when they do not fit the box. The background image is clipped to that same rounded border box, on top of the color. A box that is split across pages clips each fragment the same way the color fill does. Table cells do not support `border-radius`, so a cell image is clipped to the cell rectangle.

Browser font family assignments can be configured in a user settings file. See [browser font configuration](faq-fonts.md#configure-browser-fonts).

## 8. Built-in (UA) defaults

| Selector | Default |
|---|---|
| `head`, `style`, `script`, `title`, `meta`, `link`, `noscript`, `template`, `object`, `embed` | `display: none` |
| `dialog` (without `open`) | `display: none` |
| `dialog` (with `open`) | `display: block` |
| `iframe` | `display: block` |
| `body`, `div`, `p`, `h1`–`h6`, `blockquote`, `pre`, `center`, `section`, `article`, `header`, `footer`, `address`, `page-break`, `ul`, `ol`, `menu` | `display: block` |
| `li` | `display: list-item` |
| `table` | `display: table` |
| `thead`, `tbody`, `tfoot` | `display: table-row-group` |
| `tr` | `display: table-row` |
| `td`, `th` | `display: table-cell` |
| `caption` | `display: table-caption` (above the table) |
| `body` | `margin: 8px` |
| `hr` | `display: block; margin: 0.5em auto; border: 1px inset #808080` |
| `p`, `blockquote` | `margin: 1em 0` |
| `h1` | `font-size: 2em`, bold, `margin: 0.67em 0` |
| `h2` | `font-size: 1.5em`, bold, `margin: 0.83em 0` |
| `h3` | `font-size: 1.17em`, bold, `margin: 1em 0` |
| `h4` | bold (1em), `margin: 1.33em 0` |
| `h5` | `font-size: 0.83em`, bold, `margin: 1.67em 0` |
| `h6` | `font-size: 0.67em`, bold, `margin: 2.33em 0` |
| `h1`–`h6` | `page-break-after: avoid`, `page-break-inside: avoid` |
| `ul`, `ol`, `menu` | `margin: 1em 0`, `padding-left: 40px` |
| `:is(ul, ol, menu) :is(ul, ol, menu)` | `margin: 0` |
| `ul`, `menu` | `list-style-type: disc` |
| `ol` | `list-style-type: decimal` |
| `:is(ul, ol, menu) :is(ul, menu)` | `list-style-type: circle` |
| `:is(ul, ol, menu) :is(ul, ol, menu) :is(ul, menu)` | `list-style-type: square` |
| `b`, `strong` | bold |
| `u`, `ins` | underline |
| `a` | `color: blue`, underline |
| `center` | `text-align: center` |
| `th` | bold, `text-align: center` |
| `td`, `th` | `padding: 1px` |
| `page-break` | `page-break-after: always` |
| `code`, `kbd`, `samp`, `tt` | `font-family: monospace`, `background-color: #f0f0f0` |
| `i`, `em`, `cite`, `dfn`, `var`, `address` | `font-style: italic` |
| `pre` | `font-family: monospace` |

The initial font size is 16px (12pt). The UA stylesheet lays out `main`, `nav`, `aside`, `search`, `hgroup`, `dl`, `dt`, `dd`, `figure`, `figcaption`, `form`, `fieldset`, and `legend` as blocks. The `dd` element is indented by 40px, and `dl` and `figure` have default margins. A `fieldset` has a border, and its first `legend` child straddles the top border — the border leaves a gap behind the legend's text and the remaining content starts below the legend (a rounded border keeps the line unbroken behind the legend). `details` and `summary` are blocks too: the children of a `details` other than its first `summary` are hidden unless it has the `open` attribute (a `details` without a `summary` child gets a synthesized `summary` with a default label — "Details", or "詳細" in a Japanese locale — which toggles it on click like a regular `summary`), and a `summary` has 1em of left padding holding a disclosure marker (a right-pointing arrow when closed, a down-pointing one when open); in the browser, clicking the `summary` toggles `open` and fires the `toggle` event, except when the click lands on a label, link, or control inside the `summary`, which takes precedence. A `label` activates its labeled control: the element named by its `for` attribute (a present `for`, even an empty one, never falls back to a wrapped control), or its first labelable descendant when it has no `for`. A shadow root attached with `attachShadow()` is rendered in place of its host's children, and a `slot` in it projects the host's light children (named slots take children with a matching `slot` attribute; the default slot takes the remaining elements and text; a `slot` with nothing assigned renders its own children as fallback); projected nodes keep the styles computed in the light DOM. Shadow-scoped `<style>`, `:host` and `::slotted()` are not supported. And a `dialog` is shown as a bordered block only when it has `open`. A dialog opened with `showModal()` is positioned `fixed` with all insets `0` and `auto` margins, so it is centered in the viewport (an author can override any of these) and takes no space in the flow; a `::backdrop` covering the viewport is drawn behind it. In the browser, Esc closes the topmost modal dialog (a `cancel` event fires first, and `preventDefault()` keeps the dialog open).

## 9. Layout behavior notes

**Blocks.** `width` sets the content width; padding and border are added outside it. Vertical margins collapse between adjacent block siblings (the larger one wins); a last child's bottom margin also collapses through an auto-height parent that has no bottom padding or border (the first child's top margin does not), and negative margins do not collapse. `height`, `min-*` and `max-*` do not exist (except that `height` works on an `iframe` box, as a minimum row height on a table cell, and as the size of an `img`), so a block's height always follows the content. A block with a background or border that fits on one page is kept on one page.

**Inline content.** Inline elements affect only their text: `color`, `font-size`, `font-weight`, `font-style`, underline and `line-height`. Margin, padding and border on inline elements are ignored, but `background-color` is drawn behind the text run (split per line when it wraps), and a gradient `background-image` is drawn the same way, over the color, with the run's box as its area (Issue #354). A `url(...)` background image is not drawn on inline elements. Whitespace (including newlines, even in `pre`) collapses to single spaces; leading spaces in a line are dropped. `&nbsp;` is kept and does not break. Block-level elements inside inline content start a new line.

**Line breaking and kinsoku (Japanese line-break rules).**
- A line breaks at spaces, and between CJK characters (CJK ideographs and kana, Hangul, CJK compatibility and full-width forms, and U+20000–3FFFF).
- Latin words are not split unless a single word is wider than the line.
- Characters that must not start a line: `、。，．・：；？！ー〜）〕］｝」』】〉》` and small kana (`ゃゅょぁぃぅぇぉっャュョァィゥェォッ`), `ゝゞ々`, and `, . : ; ? ! ) ] }`. Up to two of them may hang past the end of the previous line; otherwise the break moves earlier.
- Characters that must not end a line: `（〔［｛「『【〈《` and `( [ {`.
- `word-break`, `overflow-wrap`, `white-space` and hyphenation are not supported.

**Lists.** `ul` and `menu` default to `list-style-type: disc`, cycling to `circle` at the second nesting level and `square` at the third and deeper levels; `ol` defaults to `decimal`. `list-style`, `list-style-type`, `list-style-position` (`outside` / `inside`), and `list-style-image` are supported and inherited, as are the HTML attributes `ol[start]`, `ol[reversed]`, `ol[type]`, `ul[type]`, `li[value]`, and `li[type]` (`type` acts as a presentational hint overridden by author CSS). `disc`, `circle`, and `square` are drawn as geometric shapes sized to the font; counter styles and string markers are drawn as text using the item's font size, weight, style, and color; `list-style-image` draws the loaded image and falls back to `list-style-type` if unreadable. `outside` markers sit to the left of the item's content box aligned with the first line; `inside` markers sit inline at the start of the item's content. Empty `<li>` items still draw their marker and reserve one line of height.

**Images.** `img` is inline, with its bottom on the text baseline. The default size is the image's pixel size (the file's, or the decoded `data:` URI's) × 0.75. A CSS or attribute `width` or `height` sets that side, and the other side follows the aspect ratio. When both are set, both are used and the image is stretched to that size unless `object-fit` says otherwise. `object-fit` (`fill`, `contain`, `cover`, `none`, `scale-down`) and `object-position` (the one- and two-value forms, as for `background-position`; the three- and four-value forms are not supported) are supported; an image larger than its box is clipped to the box. Lengths use the same units as other lengths (`px`, `em`, `rem`, `pt`, `mm`, `cm`, `in`; a percentage `width` is relative to the containing block). A percentage `height`, and a non-positive length, are ignored. CSS overrides the attribute. Images over 8192 pixels on a side or 33 million pixels, and unreadable, invalid or unsupported images (including SVG), are skipped silently (no placeholder, no `alt` text).

**Form controls.** `input`, `select`, `textarea` and `button` are drawn statically as inline replaced elements, with their bottom on the text baseline, using only fills, lines and text. They cannot be operated, and `form` submission is not performed. `input` types `text`, `search`, `password`, `email`, `url`, `tel`, `number` (and any unknown type) draw a text field; `checkbox` and `radio` draw a 10pt × 10pt box or circle, filled in when `checked` (with `appearance: none` they draw no native box or circle at all — only the element's own `background-color` and explicitly set borders — and the checked state is left to author styling); `submit`, `reset`, `button` and `image` draw a button, and so does the `button` element; `type="hidden"` draws nothing. Default sizes follow the font: a text field or button is one line height + 6pt tall, and a text field is `size` (default 20) × the width of "0" + 8pt wide; a button is its label width + 16pt wide, where the label is `value` (default "Submit" for `submit`, "Reset" for `reset`), `alt` for `image`, or the text of a `button` element; a `select` is the width of its selected `option` (the `selected` one, else the first) + 24pt wide, with three short bars at the right standing in for a down arrow; a `textarea` is `cols` (default 20) × the width of "0" + 8pt wide and `rows` (default 2) × the line height + 6pt tall, showing its text up to `rows` lines; a `textarea` breaks lines only at newlines, and a long line is cut rather than wrapped. A `password` value is drawn as "•" characters. Text that does not fit is cut. An `input` type without its own drawing (such as `date`, `file` or `color`) is drawn as a text field. When the value is empty, the `placeholder` is shown in gray (a `password` placeholder is shown as plain text). A CSS `width` or `height` overrides the default size, like `img`. A `progress` draws a bar 120pt × 12pt by default whose filled portion is `value` / `max` (`max` defaults to 1), and a lighter partial bar when `value` is absent. A `meter` draws a gauge 120pt × 12pt filled in proportion to `value` between `min` and `max`, in green, yellow or red depending on which region of `low`, `high` and `optimum` the value falls in. An `input type="range"` draws a slider 160pt × 16pt by default with no frame, so the element's background shows through: a 4pt-high track in light gray, filled in blue up to the thumb, and a white circular thumb with a gray outline whose diameter is the smaller of the height and 14pt (nothing is drawn when the height is under 4pt). `min` (default 0), `max` (default 100, raised to `min` when smaller) and `step` (default 1; `any` turns snapping off; an invalid or non-positive value means 1) define the range, and the thumb position follows `value` (default: the midpoint), clamped to the range and snapped to the step. In the viewer, pressing or dragging on the slider sets the value; an `input` event fires at each change, and a `change` event fires when the gesture ends with a value different from the one at the start (so a plain click that moves the thumb fires both). With scripting enabled, a range input has `value` (a string; setting it sanitizes the value and fires no event), `valueAsNumber`, `min`, `max`, `step` (the attribute strings, `""` when absent), and `stepUp(n)` / `stepDown(n)` (default `n` = 1; the effective step is 1 for `step="any"`), which fire `input` then `change` when the value changes. Keyboard operation and vertical sliders are not supported. A `label` is a normal inline element in print output; its click behavior (activating the associated control) is a viewer feature. A form control, `img` or `canvas` that is a flex item is laid out as a flex item in its own right: it is sized by its intrinsic size, `flex-basis` and the flex distribution (for an image without a CSS `height`, a flexed width scales its height by the aspect ratio), drawn as the control or image, and registered as a control, in both the row and column directions; its children are not laid out as separate content. A `button` with in-flow block-level children (a `div`, `display: flex` / `inline-flex` / `grid`, a `table`, ...) is still a control, but it is sized by its content instead of a text label: its width is the children's intrinsic width (shrink-to-fit) and its height is the children's height at that width, each plus the button's padding and border, unless a CSS `width` or `height` is given. The frame (background and border) is drawn as for any button, and the children are laid out as block content inside it, so they get their own box geometry. The button stays inline-level (a row of them in a `white-space: nowrap` strip sits side by side) and is registered as a Control. The content flows from the top of the content box and is not vertically centered when the CSS height exceeds it. A button holding only text, only an SVG icon, or only inline elements is unchanged. A `button` that is a row flex container holding a single SVG or canvas icon together with text draws the icon and the label side by side as a centered pair, separated by the button's `column-gap` when a positive one is set and by 4pt otherwise; an inline icon in any button is drawn as the same pair. In a row flex button the same path is also taken when the icon is the button's only in-flow element child and there is no text: the icon is drawn centered in the button. In other cases a block-level icon takes the block-children path above.

A textarea with `display: block` appears on its own line. In the viewer, `readonly` blocks user edits while scripts can still assign to `value`.

**Background images.** `background-image`, and a `url(...)` in the `background` shorthand, paint one image on blocks, tables, table rows (`tr`), table cells and iframes: the boxes whose `background-color` fills the border box, except inline elements. The image is drawn over the color. It is positioned and sized against the `background-origin` box and clipped to the `background-clip` box (see section 7). Loading matches `<img>` above, including `data:` URIs and the `BaseDir` / `AllowExternalFiles` limits, and uses the same per-URL cache: layout reads each URL once, so a background on a `thead` that repeats on later pages is not read again for each page. Drawing the pages reads that URL once more for the whole document. A missing or unusable image leaves the color, if any, and draws nothing else.

**Linear gradients.** A `linear-gradient()` in `background-image` or the `background` shorthand is drawn on the same boxes as a background image, over the background color. Its geometry follows CSS Images 3: the gradient line passes through the center of the padding box at the given angle, and its length is `width × |sin θ| + height × |cos θ|`, so the corners at the ends of the line take exactly the first and last stop colors. A corner direction such as `to top right` is chosen so that the 50% line runs through the other two corners. Colors are interpolated linearly as non-premultiplied RGBA and held constant before the first and after the last stop. Stop lengths are divided by the gradient line length. In this version the gradient always covers the whole padding box; `background-size`, `background-position` and `background-repeat` are not applied to it. In PDF and PNG output and in the browser, a box split across pages draws one continuous gradient, clipped to each fragment.

**Radial and conic gradients.** They are drawn on the same boxes and share the stop rules above. A radial gradient is centered at its position in the padding box; its stops are distances from the center in radii (a length is divided by the horizontal radius), and the keywords size the shape as in CSS Images 3: for an ellipse the closest and farthest corner sizes keep the aspect ratio of the closest and farthest side sizes. A zero radius (a closest-side shape centered on an edge) paints the last stop color. A conic gradient goes clockwise from the top (offset by `from`) around its center, with stop positions as fractions of the turn. Repeating forms wrap the position over the span of the stops. Colors are interpolated as for linear gradients (non-premultiplied RGBA), so a fade to a transparent color shows the transparent color's own RGB along the way.

**Tables.**
- Cells are placed left to right; `colspan` and `rowspan` span columns and rows. Cells overlapping columns occupied by earlier rows shift right. A table of more than 10000 columns, or a document whose layout work exceeds a fixed budget (for example deeply nested tables), makes the conversion fail.
- Column widths: a cell `width` (including the attribute) fixes its column (content width plus padding and border); `%` widths are used when the table has a `width`, or when an auto-width table has to shrink. Other columns get their max-content width; surplus space is shared equally, and when space is short columns shrink toward their min-content width. Spanning cells only widen columns that are too narrow.
- A table without `width` is as wide as its content, up to the available width. With a `width`, if every column has a fixed width they are scaled to fill it.
- Cell content is vertically centered in the full span. Row height starts at the tallest single-row cell; when a spanning cell needs more height, its last row grows. A cell `height` (absolute lengths; a percentage is ignored) is a border-box minimum for its rows: taller content still wins.
- Each cell draws its own borders; there is no `border-collapse` or `border-spacing`, so adjacent cell borders do not merge.
- A table is centered when its `text-align` (inherited) is `center` and it is narrower than its container. `margin: auto` does not center it.

- Rows connected by `rowspan` form an indivisible block. The first `thead` repeats on continuation pages by default, unless the heading and next block cannot fit together on a page.

**Page breaks.**
- Lines of text (inline images sit inside lines) and table rows and `rowspan` blocks are never split across pages. A line, row, or `rowspan` block taller than a page is not split either, and the overflow is not drawn. A bordered or filled box, and a box with `page-break-inside: avoid`, stay on one page when the border box fits in the usable page height. A taller box is split between its lines or rows.
- `page-break-before` / `break-before` forces a new page before a block, a table, or an iframe. `always`, `page`, `left`, and `right` all force the break (`left` and `right` do not select a left or right page). `auto` and `avoid` cancel it. It is ignored inside table cells and on inline elements and table rows.
- `page-break-after` / `break-after`: `always`, `page`, `left`, and `right` force a new page after a block, a table, or an iframe (`left` and `right` do not select a left or right page). `avoid` keeps the end of that element with the following content when the two fit together on one page; if they do not, the break is allowed. `auto` cancels both. The same cell, inline, and table-row restrictions apply. Headings `h1`–`h6` default to `page-break-after: avoid` and `page-break-inside: avoid` (section 8), so a heading that fits on one page moves with the following content instead of sitting alone at the bottom of a page. `page-break-after: auto` on the heading cancels that.
- `page-break-inside` / `break-inside: avoid` keeps a block or a table whole when its border box fits in one page's usable height but not in the space left on the current page: the box moves to the next page. A box taller than that usable height is split where it stands, so it does not leave a blank page or get pushed forever. `auto` cancels it. Ignored inside table cells and on inline elements and table rows. An outer avoid box that itself fits on one page is kept whole, including its children. When the outer box is taller than a page, an inner avoid box that fits is still kept whole.
- `<page-break>` is a dedicated element for a forced page break: the content after it starts on the next page. It is built on `page-break-after: always` (section 8), so the same restrictions apply. The parser would nest what follows an unclosed `<page-break>` inside it, so the children are moved to just after the element, keeping their order; `<p>a</p><page-break><p>b</p>` therefore puts `b` on the next page. A `<page-break>` at the start or end of the document, or several in a row, does not create blank pages. A `<page-break>` placed inside an inline element does not break the page.
- A page that would contain no text or images is dropped, so a blank page cannot be produced.
- `widows` and `orphans` are not supported. `page-break-after: avoid` avoids a break after the element; it does not keep the whole of the following block together.

**Text.** Base regular and bold faces are selected from Japanese-capable fonts or specified with `FontFile` / `FontFileBold`. Italic and bold italic are searched in the base regular family, or specified with `FontFileItalic` / `FontFileBoldItalic` (CLI: `-font-italic` / `-font-bold-italic`). Setting `FontFile` disables automatic italic discovery. A matching named family uses its own faces. Missing italic falls back to regular; missing bold italic falls back to bold, then regular. `-verbose` reports the requested italic or bold italic and the actual path. The index scans `FontDirs` (standard directories if empty); one face represents each `.ttc`. Synthetic italic is not supported.

**Headers and footers.** A nonempty `Options.Header` / `Options.Footer` template (CLI: `-header` / `-footer`) is drawn on every page, centered on one line in the regular base face, 9pt, #444. Newlines and tabs become spaces; text wider than the area inside the left and right margins is truncated with `…`. Unknown placeholders are left unchanged.

| Placeholder | Value |
|---|---|
| `{page}` | Page number, starting at 1 |
| `{pages}` | Total pages after empty pages are removed |
| `{title}` | HTML `<title>` text, or empty if absent. For Markdown conversion, the first `<h1>` text |
| `{date}` | Local conversion date (YYYY-MM-DD) |
| `{file}` | Input file basename |

`ConvertFile` / `ConvertMarkdownFile` set the input basename when `Options.FileName` is empty. For in-memory inputs such as `Convert` / `ConvertPNG`, set `Options.FileName` explicitly; the CLI leaves it empty for `-e`. On each enabled side, a margin under 24pt is increased to 24pt for the body; a margin of at least 24pt is unchanged. Text is vertically centered in the entire margin on that side; the margin on an empty side is unchanged. `-scale` / `Options.Scale` does not affect the text size or position.

## 10. Not supported

- Fonts and text: `letter-spacing`, `word-spacing`, `text-transform`, `white-space`, `text-shadow`, `overline`, `justify` alignment, `widows`, `orphans`.
- Box: `height` (except on `iframe`, on `img`, and as a minimum row height on a table cell), `outline`, `clip-path` shapes other than empty ones, vertical writing modes and right-to-left logical properties.
- Layout: explicit grid placement and track sizing beyond the property table, multi-column, `inline-block` behavior, and scroll pinning of `position: sticky` / `fixed` in the viewer. Flexbox is supported (see the property table) except `order`, `align-content`, wrapping in the column direction, and true baseline alignment.
- Tables: `border-collapse`, `border-spacing`, `cellspacing`/`cellpadding`, `vertical-align` in cells, `table-layout`, `border-radius` on cells.
- Lists: `list-style`, `list-style-type`, `ol start`, custom markers.
- Backgrounds: `background-size` / `background-position` / `background-repeat` applied to a gradient, gradient color hints, more than one background layer, `background-attachment`, `background-clip: text`, `background-repeat` of `space` and `round`, the edge-offset form of `background-position` (`right 10px bottom 20px`), and background images on inline elements.
- Masking: everything beyond the icon pattern of the `mask-image` row — masking of element content, multiple mask layers, gradient masks, `mask-mode`, `mask-origin`, `mask-clip`, `mask-composite`, and luminance masks.
- Selectors and rules: dynamic pseudo-classes (`:hover` and the like never match), unsupported pseudo-classes (see section 4), other pseudo-elements (see section 4), remote `@import`, `@page` pseudo-classes (`:left`, `:right`, `:first`, `:blank`), `@font-face` WOFF / WOFF2 and extra descriptors (see above), animations (`@keyframes` is ignored). Media features other than width, height and orientation never match.
- Other: remote CSS, remote frames, remote images, SVG, forms, JavaScript.

## 11. Conversion options

### Warnings

`-warn` reports unsupported CSS properties (`css-property`), values (`css-value`) and at-rules (`css-at-rule`), pseudo-element rules that are parsed but not rendered (`css-pseudo-element`), ineffective HTML attributes (`html-attribute`), ignored remote resources (`remote-resource`), unusable images (`image-decode`), image validations skipped after the layout decode budget is exhausted (`image-decode-budget`) and missing glyphs (`missing-glyph`). The supported CSS list is maintained in `internal/css/supported.go`. Built-in stylesheets do not produce warnings by themselves.

Warnings are aggregated by kind and key, sorted by kind and key, and printed to standard error by the `asagao render` command as `asagao render: warning: unsupported CSS property: font-style (3 times)` (the library's `Warning.String()` gives the same text without the `asagao render: ` prefix); the count is omitted for one occurrence. Warnings do not prevent conversion or change a successful exit code of 0. `-warn` is independent of `-verbose` and can be combined with it. A `-warn-error` option is a possible follow-up.

PDF links use one rectangle per line. Block IDs target the top of the box; inline IDs (and `<a name>`) target their first visible content; an empty inline element such as `<a id="x"></a>` targets the next text. When inline elements with IDs are nested, only the innermost ID is a destination, and IDs in frame documents are not available as destinations. Headings `h1`–`h6` generate hierarchical bookmarks by default. The PDF information dictionary uses `<title>` and the `author`, `description`, and `keywords` meta elements; Creator and Producer are `html2pdf-go`. No creation date is written. PDF navigation and metadata do not apply to PNG.

### Linting (`asagao lint`)

```
asagao lint [-format text|json] [-strict] [-config file] input...
```

`asagao lint` checks whether pages, stylesheets and SVG images can be shown correctly by asagao-browser. It reuses the warning collection described above: an HTML input goes through the same parse, cascade and layout path as the viewer (screen media, A4 width, continuous layout), and every warning becomes a finding. It is part of the single `asagao` command (`just build` builds it as `bin/asagao`, or `bin/asagao.exe` on Windows); lint works in every build, with or without build tags.

- **Inputs.** Local files or `http`/`https` URLs, any number of them. The kind comes from the extension: `.html` / `.htm` is HTML, `.css` is CSS, `.svg` is SVG. Without a known extension the content decides: an SVG document is SVG, text starting with `<` that contains `html` or `doctype` is HTML, anything else is CSS. URLs are loaded with the same loader as `asagao render` (cookies and HTTP cache) and the localized copy is checked; relative stylesheets and images of an HTML file resolve against its directory.
- **Findings.** Each finding has `file`, `line`, `col`, `severity` (`error` or `warning`), `code`, `message` and `count`. HTML and CSS warnings use the warning kinds listed above as `code` (`css-property`, `css-value`, `css-at-rule`, `html-attribute`, `remote-resource`, `image-decode`, `image-decode-budget`, `missing-glyph`) and are always warnings, in the order of kind and key. Errors: `html-parse` (the HTML cannot be parsed), `layout` (layout failed), `svg-parse` (not an SVG or malformed XML), `svg-render` (the SVG cannot be rasterized) and `load` (the input could not be read; the other inputs are still checked). SVG warnings: `svg-viewbox` (the root `viewBox` is not four numbers with a positive size), `svg-script` (`<script>` is not executed), `svg-text` (`<text>` is not drawn by the SVG rasterizer) and `svg-size` (no width, height or valid viewBox, so the size is not determined).
- **Text output (default).** One line per finding, `file[:line]: severity code message`, with ` (xN)` appended when `count` is 2 or more. The summary goes to standard error, for example `asagao lint: 2 errors, 3 warnings`.
- **JSON output.** `{"findings":[...],"errors":E,"warnings":W}` on standard output.
- **Exit codes.** `0` when there is no error; `1` when there is at least one error, or at least one warning with `-strict`; `2` for a usage error (no input, unknown flag, invalid `-format`).
- **Configuration.** A JSON rule configuration can turn rules off or change their severity per finding code, and can make warnings fail the run. See [Rule configuration](#rule-configuration) below for the file format, the full list of rule codes and examples.
- **Source positions.** `line` is the source line of a finding's first occurrence where it can be recovered: SVG findings point at their element, `html-attribute` and image findings at the element they concern, and CSS findings at the first declaration of the property (in a `<style>` block, an inline style, or the stylesheet itself for a CSS input). Warnings that cannot be tied to a place (for example from linked stylesheets or the UA sheet, and `image-decode-budget`, which concerns the document as a whole) keep `line` 0, meaning unknown. `col` is always 0 (unknown).
- **Out of scope.** JavaScript is not run (the page is checked as written, not after its scripts ran), and SARIF output is not supported. Structural checks such as duplicate IDs are not implemented either.

#### Rule configuration

A rule configuration is a small JSON file that adjusts which findings matter: it can turn a rule off, or change the severity of a rule, for one lint run. This is the way to adapt `asagao lint` to a project: for example, fail CI only on the rules the project cares about, and silence findings the project has accepted.

```json
{
  "strict": false,
  "rules": {
    "css-property": "error",
    "svg-text": "off"
  }
}
```

**How the file is chosen.** Name the file with `-config`:

```
asagao lint -config ci-lint.json *.html
```

Without `-config`, a file named `.asagaolint.json` in the current directory is used when one is present; placing it at the project root is the usual setup. When a configuration is used, the run reports it on standard error (`asagao lint: config .asagaolint.json`). With neither, the defaults apply. One configuration applies to the whole run and to every input.

**Fields.**

| Field | Meaning |
|---|---|
| `strict` | When `true`, warnings also make the run fail (exit code 1), like the `-strict` flag. The flag and the configuration combine: either one being on is enough. |
| `rules` | A map from a finding code (see the table below) to `off`, `warning` or `error`. |

**What a rule value does.**

- `off` drops every finding with that code. Dropped findings appear neither in the output nor in the error / warning counts.
- `warning` and `error` replace the finding's severity. The counts, the JSON output and the exit code all follow the adjusted severities, so upgrading a rule to `error` is what makes it fail a CI job, and downgrading a default error to `warning` (or `off`) is possible when a project accepts it.
- Codes not named in `rules` keep their default severity.

**Rule codes.** Every code a finding can carry can be named:

| Code | Default | Finding |
|---|---|---|
| `css-property` | warning | Unsupported CSS property |
| `css-value` | warning | Unsupported value for a CSS property |
| `css-at-rule` | warning | Unsupported at-rule |
| `html-attribute` | warning | HTML attribute the engine ignores |
| `html-unclosed` | warning | Element whose end tag is required but missing |
| `html-unmatched-end-tag` | warning | End tag with no matching start tag |
| `html-table-structure` | warning | Content the parser moves out of a table, or a cell outside a row |
| `html-doctype` | warning | Missing doctype (documents only), a doctype name other than `html`, or a doctype that is not first |
| `remote-resource` | warning | Remote image that is not loaded by the static check |
| `image-decode` | warning | Image that cannot be decoded or used |
| `image-decode-budget` | warning | The total image decoding budget was exceeded |
| `missing-glyph` | warning | Glyph missing from the font |
| `html-parse` | error | The HTML cannot be parsed |
| `layout` | error | Layout failed (for example, a linked stylesheet cannot be read) |
| `load` | error | The input could not be read |
| `svg-parse` | error | Not an SVG document, or malformed XML |
| `svg-render` | error | The SVG cannot be rasterized |
| `svg-viewbox` | warning | The root `viewBox` is not four numbers with a positive size |
| `svg-script` | warning | A `<script>` element in the SVG is not executed |
| `svg-text` | warning | A `<text>` element is not drawn by the SVG rasterizer |
| `svg-size` | warning | No width, height or valid viewBox, so the size is not determined |

**Mistakes are errors, not silence.** A configuration that cannot be read or parsed, names an unknown field, an unknown rule code, or an unknown severity is a usage error (exit code 2) and the message names the file and the problem. This is deliberate: a typo in a rule name must not silently disable the check it meant to set.

**Examples.**

Fail CI when a page uses a CSS property asagao does not support, but keep everything else as warnings:

```json
{"rules": {"css-property": "error"}}
```

Silence one accepted finding — here, SVG files whose text is known not to be drawn:

```json
{"rules": {"svg-text": "off"}}
```

Make every warning fail, for a project that wants a clean report:

```json
{"strict": true}
```

### Querying elements (`asagao query`)

```
asagao query [flags] selector [input]
asagao query [flags] -i input selector
```

`asagao query "#id" -i a.html -o a.json` prints the elements a CSS selector matches as JSON, for debugging how a page is laid out. The page is loaded exactly like `asagao render` (a local file or an `http`/`https` URL, cookies and HTTP cache included), its JavaScript runs and settles first (unless `-nojs` or `-js=false`; JavaScript needs the `asagao_js` build tag), and the layout runs, so the result reflects the page as displayed. The selector uses the same syntax as `querySelector` (tag, `.class`, `#id`, attribute selectors, combinators, `:first-child` and friends, `:not()`, comma-separated lists); an unsupported or invalid selector is a usage error.

- **Output.** `{"selector":..., "input":..., "count":N, "matches":[...]}` on standard output, or in the `-o` file. Each match has `index`, `tag`, `id`, `class`, `attributes` (every attribute), `text` (the descendant text, whitespace collapsed, capped at 500 characters), `html` (the outer HTML, capped at 4000 characters with `htmlTruncated` set when cut), `line` (the source line of the start tag, 0 for elements a script created) and `path` (the element path, such as `/html/body/div[1]/p[2]`). The JSON is written without escaping HTML, so the `html` field reads as tags, and an empty `id`, `class` or `attributes` is omitted instead of printed as `""` or `{}`.
- **Box.** `box` is the rectangle the layout gave the element — the union of the drawing items traced back to it or its descendants — as `{"page":0, "x":..., "y":..., "width":..., "height":...}` in points. It is omitted when the layout produced no item for the element (for example `display:none`). A text item's width is the advance of its runes, so a box built only from text is approximate.
- **Formats.** `-format` selects the output format: `json` (the default, above), `csv`, `tsv` or `html`; any other value is a usage error. The `csv` and `tsv` formats print a header row and one row per match with the flat columns `index`, `tag`, `id`, `class`, `attributes` (all attributes joined as `key=value; key=value` in key order), `text`, `html`, `line`, `path`, `box_page`, `box_x`, `box_y`, `box_width` and `box_height` (the box columns are empty when the element has no box); values that contain the delimiter, a quote or a newline are quoted. The `html` format writes a standalone HTML document showing the selector, input and count, then the same columns as a table, with every value HTML-escaped so a match's outer HTML appears as text. When nothing matches, `csv` and `tsv` print only the header row and `html` prints an empty table.
- **Flags.** `-i` input (alternative to the positional input), `-o` output (`-` is standard output), `-format` (above), `-js` / `-nojs`, `-timeout` and `-settle` (the same settle rule as `asagao render`), `-wait-selector`, `-wait-ms`, `-wait-script` and `-wait-timeout` (explicit wait conditions, the same as `asagao render`).
- **Exit codes.** `0` when the selector matched at least one element; `1` when it matched nothing (the report is still written, in the chosen format); `2` for a usage error (missing input, invalid selector, unreadable input, invalid `-format`).

### Scripting: form controls

With the `asagao_js` build tag, JavaScript can read and write the current values of text inputs and textareas through `value`, and their markup defaults through `defaultValue`. Checkbox and radio `checked`, option `selected`, and select `value` expose the current control state. Setting a select value with no matching option clears its selection.

Element attributes and properties support inline `onclick`, `oninput`, `onchange`, and `onsubmit` handlers. Viewer text edits deliver `input`, and changes to checkbox, radio, or select state deliver `input` and `change`. Form submission uses the control state after the submit handler runs.

`innerText` reads and writes DOM text. The scroll methods are compatibility stubs, and `elementFromPoint` returns `null`.

In the GUI browser, `navigator.clipboard.writeText()` and `readText()` use the OS clipboard for plain text. They require a direct click or key press on an HTTPS page, a loopback HTTP page, or a local file. Reading also requires explicit approval in the browser toolbar each time. These operations are unavailable to headless scripts.

The native viewer edits block boxes with `contenteditable="plaintext-only"` and text-only contents. It uses `data-placeholder` as the empty-editor hint and updates the DOM text before dispatching a trusted `input` event. Rich editing and `beforeinput` are unsupported.

### Scripting: Canvas 2D

With the `asagao_js` build tag, `<canvas>` and the Canvas 2D API work as follows (stages 1 and 2). Without scripting (no tag, or `-nojs`) a canvas is a blank box.

- **Box.** A canvas is a replaced element like `img`. Its size comes from the `width` and `height` attributes in pixels (default 300 × 150; a missing, negative or non-integer value falls back to the default), and a CSS `width` / `height` overrides it the way it does for `img` (one side alone keeps the bitmap's aspect ratio). A canvas with a zero dimension has no box. `display: block` and `float` work.
- **Output.** Scripts draw into a bitmap. When a script job ends, the bitmap is stored as a PNG `data:` URI in an internal attribute of the element and laid out as an image, so the viewer, PNG, SVG and PDF output all show it and a re-layout (a window resize, say) never loses the picture. The attribute is not visible through `innerHTML`. A canvas nothing was drawn on is transparent.
- **Element.** `width` and `height` reflect the attributes; setting either (even to the same value), or changing the attribute, clears the bitmap and resets the context state. `getContext("2d")` returns the same context object each time; any other type (`"webgl"`, ...) returns `null`. `toDataURL()` always returns a PNG, whatever the requested type, and `data:,` for a zero-sized canvas. `toBlob(callback, type, quality)` calls the callback with a PNG `Blob` (again whatever the type; `null` for a zero-sized canvas) in a task of the session's queue, so the page counts as busy until it has run; the bitmap is the one at the time of the call.
- **State.** `fillStyle`, `strokeStyle` (a CSS color string, a `CanvasGradient` or a `CanvasPattern`; an invalid color is ignored, `currentColor` is black), `lineWidth`, `lineCap`, `lineJoin`, `miterLimit`, `setLineDash` / `getLineDash` / `lineDashOffset`, `imageSmoothingEnabled` / `imageSmoothingQuality` (`"low"`, `"medium"`, `"high"`), `globalAlpha`, `font`, `textAlign`, `textBaseline`, `globalCompositeOperation`, `shadowColor`, `shadowBlur`, `shadowOffsetX`, `shadowOffsetY`, `save` / `restore` (the clip included), `reset`. Invalid values are ignored, as in browsers.
- **Transforms.** `translate`, `scale`, `rotate`, `transform`, `setTransform` (six numbers, or a matrix object such as a `DOMMatrix`), `resetTransform`, and `getTransform()` (returns a `DOMMatrix` copy). `DOMMatrix` supports `new DOMMatrix([init])` (no args, 6/16-element array, transform string, or init object), `a`–`f` and `m11`–`m44`, `is2D`, `isIdentity`, `translate`/`scale`/`rotate`/`skewX`/`skewY`/`multiply`/`inverse`/`transformPoint` (and `*Self` variants), `toFloat64Array`/`toFloat32Array`/`toString`, and static `fromMatrix`/`fromFloat64Array`/`fromFloat32Array`.
- **Drawing.** `fillRect`, `strokeRect`, `clearRect`; paths with `beginPath`, `moveTo`, `lineTo`, `quadraticCurveTo`, `bezierCurveTo`, `arc`, `arcTo`, `ellipse`, `rect`, `roundRect`, `closePath`, `fill`, `stroke`, `clip`, `isPointInPath`, `isPointInStroke`. `roundRect(x, y, w, h, radii)` takes a number, a `{x, y}` point or a list of one to four of them (a negative radius or a bad count throws a `RangeError`; radii that do not fit are scaled down). `fill`, `clip` and `isPointInPath` support both `"nonzero"` and `"evenodd"` rules. A stroke uses the transform's mean scale for its width and dash lengths, so a non-uniform scale does not make the line thicker in one direction.
- **Gradients and patterns.** `createLinearGradient`, `createRadialGradient` (two circles; the cone extends past both) and `createConicGradient` return a `CanvasGradient` with `addColorStop(offset, color)` (an offset outside 0–1 throws an `IndexSizeError`, an unparsable color a `SyntaxError`); colors are interpolated in premultiplied RGBA. A gradient's coordinates are in the user space current when it is painted, and a gradient with no stops paints nothing. `createPattern(image, repetition)` takes an `img`, a `<canvas>`, an `OffscreenCanvas` or an `ImageBitmap` and `"repeat"`, `"repeat-x"`, `"repeat-y"` or `"no-repeat"` (another value throws a `TypeError`; a `null` image gives `null`). A pattern is a snapshot of the source with one bitmap pixel per user-space unit, sampled nearest-neighbour, and `CanvasPattern.setTransform([matrix])` sets its transform. Gradients and patterns work for `fillRect`, `strokeRect`, `fill`, `stroke`, `fillText` and `strokeText`.
- **Shadows.** `shadowColor`, `shadowBlur`, `shadowOffsetX` and `shadowOffsetY` apply to every fill, stroke, text and `drawImage`: the silhouette is blurred (three box blurs approximating a Gaussian of sigma = `shadowBlur` / 2), moved by the offset in canvas pixels (rounded to whole pixels, not affected by the transform) and drawn in the shadow color before the shape itself. `clearRect` casts no shadow.
- **Compositing.** `globalCompositeOperation` supports `source-over` (default), `source-in`, `source-out`, `source-atop`, `destination-over`, `destination-in`, `destination-out`, `destination-atop`, `copy`, `xor`, `lighter`, the separable blend modes `multiply`, `screen`, `overlay`, `darken`, `lighten`, `color-dodge`, `color-burn`, `hard-light`, `soft-light`, `difference`, `exclusion`, and the non-separable blend modes `hue`, `saturation`, `color`, `luminosity`. As in browsers, `source-in`, `source-out`, `destination-in`, `destination-atop` and `copy` also clear what is outside the drawn shape (inside the clip). An unknown value is ignored and the previous one kept. `clearRect` ignores the operation.
- **Clipping.** `clip()`, `clip(fillRule)`, `clip(path)` and `clip(path, fillRule)` intersect the clip region with the path (antialiased, supporting `"nonzero"` and `"evenodd"`); an empty path clips everything. The clip applies to every drawing method except `putImageData`, is restored by `restore` and cleared by `reset`.
- **Path2D.** `new Path2D()`, `new Path2D(path)` (a copy) and `new Path2D(svgPathData)` with the commands `M L H V C S Q T A Z`, absolute and relative; as in browsers a syntax error does not throw: the commands before it are kept and the rest dropped. Methods: `moveTo`, `lineTo`, `quadraticCurveTo`, `bezierCurveTo`, `arc`, `arcTo`, `ellipse`, `rect`, `roundRect`, `closePath` and `addPath(path, transform)` (`transform` is a matrix object such as `{a, b, c, d, e, f}` or a `DOMMatrix`). A path keeps user-space coordinates and is placed by the transform current when it is drawn. `fill(path)`, `stroke(path)`, `clip(path)`, `isPointInPath(path, x, y)` and `isPointInStroke(path, x, y)` accept it. `isPointInPath([path,] x, y [, fillRule])` and `isPointInStroke([path,] x, y)` test a point in canvas pixels (the transform does not apply to the point).
- **Text.** `fillText`, `strokeText` (with `maxWidth`) and `measureText`. Text uses the same fonts as the page. `font` accepts `[style] [weight] size family[, family...]` with the size in `px`, `pt`, `em` or `rem` (an unparsable value is ignored; the default is `10px sans-serif`). `textAlign` supports `start` / `left`, `center`, `right` / `end` (left-to-right only); `textBaseline` supports `alphabetic` (default), `top`, `hanging`, `middle`, `ideographic`, `bottom`, placed from the font's ascent and descent. The bounding-box values of `measureText` come from the font box, not from the glyphs. Color emoji are not drawn in color.
- **Images.** `drawImage` with 3, 5 or 9 arguments, from an `img` element (including `new Image()`), a `<canvas>`, an `OffscreenCanvas` or an `ImageBitmap`. An `img` is read from its `src` at the moment of the call: a `data:` URI, or a local file under the page's folder (a path that leaves the folder, and remote URLs, are not loaded and draw nothing). Images are never loaded in the background, so `onload` does not fire; set `src` and draw straight away. Sampling follows `imageSmoothingEnabled` (nearest-neighbor when `false`, bilinear for `"low"` / `"medium"`, bicubic for `"high"`).
- **Pixels.** `createImageData`, `getImageData`, `putImageData` (with or without a dirty rectangle) and `ImageData` (`new ImageData(w, h)` or `new ImageData(data, w[, h])`, with `width`, `height`, `data`, `colorSpace`).
- **Limits.** A bitmap is limited to 16,777,216 pixels; a larger canvas gets an empty bitmap and drawing does nothing.
- **OffscreenCanvas and ImageBitmap.** `new OffscreenCanvas(width, height)` has `width` and `height` (setting either clears the bitmap and the context state), `getContext("2d")` (the same context each time; `canvas` is the `OffscreenCanvas`; other types give `null`), `convertToBlob()`, which returns a `Promise` of a PNG `Blob` (rejected with an `InvalidStateError` for a zero size), and `transferToImageBitmap()`, which moves the bitmap into a new `ImageBitmap` and clears the `OffscreenCanvas` bitmap. `createImageBitmap(source[, sx, sy, sw, sh])` returns a `Promise<ImageBitmap>` from `img`, `<canvas>`, `OffscreenCanvas`, `ImageData` or `ImageBitmap`. `ImageBitmap` exposes `width`, `height` and `close()`. `OffscreenCanvas` is never laid out.
- **Limits.** A bitmap crop is limited to 16,777,216 pixels. An empty or oversized crop rejects with `RangeError`. A dash sequence with more than 65,536 entries throws `RangeError`. If dash expansion reaches 65,536 steps, the stroke produces no output or hit.
- **Not implemented.** WebGL and WebGPU are not available.

### Scripting: events

The `Event`, `CustomEvent` (with `detail`), `UIEvent`, `MouseEvent` (with `clientX` / `clientY`, `screenX` / `screenY`, `button`, `buttons`, modifier keys, and `detail`), `KeyboardEvent` (with `key`, `code`, `keyCode` / `which`, `repeat`, and modifier keys), `FocusEvent` (with `relatedTarget`), `InputEvent` (with `data` and `inputType`), `WheelEvent` (a `MouseEvent` subclass with `deltaX`, `deltaY`, `deltaZ`, and `deltaMode`), and `CompositionEvent` (a `UIEvent` subclass with `data`) constructors are implemented, with working `instanceof` and the phase constants (`NONE`, `CAPTURING_PHASE`, `AT_TARGET`, `BUBBLING_PHASE`). `PointerEvent` and `TouchEvent` are not implemented. The `UIEvent` family's `view` init member follows the WebIDL Window conversion: a non-null primitive (such as `7`) throws a `TypeError`, while any object is accepted. An event's `timeStamp` shares `performance.now()`'s time origin and is coarsened to a 5 microsecond resolution, as browsers do; `performance.now()` is coarsened to the same grid, so a reading taken just before an event is created never exceeds the event's `timeStamp`. `document.createEvent()` is also supported for the legacy interface names in the DOM spec's table (`Event`, `Events`, `HTMLEvents`, `SVGEvents`, `UIEvent(s)`, `MouseEvent(s)`, `KeyboardEvent(s)`, `CustomEvent`, `BeforeUnloadEvent`, `CompositionEvent`, `DeviceMotionEvent`, `DeviceOrientationEvent`, `DragEvent`, `FocusEvent`, `HashChangeEvent`, `MessageEvent`, `StorageEvent`, and `TextEvent`, matched ASCII case-insensitively), together with `initEvent`, `initUIEvent`, `initMouseEvent`, `initKeyboardEvent`, and `initCustomEvent`. The `init*Event` methods also live on the interface prototypes, so constructor-created events answer them, and while an event is being dispatched every `init*Event` method does nothing. The returned event starts uninitialized (empty `type`); `dispatchEvent` throws an `InvalidStateError` until an `init*Event` method initializes it, and likewise for an event that is already being dispatched. Unsupported names such as `MutationEvent(s)` throw a `NotSupportedError`. The `ErrorEvent` constructor is also implemented (inheriting from `Event`, with `message`, `filename`, `lineno`, `colno`, and `error`). The legacy `window.event` returns the event currently being dispatched — `undefined` between dispatches and while a listener inside a shadow tree runs — and restores the outer event after a nested dispatch; it is `[Replaceable]`, so once a script assigns to it, the assigned value stays. `window.onerror` works as an `error` event handler property: for an `ErrorEvent` it is called with `(message, filename, lineno, colno, error)`, and returning `true` cancels the event; an exception thrown by the handler itself is not reported again to the same window, while an exception thrown by a listener or handler that belongs to another realm (a function created in an iframe's window, for example) is reported to that realm's window, with that realm's current event restored around the report. `XMLHttpRequest` supports `dispatchEvent` as well, and so do the non-Node event targets — `MessagePort`, `OffscreenCanvas`, `AbortSignal`, `FileReader`, and `Performance` — which all answer the full `EventTarget` interface (`addEventListener` / `removeEventListener` / `dispatchEvent`) with the standalone-target dispatch semantics (capture before bubble at the target, stop flags set before dispatch honored, `window.event` set while listeners run). An event dispatched inside a detached document (a clone, a `new Document()`, a `createHTMLDocument()` result) propagates up to that document itself as the last entry of its path, and `createEvent` works on such documents too. Event constructors keep the `composed` init member, and a composed event propagates out of a shadow tree to its host. `Event.composedPath()` returns the propagation path while the event is being dispatched (shadow-adjusted for the current target) and an empty array otherwise; `target` and `relatedTarget` are likewise retargeted against each listener's tree during dispatch, so a listener outside a shadow tree sees the host instead of a node inside it. Script focus can move to an element inside a shadow tree, and the `focus` / `blur` / `focusin` / `focusout` events are composed, so they cross the shadow boundary like in browsers. `HTMLFrameSetElement` is defined, and the `WindowEventHandlers` attributes (`onload`, `onerror`, `onfocus`, `onblur`, `onscroll`, `onresize`, and the rest of the list) of `body` and `frameset` elements forward to the window's handlers: reading or setting the element's property reads or sets the window's, and a handler content attribute set on the element compiles into the window's handler. A `submit` or `reset` event the user agent fires at a form element as part of form submission or resetting does not invoke listeners on another form element in its propagation path (a form element can be a descendant of another form element only through DOM APIs, never through the HTML parser); listeners on non-form ancestors still run, and an event a script dispatches itself is unaffected. A listener is skipped while the document of the event's target, or the document the callback belongs to, is not fully active — for example after the iframe that held it was removed from the document or navigated to another document; the check is made again for each listener, so a removal or adoption in the middle of a dispatch applies to the listeners that come after it.

CSS transitions and animations do not move or paint anything, but their events are generated while JavaScript is enabled, and the `TransitionEvent` and `AnimationEvent` constructors are implemented. When an element's computed style changes (through its `style` attribute, a class change, or insertion into the document) and the after-change style carries a `transition` for a changed property with a positive duration, `transitionrun`, `transitionstart`, and `transitionend` fire on the session clock; a transition that is removed or superseded, or an element that becomes `display: none`, fires `transitioncancel` instead. An element whose `animation` names a `@keyframes` rule defined in the document fires `animationstart`, `animationiteration`, and `animationend`, and `animationcancel` when the animation is removed or replaced. The events carry `propertyName` / `animationName` and an `elapsedTime` in seconds. Following the DOM Standard's invoke algorithm, a trusted event of one of these types that reaches a node holding no listener of its own type instead runs that node's listeners for the legacy webkit-prefixed type (`webkitTransitionEnd`, `webkitAnimationStart`, `webkitAnimationEnd`, `webkitAnimationIteration`), with the event's `type` reading as the legacy name while they run; an event a script dispatches itself never takes the legacy path. The simplifications: only the properties `getComputedStyle` reports take part in transition detection, and values are compared as their computed serializations, without laid-out sizes; only the mutated element itself is re-examined, so a class change on an ancestor does not start a descendant's transitions; an element with no earlier computed-style snapshot starts no transition, as the CSS Transitions specification prescribes; and a style that was already in place when the page loaded and never changes fires nothing, because the engine examines an element when it is mutated or inserted, or when a computed-style read flushes such a pending change.

`addEventListener` accepts a third argument: a boolean or an options object with `capture` and `once`. The callback may be a function or an `EventListener` object: the object's `handleEvent` property is looked up again on every dispatch and called with the object as `this` (a function callback is called with the current target as `this`), and a `handleEvent` that is missing or not callable is reported as a `TypeError`. Dispatch runs the capture, target, and bubble phases, setting `eventPhase` and `currentTarget` along the way; at the target, capture listeners run before bubble listeners, and a `stopPropagation()` in a capture listener at the target also cancels the target's bubble listeners, as the dispatch algorithm prescribes. `stopPropagation()`, `stopImmediatePropagation()`, and `preventDefault()` work as in browsers. An exception thrown by a listener does not propagate out of the dispatch; it is reported as an `error` event on the window (so `window.onerror` runs), and, when that event is not canceled, written to the console. `element.dispatchEvent(event)` (also on `document` and `window`) returns `false` when the event was canceled, and throws a `TypeError` for a non-`Event` argument or an event that is already being dispatched. The legacy `cancelBubble` and `returnValue` attributes work as in browsers: `cancelBubble` reflects the stop propagation flag (assigning `true` sets it; assigning `false` has no effect), and `returnValue` is the inverse of the canceled flag (assigning `false` cancels a cancelable event; assigning `true` has no effect). The `init*Event` methods require their type argument and throw a `TypeError` without it. Inline handlers (`onclick`, `oninput`, `onchange`, `onsubmit` attributes and properties) run in the bubble phase after `addEventListener` listeners at the same node; a handler receives `event`, `this` refers to the current element, returning `false` prevents the default action, and assigning the property overrides the attribute.

`element.click()` does nothing on a disabled control; otherwise it dispatches an untrusted `MouseEvent` `click`. A script-dispatched `click` that is a `MouseEvent` (built with `new MouseEvent` or `document.createEvent("MouseEvents")`; a plain `Event` does not count) runs activation behavior the same way, following the DOM dispatch algorithm: the first element on the event path (only the target when the event does not bubble) that has activation behavior is activated, and no other. A checkbox or radio button flips its checked state before the listeners run and restores it when the click is canceled; otherwise it fires `input` and `change` (only while connected to the document). A `label` forwards the click to its labeled control unless the click was aimed at interactive content inside the label. An `a` or `area` element with `href` follows the link (a `javascript:` URL runs its code in the page instead; a link with a `download` attribute is left to the host). A submit button fires `submit` at its form and submits it unless canceled; a reset button fires `reset` and restores the form's controls to their defaults unless canceled (both only when the button is still enabled and its form is connected). A `summary` toggles its `details`' `open` attribute and queues `toggle`. Clicks delivered by the host are trusted and get no activation behavior here — the viewer performs those default actions itself. Click-tracking libraries that cancel the real click and re-fire it on a cloned anchor rely on this behavior. `element.focus()` and `element.blur()` move script focus: the old element receives `blur` and `focusout`, the new one `focus` and `focusin`, each with `relatedTarget` set to the other element. `document.activeElement` is the focused element (or `body` when nothing is focused or the focused element was removed), and `document.hasFocus()` reports whether an element is focused.

`form.submit()` submits the form without firing a `submit` event. `form.requestSubmit([submitter])` fires `submit` first and submits unless a handler cancels it; `submitter`, when given, must be a submit button owned by the form (otherwise a `TypeError` for a non-element or a non-submit-button, or a `NotFoundError` `DOMException` for a button owned by another form), and its `name` / `value` and form attribute overrides (`formaction` and the like) apply. Constraint validation (`required` and so on) is not performed by either method.

In the viewer, pressing and releasing the pointer on any element delivers `mousedown`, `mouseup`, and — when press and release land on the same element — `click`, with page coordinates in `clientX` / `clientY`. Focus moves to the nearest focusable ancestor on `mousedown`, unless a listener canceled it; elements with their own click handling (links, form controls, `label`, `summary`, `select`, range sliders, text editors) keep their dedicated behavior. Keys are delivered to the focused element as `keydown` / `keyup` with `key`, `code`, and modifier state; while a text editor (a page control or the address bar) has focus, keys edit text instead and are not forwarded — except Enter in a single-line text field, which is delivered as `keydown` / `keyup` and submits the field's form implicitly, as in other browsers: through the form's default button (the first submit button in tree order; a disabled default button blocks submission), or, when the form has no submit button, only when the field is the form's only field that blocks implicit submission. When a page text control gains or loses editor focus, `focus` / `blur` fire, and a value edited while focused also fires `change` on blur. Browser shortcuts (Alt+arrows, Ctrl/Cmd+R, F5, Esc) are handled by the viewer and not forwarded.

### Scripting: Observable

The WICG Observable API is implemented (Issue #1011). `new Observable(callback)` runs its callback with a `Subscriber` (`next`, `error`, `complete`, `addTeardown`, `active`, `signal`) when the first consumer subscribes; consumers that join while it is active share that one producer, and it is closed when the last one leaves. `subscribe(observer, { signal })` takes a function or an object with `next` / `error` / `complete`; an error without an `error` handler is reported as a window `error` event.

- **Creating**: `Observable.from()` converts an Observable, an async iterable, an iterable, or a promise. `when(type, { capture, passive })` on any `EventTarget` (including `window` and `AbortSignal`) makes an Observable of its events.
- **Returning an Observable**: `takeUntil`, `map`, `filter`, `take`, `drop`, `flatMap`, `switchMap`, `inspect`, `catch`, `finally`.
- **Returning a promise**: `toArray`, `forEach`, `every`, `first`, `last`, `find`, `some`, `reduce`; all accept a `signal` option.

Nothing is delivered or reported once the document is no longer fully active (for example, after its frame is removed).

### Scripting: execution order

The document's scripts run in one initial job. Classic scripts run first, in document order. A classic script with a `defer` attribute and an external `src` is deferred, as is every module script: deferred and module scripts run after the classic scripts, in document order among themselves, and `DOMContentLoaded` fires once they have all run — the order the HTML standard prescribes. A `defer` attribute on an inline script has no effect. The `async` attribute is not honored: a script with `async` runs in document order like an ordinary classic script (a module script still runs in the deferred queue). Scripts a page inserts into the document afterwards: an inline one runs at the insertion; an external one (a `data:` URL included) runs as its own job once its code has arrived, so a fast one can run before a slower one inserted earlier. `script.async` is `true` on a script a page creates or a fragment parse makes, until the property or the attribute is set; setting it to `false` is reflected, but does not make inserted scripts run in insertion order.

### Scripting: IntersectionObserver

`IntersectionObserver` callbacks receive entries that are instances of the exposed `IntersectionObserverEntry` constructor, whose prototype carries `time`, `rootBounds`, `boundingClientRect`, `intersectionRect`, `isIntersecting`, `intersectionRatio` and `target`.

### Scripting: WebSocket (optional build tag)

The script engine (`asagao_js`) also provides the core of the `WebSocket` API (`send` of text, `Blob`, `ArrayBuffer` and typed arrays, `close`, `binaryType`, `onopen` / `onmessage` / `onerror` / `onclose` and `addEventListener`), but only in builds that add the `asagao_websocket` tag (included by `just build` and both release binaries). Without that tag `WebSocket` is not defined. Only `ws:` and `wss:` URLs are accepted, a plaintext `ws:` connection from an `https:` document is refused, there is no automatic reconnection, and compression extensions are not supported.

### Scripting: `window.asagao` (Asagao extension, internal pages only)

`window.asagao` is Asagao's own extension API — not a web standard. It is defined **only** on the browser's internal bookmarks page (`asagao:bookmarks`, opened from the ≡ menu's "Bookmarks"); on ordinary web pages `window.asagao` is `undefined`, so no site can read or change the user's bookmarks. Its one namespace today is bookmarks: `window.asagao.bookmarks.list()` resolves to `[{title, url, addedAt}, …]`, and `add({title, url})`, `update(url, {title, url})` (rename and re-target: passing `url` rewrites the link destination), `remove(url)` and `contains(url)` all return Promises. On top of this API, the management page's forms can add a new bookmark and edit an entry's title and URL. Bookmarks are stored in `bookmarks.json` next to the cookies file (see the cookie section), and the ☆/★ button at the right end of the address bar adds or removes the displayed page.

### Library (`html2pdf.Options`)

| Field | Type | Meaning |
|---|---|---|
| `NoRepeatThead` | bool | Set to true to disable repeated table headings. The default false repeats them. |
| `PageSize` | string | Named size from the table under "Page box (`@page`)". Case-insensitive. Empty means unspecified: an `@page` `size` is used when present, otherwise A4. A non-empty value overrides `@page`. Any other name is an error. |
| `PageWidth`, `PageHeight` | float64 (points) | Custom size. If both are greater than 0 they are used as given and `PageSize`, `Landscape` and an `@page` `size` are ignored. If only one is set, the other comes from the named size (`PageSize`, otherwise `@page`, otherwise A4). |
| `Landscape` | bool | Swaps width and height once. `true` wins over an `@page` orientation keyword. `false` still honors an `@page` `landscape` keyword when `PageSize` is empty. Ignored when both `PageWidth` and `PageHeight` are set. |
| `BaseDir` | string | Directory against which relative paths (images, stylesheets, frame documents, document font sources) resolve. Unless `AllowExternalFiles` is set, these files must lie inside it. |
| `Title`, `Author`, `Subject` | string | Nonempty values override the corresponding HTML metadata. |
| `NoBookmarks` | bool | Disable heading bookmarks; default false. |
| `AllowExternalFiles` | bool | Permits documents to reference files outside `BaseDir`, by absolute path or with `..`. Default false: images, stylesheets, frame documents and document font sources can only be read from inside `BaseDir` (`..` and symbolic links cannot leave it; absolute paths are accepted only when they point inside `BaseDir`). Paths starting with `//` or `\\` (network paths) are refused in both modes. Only enable it for documents you trust. |
| `FontDirs` | []string | Directories to search for fonts (up to 4 levels deep; `.ttf`, `.ttc`, `.otf`). Only the given directories are searched; empty = standard system font directories. The library reads no environment variable or config file. An error is returned if no usable font is found. Also searched by `font-family` names. |
| `OnFontUse` | func(FontUse) | Called once for each distinct font face resolved during conversion. `FontUse` has `Family` (the matched `font-family` name, normalized for matching, i.e. lower-cased; empty for the default face), `Bold` (bold was requested; if there is no bold face, `Path` is the regular file and `Bold` is still true), `Italic` (italic was requested), and `Path` (the font file). nil = no callback. |
| `FontFile` | string | Path of a font file used as the regular face instead of the automatic choice. If it cannot be read or parsed, `Convert` returns an error. Empty = automatic selection. |
| `FontFileBold` | string | Path of the bold face. If `FontFile` is set without `FontFileBold`, bold text uses the regular face. An unreadable file is an error. |
| `FontFileItalic`, `FontFileBoldItalic` | string | Italic and bold italic paths. When omitted, automatic discovery and upright fallback apply as described above. Invalid paths are errors. |
| `Scale` | float64 | Shrinks (below 1) or enlarges (above 1) the content. 0 or less means 1.0; NaN or infinity is an error. |
| `Margin` | float64 (points) | Page margin on every side that has no individual margin. 0 means unspecified: an `@page` margin is used when the document sets one, otherwise there is no page margin (the `body` still has its own 8px margin). |
| `MarginTop`, `MarginRight`, `MarginBottom`, `MarginLeft` | float64 (points) | Override `Margin` and `@page` on that side. 0 means unspecified, so it does not force the side to 0. |
| `Header`, `Footer` | string | Header and footer templates; empty disables drawing. |
| `FileName` | string | Input file name used for `{file}`. |
| `MarkdownCSS` | string | Extra CSS appended after `DefaultMarkdownCSS`. Used only by `ConvertMarkdown` and `ConvertMarkdownFile`; see [markdown.md](markdown.md). |

Set `Options.OnWarning` to receive each aggregated `Warning` (`Kind`, `Key`, `Message`, `Count`) on the caller’s goroutine after conversion, including on errors. `Warning.String()` formats it; a nil callback disables collection. This also applies to PNG and Markdown conversions.

Functions: `Convert(src []byte, w io.Writer, opts *Options) error` and `ConvertFile(htmlPath, pdfPath string, opts *Options) error` (nil `opts` is allowed; `ConvertFile` writes the file only on success).

### CLI

```
asagao render [flags] [input.html ... | -]
asagao render [flags] -e '<html>'
asagao render [flags] [input.md ... | -]
asagao render [flags] [https://... ]
```

The paged conversion of `asagao render` (PDF output, or PNG/SVG with
`-paged`) takes the flags below; the input kind is chosen by extension
(`.md` / `.markdown` for Markdown, anything else for HTML). An input may
also be an `http`/`https` URL (see "URL inputs" below).

| Flag | Default | Meaning |
|---|---|---|
| `-e` | none | Inline HTML. Cannot be combined with stdin or input files. |
| `-o` | input name with `.pdf` (`output.pdf` for stdin and `-e`; for a URL, its last path segment with `.pdf`, or `index.pdf`) | Output path, existing directory, or `-` for stdout. |
| `-page-size` | `A4` | Named size from the table under "Page box (`@page`)": `A3`, `A4`, `A5`, `A6`, `B4`, `B5`, `B6` (JIS), `Letter`, `Legal`, `Tabloid`, `Executive`. The default is not explicit. Omitting the flag lets an `@page` `size` apply; passing the flag, including `-page-size A4`, overrides `@page`. |
| `-repeat-thead` | `true` | Repeat table headings on continuation pages; set to `false` to disable. |
| `-page-width` | `0` | Page width in millimetres (`Options.PageWidth`). Overrides the width of `-page-size` and of `@page`; `0` keeps the named size. Must be positive. |
| `-page-height` | `0` | Page height in millimetres (`Options.PageHeight`). Overrides the height of `-page-size` and of `@page`; `0` keeps the named size. Must be positive. |
| `-landscape` | off | Landscape orientation. |
| `-bookmarks` | `true` | Include heading bookmarks. |
| `-title`, `-author`, `-subject` | empty | Override document metadata. |
| `-scale` | `1.0` | Content scale factor. |
| `-margin` | `0` | Page margin in points on every side that has no per-side margin. 0 is unspecified, so an `@page` margin still applies. Passing `-margin 0` is the same as omitting the flag. |
| `-margin-top`, `-margin-right`, `-margin-bottom`, `-margin-left` | `0` | Per-side page margin in points. A non-zero value overrides `-margin` and `@page` on that side. 0 keeps `-margin` or `@page`. |
| `-header` | empty | Header template (`Options.Header`). |
| `-footer` | empty | Footer template (`Options.Footer`). |
| `-font` | auto-detect | Regular font file (`Options.FontFile`). |
| `-font-bold` | the regular font | Bold font file (`Options.FontFileBold`). |
| `-font-italic` | auto-detect | Italic face (`Options.FontFileItalic`). |
| `-font-bold-italic` | auto-detect | Bold italic face (`Options.FontFileBoldItalic`). |
| `-font-dirs` | none | Comma-separated directories searched first for fonts. They are added in front of the other font directories (see below). |
| `-allow-external-files` | off | Let the document read files outside its own directory (`Options.AllowExternalFiles`). For trusted documents only. |
| `-format` | auto | Output format: `pdf`, `png` or `svg`. Without this flag, a `-o` name ending in `.png` selects PNG, one ending in `.svg` selects SVG, and anything else selects PDF. With `png` or `svg`, each page is written as an image (SVG text is written as `<text>` elements); a multi-page document gets `-1`, `-2`, ... inserted before the `.png` / `.svg` extension. |
| `-png-scale` | 2 | Rasterization scale for `-format png`, relative to 72-dpi points (2 = 144 dpi). |
| `-warn` | off | Report unsupported or ignored items to standard error. |
| `-verbose` | off | Print the font directories searched and the fonts used to standard error. |

`-e` is available only for HTML input; Markdown input also accepts `-css` to append a stylesheet. Both input kinds read stdin for input `-`, or when no file is given and stdin is a pipe or redirected file. `-e`, stdin, and input files cannot be combined; a pipe is ignored when `-e` or files are given. `-o -` writes to stdout; logs and errors go to stderr. A single-page PNG or SVG can be written to stdout, but a multi-page one is an error. Batch conversion reports failures on stderr, continues with remaining files, and exits non-zero if any failed. For PNG or SVG output, if one input's page files could overwrite another input's output or an input file, the run fails before converting anything. With multiple inputs, `-o` must be an existing directory. An existing directory also works for a single input, stdin, or `-e`.

`asagao render` collects the font directories and passes them as `Options.FontDirs`, in this order: `-font-dirs`, then the environment variable `HTML2PDF_FONT_DIRS` (the OS path list format: `:` on Unix, `;` on Windows), then the operating system's font directories. Directories collected earlier take priority, and a repeated directory keeps its first position. `-font-dirs` no longer replaces the standard directories; it adds directories that are searched first. With `-verbose`, each directory is printed before conversion as `font dir [flag|env|os]: <path>`, and each resolved font after conversion as `font: <family or (default)> (bold) -> <path>`.

`asagao render` sets `BaseDir` to the input file's directory, or the current directory for stdin and `-e`. `PageWidth` and `PageHeight` are set from `-page-width` and `-page-height`, converted from millimetres to points. Flags may appear before or after the input file.

**URL inputs.** An `http`/`https` URL can be given wherever a file input can, for PDF output and for paged PNG/SVG alike: `asagao render -format pdf https://example.com/page.html` and `asagao render -o out.pdf https://example.com/page.html` both work. The page is fetched with the same loader as the headless renderer (persistent cookies and HTTP cache included), redirects are followed, and the page and its subresources are localized to temporary files first, so relative stylesheets and images resolve exactly as they do for the headless renderer; a subresource that cannot be fetched is reported on standard error as `RESOURCE FAILED <url>` and renders as missing; a subresource not fetched because of a fetch limit is reported separately as `RESOURCE SKIPPED <url>`. The conversion itself is the paged one, so JavaScript is not run. A URL whose path ends in `.md` / `.markdown`, or that is served as `text/markdown`, is converted from Markdown to HTML (with the default Markdown stylesheet) by the loader and then converted as HTML; the Markdown-only `-css` flag does not apply to URL inputs, and a local Markdown file and a URL cannot be mixed in one command. A URL that does not return an HTML document (for example a standalone image) is an error in the paged conversion. Several URLs, or URLs mixed with local HTML files, follow the same batch rules as files.
