//go:build asagao_js

package scripting

import (
	"net/http"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Issue #176: relative script URLs resolve against the document's
// <base href>, not the document URL.

func TestResolveBaseURL(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/dir/page.html",
		`<html><head><base href="https://example.com/app/"></head><body></body></html>`)
	var got string
	ts.sync(func() { got = ts.resolveBaseURL().String() })
	if got != "https://example.com/app/" {
		t.Errorf("resolveBaseURL = %q, want the base href", got)
	}
}

func TestResolveBaseURLRelativeAndDynamic(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/dir/page.html",
		`<html><head><base href="sub/"></head><body></body></html>`)
	var got string
	ts.sync(func() { got = ts.resolveBaseURL().String() })
	if got != "https://example.com/dir/sub/" {
		t.Errorf("relative base = %q, want resolved against the document URL", got)
	}
	// Editing the <base> takes effect for later resolutions, as
	// document.baseURI does.
	ts.sync(func() {
		root := ts.doc.Body
		for root.Parent != nil {
			root = root.Parent
		}
		n := findBaseEl(root)
		if n == nil {
			t.Fatal("no base element")
		}
		n.Attr["href"] = "https://example.com/other/"
		got = ts.resolveBaseURL().String()
	})
	if got != "https://example.com/other/" {
		t.Errorf("after edit = %q, want the new base", got)
	}
}

func TestResolveBaseURLIgnoresUnusableScheme(t *testing.T) {
	// A data: or javascript: <base href> can never be a document
	// base; resolution falls back to the document URL.
	for _, href := range []string{"data:text/plain,x", "javascript:alert(1)"} {
		ts := newTestSessionURL(t, "https://example.com/dir/page.html",
			`<html><head><base href="`+href+`"></head><body></body></html>`)
		var got string
		ts.sync(func() { got = ts.resolveBaseURL().String() })
		if got != "https://example.com/dir/page.html" {
			t.Errorf("base %q: resolveBaseURL = %q, want the document URL", href, got)
		}
	}
}

func TestResolveBaseURLNoBase(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/dir/page.html",
		`<html><body></body></html>`)
	var got string
	ts.sync(func() { got = ts.resolveBaseURL().String() })
	if got != "https://example.com/dir/page.html" {
		t.Errorf("no base = %q, want the document URL", got)
	}
}

func TestBaseURLXHRFetchAndRequest(t *testing.T) {
	var mu sync.Mutex
	var hits []string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		hits = append(hits, req.URL.String())
		mu.Unlock()
		return makeResponse(req, 200, "200 OK", "ok", http.Header{"Content-Type": {"text/plain"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	doc := parseDoc(t, `<html><head><base href="https://example.com/app/"></head><body></body></html>`)
	logs := &syncLog{}
	s := startSession(doc, pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	ts := &testSession{jswaniSession: s, clk: newFakeClock(), logs: logs, jobs: make(chan struct{}, 100)}
	s.setOnJobDone(func() { ts.jobs <- struct{}{} })

	ts.run([]Script{{Name: "inline", Source: `
		console.log("requrl", new Request("r.json").url);
		var x = new XMLHttpRequest();
		x.open("GET", "data.json", false);
		x.send();
		console.log("xhr", x.status);
		fetch("f.json").then(function() { console.log("fetched"); });
	`}})
	ts.waitJob(t)
	waitUntil(t, 3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(hits) >= 2
	})
	if !strings.Contains(logs.String(), "requrl https://example.com/app/r.json") {
		t.Errorf("Request URL did not resolve against base: %s", logs.String())
	}
	mu.Lock()
	defer mu.Unlock()
	want := map[string]bool{
		"https://example.com/app/data.json": false,
		"https://example.com/app/f.json":    false,
	}
	for _, h := range hits {
		if _, ok := want[h]; ok {
			want[h] = true
		} else {
			t.Errorf("unexpected request URL %q", h)
		}
	}
	for u, seen := range want {
		if !seen {
			t.Errorf("no request to %q (hits: %v)", u, hits)
		}
	}
}

func TestBaseURLHistoryPushState(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/dir/page.html",
		`<html><head><base href="https://example.com/app/"></head><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		history.pushState({}, "", "state.html");
		console.log("after", location.href);
	`}})
	ts.waitJob(t)
	if !strings.Contains(ts.logs.String(), "after https://example.com/app/state.html") {
		t.Errorf("pushState did not resolve against base: %s", ts.logs.String())
	}
}

func TestBaseURLHistoryCrossOriginBaseRejected(t *testing.T) {
	// Resolution runs against the base, but the same-origin check
	// stays against the document URL: a cross-origin base must not
	// let pushState move the document to another origin.
	ts := newTestSessionURL(t, "https://example.com/dir/page.html",
		`<html><head><base href="https://other.example/app/"></head><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		try {
			history.pushState({}, "", "state.html");
			console.log("pushed", location.href);
		} catch (e) {
			console.log("rejected", e.name);
		}
	`}})
	ts.waitJob(t)
	if !strings.Contains(ts.logs.String(), "rejected SecurityError") {
		t.Errorf("pushState via cross-origin base was not rejected: %s", ts.logs.String())
	}
}

func TestResolveHistoryURLSplit(t *testing.T) {
	doc, _ := url.Parse("https://example.com/dir/page.html")
	base, _ := url.Parse("https://example.com/app/")
	got, err := resolveHistoryURL(doc, base, "x.html")
	if err != nil || got.String() != "https://example.com/app/x.html" {
		t.Errorf("resolveHistoryURL = %v, %v", got, err)
	}
	other, _ := url.Parse("https://other.example/app/")
	if _, err := resolveHistoryURL(doc, other, "x.html"); err != errSecurityOrigin {
		t.Errorf("cross-origin base: err = %v, want errSecurityOrigin", err)
	}
}

func findBaseEl(n *dom.Node) *dom.Node {
	if n == nil {
		return nil
	}
	if n.Tag == "base" {
		return n
	}
	for _, c := range n.Children {
		if f := findBaseEl(c); f != nil {
			return f
		}
	}
	return nil
}
