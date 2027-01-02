# Command guide

[日本語](command-ja.md)

## Opening the browser window (asagao)

```sh
asagao                      # open the browser window on the start page
asagao https://example.com/ # open a page directly
asagao browser page.html    # the explicit form
```

- Running `asagao` with no arguments opens the browser window on the
  built-in start page (`asagao:start`), which links to the bookmarks
  and history pages. The viewer generates the start page itself, so
  it opens from any working directory.
- The `gao` build is command-line only: with no arguments it prints
  the usage and exits with code 2.
- The viewer's internal pages (`asagao:start`, `asagao:bookmarks`
  and `asagao:history`) are listed in
  [scheme-asagao.md](scheme-asagao.md).

## Text size and line spacing

Choose "Text Size…" in the ≡ menu to open a panel that changes the text size and the line spacing of pages.

- Each can be set from 50% to 200% of the page's own value, in steps of 10%. Use the slider or the `+` (larger) and `-` (smaller) buttons; "Original" returns to 100%.
- Only text is enlarged. Lengths given in `em` follow the text; images and lengths given in `px` or `rem` do not change.
- The setting applies to every tab and is reset when the browser closes. It does not affect saving as PDF or PNG.

## Kiosk mode

Run `asagao browser-kiosk [URL|file]` to open a fullscreen window with the tab bar, toolbar and browser scrollbar hidden. Omit the target to open the start page. Press Esc to close the browser. To use this mode for ordinary browser launches, add the following to your browser’s `config.toml`.

```toml
[browser]
mode = "kiosk"
```

## Headless rendering (asagao render)

```sh
asagao render page.html                         # page.png (2x scale)
asagao render -i page.html                      # -i is the same as the argument
asagao render https://example.com/ -o out.png
asagao render page.html -o out.svg              # one <text> per run
asagao render page.html -format svg -svg-text outline -o out.svg
asagao render page.html -format text -o -       # item list on stdout
asagao render page.html -format json -debug     # page.json with details
asagao render page.html -format dom -o -        # DOM after the scripts ran
asagao render page.html -format structured -o - # title, OpenGraph, JSON-LD, ... as JSON
asagao render page.html -format markdown -o -   # the page body as Markdown
asagao render page.html -nojs -o out.png        # do not run the scripts
asagao render -wait-selector '.loaded' page.html # wait until an element appears
asagao render -wait-script 'window.ready' page.html # wait until a JS expression is truthy
asagao render -wait-ms 500 page.html            # wait a fixed time in milliseconds
asagao render -script 'document.title = "x"' page.html   # run your own JS in the page
asagao render -script-file setup.js page.html   # the same, from a file
```

- Input is a local file or an http/https URL. A URL goes through the
  viewer's loader (persistent cookies and HTTP cache); subresources that
  fail to download are reported on stderr as `RESOURCE FAILED <url>`. Subresources not fetched because of a
  fetch limit are reported separately as `RESOURCE SKIPPED <url>`.
  Cookies, the cache and Web Storage are shared with the viewer, so a
  page can read and write the same profile the viewer uses.
- `-format` is `png` (default), `svg`, `text`, `dom`, `json`,
  `structured` or `markdown`; without it the `-o` extension decides
  (`.svg`, `.txt`, `.html`, `.json`, `.md`, `.markdown`). Without `-o`
  the output is named after the input (`page.png`, `page.svg`,
  `page.txt`, `page.json`, `page.dom.html`, `page.structured.json`,
  `page.md`); `-o -` writes to stdout.
  `-format structured` writes one JSON object with the page's title, lang,
  description, canonical URL, author, keywords, Open Graph and Twitter
  tags, other meta tags, links (stylesheets excluded) and JSON-LD blocks
  (invalid blocks go to `jsonLdErrors`). The `.json` extension still
  selects `json` (the drawing items), never `structured`, so ask for it
  with `-format structured`.
  `-format markdown` (alias `md`) writes the page body as
  GitHub-flavored Markdown: headings, lists (including task lists),
  tables, links, images, code blocks and button labels are kept, while
  scripts, styles and other form controls are dropped. It converts the
  whole body — no main-content guessing — but leaves out content that
  CSS hides (`display: none`, `visibility: hidden`) at the render
  width; collapsed `<details>` content is kept. A link without text is
  labelled with its `aria-label` or `title`.
  Link and image references resolve to absolute URLs for a URL input;
  references the loader downloaded are shown with their original URL.
  For a Markdown input the default output is `<name>.page.md`, so the
  input is never overwritten.
  Several pages (png, svg) are written as `name-1.png`, `name-2.png`, ...
  and cannot go to stdout. A png page too tall for one bitmap is split
  into horizontal bands, written as several files the same way.
- After the page is parsed, the command polls the script engine every
  50 ms and treats the page as finished when no script job is running
  and no job that changed the document (timer, event, fetch callback,
  queued task) has finished for `-settle` (default 300ms). A periodic
  timer that changes nothing does not delay settling (Issue #757). `-timeout` (default 10s) bounds the
  overall loading and script-settling budget (fetch, initial scripts,
  settle wait, and rendering; Issue #706). If fetch or rendering
  exceeds `-timeout`, the command aborts with an error; if scripts are
  still running at the deadline in the default settle mode, the running
  script is interrupted, a warning is printed and the page is rendered
  as it is. A timer that fires later than `-settle` is still missed;
  raise `-settle` for such pages.
- Explicit wait conditions (also accepted by `asagao query`, Issue #650)
  replace the default settle wait when any of them is given:
  - `-wait-selector <CSS>` waits until at least one element matches the
    CSS selector (using the same syntax as `querySelector`). When
    JavaScript is disabled, it checks the static DOM once and fails
    immediately if nothing matches.
  - `-wait-script <JS>` evaluates the JavaScript expression every 50 ms
    until its result is truthy (requires JavaScript; `-nojs` or a build
    without `asagao_js` makes it an error, and a JavaScript exception
    aborts immediately).
  - `-wait-ms <ms>` sleeps for the given number of milliseconds.
  - `-wait-timeout <duration>` sets the timeout for `-wait-selector` and
    `-wait-script` (default: `-timeout`). Unlike the settle wait, timing
    out on an explicit wait condition aborts with an error.
  When several are combined, they run in order: `-wait-selector`, then
  `-wait-script` (sharing the timeout), and finally `-wait-ms`.
- `-script <code>` and `-script-file <path>` run your own JavaScript in
  the page after it has settled and before it is rendered, so the output
  reflects what the code changed. Both can be repeated and run in the
  order given. The last script's return value is printed to stderr as
  `SCRIPT RESULT <value>`; a script error aborts with exit code 1 and
  names the script. The injected code is your own and runs with the
  same privileges as the page's scripts (DOM, fetch and so on; jswani has
  no file access). Both flags need JavaScript: `-nojs` or a build
  without the `asagao_js` tag makes them an error.
- `-scale` sets the PNG scale (default 2, i.e. 144 dpi). `-svg-text` is
  `text` (default; `<text>` elements, selectable but font-dependent) or
  `outline` (glyph paths that look the same everywhere). Color emoji are
  drawn as ordinary glyphs in SVG, and the page background is always
  white.
- `-debug` wraps each SVG item in `<g data-item-index data-item-type>`
  (plus `data-text` for text) and adds details such as the form control of
  an item to the text and JSON lists. The source line and element path of
  an item go to the SVG as `data-src-line` and `data-node-path`, to the
  text list as `@L<line> <path>`, and to the JSON as `source` (always).
  When a CSS declaration determined the item's primary property (such as
  `color` or `background-color`), its origin (selector, stylesheet and
  line) is also included as `source.css` in JSON and as `(css: ...)` in
  `-debug` text dumps.
- The page is laid out as one continuous page, as in the viewer.
- `-verbose` (also accepted by `asagao query`) prints debug information to
  stderr: the input, format and output, the fetch of the main document
  (URL, status, size) and of each subresource (success or failure), every
  JavaScript console message, the settle warnings and the elapsed time.
  `asagao query` prints the input, the fetch log, every JavaScript console
  message (all levels) and the elapsed time. Without it only
  `console.error` messages are shown, as `console.error: <text>`.
- In the paged path (PDF and paged PNG/SVG), `-verbose` mainly prints font
  information; the fetch debug log is printed only by the continuous path
  (`asagao render` to png/svg/text/dom/json/structured/markdown, and `asagao query`).
- `-profile` (continuous path only) prints a load-time breakdown to
  stderr: the total time, then each phase — fetch, HTML parse, CSS,
  script (including the settle wait), layout (including the first
  font-set load) and paint — longest first with its share of the total,
  the text-measurement, image-decode and settle-wait (`settle`)
  subtotals, and the remaining "other" time, so the slowest phase is
  visible before optimising it (Issue #627, #706). Without `-profile` nothing
  is measured or printed. Phase times can overlap: script execution
  that queries geometry triggers layout inside the script phase, so on
  script-heavy pages the shares can add up to more than 100%.
  `-profile` also prints event counters after the phases
  (`count <name>: <n>`, Issue #658, #706): final and JS-geometry layout passes
  (`layout.finalPasses`, `layout.geometryPasses`), geometry-cache hits and
  misses (`geometry.cacheHit`, `geometry.cacheMiss`), calls of the layout
  measuring helpers (`layout.contentWidths`, `layout.scratch`,
  `layout.flexMeasure`, `layout.atomicBoxOf`, `layout.paragraphs`),
  script job counts and milliseconds by kind (`script.job.<kind>`,
  `script.jobMs.<kind>`), session sync/close wait milliseconds
  (`script.syncWaitMs`, `script.closeWaitMs`),
  text calls (`text.advance`, `text.measureMiss`) and the DOM node count
  (`dom.nodes`). The text-measurement subtotal is timed in
  coarse units (a layout paragraph pass, a measure-cache miss, or one
  line-breaking call), never per character. Only the outermost such
  unit is counted, once, so nested calls are not double counted.
- `-cpuprofile file` (Issue #658) writes a Go CPU profile
  (`runtime/pprof`) of the run to `file`; read it with
  `go tool pprof file`. It is independent of `-profile` and does nothing
  when omitted. If the run receives SIGINT or SIGTERM (Ctrl-C, or a
  timeout in a benchmark script), the profile is stopped and kept, the
  `-profile` breakdown is printed if it was requested, and the process
  exits with status 130 (SIGINT) or 143 (SIGTERM).

### Colored console output

Errors are printed in red, warnings (`warning:`, `RESOURCE SKIPPED`) in
yellow and `-verbose` debug lines in gray, so they stand out in a terminal.
The wording does not change. Color is used only when the output is a
terminal: `NO_COLOR` (set to any value) or `TERM=dumb` turns it off, and
output to a pipe or a file is never colored. On Windows, color is used only
when the console accepts ANSI escape sequences (virtual terminal processing
is on or can be switched on).

The paged converter can also write SVG with `-paged -format svg` (one
file per page, `out-1.svg`, `out-2.svg`, ...; a single page is
`out.svg`), and the library has `html2pdf.ConvertSVG`.

## Driving the browser from JavaScript (gao run)

`gao run script.js [args...]` runs your own JavaScript program and
lets it drive a headless tab through a Selenium-style API, with no
Node.js and no external browser (Issue #287). The script runs in its
own JavaScript runtime, separate from the page's: page scripts never
see the driver globals.

```sh
gao run examples/drive/login.js https://example.test/login
gao run -e "console.log(3+5)"   # prints 8: run code directly, no file
```

With `-e code` (alias `-eval`, repeatable) the program comes from
the command line instead of a file, and any positional arguments
become `asagao.args` rather than a script file name.

```js
const url = asagao.args[0];              // arguments after the script name
driver.get(url);                         // load + wait for scripts to settle
driver.findElement(By.name("user")).sendKeys("alice");
driver.findElement(By.css("button[type=submit]")).click();  // follows the navigation it causes
driver.wait(until.urlContains("/home"), 5000);
const el = driver.wait(until.elementLocated(By.css(".welcome")), 5000);
console.log(el.getText());
driver.saveScreenshot("home.png");
driver.quit();
```

- Methods are synchronous; errors are thrown as JavaScript errors
  whose `name` is the Selenium kind (`NoSuchElementError`,
  `StaleElementReferenceError`, `TimeoutError`,
  `ElementNotInteractableError`, `JavascriptError`,
  `UnsupportedOperationError`). An uncaught error exits with code 1
  and prints the stack to stderr.
- Locators: `By.css`, `By.id`, `By.name`, `By.className`,
  `By.tagName`, `By.linkText`, `By.partialLinkText` (no XPath).
  Waits: `driver.wait(condition, timeoutMs, message?)` with the
  `until.*` conditions or your own function. Element handles go
  stale after a full page load, as in Selenium.
- `driver.executeScript(src, ...args)` runs code in the page and
  returns its JSON-round-tripped result. `driver.navigate()` gives
  `back()` / `forward()` / `refresh()`, and
  `driver.manage().setTimeouts({implicit, pageLoad, script})` sets
  the waits (the implicit wait defaults to 0).
- By default the run uses a throwaway profile: cookies, the HTTP
  cache and Web Storage live in a temporary directory that is
  deleted at the end, so your own profile is never touched.
  `-profile dir` keeps them in a directory instead.
- The full API list is in [driver.md](driver.md).
  Runnable samples are in `examples/drive/`.

## Driving the browser from Selenium (gao serve)

`gao serve` runs an HTTP server speaking a subset of the W3C
WebDriver protocol, so the stock Selenium clients can drive a
headless asagao tab remotely — no custom client code needed
(Issue #287, stage 2):

```sh
gao serve   # binds 127.0.0.1:9515 and prints an access token to stderr
```

```python
# Python selenium, pointed at gao serve (the token travels in the
# /wd/<token> path prefix, since Selenium cannot add headers)
from selenium import webdriver
from selenium.webdriver.common.by import By

options = webdriver.ChromeOptions()
driver = webdriver.Remote(
    command_executor="http://127.0.0.1:9515/wd/<token>", options=options)
driver.get("https://example.test/login")
driver.find_element(By.NAME, "user").send_keys("alice")
driver.find_element(By.CSS_SELECTOR, "button[type=submit]").click()
print(driver.title)
driver.quit()
```

- Verified end to end with the real clients — selenium-webdriver
  for Node.js and Python's selenium — both running a login
  scenario (type into a form, submit, land on the next page).
- Covered: sessions, navigation, finding and operating elements,
  synchronous `executeScript`, screenshots, page source, timeouts
  and cookies. Not covered: XPath, `switchTo` (alerts, frames,
  windows) and asynchronous script execution.
- Localhost only by default (`-allow-remote`, with a warning,
  binds elsewhere). Every request needs the token, the session
  count is one, and element references go stale after a page
  load, as in Selenium. Details are in
  [driver.md](driver.md).

## Driving the browser from AI agents (gao mcp)

`gao mcp` runs a local Model Context Protocol (MCP) server over stdio
(newline-delimited JSON-RPC 2.0) for one headless asagao tab (Issue #648):

```sh
gao mcp                        # stdio MCP server with a throwaway profile
gao mcp -profile ./prof        # keep cookies, cache and Web Storage in ./prof
gao mcp -allow-file            # also allow local files in navigate / type
```

- Exposes tools for navigation (`navigate`, `back`, `forward`, `reload`),
  interaction (`click`, `type`, `evaluate`), inspection (`query` with
  `BoxGeometry` layout coordinates, `text`, `markdown`, `page_source`,
  `structured`) and rendering (`screenshot` as PNG image or SVG text).
- Profiles work like `gao run` (temporary directory deleted at shutdown
  unless `-profile` is given). By default only `http://` and `https://`
  URLs are allowed. Full tool reference and client config are in
  [mcp.md](mcp.md).

## How it works

- The HTML/CSS layout engine is html2pdf-go, included as the base of
  this repository (Go's `internal` package rule requires the browser
  code to live in the same module as the engine; engine updates are
  merged in from upstream). If html2pdf-go grows a public layout API,
  this repository can shrink to just the UI.
- `internal/giobackend` translates the laid-out page (text, boxes,
  lines, images) into Gio drawing operations.
- `internal/viewer` is the viewer: it displays the pages, handles
  scrolling, and dispatches link clicks.
