# FAQ: How do I change the User-Agent?

[日本語版](faq-user-agent-ja.md)

Some sites decide what to serve — or whether to serve anything at
all — from the User-Agent string. Asagao sends its own honest
User-Agent by default:

```
Mozilla/5.0 (compatible; asagao-browser/0.1; +https://github.com/kujirahand/asagao-browser)
```

You can replace it with a string of your choice in the browser
configuration file. The file lives in the per-OS personal data
folder: `%APPDATA%\asagao-browser\config.toml` on Windows, and
`~/.config/asagao-browser/config.toml` on macOS and Linux.

```toml
[browser]
user_agent = "Mozilla/5.0 (X11; Linux x86_64) CustomBrowser/1.0"
```

The environment variable `ASAGAO_USER_AGENT` overrides the file:

```sh
ASAGAO_USER_AGENT="CustomBrowser/1.0" asagao https://example.com/
```

The configured value is used consistently everywhere: page and
subresource requests, `fetch` / `XMLHttpRequest` and the other
requests scripts send, and `navigator.userAgent` (with
`navigator.appVersion` derived from it). Restart the browser after
editing the file. The viewer, the command-line tools (`render`,
`query`, `run`, `serve`, `lint`) read the setting; the Go library
does not.

Rules for the value:

- An empty value (or no setting at all) keeps the default above.
- The value must be printable ASCII, at most 1024 bytes, and must not
  consist only of spaces. A value with control characters (including
  line breaks) or non-ASCII characters is rejected: the problem is
  reported on standard error and the default is used.

Changing the User-Agent does not make every restricted site work:
some sites also check the client by other means (for example the
source IP address or TLS fingerprint), which a User-Agent setting
cannot change.

Language works the same way: every request also carries an
`Accept-Language` header, and scripts see the same preference as
`navigator.language` / `navigator.languages`. The language is the
`[locale] language` setting described in
[the fonts FAQ](faq-fonts.md) — for example, with Japanese
configured, Asagao sends `Accept-Language: ja,en-US;q=0.9,en;q=0.8`
and `navigator.language` is `ja`. Without a setting, the language
comes from the environment (`LC_ALL` / `LC_CTYPE` / `LANG`) or the
operating system, falling back to English.
