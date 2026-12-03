//go:build browser

package viewer

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// Issue #238: the internal bookmarks page loads through the normal
// navigation path and keeps its special location.
func TestBookmarksPageLoads(t *testing.T) {
	lp := loadLocation(bookmarksPageLoc, "", -1)
	if lp.err != nil {
		t.Fatalf("load bookmarks page: %v", lp.err)
	}
	defer lp.cleanup()
	if lp.loc != bookmarksPageLoc {
		t.Errorf("loc = %q, want %q", lp.loc, bookmarksPageLoc)
	}
	if lp.doc == nil || len(lp.doc.Pages) == 0 {
		t.Fatalf("bookmarks page did not render")
	}
	if got := pageTitle(lp); got != uiText.Bookmarks {
		t.Errorf("title = %q, want %q", got, uiText.Bookmarks)
	}
}

// The rename form submits back to asagao:bookmarks with a query; the
// load applies it to the shared store before rendering.
func TestBookmarksRenameQuery(t *testing.T) {
	store := giobackend.DefaultBookmarks()
	const target = "https://example.com/bookmarks-rename-test"
	if _, err := store.Add("Before", target); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = store.Remove(target) }()

	lp := loadLocation(bookmarksPageLoc+"?op=rename&url="+target+"&title=After", "", -1)
	if lp.err != nil {
		t.Fatalf("load bookmarks page with rename query: %v", lp.err)
	}
	defer lp.cleanup()
	entries := store.List()
	found := false
	for _, e := range entries {
		if e.URL == target {
			found = true
			if e.Title != "After" {
				t.Errorf("title after rename = %q, want After", e.Title)
			}
		}
	}
	if !found {
		t.Errorf("bookmark %q missing after rename load", target)
	}
}

// Starring uses the page location; the management page itself is
// never starred.
func TestToggleBookmark(t *testing.T) {
	store := giobackend.DefaultBookmarks()
	const target = "https://example.com/bookmarks-toggle-test"
	_, _ = store.Remove(target)
	defer func() { _, _ = store.Remove(target) }()

	st := &browserState{}
	st.page.loc = target
	st.toggleBookmark()
	if !store.Contains(target) {
		t.Fatalf("toggle did not add %q", target)
	}
	if !st.bookmarked() {
		t.Errorf("bookmarked() = false after toggle on")
	}
	st.toggleBookmark()
	if store.Contains(target) {
		t.Errorf("toggle did not remove %q", target)
	}

	st.page.loc = bookmarksPageLoc
	st.toggleBookmark()
	if store.Contains(bookmarksPageLoc) {
		t.Errorf("management page must not be bookmarkable")
	}
}
