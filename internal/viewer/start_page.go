//go:build browser

package viewer

import (
	_ "embed"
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

// startLogoFile is the logo's file name next to start.html in the
// temporary directory; the page refers to it by this relative name.
const startLogoFile = "logo.jpg"

// startLogo is the page's logo (the README illustration, downscaled
// to 560x420 and re-encoded as JPEG). It is written beside the page,
// so showing it needs no network access.
//
//go:embed start_logo.jpg
var startLogo []byte

// prepareStartPage writes the start page and its logo to a fresh
// temporary directory and returns the page's file path and a cleanup
// func.
func prepareStartPage() (string, func(), error) {
	dir, err := os.MkdirTemp("", "asagao-start-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := os.WriteFile(filepath.Join(dir, startLogoFile), startLogo, 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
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

	searchPlaceholder string
	searchButton      string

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

			searchPlaceholder: "Webを検索",
			searchButton:      "検索",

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

		searchPlaceholder: "Search the web",
		searchButton:      "Search",

		sitesHeading: "Sites that work in Asagao",
		wikiJA:       "Wikipedia (Japanese)",
		wikiEN:       "Wikipedia (English)",
		kujirahand:   "Kujirahand",
		rhymeSearch:  "Rhyme Search (songwriting tool)",
		nadesiko:     "Nadesiko (Japanese programming language)",
	}
}

// startPageHTML is the page shown when the browser opens with no
// page to show. It is static: no scripts and no external resources
// (the logo is a local file written beside the page). The search form
// only leaves the page when the user submits it.
func startPageHTML() string {
	s := startPageText()
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="utf-8">
<title>Asagao — %s</title>
<style>
body { font-family: sans-serif; margin: 24px; color: #222; }
.wrap { text-align: center; }
.logo { width: 440px; margin: 0 0 8px 0; }
h2 { font-size: 18px; color: #1a5fb4; margin: 28px 0 10px 0; }
p { margin: 8px 0; }
.search { margin: 16px 0 8px 0; }
.search input { font-size: 16px; padding: 6px; }
.links a { display: block; width: 360px; margin: 6px auto; padding: 8px; color: #1a5fb4; text-decoration: none; background-color: #eef4fc; border: 1px solid #b7cdea; }
.hint { color: #555; font-size: 14px; margin-top: 28px; }
</style>
</head>
<body>
<div class="wrap">
<img class="logo" src="`+startLogoFile+`" alt="Asagao">
<p>%s</p>
<form class="search" method="get" action="https://html.duckduckgo.com/html/">
<input type="text" name="q" size="32" placeholder="%s">
<input type="submit" value="%s">
</form>
<div class="links">
<a href="asagao:bookmarks">%s</a>
<a href="asagao:history">%s</a>
<a href="https://example.com/">%s</a>
</div>
<h2>%s</h2>
<div class="links">
<a href="https://ja.wikipedia.org/">%s</a>
<a href="https://en.wikipedia.org/">%s</a>
<a href="https://kujirahand.com">%s</a>
<a href="https://kujirahand.com/rhyme-search/">%s</a>
<a href="https://nadesi.com">%s</a>
</div>
<p class="hint">%s</p>
</div>
</body>
</html>
`, s.lang, s.title, s.welcome, s.searchPlaceholder, s.searchButton,
		uiText.Bookmarks, uiText.History, s.sample,
		s.sitesHeading, s.wikiJA, s.wikiEN, s.kujirahand, s.rhymeSearch, s.nadesiko, s.hint)
}
