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
- `Page.navigate` and `Target.createTarget` accept only `http://` and `https://` URLs, so a client cannot read the server's files through `file:`.
- There is one tab, shared by all connections. Commands from several connections are serialized.

## HTTP endpoints

| Endpoint | Result |
|---|---|
| `GET /json/version` | `Browser` (`Asagao/<version>`), `Protocol-Version` (`1.3`), `User-Agent`, `V8-Version` and `WebKit-Version` (empty), `webSocketDebuggerUrl` (browser endpoint). |
| `GET /json/list`, `GET /json` | An array with the one page: `id`, `type` (`page`), `title`, `url` (`about:blank` before the first load), `webSocketDebuggerUrl`. |

`/json/new`, `/json/close`, `/json/activate` and `/json/protocol` are not implemented.

## WebSocket

Connect to the `webSocketDebuggerUrl` of `/json/list` (`/devtools/page/<id>`) or of `/json/version` (`/devtools/browser/<id>`). Both operate on the same single tab, and both accept every supported method.

Messages are the usual CDP JSON: `{"id":1,"method":"Domain.method","params":{}}` is answered by `{"id":1,"result":{}}` or `{"id":1,"error":{"code":-32601,"message":"..."}}`; events are messages without an `id`. A `sessionId` field is accepted, ignored (there is only one session) and echoed back.

Error codes: `-32700` (not JSON), `-32600` (missing `id` or `method`), `-32601` (unknown method), `-32602` (invalid parameters), `-32000` (the command failed).

## Supported methods

| Method | Behavior |
|---|---|
| `Browser.getVersion` | `protocolVersion`, `product` (`Asagao/<version>`), `revision` (empty), `userAgent`, `jsVersion` (empty). |
| `Target.getTargets` | `targetInfos` with the one page (`targetId` is the page id). |
| `Target.createTarget {url}` | Navigates the **existing** tab (no new tab is ever created) and returns `{targetId}`, the page id. An empty or `about:blank` url navigates nowhere. |
| `Target.activateTarget {targetId}` | Succeeds for the page id; an error for any other id. |
| `Target.closeTarget {targetId}` | A **no-op** that returns `{success: true}`: the tab is the session itself and stays usable. |
| `Page.navigate {url}` | Loads an http(s) URL and waits for it to settle. Returns `{frameId, loaderId}`; a load failure adds `errorText` (the result is still a success, as in Chrome). A non-http(s) URL is error `-32602`. Afterwards the events `Page.frameNavigated`, `Page.domContentEventFired` and `Page.loadEventFired` are sent. |
| `Page.reload` | Reloads the page; the same events follow. |
| `Page.captureScreenshot {format}` | `{data}`: a base64 PNG. `format` must be `png` (or absent); `jpeg` / `webp` give `-32602`. Other parameters (`clip`, `quality`, ...) are ignored. |
| `Runtime.evaluate {expression}` | See below. |
| `DOM.getDocument` | The whole tree under a `#document` node, as CDP Nodes (`nodeId`, `parentId`, `backendNodeId`, `nodeType`, `nodeName`, `localName`, `nodeValue`, `childNodeCount`, `children`, `attributes` as a flat name/value array sorted by name). `depth` and `pierce` are ignored. |
| `DOM.querySelector {nodeId, selector}` | `{nodeId}` of the first descendant matching the CSS selector, or `0`. The `#document` node searches the whole tree; an element never matches itself. |
| `DOM.querySelectorAll {nodeId, selector}` | `{nodeIds}`, in document order. |
| `DOM.getOuterHTML {nodeId}` | `{outerHTML}`, serialized by the engine (attributes sorted by name). The document node gives the root element. |
| `<Domain>.enable`, `<Domain>.disable` | `{}` for **any** domain (`Page`, `Runtime`, `DOM`, `Network`, `Log`, ...). Nothing is switched on: events are not gated by `enable`. |

Every other method is error `-32601`.

### `Runtime.evaluate`

The expression runs in the page through the driver's script API, as `return (<expression>)`. If that does not parse (a statement like `var a = 1`, or `throw ...`), the source is run as written instead, and its result is `undefined`. The retry only happens after a syntax error, which fails before anything runs, so nothing is executed twice.

The result is a RemoteObject: `{type: "number" | "string" | "boolean" | "object" | "undefined", value, ...}`. The `value` is always included, whatever `returnByValue` says, and there are no `objectId`s. The page API cannot tell `null` from `undefined`, so `null` is reported as `undefined`. An element result is `{type: "object", subtype: "node"}` without a value. `awaitPromise` and other parameters are ignored.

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

With Puppeteer, connect with the WebSocket URL, which carries the token:

```js
const browser = await puppeteer.connect({ browserWSEndpoint: 'ws://127.0.0.1:9222/devtools/browser/<id>?token=<token>' });
```

or with `browserURL: 'http://127.0.0.1:9222/cdp/<token>'`. Full Puppeteer and Playwright support is not a goal of this minimum set: both rely on features listed below (flatten sessions, `Target.setAutoAttach`, ...), so expect to use the plain protocol, for example through a WebSocket client or a thin CDP library.

## Not supported

- **Flatten sessions**: `Target.attachToTarget`, `Target.setAutoAttach`, `Target.setDiscoverTargets` and target events are not implemented. The `sessionId` field is accepted and ignored.
- **Several tabs**: there is one tab; `Target.createTarget` navigates it and `Target.closeTarget` does nothing. `/json/new`, `/json/close` and `/json/activate` are missing.
- **Domains**: `Network`, `Input`, `Emulation`, `Fetch`, `Console`, `Log` entries, `Page.printToPDF`, `Page.getFrameTree`, `Page.addScriptToEvaluateOnNewDocument`, lifecycle events and DOM events (`DOM.documentUpdated`, ...). `*.enable` only answers success.
- **`Runtime`**: object handles (`objectId`, `Runtime.getProperties`, `callFunctionOn`), `awaitPromise`, `Runtime.consoleAPICalled` and exception events.
- **`DOM`**: node mutation and `DOM.describeNode`, `DOM.resolveNode`, shadow DOM and iframe content documents.
- **Event broadcast**: events such as `Page.frameNavigated` go only to the connection whose command caused them, not to every connected client.
- Other screenshot formats and options, `file:` and `data:` navigation, `about:blank` navigation, and the DevTools front end (`devtoolsFrontendUrl` is empty).
