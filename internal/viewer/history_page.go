//go:build browser

package viewer

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/nav"
)

// historyPageLoc is the internal browsing history page's location.
const historyPageLoc = "asagao:history"

func isHistoryLoc(loc string) bool {
	return loc == historyPageLoc
}

func isNavigableHistoryURL(loc string) bool {
	return strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") || filepath.IsAbs(loc)
}

// prepareHistoryPage writes the history list page to a fresh temporary file
// and returns the file path, the page URL, and a cleanup func.
func prepareHistoryPage(entries []nav.Entry, currentIdx int) (string, *url.URL, func(), error) {
	dir, err := os.MkdirTemp("", "asagao-history-")
	if err != nil {
		return "", nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "history.html")
	if err := os.WriteFile(path, []byte(historyPageHTML(entries, currentIdx)), 0o600); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return path, &url.URL{Scheme: "asagao", Opaque: "history"}, cleanup, nil
}

type historyPageStrings struct {
	lang, heading, empty, current string
}

func historyPageText() historyPageStrings {
	if uiText == uiStringsJA {
		return historyPageStrings{
			lang:    "ja",
			heading: uiText.History,
			empty:   "履歴はまだありません。",
			current: "現在",
		}
	}
	return historyPageStrings{
		lang:    "en",
		heading: uiText.History,
		empty:   "No browsing history yet.",
		current: "Current",
	}
}

// historyPageHTML renders the session history entries in reverse chronological
// order (most recent first).
func historyPageHTML(entries []nav.Entry, currentIdx int) string {
	s := historyPageText()
	var list strings.Builder
	count := 0
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.URL == "" || isHistoryLoc(e.URL) {
			continue
		}
		count++
		loc := displayLoc(e.URL, e.Frag)
		title := strings.TrimSpace(e.Title)
		if title == "" {
			title = loc
		}
		escapedLoc := html.EscapeString(loc)
		escapedTitle := html.EscapeString(title)
		list.WriteString(`<div class="item">`)
		if isNavigableHistoryURL(e.URL) {
			fmt.Fprintf(&list, `<a href="%s">%s</a>`, escapedLoc, escapedTitle)
		} else {
			fmt.Fprintf(&list, `<span class="title">%s</span>`, escapedTitle)
		}
		if i == currentIdx {
			fmt.Fprintf(&list, ` <span class="badge">%s</span>`, html.EscapeString(s.current))
		}
		fmt.Fprintf(&list, `<div class="meta">%s</div>`, escapedLoc)
		list.WriteString("</div>\n")
	}
	body := list.String()
	if count == 0 {
		body = fmt.Sprintf(`<p class="empty">%s</p>`, html.EscapeString(s.empty))
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
body { font-family: sans-serif; margin: 24px; color: #222; background: #fff; }
h1 { font-size: 20px; border-bottom: 2px solid #2f5496; padding-bottom: 6px; }
.item { border-bottom: 1px solid #ccc; padding: 10px 0; }
.item a { font-size: 16px; color: #1a5fb4; }
.title { font-size: 16px; color: #222; }
.badge { font-size: 11px; color: #2f5496; border: 1px solid #2f5496; padding: 1px 5px; }
.meta { color: #666; font-size: 12px; margin-top: 4px; }
.empty { color: #666; font-size: 14px; }
</style>
</head>
<body>
<h1>%s</h1>
%s
</body>
</html>
`, s.lang, html.EscapeString(s.heading), html.EscapeString(s.heading), body)
}
