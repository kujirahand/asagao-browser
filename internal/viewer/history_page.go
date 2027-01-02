//go:build browser

package viewer

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/history"
	"github.com/kujirahand/asagao-browser/internal/nav"
)

// visits is the persistent browsing history, shared by all tabs (Issue
// #999). Run opens it; it stays nil, which records nothing, in tests.
var visits *history.Store

// openVisits opens the history kept next to the configuration file.
// ASAGAO_HISTORY_FILE overrides the path; empty keeps it in memory. A file
// that cannot be read is left alone and the session's history stays in
// memory. It returns nil, which records nothing, when [history]
// max_entries is 0.
func openVisits(configPath string) *history.Store {
	limit := defaultHistoryEntries
	if configPath != "" {
		var err error
		if limit, err = readHistoryLimit(configPath); err != nil {
			fmt.Fprintf(os.Stderr, "history configuration: %v; keeping %d pages\n", err, limit)
		}
	}
	if limit == 0 {
		return nil
	}
	path, ok := os.LookupEnv("ASAGAO_HISTORY_FILE")
	if !ok && configPath != "" {
		path = filepath.Join(filepath.Dir(configPath), "history.json")
	}
	s, err := history.Open(path, limit, reportVisitsError)
	if err != nil {
		reportVisitsError(err)
		s, _ = history.Open("", limit, nil)
	}
	return s
}

func reportVisitsError(err error) {
	clog.NewAuto(os.Stderr).Warnf("browsing history is not saved: %v\n", err)
}

// visitEntries returns the visited pages for the history page.
func visitEntries() []nav.Entry {
	var out []nav.Entry
	for _, v := range visits.List() {
		out = append(out, nav.Entry{URL: v.URL, Title: v.Title, Frag: v.Frag})
	}
	return out
}

// visitIndex finds the page a tab shows among entries, or -1.
func visitIndex(entries []nav.Entry, cur nav.Entry) int {
	loc, ok := history.Location(cur.URL)
	if !ok {
		return -1
	}
	return slices.IndexFunc(entries, func(e nav.Entry) bool { return e.URL == loc && e.Frag == cur.Frag })
}

// historyPageLoc is the internal browsing history page's location.
const historyPageLoc = "asagao:history"

func isHistoryLoc(loc string) bool {
	return loc == historyPageLoc
}

func historyFileURL(path, frag string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), Fragment: frag}
	volume := filepath.ToSlash(filepath.VolumeName(path))
	switch {
	case strings.HasPrefix(volume, "//?/"), strings.HasPrefix(volume, "//./"):
		// Keep the device namespace in the escaped path.
	case strings.HasPrefix(volume, "//"):
		host, tail, _ := strings.Cut(u.Path[2:], "/")
		u.Host, u.Path = host, "/"+tail
	case volume != "":
		u.Path = "/" + u.Path
	}
	return u.String()
}

// resolveLink decodes file URLs on the generated history page before navigation.
func (lp *loadedPage) resolveLink(href string) (loc, frag string, ok bool) {
	// Internal pages are locations of their own, neither web pages
	// nor files, so nav.ResolveLink rejects their scheme and the
	// click would do nothing. The start page links to the bookmarks
	// and history pages this way (Issue #405). A plain navigation
	// never applies a bookmarks query; prepareBookmarksPage only
	// honours one on form submissions.
	if isBookmarksLoc(href) || isHistoryLoc(href) || isStartLoc(href) || isBlankLoc(href) {
		return href, "", true
	}
	if isHistoryLoc(lp.loc) && strings.HasPrefix(href, "file://") {
		u, err := url.Parse(href)
		if err != nil {
			return "", "", false
		}
		path := filepath.FromSlash(u.Path)
		if filepath.Separator == '\\' {
			if u.Host != "" {
				path = "\\\\" + u.Host + path
			} else if strings.HasPrefix(path, "\\") && filepath.VolumeName(path[1:]) != "" {
				path = path[1:]
			}
		} else if u.Host != "" {
			return "", "", false
		}
		return path, u.Fragment, filepath.IsAbs(path)
	}
	base, dir := lp.linkTarget()
	return nav.ResolveLink(base, dir, href)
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

// historyPageHTML renders the visited pages in reverse chronological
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
		navigable := strings.HasPrefix(e.URL, "http://") || strings.HasPrefix(e.URL, "https://")
		if filepath.IsAbs(e.URL) {
			loc = historyFileURL(e.URL, e.Frag)
			navigable = true
		}
		title := strings.TrimSpace(e.Title)
		if title == "" {
			title = loc
		}
		escapedLoc := html.EscapeString(loc)
		escapedTitle := html.EscapeString(title)
		list.WriteString(`<div class="item">`)
		if navigable {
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
