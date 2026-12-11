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
	ts := &testSession{jswaniSession: s, clk: clk, logs: logs, jobs: make(chan struct{}, 100)}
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

func TestLocationHashPushesHistoryEntry(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/doc", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		history.pushState({ page: 7 }, "", "/doc");
		console.log("before-hash", history.length);
		location.hash = "#sec1";
		console.log("after-hash", history.length, location.hash, history.state.page);
	`}})
	ts.waitJob(t) // initial run
	ts.waitJob(t) // hashchange task
	ts.run([]Script{{Name: "inline", Source: `
		history.back();
		console.log("after-back", location.hash === "" ? "(empty)" : location.hash, history.state.page);
	`}})
	ts.waitJob(t) // run
	ts.waitJob(t) // popstate task
	got := ts.logs.String()
	for _, want := range []string{
		"log: before-hash 2",
		"log: after-hash 3 #sec1 7",
		"log: after-back (empty) 7",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHistoryStateIsolationAndCloneErrors(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/doc", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		history.pushState({ page: 1, nested: { x: 1 } }, "", "/a");
		var st = history.state;
		st.page = 99;
		st.nested.x = 99;
		console.log("isolated", history.state.page, history.state.nested.x);
		var cyc = {};
		cyc.self = cyc;
		try {
			history.pushState(cyc, "", "/b");
			console.log("cyclic accepted");
		} catch (e) {
			console.log("cyclic", e.name);
		}
		try {
			history.pushState({ fn: function() {} }, "", "/c");
			console.log("fn accepted");
		} catch (e) {
			console.log("fn", e.name);
		}
		console.log("length", history.length);
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: isolated 1 1",
		"log: cyclic DataCloneError",
		"log: fn DataCloneError",
		"log: length 2",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
