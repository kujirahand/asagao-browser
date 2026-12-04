# Driving asagao from Selenium (WebDriver)

`gao serve` turns asagao into a small WebDriver server. It speaks a
subset of the [W3C WebDriver](https://www.w3.org/TR/webdriver2/)
protocol, so the Selenium client library you already know — for
Python, Node.js, and other languages — can drive a headless asagao
tab: open pages, fill in forms, click buttons, follow the
navigation, read text back, and take screenshots. No Chrome or
Firefox is involved; the page is rendered by asagao itself.

This is stage 2 of Issue #287. If you do not need a separate
client program, [`gao run`](driver.md) drives the same engine from
a JavaScript file in a single process instead. This guide covers
the server.

## 1. Start the server

```sh
gao serve
```

This binds `127.0.0.1:9515` (the ChromeDriver port convention, so
client examples work with only the URL changed) and prints a line
like this to stderr:

The GUI build accepts the same subcommand as `asagao serve` — both
binaries come from the same source — and the server is headless
either way; no window opens.

```text
gao serve: listening on 127.0.0.1:9515
gao serve: access token: <token>
```

The token is generated at every startup. Every request must carry
it; treat it like a password, because whoever holds it controls
the browser (see [Security](#7-security) below). The server runs
until you stop it with Ctrl+C (SIGINT) or SIGTERM.

Options:

| Option | Meaning |
| --- | --- |
| `-addr 127.0.0.1` | Bind address. Anything else also needs `-allow-remote`. |
| `-port 9515` | Listen port. |
| `-allow-remote` | Allow binding a non-loopback address; prints a warning. |
| `-token TOKEN` | Fix the token instead of generating one. |
| `-profile dir` | Keep cookies, the HTTP cache and Web Storage in this directory. Without it, a throwaway profile is used and deleted at exit. |
| `-timeout 10s` | Page-load timeout (same meaning as in `gao run`). |
| `-settle 300ms` | How long scripts must stay quiet before a page counts as loaded. |

Only **one session** can exist at a time. A second attempt to
create a session is refused with a `session not created` error
until the first session is deleted (`driver.quit()`).

## 2. Connect from Python

Install the client as usual:

```sh
pip install selenium
```

Selenium's remote connection cannot add an `Authorization`
header, so pass the token in the URL as the `/wd/<token>` path
prefix:

```python
from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions as EC
from selenium.webdriver.support.ui import WebDriverWait

TOKEN = "..."  # the token gao serve printed at startup
options = webdriver.ChromeOptions()
driver = webdriver.Remote(
    command_executor=f"http://127.0.0.1:9515/wd/{TOKEN}",
    options=options)
try:
    driver.get("https://example.test/login")
    driver.find_element(By.NAME, "user").send_keys("alice")
    driver.find_element(By.NAME, "pass").send_keys("s3cret")
    driver.find_element(By.CSS_SELECTOR, "button[type=submit]").click()

    WebDriverWait(driver, 10).until(EC.url_contains("/home"))
    welcome = driver.find_element(By.CSS_SELECTOR, ".welcome")
    print(welcome.text)
finally:
    driver.quit()
```

Notes on this example:

- `webdriver.ChromeOptions()` is only a capabilities container
  here; no Chrome is started. The capabilities are accepted and
  the browser that answers is asagao.
- `click()` does not return until the navigation it caused (a
  form submission, a link, a script-driven `location` change) has
  finished loading, so the `WebDriverWait` above is a safety net
  rather than a requirement for plain submissions.
- This exact flow — log in and read the welcome text on the
  landing page — is run as an end-to-end test against the real
  Python selenium package in this repository's test suite.

## 3. Connect from Node.js

```sh
npm install selenium-webdriver
```

```js
const { Builder, By, until } = require('selenium-webdriver');

async function main() {
  const TOKEN = '...';  // the token gao serve printed at startup
  const driver = await new Builder()
    .usingServer(`http://127.0.0.1:9515/wd/${TOKEN}`)
    .withCapabilities({ browserName: 'asagao' })
    .build();
  try {
    await driver.get('https://example.test/login');
    await driver.findElement(By.name('user')).sendKeys('alice');
    await driver.findElement(By.name('pass')).sendKeys('s3cret');
    await driver.findElement(By.css('button[type=submit]')).click();

    await driver.wait(until.urlContains('/home'), 10000);
    const welcome = await driver.findElement(By.css('.welcome'));
    console.log(await welcome.getText());
  } finally {
    await driver.quit();
  }
}
main();
```

The Node client is covered by the same end-to-end login test as
the Python one.

If your client *can* set headers (for example, when you talk to
the server with plain HTTP requests of your own), the other form
works too: send `Authorization: Bearer <token>` and use the plain
paths (`/session`, `/session/{id}/url`, …) without the `/wd/`
prefix.

## 4. Locators

| Selenium | Strategy sent | Notes |
| --- | --- | --- |
| `By.CSS_SELECTOR` / `By.css` | `css selector` | The selector subset asagao's CSS engine understands. |
| `By.ID` / `By.id` | `id` | |
| `By.NAME` / `By.name` | `name` | |
| `By.CLASS_NAME` / `By.className` | `class name` | |
| `By.TAG_NAME` / `By.tagName` | `tag name` | |
| `By.LINK_TEXT` / `By.linkText` | `link text` | Exact match on the link's visible text. |
| `By.PARTIAL_LINK_TEXT` / `By.partialLinkText` | `partial link text` | Substring match. |
| `By.XPATH` / `By.xpath` | `xpath` | **Not supported** — refused with `invalid argument`; there is no XPath engine. Use a CSS selector or `execute_script` instead. |

`find_element` raises the usual `NoSuchElementException` when
nothing matches; `find_elements` returns an empty list. Searching
from an element (`element.find_element(...)`) searches that
element's descendants.

## 5. Waits and timeouts

- **Page loads** are awaited by the commands themselves:
  `driver.get(...)`, a click that navigates, `back()`,
  `forward()` and `refresh()` return only after the new page has
  loaded and its scripts have settled.
- **Implicit wait** is 0 by default, as in Selenium. Set it (and
  the other timeouts) through the standard timeouts API:

  ```python
  driver.set_timeouts(implicit=500, page_load=10, script=5)
  ```

- **Explicit waits** work as usual — `WebDriverWait` in Python,
  `driver.wait(until...)` in Node.js — polling conditions such as
  "element located" and "URL contains".

Element references behave as in Selenium: after a full page load
the document is replaced, and using an element found before it
raises `StaleElementReferenceException`. Find the element again
(or wait for it with an explicit wait) after each navigation.

## 6. Common tasks

**Screenshot** — returns a PNG of the laid-out page:

```python
driver.save_screenshot("page.png")
```

**Page source** — the serialized DOM of the current document:

```python
html = driver.page_source
```

**Run JavaScript in the page** — synchronous `execute_script`
only. Arguments and return values may include elements; they are
converted to and from element references:

```python
count = driver.execute_script(
    "return document.querySelectorAll('li').length")
```

**History**:

```python
driver.back()
driver.forward()
driver.refresh()
```

**Cookies** — read all, add, delete:

```python
cookies = driver.get_cookies()
driver.add_cookie({"name": "session", "value": "abc"})
driver.delete_cookie("session")
driver.delete_all_cookies()
```

Two caveats: cookies read back carry only name and value (the
cookie jar does not expose a stored cookie's path, domain or
expiry), and cookies added through the API live in the jar only —
they are not written to the persistent cookie file. Cookies a
server sets while pages load are persisted as usual when a
`-profile` directory is used.

**Typing and special keys** — `send_keys` understands the
WebDriver key codes: Enter submits a form implicitly, Backspace
deletes the last character, Tab moves focus to the next focusable
element (following input goes there), Shift/Control/Alt/Meta are
held until the Null code or the end of the text, and the other
codes fire `keydown`/`keyup` events. Delete is events-only,
because the caret model is "always at the end".

**File input** — `send_keys` on an `<input type=file>` takes a
local file path *on the machine running `gao serve`* (there is no
file-upload endpoint), and the file is sent with the next form
submission. One file per input; several newline-separated paths
are refused. Read the security note below before using this.

## 7. Security

The server hands full control of a browser to whoever can reach
it, so it is locked down by default:

- It binds to `127.0.0.1` only. Binding another address requires
  `-allow-remote` and prints a warning; after that, the token is
  the only protection, so do not expose it to an untrusted
  network.
- Every request needs the token (401 without it). Requests with
  an `Origin` header are refused (403), the `Host` header must
  name the bind host and the listen port (the DNS-rebinding
  defence), and no CORS headers are ever emitted — a web page in
  another browser cannot talk to the server.
- The token also confers the file-input capability above: its
  holder can make the `gao serve` process read a local file and
  submit it to a page's form. Share the token only with trusted
  operators, and prefer a fixed `-token` only where you can keep
  it secret.
- `file:` page loads are refused in serve sessions: Navigate To
  accepts `http:`/`https:` URLs only.

## 8. Limitations

- One session, one window. No `switch_to` for alerts, frames or
  windows; a page that opens a new window does not create one.
- No asynchronous script execution: `execute/async` answers
  `unsupported operation`. Use the synchronous form.
- No Actions (coordinate input, drag and drop), no XPath.
- Errors come back in the W3C form with the standard error names
  (`no such element`, `stale element reference`,
  `element not interactable`, `invalid selector`,
  `invalid argument`, `invalid cookie domain`, `javascript
  error`, `timeout`, `unsupported operation`,
  `invalid session id`, `session not created`,
  `unknown command`), so client libraries raise their usual
  exception types.

## 9. Troubleshooting

| Symptom | Likely cause |
| --- | --- |
| `session not created` on startup | Another session is still open. Quit it first (or restart `gao serve`). |
| 401 `a valid access token is required` | The token in the URL or header does not match the one printed at startup. Restarting the server generates a new one. |
| 403, `Host header ... is not accepted` | You are reaching the server under a different host name or port than it bound (for example through a proxy or a tunnel). Connect to the bind address directly. |
| `invalid session id` | The session was deleted, or the server was restarted. Create a new session. |
| `stale element reference` | The page navigated after the element was found. Find it again after the navigation. |
| `invalid argument` for a locator | XPath was used. Switch to a CSS selector. |
| The client hangs on connect | Check the server is running and that you used the WebDriver port (9515 by default), not a page's port. |

For the full endpoint table and the `gao run` API, see
[driver.md](driver.md).
