//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Issue #835: an asynchronous network request whose completion will
// run a page job (fetch, XHR, a dynamic script, a dynamic stylesheet
// link, Cache.add) must keep the session Busy() until that job has
// run. Otherwise the settle wait can declare the page finished while
// the request is still in flight and snapshot a stale layout — on
// Wikipedia the late module load unpins the table of contents and
// changes the page height by thousands of points.

// blockingTransport holds every request until release is closed,
// then answers with the configured body. entered is closed when the
// first request arrives.
type blockingTransport struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	body    string
	hdr     http.Header
}

func newBlockingTransport(body string, hdr http.Header) *blockingTransport {
	return &blockingTransport{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		body:    body,
		hdr:     hdr,
	}
}

func (b *blockingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	b.once.Do(func() { close(b.entered) })
	select {
	case <-b.release:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	return makeResponse(req, 200, "200 OK", b.body, b.hdr), nil
}

func busySession(t *testing.T, tr http.RoundTripper) (*jswaniSession, *syncLog) {
	t.Helper()
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p id="out">x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(func() { s.close() })
	s.setHTTPClient(&http.Client{Transport: tr})
	return s, logs
}

// assertBusyInFlight waits for the request to reach the transport,
// then requires the session to report busy, releases the response,
// and requires the session to stop reporting busy once the
// completion job has run.
func assertBusyInFlight(t *testing.T, s *jswaniSession, tr *blockingTransport, done func() bool) {
	t.Helper()
	select {
	case <-tr.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("request never reached the transport")
	}
	if !s.busy() {
		t.Error("busy() = false while a network request is in flight, want true")
	}
	// The in-flight request is the only thing holding the session
	// busy (no job is running and no task is queued while the
	// transport is blocked), and the count must be exactly one: a
	// double begin or an early end would show up here.
	if n := s.pendingNet.Load(); n != 1 {
		t.Errorf("pendingNet = %d while a request is in flight, want 1", n)
	}
	close(tr.release)
	waitUntil(t, 2*time.Second, done)
	waitUntil(t, 2*time.Second, func() bool { return !s.busy() })
	if n := s.pendingNet.Load(); n != 0 {
		t.Errorf("pendingNet = %d after the request completed, want 0 (leak or underflow)", n)
	}
}

func TestFetchCloseInFlightReleasesNetworkCount(t *testing.T) {
	// Closing the session while a request is in flight makes the
	// completion submit fail; submitNetworkJob must release the
	// count on that path too, or pendingNet leaks positive (and a
	// double release would drive it negative).
	tr := newBlockingTransport("hello", http.Header{"Content-Type": {"text/plain"}})
	s, _ := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/api/hello").then(function(r) { return r.text(); });
	`}})
	select {
	case <-tr.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("request never reached the transport")
	}
	if n := s.pendingNet.Load(); n != 1 {
		t.Fatalf("pendingNet = %d while a request is in flight, want 1", n)
	}
	s.close()
	close(tr.release)
	waitUntil(t, 2*time.Second, func() bool { return s.pendingNet.Load() == 0 })
}

func TestFetchKeepsSessionBusyInFlight(t *testing.T) {
	tr := newBlockingTransport("hello", http.Header{"Content-Type": {"text/plain"}})
	s, logs := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/api/hello").then(function(r) { return r.text(); }).then(function(txt) {
			console.log("fetched", txt);
		});
	`}})
	assertBusyInFlight(t, s, tr, func() bool {
		return strings.Contains(logs.String(), "log: fetched hello")
	})
}

func TestXHRKeepsSessionBusyInFlight(t *testing.T) {
	tr := newBlockingTransport("hello", http.Header{"Content-Type": {"text/plain"}})
	s, logs := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		var xhr = new XMLHttpRequest();
		xhr.addEventListener("load", function() { console.log("xhr", xhr.responseText); });
		xhr.open("get", "/api/hello");
		xhr.send();
	`}})
	assertBusyInFlight(t, s, tr, func() bool {
		return strings.Contains(logs.String(), "log: xhr hello")
	})
}

func TestDynScriptKeepsSessionBusyInFlight(t *testing.T) {
	tr := newBlockingTransport(`console.log("dyn ran");`,
		http.Header{"Content-Type": {"text/javascript"}})
	s, logs := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		var sc = document.createElement("script");
		sc.src = "lib.js";
		document.head.appendChild(sc);
	`}})
	assertBusyInFlight(t, s, tr, func() bool {
		return strings.Contains(logs.String(), "log: dyn ran")
	})
}

func TestLinkKeepsSessionBusyInFlight(t *testing.T) {
	tr := newBlockingTransport("body{color:red}",
		http.Header{"Content-Type": {"text/css"}})
	s, logs := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function() { console.log("link loaded"); });
		document.head.appendChild(l);
	`}})
	assertBusyInFlight(t, s, tr, func() bool {
		return strings.Contains(logs.String(), "log: link loaded")
	})
}

func TestCacheAddKeepsSessionBusyInFlight(t *testing.T) {
	tr := newBlockingTransport("cached-body", http.Header{"Content-Type": {"text/plain"}})
	s, logs := busySession(t, tr)
	s.run([]Script{{Name: "inline", Source: `
		caches.open("v1").then(function(cache) {
			return cache.add("/api/data");
		}).then(function() {
			console.log("cache added");
		});
	`}})
	assertBusyInFlight(t, s, tr, func() bool {
		return strings.Contains(logs.String(), "log: cache added")
	})
}
