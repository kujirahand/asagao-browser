//go:build browser

package viewer

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func TestDisplayLoc(t *testing.T) {
	for _, tc := range []struct{ loc, frag, want string }{
		{"https://example.com/", "", "https://example.com/"},
		{"https://example.com/", "x", "https://example.com/#x"},
		{"asagao:start", "", "asagao:start"},
		{"about:blank", "", "about:blank"},
	} {
		if got := displayLoc(tc.loc, tc.frag); got != tc.want {
			t.Errorf("displayLoc(%q, %q) = %q, want %q", tc.loc, tc.frag, got, tc.want)
		}
	}

	// A local file is shown as a file:// URL on every platform; the
	// expected form comes from the same helper the history page uses.
	abs := filepath.Join(t.TempDir(), "p.html")
	for _, frag := range []string{"", "x"} {
		if got, want := displayLoc(abs, frag), historyFileURL(abs, frag); got != want {
			t.Errorf("displayLoc(%q, %q) = %q, want %q", abs, frag, got, want)
		}
	}

	if runtime.GOOS == "windows" {
		return // The literal cases below are POSIX paths.
	}
	for _, tc := range []struct{ loc, frag, want string }{
		{"/tmp/p.html", "", "file:///tmp/p.html"},
		{"/tmp/p.html", "x", "file:///tmp/p.html#x"},
		{"/tmp/a b.html", "", "file:///tmp/a%20b.html"},
	} {
		if got := displayLoc(tc.loc, tc.frag); got != tc.want {
			t.Errorf("displayLoc(%q, %q) = %q, want %q", tc.loc, tc.frag, got, tc.want)
		}
	}
}

func TestScriptNavGenerationDiscardsStale(t *testing.T) {
	st := &browserState{}
	gen1 := st.beginNavGeneration()
	st.offerScriptNav(scriptNavReq{url: "http://a/", gen: gen1})

	// A new page is applied: the slot is cleared and the generation bumped.
	gen2 := st.beginNavGeneration()
	if got := st.takeScriptNav(); got != nil {
		t.Fatalf("request from the replaced page survived apply: %+v", got)
	}

	// A late write from the old session carries the old generation.
	st.offerScriptNav(scriptNavReq{url: "http://stale/", gen: gen1})
	if got := st.takeScriptNav(); got != nil {
		t.Fatalf("stale request was not discarded: %+v", got)
	}

	// A late write from the old session must not overwrite a valid
	// request the current page already stored.
	st.offerScriptNav(scriptNavReq{url: "http://b/", replace: true, reload: true, gen: gen2})
	st.offerScriptNav(scriptNavReq{url: "http://stale2/", gen: gen1})
	got := st.takeScriptNav()
	if got == nil || got.url != "http://b/" || !got.replace || !got.reload {
		t.Fatalf("takeScriptNav = %+v, want the current request", got)
	}
	if again := st.takeScriptNav(); again != nil {
		t.Fatalf("second takeScriptNav = %+v, want nil", again)
	}
}

func TestSplitFragLoc(t *testing.T) {
	cases := []struct{ raw, loc, frag string }{
		{"https://example.com/a#s1", "https://example.com/a", "s1"},
		{"https://example.com/a", "https://example.com/a", ""},
		{"file:///tmp/p.html#x", "/tmp/p.html", "x"},
		{"/tmp/p.html", "/tmp/p.html", ""},
	}
	for _, c := range cases {
		loc, frag := splitFragLoc(c.raw)
		if loc != c.loc || frag != c.frag {
			t.Errorf("splitFragLoc(%q) = %q, %q; want %q, %q", c.raw, loc, frag, c.loc, c.frag)
		}
	}
}

func TestApplySameDocSyncsHistory(t *testing.T) {
	st := &browserState{hist: nav.NewHistory(), toolbar: newToolbar()}
	st.hist.Commit(nav.Entry{URL: "https://example.com/a", Doc: 7}, -1)
	st.curDoc = 7
	gen := st.beginNavGeneration()

	// Push (fragment change): a new entry appears and the bar updates.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/a#s1"}, gen: gen, doc: 7})
	if st.hist.Len() != 2 || st.hist.Index() != 1 {
		t.Fatalf("after push: len=%d index=%d, want 2/1", st.hist.Len(), st.hist.Index())
	}
	cur, _ := st.hist.Current()
	if cur.Frag != "s1" || cur.Doc != 7 || cur.URL != "https://example.com/a" {
		t.Errorf("current = %+v, want the #s1 entry of doc 7", cur)
	}
	if st.displayURL != "https://example.com/a#s1" {
		t.Errorf("displayURL = %q, want with fragment", st.displayURL)
	}
	if !st.hasFragScroll || st.fragScroll != "s1" {
		t.Errorf("fragScroll = %q/%v, want s1/true", st.fragScroll, st.hasFragScroll)
	}

	// Replace rewrites the current entry without growing the history.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/a#s2", Replace: true}, gen: gen, doc: 7})
	if st.hist.Len() != 2 || st.hist.Index() != 1 {
		t.Fatalf("after replace: len=%d index=%d, want 2/1", st.hist.Len(), st.hist.Index())
	}
	cur, _ = st.hist.Current()
	if cur.Frag != "s2" {
		t.Errorf("current frag = %q, want s2", cur.Frag)
	}

	// JS traversal moves the viewer index without a load.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/a", Delta: -1}, gen: gen, doc: 7})
	if st.hist.Index() != 0 {
		t.Fatalf("after traverse: index=%d, want 0", st.hist.Index())
	}
	if st.displayURL != "https://example.com/a" {
		t.Errorf("displayURL = %q, want no fragment", st.displayURL)
	}

	// A stale generation (replaced page) is ignored.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/a#stale"}, gen: gen - 1, doc: 7})
	if st.hist.Len() != 2 || st.hist.Index() != 0 {
		t.Errorf("stale event applied: len=%d index=%d", st.hist.Len(), st.hist.Index())
	}
	// An event from a different document instance is ignored.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/a#x"}, gen: gen, doc: 99})
	if st.hist.Len() != 2 || st.hist.Index() != 0 {
		t.Errorf("foreign-doc event applied: len=%d index=%d", st.hist.Len(), st.hist.Index())
	}
}

func TestReloadTargetUsesCurrentEntry(t *testing.T) {
	st := &browserState{hist: nav.NewHistory()}
	if _, _, _, ok := st.reloadTarget(); ok {
		t.Fatal("reloadTarget on empty history = ok, want not ok")
	}
	st.hist.Commit(nav.Entry{URL: "https://example.com/a", Doc: 1}, -1)
	// A pushState entry becomes the reload target, not the loaded page.
	st.hist.Commit(nav.Entry{URL: "https://example.com/pushed", Frag: "f", Doc: 1}, -1)
	loc, frag, idx, ok := st.reloadTarget()
	if !ok || loc != "https://example.com/pushed" || frag != "f" || idx != 1 {
		t.Errorf("reloadTarget = %q, %q, %d, %v; want the pushed entry", loc, frag, idx, ok)
	}
}

func TestVisibleYRange(t *testing.T) {
	cases := []struct {
		name           string
		originY, viewH int
		k              float32
		wantMin        float64
		wantMax        float64
	}{
		{"top of page", 0, 600, 1.5, 0, 400},
		{"scrolled down", -300, 600, 1.5, 200, 600},
		{"overscrolled top", 60, 600, 2.0, -30, 270},
		{"zero scale", 0, 600, 0, 0, 0},
		{"zero height", 0, 0, 1.5, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotMin, gotMax := visibleYRange(tc.originY, tc.viewH, tc.k)
			if gotMin != tc.wantMin || gotMax != tc.wantMax {
				t.Errorf("visibleYRange(%d, %d, %v) = (%v, %v), want (%v, %v)",
					tc.originY, tc.viewH, tc.k, gotMin, gotMax, tc.wantMin, tc.wantMax)
			}
		})
	}
}
