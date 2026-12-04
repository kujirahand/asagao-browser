![asagao-browser](docs/logo-800.png)

# asagao-browser

[日本語版はこちら](README-ja.md)

asagao is a mini browser written in Go. It can display HTML, Markdown and SVG.

It works as an ordinary web browser, and it can also export any page as an image or a PDF.

By specifying a CSS query, you can use it for scraping. It can also be used as a linter.

It is pure Go, so it uses neither Chromium nor WebView. Its JavaScript engine is [goja](https://github.com/dop251/goja) as well.

The distribution size (gzip) is under 15 MB. (Chromium is over 170 MB.) However, asagao does not support all of HTML/CSS/JS.

## Current status

Working:

- HTML/CSS/JS rendering and scripting
- Parser and linter reliability: verified against html5lib-tests /
  Web Platform Tests, the shared conformance suites used by the major
  browsers (Issue #166). Of 10,766 cases in total, tree construction
  matches 94.5% (1,864/1,973), the tokenizer 86.1% (5,871/6,820),
  and the linter 76.7% (1,514/1,973). The remaining mismatches are
  recorded as a known-failure baseline, and the test fails if a new
  mismatch appears, so reliability is now quite high
  (run it with `just test-html5lib`)
- Direct display of Markdown files
- GET/POST form submission
- Vector rendering: text is drawn from glyph outlines, so pages stay
  crisp at any window size
- Mouse-wheel scrolling
- Drag to select page text and copy it as plain text with Ctrl+C or Cmd+C.
  Double-click to select a word, triple-click to select a line, or press
  Ctrl+A or Cmd+A to select the page text. Drag near the viewport edge to
  scroll while selecting. Press Esc or click a blank area to clear the selection.
- Clickable links: links navigate to the target page (local or web),
  in-page `#fragment` links jump to their target, and Alt+Left goes
  back in history
- Networking: http/https pages are fetched together with their
  stylesheets and images and rendered (SVG images are rasterized
  and displayed)
- Cookies (persisted across runs) and an HTTP cache on disk
- Forms: text input, checkboxes, radio buttons, drop-downs and
  submission, including multipart forms
- JavaScript, as an optional build (see below): DOM reading and
  writing (including `innerHTML`), click and submit events,
  timers (`setTimeout` / `setInterval`), dynamically inserted
  scripts, `XMLHttpRequest` and `fetch`, `location`, and Web
  Storage (`localStorage` persists per origin; `sessionStorage`
  lasts for the run), plus the basic Web Crypto surface
  (`getRandomValues`, `randomUUID`, `subtle.digest`)
- A toolbar: a "←" back button, a "↻" reload button, a URL field (Enter
  navigates; a bare host name gets https://), a "☆/★" bookmark button,
  and a "≡" popup menu (Bookmarks, History > Show History / Back /
  Forward / Reload Page, Settings, Save > Save as PDF / Save as PNG /
  Save as Text, Debug > View Page Source / Console). The window title shows the page's
  `<title>` or the result of a save. Each export creates a new folder
  in `~/Downloads` and saves the current document as one PDF, one PNG
  per A4 page, or plain text (`page.txt`).
- Debug > Console shows recent JavaScript messages and errors from the current
  page, including those produced before the console opened. Enter JavaScript
  and press Enter or click Run to execute it in the current page and see its
  result.
- Japanese text rendering, and Japanese IME input verified with Gio's
  Editor widget (used by the address bar and forms)

Not yet:

- Some JavaScript APIs: most of SubtleCrypto beyond `digest`, the
  `Request` / `Response` / `Headers` constructors, and the
  `blob()` / `formData()` body readers
- Inline `<svg>` elements (an SVG referenced as an image works)
- Rendering coverage follows the html2pdf-go engine; some elements and
  CSS are not supported yet
- For a detailed list of unsupported HTML tags, CSS properties, and JS
  objects, see [docs/unsupported.md](docs/unsupported.md)

## Build and run

Requirements:

- Go (the version in `go.mod`)
- On Linux: the X11 / Wayland development libraries Gio needs
- A Japanese font if you want to read Japanese pages (the engine uses
  system fonts)

```sh
go build -tags 'novulkan browser' -o asagao ./cmd/asagao
```

This builds the single `asagao` command, which has four subcommands:
`asagao browser` (the viewer window), `asagao render` (headless
rendering and PDF conversion), `asagao lint` (compatibility check)
and `asagao query` (extract elements matching a CSS selector, as JSON).

The `novulkan` tag builds without the Vulkan headers and uses the
OpenGL renderer instead. The `browser` tag selects the GUI code: it is
kept out of the default build so that a plain `go test ./...` never
needs the GUI platform libraries.

Adding the `asagao_js` tag builds the viewer with JavaScript (the
goja engine linked in). Measured on linux/amd64 with Go 1.27.3 on
2026-12-03:

| Build | Binary | Stripped | Stripped + gzip |
| --- | ---: | ---: | ---: |
| Without JavaScript | 22.8 MB | 16.3 MB | 6.6 MB |
| With JavaScript | 36.3 MB | 26.3 MB | 10.0 MB |
| Difference | +13.5 MB | +10.0 MB | +3.4 MB |

The engine costs roughly 13 MB of binary, which is why it stays an
opt-in build tag rather than a default.

`just build` and both release binaries (`asagao` and `gao`) enable
`WebSocket`. When building with `go build` directly, add both
`asagao_js` and `asagao_websocket` to your build tags.

## Run

```sh
./asagao browser sample/sample.html
./asagao browser https://example.com/
./asagao sample/sample.html                     # shortcut for asagao browser
```

Pass a local HTML file or an http/https URL as the argument. The first
argument of `asagao` is treated as a page to open when it starts with
`http://` or `https://`, names an existing file, or ends in `.html`,
`.htm` or `.md`.

`asagao browser` needs a build with the `browser` tag. A build without it
(for example the `go build ./cmd/asagao` of a plain checkout) still has
`render` and `lint`, and `asagao browser` reports that browser mode is
not included in this build.

## Headless rendering (asagao render)

`asagao render` loads a page, runs its JavaScript, waits for it to
settle, and writes the result without opening a window. Use it to see
what a script-built page really looks like, from a script or from an AI
agent. It shares the loader, script engine and layout of the viewer, but
it needs no GUI libraries and no `browser` tag.

```sh
go build -tags asagao_js -o bin/asagao ./cmd/asagao
```

`just build` builds it too. JavaScript needs the `asagao_js` tag: without
it the command still works, but the page is rendered as its HTML left it
(it prints `JS: disabled` to stderr; `JS: enabled` otherwise). `-nojs`
skips the scripts (and the wait for the page to settle) even in a build
with JavaScript; `-js` (the default) is its opposite.

```sh
asagao render page.html                         # page.png (2x scale)
asagao render -i page.html                      # -i is the same as the argument
asagao render https://example.com/ -o out.png
asagao render page.html -o out.svg              # one <text> per run
asagao render page.html -format svg -svg-text outline -o out.svg
asagao render page.html -format text -o -       # item list on stdout
asagao render page.html -format json -debug     # page.json with details
asagao render page.html -format dom -o -        # DOM after the scripts ran
asagao render page.html -nojs -o out.png        # do not run the scripts
asagao render -script 'document.title = "x"' page.html   # run your own JS in the page
asagao render -script-file setup.js page.html   # the same, from a file
```

- Input is a local file or an http/https URL. A URL goes through the
  viewer's loader (persistent cookies and HTTP cache); subresources that
  fail to download are reported on stderr as `RESOURCE FAILED <url>`.
  Cookies, the cache and Web Storage are shared with the viewer, so a
  page can read and write the same profile the viewer uses.
- `-format` is `png` (default), `svg`, `text`, `dom` or `json`; without it
  the `-o` extension decides (`.svg`, `.txt`, `.html`, `.json`). Without
  `-o` the output is named after the input (`page.png`, `page.svg`,
  `page.txt`, `page.json`, `page.dom.html`); `-o -` writes to stdout.
  Several pages (png, svg) are written as `name-1.png`, `name-2.png`, ...
  and cannot go to stdout.
- After the page is parsed, the command polls the script engine every
  50 ms and treats the page as finished when no script job (timer, event,
  fetch callback) has run for `-settle` (default 300ms). If scripts are
  still running after `-timeout` (default 10s), it prints a warning and
  renders the page as it is. A timer that fires later than `-settle` is
  therefore missed; raise `-settle` for such pages.
- `-script <code>` and `-script-file <path>` run your own JavaScript in
  the page after it has settled and before it is rendered, so the output
  reflects what the code changed. Both can be repeated and run in the
  order given. The last script's return value is printed to stderr as
  `SCRIPT RESULT <value>`; a script error aborts with exit code 1 and
  names the script. The injected code is your own and runs with the
  same privileges as the page's scripts (DOM, fetch and so on; goja has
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
- The full API list is in [docs/driver.md](docs/driver.md).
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
  [docs/driver.md](docs/driver.md).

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

## License

MIT
