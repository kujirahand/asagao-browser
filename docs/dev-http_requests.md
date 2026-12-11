# HTTP Request Paths — Inventory and Rules

A development note that inventories every code path in Asagao that can
issue an HTTP request, and the rules each path must follow.

## Background

- In December 2026, repeated requests from the browser were observed
  in practice, and a server returned **429 Too Many Requests**.
  Tracked as
  [Issue #142](https://github.com/kujirahand/asagao-browser/issues/142).
- The investigation found an uneven picture: the page loader
  (internal/netload) already deduplicated subresources within one
  load and had volume caps, but the JavaScript-driven paths had no
  restraint at all:
  - Nothing in the codebase handled 429 or `Retry-After`.
  - EventSource reconnected every ~3 seconds against a 429 endpoint,
    ignoring `Retry-After: 30` (measured: 3 requests in 7 seconds).
  - Two concurrent `fetch()` calls for the same URL produced 2
    requests (no in-flight coalescing; measured).
  - Script-driven navigation loops (`location.assign` / `reload` /
    `replace` — the last one leaves no history entry, so Back cannot
    escape it) had no frequency guard.
- The fix landed in
  [PR #147](https://github.com/kujirahand/asagao-browser/pull/147):
  a shared request guard (`internal/reqguard`), `Retry-After`
  handling in EventSource, and a script-navigation loop guard in the
  viewer. It was reviewed in depth by Claude Opus and GitHub Copilot;
  their conditions (header-aware coalescing, streaming exemption,
  leader-error propagation, and more) were all addressed before
  merging. The design policy is also recorded in
  [Building a Browser, section 3](building-a-browser.md)
  ([PR #143](https://github.com/kujirahand/asagao-browser/pull/143)).
- Every case from the investigation has a counting test (a test that
  counts how many requests actually reach a server), including an
  end-to-end test against a Python dummy server:
  `tests/request_guard_e2e_test.go` with
  `tests/testdata/dummy_server.py`.

## Why the paths are gathered in one place

- Requests originate from several independent subsystems (page
  loader, fetch, XHR, EventSource, dynamic scripts, the Cache API).
  Each originally used its own client, so a safety measure applied to
  one path silently missed the others — exactly what Issue #142
  showed: the loader was careful, the JS paths were not.
- The only way to guarantee "every request passes through the guard"
  is a single inventory. A new request path is not done until it is
  routed through the shared clients below **and** added to this
  list; reviewers check new network code against this document.
- When a server operator reports abuse or a 429 incident, this list
  is the map of every code path that could have produced traffic.

## The shared stack

Every guarded request flows through the same layers:

- Caller (loader or JS API)
  → `http.Client`
  → cookie layer: `cookieTransport.RoundTrip`
  (`internal/netload/cookies.go`)
  → HTTP cache: `cacheTransport.RoundTrip`
  (`internal/netload/cache.go`) — cache hits return here and never
  reach the guard
  → request guard: `(*reqguard.Transport).RoundTrip`
  (`internal/reqguard/reqguard.go`)
  → base transport (`proxycfg.BaseTransport`: a clone of
  `http.DefaultTransport` that keeps 8 idle connections per host,
  or the configured proxy transport) → network

Clients are constructed in exactly three places:

- `NewClient` (`internal/netload/netload.go`) — in-memory cookies,
  used by the loader and embedders.
- `NewPersistentClient` (`internal/netload/cookies.go`) — persistent
  cookies; `WithCache` (`internal/netload/cache.go`) layers the cache
  between the cookie layer and the guard.
- `defaultXHRClient` (`internal/scripting/xhr_jswani.go`) — the
  fallback for JS APIs when the host injected no client.

The viewer builds its client with `newLoader`
(`cmd/gio-viewer/main.go`) and injects it into sessions via
`SetHTTPClient` (`internal/giobackend/giobackend.go`).

## Common headers

Every path below sends two identity headers with the same rules:

- `User-Agent`: the configured value, or `DefaultUserAgent`
  (Issue #393). Scripts see it as `navigator.userAgent`.
- `Accept-Language` (Issue #458): built from the resolved language
  list — the `[locale] language` configuration, then the environment
  (`LC_ALL` / `LC_CTYPE` / `LANG`), then the OS, falling back to
  English — formatted with falling q values, e.g.
  `ja,en-US;q=0.9,en;q=0.8`. Scripts see the same list as
  `navigator.language` / `navigator.languages`. On the `fetch` /
  XHR / Cache API paths an author-set `Accept-Language` wins over
  the default, exactly like `User-Agent`; CORS preflights do not
  carry it.

## Path inventory

### 1. Page and subresource loading (the loader)

- Entry points: `loadRequest` and `newLoader`
  (`cmd/gio-viewer/main.go`); for library use, `Load` and
  `(*Loader).Load` (`internal/netload/netload.go`).
- Sender: `fetch` (`internal/netload/netload.go`), which calls
  `client.Do`; `fetchText` / `fetchRaw` are its wrappers.
- Subresources (stylesheets and document resources such as images
  and scripts are fetched concurrently, then CSS `url()` targets in
  a final wave): `(*localizer).downloadAll`
  (`internal/netload/netload.go`), after collection by
  `(*localizer).collect` and `(*localizer).registerCSSURLs`.
- Built-in restraint: URLs are deduplicated within one load (the
  `names` map), each fetch pool runs up to 8 workers, and there are
  hard caps (`maxResources` = 200, `maxStylesheets` = 64). No retries.
- Form submissions are navigations too: the viewer builds a
  `netload.Request` in `cmd/gio-viewer/submit.go` / `form.go` and
  sends it through this same path.

### 2. `fetch()`

- `installFetch` (`internal/scripting/fetch_jswani.go`) builds the
  request and runs it in a goroutine through `executeXHR`
  (`internal/scripting/xhr_jswani.go`), the shared sender that calls
  `client.Do`.
- Client: `(*jswaniSession).getHTTPClient`
  (`internal/scripting/session_jswani.go`) — the host-injected client,
  or `defaultXHRClient` as the fallback.

### 3. `XMLHttpRequest`

- `installXHR` (`internal/scripting/xhr_jswani.go`); sending goes
  through the same `executeXHR` as `fetch()`, so both share client
  selection, redirect pinning, and the guard.

### 4. `EventSource`

- `connectOnce` inside `installEventSource`
  (`internal/scripting/eventsource_jswani.go`) calls `client.Do`
  directly; the client is `sameOriginHTTPClient`
  (`internal/scripting/xhr_jswani.go`) wrapped around
  `getHTTPClient()`.
- The reconnect loop waits `retryDelay` (3s default, or the server's
  `retry:` field clamped to 100ms–60s). On a 429 it overrides the
  delay with the response's `Retry-After` (clamped to 1s–5min).
  Independently, the guard's per-host cooldown also delays
  reconnects.

### 5. Dynamic script insertion

- `onScriptInserted` (`internal/scripting/dynscript_jswani.go`)
  fetches a `<script src>` added by page script, calling `client.Do`
  with the client from `getHTTPClient()`. Scripts present in the
  initial HTML are instead downloaded by the loader (path 1).

### 6. Cache API (`caches.add` / `addAll` / `put` from a fetch)

- `internal/scripting/cache_jswani.go` fetches through the same
  `executeXHR`, with `sameOriginHTTPClient(getHTTPClient())`.
  `addAll` caps its parallel batch.

### 7. Redirects

- Handled inside `http.Client` for every path (Go's default limit of
  10 redirects). XHR/fetch additionally pin redirects for
  credentialed requests via `sameOriginHTTPClient`.

### 8. `WebSocket` (only with the `asagao_websocket` build tag)

- `installWebSocket` (`internal/scripting/websocket_jswani.go`, built
  only with `asagao_js` and `asagao_websocket`) calls
  `websocket.Dial` from `github.com/coder/websocket`. The handshake
  goes through `getHTTPClient()` passed as `DialOptions.HTTPClient`, so
  it carries cookies and the guard's transport. It is not wrapped in
  `sameOriginHTTPClient`; like EventSource, the target may be
  cross-origin. The `Origin` header is the document origin and
  `User-Agent` is `DefaultUserAgent`.
- The connection is long-lived and is never retried. The guard does not
  coalesce the handshake (an `Upgrade` request is not coalescable); its
  per-host concurrency limit and 429 cooldown still apply to it.
- A plaintext `ws:` target from an `https:` document is refused before
  any request is made. Session teardown closes the connection.

### 9. Fallback-font download (browser startup, background)

- `internal/fontfetch` (Issue #340) downloads one fallback font package
  when the browser has no suitable font. It is started only by the
  browser (`internal/viewer`), in a goroutine at startup; `gao`, the CLI
  and the library never use it. Fonts apply from the next start.
- It uses its own dedicated `http.Client`, and only the fixed URL and
  SHA-256 recorded in `internal/fontdefaults/defaults.json` — no
  user-controlled or page-controlled URL can reach it.
- It does **not** pass through `internal/reqguard`, cookies or the HTTP
  cache (`internal/httpcache` / `internal/cachestore`), and it is not
  covered by `internal/privnet`. It is https-only (redirects too, at most
  5), has a size cap and a 120-second timeout, and verifies SHA-256 before
  anything is put in place. `config.toml` `[fallback-fonts] download =
  "off"` disables it.

### Not request paths

- Layout and rendering read local files only, through
  `internal/filex` — the engine itself never touches the network.
- WebRTC is not implemented
  ([Issue #120](https://github.com/kujirahand/asagao-browser/issues/120));
  when it is added, it joins this inventory.
- No favicon fetching.

## The guard: `internal/reqguard`

`(*Transport).RoundTrip` and its `network` helper
(`internal/reqguard/reqguard.go`) provide, for every path above:

- **In-flight coalescing**: concurrent identical GET/HEAD requests
  share one network call. The key is method + URL + `Accept` +
  `Accept-Language`. Requests carrying `Range`, `Authorization`,
  `Cookie`, `If-*`, or `Last-Event-ID` headers are never coalesced.
  Bodies over 32MiB are not shared (followers fetch on their own).
- **429 cooldown**: a 429 response puts its host into cooldown for
  the `Retry-After` duration (`ParseRetryAfter` / `RetryDelay`;
  default 5s, clamped to 1s–5min). Requests to that host wait out
  the cooldown *before* taking a concurrency slot, and waiting is
  context-cancellable.
- **Per-host concurrency cap**: at most 8 network requests in flight
  per host; a slot is held until the response body is closed.
- **Streaming exemption**: `Accept: text/event-stream` requests are
  neither coalesced nor slot-capped, so long-lived streams cannot
  starve their host.
- **Leader-error propagation**: if a coalesced leader fails,
  followers receive the same error instead of stampeding the server
  (except on context cancellation, where they fetch on their own).

Script-driven navigation loops are guarded separately, in the
viewer: `navLoopGuard.allow` / `reset`
(`cmd/gio-viewer/main.go`) allows at most 5 script navigations in
10 seconds, then suppresses further ones until 5 seconds of quiet;
user-initiated navigation (link click, history, manual reload)
resets the guard.

## The private-network guard: `internal/privnet`

Issue #251 adds a second, independent guard on top of reqguard:
`internal/privnet` implements Private Network Access. A page from
a public origin must not reach private, loopback or link-local
destinations (classified by the IPs the hostname resolves to, so
DNS rebinding is covered). Local pages keep access, and the
`[security] allow_private_network` list in config.toml permits
individual destinations. Coverage by path:

- `fetch()` and `XMLHttpRequest` (path 2/3): checked in
  `executeCORSRequest` on every hop, so a redirect from a public
  host into the LAN is blocked before that hop is sent (and before
  any preflight to it).
- `EventSource` (path 4): checked before each (re)connect.
  Redirects are already pinned to the document origin, so the
  initial target is the only hop that can change networks.
- Dynamic script insertion (path 5): checked before the fetch and
  on every redirect hop.
- `WebSocket` (path 8): checked before the dial; the handshake
  does not follow redirects.
- Cache API (path 6): requests are pinned to the document origin,
  so a private destination implies a private (allowed) document.
- Page and subresource loading (path 1): **not covered**. The
  loader's client is shared with top-level navigation, which is
  the user's own intent and must stay unguarded, and the loader's
  fetch API does not carry the document origin. See the
  [FAQ](faq-private-network.md).

## Rules for adding a new request path

- Use the shared clients: `netload.NewClient` /
  `NewPersistentClient` for loader-side code, `getHTTPClient()` for
  session-side code. Never use `http.DefaultClient` or a fresh
  `http.Client` with a default transport.
- If the host injects a client (`Loader.Client`,
  `Session.SetHTTPClient`), that client is expected to be built the
  same way; the viewer already does this.
- Add the path to this inventory in the same PR (both language
  versions of this file).
- Add a counting test that asserts how many requests reach a server,
  modeled on `internal/scripting/reqguard_session_jswani_test.go` or
  the Python dummy-server E2E test.

## Status of Issue #142

All investigated cases are fixed, tested, and merged. Accepted
limitations, recorded in PR #147:

- Coalescing keys on `Accept` / `Accept-Language` only; any other
  response-varying header opts the request out of coalescing rather
  than being keyed.
- A cooldown can outlast the client's 30s timeout (waiting is
  bounded by the request context, so the request then fails like
  any slow request).
- The navigation loop guard slows loops down and logs them; it does
  not hard-stop a page forever.
- The per-host slot is released when the response body is closed;
  all in-repo callers close their bodies (verified in review).
