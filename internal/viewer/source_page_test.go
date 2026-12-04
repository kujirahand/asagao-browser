//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatSourceCode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "&nbsp;"},
		{"  <div class=\"a\">hi</div>", "&nbsp;&nbsp;&lt;div class=&#34;a&#34;&gt;hi&lt;/div&gt;"},
		{"\ta  b & c", "&nbsp;&nbsp;&nbsp;&nbsp;a &nbsp;b &amp; c"},
	}
	for _, c := range cases {
		if got := formatSourceCode(c.in); got != c.want {
			t.Errorf("formatSourceCode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestViewSourceLocalFile(t *testing.T) {
	dir := t.TempDir()
	raw := "<!DOCTYPE html>\n<html>\n<body>\n  <p>Hello &amp; World</p>\n  <script>document.body.textContent = 'MUTATED';</script>\n</body>\n</html>\n"
	p := filepath.Join(dir, "sample.html")
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	lp := loadLocation(p, "", -1)
	if lp.err != nil {
		t.Fatalf("loadLocation(%q): %v", p, lp.err)
	}
	defer func() {
		if lp.parsed != nil {
			lp.parsed.Session.Close()
		}
		if lp.cleanup != nil {
			lp.cleanup()
		}
	}()
	if !lp.hasSource || lp.source != raw {
		t.Fatalf("loadedPage.source mismatch: hasSource=%v source=%q", lp.hasSource, lp.source)
	}

	vsLoc := viewSourcePrefix + lp.loc
	vsp := loadLocation(vsLoc, "", -1)
	if vsp.err != nil {
		t.Fatalf("loadLocation(%q): %v", vsLoc, vsp.err)
	}
	defer func() {
		if vsp.parsed != nil {
			vsp.parsed.Session.Close()
		}
		if vsp.cleanup != nil {
			vsp.cleanup()
		}
	}()
	if vsp.loc != vsLoc {
		t.Errorf("view-source loc = %q, want %q", vsp.loc, vsLoc)
	}
	var text strings.Builder
	for _, pg := range vsp.doc.Pages {
		text.WriteString(pg.Text)
	}
	got := text.String()
	for _, want := range []string{"<!DOCTYPE html>", "<p>Hello &amp; World</p>", "<script>"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered source page missing %q; got: %q", want, got)
		}
	}
	if strings.Contains(got, "MUTATED") && !strings.Contains(got, "document.body.textContent") {
		t.Errorf("script should not have executed on view-source page; got: %q", got)
	}
}

func TestViewSourceNotBookmarkable(t *testing.T) {
	store := useTempBookmarks(t)
	loc := viewSourcePrefix + "https://example.com/"
	// Even if the view-source location somehow ends up in the store,
	// the page must not report as bookmarked.
	if _, err := store.Add("source", loc); err != nil {
		t.Fatal(err)
	}
	st := &browserState{page: loadedPage{loc: loc}}
	if st.bookmarked() {
		t.Fatalf("view-source page should not report as bookmarked")
	}
	// Toggling must not add it either: use a fresh store so the toggle
	// guard itself is what keeps the entry out.
	store2 := useTempBookmarks(t)
	st.toggleBookmark()
	if store2.Contains(loc) {
		t.Fatalf("toggleBookmark added a view-source page to the store")
	}
}
