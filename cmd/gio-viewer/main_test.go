//go:build browser

package main

import (
	"net/url"
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/giobackend"

	"github.com/kujirahand/html2pdf-go/internal/nav"
	"github.com/kujirahand/html2pdf-go/internal/scripting"
)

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

	st.offerScriptNav(scriptNavReq{url: "http://b/", replace: true, reload: true, gen: gen2})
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
		{"https://example.com/a#%2520", "https://example.com/a", "%2520"},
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

	// Replacing an earlier entry preserves the forward entry in both histories.
	st.hist.Commit(nav.Entry{}, 0)
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/earlier", Replace: true}, gen: gen, doc: 7})
	if e, _, ok := st.hist.Forward(); !ok || e.Frag != "s2" {
		t.Fatalf("forward after replacing earlier entry = %+v, ok=%v", e, ok)
	}
	st.hist.Commit(nav.Entry{}, 1)

	// JS traversal moves the viewer index without a load.
	st.applySameDoc(sameDocReq{ev: scripting.SameDocNavigation{URL: "https://example.com/earlier", Delta: -1}, gen: gen, doc: 7})
	if st.hist.Index() != 0 {
		t.Fatalf("after traverse: index=%d, want 0", st.hist.Index())
	}
	if st.displayURL != "https://example.com/earlier" || st.hasFragScroll {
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

func TestHistoryStepDrainsPendingScriptNavigation(t *testing.T) {
	if !scripting.New().Enabled() {
		t.Skip("requires asagao_js")
	}
	const base = "https://example.com/"
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader("<html></html>"))
	if err != nil {
		t.Fatal(err)
	}
	session := scripting.NewSession(doc, u, nil, func(level, message string) {
		t.Logf("%s: %s", level, message)
	})
	t.Cleanup(session.Close)
	st := &browserState{hist: nav.NewHistory(), curDoc: 1}
	st.page.parsed = &giobackend.Parsed{Session: session}
	st.hist.Commit(nav.Entry{URL: base, Doc: 1}, -1)
	session.SetOnSameDocNavigate(func(ev scripting.SameDocNavigation) {
		st.offerSameDoc(sameDocReq{ev: ev, doc: 1})
	})
	session.Run([]scripting.Script{{Source: "location.hash = 'first'; location.hash = 'second';"}})
	if _, _, load := st.historyStep(-1); load || st.hist.Index() != 1 || st.displayURL != base+"#first" {
		t.Fatalf("back: load=%v, index=%d, URL=%q", load, st.hist.Index(), st.displayURL)
	}
	session.Run([]scripting.Script{{Source: "history.replaceState(null, '', '#replaced'); history.forward();"}})
	st.flushSameDoc()
	if st.hist.Index() != 2 || st.displayURL != base+"#second" {
		t.Fatalf("forward: index=%d, URL=%q", st.hist.Index(), st.displayURL)
	}
}
