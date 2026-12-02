# Unsupported HTML Tags, CSS Properties, and JS Objects

[日本語版 / Japanese](unsupported-ja.md)

This document lists the major HTML tags, CSS properties, and JavaScript objects (Web APIs) that are **not currently implemented** in `asagao-browser` (the `html2pdf-go` layout engine, the Gio viewer in `cmd/gio-viewer`, and the JavaScript runtime in `internal/scripting` enabled with `-tags asagao_js`).

For what is already supported, see the [Support Reference](reference.md) and [Building a Browser](building-a-browser.md).

---

## 1. Unsupported HTML tags

Elements that have no special handling in the built-in (UA) stylesheet (`internal/css/cascade.go`) or the layout engine (`internal/layout/`) are rendered as `display: inline` text, just like unknown elements (elements with `display: none` are hidden). Below are standard HTML elements that are currently unimplemented or lack their element-specific rendering and behavior.

### Document metadata

| Tag | Current status / missing behavior |
|---|---|
| `<base>` | Resolving relative URLs against a base URL is not supported. |
| `<link>` (other than `rel="stylesheet"`) | `icon`, `preload`, `preconnect`, `canonical`, `alternate`, etc. are ignored. |
| `<meta>` (other than `author` / `description` / `keywords`) | `viewport`, `http-equiv="refresh"`, OGP, etc. are not supported. |

### Sections and heading groups

| Tag | Current status / missing behavior |
|---|---|
| `<main>`, `<nav>`, `<aside>`, `<search>` | No UA rule sets `display: block` (treated as inline). |
| `<hgroup>` | No UA styling or heading-group behavior (treated as inline). |

### Grouping, lists, and description lists

| Tag | Current status / missing behavior |
|---|---|
| `<dl>`, `<dt>`, `<dd>` | No block layout or indentation for description lists (treated as inline). |
| `<figure>`, `<figcaption>` | No block layout or margins (treated as inline). |
| `<menu>` | Not laid out as a list with markers (treated as inline). |

### Text semantics, ruby, and bidi

| Tag | Current status / missing behavior |
|---|---|
| `<s>`, `<del>`, `<strike>` | Strikethrough (`line-through`) is not supported. |
| `<mark>` | Highlight background color is not supported. |
| `<small>` | Smaller font size is not applied. |
| `<sub>`, `<sup>` | Subscript/superscript font scaling and vertical offset are not supported. |
| `<q>` | Automatic quotation marks are not inserted. |
| `<abbr>`, `<time>`, `<data>` | No special styling, tooltips, or dedicated behavior. |
| `<bdi>`, `<bdo>` | Bidirectional text (BiDi) isolation and override are not supported. |
| `<wbr>` | Line-break opportunity hints are not supported. |
| `<ruby>`, `<rt>`, `<rp>` | Ruby annotation layout is not supported. |

### Auxiliary table elements

| Tag | Current status / missing behavior |
|---|---|
| `<caption>` | Has `display: table-caption` in the UA stylesheet, but is ignored by the table layout and not drawn. |
| `<colgroup>`, `<col>` | Column-group and column-level styles and widths are ignored. |

### Embedded content, media, and graphics

| Tag | Current status / missing behavior |
|---|---|
| `<svg>` | Inline `<svg>` elements have `display: none` in the UA stylesheet and are not drawn (only SVG referenced via `<img>` or `background-image` is rasterized). |
| `<math>` | MathML layout is not supported. |
| `<canvas>` | 2D / WebGL drawing contexts and canvas surfaces are not supported. |
| `<picture>`, `<source>` | Responsive image and media source selection is not supported. |
| `<video>`, `<audio>`, `<track>` | Video/audio playback, media controls, and caption tracks are not supported. |
| `<map>`, `<area>` | Image maps and clickable areas are not supported. |
| `<object>`, `<embed>` | Have `display: none` in the UA stylesheet; external object embedding is not supported. |
| `<portal>`, `<fencedframe>` | Embedded browsing contexts are not supported. |

### Forms

| Tag | Current status / missing behavior |
|---|---|
| `<fieldset>`, `<legend>` | Border and legend rendering are not supported (only `disabled` handling in `internal/form` is implemented). |
| `<label>` | Clicking to focus or toggle the associated control is not supported. |
| `<optgroup>` | Group headings inside dropdowns are not rendered (only `disabled` handling in `internal/form` is implemented). |
| `<datalist>` | Autocomplete suggestion UI is not supported (only submission exclusion in `internal/form` is implemented). |
| `<output>` | Dedicated calculation-output behavior is not supported. |
| `<progress>`, `<meter>` | Graphical progress bar and meter rendering are not supported. |

> Notes:
> - `<form>` submission logic is implemented in `internal/form`, but `<form>` has no `display: block` rule in the UA stylesheet.
> - `<input>` supports `text`, `search`, `password`, `email`, `url`, `tel`, `number`, `checkbox`, `radio`, `submit`, `reset`, `button`, `image`, and `hidden`. `date`, `datetime-local`, `month`, `week`, `time`, `color`, and `range` have no dedicated UI and are drawn as text fields; `file` has no file-picker UI yet.

### Interactive elements, Web Components, and scripts

| Tag | Current status / missing behavior |
|---|---|
| `<details>`, `<summary>` | Disclosure widget toggle UI and marker are not supported. |
| `<slot>` | Shadow DOM slot projection is not supported. |
| `<dialog>` (modal features) | Only `open`-attribute toggling between `display: none` and `block` is supported. Modal positioning, `::backdrop`, and `showModal()` / `close()` APIs are not supported. |
| `<template>` (JS API) | Hidden via `display: none` in the UA stylesheet, but `template.content` (`DocumentFragment`) is not implemented. |
| `<script type="module">` | ES module loading and `import` / `export` are not supported. |

---

## 2. Unsupported CSS properties

The authoritative list of supported properties is in `internal/css/supported.go` and `internal/css/style.go`. Any property not listed there is ignored during styling (and reported by `-warn`). Below are the major unsupported CSS properties.

### Box model, sizing constraints, and overflow

| Category | Unsupported properties |
|---|---|
| Box sizing and size constraints | `box-sizing`, `min-width`, `max-width`, `min-height`, `max-height`, `aspect-ratio` |
| Height (partial) | `height` (works on `img`, `iframe`, and as a minimum row height on table cells, but is ignored on regular blocks) |
| Overflow and clipping | `overflow`, `overflow-x`, `overflow-y`, `overflow-clip-margin`, `clip`, `clip-path`, `resize` |
| Containment | `contain`, `content-visibility` |
| Logical properties | `inline-size`, `block-size`, `min-inline-size`, `max-inline-size`, `min-block-size`, `max-block-size`, `margin-inline`, `margin-inline-start`, `margin-inline-end`, `margin-block`, `margin-block-start`, `margin-block-end`, `padding-inline`, `padding-inline-start`, `padding-inline-end`, `padding-block`, `padding-block-start`, `padding-block-end`, `inset`, `inset-inline`, `inset-block`, `border-inline-*`, `border-block-*`, `border-start-start-radius`, etc. |

### Layout and positioning

| Category | Unsupported properties / values |
|---|---|
| Positioning | `position` (`relative`, `absolute`, `fixed`, `sticky`), `top`, `right`, `bottom`, `left`, `z-index` |
| Unsupported `display` values | `inline-block`, `flex`, `inline-flex`, `grid`, `inline-grid`, `contents`, `flow-root`, `table-column`, `table-column-group`, `table-header-group`, `table-footer-group` (all treated as inline) |
| Flexbox | `flex`, `flex-direction`, `flex-wrap`, `flex-flow`, `flex-grow`, `flex-shrink`, `flex-basis`, `order` |
| CSS Grid | `grid`, `grid-template`, `grid-template-columns`, `grid-template-rows`, `grid-template-areas`, `grid-auto-columns`, `grid-auto-rows`, `grid-auto-flow`, `grid-column`, `grid-column-start`, `grid-column-end`, `grid-row`, `grid-row-start`, `grid-row-end`, `grid-area` |
| Box alignment and gaps | `justify-content`, `justify-items`, `justify-self`, `align-content`, `align-items`, `align-self`, `place-content`, `place-items`, `place-self`, `gap`, `row-gap`, `column-gap` |
| Multi-column | `columns`, `column-count`, `column-width`, `column-rule`, `column-rule-width`, `column-rule-style`, `column-rule-color`, `column-span`, `column-fill` |

### Fonts, text, and writing modes

| Category | Unsupported properties |
|---|---|
| Font details | `font` (shorthand), `font-variant`, `font-variant-*`, `font-stretch`, `font-feature-settings`, `font-variation-settings`, `font-kerning`, `font-optical-sizing`, `font-size-adjust`, `font-synthesis` |
| Spacing | `letter-spacing`, `word-spacing`, `tab-size` |
| Text formatting | `text-indent`, `text-transform`, `text-overflow`, `text-shadow`, `text-align-last`, `text-justify`, `text-wrap` |
| Text decoration details | `text-decoration-color`, `text-decoration-style`, `text-decoration-thickness`, `text-decoration-skip-ink`, `text-underline-offset`, `text-underline-position`, `text-emphasis`, `text-emphasis-*` (also `line-through` and `overline` on `text-decoration`) |
| Whitespace and wrapping | `white-space`, `word-break`, `overflow-wrap` (`word-wrap`), `line-break`, `hyphens` |
| Vertical alignment | `vertical-align` |
| Writing modes and direction | `direction`, `unicode-bidi`, `writing-mode`, `text-orientation`, `text-combine-upright` |
| Pagination (lines) | `widows`, `orphans` |

### Visual effects, backgrounds, and borders

| Category | Unsupported properties |
|---|---|
| Opacity and visibility | `opacity`, `visibility` |
| Shadows and outlines | `box-shadow`, `outline`, `outline-width`, `outline-style`, `outline-color`, `outline-offset` |
| Background details | `background-attachment`, `background-clip`, `background-origin`, `background-blend-mode` (multiple layers, gradients, `background-repeat` `space` / `round`, and edge-offset `background-position` syntax are also unsupported) |
| Border images | `border-image`, `border-image-source`, `border-image-slice`, `border-image-width`, `border-image-outset`, `border-image-repeat` |
| Blending, filters, and masking | `mix-blend-mode`, `isolation`, `filter`, `backdrop-filter`, `mask`, `mask-image`, `mask-mode`, `mask-repeat`, `mask-position`, `mask-size`, `mask-origin`, `mask-clip`, `mask-composite` |
| UI colors | `accent-color`, `color-scheme`, `caret-color` |

### Transforms, animations, and transitions

| Category | Unsupported properties |
|---|---|
| Transforms | `transform`, `transform-origin`, `transform-style`, `transform-box`, `perspective`, `perspective-origin`, `backface-visibility`, `translate`, `rotate`, `scale` |
| Transitions | `transition`, `transition-property`, `transition-duration`, `transition-timing-function`, `transition-delay`, `transition-behavior` |
| Animations | `animation`, `animation-name`, `animation-duration`, `animation-timing-function`, `animation-delay`, `animation-iteration-count`, `animation-direction`, `animation-fill-mode`, `animation-play-state`, `animation-composition` |
| Optimization hints | `will-change` |

### Tables, lists, replaced elements, and generated content

| Category | Unsupported properties |
|---|---|
| Tables | `border-collapse`, `border-spacing`, `table-layout`, `caption-side`, `empty-cells` |
| Lists | `list-style`, `list-style-type`, `list-style-position`, `list-style-image` |
| Replaced elements | `object-fit`, `object-position`, `image-rendering` |
| Generated content and counters | `content`, `quotes`, `counter-reset`, `counter-increment`, `counter-set` |

### User interaction and scrolling

| Category | Unsupported properties |
|---|---|
| Pointer, selection, and appearance | `cursor`, `pointer-events`, `user-select`, `appearance`, `touch-action` |
| Scrolling | `scroll-behavior`, `scroll-margin`, `scroll-margin-*`, `scroll-padding`, `scroll-padding-*`, `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop`, `overscroll-behavior`, `overscroll-behavior-*`, `scrollbar-width`, `scrollbar-color`, `scrollbar-gutter` |

### Related unsupported CSS syntax and features

- **Custom properties and functions**: `--*`, `var()`, `calc()`, `min()`, `max()`, `clamp()`, `attr()`, `env()`, `linear-gradient()`, `radial-gradient()`, `conic-gradient()`
- **Cascade and keywords**: `!important` (stripped from values with no effect on priority), `inherit`, `initial`, `unset`, `revert`, `all`
- **Selectors**: attribute selectors (`[type=text]`, etc.), pseudo-classes (`:hover`, `:focus`, `:first-child`, `:nth-child()`, `:not()`, `:is()`, `:where()`, `:has()`, etc.), pseudo-elements (`::before`, `::after`, `::placeholder`, `::backdrop`, etc.), combinators (`>`, `+`, `~`)
- **At-rules**: `@media`, `@supports`, `@import`, `@font-face`, `@keyframes`, `@layer`, `@container`, `@property`, `@scope`, `@counter-style`, named `@page` rules and margin boxes (`@top-center`, etc.)
- **Colors and units**: `hsl()`, `hsla()`, `hwb()`, `lab()`, `lch()`, `oklab()`, `oklch()`, `color-mix()`, `currentColor`, CSS named colors beyond the 27 implemented names, viewport units (`vw`, `vh`, `vmin`, `vmax`, `svh`, `dvh`, `lvh`, etc.), `ch`, `ex`, `pc`, `fr`, `cqw`, `cqh`

---

## 3. Unsupported JavaScript objects and Web APIs

JavaScript runs on `goja` when built with `-tags asagao_js` (disabled in default builds). Currently implemented globals and APIs are `window`, `document`, `Node`, `Element`, `HTMLElement`, `HTML*Element` (prototypes for `instanceof`), `console`, `screen`, `location` (read-only), `navigator` (basic info only), `performance`, `localStorage`, `sessionStorage`, `XMLHttpRequest`, `fetch`, `crypto` (partial), `URL`, `URLSearchParams` (read-only), and timers (`setTimeout` / `setInterval`).

Below are the major JavaScript objects, constructors, and Web APIs that are not currently implemented.

### Fetch, networking, and real-time communication

| Object / API | Current status / missing behavior |
|---|---|
| `Headers`, `Request`, `Response` | Global constructors are not implemented (`fetch()` returns a response object, but `blob()`, `formData()`, `clone()`, and `body` streams are not supported). |
| `AbortController`, `AbortSignal` | Request cancellation for `fetch`, etc. is not implemented. |
| `FormData` | Constructing form data for `fetch` / `XMLHttpRequest` is not implemented. |
| `WebSocket` | Bidirectional WebSocket connections are not implemented. |
| `EventSource` | Server-Sent Events (SSE) are not implemented. |
| `WebTransport` | HTTP/3 bidirectional transport is not implemented. |
| `RTCPeerConnection`, `RTCDataChannel`, `RTCSessionDescription` | WebRTC is not implemented. |

### Binary data, encoding, streams, and files

| Object / API | Current status / missing behavior |
|---|---|
| `TextEncoder`, `TextDecoder` | Character encoding conversion (UTF-8, etc.) is not implemented. |
| `Blob`, `File`, `FileList`, `FileReader` | Binary blob and file-reading APIs are not implemented. |
| `ReadableStream`, `WritableStream`, `TransformStream`, `ByteLengthQueuingStrategy`, `CountQueuingStrategy` | Streams API is not implemented. |
| `CompressionStream`, `DecompressionStream` | gzip / deflate compression streams are not implemented. |
| `atob()`, `btoa()` | Global Base64 encode/decode functions are not implemented. |
| `structuredClone()` | Structured cloning function is not implemented. |

### DOM, events, observers, and CSSOM

| Object / API | Current status / missing behavior |
|---|---|
| `Event`, `CustomEvent`, `MouseEvent`, `KeyboardEvent`, `InputEvent`, `FocusEvent`, `PointerEvent`, `TouchEvent`, `WheelEvent`, `SubmitEvent`, `ProgressEvent`, `ErrorEvent`, `MessageEvent`, `HashChangeEvent`, `PopStateEvent`, `StorageEvent` | Event constructors are not implemented (`dispatchEvent()` is also unimplemented; supported events are limited to `click`, `submit`, `DOMContentLoaded`, `load`, and XHR events). |
| `EventTarget` | Constructor is not implemented. |
| `DocumentFragment`, `Text`, `Comment`, `Attr`, `NamedNodeMap`, `NodeList`, `HTMLCollection`, `DOMTokenList`, `DOMStringMap` | Constructors and dedicated collection types are not implemented (`querySelectorAll`, etc. return static arrays; `element.dataset` is a live view over the `data-*` attributes). |
| `DOMParser`, `XMLSerializer` | Parsing and serializing HTML/XML strings from JS is not implemented. |
| `Range`, `Selection`, `TreeWalker`, `NodeIterator`, `XPathEvaluator` | Selection, tree traversal, and XPath APIs are not implemented. |
| `MutationObserver`, `IntersectionObserver`, `ResizeObserver`, `PerformanceObserver`, `ReportingObserver` | Observer APIs are not implemented. |
| `ShadowRoot`, `CustomElementRegistry` (`customElements`) | Web Components (Shadow DOM and Custom Elements) are not implemented. |
| `DOMException`, `DOMRect`, `DOMRectReadOnly`, `DOMPoint`, `DOMMatrix` | Constructors are not implemented (`getBoundingClientRect()` returns a stub object with all fields set to `0`). |
| `CSS`, `CSSStyleSheet`, `CSSRule`, `CSSStyleRule`, `CSSStyleDeclaration`, `MediaQueryList` | CSSOM constructors as well as `window.getComputedStyle()` and `window.matchMedia()` are not implemented. |

### Navigation, history, window, and scheduling

| Object / API | Current status / missing behavior |
|---|---|
| `history` / `History` | `pushState`, `replaceState`, `back`, `forward`, `go`, `state`, etc. are not implemented. |
| `BroadcastChannel`, `MessageChannel`, `MessagePort` | Cross-context messaging is not implemented. |
| Window manipulation functions | `open()`, `close()`, `postMessage()`, `alert()`, `confirm()`, `prompt()`, `print()`, `scrollTo()`, `scrollBy()`, `focus()`, `blur()` are not implemented. |
| Scheduling functions | `requestAnimationFrame()`, `cancelAnimationFrame()`, `requestIdleCallback()`, `cancelIdleCallback()`, `queueMicrotask()` are not implemented. |

### Storage and caching

| Object / API | Current status / missing behavior |
|---|---|
| `indexedDB` (`IDBFactory`, `IDBDatabase`, `IDBTransaction`, `IDBObjectStore`, `IDBRequest`, etc.) | IndexedDB is not implemented. |
| `caches` (`CacheStorage`, `Cache`) | Cache API is not implemented. |
| `cookieStore` (`CookieStore`) | Cookie Store API is not implemented (`document.cookie` is also unimplemented). |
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
| `CanvasRenderingContext2D`, `Path2D`, `ImageData`, `ImageBitmap`, `OffscreenCanvas` | Canvas 2D API is not implemented. |
| `WebGLRenderingContext`, `WebGL2RenderingContext`, `GPU` | WebGL and WebGPU are not implemented. |
| `Image`, `Audio` | `new Image()` and `new Audio()` constructors are not implemented. |
| `AudioContext`, `OfflineAudioContext`, `AudioNode` | Web Audio API is not implemented. |
| `MediaStream`, `MediaRecorder`, `MediaSource`, `SpeechSynthesis`, `SpeechRecognition` | Media capture, streaming, and speech APIs are not implemented. |
| `SVGElement` and `SVG*Element` interfaces | SVG DOM interfaces are not implemented. |
| `Animation`, `DocumentTimeline` | Web Animations API is not implemented. |

### Devices, permissions, credentials, and notifications

| Object / API | Current status / missing behavior |
|---|---|
| `Clipboard` (`navigator.clipboard`) | Clipboard read/write API is not implemented. |
| `Geolocation` (`navigator.geolocation`) | Geolocation API is not implemented. |
| `Permissions` (`navigator.permissions`) | Permissions API is not implemented. |
| `MediaDevices` (`navigator.mediaDevices`) | Camera and microphone enumeration/capture is not implemented. |
| `CredentialsContainer` (`navigator.credentials`), `PublicKeyCredential` | Credential Management and WebAuthn are not implemented. |
| `Notification` | Desktop Notifications API is not implemented. |
| `Gamepad`, `BatteryManager`, `WakeLock`, `Bluetooth`, `USB`, `HID`, `Serial`, `MIDIAccess` | Hardware and sensor Web APIs are not implemented. |

### Unimplemented parts of Web Crypto

| Object / API | Current status / missing behavior |
|---|---|
| `Crypto`, `SubtleCrypto`, `CryptoKey` | Constructors are not implemented. |
| `crypto.subtle` (other than `digest`) | `encrypt`, `decrypt`, `sign`, `verify`, `generateKey`, `deriveKey`, `deriveBits`, `importKey`, `exportKey`, `wrapKey`, `unwrapKey` are not implemented. |

### ECMAScript built-in objects (goja limitations)

| Object | Current status / missing behavior |
|---|---|
| `Intl` (`Intl.DateTimeFormat`, `Intl.NumberFormat`, `Intl.Collator`, `Intl.PluralRules`, `Intl.RelativeTimeFormat`, `Intl.Segmenter`, etc.) | ECMAScript Internationalization API (ECMA-402) is not implemented. |
| `WeakRef`, `FinalizationRegistry` | Weak references and finalization registries are not implemented. |
| `SharedArrayBuffer`, `Atomics` | Shared memory and atomic operations are not implemented. |

### Notable unimplemented members on existing objects

- **`document`**: `cookie`, `referrer`, `readyState`, `visibilityState`, `hidden`, `activeElement`, `forms`, `images`, `links`, `scripts`, `styleSheets`, `getElementsByClassName()`, `getElementsByName()`, `createDocumentFragment()`, `createComment()`, `createElementNS()`, `write()`, `writeln()`, `hasFocus()`
- **`Element` / `Node`**: `outerHTML`, `innerText`, `children`, `childNodes`, `firstChild`, `lastChild`, `firstElementChild`, `lastElementChild`, `nextSibling`, `previousSibling`, `nextElementSibling`, `previousElementSibling`, `matches()`, `closest()`, `contains()`, `cloneNode()`, `replaceChild()`, `replaceWith()`, `append()`, `prepend()`, `before()`, `after()`, `insertAdjacentHTML()`, `insertAdjacentElement()`, `getElementsByClassName()`, `attributes`, `getAttributeNames()`, `dataset`, `focus()`, `blur()`, `click()`, `dispatchEvent()`
- **`location`**: assigning `href`, `assign()`, `replace()`, `reload()` (all log a warning only and do not navigate)
- **`navigator`**: `sendBeacon()` (logs a warning only and returns `false`)
- **`URLSearchParams`**: `append()`, `delete()`, `set()`, `sort()`, `entries()`, `keys()`, `values()`, `forEach()`, `[Symbol.iterator]` (currently read-only methods only)
- **`XMLHttpRequest`**: `"arraybuffer"`, `"blob"`, and `"document"` for `responseType`, `responseXML` (always `null`), `upload`
