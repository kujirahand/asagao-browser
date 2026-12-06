//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

type navReq struct {
	url     string
	replace bool
	reload  bool
}

// hookNav registers a navigation hook on ts and returns the channel that
// receives each request.
func hookNav(ts *testSession) chan navReq {
	ch := make(chan navReq, 16)
	ts.setOnNavigate(func(u string, replace, reload bool) { ch <- navReq{u, replace, reload} })
	return ch
}

func wantNav(t *testing.T, ch chan navReq, url string, replace, reload bool) {
	t.Helper()
	want := navReq{url, replace, reload}
	select {
	case got := <-ch:
		if got != want {
			t.Errorf("navigation = %+v, want %+v", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for navigation %+v", want)
	}
}

func wantNoNav(t *testing.T, ch chan navReq) {
	t.Helper()
	select {
	case got := <-ch:
		t.Errorf("unexpected navigation %+v", got)
	default:
	}
}

func TestLocationAssignReplaceHrefNavigation(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		location.assign("/next");
		location.replace("https://example.com/other");
		location.href = "/third";
		window.location = "/fourth";
	`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://example.com/next", false, false)
	wantNav(t, ch, "https://example.com/other", true, false)
	wantNav(t, ch, "https://example.com/third", false, false)
	wantNav(t, ch, "https://example.com/fourth", false, false)
}

func TestLocationNavigationPendingUntilRegistered(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `location.replace("/later");`}})
	ts.waitJob(t)
	ch := hookNav(ts)
	wantNav(t, ch, "https://example.com/later", true, false)
}

func TestLocationFragmentNavigationStaysInSession(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		window.addEventListener("hashchange", function(e) {
			console.log("hashchange", e.newURL);
		});
		location.assign("#sec");
		console.log("after-assign", history.length, location.hash);
	`}})
	ts.waitJob(t) // initial run
	ts.waitJob(t) // hashchange task
	ts.run([]Script{{Name: "inline", Source: `
		location.replace("#other");
		console.log("after-replace", history.length, location.hash);
	`}})
	ts.waitJob(t)
	ts.waitJob(t)
	wantNoNav(t, ch)
	logs := ts.logs.String()
	for _, want := range []string{
		"log: after-assign 2 #sec",
		"log: hashchange https://example.com/start#sec",
		"log: after-replace 2 #other",
		"log: hashchange https://example.com/start#other",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs missing %q: %s", want, logs)
		}
	}
}

func TestLocationNavigationRejectsUnsupportedSchemes(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
		location.assign("javascript:alert(1)");
		location.assign("mailto:a@example.com");
	`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
	if !strings.Contains(ts.logs.String(), "warn:") {
		t.Errorf("want a warning, logs: %s", ts.logs.String())
	}
}

func TestLocationReloadRequestsNavigation(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start?q=1", `<html><body></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `location.reload();`}})
	ts.waitJob(t)
	wantNav(t, ch, "https://example.com/start?q=1", true, true)
}

func TestLocationReloadPendingDeliveredWithReloadFlag(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start?q=1", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `location.reload();`}})
	ts.waitJob(t)
	ch := hookNav(ts)
	wantNav(t, ch, "https://example.com/start?q=1", true, true)
}

func TestLocationNavigationFileSchemeGate(t *testing.T) {
	// A web page must not navigate to a local file.
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `location.assign("file:///etc/passwd");`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
	if !strings.Contains(ts.logs.String(), "warn: location: navigation to file:") {
		t.Errorf("expected a file: navigation warning in:\n%s", ts.logs.String())
	}

	// A file page may navigate to another file.
	ts2 := newTestSessionURL(t, "file:///tmp/navtest/a.html", `<html><body></body></html>`)
	ch2 := hookNav(ts2)
	ts2.run([]Script{{Name: "inline", Source: `location.assign("b.html");`}})
	ts2.waitJob(t)
	wantNav(t, ch2, "file:///tmp/navtest/b.html", false, false)
}

func TestLocationNavigationLastPendingWins(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	// No hook registered yet: both requests are made before the host
	// registers its handler, so only the last one is delivered.
	ts.run([]Script{{Name: "inline", Source: `
		location.replace("/first");
		location.replace("/second");
	`}})
	ts.waitJob(t)
	ch := hookNav(ts)
	wantNav(t, ch, "https://example.com/second", true, false)
	wantNoNav(t, ch)
}
