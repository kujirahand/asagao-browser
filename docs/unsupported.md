# Unsupported HTML Tags, CSS Properties, and JS Objects

[日本語版 / Japanese](unsupported-ja.md)

This document lists the major HTML tags, CSS properties, and JavaScript objects (Web APIs) that are **not currently implemented** in `asagao-browser` (the `html2pdf-go` layout engine, the Gio viewer in `internal/viewer`, and the JavaScript runtime in `internal/scripting` enabled with `-tags asagao_js`).

For what is already supported, see the [Support Reference](reference.md) and [Building a Browser](building-a-browser.md).

---

## 1. Unsupported HTML tags

Elements that have no special handling in the built-in (UA) stylesheet (`internal/css/cascade.go`) or the layout engine (`internal/layout/`) are rendered as `display: inline` text, just like unknown elements (elements with `display: none` are hidden). Below are standard HTML elements that are currently unimplemented or lack their element-specific rendering and behavior.

### Document metadata

| Tag | Current status / missing behavior |
|---|---|
| `<base>` | `href` is honored in the browser: subresources, links and form actions resolve against it. On local files, subresources follow it only when it points at the file's own directory or a directory inside it — a symlink is judged by its resolved target (automatic loads never widen the document's file-read scope to a parent or sibling tree); links and form actions follow it anywhere, and script URL resolution follows it as a URL. `target` is applied: a link's `target` or a form's `target` / button's `formtarget` wins over `<base target>`; `_self`, `_parent` and `_top` stay in the current tab (there are no frames), and `_blank` or a named target opens a new tab (named targets are not reused — every activation opens a fresh tab). Script URL resolution (fetch, `XMLHttpRequest`, dynamic scripts, `EventSource`, `WebSocket`, the Cache API, `location`, `history`) uses the document base URL and follows later edits to the `<base>` element. In library conversion, relative paths still resolve against `BaseDir`. |
| `<link>` (other than `rel="stylesheet"`) | `icon`, `preload`, `preconnect`, `canonical`, `alternate`, etc. are ignored (for `<link>` elements inserted by scripts, see the JavaScript API limitations below). |
| `<meta>` | Of `viewport`, only `width` (a plain number of CSS pixels) is honored. In continuous (non-paged) layouts such as PNG output it sets the layout width when the caller gives no viewport, and in the GUI browser a width larger than the window widens the layout to that width (the visible area and `innerWidth` / `innerHeight` are scaled up by the same factor) so fixed-width pages are not clipped; a width smaller than the window is ignored; `device-width`, the other viewport keys, and OGP are not supported. `http-equiv="refresh"` is supported for directives in the original HTML in the GUI browser only. The HTTP `Refresh` header and dynamically inserted directives are not supported. |

### Sections and heading groups

| Tag | Current status / missing behavior |
|---|---|
| `<hgroup>` | Block layout only. Heading grouping is unsupported. |

### Text semantics, ruby, and bidi

| Tag | Current status / missing behavior |
|---|---|
| `<q>` | Automatic quotation marks (`“…”`, nested `‘…’`) are supported. Language-specific quotation marks via `lang` (such as Japanese `「…」`) and the CSS `quotes` property are not supported. |
| `<abbr>`, `<time>`, `<data>` | No special styling, tooltips, or dedicated behavior. |
| `<bdi>`, `<bdo>` | Bidirectional text (BiDi) isolation and override are not supported. |
| `<ruby>`, `<rt>`, `<rp>` | Ruby is supported with per-segment annotation distribution (`<rb>` segmentation, interleaved base/`<rt>` runs, `<rbc>`/`<rtc>` pairing, and nested ruby). Ruby in vertical writing is not supported (vertical writing itself is not supported). |

### Auxiliary table elements

| Tag | Current status / missing behavior |
|---|---|
| `<colgroup>`, `<col>` | Column widths (the `width` attribute and CSS `width`, with `span`) are honored, and background colors are painted under the rows and cells. Other column-level styles (borders, `visibility`, background images) are ignored. |

### Embedded content, media, and graphics

| Tag | Current status / missing behavior |
|---|---|
| `<svg>` | Inline `<svg>` is drawn as an inline image through the SVG image rasterizer (`currentColor` in presentation attributes uses the computed text color). SVG CSS (`<style>` and `style` attributes on shapes), filters, masks and animation are not supported. `<text>` (with `<tspan>`) and `<image>` with a `data:` URI are drawn in an overlay pass with a basic style subset (font family/size/weight/style, `fill`, `text-anchor`, `textLength`, underline, `preserveAspectRatio`); elements with a `transform` and external `<image>` references are skipped. |
| `<math>` | MathML layout is not supported. |
| `<canvas>` | Reserves its box and shows what scripts draw with the Canvas 2D API (stages 1 and 2; see the reference). WebGL and other contexts are not supported: `getContext` returns `null`. |
| `<picture>`, `<source>` | Responsive image and media source selection is not supported. |
| `<video>`, `<audio>`, `<track>` | Video/audio playback, media controls, and caption tracks are not supported. |
| `<map>`, `<area>` | Image maps and clickable areas are not supported. |
| `<object>`, `<embed>` | Have `display: none` in the UA stylesheet; external object embedding is not supported. |
| `<portal>`, `<fencedframe>` | Embedded browsing contexts are not supported. |

### Forms

| Tag | Current status / missing behavior |
|---|---|
| `<fieldset>`, `<legend>` | Supported, including the legend straddling the top border. With a rounded border the top line is drawn unbroken behind the legend. |
| `<optgroup>` | Group headings inside dropdowns are not rendered (only `disabled` handling in `internal/form` is implemented). |
| `<datalist>` | Autocomplete suggestion UI is not supported (only submission exclusion in `internal/form` is implemented). |
| `<output>` | Dedicated calculation-output behavior is not supported. |

> Notes:
> - `<input>` supports `text`, `search`, `password`, `email`, `url`, `tel`, `number`, `checkbox`, `radio`, `submit`, `reset`, `button`, `image`, `range`, and `hidden`. `range` is drawn as a slider operated by pointer (no keyboard operation, no vertical orientation, and no `::-webkit-slider-thumb` styling). `date`, `datetime-local`, `month`, `week`, `time`, and `color` have no dedicated UI and are drawn as text fields; `file` has no file-picker UI yet.

### Interactive elements, Web Components, and scripts

| Tag | Current status / missing behavior |
|---|---|
| `<slot>` | Slot projection is supported (named, default and fallback content). Not supported: `:host` / `::slotted()` styling and the `slotchange` event. The assignment APIs are implemented for scripts (Issue #866): `assignedNodes()` / `assignedElements()` (including the `flatten` option), `assignedSlot`, and the `name` reflection of `HTMLSlotElement`. Assignment is decided when styles are computed, so a script's change shows up at the next relayout. |
| `<dialog>` (modal features) | `show()` / `showModal()` / `close()` and the `open` property are supported, including the state errors (`showModal()` on an open dialog and `show()` on a modal dialog throw `InvalidStateError`); `requestClose()` is supported too. A dialog opened with `showModal()` is positioned `fixed` and centered in the viewport with a `::backdrop` behind it, and Esc in the browser closes the topmost one (after a cancelable `cancel` event). Limits: the `::backdrop` supports only `background` / `background-color` (custom properties declared on `::backdrop` itself are not applied), and there is no top layer (stacking follows `z-index`), no inertness of the rest of the page, and no focus trapping. A dialog opened with `show()` is laid out as a normal block box. |
| `<template>` (JS API) | Hidden via `display: none` in the UA stylesheet. `template.content` (`DocumentFragment`) is supported: the parsed content moves into the fragment, outside the tree, and `innerHTML` reads and writes it. `cloneNode(true)` copies the content too; a shallow clone has an empty one. |
| `<script type="module">` | Module scripts run after classic scripts as real ES modules: static `import` / `export`, top-level await, and dynamic `import()` work. Imported modules are fetched over http/https (8 MiB each) and resolved against the importing module's URL; bare specifiers resolve through the page's `<script type="importmap">` (`imports` only — `scopes` is ignored, and only the first valid import map is used). Other schemes (`file:`, `data:`) cannot be imported, and imports are fetched synchronously rather than preloaded in parallel. |

---

## 2. Unsupported CSS properties

The authoritative list of supported properties is in `internal/css/supported.go` and `internal/css/style.go`. Any property not listed there is ignored during styling (and reported by `-warn`). Below are the major unsupported CSS properties.

### Box model, sizing constraints, and overflow

| Category | Unsupported properties |
|---|---|
| Box sizing and size constraints | `box-sizing`, `min-width`, `max-width` |
| Height (partial) | `height` (works on regular blocks as a minimum content height, on `img` and `iframe`, and as a minimum row height on table cells; a percentage height is treated as auto because the containing block's height is not tracked, and content taller than the height is not clipped) |
| Overflow and clipping | `overflow`, `overflow-x`, `overflow-y`, `overflow-clip-margin`, `clip-path`, `resize`. `clip` supports `auto` and empty `rect()`. |
| Containment (partial) | `contain` is supported except `layout`, `style`, and `paint`, which are parsed but have no effect; `content-visibility` |
| Logical properties | `inline-size`, `block-size`, `min-inline-size`, `max-inline-size`, `min-block-size`, `max-block-size`, `margin-inline`, `margin-inline-start`, `margin-inline-end`, `margin-block`, `margin-block-start`, `margin-block-end`, `padding-inline`, `padding-inline-start`, `padding-inline-end`, `padding-block`, `padding-block-start`, `padding-block-end`, `inset-inline`, `inset-block`, `border-inline-*`, `border-block-*`, `border-start-start-radius`, etc. |

### Layout and positioning

| Category | Unsupported properties / values |
|---|---|
| Positioning | Horizontal scroll pinning for `position: sticky` (`left` / `right` insets; vertical pinning for `sticky` and `fixed` in the viewer is supported, and pinning applies to block-level boxes) |
| Unsupported `display` values | `inline-block`, `inline-table`, `inline-grid`, `contents`, `flow-root`, `table-column`, `table-column-group`, `table-header-group`, `table-footer-group` (all treated as inline, except that an `inline-block` holding block-level content is laid out as a block container; `flex`, `inline-flex` and `grid` are supported) |
| Flexbox | `flex-flow`, `order` (the other flex properties, including the `flex` shorthand, are supported) |
| CSS Grid | `inline-grid`, values of `grid-template`, `grid-template-areas`, `grid-template-columns`, `grid-template-rows` and `grid-area` outside the [supported subset](reference.md#7-supported-css-properties) (line numbers and `span` in `grid-area`), `grid-auto-columns`, `grid-auto-rows`, `grid-auto-flow`, `grid-column`, `grid-column-start`, `grid-column-end`, `grid-row`, `grid-row-start`, `grid-row-end` |
| Box alignment and gaps | `justify-items`, `justify-self`, `align-content`, `place-content`, `place-items`, `place-self` (`justify-content`, `align-items`, `align-self`, `gap`, `row-gap` and `column-gap` are supported) |
| Multi-column | `columns`, `column-count`, `column-width`, `column-rule`, `column-rule-width`, `column-rule-style`, `column-rule-color`, `column-span`, `column-fill` |

### Fonts, text, and writing modes

| Category | Unsupported properties |
|---|---|
| Font details | `font-variant`, `font-variant-*`, `font-stretch`, `font-feature-settings`, `font-variation-settings`, `font-kerning`, `font-optical-sizing`, `font-size-adjust`, `font-synthesis` |
| Spacing | `letter-spacing`, `word-spacing`, `tab-size` |
| Text formatting | `text-transform`, `text-overflow`, `text-shadow`, `text-align-last`, `text-justify`, `text-wrap` |
| Text decoration details | `text-decoration-color`, `text-decoration-style`, `text-decoration-thickness`, `text-decoration-skip-ink`, `text-underline-offset`, `text-underline-position`, `text-emphasis`, `text-emphasis-*` (also `line-through` and `overline` on `text-decoration`) |
| Whitespace and wrapping | `white-space`, `word-break`, `overflow-wrap` (`word-wrap`), `line-break`, `hyphens` |
| Vertical alignment | `vertical-align` in table cells (supported on inline elements) |
| Writing modes and direction | `direction`, `unicode-bidi`, `writing-mode`, `text-orientation`, `text-combine-upright` |
| Pagination (lines) | `widows`, `orphans` |

### Visual effects, backgrounds, and borders

| Category | Unsupported properties |
|---|---|
| Opacity and visibility | the stacking context of `opacity` values between 0 and 1 (a descendant painted out of tree order and a group split across pages are composited as separate groups; see the reference); `visibility` |
| Shadows and outlines | `text-shadow`, `outline`, `outline-width`, `outline-style`, `outline-color`, `outline-offset` |
| Background details | `background-attachment`, `background-clip: text`, `background-blend-mode` (multiple layers, `background-size` / `background-position` / `background-repeat` on a gradient, gradient color hints, `background-repeat` `space` / `round`, and edge-offset `background-position` syntax are also unsupported) |
| Border images | `border-image`, `border-image-source`, `border-image-slice`, `border-image-width`, `border-image-outset`, `border-image-repeat` |
| Blending, filters, and masking | `mix-blend-mode`, `isolation`, `filter`, `backdrop-filter`, `mask-mode`, `mask-origin`, `mask-clip`, `mask-composite` (for `mask-image` only the icon pattern — a `background-color` clipped by the mask's alpha — is supported; see the reference) |
| UI colors | `accent-color`, `color-scheme`, `caret-color` |

### Transforms, animations, and transitions

| Category | Unsupported properties |
|---|---|
| Transforms | `transform` values containing functions other than `translate` / `translateX` / `translateY` / `translate3d` (translate-only lists are supported; see the reference), `transform-origin`, `transform-style`, `transform-box`, `perspective`, `perspective-origin`, `backface-visibility`, `translate`, `rotate`, `scale` |
| Transitions | `transition`, `transition-property`, `transition-duration`, `transition-timing-function`, `transition-delay`, `transition-behavior` |
| Animations | `animation`, `animation-name`, `animation-duration`, `animation-timing-function`, `animation-delay`, `animation-iteration-count`, `animation-direction`, `animation-fill-mode`, `animation-play-state`, `animation-composition` |
| Optimization hints | `will-change` |

The `transition` and `animation` properties in the table above are parsed, and with JavaScript enabled their events fire (see the [reference](reference.md#scripting-events)); they still do not animate anything visually.

### Tables, replaced elements, and generated content

| Category | Unsupported properties |
|---|---|
| Tables | `border-collapse`, `border-spacing`, `table-layout`, `caption-side`, `empty-cells` |
| Replaced elements | `image-rendering` |
| Generated content and counters | `quotes`, `counter-reset`, `counter-increment`, `counter-set`, `@counter-style` |

### User interaction and scrolling

| Category | Unsupported properties |
|---|---|
| Pointer and appearance | `cursor`, `pointer-events`, `touch-action`, and `appearance` except `none` on `checkbox` / `radio` inputs (see [Form controls](reference.md)) |
| Scrolling | `scroll-behavior`, `scroll-margin`, `scroll-margin-*`, `scroll-padding`, `scroll-padding-*`, `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop`, `overscroll-behavior`, `overscroll-behavior-*`, `scrollbar-width`, `scrollbar-color`, `scrollbar-gutter` |

### Related unsupported CSS syntax and features

- **Custom properties and functions**: `var()`, `calc()`, `min()`, `max()`, `clamp()`, `attr()`, `env()` and the linear, radial and conic gradients (and their `repeating-` forms) are supported; see the [reference](reference.md). Not supported: `min()`, `max()` and `clamp()` inside `calc()`, the other math functions (`round()`, `mod()`, `sin()`, ...), the `attr()` `type()` form, `env()` names other than `safe-area-inset-*` and `keyboard-inset-*`, and gradient color hints.
- **Cascade and keywords**: `!important` (including reversed layer priority), `inherit`, `initial`, `unset`, `revert`, `revert-layer` and `all` are supported.
- **Selectors**: dynamic pseudo-classes (`:hover`, `:focus`, `:target`, etc.; they never match in style sheets, and in script queries only `:target` and the `:focus` family follow document state), other unsupported pseudo-classes (`:disabled`, etc.; they never match), and pseudo-elements other than `::before`, `::after`, `::selection` and `::backdrop` (`::placeholder`, `::marker`, etc.), which are parsed but not rendered and reported by `-warn`. In script queries, a selector naming a known pseudo-element is valid and matches nothing, while an unknown pseudo-element is a `SyntaxError`; `:lang()` is supported, matched against the `lang` (or `xml:lang`) attribute of the element or its nearest ancestor (Issue #866). The form validity pseudo-classes (`:valid`, `:invalid`, `:required`, `:optional`, `:read-only`, `:read-write`, `:in-range`, `:out-of-range`) are supported and evaluated against the live form state (Issue #866), and `:host` / `:host(...)` match when a script query is scoped to a shadow root. The `content` subset for `::before` and `::after` is documented in the [reference](reference.md#4-css-selectors); content replacement on ordinary elements, counters, quote keywords, images and alternative text are unsupported. Attribute selectors, the `>`, `+`, `~` combinators, `:is()`, `:where()`, `:has()`, `:nth-child(an+b of S)` and `:nth-last-child(an+b of S)`, and the structural pseudo-classes listed in the [reference](reference.md#4-css-selectors) are supported. CSS nesting (`&`) and `:not()` with complex selectors are not.
- **At-rules**: `@media`, `@supports`, `@layer`, `@container`, `@scope`, `@property`, local-file `@import`, unnamed and named `@page` rules, and text margin boxes are supported (see the [reference](reference.md#at-rules) for the approximations: `@container` width and height conditions are evaluated against the real container, but `style()` and `scroll-state()` queries never match, containment is not applied to replaced elements except flowing buttons, the `inline-size` / `block-size` aliases are also accepted by `@media` though they belong to `@container`, query-container eligibility follows the supported box model, excluding in-flow inline, table, ruby, replaced, and form-control boxes, `@container` rules targeting `::selection` or `::backdrop` are ignored, and `getComputedStyle` reports the approximate result computed from the container's specified width rather than the laid-out one; the `@scope` limit is ignored). `@font-face` supports local TTF / OTF / TTC files, but not `local()`, `data:`, WOFF / WOFF2, variable-weight ranges or `unicode-range`. Parsed but without visual effect: `@keyframes` (the names are recorded, and with JavaScript enabled the animation events fire; nothing is interpolated or painted) and `@counter-style` (no custom counters), the `syntax` and `inherits` of `@property`. Not supported: remote `@import`, `@page` pseudo-classes, page switching inside flex/grid containers, tables, fieldsets or definite-height blocks, images, custom counters or multiline layout in margin boxes, and `@namespace`.
- **Colors and units**: all CSS named colors, `hsl()`, `hsla()`, `hwb()`, `lab()`, `lch()`, `oklab()`, `oklch()`, `color-mix()` (in `srgb` and `srgb-linear`), `currentColor`, `light-dark()` (the light color is always used), system colors (fixed light-theme values), `calc()` in color components (numbers and percentages only), `pc`, `ch`, `ex`, the viewport units (`vw`, `vh`, `vmin`, `vmax` and their `s`/`d`/`l` variants) and the container units (`cqw`, `cqh`, `cqi`, `cqb`, `cqmin`, `cqmax`) are supported; `ch` is measured from the font's "0" advance and `ex` is approximated as 0.5em, the `s`/`d`/`l` viewport variants are identical to the plain ones, and the container units fall back to the corresponding viewport unit per axis when no container for that axis is in scope (the height axis needs a `size` container). Not supported: `fr` (it is not a length), `vi`, `vb`, `lh`, `rlh`, `cap`, `ic`, `Q`, `color()`, relative color syntax, an angle-unit `calc()` in a hue position, and `color-mix()` in other color spaces.

---

## 3. Unsupported JavaScript objects and Web APIs

JavaScript runs on `jswani` when built with `-tags asagao_js` (disabled in default builds). Currently implemented globals and APIs are `window`, `document` (including `document.cookie`), `Node`, `Element`, `HTMLElement`, `HTML*Element` (prototypes for `instanceof`), `console` (`log` / `info` / `warn` / `error` / `debug` / `assert` / `count` / `countReset` / `time` / `timeLog` / `timeEnd` plus approximations: `trace` prints no stack, `dir` / `dirxml` / `table` print their arguments flat without a structured view, `group` / `groupCollapsed` do not indent, and `groupEnd` / `clear` / `profile` / `profileEnd` do nothing), `screen`, `location` (including navigation via `assign` / `replace` / `href` assignment / `reload`, reported to the host), `history`, `navigator` (basic info only), `performance`, `Performance`, `PerformanceObserver`, `localStorage`, `sessionStorage`, `cookieStore`, `caches` (in-memory, same-origin HTTP(S) for `add` and `addAll`), `indexedDB` (per-profile, per-origin disk storage for HTTP(S) on Windows, macOS, Linux and supported BSDs, with a 32 MiB limit per database; other sessions use memory), `XMLHttpRequest`, `fetch`, `Headers`, `Request`, `Response`, `FormData`, `AbortController` / `AbortSignal`, `EventSource` (HTTP(S), with automatic reconnection), `TextEncoder` / `TextDecoder`, `Blob` / `File` / `FileReader`, `ReadableStream` / `WritableStream` / `TransformStream` / `ByteLengthQueuingStrategy` / `CountQueuingStrategy`, `atob` / `btoa`, `structuredClone`, `crypto` (partial), `DOMException`, `URL`, `URLSearchParams` (ordered; `get` / `getAll` / `has` / `append` / `set` / `delete` / `keys` / `values` / `entries` / `forEach` / `toString`), timers (`setTimeout` / `setInterval`), and scheduling functions (`queueMicrotask`, `requestAnimationFrame` / `cancelAnimationFrame`, `requestIdleCallback` / `cancelIdleCallback`).

Script cookie APIs expose cookies written by scripts. Those writes are also sent to the HTTP cookie jar when configured. Server-set cookies remain in the HTTP jar.

Below are the major JavaScript objects, constructors, and Web APIs that are not currently implemented.

### Fetch, networking, and real-time communication

| Object / API | Current status / missing behavior |
|---|---|
| `WebSocket` | Available only in builds with both the `asagao_js` and `asagao_websocket` tags, included by `just build` and both release binaries. Compression extensions (permessage-deflate) are not supported, and a plaintext `ws:` connection from an `https:` document is refused. |
| `WebTransport` | HTTP/3 bidirectional transport is not implemented. |
| `RTCPeerConnection`, `RTCDataChannel`, `RTCSessionDescription` | WebRTC is not implemented. |

### Binary data, encoding, streams, and files

| Object / API | Current status / missing behavior |
|---|---|
| `FileList` | File input `FileList` collection is not implemented (`Blob`, `File`, and `FileReader` are implemented). |
| `CompressionStream`, `DecompressionStream` | gzip / deflate compression streams are not implemented. |

### DOM, events, observers, and CSSOM

| Object / API | Current status / missing behavior |
|---|---|
| `PointerEvent`, `TouchEvent`, `SubmitEvent`, `ProgressEvent`, `MessageEvent`, `HashChangeEvent`, `PopStateEvent`, `StorageEvent` | These event constructors are not implemented (`Event`, `CustomEvent`, `UIEvent`, `MouseEvent`, `KeyboardEvent`, `InputEvent`, `FocusEvent`, `WheelEvent`, `CompositionEvent`, and `ErrorEvent` are implemented, as is `dispatchEvent()`; see "Scripting: events" in the reference). Host-delivered events are `click`, `submit`, `input`, `change`, `toggle`, `focus` / `blur` / `focusin` / `focusout`, `mousedown` / `mouseup`, `keydown` / `keyup`, `DOMContentLoaded`, `load`, `popstate`, `hashchange`, and XHR, cookieStore, and IndexedDB events. |
| `Text`, `Comment`, `NodeList`, `HTMLCollection`, `DOMTokenList`, `DOMStringMap` | The collection constructors are not implemented (the interfaces exist as prototypes for `instanceof`). `querySelectorAll` and friends return a static `NodeList` approximation with `item()` and `namedItem()`, but `getElementsByTagName()` / `getElementsByTagNameNS()` / `getElementsByClassName()`, `children` and `select.options` return a real live `HTMLCollection` (Issue #866): indexed and named properties follow the tree (an element's `id` in any namespace, then the `name` of HTML-namespace elements), supported indices and names refuse assignment, `delete` and `Object.defineProperty` while own expando properties shadow named ones, `item()` converts its argument like a WebIDL `unsigned long`, and `form.elements` returns the `HTMLFormControlsCollection` subclass. `element.dataset` is a live view over the `data-*` attributes, its property names listed in attribute order. The DOMTokenList objects behind `classList`, `relList`, `output.htmlFor`, `iframe.sandbox` and `link.sizes` carry the `DOMTokenList` stringifier tag and the Array.prototype iterable views. `node.childNodes` returns one persistent live `NodeList` per node (and per document), kept in sync by the mutation paths (Issue #866). `Attr` and `NamedNodeMap` are implemented as dedicated interface types (attributes are `Attr` nodes and `element.attributes` is one persistent live `NamedNodeMap`; see the `Range` row), but neither interface can be constructed directly. |
| `DOMParser`, `XMLSerializer` | `DOMParser.parseFromString()` is implemented (Issue #866): `text/html` goes through the HTML parser, and the XML types (`text/xml`, `application/xml`, `application/xhtml+xml`, `image/svg+xml`) through a namespace-aware XML parser with DOCTYPE / internal entities, CDATA sections, comments and processing instructions; a well-formedness error yields a `parsererror` document instead of throwing. Scripts inside a parsed document never run, and they do not run either when moved into the main document with `importNode` / `adoptNode` / `cloneNode` (they are treated as "already started"). In a `text/html` document the script elements also stay in the tree, so `querySelector('script')` finds them (Issue #907). A parsed document is a `Document` (never an `XMLDocument`), takes the current URL of the parser's document (after `history.pushState()` too) as its `URL` / `documentURI` / `baseURI`, and lists its own `<style>` elements in `styleSheets` (stylesheet links are not loaded and have no sheet); `document.rootElement` returns an SVG document's root `<svg>` element (Issue #907). Processing instructions expose their pseudo-attributes through `getAttribute()` / `setAttribute()` / `toggleAttribute()` and friends, and `<?...>` markup in HTML parses into a processing instruction node whose data is preserved verbatim, character references included (the HTML tokenizer's expansion of comment data is undone against the source, Issue #866). `XMLSerializer.serializeToString()` is implemented (Issue #907): it follows the DOM Parsing XML serialization algorithm, including namespace fixup (redundant or inconsistent `xmlns` declarations are dropped, and missing prefixes are generated as `ns1`, `ns2`, ...). |
| `Sanitizer`, sanitizing in `setHTML()` and the other HTML insertion methods | The `Sanitizer` API is implemented (Issue #953): the constructor (no argument or `"default"` gives the built-in safe default configuration; a dictionary is canonicalized and validated, throwing a `TypeError` on duplicates and contradictions), `get()`, the modifier methods (`allowElement()` / `removeElement()` / `replaceElementWithChildren()`, `allowProcessingInstruction()` / `removeProcessingInstruction()`, `allowAttribute()` / `removeAttribute()`, `setComments()` / `setDataAttributes()` / `setJavascriptURLs()`) and `removeUnsafe()`. The HTML insertion methods are implemented (Issue #907): `setHTML()` / `appendHTML()` / `prependHTML()` on elements and shadow roots, `beforeHTML()` / `afterHTML()` / `replaceWithHTML()` on elements and character data nodes, and the `*Unsafe` variant of each. The markup is parsed as a fragment in the target's context (declarative shadow roots included), and on the `html` element `setHTML()` replaces its children with the parsed `head` and `body`. The safe variants sanitize with the `sanitizer` option's configuration (or the default configuration) and always remove unsafe content on top of it; the `*Unsafe` variants sanitize only when a `sanitizer` option is given. `Document.parseHTML()` is implemented on the same basis, and `Document.parseHTMLUnsafe()` accepts the same options. Limits: sanitization runs over the parsed tree rather than during parsing, so parser-interaction edge cases can differ from browsers; Trusted Types is not integrated (a `sanitizer` option never consults `trustedTypes` policies); and in a `Document.parseHTML()` document, a `<style>` element inside a removed subtree can leave its sheet behind. The safe variants never run the parsed scripts, and the `*Unsafe` variants run them only with `runScripts: true`. |
| `document.characterSet`, `document.charset`, `document.inputEncoding` | Always return `"UTF-8"`: the encoding label of the source document is not tracked, so a document in another encoding still reports UTF-8 (Issue #866). |
| `Range`, `Selection`, `NodeIterator`, `XPathEvaluator` | `document.createRange()` and `new Range()` provide a full Range implementation (Issue #866): boundary points with `setStart` / `setEnd` and the `*Before` / `*After` variants, `selectNode` / `selectNodeContents`, `collapse`, `cloneRange`, `comparePoint` / `compareBoundaryPoints` / `isPointInRange` / `intersectsNode`, `cloneContents` / `extractContents` / `deleteContents` / `insertNode` / `surroundContents`, `toString()`, and live boundary-point updates as the tree and character data change (the insert / remove / replace-data / split / normalize steps). `getSelection()` manages one script-created range, independently of pointer selection. `document.createTreeWalker()` is implemented with the `NodeFilter` constants and function / `acceptNode` object filters (Issue #828); `document.createNodeIterator()` is implemented on the same basis (Issue #860), including the pre-remove steps that retarget an iterator's reference node when nodes are removed. `new Document()` creates a detached XML document, documents carry a real child list (`document.doctype`, `childNodes`, `appendChild` / `insertBefore` / `removeChild` on the document itself), and `document.createCDATASection()` and `document.createProcessingInstruction()` are implemented (Issue #862; `createCDATASection()` throws `NotSupportedError` on an HTML document, Issue #866). Elements and attributes carry a namespace model (Issue #866): `namespaceURI`, `prefix` and `localName` are reported for parsed and script-created nodes (HTML elements in the XHTML namespace, SVG and MathML elements in theirs), `document.createElementNS()` / `createAttributeNS()` and a namespace-aware `DOMImplementation.createDocument()` are implemented with `InvalidCharacterError` / `NamespaceError` validation, as are the `*NS` attribute methods (`getAttributeNS`, `setAttributeNS`, and the rest), `getElementsByTagNameNS()`, and `Node.lookupNamespaceURI()` / `lookupPrefix()` / `isDefaultNamespace()`. Attributes are nodes (Issue #866 stage 3): they are keyed by namespace and local name and kept in attribute list (insertion) order, and the `Attr` objects expose `nodeType` 2, `ownerElement`, `ownerDocument`, `cloneNode()` and `isEqualNode()`; `Element.isEqualNode()` compares attributes by namespace, local name and value, ignoring prefix and order, `Document.isEqualNode()` compares the child lists, and `importNode()` / `adoptNode()` also handle `Attr` objects. `element.attributes` is one persistent live `NamedNodeMap` whose indexed and named properties follow the attribute list and whose methods live on `NamedNodeMap.prototype`, and attribute errors thrown by the engine's own APIs are `DOMException` instances with legacy codes. The CSS namespace selector syntax is supported for the any-namespace and empty-namespace forms (`*|name`, `|name`, `[*|attr]`, `[|attr]`); a selector naming a specific namespace prefix (`ns|name`, `[ns|attr]`) is rejected with a `SyntaxError` `DOMException`, since no prefix declarations are available to resolve it against. A type selector without a namespace component matches an element by its local name. `new StaticRange()` is implemented with its required init dictionary: its boundary points are fixed at construction and do not move as the DOM changes, and the mutating Range methods reject a StaticRange receiver (Issue #902). The non-standard `Range.prototype.expand(unit)` (a Blink / WebKit extension) covers the `word`, `sentence`, `block` and `document` units without crossing shadow boundaries, and `Selection.setBaseAndExtent()` replaces the selection's range from two boundary points (Issue #902). Range geometry (`getBoundingClientRect` / `getClientRects`) and XPath are unsupported. |
| `ReportingObserver` | Not implemented. `PerformanceObserver` is implemented (Issue #711): `observe` / `disconnect` / `takeRecords` with `entryTypes` and `type` / `buffered` options, delivering `mark` and `measure` entries created by `performance.mark()` / `performance.measure()` and the document's single `navigation` entry (also returned by `performance.getEntriesByType("navigation")`) in a microtask callback with a `PerformanceObserverEntryList` (`getEntries` / `getEntriesByType` / `getEntriesByName`); `PerformanceObserver.supportedEntryTypes` is `["mark", "measure", "navigation"]`. Entries of other types (`resource`, `paint`, `longtask`, ...) are never produced: observing them is accepted and simply never fires. `PerformanceEntry` / `PerformanceObserverEntryList` exist as globals, but entry and list objects are plain objects, so `instanceof` against them does not hold (`MutationObserver` is implemented: `observe` / `disconnect` / `takeRecords` over `childList`, `attributes` and `characterData`, with `subtree`, `attributeFilter` and the `oldValue` options, delivered in batches at a microtask checkpoint. Records are `MutationRecord` instances — the constructor exists as a global and throws when called, and `record instanceof MutationRecord` holds — and delivery is scheduled through the `Promise` intrinsics captured before page scripts run, so a delivery is ordered against the page's own promise reactions in enqueue order (unlike `queueMicrotask` below). `IntersectionObserver` is also implemented: `observe` / `unobserve` / `disconnect` / `takeRecords` with `root`, `rootMargin` and `threshold`, computed from the layout geometry in the viewer and re-evaluated after DOM mutations and viewport changes; in headless rendering, which has no geometry, a connected target is reported as fully intersecting. `ResizeObserver` is also implemented (Issue #492): `observe` / `unobserve` / `disconnect` / `takeRecords` with entries carrying `contentRect` / `borderBoxSize` / `contentBoxSize` from the layout geometry, delivered after `observe()` and re-evaluated after DOM mutations and viewport changes; in headless rendering, which has no geometry, targets report 0×0). |
| `ShadowRoot` | Minimal only: `attachShadow()` (open/closed), `shadowRoot`, `attachInternals().shadowRoot` and `ShadowRoot.host` exist so scripts that call them do not crash. Shadow content is rendered in place of the host's light children, with `<slot>` projection (named, default, fallback). Elements in a shadow tree are styled by the UA stylesheet, the document's rules that match the element itself, and inline styles, and inherit from the host. Not supported: `<style>` inside a shadow tree and shadow-scoped style isolation (document rules' ancestor combinators do not cross the shadow root), `:host` / `::slotted()` styling, the `slotchange` event. The slot assignment APIs are implemented (see the `<slot>` row), `Node.isConnected` and `getRootNode({ composed: true })` follow the shadow-including tree, and a script inside a shadow tree runs when the tree becomes connected (Issue #866). Declarative shadow DOM is supported in parsed documents: a `<template shadowrootmode="open">` / `"closed"` element (with `shadowrootclonable` where present) becomes its parent element's shadow root when the document is installed; a template inserted later, through `innerHTML` or `DOMParser`, is not converted. A shadow root with `clonable` set is copied, children included, by `cloneNode()` (Issue #902). Slot assignment is decided when styles are computed, so a script's change shows up at the next relayout. `attachShadow()` validates its host as the spec requires (an HTML-namespace element whose local name is a valid shadow host name or a valid custom element name, otherwise a `NotSupportedError` DOMException), and `ShadowRoot` is a real interface global that shadow roots are instances of. The minimal implementation is still lenient where browsers are strict in one place: `attachInternals()` accepts any element and returns the same object on repeated calls instead of throwing. |
| `CustomElementRegistry` (`customElements`) | Implemented with limits for autonomous custom elements: `define()`, `get()`, `getName()`, `whenDefined()` and `upgrade()`, `class X extends HTMLElement`, and the `connectedCallback` / `disconnectedCallback` / `attributeChangedCallback` (`static observedAttributes`) lifecycle. Elements are upgraded by `define()` (for elements already in the document), `document.createElement()`, `cloneNode()`, and when inserted into the document. Limits: customized built-in elements (`is=`, `{extends}`) are not supported and `options.extends` is ignored; `ElementInternals` / `formAssociated` and `adoptedCallback` are not implemented, and Shadow DOM support is the rendering subset in the `ShadowRoot` row above; errors are `Error` objects named `SyntaxError` / `NotSupportedError` rather than `DOMException`; callbacks run synchronously from the triggering change rather than from a reaction queue; `attributeChangedCallback` is not called when an attribute is set to its current value; elements in detached trees are upgraded only by `createElement()`, `cloneNode()` or `customElements.upgrade()`; the element wrapper's own properties (`id`, `value`, `onclick`, ...) can take precedence over an accessor or method of the same name defined on the class, hiding the class's definition; on upgrade, `attributeChangedCallback` is called for the existing observed attributes in attribute list order. |
| `DOMException` | Implemented: `new DOMException(message, name)` with `message` / `name` / `code`, the legacy code constants, and `instanceof` / `Object.prototype.toString` support. Errors thrown by the engine's own DOM APIs are `DOMException` instances when they go through the shared error factory (the attribute, namespace and tree-mutation APIs do); some other APIs still throw plain `Error` objects with a `name`. |
| `DOMRect`, `DOMRectReadOnly`, `DOMPoint` | Constructors are not implemented (`getBoundingClientRect()` returns a plain object and `getClientRects()` returns an array with `item()` containing at most one such object rather than per-line fragments (Issue #700); it has real values for block elements, tables, form controls, images and inline elements (Issue #529), and all fields are `0` for other elements such as iframes, where `getClientRects()` is empty. An inline element's box is the union of its line fragments: the horizontal extent of its content plus its padding and border, and the vertical extent of its own font's content area (not its `line-height`) plus its top and bottom padding and border. The engine reserves no space for inline padding or border, so these boxes can overlap neighboring text. An inline element with no content, such as an empty `<span>`, has no box and reports `0`). |
| `CSS`, `CSSStyleSheet`, `CSSRule`, `CSSStyleRule`, `CSSStyleDeclaration`, `MediaQueryList` | The `CSSStyleSheet` constructor is implemented (Issue #570: `new CSSStyleSheet({ media, disabled })`, `replaceSync()` / `replace()`, and `document.adoptedStyleSheets` is stored as a plain array), but adopted style sheets are not applied to layout; the other CSSOM constructors are not implemented. `window.getComputedStyle()` is implemented (Issue #525) and returns a read-only declaration built from the engine's own cascade, with these limits: the `pseudoElt` argument is accepted but ignored (the element's own style is returned, never that of `::before` / `::after`); `width` and `height` are the laid-out size only when layout geometry is available, otherwise they are based on the specified value (`auto` when unspecified), and percentages may be returned as a percentage (such as `50%`) instead of pixels; properties outside the supported list read as an empty string through `getPropertyValue()` (a direct property read of an unknown name is `undefined`); writes (`setProperty()`, `removeProperty()`, assignment) are silently ignored. An element that is not connected to the document (not yet inserted, or removed) returns initial values. A non-element first argument throws `TypeError`. `window.matchMedia()` is implemented (light color scheme only; `change` events fire when the viewport changes), except that the `MediaQueryListEvent` constructor is missing and `media` returns the query as passed rather than the normalized serialization. |

### Navigation, history, window, and scheduling

| Object / API | Current status / missing behavior |
|---|---|
| `queueMicrotask` | Implemented with a session-owned queue drained at the end of each job and each initial script. Unlike in browsers, its callbacks are not interleaved with native `Promise` reactions in enqueue order: the reactions a script queued run first (inside jswani), then the queued microtasks run, and a reaction queued by a microtask runs when that microtask returns, before the next queued microtask; each queue is FIFO. The queue deliberately does not build on `Promise`, whose species constructor a page can replace with a polyfill (Issue #365). |
| `BroadcastChannel` | Cross-context messaging is not implemented. |
| Window manipulation functions | `open()`, `close()`, `print()`, `scrollTo()`, `scrollBy()`, `focus()`, `blur()` are not implemented. (`window.postMessage()` is implemented with limits: it delivers to the same window, and a framed document can also post to its parent window through `window.parent.postMessage()` (Issue #866); within a window the message is passed by reference with no structured clone (as with MessageChannel), across windows it is exported and re-imported, which clones plain data; posting from a parent to an iframe's `contentWindow` is not supported.) (An iframe's `contentWindow` and `contentDocument` are supported for `about:blank` and `srcdoc` iframes: they return a child Window / Document object, and scripts can be inserted into that document and run. A document the loader fetched for a `src` frame is also read back: HTML by default, or as an XML document (no `body`, case-preserving `createElement`) when the reference ends in `.xml`, or as an XHTML document for `.xhtml`; a root-relative `src` resolves against the page's base directory. The frame document's `defaultView` is the frame's window, `window.frames[i]` reaches child windows in document order, and a `window.onload` handler assigned as a property fires like a listener. Limits: a `src` the loader did not fetch gives an empty document, unless the session can read the document locally (a file page, or a host serving files from a tree), in which case inserting the frame or changing its `src` navigates it and fires its `load` event (Issue #866); a remote URL the loader did not fetch does not navigate; a frame's scripts run in the main realm with `window`, `document`, `self`, `parent`, `top`, `frameElement`, `location`, `navigator` and `console` replaced by the frame's objects, not in a separate realm. As an approximation of a real frame's Window seeing the same constructors as its parent, the frame's Window inherits from the main global object: `fetch`, `MutationObserver`, `TextEncoder` and the like are visible through it, while the frame's own properties such as `document` and `location` take precedence.) An iframe in a document without a browsing context (one created by `new Document()`, `DOMImplementation.createDocument()` / `createHTMLDocument()`, `DOMParser`, or cloning) has a null `contentWindow` / `contentDocument`, and the window event handler properties of its `body` / `frameset` read as null (Issue #866). (`alert()`, `confirm()` and `prompt()` are implemented: the browser window shows a modal dialog; headless hosts log `alert()` and answer `confirm()` with `false` and `prompt()` with `null`.) |

### Storage and caching

| Object / API | Current status / missing behavior |
|---|---|
| `StorageManager` (`navigator.storage`) | Storage quota queries and persistence requests are not implemented. |
| `Storage` | Constructor is not implemented (only the `localStorage` and `sessionStorage` instances are exposed). |

### Workers and WebAssembly

| Object / API | Current status / missing behavior |
|---|---|
| `Worker`, `SharedWorker`, `ServiceWorker`, `ServiceWorkerContainer` (`navigator.serviceWorker`) | Web Workers and Service Workers are not implemented. |
| `WebAssembly` | `WebAssembly.Module`, `Instance`, `Memory`, `Table`, `compile`, `instantiate`, etc. are not implemented. |

### Graphics, media, audio, and animation

| Object / API | Current status / missing behavior |
|---|---|
| `CanvasRenderingContext2D`, `ImageData`, `CanvasGradient`, `CanvasPattern`, `Path2D`, `OffscreenCanvas`, `ImageBitmap`, `DOMMatrix` | Implemented: state, transforms (`DOMMatrix`, `getTransform`), rectangles, paths (`roundRect`, `Path2D`), fills and strokes with caps, joins and dashes (`setLineDash` / `getLineDash` / `lineDashOffset`), `evenodd` fill and clip rules, `isPointInPath` / `isPointInStroke`, gradients and patterns (including `CanvasPattern.setTransform`), shadows, compositing (Porter-Duff modes and all separable and non-separable blend modes), `clip`, text, `drawImage` with `imageSmoothing*`, pixel access, `canvas.toBlob`, `OffscreenCanvas.convertToBlob`, `OffscreenCanvas.transferToImageBitmap`, `createImageBitmap`. |
| `WebGLRenderingContext`, `WebGL2RenderingContext`, `GPU` | WebGL and WebGPU are not implemented. |
| `Image`, `Audio` | `new Image()` and `new Audio()` constructors are not implemented. |
| `AudioContext`, `OfflineAudioContext`, `AudioNode` | Web Audio API is not implemented. |
| `MediaStream`, `MediaRecorder`, `MediaSource`, `SpeechSynthesis`, `SpeechRecognition` | Media capture, streaming, and speech APIs are not implemented. |
| `SVGElement` and `SVG*Element` interfaces | SVG DOM interfaces are not implemented. |
| `Animation`, `DocumentTimeline` | Web Animations API is not implemented. |

### Devices, permissions, credentials, and notifications

| Object / API | Current status / missing behavior |
|---|---|
| `Clipboard` (`navigator.clipboard`) | The GUI supports plain-text `readText()` and `writeText()` only. Clipboard items, non-text types and headless access are not supported. |
| `Geolocation` (`navigator.geolocation`) | Geolocation API is not implemented. |
| `Permissions` (`navigator.permissions`) | Permissions API is not implemented. |
| `MediaDevices` (`navigator.mediaDevices`) | Camera and microphone enumeration/capture is not implemented. |
| `CredentialsContainer` (`navigator.credentials`), `PublicKeyCredential` | Credential Management and WebAuthn are not implemented. |
| `Notification` | Desktop Notifications API is not implemented. |
| `Gamepad`, `BatteryManager`, `WakeLock`, `Bluetooth`, `USB`, `HID`, `Serial`, `MIDIAccess` | Hardware and sensor Web APIs are not implemented. |

### Unimplemented parts of Web Crypto

| Object / API | Current status / missing behavior |
|---|---|
| `Crypto`, `SubtleCrypto` | Constructors are not implemented. |
| `CryptoKey` | Exposed as a global for `instanceof` (calling it throws `TypeError: Illegal constructor`); instances come only from `crypto.subtle.generateKey()`. |
| `crypto.subtle` (other than `digest`) | Only the DPoP range is implemented: `generateKey` for ECDSA P-256, `exportKey` in the `jwk` format, and `sign` with ECDSA / SHA-256 (raw R‖S output). `encrypt`, `decrypt`, `verify`, `deriveKey`, `deriveBits`, `importKey`, `wrapKey`, `unwrapKey`, other algorithms, and storing a `CryptoKey` in IndexedDB are not implemented. |

### ECMAScript built-in objects (jswani limitations)

| Object | Current status / missing behavior |
|---|---|
| `Intl` (`DateTimeFormat`, `NumberFormat`, `RelativeTimeFormat`, `PluralRules`, `ListFormat`, `DisplayNames`, `Collator`, `getCanonicalLocales`) | Implemented as an en/ja subset (Issue #590). Only English and Japanese locale data is available: other valid locales fall back to the session's default locale, and `supportedLocalesOf` reports only the supported set. Not implemented: `Intl.Segmenter`, `Intl.Locale`, `Intl.DurationFormat`, `formatRange` / `formatRangeToParts`, the `unit` style and scientific/engineering notation of NumberFormat (formatted as standard numbers), non-gregory calendars and non-latn numbering systems. Collator ordering is an approximation (code-point order with case handling and optional numeric collation, no UCA tailorings), and DisplayNames covers region codes plus small language/currency tables. |
| `Number.prototype.toLocaleString`, `BigInt.prototype.toLocaleString` | Implemented as an override (Issue #548): in jswani these are aliases of `toString`, which misread the locale argument as a radix and threw a RangeError. The locales argument is ignored (never validated, never throws) and the value is formatted en-US style — 3-digit grouping and up to 3 fraction digits — honoring the `minimumIntegerDigits`, `minimumFractionDigits`, `maximumFractionDigits` and `useGrouping` options. Grouping and symbols of other locales are not reproduced. |
| `WeakRef`, `FinalizationRegistry` | Weak references and finalization registries are not implemented. |
| `SharedArrayBuffer`, `Atomics` | Shared memory and atomic operations are not implemented. |
| Async generator functions (`async function*`) | Supported natively by the jswani engine (Issue #776), including `for await...of` consumption, `yield*` delegation and shorthand methods (`async *name() {}`); scripts run as written. |

### Notable unimplemented members on existing objects

- **`document`**: `visibilityState`, `hidden`, `scripts`
- **Implemented with differences**: `document.styleSheets` and the `sheet` property of `<style>` / `<link>` elements return a minimal CSSOM (Issue #490): `cssRules` (raw `cssText` per rule), `insertRule` / `deleteRule` (rewriting the `<style>` text so the rules take effect), `ownerNode`, `href`, `disabled` and `media`. A parsed `<style>` element is not part of the node tree, so its sheet's `ownerNode` is `null`, and the rules of an external `<link>` sheet start empty.
- **Implemented with differences**: `document.write()` / `writeln()` append the parsed markup to the end of the body (scripts run after parsing, so there is no parser insertion point), and scripts inside the written markup do not run. Without `document.open()` the document is not cleared. `document.open()` (on every HTML document, including `createHTMLDocument` documents) keeps the `html` / `head` / `body` skeleton and empties `head` and `body` instead of removing every node, and `document.close()` only ends the open state. In a document with no browsing context, scripts written into it are marked already started and never run, even after being moved or cloned into the page (Issue #907).
- **Implemented with differences**: `MessageChannel` / `MessagePort` work only within the same script context (`MessagePort` is exposed as a global whose constructor throws `Illegal constructor`; its prototype has `postMessage` / `start` / `close` / `dispatchEvent`, each port carries `addEventListener` / `removeEventListener`, and `port instanceof MessagePort` holds): data is passed by reference (no structured clone), the transfer list is ignored, and `ports` on the event is always empty. A port starts delivering on `start()`, an `onmessage` assignment, or a `message` listener; delivery runs as tasks, one message per task (Issue #569).
- **Implemented with differences**: a script-inserted `<link>` with `rel="stylesheet"` (not `alternate`) or `rel="preload"` with `as="style"` (or no `as`) gets `load` / `error` events after the session fetches its `href`, but the fetched CSS is not applied to layout (CSS that the page loader inlined is unaffected). `href` changes after insertion are not tracked (Issue #569).
- **Implemented with differences**: a script-inserted `<script>` runs with `document.currentScript` set to the element, and an external one gets a `load` event after it executes (even if it threw) or an `error` event when its fetch fails; inline scripts get no `load` event, as in browsers (Issue #569).
- **`navigator`**: `sendBeacon()` is implemented as a fire-and-forget POST (http/https only, body up to 64 KiB, credentials mode `include` as in the Beacon specification); it returns `true` once the request is accepted, and the outcome is never reported to the script
- **`URLSearchParams`**: `sort()` (`append()`, `delete()`, `set()`, `entries()`, `keys()`, `values()`, `forEach()` and `[Symbol.iterator]` are implemented)
- **`XMLHttpRequest`**: `"arraybuffer"` and `"blob"` for `responseType`, `upload`. `responseType = "document"` and `responseXML` are implemented (Issue #907): an XML response is parsed for `""` and `"document"`, an HTML response only for `"document"`, and its scripts never run; a malformed XML response gives a `parsererror` document instead of `null`. Besides http/https, `data:` URLs can be requested; they are decoded locally with no network access, while `file:` and other schemes stay rejected

Implemented with differences from the spec: `innerText` is an alias of `textContent` (no layout-aware line breaks or visibility handling), `children` returns a live `HTMLCollection` (as do the `getElementsBy*` queries; `childNodes` returns the node's one persistent live `NodeList`), `attributes` returns the element's one persistent live `NamedNodeMap` in attribute list order, `getAttributeNames()` returns a snapshot array of the attribute names in that same order, and `dataset` is a live view over the `data-*` attributes. Form controls resolve their form owner (the `form` attribute, else the nearest ancestor `form`), `checkValidity()` / `reportValidity()` on controls and forms evaluate the value-missing constraint, and `new FormData(form)` seeds its entries from the form (Issue #866). Elements are also reachable as named properties of `window` — by `id` for any element, and by `name` for `a` / `applet` / `area` / `embed` / `form` / `frameset` / `img` / `object` — resolved when the session starts; elements added later are not picked up (Issue #866). (Inventory verified by probe in Issue #248; `TestUnsupportedInventory248` guards this list.)
