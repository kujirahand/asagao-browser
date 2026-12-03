//go:build browser

package viewer

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// bookmarksPageLoc is the internal bookmarks management page's
// location (Issue #238). It is not a file or a web page: loadRequest
// intercepts it, materializes the management page as a temporary HTML
// file, and shows it with asagao:bookmarks as the page URL — which is
// also what unlocks the privileged window.asagao.bookmarks API for
// that page's session (see giobackend.IsBookmarksPage).
const bookmarksPageLoc = "asagao:bookmarks"

func isBookmarksLoc(loc string) bool {
	return loc == bookmarksPageLoc || strings.HasPrefix(loc, bookmarksPageLoc+"?")
}

// bookmarked reports whether the displayed page is in the bookmark
// store; the toolbar draws the star filled when it is.
func (st *browserState) bookmarked() bool {
	if st.page.loc == "" || st.page.loc == bookmarksPageLoc {
		return false
	}
	return bookmarkStore().Contains(st.page.loc)
}

// toggleBookmark implements the address bar's star button: add the
// displayed page (with its document title) or remove it again. The
// management page itself cannot be bookmarked.
func (st *browserState) toggleBookmark() {
	loc := st.page.loc
	if loc == "" || loc == bookmarksPageLoc {
		return
	}
	store := bookmarkStore()
	if store.Contains(loc) {
		if _, err := store.Remove(loc); err != nil {
			fmt.Printf("BOOKMARK REMOVE FAILED %q: %v\n", loc, err)
		} else {
			fmt.Printf("BOOKMARK REMOVED %q\n", loc)
		}
		return
	}
	if _, err := store.Add(pageTitle(st.page), loc); err != nil {
		fmt.Printf("BOOKMARK ADD FAILED %q: %v\n", loc, err)
	} else {
		fmt.Printf("BOOKMARK ADDED %q\n", loc)
	}
}

// bookmarkStore is the store the viewer's star button, star display
// and rename handling share with the management page's session (which
// giobackend injects from the same DefaultBookmarks). It is a var so
// tests can swap in a temporary store instead of touching the real
// bookmarks file.
var bookmarkStore = giobackend.DefaultBookmarks

// prepareBookmarksPage writes the management page to a fresh
// temporary file and returns the file path, the page URL scripts
// should see, and a cleanup func. When applyQuery is true (a form
// submission from the management page itself), it first performs any
// management operation carried in loc's query. A plain navigation —
// a link, a typed URL, a script navigation — must never apply one:
// any web page could otherwise rename a bookmark by linking here
// with a crafted query.
func prepareBookmarksPage(loc string, applyQuery bool) (string, *url.URL, func(), error) {
	if applyQuery {
		applyBookmarksQuery(loc)
	}
	dir, err := os.MkdirTemp("", "asagao-bookmarks-")
	if err != nil {
		return "", nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "bookmarks.html")
	if err := os.WriteFile(path, []byte(bookmarksPageHTML()), 0o600); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return path, &url.URL{Scheme: "asagao", Opaque: "bookmarks"}, cleanup, nil
}

// applyBookmarksQuery performs the store operation a management form
// submission asked for. Only the rename form uses this channel: it is
// a plain GET form, because page scripts cannot read what the user
// typed into a text field (the engine has no input.value yet), while
// form submission carries the field values natively. Deletion needs
// no text input, so it goes through window.asagao.bookmarks.remove.
func applyBookmarksQuery(loc string) {
	i := strings.Index(loc, "?")
	if i < 0 {
		return
	}
	q, err := url.ParseQuery(loc[i+1:])
	if err != nil {
		return
	}
	switch q.Get("op") {
	case "rename":
		target, title := q.Get("url"), strings.TrimSpace(q.Get("title"))
		if target != "" && title != "" {
			if _, err := bookmarkStore().Update(target, title); err != nil {
				fmt.Printf("BOOKMARK RENAME FAILED %q: %v\n", target, err)
			}
		}
	}
}

// bookmarksPageHTML is the management page: a static shell whose list
// is rendered by its own script through window.asagao.bookmarks.
func bookmarksPageHTML() string {
	s := bookmarksPageText()
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
body { font-family: sans-serif; margin: 24px; color: #222; }
h1 { font-size: 20px; border-bottom: 2px solid #2f5496; padding-bottom: 6px; }
.item { border-bottom: 1px solid #ccc; padding: 10px 0; }
.item a { font-size: 16px; color: #1a5fb4; }
.meta { color: #666; font-size: 12px; margin: 4px 0; }
button { margin-right: 8px; }
#noapi { color: #a00; }
input[type="text"] { width: 320px; }
</style>
</head>
<body>
<h1>%s</h1>
<p id="noapi">%s</p>
<p id="empty"></p>
<div id="list"></div>
<script>
(function () {
  var DELETE_LABEL = %q;
  var RENAME_LABEL = %q;
  var SAVE_LABEL = %q;
  var EMPTY_TEXT = %q;
  if (typeof window.asagao === "undefined") { return; }
  document.getElementById("noapi").textContent = "";
  async function render() {
    var list = document.getElementById("list");
    list.innerHTML = "";
    var items = await window.asagao.bookmarks.list();
    document.getElementById("empty").textContent = items.length === 0 ? EMPTY_TEXT : "";
    items.forEach(function (it) {
      var row = document.createElement("div");
      row.setAttribute("class", "item");
      var a = document.createElement("a");
      a.setAttribute("href", it.url);
      a.textContent = it.title || it.url;
      var meta = document.createElement("div");
      meta.setAttribute("class", "meta");
      meta.textContent = it.url + "  (" + String(it.addedAt).slice(0, 10) + ")";
      var del = document.createElement("button");
      del.textContent = DELETE_LABEL;
      del.addEventListener("click", async function () {
        await window.asagao.bookmarks.remove(it.url);
        render();
      });
      var ren = document.createElement("button");
      ren.textContent = RENAME_LABEL;
      ren.addEventListener("click", function () { showRename(row, it); });
      row.appendChild(a);
      row.appendChild(meta);
      row.appendChild(del);
      row.appendChild(ren);
      list.appendChild(row);
    });
  }
  function showRename(row, it) {
    var form = document.createElement("form");
    form.setAttribute("method", "get");
    form.setAttribute("action", "asagao:bookmarks");
    var op = document.createElement("input");
    op.setAttribute("type", "hidden");
    op.setAttribute("name", "op");
    op.setAttribute("value", "rename");
    var target = document.createElement("input");
    target.setAttribute("type", "hidden");
    target.setAttribute("name", "url");
    target.setAttribute("value", it.url);
    var title = document.createElement("input");
    title.setAttribute("type", "text");
    title.setAttribute("name", "title");
    title.setAttribute("value", it.title);
    var save = document.createElement("input");
    save.setAttribute("type", "submit");
    save.setAttribute("value", SAVE_LABEL);
    form.appendChild(op);
    form.appendChild(target);
    form.appendChild(title);
    // The save button goes on its own line: a button placed right
    // after a text field can sit inside the field editor's hit area
    // and never receive the click.
    form.appendChild(document.createElement("br"));
    form.appendChild(save);
    row.appendChild(form);
  }
  render();
})();
</script>
</body>
</html>
`, s.lang, s.heading, s.heading, s.noAPI, s.del, s.rename, s.save, s.empty)
}

type bookmarksPageStrings struct {
	lang, heading, empty, del, rename, save, noAPI string
}

func bookmarksPageText() bookmarksPageStrings {
	if uiText == uiStringsJA {
		return bookmarksPageStrings{
			lang: "ja", heading: uiText.Bookmarks,
			empty:  "ブックマークはまだありません。ページを開いてアドレスバーの ☆ を押すと追加できます。",
			del:    "削除",
			rename: "名前を変更",
			save:   "保存",
			noAPI:  "このビルドではブックマーク管理を使えません（JavaScript が無効です）。",
		}
	}
	return bookmarksPageStrings{
		lang: "en", heading: uiText.Bookmarks,
		empty:  "No bookmarks yet. Open a page and press the ☆ in the address bar to add one.",
		del:    "Delete",
		rename: "Rename",
		save:   "Save",
		noAPI:  "Bookmark management is not available in this build (JavaScript is disabled).",
	}
}
