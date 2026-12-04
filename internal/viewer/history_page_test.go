//go:build browser

package viewer

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/nav"
)

func TestHistoryPageHTMLOrderAndEscaping(t *testing.T) {
	entries := []nav.Entry{
		{URL: "https://example.com/first", Title: "First <Page>"},
		{URL: historyPageLoc, Title: "History"},
		{URL: "https://example.com/second", Title: "Second", Frag: "top"},
	}
	got := historyPageHTML(entries, 2)
	if strings.Contains(got, historyPageLoc) {
		t.Fatalf("history page should not list itself: %s", got)
	}
	idxSecond := strings.Index(got, "https://example.com/second#top")
	idxFirst := strings.Index(got, "https://example.com/first")
	if idxSecond < 0 || idxFirst < 0 || idxSecond >= idxFirst {
		t.Fatalf("expected most recent entry first; second=%d first=%d", idxSecond, idxFirst)
	}
	if !strings.Contains(got, "First &lt;Page&gt;") {
		t.Fatalf("expected HTML-escaped title in %s", got)
	}
}

func TestHistoryPageEmpty(t *testing.T) {
	got := historyPageHTML(nil, -1)
	if !strings.Contains(got, historyPageText().empty) {
		t.Fatalf("expected empty message in %s", got)
	}
}

func TestLoadHistoryPageAndNotBookmarkable(t *testing.T) {
	entries := []nav.Entry{
		{URL: "https://example.com/a", Title: "Page A"},
	}
	lp := loadWithOptions(historyPageLoc, loadOptions{
		historyEntries: entries,
		historyIndex:   0,
		goIndex:        -1,
	})
	if lp.err != nil {
		t.Fatalf("loadWithOptions(historyPageLoc): %v", lp.err)
	}
	defer func() {
		if lp.parsed != nil {
			lp.parsed.Session.Close()
		}
		if lp.cleanup != nil {
			lp.cleanup()
		}
	}()
	if lp.loc != historyPageLoc {
		t.Errorf("loc = %q, want %q", lp.loc, historyPageLoc)
	}
	if !strings.Contains(lp.source, "Page A") {
		t.Errorf("history page source missing entry title: %s", lp.source)
	}
	st := &browserState{page: lp}
	if st.bookmarked() {
		t.Errorf("history page should not be reported as bookmarked")
	}
}
