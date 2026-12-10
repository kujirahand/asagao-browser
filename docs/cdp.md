# Chrome DevTools Protocol (`gao cdp`)

`gao cdp` serves a minimum set of the Chrome DevTools Protocol (CDP) for one headless asagao tab (Issue #448). It is a thin skin over the same driver API as [`gao serve`](driver.md) and `gao run`, and it exists to show that CDP clients can drive asagao. It is **not** a complete CDP implementation: see [Not supported](#not-supported).

```
gao cdp [-addr 127.0.0.1] [-port 9222] [-token T] [-profile DIR]
        [-timeout D] [-settle D] [-allow-remote]
```

| Flag | Meaning |
|---|---|
| `-addr` | Interface to bind. Anything but a loopback address needs `-allow-remote`. |
| `-port` | Port to listen on (default 9222, Chrome's `--remote-debugging-port`). |
| `-token` | Access token. Default: a random token printed to stderr at startup. |
| `-profile` | Profile directory for cookies, cache and Web Storage. Default: a temporary directory deleted at shutdown. |
| `-timeout`, `-settle` | Page-load waiting, as in `gao run` / `gao serve`. |
| `-allow-remote` | Allow binding a non-loopback address (dangerous). |

JavaScript needs a build with it (the release `gao` and `asagao` have it); without it, pages render without running their scripts and `Runtime.evaluate` has nothing to run in.

The WebSocket transport needs a build with the `asagao_websocket` tag (the release builds have it, as with the page WebSocket API). In a build without it, the `/json` endpoints still work and the `/devtools/*` endpoints answer 501.

## Security

The server hands full control of a browser to whoever can reach it, so it is locked down like `gao serve`:

- It binds to `127.0.0.1` by default. Other addresses need `-allow-remote` and print a warning.
- Every request needs the access token, in one of three forms:
  - an `Authorization: Bearer <token>` header;
  - a `/cdp/<token>` URL path prefix (for example `http://127.0.0.1:9222/cdp/<token>/json/version`), for clients that cannot set headers;
  - a `?token=<token>` query, **on WebSocket (`/devtools/...`) paths only**, because browser-side WebSocket clients often cannot set headers. The `webSocketDebuggerUrl` values this server returns carry it.
- The query token travels in the URL, so it can end up in logs of proxies and clients. This is acceptable only because the server is meant for localhost; do not expose it with `-allow-remote` on an untrusted network.
- There is no TLS: with `-allow-remote`, the token and all traffic travel in plain text over HTTP/WebSocket, so anyone who can observe the path can take over the browser. Treat `-allow-remote` as usable only on a network you fully trust.
- Requests with an `Origin` header are refused, the `Host` header must name the loopback interface (or the bind host) and the listen port, and no CORS headers are emitted.
- `Page.navigate` accepts only `http://` and `https://` URLs and `about:blank`, and `Target.createTarget` only http(s) URLs, so a client cannot read the server's files through `file:`.
- There is one tab, shared by all connections. Commands from several connections are serialized.

## HTTP endpoints

| Endpoint | Result |
|---|---|
| `GET /json/version` | `Browser` (`Asagao/<version>`), `Protocol-Version` (`1.3`), `User-Agent`, `V8-Version` and `WebKit-Version` (empty), `webSocketDebuggerUrl` (browser endpoint). |
| `GET /json/list`, `GET /json` | An array with the one page: `id`, `type` (`page`), `title`, `url` (`about:blank` before the first load), `webSocketDebuggerUrl`. |
| `GET /json/new`, `PUT /json/new` | The one page as a single object (the `/json/list` entry, not an array). With `?url=`, the tab navigates there first (http(s) only); without it, nothing navigates. Chrome requires PUT; GET is accepted too because many clients use it. |
| `GET /json/activate/<id>` | `Target activated` for the one page's id; an unknown id is an error. |
| `GET /json/close/<id>` | `Target closed` for the one page's id: the tab is shut down and the target is back to `about:blank`, ready to be used again. An unknown id is an error. |

`/json/protocol` is not implemented.

## WebSocket

Connect to the `webSocketDebuggerUrl` of `/json/list` (`/devtools/page/<id>`) or of `/json/version` (`/devtools/browser/<id>`). Both operate on the same single tab, and both accept every supported method.

Messages are the usual CDP JSON: `{"id":1,"method":"Domain.method","params":{}}` is answered by `{"id":1,"result":{}}` or `{"id":1,"error":{"code":-32601,"message":"..."}}`; events are messages without an `id`. A `sessionId` field is echoed back on the response and on the events the request causes. There is one page, so a request on a flatten session (see [Sessions](#sessions)) behaves exactly like a browser-level one; an unknown `sessionId` is accepted and echoed too.

### Sessions

`Target.attachToTarget {targetId, flatten: true}` returns a `sessionId` and sends `Target.attachedToTarget`; later messages carry `"sessionId"` as in Chrome's flatten mode. Sessions belong to the WebSocket connection that created them (events go only to that connection). Only the one page target exists, so every session drives the same tab. Legacy (non-flatten) attach is not supported: it returns `{}`.

Error codes: `-32700` (not JSON), `-32600` (missing `id` or `method`), `-32601` (unknown method), `-32602` (invalid parameters), `-32000` (the command failed).

## Supported methods

| Method | Behavior |
|---|---|
| `Browser.getVersion` | `protocolVersion`, `product` (`Asagao/<version>`), `revision` (empty), `userAgent`, `jsVersion` (empty). |
| `Target.getTargets` | `targetInfos` with the one page (`targetId` is the page id). The `targetInfo` includes `browserContextId` (the default context's id). |
| `Target.createTarget {url}` | Navigates the **existing** tab (no new tab is ever created) and returns `{targetId}`, the page id. An empty or `about:blank` url navigates nowhere: `about:blank` is the "new page" call clients make, and the shared tab keeps its page (use `Page.navigate` to actually go to the blank page). If auto-attach is on and no page is attached to this connection yet, `Target.targetCreated` and `Target.attachedToTarget` are sent before the response. An unknown or disposed `browserContextId` is `-32000`. |
| `Target.activateTarget {targetId}` | Succeeds for the page id; an error for any other id. |
| `Target.closeTarget {targetId}` | A **no-op** that returns `{success: true}`: the tab is the session itself and stays usable. |
| `Page.navigate {url}` | Loads an http(s) URL (or `about:blank`) and waits for it to settle. Returns `{frameId, loaderId}`; a load failure adds `errorText` (the result is still a success, as in Chrome). Any other URL is error `-32602`. After a successful load these events are sent, in order: `Page.frameStartedLoading`, `Page.frameNavigated`, `Page.lifecycleEvent` (`init`), then, when the request carried a `sessionId` or `Runtime.enable` was seen on the connection, `Runtime.executionContextsCleared` and `Runtime.executionContextCreated` (default context), then `Page.lifecycleEvent` (`domContentLoaded`), `Page.domContentEventFired`, `Page.lifecycleEvent` (`load`), `Page.loadEventFired`, `Page.lifecycleEvent` (`networkAlmostIdle`, `networkIdle`) and `Page.frameStoppedLoading`. |
| `Page.reload` | Reloads the page; the same events follow. |
| `Page.getFrameTree` | `{frameTree: {frame}}` for the page (`id` is the page id, `url` is `about:blank` before the first load), without child frames. |
| `Page.createIsolatedWorld {frameId, worldName}` | Returns `{executionContextId}` (ids start at 2) and sends `Runtime.executionContextCreated` for it. The world shares the page's script environment; it is not isolated. |
| `Page.getLayoutMetrics` | A fixed 800x600 viewport (`layoutViewport`, `visualViewport`, `contentSize` and the `css*` forms), not measured from the page. |
| `Page.addScriptToEvaluateOnNewDocument` | Returns `{identifier: "asagao-1"}` but does **not** run the script. |
| `Page.setLifecycleEventsEnabled`, `Page.setBypassCSP`, `Page.removeScriptToEvaluateOnNewDocument`, `Emulation.setDeviceMetricsOverride`, `Emulation.setTouchEmulationEnabled`, `Emulation.setEmulatedMedia`, `Emulation.setFocusEmulationEnabled`, `Emulation.setVisibleSize`, `Network.setCacheDisabled`, `Network.setBypassServiceWorker`, `Security.setIgnoreCertificateErrors`, `Target.setRemoteLocations`, `Browser.setDownloadBehavior`, `Log.clear`, `Runtime.discardConsoleEntries`, `Runtime.runIfWaitingForDebugger` | Stubs: `{}`, nothing changes. Clients send them while setting a page up. Lifecycle events are always sent, whatever `Page.setLifecycleEventsEnabled` says. |
| `Browser.close` | `{}`. The server is **not** shut down. |
| `Target.getBrowserContexts` | The ids of the contexts made by `Target.createBrowserContext`. The default context is not included. |
| `Target.createBrowserContext`, `Target.disposeBrowserContext` | A random `{browserContextId}` that is remembered and listed by `Target.getBrowserContexts`; dispose removes it from the list (`{}`). No state is separated per context: there is still one tab. |
| `Target.getTargetInfo {targetId}` | `{targetInfo}` of the page; an unknown `targetId` is `-32000`. |
| `Target.setDiscoverTargets {discover}` | `{}`; with `discover: true`, `Target.targetCreated` for the page follows. |
| `Target.attachToTarget {targetId, flatten}` | With `flatten: true`: `{sessionId}`, then `Target.attachedToTarget`. An unknown `targetId` is `-32000`. |
| `Target.detachFromTarget {sessionId}` | Forgets the session; always `{}`, even for an unknown one. |
| `Target.setAutoAttach {autoAttach, flatten}` | `{}`; with `autoAttach` and `flatten` on a browser-level request, the page is attached once (`Target.attachedToTarget`). On a session it attaches nothing, because there are no child targets. |
| `Runtime.enable` | `{}`, then `Runtime.executionContextCreated` for the default context (`id` 1, `auxData.isDefault: true`). |
| `Page.captureScreenshot {format}` | `{data}`: a base64 PNG. `format` must be `png` (or absent); `jpeg` / `webp` give `-32602`. Other parameters (`clip`, `quality`, ...) are ignored. |
| `Runtime.evaluate {expression}` | See below. `contextId` is ignored: there is one script environment. |
| `Runtime.callFunctionOn {functionDeclaration}` | Runs the function in the page with the given arguments (JSON `value`s and the common `unserializableValue`s). `this` and the arguments can also be given as an `objectId`, which resolves to the real object held in the page. `executionContextId` is ignored. With `awaitPromise` true, a thenable result is awaited (up to 30 seconds). Exceptions come back as `exceptionDetails`, like `Runtime.evaluate`. |
| `DOM.getDocument` | The whole tree under a `#document` node, as CDP Nodes (`nodeId`, `parentId`, `backendNodeId`, `nodeType`, `nodeName`, `localName`, `nodeValue`, `childNodeCount`, `children`, `attributes` as a flat name/value array sorted by name). `depth` and `pierce` are ignored. |
| `DOM.querySelector {nodeId, selector}` | `{nodeId}` of the first descendant matching the CSS selector, or `0`. The `#document` node searches the whole tree; an element never matches itself. |
| `DOM.querySelectorAll {nodeId, selector}` | `{nodeIds}`, in document order. |
| `DOM.getOuterHTML {nodeId}` | `{outerHTML}`, serialized by the engine (attributes sorted by name). The document node gives the root element. |
| `DOM.describeNode {nodeId \| backendNodeId \| objectId, depth}` | `{node}`: the CDP Node for the target, addressed by `nodeId`, `backendNodeId` or a Runtime `objectId` (in that priority). `depth` limits the subtree (the protocol default `1` returns the node and its children; `-1` is unlimited; `0` returns the node alone, without `children`). |
| `DOM.resolveNode {nodeId \| backendNodeId}` | `{object}`: the Runtime RemoteObject for the node, with an `objectId` usable in `Runtime.callFunctionOn`. The document node resolves to the page's `document`. |
| `<Domain>.enable`, `<Domain>.disable` | `{}` for **any** domain (`Page`, `Runtime`, `DOM`, `Network`, `Log`, ...). Nothing is switched on: events are not gated by `enable` (`Runtime.enable` additionally announces the default context, as above). |

Every other method is error `-32601`.

### `Runtime.evaluate`

The expression runs in the page as an `eval`, and its completion value is the result. Statements work too (`var a = 1`, `throw ...`); the completion value of the statement list is returned.

The result is a RemoteObject: `{type: "number" | "string" | "boolean" | "object" | "undefined", value, ...}`. Primitives always come back as a `value`. An object result carries an `objectId`: the real object stays in the page and can be referred to as the `this` or an argument of `Runtime.callFunctionOn`, or released with `Runtime.releaseObject`. When the document changes, its `objectId`s become invalid, and using one gives `-32000`. If `returnByValue` is true, a plain object comes back as a JSON snapshot in `value` and no `objectId` is issued; an object that cannot be turned into JSON gets an `objectId`. If `returnByValue` is false, an `objectId` is always issued. `null` is told apart from `undefined` and is reported as `{type: "object", subtype: "null"}`. An element result is `{type: "object", subtype: "node"}` with an `objectId`. With `awaitPromise` true, a thenable result is awaited (up to 30 seconds), and a rejection becomes `exceptionDetails`. Other parameters are ignored.

An exception is a normal response: `result` is an `error` object and `exceptionDetails` has `text: "Uncaught"` and the message in `exception.description`.

### Node ids

`nodeId`s are assigned the first time a node is seen and stay the same while the document stays the same. When the tab loads a new document, numbering starts again, and ids of the old document give error `-32000` (`Could not find node with given id`). After a navigation, call `DOM.getDocument` again.

## Trying it

```
$ gao cdp
cdp: DevTools server listening on http://127.0.0.1:9222
cdp: access token: 3f9c...
cdp: browser endpoint: ws://127.0.0.1:9222/devtools/browser/<id>?token=3f9c...
```

```
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:9222/json/list
```

With Puppeteer (verified with puppeteer-core 23), connect with the `webSocketDebuggerUrl` of `/json/version`, which carries the token:

```js
const res = await fetch('http://127.0.0.1:9222/json/version', { headers: { Authorization: `Bearer ${token}` } });
const { webSocketDebuggerUrl } = await res.json();
const browser = await puppeteer.connect({ browserWSEndpoint: webSocketDebuggerUrl });
const page = (await browser.pages())[0] ?? (await browser.newPage());
await page.goto('http://example.com/');
console.log(await page.title());
```

`puppeteer.connect({browserURL})` does **not** work: Puppeteer fetches `/json/version` from the bare origin without the token and gets a 401 (measured with puppeteer-core 23.11.1).

With Playwright (verified with playwright-core 1.65), pass `connectOverCDP` a base URL that includes the token as a `/cdp/<token>` prefix:

```js
const browser = await chromium.connectOverCDP(`http://127.0.0.1:9222/cdp/${token}`);
const context = browser.contexts()[0];
const page = context.pages()[0] ?? (await context.newPage());
await page.goto('http://example.com/');
console.log(await page.title());
```

Playwright fetches `/json/version` from this URL and connects to the `webSocketDebuggerUrl` it returns. `browser.newPage()` also works, but there is only one tab, so it returns that same tab.

## CDP E2E tests

The CDP implementation is tested with real Playwright and Puppeteer clients.
CI uses the Node.js version specified by `.nvmrc` (via `setup-node`); locally,
use that same version (for example with `nvm use`). The required
`playwright-core` and `puppeteer-core` dependencies are pinned by the lockfile
under `internal/cli/cdpcmd/testdata`.

A form E2E (`puppeteer_form_e2e.js`) also drives form submission (GET, POST,
multipart) and `fetch` PUT/DELETE through Puppeteer.

Run the tests with:

```sh
just test-cdp-e2e
```

Installing the npm dependencies requires network access. The tests do not visit
external websites and do not download a browser, so `playwright install` is not
required. Both the fixture server and CDP server use dynamically allocated
ports.

## Not supported

- **Several targets / tabs**: there is one page target and one tab; `Target.createTarget` navigates it, `Target.closeTarget` does nothing, and browser contexts are not separate. Legacy (non-flatten) sessions and `Target.sendMessageToTarget` are missing.
- **Domains**: `Network` and `Input` beyond the stubs above (no request events, no input dispatch), `Fetch`, `Console`, `Log` entries, `Page.printToPDF`, `Page.setLifecycleEventsEnabled` gating, scripts registered with `Page.addScriptToEvaluateOnNewDocument` (never run), and DOM events (`DOM.documentUpdated`, ...). Other `*.enable` calls only answer success.
- **`Runtime`**: `Runtime.getProperties`, `Runtime.queryObjects`, `Runtime.consoleAPICalled` and exception events are not supported.
- **`DOM`**: node mutation, shadow DOM and iframe content documents.
- **Event broadcast**: events such as `Page.frameNavigated` go only to the connection whose command caused them, not to every connected client.
- Other screenshot formats and options, `file:` and `data:` navigation, and the DevTools front end (`devtoolsFrontendUrl` is empty).
