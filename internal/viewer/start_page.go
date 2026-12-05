//go:build browser

package viewer

import (
	"fmt"
	"os"
	"path/filepath"
)

// startPageLoc is the internal start page's location (Issue #405). It
// is not a file or a web page: loadWithOptions intercepts it and
// materializes the page as a temporary HTML file, the same way the
// bookmarks and history pages work. The viewer opens it when the
// browser starts without a page to show, so an installed binary does
// not depend on a sample file next to it.
const startPageLoc = "asagao:start"

func isStartLoc(loc string) bool {
	return loc == startPageLoc
}

// prepareStartPage writes the start page to a fresh temporary file
// and returns the file path and a cleanup func.
func prepareStartPage() (string, func(), error) {
	dir, err := os.MkdirTemp("", "asagao-start-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "start.html")
	if err := os.WriteFile(path, []byte(startPageHTML()), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

type startPageStrings struct {
	lang    string
	title   string
	welcome string
	hint    string
	sample  string

	sitesHeading string
	wikiJA       string
	wikiEN       string
	kujirahand   string
	rhymeSearch  string
	nadesiko     string
}

// startPageText returns the start page's text in the UI language.
func startPageText() startPageStrings {
	if uiText == uiStringsJA {
		return startPageStrings{
			lang:  "ja",
			title: "スタート",
			welcome: "朝顔ブラウザへようこそ。上のアドレスバーに URL やファイル名を入力すると、" +
				"ページを開けます。",
			hint:   "よく使うページは、開いたあとアドレスバーの ☆ でブックマークに追加できます。",
			sample: "サンプルページ（example.com）",

			sitesHeading: "表示できるサイト",
			wikiJA:       "Wikipedia（日本語版）",
			wikiEN:       "Wikipedia（英語版）",
			kujirahand:   "くじらはんど",
			rhymeSearch:  "作詞ツール「韻検索」",
			nadesiko:     "日本語プログラミング言語「なでしこ」",
		}
	}
	return startPageStrings{
		lang:  "en",
		title: "Start",
		welcome: "Welcome to the Asagao browser. Type a URL or a file name in the " +
			"address bar above to open a page.",
		hint:   "Once a page is open, the ☆ in the address bar adds it to your bookmarks.",
		sample: "Sample page (example.com)",

		sitesHeading: "Sites that work in Asagao",
		wikiJA:       "Wikipedia (Japanese)",
		wikiEN:       "Wikipedia (English)",
		kujirahand:   "Kujirahand",
		rhymeSearch:  "Rhyme Search (songwriting tool)",
		nadesiko:     "Nadesiko (Japanese programming language)",
	}
}

// startPageHTML is the page shown when the browser opens with no
// page to show. It is static: no scripts and no external resources.
func startPageHTML() string {
	s := startPageText()
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>Asagao — %s</title>
<style>
body { font-family: sans-serif; margin: 40px; color: #222; }
h1 { font-size: 24px; color: #1a5fb4; border-bottom: 3px solid #1a5fb4; padding-bottom: 8px; }
li { margin: 6px 0; }
a { color: #1a5fb4; }
</style>
</head>
<body>
<h1>Asagao</h1>
<p>%s</p>
<ul>
<li><a href="asagao:bookmarks">%s</a></li>
<li><a href="asagao:history">%s</a></li>
<li><a href="https://example.com/">%s</a></li>
</ul>
<h2>%s</h2>
<ul>
<li><a href="https://ja.wikipedia.org/">%s</a></li>
<li><a href="https://en.wikipedia.org/">%s</a></li>
<li><a href="https://kujirahand.com">%s</a></li>
<li><a href="https://kujirahand.com/rhyme-search/">%s</a></li>
<li><a href="https://nadesi.com">%s</a></li>
</ul>
<p>%s</p>
</body>
</html>
`, s.lang, s.title, s.welcome, uiText.Bookmarks, uiText.History, s.sample,
		s.sitesHeading, s.wikiJA, s.wikiEN, s.kujirahand, s.rhymeSearch, s.nadesiko, s.hint)
}
