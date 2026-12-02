//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func newTestSessionURL(t *testing.T, rawURL, html string) *testSession {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	clk := newFakeClock()
	s := startSession(parseDoc(t, html), u, nil, logs.add, clk, 5*time.Second, defaultMemLimit)
	ts := &testSession{gojaSession: s, clk: clk, logs: logs, jobs: make(chan struct{}, 100)}
	s.setOnJobDone(func() { ts.jobs <- struct{}{} })
	t.Cleanup(s.close)
	return ts
}

func TestHistoryPushReplaceAndTraversal(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("init", history instanceof History, history.length, history.state, history.scrollRestoration);
		history.scrollRestoration = "manual";
		history.scrollRestoration = "invalid";
		console.log("sr", history.scrollRestoration);

		var obj = { page: 1 };
		history.pushState(obj, "", "/page1?a=1#top");
		obj.page = 999; // mutating original must not mutate stored state
		console.log("after-push1", history.length, history.state.page, location.pathname, location.search, location.hash, document.URL);

		history.pushState({ page: 2 }, "", "/page2");
		console.log("after-push2", history.length, history.state.page, location.pathname);

		history.replaceState({ page: 20 }, "", "/page2-replaced");
		console.log("after-replace", history.length, history.state.page, location.pathname);

		var popped = [];
		window.addEventListener("popstate", function(e) {
			popped.push(e.state ? e.state.page : null);
			console.log("pop", e.type, e.state ? e.state.page : null, location.pathname);
		});
		history.back();
		console.log("after-back-sync", history.state.page, location.pathname);
	`}})
	ts.waitJob(t) // initial run
	ts.waitJob(t) // popstate task

	ts.run([]Script{{Name: "inline", Source: `
		history.forward();
		console.log("after-fwd-sync", history.state.page, location.pathname);
	`}})
	ts.waitJob(t)
	ts.waitJob(t) // popstate task

	ts.run([]Script{{Name: "inline", Source: `
		history.go(-2);
		console.log("after-go-2", history.state, location.pathname);
		history.go(-99); // out of bounds: no-op
		console.log("after-oob", location.pathname);
	`}})
	ts.waitJob(t)
	ts.waitJob(t) // popstate task

	got := ts.logs.String()
	for _, want := range []string{
		"log: init true 1 null auto",
		"log: sr manual",
		"log: after-push1 2 1 /page1 ?a=1 #top https://example.com/page1?a=1#top",
		"log: after-push2 3 2 /page2",
		"log: after-replace 3 20 /page2-replaced",
		"log: after-back-sync 1 /page1",
		"log: pop popstate 1 /page1",
		"log: after-fwd-sync 20 /page2-replaced",
		"log: pop popstate 20 /page2-replaced",
		"log: after-go-2 null /start",
		"log: after-oob /start",
		"log: pop popstate null /start",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestHistoryCrossOriginRejected(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/a", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		try {
			history.pushState({}, "", "https://evil.example/b");
			console.log("unexpected-ok");
		} catch (e) {
			console.log("caught", e.name);
		}
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	if !strings.Contains(got, "log: caught SecurityError") {
		t.Fatalf("expected SecurityError, got:\n%s", got)
	}
}

func TestLocationHashChangeEvent(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/doc", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		window.addEventListener("hashchange", function(e) {
			console.log("hc", e.oldURL, "->", e.newURL);
		});
		location.hash = "#sec1";
		console.log("now", location.hash, location.href);
	`}})
	ts.waitJob(t)
	ts.waitJob(t)
	got := ts.logs.String()
	if !strings.Contains(got, "log: now #sec1 https://example.com/doc#sec1") {
		t.Fatalf("hash not updated:\n%s", got)
	}
	if !strings.Contains(got, "log: hc https://example.com/doc -> https://example.com/doc#sec1") {
		t.Fatalf("hashchange event missing:\n%s", got)
	}
}
