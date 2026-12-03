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
```

- `-timeout` / `-settle` are the page-settle wait after each load
  (the same meaning as in `gao render`).
- `-profile dir` keeps cookies, the HTTP cache and Web Storage in
  `dir`. Without it, a temporary profile is used and deleted when the
  run ends; your own profile is never read or written.
- Exit codes: 0 on success, 1 on a script or navigation failure (an
  uncaught exception prints its stack to stderr), 2 on usage errors.

## Globals

| Global | Meaning |
| --- | --- |
| `driver` | the Driver object below |
| `By` | locator constructors |
| `until` | wait-condition constructors |
| `Key` | special keys (`Key.ENTER` in stage 1) |
| `asagao.args` | the arguments after the script name, as an array of strings |
| `console.log/info/warn/error` | print to stdout (`log`, `info`) or stderr |

There is no `require`, no file access (except
`driver.saveScreenshot(path)`) and no process execution.

## Driver

| Method | Meaning |
| --- | --- |
| `driver.get(url)` | load an http(s) URL, a `file:` URL or a local file path, then wait for the page's scripts to settle (and follow a script-requested navigation) |
| `driver.getCurrentUrl()` | the current URL, fragment and same-document changes included |
| `driver.getTitle()` | the document title |
| `driver.getPageSource()` | the current DOM serialized as HTML |
| `driver.navigate()` | an object with `back()`, `forward()`, `refresh()` |
| `driver.findElement(by)` | the first matching element; throws `NoSuchElementError` |
| `driver.findElements(by)` | all matching elements (possibly an empty array) |
| `driver.wait(cond, timeoutMs, message?)` | poll a condition (an `until.*` value or a function called with `driver`) until it returns a truthy value, which becomes the result; throws `TimeoutError` |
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

| Method | Meaning |
| --- | --- |
| `click()` | dispatch the click (checkboxes/radios toggle first), run the default action (submit buttons submit, links navigate) and wait for any resulting navigation to finish loading |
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
removed, using a handle throws `StaleElementReferenceError`;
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

Errors thrown to the script are JavaScript `Error` objects whose
`name` is one of: `NoSuchElementError`,
`StaleElementReferenceError`, `TimeoutError`,
`ElementNotInteractableError`, `JavascriptError`,
`UnsupportedOperationError`, `InvalidSelectorError`.

## Notes and limits (stage 1)

- Form values have a single source of truth: the DOM. Values the
  page's own scripts write to `input.value` are exactly what a later
  submission sends, and `sendKeys` writes to the same place.
- `alert` / `confirm` / `prompt` keep the page engine's fixed
  behaviour; there is no `switchTo().alert()`. Frames, multiple
  windows and tabs are not supported; `target=_blank` links are
  followed in the same tab when they navigate at all.
- One process hosts one profile at a time: the script HTTP client
  and the Web Storage store path are process-wide in the engine
  (the same arrangement the viewer and `gao render` already use), so
  concurrent runs need separate processes.
- A WebDriver-compatible server (`gao serve`) is stage 2 of
  Issue #287 and is not part of this implementation; the Go API
  underneath (`internal/driver`) is protocol-independent so the
  server can be a second thin skin over it.

Runnable samples: `examples/drive/login.js` and
`examples/drive/screenshot.js`.
