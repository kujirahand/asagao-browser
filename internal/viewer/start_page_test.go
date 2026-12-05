//go:build browser

package viewer

import (
	"os"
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
		`href="asagao:bookmarks"`,
		`href="asagao:history"`,
		`href="https://example.com/"`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("start page does not contain %q", want)
		}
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
