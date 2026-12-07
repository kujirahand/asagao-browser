//go:build asagao_js

package scripting

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEventSourceStreaming(t *testing.T) {
	pr, pw := io.Pipe()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("Accept = %q, want text/event-stream", req.Header.Get("Accept"))
		}
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       pr,
			Request:    req,
		}, nil
	})}

	go func() {
		_, _ = pw.Write([]byte(": keep-alive comment\n"))
		_, _ = pw.Write([]byte("id: 1\ndata: hello\ndata: world\n\n"))
		_, _ = pw.Write([]byte("event: ping\nid: 2\ndata: pong\n\n"))
		_ = pw.Close()
	}()

	s, logs := fetchSession(t, client, `<html><body></body></html>`)
	s.run([]Script{{Name: "inline", Source: `
		var es = new EventSource("/events");
		console.log("inst", es instanceof EventSource, EventSource.OPEN);
		es.onopen = function() {
			console.log("open", es.readyState);
		};
		es.onmessage = function(e) {
			console.log("msg", e.lastEventId, JSON.stringify(e.data), e.origin);
		};
		es.addEventListener("ping", function(e) {
			console.log("custom", e.type, e.lastEventId, e.data);
			es.close();
			console.log("closed", es.readyState);
		});
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: closed 2")
	})

	got := logs.String()
	for _, want := range []string{
		"log: inst true 1",
		"log: open 1",
		`log: msg 1 "hello\nworld" https://example.com`,
		"log: custom ping 2 pong",
		"log: closed 2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestEventSourceCrossOriginConnects(t *testing.T) {
	// Cross-origin streams connect when the server opts in via CORS
	// (Issue #118); the no-ACAO case is covered by the CORS tests.
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header: http.Header{
				"Content-Type":                {"text/event-stream"},
				"Access-Control-Allow-Origin": {"https://example.com"},
			},
			Body:    io.NopCloser(strings.NewReader("data: from-other\n\n")),
			Request: req,
		}, nil
	})}
	s, logs := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("https://other.example/events");
		es.onmessage = (e) => { console.log("msg", e.data, e.origin); es.close(); };
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: msg from-other https://other.example")
	})
}

func TestEventSourceReconnectsWithLastEventID(t *testing.T) {
	var attempts int
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			if got := req.Header.Get("Last-Event-ID"); got != "" {
				t.Errorf("first attempt Last-Event-ID = %q, want empty", got)
			}
			return &http.Response{
				StatusCode: 200,
				Status:     "200 OK",
				Header:     http.Header{"Content-Type": {"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader("retry: 100\nid: 41\ndata: first\n\n")),
				Request:    req,
			}, nil
		}
		if got := req.Header.Get("Last-Event-ID"); got != "41" {
			t.Errorf("reconnect Last-Event-ID = %q, want 41", got)
		}
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("id: 42\ndata: second\n\n")),
			Request:    req,
		}, nil
	})}
	s, logs := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("/events");
		es.onerror = () => console.log("err", es.readyState);
		es.onmessage = (e) => {
			console.log("msg", e.lastEventId, e.data);
			if (e.data === "second") es.close();
		};
	`}})
	waitUntil(t, 3*time.Second, func() bool {
		got := logs.String()
		return strings.Contains(got, "log: msg 41 first") &&
			strings.Contains(got, "log: err 0") &&
			strings.Contains(got, "log: msg 42 second")
	})
}

func TestEventSource429UsesRetryAfter(t *testing.T) {
	// The default reconnect delay is 3s and the response sets no retry:
	// field, so a second request within 2.5s can only come from the
	// Retry-After: 1 header.
	reqs := make(chan time.Time, 8)
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		reqs <- time.Now()
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Status:     "429 Too Many Requests",
			Header:     http.Header{"Retry-After": {"1"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})}
	s, _ := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("/events");
		es.onerror = () => {};
	`}})

	var first time.Time
	select {
	case first = <-reqs:
	case <-time.After(2 * time.Second):
		t.Fatal("no first request")
	}
	select {
	case second := <-reqs:
		if d := second.Sub(first); d < 900*time.Millisecond {
			t.Errorf("second request after %v, want about the 1s Retry-After", d)
		}
	case <-time.After(2500 * time.Millisecond):
		t.Fatal("no second request within 2.5s: Retry-After was not used as the reconnect delay")
	}
}

func TestEventSourceRedirectOffOriginFails(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "example.com" {
			t.Errorf("request escaped to %s", req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"https://other.example/events"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})}
	s, logs := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("/redirect");
		es.onerror = () => { console.log("redirect-err", es.readyState); es.close(); };
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		// A failed connection announces an error in CONNECTING state
		// (it will retry until closed), never silently CLOSED.
		return strings.Contains(logs.String(), "log: redirect-err 0")
	})
}

// TestEventSourceErrorStatusCloses pins the spec's fail-the-connection
// rule (Issue #258): a non-200 status ends the source with readyState
// CLOSED and no reconnect, as WPT request-status-error.htm requires
// for 205/210/299/404/410/503 (204 has its own test path).
func TestEventSourceErrorStatusCloses(t *testing.T) {
	for _, status := range []int{205, 404, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var count atomic.Int32
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				count.Add(1)
				return &http.Response{
					StatusCode: status,
					Status:     http.StatusText(status),
					Header:     http.Header{"Content-Type": {"text/event-stream"}},
					Body:       http.NoBody,
					Request:    req,
				}, nil
			})}
			s, logs := fetchSession(t, client, "<html></html>")
			s.run([]Script{{Name: "inline", Source: `
				const es = new EventSource("/events");
				es.onopen = () => console.log("open", es.readyState);
				es.onerror = () => console.log("err", es.readyState);
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "log: err 2")
			})
			if strings.Contains(logs.String(), "log: open") {
				t.Errorf("status %d: source opened on an error response", status)
			}
			if got := count.Load(); got != 1 {
				t.Errorf("status %d: %d requests, want 1 (no reconnect after failing the connection)", status, got)
			}
		})
	}
}

// TestEventSourceWrongContentTypeCloses pins the other half of the
// rule (Issue #258): a 200 response that is not text/event-stream
// fails the connection instead of reconnecting, as WPT
// format-mime-valid-bogus.htm requires.
func TestEventSourceWrongContentTypeCloses(t *testing.T) {
	var count atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		count.Add(1)
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       http.NoBody,
			Request:    req,
		}, nil
	})}
	s, logs := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("/events");
		es.onopen = () => console.log("open", es.readyState);
		es.onerror = () => console.log("err", es.readyState);
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: err 2")
	})
	if got := count.Load(); got != 1 {
		t.Errorf("%d requests, want 1 (no reconnect after failing the connection)", got)
	}
}
