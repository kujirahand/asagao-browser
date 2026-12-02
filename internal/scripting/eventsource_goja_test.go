//go:build asagao_js

package scripting

import (
	"io"
	"net/http"
	"strings"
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

func TestEventSourceRejectsCrossOrigin(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "example.com" {
			t.Errorf("unexpected cross-origin request to %s", req.URL.Host)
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
		for (const url of ["https://other.example/events", "/redirect"]) {
			const es = new EventSource(url);
			es.onerror = () => console.log(url, es.readyState);
		}
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		got := logs.String()
		return strings.Contains(got, "log: https://other.example/events 2") &&
			strings.Contains(got, "log: /redirect 2")
	})
}
