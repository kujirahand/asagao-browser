# FAQ: A page cannot fetch my localhost server. Why?

[日本語版](faq-private-network-ja.md)

Since Issue #251, Asagao applies a Private Network Access guard,
the same idea as Chrome's: **a page served from the internet must
not make requests to private addresses** — `127.0.0.0/8` (including
`localhost`), `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`,
link-local addresses and `::1`. Without this, any web page you open
could silently probe the development server, router or NAS on your
own machine or LAN.

The guard applies to the requests a page's scripts make:
`fetch`, `XMLHttpRequest`, `EventSource`, `WebSocket`, and scripts
a page inserts dynamically. Redirects are checked at every hop, and
a hostname that *resolves* to a private address is blocked too, so
DNS rebinding does not slip through.

The guard does **not** apply to:

- Pages that are themselves local. If the page was loaded from a
  private address (for example `http://localhost:3000/`) or from a
  `file:` document you opened, its requests to private addresses
  are allowed — local development keeps working.
- Navigation you start yourself. Typing `http://localhost:8080/`
  in the address bar or passing it on the command line always
  works; only page-initiated requests are guarded.
- Page and subresource loading by the loader (images, stylesheets
  and parser-inserted scripts of the document being loaded). The
  loader's client is shared with top-level navigation, which must
  stay unguarded, and its fetch API does not carry the document
  origin, so this path is out of scope for now.

## Allowing a specific destination

If a public page legitimately needs one local service, list that
destination in the browser configuration file
(`%APPDATA%\asagao-browser\config.toml` on Windows,
`~/.config/asagao-browser/config.toml` on macOS and Linux):

```toml
[security]
allow_private_network = ["127.0.0.1:8080", "printer.local", "192.168.1.0/24"]
```

Each entry is a hostname, a `host:port` pair, an IP address, an
`IP:port` pair, or a CIDR range. An entry with a port matches only
that port; an entry without one matches any port. Entries match
exactly as written — `localhost:3000` does not cover
`127.0.0.1:3000`, so list the form the page actually uses.
Restart the browser after editing the file. A value that cannot be
parsed makes the whole list be ignored (with a warning in the log),
so a broken setting never widens access by accident.

One limitation to know: the check resolves the hostname when the
request is made. A hostile DNS server that changes its answer
between the check and the actual connection (a time-of-check /
time-of-use race) is not fully excluded; pinning the connection to
the checked address is future work.
