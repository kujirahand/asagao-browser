//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// hookSameDoc registers a same-document navigation hook on ts and returns
// the channel that receives each event.
func hookSameDoc(ts *testSession) chan SameDocNavigation {
	ch := make(chan SameDocNavigation, 16)
	ts.setOnSameDocNavigate(func(ev SameDocNavigation) { ch <- ev })
	return ch
}

func wantSameDoc(t *testing.T, ch chan SameDocNavigation, want SameDocNavigation) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Errorf("same-doc navigation = %+v, want %+v", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for same-doc navigation %+v", want)
	}
}

func wantNoSameDoc(t *testing.T, ch chan SameDocNavigation) {
	t.Helper()
	select {
	case got := <-ch:
		t.Errorf("unexpected same-doc navigation %+v", got)
	default:
	}
}

func TestSameDocPushReplaceAndHashNotify(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookSameDoc(ts)
	ts.run([]Script{{Name: "inline", Source: `
		history.pushState({n:1}, "", "/pushed");
		history.replaceState({n:2}, "", "/replaced");
		location.hash = "frag";
		location.assign("#other");
		location.replace("#swapped");
	`}})
	ts.waitJob(t)
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/pushed"})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/replaced", Replace: true})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/replaced#frag"})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/replaced#other"})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/replaced#swapped", Replace: true})
	wantNoSameDoc(t, ch)
}

func TestSameDocPendingDeliveredOnRegister(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		history.pushState(null, "", "/one");
		history.pushState(null, "", "/two");
	`}})
	ts.waitJob(t)
	ch := hookSameDoc(ts)
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/one"})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/two"})
	wantNoSameDoc(t, ch)
}

func TestSameDocTraverseNotifyAndHostTraverse(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookSameDoc(ts)
	ts.run([]Script{{Name: "inline", Source: `
		window.addEventListener("popstate", function() { console.log("pop:" + location.pathname); });
		history.pushState(null, "", "/a");
		history.pushState(null, "", "/b");
	`}})
	ts.waitJob(t)
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/a"})
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/b"})

	// JS-driven traversal notifies the host with the delta.
	ts.run([]Script{{Name: "inline", Source: `history.back();`}})
	ts.waitJob(t) // the traversal job
	wantSameDoc(t, ch, SameDocNavigation{URL: "https://example.com/a", Delta: -1})
	ts.waitJob(t) // the popstate task
	if got := ts.logs.String(); !strings.Contains(got, "pop:/a") {
		t.Errorf("logs = %q, want popstate for /a", got)
	}

	// Host-driven traversal moves the session without notifying.
	if !ts.traverseHistory(1) {
		t.Fatal("traverseHistory(1) = false, want true")
	}
	wantNoSameDoc(t, ch)
	ts.waitJob(t) // the traverse job itself
	ts.waitJob(t) // the popstate task
	if got := ts.logs.String(); !strings.Contains(got, "pop:/b") {
		t.Errorf("logs = %q, want popstate for /b", got)
	}
	if got := ts.curURL.String(); got != "https://example.com/b" {
		t.Errorf("curURL = %q, want https://example.com/b", got)
	}

	// Out of range in both directions.
	if ts.traverseHistory(1) {
		t.Error("traverseHistory(1) past the end = true, want false")
	}
	if ts.traverseHistory(-5) {
		t.Error("traverseHistory(-5) = true, want false")
	}
}
