# FAQ: Can I stop tracking and advertising scripts from loading?

[日本語版](faq-script-blocking-ja.md)

Yes, if you opt in. Asagao can skip fetching `<script src>` files
whose host is on a block list of well-known measurement and
advertising domains. Blocking is **off by default**: with no
setting, every script is fetched exactly as before.

Only script fetches are ever blocked. Images, stylesheets and
other resources are always fetched, even from a listed domain.
Scripts that a page inserts at runtime are not covered; the list
applies to the scripts written in the page's HTML.

## Turning it on

Set `block_tracking_scripts` in the browser configuration file.
The file lives in the per-OS personal data folder:
`%APPDATA%\asagao-browser\config.toml` on Windows, and
`~/.config/asagao-browser/config.toml` on macOS and Linux.

```toml
[browser]
block_tracking_scripts = true
```

This enables the built-in list: google-analytics.com,
googletagmanager.com, doubleclick.net, googlesyndication.com,
facebook.net, analytics.twitter.com, scorecardresearch.com,
hotjar.com, clarity.ms, amazon-adsystem.com and bat.bing.com.
A host matches when it equals a listed domain or is a subdomain of
one. The list is deliberately small and contains no generic CDN or
hosting domains, because those also serve page libraries.

Restart the browser after editing the file.

## Adding your own domains

List additional domains in `blocked_script_domains`. Writing at
least one domain turns blocking on for those domains, even without
`block_tracking_scripts`:

```toml
[browser]
blocked_script_domains = ["tracker.example.com"]
```

Entries are bare host names; the same exact-or-subdomain rule
applies.

## What happens to a blocked script

The file is not fetched. The element stays in the page with its
original `src`, exactly like a script whose download failed, so a
page that depends on the script may behave differently — that is
the trade-off of turning this on. With `-verbose`, the browser logs
one line per blocked script, and the list of blocked URLs is kept
on the loaded document for tools that inspect it.
