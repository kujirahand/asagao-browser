//go:build asagao_js

package scripting

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeResponse(req *http.Request, status int, statusText, body string, hdrs http.Header) *http.Response {
	if hdrs == nil {
		hdrs = http.Header{}
	}
	return &http.Response{
		Status:     statusText,
		StatusCode: status,
		Header:     hdrs,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

// waitUntil polls cond until it holds, failing the test after timeout.
// The effective timeout has a floor of 10s: callers pass 2s as a nominal
// bound, but the completions they wait for are deterministic (in-memory
// fake transports), so the deadline is only a give-up bound — and 2s
// proved too tight on loaded CI runners (Issue #871, where
// TestFetchCORSPreflight timed out at exactly 2s and passed on rerun).
func waitUntil(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	if timeout < 10*time.Second {
		timeout = 10 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}

func TestXHRAsyncGetAndDOMUpdate(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != "GET" || req.URL.String() != "https://example.com/api/hello" {
				t.Errorf("unexpected request: %s %s", req.Method, req.URL.String())
			}
			if got := req.Header.Get("User-Agent"); got != DefaultUserAgent {
				t.Errorf("User-Agent = %q, want %q", got, DefaultUserAgent)
			}
			hdr := http.Header{
				"Content-Type": {"text/plain"},
				"X-Custom":     {"ok"},
				"Set-Cookie":   {"sid=hidden"},
			}
			return makeResponse(req, 200, "200 OK", "hello world", hdr), nil
		}),
	}

	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	doc := parseDoc(t, `<p id="out">before</p>`)
	logs := &syncLog{}
	s := startSession(doc, pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)

	var doneCount atomic.Int32
	s.setOnJobDone(func() { doneCount.Add(1) })

	s.run([]Script{{Name: "inline", Source: `
		var states = [];
		var xhr = new XMLHttpRequest();
		console.log(xhr instanceof XMLHttpRequest, XMLHttpRequest.DONE, xhr.DONE, xhr.readyState);
		xhr.onreadystatechange = function() {
			states.push(xhr.readyState);
		};
		xhr.addEventListener("load", function(e) {
			document.getElementById("out").textContent = e.target.responseText;
			console.log("load", xhr.status, xhr.statusText, xhr.responseURL,
				xhr.getResponseHeader("X-Custom"), xhr.getResponseHeader("Set-Cookie"),
				states.join(","));
		});
		xhr.open("get", "/api/hello");
		xhr.send();
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: load ")
	})

	want := strings.Join([]string{
		"log: true 4 4 0",
		"log: load 200 OK https://example.com/api/hello ok null 1,2,3,4",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
	var text string
	s.sync(func() { text = textContent(byID(doc, "out")) })
	if text != "hello world" {
		t.Errorf("DOM text = %q, want %q", text, "hello world")
	}
	if doneCount.Load() < 2 {
		t.Errorf("onJobDone called %d times, want >= 2", doneCount.Load())
	}
}

func TestXHRPostJSONAndHeaders(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(req.Body)
			if req.Method != "POST" || string(body) != `{"a":1}` {
				t.Errorf("got %s %q", req.Method, string(body))
			}
			if got := req.Header.Get("X-Token"); got != "abc, def" {
				t.Errorf("X-Token = %q, want %q", got, "abc, def")
			}
			if got := req.Header.Get("Host"); got != "" {
				t.Errorf("forbidden Host header leaked: %q", got)
			}
			return makeResponse(req, 201, "201 Created", `{"ok":true,"n":42}`, http.Header{
				"Content-Type": {"application/json"},
			}), nil
		}),
	}

	pageURL, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)

	s.run([]Script{{Name: "inline", Source: `
		var xhr = new XMLHttpRequest();
		xhr.open("POST", "https://example.com/submit");
		xhr.responseType = "json";
		xhr.setRequestHeader("Content-Type", "application/json");
		xhr.setRequestHeader("X-Token", "abc");
		xhr.setRequestHeader("X-Token", "def");
		xhr.setRequestHeader("Host", "evil.example");
		xhr.onload = function() {
			console.log(xhr.status, xhr.response.ok, xhr.response.n, xhr.getAllResponseHeaders().trim());
		};
		xhr.send('{"a":1}');
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		return logs.String() != ""
	})
	if got, want := logs.String(), "log: 201 true 42 content-type: application/json"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

func TestXHRSyncRequest(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return makeResponse(req, 200, "200 OK", "sync-ok", nil), nil
		}),
	}

	pageURL, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)

	s.run([]Script{{Name: "inline", Source: `
		var xhr = new XMLHttpRequest();
		xhr.open("GET", "/sync", false);
		xhr.send();
		console.log(xhr.readyState, xhr.status, xhr.responseText);
	`}})

	if got, want := logs.String(), "log: 4 200 sync-ok"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

// TestXHRFromSetTimeout mirrors Issue #71 ("JS error: setTimeout: ReferenceError: XMLHttpRequest is not defined").
func TestXHRFromSetTimeout(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return makeResponse(req, 200, "200 OK", "from-timer", nil), nil
		}),
	}

	clk := newFakeClock()
	pageURL, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, clk, 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)

	s.run([]Script{{Name: "inline", Source: `
		setTimeout(function() {
			var xhr = new XMLHttpRequest();
			xhr.open("GET", "/ping");
			xhr.onload = function() { console.log(xhr.responseText); };
			xhr.send();
		}, 10);
	`}})

	clk.Advance(10 * time.Millisecond)
	waitUntil(t, 2*time.Second, func() bool {
		return logs.String() == "log: from-timer"
	})
}

func TestXHRAbortAndTimeout(t *testing.T) {
	started := make(chan struct{}, 2)
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			started <- struct{}{}
			<-req.Context().Done()
			return nil, req.Context().Err()
		}),
	}

	pageURL, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)

	s.run([]Script{{Name: "inline", Source: `
		var a = new XMLHttpRequest();
		a.onabort = function() { console.log("aborted", a.readyState); };
		a.open("GET", "/slow-abort");
		a.send();
		a.abort();
		console.log("after-abort", a.readyState);

		var b = new XMLHttpRequest();
		b.timeout = 30;
		b.ontimeout = function() { console.log("timed-out", b.readyState); };
		b.open("GET", "/slow-timeout");
		b.send();
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: timed-out 4")
	})

	want := strings.Join([]string{
		"log: aborted 4",
		"log: after-abort 0",
		"log: timed-out 4",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestXHRCloseCancelsInFlight(t *testing.T) {
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			started <- struct{}{}
			<-req.Context().Done()
			canceled <- struct{}{}
			return nil, req.Context().Err()
		}),
	}

	pageURL, _ := url.Parse("https://example.com/")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	s.setHTTPClient(client)

	s.run([]Script{{Name: "inline", Source: `
		var xhr = new XMLHttpRequest();
		xhr.open("GET", "/hang");
		xhr.onloadend = function() { console.log("should-not-run"); };
		xhr.send();
	`}})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not start")
	}
	s.close()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("closing session did not cancel in-flight XHR")
	}
	if got := logs.String(); got != "" {
		t.Errorf("unexpected logs after close: %q", got)
	}
}

func TestXHRRejectsNonHTTPScheme(t *testing.T) {
	pageURL, _ := url.Parse("file:///tmp/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "inline", Source: `
		try {
			var xhr = new XMLHttpRequest();
			xhr.open("GET", "secret.txt");
			console.log("unexpected-open");
		} catch (e) {
			console.log("caught", String(e).indexOf("unsupported XMLHttpRequest scheme") >= 0);
		}
	`}})

	if got, want := logs.String(), "log: caught true"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

// TestXHRCustomUserAgent checks that an XHR sent by a session with a
// host-configured User-Agent (Issue #393) carries that value, matching
// what navigator.userAgent reports.
func TestXHRCustomUserAgent(t *testing.T) {
	const custom = "CustomBrowser/1.0"
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if got := req.Header.Get("User-Agent"); got != custom {
				t.Errorf("User-Agent = %q, want %q", got, custom)
			}
			return makeResponse(req, 200, "200 OK", "ok", http.Header{"Content-Type": {"text/plain"}}), nil
		}),
	}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.setUserAgent(custom)
	s.run([]Script{{Name: "inline", Source: `
		var xhr = new XMLHttpRequest();
		xhr.addEventListener("load", function(e) { console.log("loaded", navigator.userAgent); });
		xhr.open("get", "/api");
		xhr.send();
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: loaded "+custom)
	})
}
