//go:build asagao_js

package scripting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

func TestSessionConcurrentFetchCoalesced(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		time.Sleep(300 * time.Millisecond)
		// The page origin is example.com, so the fetch is cross-origin
		// and needs a CORS opt-in to be readable (Issue #118).
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	s, logs := fetchSession(t, reqguard.NewClient(), `<p>x</p>`)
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
		// CORS opt-in so the 429 path (not a CORS failure, which is
		// fatal for EventSource) is what stops the reconnects.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	s, _ := fetchSession(t, reqguard.NewClient(), `<p>x</p>`)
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

	s, _ := fetchSession(t, reqguard.NewClient(), `<p>x</p>`)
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
