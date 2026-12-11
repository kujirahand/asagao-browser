//go:build asagao_js

package scripting

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

// localFetchSession is fetchSession with the page served from
// pageRawURL instead of https://example.com. The reqguard tests below
// fetch an httptest server on 127.0.0.1; since Issue #251 a public
// page may no longer do that, so the page itself is local (the
// requests are then same-origin, which the guard allows).
func localFetchSession(t *testing.T, client *http.Client, pageRawURL string) (*jswaniSession, *syncLog) {
	t.Helper()
	pageURL, err := url.Parse(pageRawURL)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", pageRawURL, err)
	}
	doc := parseDoc(t, `<p>x</p>`)
	logs := &syncLog{}
	s := startSession(doc, pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(func() { s.close() })
	s.setHTTPClient(client)
	return s, logs
}

func TestSessionConcurrentFetchCoalesced(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	s, logs := localFetchSession(t, reqguard.NewClient(), srv.URL+"/page.html")
	s.run([]Script{{Name: "inline", Source: `
		var u = "` + srv.URL + `/x";
		Promise.all([
			fetch(u).then(function(r) { return r.text(); }),
			fetch(u).then(function(r) { return r.text(); })
		]).then(function(b) { console.log("both", b[0], b[1]); });
	`}})
	waitUntil(t, 5*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: both ")
	})
	if got := logs.String(); got != "log: both hello hello" {
		t.Errorf("logs = %s", got)
	}
	if n := count.Load(); n != 1 {
		t.Errorf("server saw %d requests, want 1 (coalesced)", n)
	}
}

func TestSessionEventSource429Counted(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	s, _ := localFetchSession(t, reqguard.NewClient(), srv.URL+"/page.html")
	s.run([]Script{{Name: "inline", Source: `
		var es = new EventSource("` + srv.URL + `/events");
	`}})
	// Long enough for any reconnect attempt to fire if the cooldown
	// were not honoured.
	time.Sleep(2500 * time.Millisecond)
	if n := count.Load(); n != 1 {
		t.Errorf("server saw %d requests, want 1", n)
	}
}

func TestSessionFetchRetryLoopThrottled(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	s, _ := localFetchSession(t, reqguard.NewClient(), srv.URL+"/page.html")
	// fetch() resolves on HTTP errors, so the loop must continue from
	// then() as well as catch().
	s.run([]Script{{Name: "inline", Source: `
		function go() { fetch("` + srv.URL + `/spin").then(go).catch(go); }
		go();
	`}})
	time.Sleep(3500 * time.Millisecond)
	if n := count.Load(); n > 3 {
		t.Errorf("server saw %d requests in ~3.5s, want <= 3 (cooldown not applied)", n)
	}
	if count.Load() < 1 {
		t.Errorf("server saw no requests; the loop never ran")
	}
}
