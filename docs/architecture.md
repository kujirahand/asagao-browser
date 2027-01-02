# Architecture

[日本語版](architecture-ja.md)

html2pdf-go is an engine that converts HTML+CSS into PDF using pure Go only. The pipeline below is implemented; the supported range and limitations are described later in this document.

## Pipeline

```
HTML
  │
  ▼
dom      Parse HTML and build the document tree
  │
  ▼
css      Apply stylesheets (selector matching → cascade → computed styles)
  │
  ▼
layout   Box tree generation → block/table layout → pagination
  │
  ▼
render   Convert the laid-out pages into drawing operations
  │
  ▼
pdf      Write PDF objects and content streams
  │
  ▼
PDF
```

The `text` package is used by `layout` and `render` for font measurement and line breaking.

The print preparation resolves dimensions and margins from the unnamed and named `@page` rules. Explicit `Options` and CLI values take precedence; the unnamed defaults are A4 and a margin of zero. When `page` changes in normal block flow, layout partitions its child traversal into runs that reflow at their own page widths while retaining the original nodes and sharing resource budgets.

After layout, `pagesetup` adds explicit headers and footers and CSS margin boxes with the final page count; PDF and paginated PNG / SVG share the result. Explicit headers and footers stay in physical points regardless of `Scale`.

The Gio browser lays the page out at the width of its window rather than at A4 (Issue #347). The page area in CSS px (one CSS px per dp, at least 320px wide) becomes the layout width and the screen media size; it also reaches scripts as `innerWidth` / `innerHeight` and `screen.width` / `height`. When the window size changes and stays unchanged for 150 ms, the viewer lays the page out again, keeps the scroll position as the same fraction of the page, and fires `resize` on `window`. Pages loaded later start with the current window size. Continuous headless rendering, lint and the headless driver keep the A4 width.

The Gio browser has tabs (Issue #399). Each tab is a `browserState` of its own (page, history, scroll position, form state, script session and load channel); the window keeps the tab list (`tabSet` in `internal/viewer/tabs.go`), the shared toolbar and the console. Only the front tab writes the URL field and the window title and takes user input. Background tabs keep their script sessions running and still receive their load results, script navigations and meta refreshes; a relayout their scripts cause happens when they come to the front, and a JavaScript dialog they open is shown then. Each tab has its own `sessionStorage` (a `webstorage.Store.SessionScope`, kept across navigations and reloads in that tab), while `localStorage` stays shared per origin. A tab that has no page yet (its first load is in flight or failed) shows that state in the page area; the tab bar and toolbar stay usable. When many tabs share a narrow strip, background tabs drop their close button and every tab keeps its drawing and click areas inside its own rectangle. A new tab opens `about:blank` (an empty document without scripts). `target="_blank"` and `window.open` are not supported yet.

The Gio browser shows a web page before all of its files have arrived (Issue #989). It passes `Request.OnPartial` to netload, which reports snapshots of the page while `Load` is running: the first one 100 ms after the last stylesheet arrived (or 3 seconds into the load if a stylesheet is still missing), then at most one per second as more files land, and a last one when the downloads are over but the scripts still have to run. A snapshot is localized from a fresh parse of the HTML, so it never touches the tree the load is working on. An image that has not arrived keeps its place when it has `width` and `height` attributes and takes no space otherwise. The viewer lays each snapshot out without scripts (a preview, `internal/viewer/preview.go`) and replaces it with the finished page, which is loaded and scripted exactly as before, keeping the single history entry and the reading position: the element at the top of the viewport is found again in the new document, by its place in the tree or by its unique text, and the page is scrolled by as much as it moved (`internal/viewer/preview_anchor.go`). The match uses a copy of the tree taken at layout time, because scripts may be editing the live one. Images without a size that arrive above it therefore do not push the text away; a page still at its top stays there. A page waits for a pressed pointer to be released before it replaces another, so a click or drag in progress is not cut off. Frame documents appear in a preview as each one arrives. Links clicked in a preview are followed when the load finishes; its text fields are read-only, and form submission and saving are ignored, because the finished page would lose the input. A web page given on the command line also loads in the already open window, so a failure is shown there instead of ending the process. The conversions, `asagao render` and the headless driver do not use snapshots.

A page's scripts keep running on the session's goroutine while the UI goroutine shows the page, so everything its first display needs from the DOM (form controls and their state, click targets, deferred images, element boxes) is read during the load, inside the same `Session.Sync` as the layout (`internal/viewer/prepare.go`, Issue #1003). Putting the page on screen then neither reads the DOM nor waits for the session: waiting would hold up the display, because a script may be blocked in a dialog. A change a script makes in between raises the session's job count and causes a relayout. CI runs the viewer's tests under the race detector (`just test-race`).

Other UI work does wait for the session: dispatching a click, laying the page out again, reporting a new window size. The script it waits for may call `alert`, `confirm` or `prompt`, which in turn waits for the user, and only the UI goroutine can show the dialog and take the answer. To avoid that deadlock, the viewer registers its own way of waiting with `Session.SetHostWait` (`internal/viewer/modal_wait.go`, Issue #1004). When a dialog comes up during a wait, the UI goroutine runs a small event loop of its own that shows the dialog over the last frame and takes the answer, until the call it waits for returns; then the interrupted frame continues. While a dialog is open, a relayout for script changes is put off until the script's job has ended. Leaving a page or closing the window cancels the open dialog, and later ones of that page get the default answer without being shown.

The Gio browser defers `<img loading="lazy">` images (Issue #358). Its page loads pass `LazyImages` to netload, which skips those downloads, points each such image at a transparent placeholder with the default replaced-element size (300×150) and records the original URL in a `data-asagao-lazy-src` attribute and in `Document.Deferred`. An image with `width`/`height` attributes keeps a reserved box from those attributes; one without them is laid out again at its real size once fetched, so its surroundings can shift. When scrolling brings an image within two viewport heights of the visible range, the viewer downloads it through `Document.FetchDeferred`, points the DOM node at the downloaded file and lays the page out again. Saving the page as PDF or PNG first fetches every remaining deferred image. The conversions, `asagao render`, `asagao lint` and the headless driver keep the eager behaviour: they fetch every image up front, so their output is unchanged.

The Gio browser records and caches page drawing operations in bands of about 258 pt (the band boundaries are snapped to integer device pixels at the current display scale, so an image crossing a boundary gets no seam line; Issues #461 and #801). Each frame draws only bands intersecting the viewport at the final scroll position, then draws the text selection highlight and interactive controls over the page content.

In the Gio browser, image decoding runs off the frame loop (Issue #495). Decoded images live in a cache owned by the Renderer and shared across layouts and tabs, with LRU eviction once the total exceeds a pixel budget (48M pixels; a single image larger than the budget is still kept, and bands already recorded keep referencing their images, so the budget bounds the cache itself rather than total image memory); SVG rasterizations are cached per display size in the same cache. The viewer enables asynchronous decoding: a band that reaches an undecoded image is recorded without it (the page background shows through), the decode proceeds in the background with at most four concurrent jobs, and when a decode completes the window is invalidated so the next frame drops only the bands containing finished images and re-records them. Images within two viewport heights of the visible range are prefetched, so most bands are already decoded when first drawn. Conversions, `asagao render` and the headless driver keep synchronous decoding, so their output never misses an image. Images are still decoded at full resolution; decoding at display size is future work.

To verify image caching, asynchronous decoding, and lazy-load fast paths numerically, `Renderer.ImageStats` exposes a snapshot of the shared image cache counters: decodes started (total and asynchronous), completed and failed, cache hits and misses, LRU evictions (count and pixels), current cached pixels, and total decode time (Issue #495 stage D). The viewer also counts relayouts (with total duration) and lazy-image fast-path vs. relayout batches, and prints a one-line session metrics summary to standard error when the window closes if any counter is non-zero.

The Gio browser rescales mouse wheel input and supports keyboard scrolling (Issue #469). Gio reports one wheel notch as 10 dp; over the page area the viewer converts whole notches to 60 dp each, while continuous deltas that are not whole notches (trackpads, high-resolution wheels) get scroll acceleration by magnitude: the multiplier rises smoothly from 1 for tiny movements to 3 for a delta of one notch unit or more. Passing continuous deltas through at 1:1 turned out to leave macOS trackpad scrolling far too slow on long pages, because almost no macOS delta is a whole notch (Issue #469). While a text editor has focus the wheel is left alone, so text areas keep their own wheel handling. The wheel handler is registered pass-through, so it never blocks clicks on links and other page elements (Issue #480). End, Home, PageUp, PageDown, Space and the arrow keys scroll the page instead of being forwarded to page scripts, unless a text editor has focus or a dialog is open.

The viewer uses the same page coordinate system for link hit testing and
text selection. A range can span multiple layout pages, with the viewport
scrolling when a drag approaches its edge. The selection indexes rendered text runs in
visual line order and uses the renderer’s glyph advances for rune offsets.
Rendered form control values have their own interaction. The viewer keeps
the highlight outside the band cache, and rebuilding the layout clears
the selection. Layout items carry the computed selection eligibility and
colors used by the overlay.

Inline SVG keeps its DOM node for CSS matching and hit testing. Layout adapts its vector markup to a data URI and uses the same bounded image pipeline as external SVG images.

Named grid layout resolves area positions before measuring items. Column widths come from the declared tracks and intrinsic item widths. Rows are sized to fit the items and their spans.

The viewer receives each text control's computed foreground color from layout, including transparency, and uses it for the live editor.

Remote frame documents (Issue #817) are loaded in two stages. The page loader fetches an iframe's http(s) document after the page's own subresources, localizes it with a child localizer that shares the load's file-name map and directory (so cycles and duplicate URLs resolve through the same table), and points the iframe's `src` at the saved file while keeping the original URL in `data-asagao-src`; a load-wide budget of 16 frame documents and the Private Network Access guard bound the fan-out. In a JavaScript build, each fetched frame document then runs in its own scripting session — its own realm, over its own parse of the document — inside the parent session's initial job, and the parent session's job counters and busy state include the frame sessions recursively. The executed frame tree is also serialized into the element's `srcdoc` as a fallback for layouts that run without a session. Since Issue #819 the browsing host instead passes layout a frame hook: for an iframe with a live session, layout calls the hook, the frame document's tree is laid out on the frame session's own loop, and the frame page's form controls are merged into the containing page, so the viewer edits and clicks them like any other control. Host calls carrying a node route by tree ownership to the owning sub-session, and a host `Sync` parks every sub-session for its duration — a parked session's loop runs only host work handed to it — so reading frame trees during a layout cannot race frame script jobs. A frame the loader did not fetch (a local file, a `srcdoc`, a failed fetch) keeps the earlier behavior.

In JavaScript-enabled builds, the page loader localizes module entry scripts through the existing resource path. The scripting session runs module scripts after classic scripts as real ES modules: each entry is parsed with `jswani.ParseModule`, linked and evaluated. A module loader resolves static imports and dynamic `import()` to absolute URLs (relative to the importing module, bare specifiers through the document's import map), fetches them with the session's HTTP client under the Private Network Access guard, and caches one module record per resolved URL so a shared module runs once.

When a script inserts a `<link>` element into the connected document whose `rel` is `stylesheet` (not `alternate`) or `preload` with `as` absent or `style`, the session fetches the `href` with the session's HTTP client (one fetch per URL per session, shared by every link waiting on it; `data:` URLs need no fetch) and delivers a `load` event (or `error` on failure) to the element as its own task on the event loop. The window `load` event waits for these deliveries. The fetched CSS is not applied to layout; only the event is delivered, and `href` changes after insertion are not tracked. This lets code that waits for stylesheet load events, such as React 19's suspensey commit, proceed (Issue #569).

A script element a script inserts runs with `document.currentScript` pointing at the element, exactly as a parser-inserted script does: inline scripts execute synchronously inside the inserting job, external scripts after their fetch completes (a `data:` URL needs no fetch, but still runs as a later task, except for a parser-blocking script of a streaming insertion method), and the previous value is restored afterwards (including across nested insertions). An external dynamic script then receives a `load` event (even if its code threw; the fetch succeeded), and a failed fetch delivers `error` instead; both reach `onload` / `onerror` property handlers as well as listeners. Bundler runtimes depend on this lifecycle: Turbopack chunks self-register through `document.currentScript`, and webpack-style loaders wait for the `load` / `error` events (Issue #569, #581). The DOM interface prototypes also carry `Symbol.toStringTag`, so `Object.prototype.toString.call(el)` names the element's interface (`[object HTMLDivElement]`), which libraries use to classify elements.

The viewer overlays a native editor on the measured box of a plaintext editing host. User edits update the DOM text on the script loop before dispatching `input`. Consecutive geometry queries in a script job reuse layout while the DOM and viewport remain the same. IndexedDB snapshots for persistent HTTP(S) profiles are saved at transaction completion. Atomic file replacement and a revision check under a file lock protect committed data from stale writers.

## Package responsibilities

| Package | Responsibility |
|---|---|
| `internal/dom` | Parses HTML and builds the styled document tree (will use `x/net/html` in the future) |
| `internal/css` | CSS parsing, selector matching, the cascade, and computed-style generation |
| `internal/text` | Font loading and measurement, and text shaping (line breaking and line-break rules / kinsoku). Reads sbix bitmaps (Apple Color Emoji) and rasterizes COLR/CPAL v0 layers (Segoe UI Emoji on Windows) for the browser's on-screen backend (`giobackend`). PDF/PNG output uses outline glyphs. |
| `internal/warn` | Optional warning aggregation; `internal/css/supported.go` lists supported CSS and ineffective attributes |
| `internal/layout` | Box tree generation, block/table layout, and pagination |
| `internal/pagesetup` | Resolves page dimensions and margins and adds headers and footers after layout |
| `internal/mdhtml` | Converts Markdown into HTML for rendering, preserving `<pre>` whitespace and replacing task-list checkboxes with text markers |
| `internal/htmlmd` | Converts a parsed HTML document (the DOM after scripts ran) into GitHub-flavored Markdown, keeping headings, lists, tables, links and code blocks; the reverse of `internal/mdhtml` |
| `internal/pagemeta` | Extracts structured metadata (title, meta tags, Open Graph, Twitter cards, links, JSON-LD) from the DOM; used by `asagao render -format structured` |
| `internal/datauri` | Decodes `data:` URIs (base64 / percent-encoded); used by `layout` and `render` as an image source |
| `internal/render` | Renders laid-out pages via the `pdf` package |
| `internal/pdf` | PDF file writing (objects, content streams, and font/image embedding) |

The cascade creates layout-only children for the supported `::before` and `::after` rules. Layout walks these children together with DOM children in drawing order. Generated items retain the originating element as their source, without inserting anything into the DOM.

Layout maps link rectangles and ID and heading positions to pages. Rendering resolves internal links, and the PDF writer emits annotations, bookmarks, and document information. These use the same scale and Y-axis inversion as drawing.

Live values for editable text controls, checkboxes, radio buttons and options are stored on DOM nodes separately from their HTML defaults. Scripting, layout and form submission share that state. The viewer syncs edits before dispatching input events and reuses text editors across layout passes.

Installed font families are indexed by face, including every readable face in a TrueType collection (TTC). Faces loaded from the same collection share the file data. Base-font selection still prefers a collection face whose name contains ` JP` and otherwise uses the first readable face. Building the index reads only each face's table directory, `name` table and the start of its `OS/2` table, not the whole font file, so a page that asks for a named family or a bold or italic face no longer reads every installed font into memory (Issue #635). A face is loaded the first time it is used. If a chosen face then fails to load, it is dropped and the family's next candidate takes its place.

The browser resolves its generic font families at startup of the font set. `syslocale.Detect` determines the language (`[locale] language` in `config.toml`, then `LC_ALL`/`LC_CTYPE`/`LANG`, then the OS API), `fontdefaults.Resolve` walks the embedded OS × language default table (`internal/fontdefaults/defaults.json`) with the user's `[fonts]` mappings taking priority, and the result is applied with `FontSet.SetGenericFamilies`. `FontSet.HasFamily` tells the resolver which candidate names are installed.

The browser UI chrome (tab bar, toolbar, dialogs) is drawn with the same resolved fonts: the viewer builds its Gio text shaper from the font files of the renderer's font set (`FontSet.UIFonts`), so UI text does not depend on Gio's implicit font fallback. If no UI font file can be loaded, the viewer falls back to Gio's default shaper. The collection also includes the OS color emoji font (found the same way as the renderer's emoji font) as its last face, so emoji in tab titles and other UI text are drawn by the emoji font instead of tofu.

## Scale (shrink / enlarge factor)

With `Options.Scale` (`-scale` in the CLI) you can shrink or enlarge the whole content. It is the equivalent of wkhtmltopdf's zoom / smart shrinking and Chrome printToPDF's `scale`. Values of 0 or less are treated as 1.0.

- `layout` lays out on a virtual page of "real page size / Scale", and the returned `Page` has its `Width`/`Height` restored to the real size and carries the `Scale`
- `render` passes `Page.Scale` to `pdf.Page.SetScale`, and `pdf` multiplies coordinates, sizes, line widths, and font sizes by the Scale when drawing (the Y-axis flip uses the real page height)
- When Scale is 1, the result is the same as before

## Supported range for now

For details of the implemented supported range, see [reference.md](reference.md) (Japanese: [reference-ja.md](reference-ja.md)).

It is based on measurements of invoice HTML.

- **Tags**: `h1`, `p`, `div`, `br`, `table`, `tr`, `th`, `td`, `img`, `center`, `ul`, `li`, `ol` (`ul`, `li`, `ol` are not used in invoices, but are included in the initial supported range because they are essential for general documents)
- **Selectors**: `*`, element, `.class`, `#id`, and compounds of them (such as `element.class`, `element#id`, `.class#id`), and descendants (such as `.total td`). Specificity is a triple of (number of IDs, number of classes, number of elements)
- **Properties**: `font-size`, `font-weight`, `font-style`, `font-family` (specified via `FontFile` / `FontFileBold` / `FontFileItalic` / `FontFileBoldItalic`, or by the family name of an installed font), `color`, `background-color`, `background-image`, `background-repeat`, `background-position`, `background-size` (and the `background` shorthand, including `url(...)`), `text-align`, `text-decoration`, `line-height`, `margin` (and each side), `padding` (and each side), `border` (and each side; styles are solid / dashed / dotted / double, and corner rounding uses `border-radius` and the longhands for each corner), `width`, `height` (image size, an `iframe` box, and a table cell's minimum row height), `page-break-before`, `page-break-after`, `page-break-inside`
- **Page box**: unnamed and named `@page` size, margins and single-line margin boxes. Page pseudo-classes are ignored. See [reference.md](reference.md).
- **Units**: The units supported for length-like properties (such as `width`, `height`, `margin`, `padding`, `font-size`) are `px`, `em`, `rem`, `%`, `pt`, `mm`, `cm`, `in`, and a unit-less `0`
  - Conversion basis: 1px = 0.75pt (96dpi → 72pt), 1in = 25.4mm = 72pt
  - `em` is relative to the element's own `font-size` (except that a `font-size` specification itself is relative to the parent element's `font-size`), and `rem` is relative to the root element's `font-size`
  - The basis of `%` differs per property (for `width`-like properties it is the width of the containing block). A percentage `height` is ignored, because the parent height is indefinite

Rows connected by `rowspan` form one pagination unit. The table layout simulates pagination with `pageSim` and redraws the first `thead` in flow coordinates on continuation pages when it fits with the next block. A background image on that heading comes from the same per-URL cache as `<img>`, so repeating the heading does not read the file again.

Before the flow layout starts, a pass over the tree turns every `display: inline` (or `contents`) element whose in-flow content holds a block-level box into a block container, so blocks inside inline wrappers (custom elements, `<a>` around a card) keep their own boxes instead of being flattened into inline text. After layout, the primitives of boxes hidden by `visibility` or by an empty `clip-path` are dropped, so the hidden boxes keep their space but draw nothing; hidden out-of-flow boxes are laid out too, so that scripts can still measure them. The same pass gives every primitive the opacity groups it paints in: the elements with an `opacity` between 0 and 1 whose subtree paints two or more items (a group of one item is folded into that item's alpha). Pagination emits each group as a `ClipItem` pair whose `Opacity` is set, opened outside any overflow clip, so the backends composite the group once: raster through an offscreen layer, PDF through a transparency group Form XObject, SVG through `<g opacity>` and the browser window through a Gio opacity layer.

The browser uses the same flow layout with continuous mode enabled. This mode maps the flow to a single page, sizes it from the flow extent, and disables page breaks and repeated table headings. PDF and PNG keep paginated layout.

## Limitations

- A table row, `rowspan` block or image taller than one page is not split; the overflowing part is not drawn
- Processing time for nested tables grows exponentially with depth, so deeply nested tables are not a good fit
- Table column widths use automatic layout; in a table with no `width` specified, a cell's `%` specification is not used when the column widths fit in total, and is used only when shrinking is required
- Inside a block with `text-align: center`, a table is centered (a difference from browsers)

## Non-goals (initial)

- JavaScript
- flex
- grid with equal-width columns and row-major placement
- float
- position

## Roadmap

| Version | Contents |
|---|---|
| v0 | Text-only rendering |
| v1 | Blocks and borders (including list `ul`/`ol`/`li` markers, numbers, and indentation) |
| v2 | Tables |
| v3 | Images and page breaks |

When JavaScript reads a block element’s geometry, continuous layout runs against the current DOM on the script loop and converts the result to CSS pixels.

Every job, including initial scripts, is judged by the heap growth during that job against the same budget, starting from the heap level when the job began, with an absolute emergency ceiling of four times the budget so a slow cross-job leak is still stopped. When a script exceeds the memory limit, the engine stops it and checks heap usage after garbage collection. It skips the later scripts only if the heap is still at the ceiling, or still above the script's start heap plus the budget — that is, the script itself keeps more than its budget alive. Otherwise it continues with the later scripts. Each initial script runs under the same per-job time budget as other jobs; a script stopped by the time limit does not prevent later scripts from running or `DOMContentLoaded` from firing. This prevents a page whose working set sits slightly above the limit from having every later job interrupted (Issue #496), and a long-lived browser process whose baseline heap (font caches, other tabs, earlier pages) sits above the budget from losing a page's first script and everything after it (Issue #779). The memory watchdog samples the process heap outside the synchronous layout call so it does not count temporary layout allocations while that call is running.

The per-job time limit is delivered in stages (Issue #814). At the limit, the job first receives the timeout as a catchable JavaScript exception (an `Error` named `InterruptError`), so libraries whose recovery code sits in `catch` blocks — React's render loop is the motivating example — can restore their state and continue. If the job is still running after a further grace period equal to the limit, the interrupt escalates to the uncatchable form (`finally` blocks still run), and after a short final grace (1 second or the limit, whichever is smaller) the job is stopped outright. A job's total running time is therefore bounded at twice the limit plus the final grace (11 seconds at the default 5-second limit), and only jobs that catch the first interrupt and keep running consume more than the limit. At the final stage the watchdog keeps re-delivering the interrupt at the final-grace interval until the job ends, so a delivery that was missed — for example because the job was inside a native call while the stages fired — cannot let the job run on. The memory limit is not staged: it interrupts uncatchably at once, because memory is a process-wide resource and a job that caught the interrupt and kept allocating could exhaust it for the whole browser.

`MessageChannel` / `MessagePort` messages are delivered as tasks, not microtasks (Issue #569). Each posted message queues one task on the session's task queue, and the event loop runs one task per turn as its own job, after first servicing host jobs and due timers that are already waiting. A self-reposting handler (such as React's Scheduler) therefore cannot extend a single microtask drain and starve later scripts, timers or network callbacks, and an interrupt inside one handler cannot strand the messages still queued behind it, because every message has its own task.

The `Intl` object implements an en/ja subset of ECMA-402 (Issue #590): `DateTimeFormat`, `NumberFormat`, `RelativeTimeFormat`, `PluralRules`, `ListFormat`, `DisplayNames` (region codes, plus small language and currency tables), `Collator`, and `getCanonicalLocales`. The constructors follow the spec shape — they work with and without `new`, `format` and `compare` are bound getters, and `resolvedOptions` reports the full field set — because library code (FormatJS, i18next, measurement tags) branches on that shape. Only English and Japanese locale data exists: a syntactically invalid tag throws a `RangeError`, a valid but unsupported locale falls back to the session's default locale (the same value as `navigator.language`), and `supportedLocalesOf` answers honestly for the supported set. Formatting is parts-first (`formatToParts` shares the same part list as `format`), numbers are rounded from the shortest round-trip decimal with half-expand rounding like ICU, and time zones come from Go's `time` package with the IANA database embedded (`time/tzdata`); the default zone is resolved to an IANA name so `resolvedOptions().timeZone` is always usable.

JavaScript can read a form control through a property of its owning form using the control’s name or ID. The lookup uses the current DOM and form ownership.

The parser keeps `<script>` elements out of the DOM tree and records each one as a `ScriptRef` in document order, together with the parent element it sat in and the sibling the parser kept immediately before it. When a scripting session starts, it places a node for each parser script at that recorded position (a script with no recorded position goes to the end of `<head>`), so `parentNode`, `childNodes` and document order match the markup, as React hydration expects when it claims script elements (Issue #496). Script elements are `display: none` under the UA sheet, so a node placed in the body is never laid out. Paths that never start a session (plain layout, serialization, lint) keep the tree without script elements, as before.

Comments, by contrast, stay in the tree as `#comment` nodes (comments outside the root element are dropped). React hydration claims the Suspense boundary markers (`<!--$-->`, `<!--/$-->`, `<!--$!-->`) from `childNodes`, so dropping them made hydration fail (Issue #569). Comment nodes are not elements: selectors never match them, structural pseudo-classes do not count them, and the layout children view filters them out, so they build no box and never reach the rendered output.
