//go:build asagao_js

package scripting

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func fetchSession(t *testing.T, client *http.Client, docHTML string) (*jswaniSession, *syncLog) {
	t.Helper()
	pageURL, _ := url.Parse("https://example.com/dir/page.html")
	doc := parseDoc(t, docHTML)
	logs := &syncLog{}
	s := startSession(doc, pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(func() { s.close() })
	s.setHTTPClient(client)
	return s, logs
}

func TestFetchGetText(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != "https://example.com/api/hello" {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL.String())
		}
		hdr := http.Header{"Content-Type": {"text/plain"}, "X-Custom": {"ok"}, "Set-Cookie": {"sid=hidden"}}
		return makeResponse(req, 200, "200 OK", "hello world", hdr), nil
	})}
	s, logs := fetchSession(t, client, `<p id="out">x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/api/hello").then(function(r) {
			console.log("resp", r.status, r.ok, r.url, r.headers.get("X-Custom"), r.headers.get("Set-Cookie"), r.bodyUsed);
			return r.text();
		}).then(function(txt) {
			console.log("body", txt);
		}).catch(function(e) { console.log("rejected", e); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: body ")
	})
	want := "log: resp 200 true https://example.com/api/hello ok null false|log: body hello world"
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestFetchJSONAndBodyUsed(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "200 OK", `{"a": 1, "b": [true, "x"]}`, nil), nil
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://example.com/data").then(function(r) {
			return r.json().then(function(j) {
				console.log("json", j.a, j.b[0], j.b[1], r.bodyUsed);
				return r.text();
			});
		}).then(function() {
			console.log("second read resolved");
		}).catch(function(e) {
			console.log("second read rejected");
		});
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "second read")
	})
	want := "log: json 1 true x true|log: second read rejected"
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestFetchPostAndHeaders(t *testing.T) {
	var gotMethod, gotBody, gotHdr string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotHdr = req.Header.Get("X-Req")
		b, _ := io.ReadAll(req.Body)
		gotBody = string(b)
		return makeResponse(req, 201, "201 Created", "made", nil), nil
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/submit", { method: "post", headers: { "X-Req": "yes" }, body: "payload" })
		.then(function(r) { console.log("posted", r.status, r.ok); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: posted ")
	})
	if got := logs.String(); got != "log: posted 201 true" {
		t.Errorf("logs = %s", got)
	}
	if gotMethod != "POST" || gotBody != "payload" || gotHdr != "yes" {
		t.Errorf("request = %s %q hdr %q", gotMethod, gotBody, gotHdr)
	}
}

func TestFetchHTTPErrorResolvesAndNetworkErrorRejects(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "missing") {
			return makeResponse(req, 404, "404 Not Found", "nope", nil), nil
		}
		return nil, errors.New("connection refused")
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/missing").then(function(r) { console.log("missing", r.status, r.ok); });
		fetch("/down").then(function() { console.log("down resolved"); },
			function(e) { console.log("down rejected"); });
	`}})
	// The two fetches race each other: wait for both outcomes, not
	// just the rejection, or the assertion can run before the 404
	// response has been delivered to the event loop.
	waitUntil(t, 2*time.Second, func() bool {
		s := logs.String()
		return strings.Contains(s, "down rejected") && strings.Contains(s, "log: missing 404 false")
	})
}

func TestFetchGetWithBodyRejects(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Error("transport must not be called")
		return nil, errors.New("unexpected")
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("/x", { body: "no" }).then(function() { console.log("resolved"); },
			function(e) { console.log("rejected"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "rejected")
	})
	if strings.Contains(logs.String(), "resolved") {
		t.Errorf("logs = %s", logs.String())
	}
}
