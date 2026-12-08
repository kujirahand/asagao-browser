//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartPage(t *testing.T) {
	if !isStartLoc(startPageLoc) {
		t.Fatalf("isStartLoc(%q) = false, want true", startPageLoc)
	}
	for _, other := range []string{"", "asagao:history", "asagao:bookmarks", "about:blank", "https://example.com/"} {
		if isStartLoc(other) {
			t.Errorf("isStartLoc(%q) = true, want false", other)
		}
	}

	path, cleanup, err := prepareStartPage()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<title>Asagao",
		`href="https://ja.wikipedia.org/"`,
		`href="https://en.wikipedia.org/"`,
		`href="https://kujirahand.com"`,
		`href="https://kujirahand.com/rhyme-search/"`,
		`href="https://nadesi.com"`,
		`<img class="logo" src="logo.jpg"`,
		`method="get"`,
		`action="` + startPageText().searchAction + `"`,
		`<input type="text" name="search"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("start page does not contain %q", want)
		}
	}
	// Bookmarks and history are reachable from the hamburger menu,
	// and the sample page link was dropped, so none of them is
	// linked from the start page anymore.
	for _, unwanted := range []string{
		`href="asagao:bookmarks"`,
		`href="asagao:history"`,
		`href="https://example.com/"`,
		"duckduckgo",
	} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("start page contains removed link %q", unwanted)
		}
	}
	if !strings.Contains(string(body), `href="https://www.gutenberg.org/"`) {
		t.Errorf("start page does not link Project Gutenberg")
	}
	// Aozora Bunko is linked from the Japanese page only.
	hasAozora := strings.Contains(string(body), `href="https://www.aozora.gr.jp/index.html"`)
	if wantAozora := startPageText().lang == "ja"; hasAozora != wantAozora {
		t.Errorf("Aozora Bunko link present = %v, want %v", hasAozora, wantAozora)
	}
	switch a := startPageText().searchAction; a {
	case "https://ja.wikipedia.org/w/index.php", "https://en.wikipedia.org/w/index.php":
	default:
		t.Errorf("search action = %q, want a Wikipedia search URL", a)
	}
	logo, err := os.ReadFile(filepath.Join(filepath.Dir(path), startLogoFile))
	if err != nil {
		t.Fatalf("logo not written beside the page: %v", err)
	}
	if len(logo) == 0 {
		t.Errorf("logo file is empty")
	}

	lp := loadLocation(startPageLoc, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	t.Cleanup(func() { discardLoad(lp) })
	if lp.loc != startPageLoc {
		t.Fatalf("loc = %q, want %q", lp.loc, startPageLoc)
	}
	if lp.doc == nil || len(lp.doc.Pages) == 0 {
		t.Fatalf("start page has no laid-out page")
	}
	if !lp.hasSource || !strings.Contains(lp.source, "<title>Asagao") {
		t.Errorf("start page source not retained: hasSource=%v", lp.hasSource)
	}
	if loc, ok := normalizeLocation(" asagao:start "); !ok || loc != startPageLoc {
		t.Fatalf("normalizeLocation(asagao:start) = %q, %v", loc, ok)
	}
}

// Every link on the start page must resolve to a navigable
// location, in the order the links appear on the page.
func TestStartPageLinksResolve(t *testing.T) {
	lp := loadLocation(startPageLoc, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	t.Cleanup(func() { discardLoad(lp) })

	want := []string{
		"https://ja.wikipedia.org/", "https://en.wikipedia.org/",
	}
	if startPageText().aozora != "" {
		want = append(want, "https://www.aozora.gr.jp/index.html")
	}
	want = append(want,
		"https://www.gutenberg.org/",
		"https://kujirahand.com", "https://kujirahand.com/rhyme-search/",
		"https://nadesi.com",
	)
	if len(lp.clicks) != len(want) {
		t.Fatalf("got %d clickable links, want %d", len(lp.clicks), len(want))
	}
	for i, c := range lp.clicks {
		loc, frag, ok := lp.resolveLink(c.link.Href)
		if !ok || loc != want[i] || frag != "" {
			t.Errorf("link %d resolveLink(%q) = (%q, %q, %t), want (%q, \"\", true)",
				i, c.link.Href, loc, frag, ok, want[i])
		}
	}

	// Other schemes stay rejected, as before.
	if _, _, ok := lp.resolveLink("mailto:nobody@example.com"); ok {
		t.Errorf("resolveLink(mailto:) = ok, want rejected")
	}
}
