//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
	if tb.urlEd.Text() != front {
		t.Fatalf("URL field = %q, want the front tab %q", tb.urlEd.Text(), front)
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
