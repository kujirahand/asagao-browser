//go:build browser

package viewer

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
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

func TestLinkTargetNoBase(t *testing.T) {
	lp := &loadedPage{fileDir: "/site/pages"}
	lp.applyLocalBase(parseDoc(t, `<html><body><p>x</p></body></html>`))
	base, dir := lp.linkTarget()
	if base != nil || dir != "/site/pages" {
		t.Errorf("got base=%v dir=%q", base, dir)
	}
}
