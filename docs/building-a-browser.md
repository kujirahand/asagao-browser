# Building a Browser — The Development Log of "Asagao", a Browser Built on html2pdf-go

English | [日本語](building-a-browser-ja.md)

This document is the development log of Asagao, a self-made browser: what it is built on, what was made, what works, and what went wrong, in the order the work happened. For design details see [architecture](architecture.md) and [reference](reference.md).

## 0. Starting point — the layout engine already existed

Asagao is built on html2pdf-go, a pure-Go HTML-to-PDF/PNG conversion engine. HTML parsing, CSS application, layout including line breaking and pagination, and conversion into drawing commands (text, rectangles, lines, images) were all in place.

What a browser needs on top of that:

- Display pages on screen, with scrolling
- Click links and navigate
- Fetch pages over http/https
- Keep cookies
- Display forms, accept input, and submit them
- (Later) Run JavaScript

The approach: reuse the existing pipeline as the core. The browser parts are added around it, and display features the engine lacks (such as form controls) are added to the engine as well. Because the engine turns a page into a sequence of drawing commands, the output target can just as well be a PDF, a PNG, or a GUI.

Note that this repository is a fork-style tree based on html2pdf-go: Go's internal-package rule (an internal package can only be imported from within the tree rooted at its parent directory) means the browser code has to live in the same tree as the engine. Engine updates are merged in from the upstream kujirahand/html2pdf-go.

## 1. Choosing a platform — adopting Gio, and verifying Japanese input

Gio (gioui.org) was adopted for display and input. The comparison with the other candidate, SDL3:

| | Gio | SDL3 |
| --- | --- | --- |
| Japanese input (IME) | A finished Editor widget is included | Text-input and IME events are provided, but the editing widget, composition display, and caret/selection integration are up to you |
| Text shaping | Easy to share with the engine | Needs separate work |
| Distribution | Ships as a single binary | C libraries must be bundled |
| Track record / longevity | Still developing | Overwhelmingly larger |

The deciding factor was the IME: a browser whose address bar and form fields cannot take Japanese input is not practical.

Before adopting it, we verified end-to-end on a virtual Linux setup (Xvfb + IBus + Mozc) that synthetic key input into Gio's Editor produced "nihongo" → 「にほんご」 and "kanji" → conversion → a committed 「感じ」. Gotchas found on the way:

- If `XMODIFIERS` does not contain `@im=ibus`, the editor silently fails to connect to IBus
- mozc_server refuses to run as root (a test user is needed)
- With synthetic input, Space did not act as the conversion key; the Henkan key started conversion. Conversion with Space on a real Mac keyboard remains unverified

## 2. First display — drawing commands to Gio vector operations

internal/giobackend translates the engine's output (the item list of a layout.Page) into Gio drawing operations, and internal/viewer shows them in a window. It started as an experiment that pasted the engine's PNG output into the window and scrolled it, then moved to a vector backend that draws glyph outlines directly.

Links worked almost for free: the engine already emitted `Page.Links` (the list of link rectangles), so adding hit-testing was enough to navigate.

As a side discovery, `<hr>` drew nothing. The cause: the UA stylesheet had no rule for hr, so as an inline element it produced no item. Adding `hr { display: block; margin: 0.5em auto; border: 1px inset #808080 }` to the UA defaults fixed it (upstream Issue #79 / PR #80).

## 3. Networking — the "localize" approach

Instead of teaching the engine about the network, fetching completes on the loader side. internal/netload:

1. Fetches the page and converts its character encoding to UTF-8
2. Fetches linked CSS and inlines it as `<style>`; also fetches what CSS `url()` references, such as images
3. Writes the fetched resources to a temporary folder as files, and rewrites the references in the HTML to those local files
4. Hands the result to the existing local-file pipeline, unchanged

The viewer navigates for real on link clicks and keeps a history with Back (Alt+Left). Each tab keeps its own history (Issue #399). Problems hit here:

- **A loaded page never appears**: a stationary Gio window gets no FrameEvent, so a finished asynchronous load is never drawn. Calling `w.Invalidate()` on completion is required
- **When history commits**: a page that failed to load must not enter the history, so the history index only advances once a load has succeeded and been applied to the screen
- **Plain-text logging of clicked URLs**: the early implementation wrote click targets to a log file; that is poor for privacy and was removed
- **A safety valve against request floods**: a browser must never hammer a server. Page scripts can poll with fetch/XHR, reconnect EventSource streams, or loop `location.reload()`, and a 429 (Too Many Requests) is the server asking for restraint. The rule for Asagao: coalesce identical in-flight GETs, back off on retries and reconnects (honoring `Retry-After`), and pace repeated requests to the same host within a short window. Issue #142 tracks the investigation; the first findings were that EventSource ignored `Retry-After` on a 429 and kept reconnecting every few seconds, and that concurrent identical `fetch()` calls were not coalesced

## 4. Reworking the plan — splitting a big plan into small issues

By the time networking worked, a rough route existed — cookies → forms → cache → JavaScript — but before implementing it, the whole plan was reviewed (Claude Code Opus) and corrected against the actual code. The main corrections:

- **Order change**: the cache is not a prerequisite for forms (and is the hardest part), so it moved after forms
- **Cookie persistence redesign**: the original idea, "save the cookiejar as JSON", does not work — the standard library's cookiejar has no API to read its contents back out. It was replaced with recording Set-Cookie headers at the transport layer and replaying them into a fresh jar at startup
- **Build tag name**: the JavaScript tag first proposed, `js`, collides with GOOS=js, so it became `asagao_js`
- **Scope of the first forms step**: MediaWiki's login needs a hidden token, so "hidden and password are in from the start"

The plan lives in Issue #2, split into small per-feature issues #3–#22. Since then the rhythm is one issue, one PR.

## 5. Cookies — wiring the jar, then persistence

- C-1: the standard cookiejar (with publicsuffix) became the default client, shared between the page and its subresources
- C-2: Set-Cookie headers are recorded by a RoundTripper and saved to a file (0600, atomic replacement, only cookies with an expiry), then replayed into the jar at startup

Discoveries and problems on the way:

- **Testing Secure cookies against loopback**: while writing the tests we found that a Secure cookie is still sent to 127.0.0.1 over plain http. The Secure test therefore had to address the test server by a non-loopback host name on purpose
- **A cookie lost at exit**: saving was debounced by 200ms, so a cookie set just before quitting could be lost before it was written; a review caught this. A FlushPending call on exit was added
- **Record-key mismatch**: host-only cookies and `Domain=<host>` cookies landed in separate records, and a stale value could come back. The key now matches the jar's own identity (name, domain, path)

The end-to-end check used a local server that sets a cookie: the first launch stored it, and a second launch (a fresh process) sent it back, confirmed on screen.

## 6. Drawing forms — controls as replaced elements

The engine drew no form controls at all (zero size). In F-1, input / select / textarea / button are laid out as inline replaced elements, following the `<img>` mechanism, and drawn statically from the existing drawing primitives only (fills, lines, rounded strokes, text). Because no new drawing command was introduced, they appear in PDF, PNG and Gio output alike.

- Text fields show their value, passwords are masked, checkboxes and radios show their state, selects show the selected option, buttons show their label. An empty value shows the placeholder in gray
- Sizes come from the size / cols / rows attributes and font metrics; a CSS width / height wins, under the same rules as images
- input type=hidden draws nothing

Problems fixed in review:

- **Negative rectangles at tiny sizes**: with CSS such as width: 2pt, the inner mark's size went negative and produced invalid drawing commands. Derived inner sizes are now clamped at zero, and a mark that does not fit is not drawn
- **hidden counted as content**: the whitespace test treated hidden inputs as content; that was fixed. The related observation — a paragraph holding only a hidden input still leaves its paragraph margins — turned out to be the engine's general empty-block behavior (an empty paragraph behaves the same), not something specific to hidden inputs; that was verified by isolation

## 7. Exposing the controls — layout.Page.Controls

For the viewer to overlay Gio widgets on the controls, it needs to know which node was drawn where on the page. F-2 added `Page.Controls`, carried through pagination by a dedicated primitive, the same mechanism as Links. Each Control holds the DOM node, its kind, and its page-relative rectangle.

Hidden inputs are not drawn. At first they were collected as a side effect of the sizing function; a review pointed out that this misses hidden inputs under a display:none ancestor and breaks document order, so collection was rewritten as a direct walk of the document tree. The API contract — Controls on each page are in document order, and hidden inputs ride on the first page with a zero rectangle, mixed in by document order — is written in the type's comment.

## 8. Building a submission — internal/form

F-3 is a pure package, internal/form, that builds what a browser would send when a submit button is pressed (sending itself is F-5).

- Form-owner resolution (the form attribute, then the nearest ancestor form)
- Collecting the successful controls: disabled controls, descendants of a disabled fieldset (except inside its first legend), unchecked checkboxes and radios, submit buttons that were not pressed, and controls inside a datalist are excluded. A select contributes its selected options; an image submitter contributes name.x / name.y. Finer points of the algorithm, such as the extra dirname entry and the hidden _charset_ field, are covered too
- Encodings: GET (the query is replaced, the fragment kept), application/x-www-form-urlencoded, and text/plain. Newlines are normalized to CRLF
- multipart/form-data was deferred at this stage and returned a dedicated error; it was implemented later, in F-8 (section 15)
- An Edits value (overrides for values and checked states) is provided so F-4 onward can plug the viewer's edited state in

## 9. How the work runs — implementation vs. verification, mutation testing

The working pattern of this project:

- Implementation is delegated to Claude Code Sonnet or Codex Terra; the other side concentrates on verification
- Before a PR is opened, tests are made thorough, and **mutation testing** (deliberately breaking the implementation and confirming the tests fail) exposes tests that cannot detect anything
- Reviews are done by a different model (agy, Codex Terra, Codex Sol); findings are never taken at face value — each is checked against the real code and by experiment before being fixed. Some findings turn out to be only partly right, or to be pre-existing engine behavior (the hidden-input case in section 6)
- Merging a PR requires the user's approval; after merging, the result is verified on main itself

## 10. Collected pitfalls

- **Missing vulkan/vulkan.h broke the tests**: merely importing Gio needed a C header in some environments. The GUI moved behind the `browser` build tag so a plain `go test ./...` passes (builds use `-tags 'novulkan browser'`)
- **An unsplittable oversized block stays on page 1**: pagination only adds pages at break opportunities. A 2000pt empty div does not move to page 2; a test that needs a second page must stack paragraphs
- **Text items split at element boundaries**: when verifying "the layout did not change", compare glyph positions (baselines and start positions), not item counts
- **The cookiejar has no export API**: see section 5. What the standard library can and cannot do must be checked against the real thing at planning time

## 11. Half-finished JavaScript support — errors everywhere, and almost nothing worked

Partial JavaScript support did not mean "partly working". One missing API stops the whole script with an exception.

- No `el.style` / `el.classList`, so hamburger menus never opened (Issue #66)
- Scripts died on undefined `element.dataset` / `classList`, and `querySelector` threw on unsupported selectors (Issue #115, the brave.com error log)
- Libraries feature-detect browser APIs, so even the absence of a stub that merely answers an existence check was fatal (Issue #77)

The static rendering still appeared, so pages "looked displayed", but everything interactive — menus, search, dynamic loading — was effectively dead. In the early days of the JavaScript work, opening a real site produced an endless stream of error logs, and scripts could accomplish almost nothing.

So the approach changed: instead of implementing APIs in specification order, open real sites, collect the error logs, and implement the APIs real pages actually trip over, in that order (Issues #77, #92, #115, #121). The lesson: measure JavaScript support not by the number of APIs implemented, but by whether real pages' scripts run to completion.

## 12. Broken layouts — even simple pages rendered broken

The layout side was the same. However "simple" a page looks, today's pages are written assuming flex layout. While flex was missing, rows collapsed into vertical stacks and body text overlapped floated elements; most real pages rendered broken.

- Floats did not work inside flex containers, so text that should have wrapped beside an image overlapped it (Issue #83, the whale SVG on kujirahand.com/wiki)
- `@media` had no effect, so screen, print and mobile styles were applied mixed together
- Without `var()`, color and spacing declarations themselves disappeared (Issue #99)

Only after implementing Flexbox (Issue #98) and `@media` / `var()` (Issue #99) did real pages start to look roughly right. A missing engine feature does not show up as one missing piece; it shows up as the whole page falling apart. There is no such thing as a "simple page" anymore: modern pages assume flex, media queries and custom properties. Layout priorities, too, should be set by what real pages actually use.

## 13. Web apps did not run — displaying a page is not the same as being able to use it

A page of articles or documents is mostly done once its HTML and CSS arrive. A web app is different. The HTML that arrives first is only a shell for booting; the app itself is built afterwards by JavaScript. When we tried opening modern web apps, most of them stopped with errors and did not run.

- **They did not even boot**: the initial HTML contains almost no content, and the screen only appears once a script builds the DOM. Stepping on one unsupported API on the way up threw an exception and left a white screen, or a loading indicator that never went away. A document page can still be read as plain content; a web app has no such fallback
- **The data never arrived**: lists and content are often fetched after display with `fetch` / `XMLHttpRequest`. While `fetch` was still unsupported (J-4), only the frame of the screen appeared and its contents never showed up
- **Operating it went nowhere**: navigation in a web app does not follow links; it advances through `history.pushState` and `location` operations plus DOM rewrites. Reactions to input, saving, and keeping state also assume APIs such as `localStorage`, and if any one of them throws, every operation after it stops
- **They fell at the startup feature check**: apps and libraries check for a batch of browser APIs when they boot. Having no `crypto`, which produced `ReferenceError: crypto is not defined`, was one example (Issue #80). An API for a feature the app may not even use can still fail the whole boot just by being absent

In other words, a web app never ended up "partly working": it either ran or it did not. Until the pieces of runtime it assumes are all in place, the score is zero, and each missing piece stopped a different app in a different place. Most web apps erroring out and not running was not so much a collection of individual bugs as a sign that this threshold had not been crossed yet.

The lesson: measure web-app support not by whether a page displays, but by whether an app boots, shows its data, and reaches a state where it can actually be operated. That is why the pieces apps assume — `fetch` and `innerHTML` (Issue #92), Web Storage (Issue #62), the basic Web Crypto set (Issue #80) — were added one by one (the pieces now in place are listed in section 15). Even so, the distance to everyday web apps simply working as they are is much longer than the distance to document pages becoming readable.

## 14. Building the Selenium mechanism — a browser can only be tested once it can be driven automatically

We built the Selenium mechanism (Issue #287). Stage 1 is `gao run script.js`, which lets a user's JavaScript drive Asagao through Selenium-style APIs such as `driver.get` / `findElement` / `click` / `sendKeys` / `wait`. Stage 2 is `gao serve`, which runs Asagao as a server speaking a subset of the W3C WebDriver protocol (`127.0.0.1:9515`, a token generated at startup is required, and only one session at a time), so the real Selenium clients for Python and Node.js can drive it. The centrepiece of the verification is that end-to-end tests with those real clients pass (PR #300). The [Selenium/WebDriver guide](selenium-webdriver.md) covers the details.

With this, testing web apps can be automated. Opening a page, filling in a form, pressing a button, reading the text on the page it navigates to, and taking a screenshot can now be written as a script and repeated in exactly the same steps, as many times as needed. As the previous section said, a web app is not done when it merely displays: it has to boot, show its data, and be operable. Checking that finishing point by eye alone would mean more to check with every feature added, and a regression introduced by another change would go unnoticed.

We came to understand that automation is an indispensable mechanism for building a browser. A browser is something a person looks at and operates, but for the people building one, being drivable from a program is itself part of completeness. If it can be driven, it can be tested, and if it can be tested, it can move forward without breaking.

Now we can raise the level of completeness.

## 15. Where things stand, and what remains

Working:

- Page display (vector drawing, scrolling, link navigation, history)
- Network fetching (CSS and image loading, character-encoding conversion, redirects)
- Cookie sending, receiving, and persistence
- Form control drawing, and control geometry exposure (Page.Controls)
- Form submission building (internal/form)
- Typing into text fields and textareas in the viewer (F-4)
- Clicking checkboxes and radios in the viewer, with the state model in internal/form (F-5)
- Operating select drop-downs in the viewer (F-6)
- Sending a submission and navigating to the response, verified end to end with a login form on a local test server: hidden token, credentials, a session cookie and a redirect (F-7)
- multipart/form-data bodies: text parts, and file parts that carry content supplied through Edits.Files; an unchosen file input sends an empty file part, as browsers do. Verified against a local server (F-8). A file picker in the viewer is still to come
- HTTP caching: the policy functions (K-1), a disk store (K-2), a transport with revalidation and invalidation (K-3), and the viewer wiring (K-4): Ctrl+R reloads, going back serves the cache. Verified end to end: on a second launch the viewer made no requests at all

- DOM read API (J-2): scripts get a read-only `document` (`getElementById`, `querySelector`, `querySelectorAll`, `body`, `documentElement`, `title`) and element objects (`tagName`, `id`, `textContent`, `getAttribute`, `hasAttribute`). `window` is an alias of the global object. Selectors are compiled by internal/css (`CompileSelector`): tag, `.class`, `#id`, attribute selectors (`[a]`, `[a=v]`, `~=` `|=` `^=` `$=` `*=`, `i` flag), descendant / `>` / `+` / `~` combinators, comma lists, and the [structural pseudo-classes](reference.md#4-css-selectors), and `:not()` work; unsupported syntax (for example `:hover`) throws. Stylesheets use the same selector engine. With scripts on, stylesheets inside `<noscript>` are dropped as well as its content (Issue #115).  Issue #115: `element.dataset`, `new Image()` (a detached `<img>` that never loads) and `window.name` (empty string) exist; `document.querySelector("html")` matches the root element; parser scripts keep their `id` / `data-*` attributes on their head nodes. Constraint: `dom.Node` keeps attributes in a map, so attribute order is not preserved. No attribute-enumeration API (`attributes`, `getAttributeNames`) is provided, because its order would be undefined. Issue #77: `window.self` / `top` / `parent`, `document.defaultView`, `node.ownerDocument`, and layout stubs (`offsetLeft` / `offsetTop` return 0; `getBoundingClientRect`, `offsetWidth` / `offsetHeight` and `clientWidth` / `clientHeight` now measure block elements, form controls and images, and return 0 for other elements; `pageXOffset` / `scrollY` are 0, `innerWidth` / `innerHeight` are 1024 / 768) exist so that library code probing for window and document does not fail. Also for Issue #77: `setInterval` / `clearInterval`, `parentNode` / `insertBefore`, `document.currentScript` (the parser's scripts get nodes in `<head>`; `src` is the original absolute URL), `screen`, `URL` / `URLSearchParams` (read-only), `nodeName` / `nodeType`, `document.characterSet`, and the `Window` / `HTMLDocument` `toStringTag`s. The loader also skips `%23…` (an encoded `#fragment`) inside CSS `url()` so SVG data URIs no longer produce failed downloads
- DOM write API and re-layout (J-3): elements gain a `textContent` setter, `setAttribute` / `removeAttribute`, `appendChild` / `removeChild` / `remove`, and `document.createElement` / `createTextNode`. `innerHTML` is not supported yet. Scripts still run before styling and layout, so all mutations are laid out in a single pass. The loader is split into ParseFile (parse and run scripts) and a Renderer that builds the font set once and lays a parsed document out any number of times; scroll position and form input live outside layout (viewer state, node-keyed form state), so a re-layout preserves them
- Events and timers (J-4): `setTimeout` / `clearTimeout`, `setInterval` / `clearInterval`, and `addEventListener` / `removeEventListener` on elements and `document` for `click` and `submit`. The event object has `type`, `target`, `currentTarget`, `preventDefault()`, `defaultPrevented` and `stopPropagation()`; events propagate from the target up through its ancestors to `document` (no capture phase). goja is not thread-safe, so the JS runtime lives as long as the page and is owned by one dedicated goroutine, an event loop; initial scripts, timer callbacks and listeners all run there as jobs, one at a time, each under the same limits as J-1 (5 seconds, memory watch). The loop reads time and waits through a small clock interface, so tests drive timers with a fake clock. The host talks to the loop through a `scripting.Session` (`Run`, `DispatchClick`, `DispatchSubmit`, `SetOnJobDone` for redraw notifications, `Close`); `giobackend.ParseFile` creates it and exposes it as `Parsed.Session` and `Document.Session`. Navigating away must `Close` the Session, which stops the loop and discards every pending timer. Not supported: `fetch`. Because jobs mutate the DOM on the loop goroutine, the host lays out through `Session.Sync`, which runs the layout as a job on the loop; the viewer also re-lays out whenever the finished-job count (`JobsDone`) moves, so a coalesced redraw notification cannot lose a change. Calling back into the Session from the log or job-done callbacks is safe: on the loop goroutine such a call runs inline instead of waiting for itself

- Toolbar and address bar (Issue #53): a strip at the top of the window with "←" (back), a URL field and "≡" (a popup menu). The URL field is a regular Editor widget; Enter navigates to what was typed (a bare host name such as `example.com` gets https://, and a bare name ending in a document extension is treated as a local file). The menu holds Back, Reload and Copy URL. The window title shows the page's `<title>` (or the location when there is none). The page list is drawn shifted down by the strip's height, and the select drop-down's coordinate math adds the same offset

- The browser uses continuous layout (Issue #54). It skips page breaks, including explicit CSS breaks, and renders table headings once. The scroll height follows the document flow, including frame boxes and blank space. Empty documents and framesets keep the A4 height.

- `location` (Issue #56): scripts get `location` (also reachable as `window.location` and `document.location`) and `document.URL`. They show the page's real URL, not the local file netload rewrote it to (`giobackend.ParseFileAt` passes it in; a local file shows its `file:` URL). `href`, `protocol`, `host`, `hostname`, `port`, `pathname`, `search`, `hash`, `origin` and `toString()` follow the URL Standard's serialization (a default port is omitted; `file:` has origin `null`). Navigating from scripts is supported (Issue #123): assigning `href` and calling `assign()`, `replace()` or `reload()` are reported to the host through `Session.SetOnNavigate`, and the viewer actually navigates (`replace` and `reload` replace the current history entry). A change of the fragment alone is a same-document navigation handled inside the session. Same-document navigations are also synchronized with the viewer's history (Issue #132): fragment changes, `history.pushState` / `replaceState` and JS-driven traversal are reported to the host through `Session.SetOnSameDocNavigate`, and the viewer reflects them in its history entries (which carry a document-instance number `Doc` and the fragment), the URL bar, and scrolling to the fragment. The viewer's Back/Forward (Alt+Left / Alt+Right, plus a Forward menu item) uses `Session.TraverseHistory` when the neighboring entry is in the same document, and only loads a page when the step crosses documents. A page reloaded across documents starts its JS history at that document, so any remaining same-document steps are handled by loading

- Window padding (Issue #58): the page area is inset by 8dp on every side, so content no longer touches the window edges and the gray backdrop shows as a frame. The page scale uses the inset width, and the select drop-down's window coordinates add the same inset

- Showing and hiding from scripts (Issue #66): CSS `display: none` / `block` itself was already supported — in the style attribute, in style sheets, and via `setAttribute("style", ...)` — but the two APIs scripts actually use were missing, so a hamburger menu could never toggle. Elements now have `el.style` (named camelCase properties, `getPropertyValue` / `setProperty` / `removeProperty`, `cssText`, `length`, `item()`) and `el.classList` (`add` / `remove` / `toggle` / `contains`, `length`, `item()`), plus `el.className`. Both are backed by the style / class attributes, so a write is an ordinary DOM mutation and the next layout honors it; a click handler on a button can now open and close a menu

- Web Storage (Issue #62): scripts get `localStorage` and `sessionStorage` with the full Storage surface — `getItem` / `setItem` / `removeItem` / `clear` / `key` / `length` plus named property access (`localStorage.name`, `Object.keys`), where the methods win over a stored key of the same name. Areas are per origin and insertion-ordered, capped at 5 MiB (setting past the cap throws a QuotaExceededError). Data lives in `internal/webstorage`: local areas persist to `localstorage.json` next to the cookie file (debounced atomic writes, mode 0600; `ASAGAO_STORAGE_FILE` overrides the path), session areas live in memory for the process, which is the tab session. Origins follow `location`: tuple origins as serialized, all `file:` pages share one bucket, `about:blank` is its own

- `navigator` and `XMLHttpRequest` (Issues #71, #72): globals now expose a read-only `navigator` (`userAgent`, `appName`, `appCodeName`, `appVersion`, `product`, `platform`, `language`, `languages`, `onLine`, `cookieEnabled`, `hardwareConcurrency`, `maxTouchPoints`, `webdriver`, `doNotTrack`, `javaEnabled()`, `sendBeacon()`) and `XMLHttpRequest` (`open`, `send`, `abort`, `setRequestHeader`, `getResponseHeader`, `getAllResponseHeaders`, `overrideMimeType`, state constants, `responseText`, `response` for `""` / `"text"` / `"json"`, `status`, `statusText`, `responseURL`, `timeout`, `onreadystatechange` and other event handler properties plus `addEventListener` / `removeEventListener`). `navigator.userAgent` shares the same string as `netload`. `XMLHttpRequest` only allows http/https URLs (rejecting `file:` etc.); async requests run in a background goroutine and deliver their completion as an event-loop job (closing the Session on navigation cancels in-flight requests). The viewer also passes its shared HTTP client (with cookies and cache) to each Session

- `performance`: globals now expose a read-only `performance` (also `window.performance`) with `now()`, `timeOrigin`, User Timing (`mark` / `measure` / `clearMarks` / `clearMeasures` / `getEntries` / `getEntriesByType` / `getEntriesByName`) and the legacy `timing` / `navigation` properties for existing measurement scripts

- Basic Web Crypto (Issue #80): `crypto.getRandomValues` (integer typed arrays only; over 65,536 bytes throws QuotaExceededError), `crypto.randomUUID`, and `crypto.subtle.digest` (SHA-1/256/384/512, returning a promise for an ArrayBuffer; the hash is computed synchronously since the data is already in memory, but promise reactions run after the current script as usual). The rest of SubtleCrypto (encryption, signing, key management) is not implemented
- SVG images (Issue #88): `<img>` and background SVGs are sized from the SVG width/height/viewBox and rasterized with oksvg/rasterx (`internal/svgimg`), then drawn through the same path as raster images in the viewer, PNG output and PDF output (the viewer rasterizes at twice the display size so enlargements stay sharp). Opening a standalone SVG, PNG, JPEG, or GIF file or URL directly in the viewer also wraps it in a minimal HTML page and displays it as an image through the same path. Inline `<svg>` elements are serialized from the DOM and drawn through the same path; filters/masks/animation and `<text>` (no fonts are given to the rasterizer) are not supported
- innerHTML and fetch (Issue #92): `innerHTML` gets and sets — the setter parses the value as a fragment in the element's context (`dom.ParseFragment`, so a table gains its tbody wrapper), runs inserted scripts when the element is connected, and registers inserted `<style>` texts as document sheets (registered sheets are not withdrawn when innerHTML is set again). `fetch` performs the request with the session's HTTP stack and settles a Promise with a Response (status, ok, headers without Set-Cookie, and text / json / arrayBuffer bodies that can be consumed once). `setInterval` and `XMLHttpRequest`, also named by the issue, were already implemented; the package comment in scripting.go that still listed setInterval as unsupported was corrected
- UI language follows the locale: the viewer's own text (the popup menu items and the save-result window titles) is Japanese for a ja locale and English for any other set locale, chosen at startup from LANGUAGE / LC_ALL / LC_MESSAGES / LANG (`internal/viewer/locale.go`). On Windows, when no locale variable is set or the selected locale is C or POSIX, the viewer uses the Windows display language if available. With no locale set and no display language available, the viewer defaults to Japanese. The same Windows fallback applies to `navigator.language` and `navigator.languages`, which normally read LC_ALL / LC_MESSAGES / LANG
- Flexbox (Issue #98): `display: flex` / `inline-flex` lay out as block-level flex containers (`internal/layout/flex.go`): row, row-reverse, column and column-reverse directions, wrap (row direction), gap, flex-grow/shrink/basis (no item shrinks below its min-content size; in columns these size the height when the container height is definite), justify-content, align-items/align-self with stretch, and auto margins absorbing free space. Items are blockified (their float is ignored, as the spec requires) and each is its own block formatting context, and a flex line is one pagination unit like a table row. This also fixes the float-dropping inside flex containers from Issue #83: on kujirahand.com/wiki the floated whale SVG now has text wrapping beside it instead of overwritten text. Not supported: `order`, `align-content`, wrapping in the column direction, true baseline alignment, and `inline-flex` as an atomic inline box
- `@media` and `var()` (Issue #99): media queries are evaluated at parse time (`internal/css/media.go`); the environment is print with the page content size for PDF/PNG, screen for the viewer, and the layout kind for frame documents. Width features, `orientation`, and the range syntax `(400px <= width <= 800px)` are supported, unknown features never match, and `media` attributes are honored. Custom properties (`internal/css/vars.go`) inherit, may reference each other, and lose their value in a reference cycle; `var()` is substituted before a declaration applies, and a declaration whose substitution fails is dropped. `:root` is supported, and the cascade now starts at the document element (html)

- Automation through Selenium (Issue #287, section 14): the Selenium-style driver API of `gao run` and the W3C WebDriver subset of `gao serve` (drivable from the Python and Node.js Selenium clients) make web-app testing automatable

The Issue #2 plan (P0 through J-5) is complete.

The binary size, measured when networking landed, was 17.4MB (12.4MB stripped, 5.1MB gzipped).

## 16. Which model did what — the delegation record

This project itself is an experiment in delegating work to AI models, so who did what is part of the record. Token counts were not logged for every run, so the table records, for each step, which model implemented it and which reviewed it. One figure that is at hand: the Codex Sol review of PR #31 used 13,353 tokens, and the joint Sol review of PRs #32, #35 and #34 used 30,013.

| Work | Implementation | Review |
|---|---|---|
| IME verification, vector backend, networking (the base) | Muse | agy (Gemini 4 Neon) on the networking PR, conditions fixed before merging |
| The `<hr>` fix in the engine | Codex Terra (draft), corrected by Muse | agy (Gemini 4 Neon) |
| Reworking the plan into small issues (section 4) | — | Claude Opus |
| P0-1 request plumbing (PR #23) | Claude Code Sonnet | Muse (verification, mutation testing) |
| P0-2 navigation model (PR #24) | Claude Code Sonnet | Codex Terra (no findings) |
| C-1 cookie jar (PR #25) | Claude Code Sonnet | Muse (verification) |
| C-2 cookie persistence (PR #26) | Claude Code Sonnet | Codex Terra (3 findings, all fixed) |
| F-1 form rendering (PR #27) | Claude Code Sonnet | Codex Sol (conditional, fixed) |
| F-2 Page.Controls (PR #28) | Claude Code Sonnet | Codex Sol (conditional, fixed) |
| F-3 submission building (PR #29) | Claude Code Sonnet | Codex Sol (rejected once; a mistake in the issue text itself was corrected, then merged) |
| This document (PR #30) | Muse | Codex Sol (wording corrected against the facts) |
| F-4 viewer text input (PR #31) | Claude Code Sonnet | Codex Sol (conditional; the mandatory condition — tying label suppression to the source node — was implemented) |
| F-5 checkboxes and radios (PR #32) | Claude Code Sonnet | Codex Sol (conditional; radio-group normalization in the entry list was added) |
| F-6 select drop-downs (PR #35) | Claude Code Sonnet | Codex Sol (no required changes) |
| This record itself (PR #34) | Muse | Codex Sol (conditional; the wording above was aligned with the table) |
| F-7 form submission and navigation (PR #37) | Claude Code Sonnet | pending |
| F-8 multipart/form-data (PR #40) | Claude Code Sonnet | GitHub Copilot (one medium finding, a Content-Type header injection, verified and fixed) |
| K-1 cache policy functions (PR #41) | Claude Code Sonnet | pending |
| Cache design for K-2 to K-4 | Claude Opus (design only) | — |
| K-2 disk cache store (PR #42) | Claude Code Sonnet | Muse (verification, mutation testing) |
| K-3 cache transport (PR #42) | Claude Code Sonnet | Muse (verification, mutation testing) |
| K-4 cache wiring (PR #42) | Claude Code Sonnet | Muse (verification, mutation testing) |
| J-1 script execution and console (PR #45) | Claude Code Sonnet | Muse (verification, mutation testing) |
| J-2 DOM read API (PR #46) | Claude Code Sonnet | Muse (verification, mutation testing) |
| J-3 DOM write API and re-layout (PR #47) | Claude Code Sonnet | Muse (verification, mutation testing) |
| J-4 events and timers (PR #48) | Claude Code Sonnet (Session and event loop), Muse (viewer wiring) | — |
| J-5 JavaScript build size (PR #49) | Muse (measurement and README record) | — |
| Toolbar and address bar (Issue #53, PR #55) | Muse | — |
| No pagination (Issue #54, PR #59) | Muse (first version), reworked by kujirahand into the engine-level Continuous design | — |
| Window padding (Issue #58, PR #65) | Muse | — |
| el.style and el.classList for display toggling (Issue #66, PR #68) | Muse | — |
| Web Storage: localStorage / sessionStorage (Issue #62, PR #63) | Muse | — |
| J-0 scripting boundary and the asagao_js tag (PR #43) | Claude Code Sonnet | Muse (verification) |

Throughout, Muse (the coordinating agent) wrote the delegation briefs, verified every result (tests, mutation testing, reading the code, on-screen checks in a headless X server), fixed what the implementer or a reviewer got wrong, and handled merging and the records. The pattern that emerged: implementation by Sonnet, hard reviews by Sol, quick reviews by Terra, the plan by Opus — and no finding merged on a reviewer's say-so alone.

| Painting the window margin in the page background color | Muse itself | Design, implementation, tests (canvas color propagation, pixel-level check) |
| The missing DOM APIs (getElementsByTagName / HTMLScriptElement / dynamic scripts / window events) | Muse itself | Design, implementation, tests (three mutations, live check of load and dynamic loading) |
| Element-scoped querySelector / querySelectorAll (Issue #78) | Muse itself | Implementation, tests (scope mutation checked) |
| Basic Web Crypto (Issue #80) | Muse itself | Implementation, tests (random-fill and digest mutations checked) |
| SVG image display (Issue #88) | Muse itself | Implementation, tests (mutations checked), the wiki whale SVG verified in the viewer |
| innerHTML / fetch implementation (Issue #92) | Muse itself | Implementation, tests (mutations checked) |
| Menu locale switching (ja/en) | Muse itself | Implementation, tests (mutations checked), both locales verified in the viewer |
| Flexbox layout (Issue #98) | Muse itself (plan by Claude Opus) | CSS properties, row/wrap/justify/align, column, pagination units, tests (mutations checked), the wiki page verified |
| `@media` and `var()` (Issue #99) | Muse itself (plan by Claude Opus) | Query evaluation and environment wiring, custom properties and substitution, the range syntax, `:root` and the html-rooted cascade, tests (mutations checked) |

## 17. The wall of the ten famous sites — an AI browser was not easy to build (recorded 2026-12-05)

With the Issue #2 plan finished and Selenium in place, we reset the goal to "being able to access famous Japanese websites without problems" (Issue #346). The criteria were five: the page displays (no blank page, no crash), the layout is not badly broken, it scrolls, links can be clicked to navigate, and images display. But when we actually opened the ten sites one by one, the results were harsh.

The developer's (kujirahand's) words, kept as they were (translated from Japanese):

> After all this effort, most of Japan's famous sites are either unusable or need fixing! This is bad! Just learning that you cannot easily build a browser with AI is something, though.

Exactly so: at this point the tally was only one site rated displayable, with the other nine needing fixes or unusable. Famous sites stand on years of accumulated browser compatibility, enormous amounts of JavaScript, and bot countermeasures. Coming at them with a home-grown layout engine and a home-grown JavaScript runtime, what is missing shows up in a different shape on every site. On Rakuten Ichiba we had to fill in one missing DOM API after another that jQuery needs before even reaching the starting line; on NHK News the pages could not even be fetched, returning 403 before any content; on Amazon.co.jp bot countermeasures returned an empty response. The clearest finding of this experiment was that the assumption "have an AI build it and a browser is easy" collapsed. A browser is not easy to build. That said, each reason a page fails now has a concrete name, and that is where the next improvements begin.

### Snapshot of Issue #346 (as of 2026-12-05)

The reference-site list from the body of Issue #346, copied here as the record of this point in time (statuses exactly as the issue's table states them; tally: 1 displayable / 5 needs fixing / 4 unusable).

| # | Site | URL | Status (as of 2026-12-05) |
|---:|---|---|---|
| 1 | Wikipedia (Japanese) | https://ja.wikipedia.org/ | Displayable (#351–#354 and #356 resolved, #355 was not a bug, #358 continues as an improvement) |
| 2 | NHK News | https://www3.nhk.or.jp/news/ | Needs fixing (displayable via the home IP) |
| 3 | Yahoo! JAPAN | https://www.yahoo.co.jp/ | Needs fixing (#372–#374) |
| 4 | Rakuten Ichiba | https://www.rakuten.co.jp/ | Unusable (#404) |
| 5 | Kakaku.com | https://kakaku.com/ | Needs fixing (#380, #381) |
| 6 | Tabelog | https://tabelog.com/ | Needs fixing (#386, #387) |
| 7 | Cookpad | https://cookpad.com/jp | Needs fixing (#389–#391) |
| 8 | Amazon.co.jp | https://www.amazon.co.jp/ | Unusable (empty 202 response due to bot countermeasures) |
| 9 | Mercari | https://jp.mercari.com/ | Unusable (#396) |
| 10 | pixiv | https://www.pixiv.net/ | Unusable (#397) |

The approach, as set out in Issue #346, is to open and check one site at a time, split each problem into its own issue by cause, and link it from that issue. The goal is met when all ten sites are rated displayable.

## 18. Until the Yahoo! News article stopped vanishing — five walls of script compatibility (recorded 2026-12-08)

We re-decided the improvement priorities in Issue #533: first the layout foundations, second "scripts must not die midway — they must run to completion", and third the small missing APIs. The center of the second priority was the Yahoo! News article page (Issue #496). The page itself rendered, but the headline and the body text were missing, leaving a skeleton-like display.

The first finding of the investigation was that our premise was wrong. The guess "the body may already be a skeleton at server-side rendering (SSR) time" missed: the SSR HTML contained the full headline and the full body. The article was disappearing after being displayed. So we built a local mirror of the SSR HTML and its scripts to reproduce it deterministically, embedded logging into the React bundle, and traced where the hydration mismatch error #418 (hydration being React taking over the SSR DOM) was coming from. There were 13 mismatches at first. Working through them revealed five independent bugs stacked behind one another.

The first was async generators. The Sobek JS engine cannot compile `async function*`, and any script containing one died entirely with a SyntaxError. On Mercari, three main chunks were wiped out and only the footer rendered (Issue #396). Since updating Sobek turned out not to fix this, we added a degrading fallback: only when compilation fails with this error, the definition is rewritten into an ordinary function returning an empty async iterator and retried (PR #536). The data comes back empty, but that beats the whole script dying.

The second was how the memory limit fired. The 256MiB limit was judged as an absolute value, but Yahoo's page legitimately keeps a working set of 260–269MiB even after GC, so every callback hit the limit and the remaining scripts were cut off. Initial scripts keep the absolute judgement, while callback jobs (timers, MutationObserver, and the like) are now judged by growth — "heap at job start + 256MiB" — with an absolute ceiling (four times the limit) kept as a backstop (PR #537).

The third was a small missing piece of the DOM, and the handling of noscript. `Node.nodeValue` and `CharacterData.data` were unimplemented, so text-node matching failed across the board. On top of that, we were deleting `<noscript>` subtrees from the DOM tree before running scripts, while in a real browser the noscript element itself stays in the tree even when scripting is enabled. Fixing these two brought the mismatches down from 13 to 1 (PR #545).

The fourth was where script elements live. Asagao did not put `<script>` into the DOM tree; it collected them separately and, at run time, synthesized all script nodes under `<head>`. In other words, every script in the body had HEAD as its `parentNode`. The last remaining mismatch was at a spot where an independent root's only child was an inline script, and its claim failed with "no corresponding node". We changed placement to use the original parent and previous sibling recorded by the parser, and the mismatches (#418) and the recovery error (#423) both went to zero (PR #553).

Here another premise fell over. The assumption "the article does not come back because of the #423 recovery (client-side re-render)" was wrong: #423 was an error in a different root, and that re-render itself succeeded. The article's deletion was split out as an independent problem, Issue #548.

The fifth was small exceptions caught by the framework's error handling. The article module was wrapped in an Error Boundary (a mechanism that catches an exception and removes that whole part). What the boundary was catching was a RangeError, thrown by `(340).toLocaleString("ja-JP")`, which formats the article's reaction count. In Sobek, `Number.prototype.toLocaleString` was registered as an alias of the same implementation as `toString`, so it misread its first argument as a radix and threw. As a counter-proof, replacing `toLocaleString` with a browser-equivalent implementation up front left the article standing with its headline and body. We now override it with a browser-conformant implementation at session start, and fixed the BigInt version, which had the same aliasing (PR #559). On the live page there was also a second wall: the unimplemented `getComputedStyle` raised a TypeError that the same boundary caught, so we implemented a read-only computed style backed by the cascade computation (Issue #525, PR #561). Two other suspects — "the parser drops comment nodes" and "the difference in how noscript contents are parsed" — were both disproved by measurement. Along the way we also found and implemented the missing `document.createEvent`, which the XHR handler of Yahoo's pickup page calls (Issue #556, PR #560).

As a result, on the latest main (cd6021b) we opened the Yahoo article page live four times; all four showed the headline and the body, with zero mismatches, RangeErrors, getComputedStyle TypeErrors, and memory-limit errors across all runs. NHK had zero errors, and Mercari had zero async-generator errors.

The lesson is simple. The reason a famous site does not display is usually not some flashy missing feature, but a small specification difference such as an aliased built-in method. And when such a small exception is caught by a framework's error handling, it does not cost one component — the whole screen vanishes. For browser compatibility, "not throwing exceptions" is itself a precondition for anything to display at all.
