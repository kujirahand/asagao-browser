# Driving asagao from JavaScript (`gao run`)

Issue #287, stage 1. `gao run script.js [args...]` runs a JavaScript
program you write, in a dedicated control runtime, and lets it operate
a headless asagao tab through a Selenium-style API. There is no
Node.js, no server process and no wire protocol: the script and the
browser live in one process, and the script's runtime is strictly
separate from the page's runtime (page scripts cannot see any of the
globals described here).

```sh
gao run [-timeout 10s] [-settle 300ms] [-profile dir] script.js [args...]
gao run [-timeout 10s] [-settle 300ms] [-profile dir] -e code [args...]
```

- `-e code` (alias `-eval`, Issue #319) runs the given code directly
  instead of a script file, for quick one-off programs:

  ```sh
  gao run -e "console.log(3+5)"   # prints 8
  ```

  The flag is repeatable: the pieces run in command-line order in
  one shared runtime, and the first failure stops the rest. In eval
  mode every positional argument is a script argument
  (`asagao.args`), never a script file name. Flags must come before
  the first positional argument (Go's flag parsing stops there), so
  write `-e` before any argument meant for the script.
- `-timeout` / `-settle` are the page-settle wait after each load
  (the same meaning as in `gao render`).
- `-profile dir` keeps cookies, the HTTP cache and Web Storage in
  `dir`. Without it, a temporary profile is used and deleted when the
  run ends; your own profile is never read or written.
- Exit codes: 0 on success, 1 on a script or navigation failure (an
  uncaught exception prints its stack to stderr), 2 on usage errors.
- The GUI build accepts the same subcommand as `asagao run
  script.js`: both binaries come from the same source. The run is
  headless either way — no window opens. (Driving a visible window
  is not supported; see Issue #305.)

## Promises

Since Issue #305 every driver and element method is
promise-returning, like selenium-webdriver: the operation runs when
the method is called, and the returned promise is already resolved
with the result (or rejected with the error). Write scripts with
`await` throughout; top-level `await` works because the script runs
wrapped in an async function. A method call without `await` still
performs its operation, but a failure then surfaces only as an
unhandled rejection — the script keeps running — so always `await`
(or attach `.catch(...)`).

## Globals

| Global | Meaning |
| --- | --- |
| `driver` | the prebuilt Driver object below |
| `Builder` | `new Builder().build()` creates another Driver, over its own new tab (same profile) |
| `By` | locator constructors |
| `until` | wait-condition constructors |
| `Key` | special keys (`Key.ENTER` in stage 1) |
| `asagao.args` | the arguments after the script name, as an array of strings |
| `asagao.readFile(path)` | promise of the file's contents as a UTF-8 string |
| `asagao.writeFile(path, text)` | promise that writes `text` to the file as UTF-8 |
| `console.log/info/warn/error` | print to stdout (`log`, `info`) or stderr |

There is no `require` and no process execution. File paths in
`asagao.readFile` / `asagao.writeFile` (and
`driver.saveScreenshot(path)`) are relative to the working
directory of the `gao run` process. A control script runs with the
full privileges of the user who started it: only run scripts you
trust.

## Driver

All methods below return promises; the tables show the resolved
value's meaning. A `Builder`-built driver has the same methods over
its own tab; quit each driver you build (the prebuilt `driver` and
any un-quit built drivers are also closed automatically at the
end).

| Method | Meaning |
| --- | --- |
| `driver.get(url)` | load an http(s) URL, a `file:` URL or a local file path, then wait for the page's scripts to settle (and follow a script-requested navigation). If the scripts are still running after the page load timeout, the promise rejects with `TimeoutError` |
| `driver.getCurrentUrl()` | the current URL, fragment and same-document changes included |
| `driver.getTitle()` | the document title |
| `driver.getPageSource()` | the current DOM serialized as HTML |
| `driver.navigate()` | an object with `back()`, `forward()`, `refresh()` |
| `driver.findElement(by)` | the first matching element; rejects with `NoSuchElementError` |
| `driver.findElements(by)` | all matching elements (possibly an empty array) |
| `driver.wait(cond, timeoutMs, message?)` | poll a condition (an `until.*` value or a function called with `driver`; the function may be `async`) until it returns a truthy value, which becomes the result; rejects with `TimeoutError` on timeout |
| `driver.executeScript(src, ...args)` | run `src` in the page (it may use `return`); arguments and the result cross as JSON, so functions and DOM nodes come back as `null` |
| `driver.takeScreenshot()` | the page as a base64 PNG string |
| `driver.saveScreenshot(path)` | write the page as a PNG file |
| `driver.manage().setTimeouts({implicit, pageLoad, script})` | set waits in milliseconds; a missing key is left alone. The implicit wait defaults to 0 |
| `driver.manage().getTimeouts()` | the current waits |
| `driver.quit()` | close the tab (also done automatically at the end) |

## Locators (`By`)

`By.css(sel)` (the engine's selector subset), `By.id(x)`,
`By.name(x)`, `By.className(x)`, `By.tagName(x)`, `By.linkText(x)`
(anchors whose normalized text equals `x`), `By.partialLinkText(x)`.
There is no `By.xpath` in stage 1; use `By.css` or `executeScript`.

## Elements

All methods below return promises, like the driver's.

| Method | Meaning |
| --- | --- |
| `click()` | dispatch the click (checkboxes/radios toggle first), run the default action (submit buttons submit, links navigate; clicking a `<label>` or anything inside it toggles its checkbox/radio or presses its submit button, unless the click landed on a link inside the label) and wait for any resulting navigation to finish loading |
| `sendKeys(text)` | append text to a text input or textarea and fire `input`/`change`; `Key.ENTER` submits the form implicitly |
| `clear()` | empty a text input or textarea |
| `submit()` | submit the element's form with no submitter |
| `getText()` | the normalized text |
| `getAttribute(name)` | the attribute value, or `null` |
| `getProperty(name)` | live properties: `value` and `checked` in stage 1 |
| `getTagName()` | the tag name |
| `isDisplayed()` | whether the layout produced a box for the element |
| `isEnabled()` / `isSelected()` | disabledness / checkedness or option selectedness |
| `getRect()` | `{x, y, width, height}` in points |
| `findElement(by)` / `findElements(by)` | search descendants |

Element handles refer to a node of one document generation. After a
full document load (a navigation, a reload) or when the node was
removed, using a handle rejects with `StaleElementReferenceError`;
same-document changes (`history.pushState`, fragment jumps) do not
stale a handle.

## Waits (`until`)

`until.elementLocated(by)`, `until.elementIsVisible(el)`,
`until.elementTextContains(el, text)`, `until.titleIs(s)`,
`until.titleContains(s)`, `until.urlIs(s)`, `until.urlContains(s)`,
`until.stalenessOf(el)`. Conditions are polled every 50 ms.
`NoSuchElementError` and `StaleElementReferenceError` inside a
condition mean "not yet", as in Selenium.

## Errors

Errors reach the script as rejected promises whose reason is a
JavaScript `Error` object with `name` one of: `NoSuchElementError`,
`StaleElementReferenceError`, `TimeoutError`,
`ElementNotInteractableError`, `JavascriptError`,
`UnsupportedOperationError`, `InvalidSelectorError`. An unhandled
rejection at the top level ends the run with exit code 1, like an
uncaught exception.

## Migration notes (scripts written before Issue #305)

The stage-1 API was synchronous; the promise API breaks it in
specific places:

- Add `await` (or `.then(...)`) wherever a result is used:
  `const el = await driver.findElement(By.id("x")); await
  el.sendKeys("...")`. Chained calls such as
  `driver.findElement(...).sendKeys(...)` no longer work — the
  promise has no element methods.
- `try`/`catch` around `await`ed calls works as before, and
  `.catch(e => ...)` is also available.
- Without `await`, operations still run, but their results are
  promises (so `driver.getTitle()` prints as a promise, not the
  title) and their failures do not stop the script.
- Function conditions passed to `driver.wait` may now be `async`
  and `await` driver calls inside; synchronous conditions keep
  working but receive the promise-returning driver, so they can
  only test values they already hold.
- `driver.get` (and `navigate().back()/forward()/refresh()`) now
  reject with `TimeoutError` when the page's scripts do not settle
  within the page load timeout; earlier versions warned and
  continued.

## Watching the run (`-visible`)

```sh
asagao run -visible script.js
```

`-visible` opens a window that shows the page the script is driving,
live. It needs the browser build (`asagao`); the CGO-free `gao`
command has no window and exits with an error.

- The window is observation only: clicks and typing inside the page
  are not forwarded, so only the script can operate the page. You can
  scroll it with the mouse wheel or the Up / Down / PageUp / PageDown /
  Home / End keys.
- Only the tab of the initial driver is shown. Tabs of additional
  drivers made with `Builder` stay headless.
- The window refreshes about twice a second and its title follows the
  page title and URL.
- Closing the window stops the run and the exit code is 1. When the
  script finishes, the window closes and the script's exit code is
  used.

## Notes and limits (stage 1)

- Form values have a single source of truth: the DOM. Values the
  page's own scripts write to `input.value` are exactly what a later
  submission sends, and `sendKeys` writes to the same place.
- `alert` / `confirm` / `prompt` keep the page engine's fixed
  behaviour (alerts are only logged, `confirm` returns `false`,
  `prompt` returns `null`); there is no `switchTo().alert()`. Frames, multiple
  windows and tabs are not supported; `target=_blank` links are
  followed in the same tab when they navigate at all.
- One process hosts one profile at a time: the script HTTP client
  and the Web Storage store path are process-wide in the engine
  (the same arrangement the viewer and `gao render` already use), so
  concurrent runs need separate processes.
- A WebDriver-compatible server (`gao serve`, stage 2 of
  Issue #287) is described in the next section; it is a second
  thin skin over the same Go API (`internal/driver`).

Runnable samples: `examples/drive/login.js` and
`examples/drive/screenshot.js`.

## WebDriver server (`gao serve`)

Stage 2 of Issue #287. `gao serve` runs an HTTP server speaking a
subset of the W3C WebDriver protocol, so the stock Selenium
clients (selenium-webdriver for Node.js, Python's selenium, and
others) can drive a headless asagao tab remotely:

```sh
gao serve [-addr 127.0.0.1] [-port 9515] [-allow-remote] [-token TOKEN] \
          [-profile dir] [-timeout 10s] [-settle 300ms]
```

- The default port 9515 is the ChromeDriver convention, so client
  examples work with only the URL changed.
- The GUI build accepts the same subcommand as `asagao serve`
  (both binaries come from the same source); the server is
  headless either way.
- `-profile`, `-timeout` and `-settle` mean the same as in
  `gao run`. The server runs until SIGINT or SIGTERM.
- Startup prints the access token to stderr. Every request must
  carry it, either as an `Authorization: Bearer <token>` header or
  as a `/wd/<token>` URL path prefix:

  ```js
  // selenium-webdriver (Node.js) cannot add headers, so it uses
  // the path prefix form:
  const driver = await new Builder()
    .usingServer('http://127.0.0.1:9515/wd/<token>')
    .withCapabilities({ browserName: 'asagao' })
    .build();
  ```

  ```python
  # Python selenium, same idea:
  driver = webdriver.Remote(
      command_executor='http://127.0.0.1:9515/wd/<token>',
      options=options)
  ```

- `-token` fixes the token instead of generating one; treat it
  like a password.

### Security model

The server hands full control of a browser to whoever can reach
it, so it is locked down by default:

- It binds to 127.0.0.1 only. Binding another address requires
  `-allow-remote` and prints a warning; the token is then the
  only protection.
- Requests with an `Origin` header are refused, the `Host` header
  must name the loopback interface (or the bind host) and the
  listen port (the DNS-rebinding defence), and no CORS headers
  are ever emitted.
- One session at a time: a second New Session is refused with a
  `session not created` error until the first is deleted.

### Endpoints

All commands of the W3C subset below are implemented. Errors are
returned in the W3C form (`{"value": {"error": ..., "message":
..., "stacktrace": ...}}`) with the matching HTTP status; the
driver's error names map to `no such element`,
`stale element reference`, `element not interactable`,
`invalid selector`, `invalid argument`, `invalid cookie domain`, `javascript error`,
`timeout`, `unsupported operation`, `no such window`,
`invalid session id`, `session not created` and
`unknown command` / `unknown error`.

| Command | Endpoint |
| --- | --- |
| New Session / Delete Session | `POST /session`, `DELETE /session/{id}` |
| Status | `GET /status` |
| Navigate To / Get Current URL | `POST` / `GET /session/{id}/url` |
| Get Title | `GET /session/{id}/title` |
| Back / Forward / Refresh | `POST /session/{id}/back`, `/forward`, `/refresh` |
| Find Element / Find Elements | `POST /session/{id}/element`, `/elements` |
| Find Element(s) From Element | `POST /session/{id}/element/{eid}/element`, `/elements` |
| Element Click / Clear / Send Keys | `POST /session/{id}/element/{eid}/click`, `/clear`, `/value` |
| Get Element Text / Tag Name | `GET /session/{id}/element/{eid}/text`, `/name` |
| Get Element Attribute / Property | `GET /session/{id}/element/{eid}/attribute/{name}`, `/property/{name}` |
| Get Element Rect | `GET /session/{id}/element/{eid}/rect` |
| Is Element Displayed / Enabled / Selected | `GET /session/{id}/element/{eid}/displayed`, `/enabled`, `/selected` |
| Execute Script (sync) | `POST /session/{id}/execute/sync` |
| Take Screenshot | `GET /session/{id}/screenshot` |
| Get Page Source | `GET /session/{id}/source` |
| Get / Set Timeouts | `GET` / `POST /session/{id}/timeouts` |
| Get All Cookies / Get Named Cookie | `GET /session/{id}/cookie`, `/cookie/{name}` |
| Add Cookie | `POST /session/{id}/cookie` |
| Delete Cookie / Delete All Cookies | `DELETE /session/{id}/cookie/{name}`, `/cookie` |

Locator strategies: `css selector`, `link text`,
`partial link text`, `tag name`, `class name`, `id`, `name`.
`xpath` is refused with `invalid argument` (there is no XPath
engine). Element references use the W3C identifier key
(`element-6066-11e4-a52e-4f735466cecf`); the reference table is
dropped on every document change, so old references report
`stale element reference`.

### Stage 2 notes and limits

- Execute Script arguments and results may carry element
  references (converted through the same table); a script
  returning an element, or an array containing elements, yields
  references back. Only the synchronous Execute Script is
  supported; `execute/sync`'s sibling `execute/async` answers
  `unsupported operation`.
- Element Send Keys understands the WebDriver key codes
  (the U+E000 private-use range): Enter submits implicitly,
  Backspace deletes the last character, Tab moves focus to the
  next focusable element, Shift/Control/Alt/Meta are held until
  the Null code or the end of the text, and the remaining codes
  fire `keydown`/`keyup` events (Delete is events-only: the
  caret model is "always at the end"). The same handling applies
  to `sendKeys` in `gao run`.
- Element Send Keys on a file input takes a local file path —
  a path on the machine running `gao serve`, since there is no
  file-upload endpoint — and the file is sent with the next form
  submission. One file per input; several newline-separated
  paths are refused. Treat this as a real capability of the
  token: its holder can make the server read any file the
  `gao serve` process can read and submit it to a page's form
  endpoint, so only share the token with trusted operators.
- Cookies read back through the endpoints carry only name and
  value: the standard library's cookie jar does not expose the
  path, domain or expiry of stored cookies. Cookies added
  through Add Cookie live in the jar only and are not written
  to the persistent cookie file (cookies a server sets during
  page loads are persisted as usual).
- `file:` page loads are refused in `gao serve` sessions
  (Navigate To accepts http(s) URLs only), unlike `gao run`.
- No `switchTo()` for alerts, frames or windows; one window,
  one session. Actions (coordinate input) are not implemented.
