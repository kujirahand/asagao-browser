# The `asagao:` scheme

[日本語](scheme-asagao-ja.md)

The viewer has its own `asagao:` scheme for the pages it generates
itself (Issue #416). An `asagao:` location is neither a file nor a
web page: the viewer's loader intercepts it, materializes the page
as a temporary HTML file, and shows it with the `asagao:` location
in the address bar. These pages exist only in the GUI viewer (a
build with the `browser` tag); the headless commands do not open
them.

## The schemes

| Location | Page | How to open it | Source |
| --- | --- | --- | --- |
| `asagao:start` | Start page | Run `asagao` with no arguments; type it in the address bar | `internal/viewer/start_page.go` |
| `asagao:bookmarks` | Bookmarks management page | The ≡ menu's "Bookmarks"; type it in the address bar | `internal/viewer/bookmarks_page.go` |
| `asagao:history` | Browsing history list | The ≡ menu's History → "Show History"; type it in the address bar | `internal/viewer/history_page.go` |

### `asagao:start`

The page shown when the browser opens with no page to show
(Issue #405). Because the viewer generates it itself, an installed
binary does not depend on a sample file next to it. It is static —
no scripts and no external resources: the logo at the top (the
Asagao Browser illustration) is embedded in the binary and written
as a local file beside the page. Below the logo is a search box: a
plain GET form to Wikipedia search (the Japanese or English
edition, `https://ja.wikipedia.org/w/index.php` or
`https://en.wikipedia.org/w/index.php`, following the UI language),
so nothing is sent anywhere until the user submits it. It also has
a "Sites that work in Asagao" section linking to sites confirmed
to display well: Wikipedia in Japanese and English, Aozora Bunko
(shown on the Japanese page only), Project Gutenberg (shown on
both pages), and the developer's sites kujirahand.com, its
rhyme-search tool and nadesi.com (Issue #410). Its text, including
the search box's placeholder and button, follows the UI language
(Japanese or English).

### `asagao:bookmarks`

The bookmarks management page (Issue #238). It lists the bookmarks
stored in `bookmarks.json` (in the same folder as the cookies
file) and can add a bookmark, edit an entry's title and URL, and
delete an entry. The address bar's ☆/★ button adds or removes the
displayed page instead.

This is the only page whose session receives the privileged
`window.asagao.bookmarks` API (see the "`window.asagao`" section of
[reference.md](reference.md)); on ordinary web pages
`window.asagao` is `undefined`, so no site can read or change the
user's bookmarks.

The page also accepts a query — `asagao:bookmarks?op=add`,
`?op=edit` and `?op=rename` — but only from its own management
forms (a form submission). A plain navigation — a link, a typed
URL, or a script navigation — never applies a query, so a web page
cannot rename or add a bookmark by linking here with a crafted
query.

### `asagao:history`

The visited pages in reverse chronological order (most recent
first), with the current entry marked. The list is shared by all
tabs and includes pages from earlier runs of the browser (Issue
#999). It covers http/https pages and local files, not the pages
the viewer generates itself (`asagao:`, `about:blank`,
`view-source:`). Each page appears once, at its latest visit; going
back or forward and reloading do not count as visits.

The history is saved in `history.json`, in the same folder as
`config.toml`. By default the latest 1000 pages are kept;
`config.toml` can change that (0 to 10000; `0` records no history):

```toml
[history]
max_entries = 1000
```

The `ASAGAO_HISTORY_FILE` environment variable changes the path; an
empty string saves nothing to a file. User names and passwords in
URLs are not saved. To clear the history, close the browser and
delete `history.json`. The back/forward history belongs to each tab
and is not saved.

## Common behaviour

- **Link clicks work.** Ordinary link resolution rejects schemes
  other than http/https, so the viewer special-cases
  `asagao:start`, `asagao:bookmarks` and `asagao:history` (and
  `about:blank`) when a link on an internal page is clicked
  (Issue #405).
- **Scripts do not run on the start and history pages.** Both are
  generated with scripting disabled. The bookmarks page is the
  exception: its own script runs, because the list is rendered
  through `window.asagao.bookmarks`.
- **They cannot be bookmarked.** The ☆/★ button does nothing on
  the start, bookmarks and history pages (nor on a `view-source:`
  page).
- **Only the three locations above are defined.** Any other
  `asagao:xxx` is not special-cased: the loader treats it as a
  local file path, which normally fails to load. Adding a new
  internal page means adding a location here, an interception in
  the viewer's loader (`loadWithOptions` in
  `internal/viewer/main.go`), and an entry in this document (and
  its Japanese counterpart).

## Related internal locations (not `asagao:`)

Two other viewer-generated locations use different schemes, for
reference:

| Location | Page |
| --- | --- |
| `about:blank` | The empty page a new tab opens (`internal/viewer/tabs.go`) |
| `view-source:<location>` | The source view of a page (`internal/viewer/source_page.go`) |
