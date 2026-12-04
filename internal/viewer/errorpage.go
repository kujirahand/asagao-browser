//go:build browser

package viewer

import (
	"errors"
	"html"
	"net/url"
	"os"
	"path/filepath"

	"github.com/kujirahand/asagao-browser/internal/netload"
)

// prepareErrorPage writes the load-error page for loc to a fresh
// temporary file and returns the file path, the page URL scripts
// should see, and a cleanup func — the same shape as
// prepareBookmarksPage. The page shows the HTTP status when the
// failure carries one (netload.StatusError), so an empty 403/404/500
// response still tells the user what happened (Issue #304).
func prepareErrorPage(loc string, loadErr error) (string, *url.URL, func(), error) {
	dir, err := os.MkdirTemp("", "asagao-error-")
	if err != nil {
		return "", nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "error.html")
	if err := os.WriteFile(path, []byte(errorPageHTML(loc, loadErr)), 0o600); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return path, &url.URL{Scheme: "asagao", Opaque: "error"}, cleanup, nil
}

// errorPageHTML renders the error page: a heading with the HTTP
// status (or a generic load failure), the error message, and the
// URL that failed, in the UI language.
func errorPageHTML(loc string, loadErr error) string {
	ja := uiText == uiStringsJA
	heading := "Failed to load page"
	if ja {
		heading = "ページを読み込めませんでした"
	}
	var se *netload.StatusError
	if errors.As(loadErr, &se) {
		heading = se.Status
	}
	detail := ""
	if loadErr != nil {
		detail = loadErr.Error()
	}
	lang := "en"
	if ja {
		lang = "ja"
	}
	return `<!doctype html>
<html lang="` + lang + `">
<head><meta charset="utf-8"><title>` + html.EscapeString(heading) + `</title></head>
<body>
<h1>` + html.EscapeString(heading) + `</h1>
<p>` + html.EscapeString(detail) + `</p>
<p>` + html.EscapeString(loc) + `</p>
</body>
</html>
`
}
