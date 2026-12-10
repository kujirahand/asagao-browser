# Model Context Protocol (`gao mcp`)

[日本語](mcp-ja.md)

`gao mcp` runs a local [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server over stdio (newline-delimited JSON-RPC 2.0) for one headless asagao tab (Issue #648). It uses the same driver (`internal/driver`) as `gao run` / `gao serve` / `gao cdp` and the same layout geometry (`BoxGeometry`) as `gao query`, so AI agents can browse pages, interact with controls, read Markdown or visible text, inspect element coordinates, and capture rendered PNG or SVG output.

```sh
gao mcp [-profile DIR] [-timeout D] [-settle D] [-allow-file]
```

| Flag | Meaning |
|---|---|
| `-profile` | Profile directory for cookies, HTTP cache and Web Storage. Default: a temporary directory deleted at shutdown (same as `gao run`). |
| `-timeout` | Longest time to wait for scripts to settle after a load (default `10s`). |
| `-settle` | The page counts as settled when no script job has run for this long (default `300ms`). |
| `-allow-file` | Allow `navigate` to open local files (`file://` and file paths) and `type` to choose files for `<input type="file">`. Default: off (`http://` and `https://` only). |

JavaScript needs a build with the `asagao_js` tag (the release `gao` and `asagao` builds have it). Without it, pages render without running their scripts and `evaluate` returns a tool error.

## Transport and protocol

- **Transport**: stdio (one JSON-RPC 2.0 object per line on stdin/stdout). All diagnostics, warnings and loader logs go to stderr so stdout carries only JSON-RPC frames.
- **Protocol versions**: `2025-06-18`, `2025-03-26`, and `2024-11-05`.
- **Lifecycle**: `initialize`, `notifications/initialized`, `notifications/cancelled`, `ping`, `tools/list`, and `tools/call`.
- **Error reporting**: Protocol-level errors (malformed JSON, unknown method, unknown tool name) return JSON-RPC errors (`-32700`, `-32600`, `-32601`, `-32602`). Tool execution failures (missing element, navigation error, JS exception, blocked `file://` URL) return a tool result with `"isError": true` so the AI agent can read the reason and recover.
- **Shutdown**: Exits cleanly on stdin EOF, `SIGINT`, or `SIGTERM`, flushing cookies/storage and removing the temporary profile directory if `-profile` was not specified.

## Security

- Runs locally over stdio only; no network port is opened.
- By default, `navigate` accepts only `http://` and `https://` URLs and `type` refuses `<input type="file">`. This prevents prompt-injected web pages from tricking an agent into reading local files. Pass `-allow-file` only when you intentionally want the agent to inspect local HTML files or upload local files.
- By default, cookies, the HTTP cache and Web Storage live in a temporary directory deleted on exit, so the user's own browser profile is not touched.

## Supported tools

| Tool | Arguments | Result |
|---|---|---|
| `navigate` | `url` (required) | Loads the URL, waits for scripts to settle, and returns `{url, title}` as JSON text. |
| `back` | — | Goes back one history entry and returns `{url, title}`. |
| `forward` | — | Goes forward one history entry and returns `{url, title}`. |
| `reload` | — | Reloads the current page (bypassing HTTP cache) and returns `{url, title}`. |
| `click` | `selector` (required), `index` (optional, default `0`) | Clicks the matching element, dispatching click events and following link navigations or form submissions. Returns `{clicked, url, title}`. |
| `type` | `selector` (required), `text` (required), `clear` (optional), `submit` (optional), `index` (optional, default `0`) | Types text into an input or textarea; optionally clears it first (`clear: true`) and/or presses Enter to submit the enclosing form (`submit: true`). Returns `{typed, url, title}`. |
| `query` | `selector` (required), `limit` (optional) | Matches elements by CSS selector and returns `{selector, url, count, total, matches}` as JSON text. Each match carries `index`, `tag`, `id`, `class`, `attributes`, `text`, `html`, `htmlTruncated`, `line`, `path`, and layout coordinates `box` (`{page, x, y, width, height}` in points, from `BoxGeometry`). Unrendered elements omit `box`. |
| `screenshot` | `format` (`"png"` default or `"svg"`), `scale` (optional, default `2`, max `8`), `svg_text` (`"text"` default or `"outline"`), `debug` (optional bool) | For `png`, returns MCP image content (`type: "image"`, `mimeType: "image/png"`, base64 data). For `svg`, returns the rendered SVG markup as text content (`debug: true` adds `data-item-index` / `data-node-path` attributes). |
| `text` | `selector` (optional) | Returns visible text from the page body (or the first element matching `selector`), omitting `script`, `style`, `hidden`, `display: none`, and `visibility: hidden` content. |
| `markdown` | — | Converts the page body to GitHub-flavored Markdown (same engine as `gao render -format markdown`), respecting CSS visibility without mutating the live DOM. |
| `page_source` | — | Returns the serialized DOM HTML after scripts have run. |
| `structured` | — | Extracts page metadata (title, lang, description, canonical URL, Open Graph, Twitter cards, links, JSON-LD) as JSON text. |
| `evaluate` | `script` (required) | Runs a JavaScript expression or function body (may use `return`) in the current page and returns the JSON result. Requires a JavaScript build (`asagao_js`). |

## Connecting from an MCP client

Configure your MCP host (Claude Desktop, Claude Code, Cursor, etc.) to launch `gao mcp`:

```json
{
  "mcpServers": {
    "asagao": {
      "command": "gao",
      "args": ["mcp"]
    }
  }
}
```

To persist cookies and storage across sessions, or to allow opening local HTML files, pass flags in `args`:

```json
{
  "mcpServers": {
    "asagao": {
      "command": "gao",
      "args": ["mcp", "-profile", "/path/to/profile", "-allow-file"]
    }
  }
}
```

## Quick smoke test from a shell

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"cli","version":"0.1"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://example.com/"}}}' \
  '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"query","arguments":{"selector":"h1"}}}' \
  | gao mcp
```

## Not supported

- Multiple tabs or windows (one tab per `gao mcp` process).
- MCP resources, prompts, subscriptions, or Streamable HTTP / SSE transports (stdio tools only).
- XPath selectors (`query`, `click`, `type`, `text` use CSS selectors).
- Browser dialogs (`alert` / `confirm` / `prompt`) and child frame switching.
