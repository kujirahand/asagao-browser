//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestHistoryLocalFileLink(t *testing.T) {
	dir := t.TempDir()
	name := "a b#100%.html"
	escapedName := "a%20b%23100%25.html"
	if filepath.Separator == '/' {
		name = "a b#100%?.html"
		escapedName = "a%20b%23100%25%3F.html"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("<h1 id='part #1'>Local page</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	const fragment = "part #1"
	lp := loadWithOptions(historyPageLoc, loadOptions{
		historyEntries: []nav.Entry{{URL: path, Frag: fragment, Title: "Local page"}},
		goIndex:        -1,
	})
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	defer lp.cleanup()
	defer lp.parsed.Session.Close()

	if len(lp.clicks) != 1 {
		t.Fatalf("got %d clickable links, want 1", len(lp.clicks))
	}
	href := lp.clicks[0].link.Href
	if !strings.HasPrefix(href, "file:///") || !strings.HasSuffix(href, "/"+escapedName+"#part%20%231") ||
		!strings.Contains(lp.source, `<div class="meta">`+href+`</div>`) {
		t.Fatalf("unexpected history link %q or missing URL in the visible metadata", href)
	}
	loc, frag, ok := lp.resolveLink(href)
	if !ok || loc != path || frag != fragment {
		t.Fatalf("resolveLink(%q) = (%q, %q, %t), want (%q, %q, true)", href, loc, frag, ok, path, fragment)
	}
}

func TestHistoryWindowsFileURLs(t *testing.T) {
	if filepath.Separator != '\\' {
		t.Skip("Windows paths")
	}
	lp := loadedPage{loc: historyPageLoc}
	for _, tc := range []struct{ path, href string }{
		{"C:\\a b#%.html", "file:///C:/a%20b%23%25.html"},
		{"\\\\server\\share\\a b.html", "file://server/share/a%20b.html"},
		{"\\\\?\\C:\\a b.html", "file:////%3F/C:/a%20b.html"},
	} {
		href := historyFileURL(tc.path, "")
		if href != tc.href {
			t.Errorf("historyFileURL(%q) = %q, want %q", tc.path, href, tc.href)
		}
		loc, frag, ok := lp.resolveLink(href)
		if !ok || loc != tc.path || frag != "" {
			t.Errorf("resolveLink(%q) = (%q, %q, %t), want (%q, %q, true)", href, loc, frag, ok, tc.path, "")
		}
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

func TestVisitsPersistAcrossSessions(t *testing.T) {
	old := visits
	defer func() { visits = old }()
	dir := t.TempDir()
	t.Setenv("ASAGAO_HISTORY_FILE", "x") // registers the restore
	os.Unsetenv("ASAGAO_HISTORY_FILE")
	config := filepath.Join(dir, "config.toml")
	visits = openVisits(config)

	page := func(name string) string {
		p := filepath.Join(dir, name+".html")
		if err := os.WriteFile(p, []byte("<title>"+name+"</title><p>x</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second := page("first"), page("second")
	st := newTabState(newToolbar())
	defer st.closeNow()
	wait := func() {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !st.pollNavigation(); {
			if time.Now().After(deadline) {
				t.Fatal("navigation did not finish")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	for _, loc := range []string{first, startPageLoc, second} {
		st.navigate(loc, "", -1)
		wait()
	}
	// Going back is not a new visit.
	st.goHistory(-1)
	wait()
	st.goHistory(-1)
	wait()
	if err := visits.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "history.json")); err != nil {
		t.Fatal(err)
	}

	// The next session, in another tab, still lists both pages.
	visits = openVisits(config)
	got := visitEntries()
	if len(got) != 2 || got[0].URL != first || got[1].URL != second || got[0].Title != "first" {
		t.Fatalf("entries = %+v", got)
	}
	st.navigate(historyPageLoc, "", -1)
	wait()
	src := st.page.source
	i, j := strings.Index(src, ">second</a>"), strings.Index(src, ">first</a> <span class=\"badge\">")
	if i < 0 || j < i {
		t.Errorf("history page: second at %d, first (current) at %d\n%s", i, j, src)
	}
}

func TestHistoryDisabledByConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[history]\nmax_entries = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if openVisits(path) != nil {
		t.Error("max_entries = 0 still opens a history")
	}
}
