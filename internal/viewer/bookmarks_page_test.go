//go:build browser

package viewer

import (
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/bookmarks"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// useTempBookmarks swaps the viewer's bookmark store for a temporary
// one, so tests never touch the user's real bookmarks file.
func useTempBookmarks(t *testing.T) *bookmarks.Store {
	t.Helper()
	store, err := bookmarks.Open(filepath.Join(t.TempDir(), "bookmarks.json"))
	if err != nil {
		t.Fatal(err)
	}
	old := bookmarkStore
	bookmarkStore = func() *bookmarks.Store { return store }
	t.Cleanup(func() { bookmarkStore = old })
	return store
}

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

// The rename form submits back to asagao:bookmarks with a query; a
// form submission (loadRequest with a request) applies it to the
// store before rendering.
func TestBookmarksRenameQuery(t *testing.T) {
	store := useTempBookmarks(t)
	const target = "https://example.com/bookmarks-rename-test"
	if _, err := store.Add("Before", target); err != nil {
		t.Fatal(err)
	}

	loc := bookmarksPageLoc + "?op=rename&url=" + target + "&title=After"
	lp := loadRequest(loc, &netload.Request{URL: loc}, netload.CacheDefault, "", -1)
	if lp.err != nil {
		t.Fatalf("load bookmarks page with rename query: %v", lp.err)
	}
	defer lp.cleanup()
	entries := store.List()
	if len(entries) != 1 || entries[0].Title != "After" {
		t.Errorf("store after rename submission: %+v", entries)
	}
}

// A plain navigation carrying a rename query must NOT rename
// anything: any web page could otherwise alter a bookmark by linking
// to asagao:bookmarks?op=rename&… (Terra review finding, Issue #238).
func TestBookmarksRenameQueryIgnoredOnPlainNavigation(t *testing.T) {
	store := useTempBookmarks(t)
	const target = "https://example.com/bookmarks-rename-nav-test"
	if _, err := store.Add("Before", target); err != nil {
		t.Fatal(err)
	}

	lp := loadLocation(bookmarksPageLoc+"?op=rename&url="+target+"&title=Hacked", "", -1)
	if lp.err != nil {
		t.Fatalf("load bookmarks page: %v", lp.err)
	}
	defer lp.cleanup()
	entries := store.List()
	if len(entries) != 1 || entries[0].Title != "Before" {
		t.Errorf("plain navigation changed the store: %+v", entries)
	}
}

// Starring uses the page location; the management page itself is
// never starred.
func TestToggleBookmark(t *testing.T) {
	store := useTempBookmarks(t)
	const target = "https://example.com/bookmarks-toggle-test"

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
