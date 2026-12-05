# FAQ: How do I use a proxy server?

[日本語版](faq-proxy-ja.md)

On networks that require a proxy (offices, schools), or when you
want to check how a page looks from a different network exit, you
can tell Asagao which proxy to use in the browser configuration
file. The file lives in the per-OS personal data folder:
`%APPDATA%\asagao-browser\config.toml` on Windows, and
`~/.config/asagao-browser/config.toml` on macOS and Linux.

```toml
[proxy]
url = "http://proxy.example.com:8080"
```

The environment variable `ASAGAO_PROXY` overrides the file:

```sh
ASAGAO_PROXY="http://proxy.example.com:8080" asagao https://example.com/
```

Rules for the value:

- The scheme must be `http`, `https`, `socks5` or `socks5h`, and
  the URL must have a host: `"proxy.example.com:8080"` without a
  scheme is rejected.
- Proxy authentication can be written in the URL:
  `http://user:password@proxy.example.com:8080`. The password is
  never printed in logs or error messages.
- A host that must be reached directly can be listed in
  `no_proxy`, in the usual comma-separated `NO_PROXY` syntax.
  When the file does not define `no_proxy`, the `NO_PROXY` /
  `no_proxy` environment variables apply; a defined value —
  including an empty one — replaces them.

```toml
[proxy]
url = "http://proxy.example.com:8080"
no_proxy = "localhost, 192.168.0.0/16"
```

The setting applies to page and subresource requests and to the
requests scripts send (`fetch` / `XMLHttpRequest`, EventSource,
WebSocket). Restart the browser after editing the file. The
viewer and the command-line tools (`render`, `query`, `run`,
`serve`, `lint`) share the same clients, so the setting covers
them all.

When nothing is configured, Asagao connects directly and keeps
honouring the standard `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY`
environment variables, as before. An explicitly configured but
invalid value is reported on standard error and direct connection
is used instead.
