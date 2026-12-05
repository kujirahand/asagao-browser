//go:build browser

package viewer

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/nav"
)

func parseDoc(t *testing.T, src string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLinkTargetLocalBaseHrefDir(t *testing.T) {
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><head><base href="sub/"></head><body></body></html>`))
	base, dir := lp.linkTarget()
	if base != nil || dir != filepath.Clean("/site/pages/sub") {
		t.Errorf("got base=%v dir=%q", base, dir)
	}
}

func TestLinkTargetLocalBaseHrefFile(t *testing.T) {
	// A base href naming a file resolves links against its directory.
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><head><base href="../root.html"></head><body></body></html>`))
	_, dir := lp.linkTarget()
	if dir != filepath.Clean("/site") {
		t.Errorf("dir: %q", dir)
	}
}

func TestLinkTargetLocalBaseHrefURL(t *testing.T) {
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><head><base href="https://example.com/app/"></head><body></body></html>`))
	base, dir := lp.linkTarget()
	if base == nil || base.String() != "https://example.com/app/" || dir != "" {
		t.Errorf("got base=%v dir=%q", base, dir)
	}
}

func TestLinkTargetLocalBaseHrefEscapedAndQuery(t *testing.T) {
	// Links interpret the href as localBaseDir does for
	// subresources: percent-escapes are decoded and a query is
	// not part of the directory name.
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><head><base href="a%20b/"></head><body></body></html>`))
	if _, dir := lp.linkTarget(); dir != filepath.Clean("/site/pages/a b") {
		t.Errorf("escaped: dir = %q", dir)
	}
	lp2 := &loadedPage{fileDir: "/site/pages"}
	lp2.applyLocalBase(parseDoc(t, `<html><head><base href="sub/?v=1"></head><body></body></html>`))
	if _, dir := lp2.linkTarget(); dir != filepath.Clean("/site/pages/sub") {
		t.Errorf("query: dir = %q", dir)
	}
}

func TestThisPageLoc(t *testing.T) {
	// With no history, the loaded page's location is the fallback.
	st := &browserState{hist: nav.NewHistory()}
	st.page.loc = "https://example.com/a"
	if got := st.thisPageLoc(); got != "https://example.com/a" {
		t.Errorf("fallback = %q", got)
	}
	// After pushState the current history entry has moved past
	// page.loc; a new tab for this page opens the current URL.
	st.hist.Commit(nav.Entry{URL: "https://example.com/a", Doc: 1}, -1)
	st.hist.Commit(nav.Entry{URL: "https://example.com/pushed", Doc: 1}, -1)
	if got := st.thisPageLoc(); got != "https://example.com/pushed" {
		t.Errorf("after pushState = %q", got)
	}
}

func TestLinkTargetNoBase(t *testing.T) {
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><body><p>x</p></body></html>`))
	base, dir := lp.linkTarget()
	if base != nil || dir != "/site/pages" {
		t.Errorf("got base=%v dir=%q", base, dir)
	}
}
