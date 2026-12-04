//go:build browser

package viewer

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/netload"
)

const viewSourcePrefix = "view-source:"

func isViewSourceLoc(loc string) bool {
	return strings.HasPrefix(loc, viewSourcePrefix)
}

func viewSourceTarget(loc string) string {
	return strings.TrimPrefix(loc, viewSourcePrefix)
}

// readLocalSource reads a local file as UTF-8 text source. It returns
// ("", false, nil) when the file is a binary image or contains NUL bytes.
func readLocalSource(path string) (string, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return "", false, nil
	}
	if bytes.IndexByte(data, 0) >= 0 && !utf8.Valid(data) {
		return "", false, nil
	}
	return string(data), true, nil
}

// loadSourceText fetches the raw text source for targetLoc when it was
// not supplied from an already-loaded page (e.g. history navigation,
// reload, or typing view-source:... in the address bar).
func loadSourceText(targetLoc string, mode netload.CacheMode) (string, bool, error) {
	if isBookmarksLoc(targetLoc) {
		return bookmarksPageHTML(), true, nil
	}
	if strings.HasPrefix(targetLoc, "http://") || strings.HasPrefix(targetLoc, "https://") {
		nd, err := loader.Load(context.Background(), netload.Request{URL: targetLoc, Cache: mode})
		if err != nil {
			return "", false, err
		}
		if nd.Cleanup != nil {
			nd.Cleanup()
		}
		if nd.Source == "" {
			return "", false, nil
		}
		return nd.Source, true, nil
	}
	abs, err := filepath.Abs(targetLoc)
	if err != nil {
		return "", false, err
	}
	return readLocalSource(abs)
}

// prepareSourcePage writes a view-source HTML document for targetLoc to
// a temporary file. When preloaded is non-nil, its contents are used
// directly (empty string means the already-loaded page had no text
// source, such as a raster image) without re-fetching targetLoc.
func prepareSourcePage(targetLoc string, preloaded *string, mode netload.CacheMode) (string, *url.URL, func(), error) {
	var (
		src     string
		hasText bool
		err     error
	)
	if preloaded != nil {
		src = *preloaded
		hasText = src != ""
	} else {
		src, hasText, err = loadSourceText(targetLoc, mode)
		if err != nil {
			return "", nil, nil, err
		}
	}
	dir, err := os.MkdirTemp("", "asagao-source-")
	if err != nil {
		return "", nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "source.html")
	if err := os.WriteFile(path, []byte(sourcePageHTML(targetLoc, src, hasText)), 0o600); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return path, &url.URL{Scheme: "view-source", Opaque: targetLoc}, cleanup, nil
}

// formatSourceCode converts a single line of source code into HTML that
// preserves indentation and repeated spaces while still allowing long
// lines to wrap at single internal spaces.
func formatSourceCode(line string) string {
	line = strings.ReplaceAll(line, "\t", "    ")
	if line == "" {
		return "&nbsp;"
	}
	var b strings.Builder
	b.Grow(len(line) + 16)
	leading := true
	prevSpace := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == ' ' {
			if leading || prevSpace {
				b.WriteString("&nbsp;")
			} else {
				b.WriteByte(' ')
			}
			prevSpace = true
			continue
		}
		leading = false
		prevSpace = false
		switch c {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&#34;")
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

type sourcePageStrings struct {
	lang, heading, noSource string
}

func sourcePageText() sourcePageStrings {
	if uiText == uiStringsJA {
		return sourcePageStrings{
			lang:     "ja",
			heading:  "ソースコード",
			noSource: "このページには表示できるテキストソースがありません。",
		}
	}
	return sourcePageStrings{
		lang:     "en",
		heading:  "Page Source",
		noSource: "No text source is available for this page.",
	}
}

func sourcePageHTML(targetLoc, src string, hasText bool) string {
	s := sourcePageText()
	escapedTarget := html.EscapeString(targetLoc)
	var body strings.Builder
	if !hasText {
		fmt.Fprintf(&body, `<p class="empty">%s</p>`, html.EscapeString(s.noSource))
	} else {
		norm := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
		lines := strings.Split(norm, "\n")
		width := len(strconv.Itoa(len(lines)))
		body.WriteString(`<pre class="code">`)
		for i, line := range lines {
			if i > 0 {
				body.WriteString("<br>")
			}
			num := fmt.Sprintf("%*d", width, i+1)
			num = strings.ReplaceAll(num, " ", "&nbsp;")
			body.WriteString(`<span class="ln">`)
			body.WriteString(num)
			body.WriteString(`&nbsp;|&nbsp;</span>`)
			body.WriteString(formatSourceCode(line))
		}
		body.WriteString(`</pre>`)
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>%s: %s</title>
<style>
body { font-family: sans-serif; margin: 16px; color: #222; background: #fff; }
h1 { font-size: 16px; margin: 0 0 6px; border-bottom: 1px solid #ccc; padding-bottom: 6px; }
.url { font-size: 12px; color: #555; margin: 0 0 12px; }
.code { font-family: monospace; font-size: 12px; line-height: 1.45; background: #f8f9fa; border: 1px solid #ddd; padding: 10px; margin: 0; }
.ln { color: #888; }
.empty { color: #666; font-size: 14px; }
</style>
</head>
<body>
<h1>%s</h1>
<p class="url">%s</p>
%s
</body>
</html>
`, s.lang, html.EscapeString(s.heading), escapedTarget, html.EscapeString(s.heading), escapedTarget, body.String())
}
