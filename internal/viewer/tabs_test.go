//go:build browser

package viewer

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
)

func newTestTabs(n int) (*tabSet, []*browserState) {
	ts := &tabSet{}
	var all []*browserState
	for i := 0; i < n; i++ {
		t := newTabState(newToolbar())
		all = append(all, t)
		ts.tabs = append(ts.tabs, t)
	}
	ts.markActive()
	return ts, all
}

func TestTabSetAddInsertsAfterFront(t *testing.T) {
	ts, all := newTestTabs(3)
	ts.activate(1)
	nt := newTabState(nil)
	if i := ts.add(nt); i != 2 {
		t.Fatalf("add index = %d, want 2", i)
	}
	if ts.cur() != all[1] {
		t.Fatalf("front tab changed by add")
	}
	if ts.tabs[2] != nt || ts.tabs[3] != all[2] {
		t.Fatalf("new tab not inserted right after the front tab")
	}
	if nt.active || !all[1].active {
		t.Fatalf("active flags: new=%v front=%v", nt.active, all[1].active)
	}
}

func TestTabSetRemove(t *testing.T) {
	ts, all := newTestTabs(4)
	ts.activate(2)
	// A tab left of the front one: the front tab stays in front.
	ts.remove(0)
	if ts.cur() != all[2] || ts.active != 1 {
		t.Fatalf("after removing left tab: active=%d", ts.active)
	}
	// The front tab: its right neighbor comes to the front.
	ts.remove(1)
	if ts.cur() != all[3] {
		t.Fatalf("after removing front tab: want right neighbor in front")
	}
	// The front tab at the end: its left neighbor comes to the front.
	ts.remove(1)
	if ts.cur() != all[1] || !all[1].active {
		t.Fatalf("after removing last front tab: want left neighbor in front")
	}
	ts.remove(0)
	if len(ts.tabs) != 0 {
		t.Fatalf("tabs left: %d", len(ts.tabs))
	}
	if ts.remove(0) != nil {
		t.Fatalf("remove on an empty set returned a tab")
	}
}

func TestTabSetCycleAndShortcut(t *testing.T) {
	ts, _ := newTestTabs(3)
	if got := ts.cycleIndex(-1); got != 2 {
		t.Fatalf("cycleIndex(-1) from 0 = %d, want 2", got)
	}
	ts.activate(2)
	if got := ts.cycleIndex(1); got != 0 {
		t.Fatalf("cycleIndex(1) from 2 = %d, want 0", got)
	}
	if got := ts.shortcutIndex(9); got != 2 {
		t.Fatalf("shortcutIndex(9) = %d, want the last tab 2", got)
	}
	if got := ts.shortcutIndex(1); got != 0 {
		t.Fatalf("shortcutIndex(1) = %d, want 0", got)
	}
}

func TestTabWidth(t *testing.T) {
	if got := tabWidth(1000, 2, 220); got != 220 {
		t.Fatalf("few tabs: width %d, want the maximum 220", got)
	}
	if got := tabWidth(1000, 10, 220); got != 100 {
		t.Fatalf("many tabs: width %d, want 100", got)
	}
	if got := tabWidth(1000, 0, 220); got != 0 {
		t.Fatalf("no tabs: width %d, want 0", got)
	}
}

func TestBlankPage(t *testing.T) {
	lp := loadLocation(blankPageLoc, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	t.Cleanup(func() { discardLoad(lp) })
	if lp.loc != blankPageLoc {
		t.Fatalf("loc = %q, want %q", lp.loc, blankPageLoc)
	}
	if lp.doc == nil || len(lp.doc.Pages) == 0 {
		t.Fatalf("about:blank has no laid-out page")
	}
	if loc, ok := normalizeLocation(" about:blank "); !ok || loc != blankPageLoc {
		t.Fatalf("normalizeLocation(about:blank) = %q, %v", loc, ok)
	}
}

// The URL field shows the front tab only; a blank page shows an empty field.
func TestSyncURLBarOnlyForFrontTab(t *testing.T) {
	ts, all := newTestTabs(2)
	tb := newToolbar()
	for _, x := range all {
		x.toolbar = tb
	}
	all[0].displayURL = "https://example.com/front"
	all[1].displayURL = "https://example.com/back"
	all[1].syncURLBar()
	if tb.urlEd.Text() != "" {
		t.Fatalf("background tab wrote the URL field: %q", tb.urlEd.Text())
	}
	all[0].syncURLBar()
	if tb.urlEd.Text() != "https://example.com/front" {
		t.Fatalf("URL field = %q", tb.urlEd.Text())
	}
	ts.activate(1)
	all[1].displayURL = blankPageLoc
	all[1].syncURLBar()
	if tb.urlEd.Text() != "" {
		t.Fatalf("blank page URL field = %q, want empty", tb.urlEd.Text())
	}
}

// A background tab's load lands in that tab, not in the front one.
func TestBackgroundTabLoad(t *testing.T) {
	dir := t.TempDir()
	front := filepath.Join(dir, "front.html")
	back := filepath.Join(dir, "back.html")
	for _, f := range []struct{ path, title string }{{front, "Front"}, {back, "Back"}} {
		if err := os.WriteFile(f.path, []byte("<!doctype html><title>"+f.title+"</title><p>x</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tb := newToolbar()
	ts := &tabSet{}
	ft := newTabState(tb)
	ts.add(ft)
	ft.apply(loadLocation(front, "", -1))
	bt := newTabState(tb)
	ts.add(bt)
	t.Cleanup(func() {
		ft.closeNow()
		bt.closeNow()
	})
	bt.navigate(back, "", -1)
	deadline := time.Now().Add(10 * time.Second)
	for !bt.pollNavigation() {
		if time.Now().After(deadline) {
			t.Fatal("background load did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := pageTitle(bt.page); got != "Back" {
		t.Fatalf("background tab title = %q, want Back", got)
	}
	if got := pageTitle(ft.page); got != "Front" {
		t.Fatalf("front tab title = %q, want Front", got)
	}
	// The front tab is a local file, so the bar shows its file://
	// URL form, not the raw path (Issue #406).
	if want := historyFileURL(front, ""); tb.urlEd.Text() != want {
		t.Fatalf("URL field = %q, want the front tab %q", tb.urlEd.Text(), want)
	}
	if bt.hist.Len() != 1 || ft.hist.Len() != 1 {
		t.Fatalf("history lengths: front=%d back=%d, want 1 each", ft.hist.Len(), bt.hist.Len())
	}
}

// Closing a tab while its load is in flight discards the late result.
func TestCloseTabWhileLoading(t *testing.T) {
	bt := newTabState(newToolbar())
	bt.loading = true
	bt.close()
	cleaned := make(chan struct{})
	bt.navCh <- loadedPage{cleanup: func() { close(cleaned) }}
	select {
	case <-cleaned:
	case <-time.After(5 * time.Second):
		t.Fatal("late load result was not cleaned up")
	}
}

// A tab without a page yet (loading, or its first load failed) shows its
// state in the page area instead of dereferencing a nil document.
func TestTabWithoutPage(t *testing.T) {
	st := newTabState(newToolbar())
	st.loading = true
	if got := tabStatusText(st); got != uiText.Loading {
		t.Fatalf("loading status = %q", got)
	}
	st.loading = false
	st.loadErr = errors.New("boom")
	if got := tabStatusText(st); !strings.Contains(got, uiText.LoadFailed) || !strings.Contains(got, "boom") {
		t.Fatalf("error status = %q", got)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 300))}
	layoutTabStatus(gtx, text.NewShaper(), st, image.Rect(8, 84, 392, 292))
	if tabTitle(st) != uiText.LoadFailed {
		t.Fatalf("tab title of a tab whose load failed = %q", tabTitle(st))
	}
}

// A failed load that arrives on the tab's channel is kept as loadErr, so
// the page area and the tab title can show why the tab has no page.
func TestFailedLoadSetsLoadErr(t *testing.T) {
	st := newTabState(newToolbar())
	st.loading = true
	st.navCh <- loadedPage{err: errors.New("boom")}
	if st.pollNavigation() {
		t.Fatal("pollNavigation reported a page for a failed load")
	}
	if st.loading {
		t.Fatal("tab still loading after a failed load")
	}
	if st.loadErr == nil || !strings.Contains(st.loadErr.Error(), "boom") {
		t.Fatalf("loadErr = %v", st.loadErr)
	}
	if got := tabStatusText(st); !strings.Contains(got, "boom") {
		t.Fatalf("status after failed load = %q", got)
	}
}

// A user navigation requested while a load is in flight is queued,
// not dropped (Issue #727): the latest one wins, and it starts as
// soon as the in-flight load has been applied.
func TestUserNavQueuedWhileLoading(t *testing.T) {
	dir := t.TempDir()
	write := func(name, title string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("<!doctype html><title>"+title+"</title><p>x</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := write("first.html", "First")
	second := write("second.html", "Second")
	third := write("third.html", "Third")
	st := newTabState(newToolbar())
	t.Cleanup(st.closeNow)
	st.navigate(first, "", -1)
	if !st.loading {
		t.Fatal("first navigation did not start a load")
	}
	st.navigate(second, "", -1)
	st.navigate(third, "", -1)
	if st.userNavReq == nil || st.userNavReq.loc != third {
		t.Fatalf("queued navigation = %+v, want the latest (%q)", st.userNavReq, third)
	}
	// Poll until the queued navigation has landed: the first page is
	// applied, the queued (third) load starts and is applied, and
	// the superseded second page never appears.
	deadline := time.Now().Add(10 * time.Second)
	for pageTitle(st.page) != "Third" {
		st.pollNavigation()
		if time.Now().After(deadline) {
			t.Fatalf("queued navigation did not land; title = %q loading = %v queued = %+v", pageTitle(st.page), st.loading, st.userNavReq)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st.userNavReq != nil {
		t.Fatalf("queue not cleared after running: %+v", st.userNavReq)
	}
	if st.loading {
		t.Fatal("still loading after the queued navigation landed")
	}
	// History holds the first and third pages, not the superseded one.
	entries := st.hist.Entries()
	if len(entries) != 2 || !strings.Contains(entries[0].URL, "first.html") || !strings.Contains(entries[1].URL, "third.html") {
		t.Fatalf("history = %+v, want [first.html third.html]", entries)
	}
}

// A navigation queued during a load that then fails still runs
// after the failure is applied (Issue #727).
func TestUserNavQueuedAfterFailedLoad(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.html")
	if err := os.WriteFile(good, []byte("<!doctype html><title>Good</title><p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := newTabState(newToolbar())
	t.Cleanup(st.closeNow)
	st.loading = true
	st.navigate(good, "", -1)
	if st.userNavReq == nil {
		t.Fatal("navigation during a load was not queued")
	}
	st.navCh <- loadedPage{err: errors.New("boom")}
	if st.pollNavigation() {
		t.Fatal("pollNavigation reported a page for a failed load")
	}
	if !st.loading {
		t.Fatal("queued navigation did not start after the failed load")
	}
	deadline := time.Now().Add(10 * time.Second)
	for pageTitle(st.page) != "Good" {
		st.pollNavigation()
		if time.Now().After(deadline) {
			t.Fatal("queued navigation did not land after the failed load")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Each tab has its own sessionStorage; localStorage is shared.
func TestTabsHaveOwnSessionStorage(t *testing.T) {
	a, b := newTabState(nil), newTabState(nil)
	if a.storage == nil || a.storage == b.storage {
		t.Fatal("tabs share one storage scope")
	}
	if err := a.storage.Session("http://127.0.0.1").Set("k", "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.storage.Session("http://127.0.0.1").Get("k"); ok {
		t.Fatal("sessionStorage leaked to another tab")
	}
	if a.storage.Local("http://127.0.0.1") != b.storage.Local("http://127.0.0.1") {
		t.Fatal("localStorage not shared between tabs")
	}
}

func TestShowTabClose(t *testing.T) {
	if showTabClose(21, 22, 64, false) || showTabClose(21, 22, 64, true) {
		t.Fatal("close button shown on a tab narrower than the button")
	}
	if !showTabClose(40, 22, 64, true) || showTabClose(40, 22, 64, false) {
		t.Fatal("only the front tab keeps its button on a 40px tab")
	}
	if !showTabClose(100, 22, 64, false) {
		t.Fatal("wide tab lost its close button")
	}
}

// With many tabs in a narrow window, a click on a tab activates that
// tab and never closes its neighbor.
func TestNarrowTabBarClicksStayInTab(t *testing.T) {
	ts, _ := newTestTabs(13)
	sh := text.NewShaper()
	var router input.Router
	frame := func() []tabIntent {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(320, 200)), Source: router.Source()}
		out := ts.poll(gtx)
		ts.layout(gtx, sh)
		router.Frame(gtx.Ops)
		return out
	}
	frame()
	w := tabWidth(320-tabPlusWidthDp-6, 13, tabMaxWidthDp)
	for i := 0; i < 13; i++ {
		// The right edge of tab i, where the next tab's close button
		// used to spill over.
		x := float32(6 + (i+1)*w - 2)
		router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 18)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 18)},
		)
		for _, it := range frame() {
			if it.kind == tabIntentClose {
				t.Fatalf("click on tab %d closed tab %d", i, it.index)
			}
			if it.kind == tabIntentActivate && it.index != i {
				t.Fatalf("click on tab %d activated tab %d", i, it.index)
			}
		}
	}
}
