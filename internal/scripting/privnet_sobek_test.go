//go:build asagao_js

package scripting

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Private Network Access guard (Issue #251): requests issued through
// executeCORSRequest (fetch and XMLHttpRequest) from a public page
// must not reach private/loopback destinations, including through a
// redirect, while local pages keep access.

func TestPrivNetBlocksPublicToLoopback(t *testing.T) {
	transport := &corsTransport{fn: func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "200 OK", "secret", http.Header{
			"Access-Control-Allow-Origin": {"*"},
		}), nil
	}}
	client := &http.Client{Transport: transport}
	res := executeCORSRequest(context.Background(), client, corsFetchRequest{
		Doc:    mustParseURL(t, "https://example.com/page"),
		Method: http.MethodGet,
		Target: mustParseURL(t, "http://127.0.0.1:8080/admin"),
	})
	if res.err == nil {
		t.Fatal("expected the private-network guard to block the request")
	}
	if !strings.Contains(res.err.Error(), "privnet") {
		t.Fatalf("error = %v, want a privnet block", res.err)
	}
	if len(transport.seen) != 0 {
		t.Fatalf("blocked request reached the network: %v", transport.seen)
	}
}

func TestPrivNetBlocksRedirectToPrivate(t *testing.T) {
	transport := &corsTransport{fn: func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 302, "302 Found", "", http.Header{
			"Location":                    {"http://192.168.1.1/admin"},
			"Access-Control-Allow-Origin": {"*"},
		}), nil
	}}
	client := &http.Client{Transport: transport}
	res := executeCORSRequest(context.Background(), client, corsFetchRequest{
		Doc:    mustParseURL(t, "https://example.com/page"),
		Method: http.MethodGet,
		Target: mustParseURL(t, "https://example.com/hop"),
	})
	if res.err == nil || !strings.Contains(res.err.Error(), "privnet") {
		t.Fatalf("res.err = %v, want a privnet block on the redirect hop", res.err)
	}
	for _, seen := range transport.seen {
		if strings.Contains(seen, "192.168.1.1") {
			t.Fatalf("redirect hop reached the private destination: %v", transport.seen)
		}
	}
}

func TestPrivNetAllowsLocalPageToLoopback(t *testing.T) {
	transport := &corsTransport{fn: func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "200 OK", "ok", http.Header{
			"Access-Control-Allow-Origin": {"*"},
		}), nil
	}}
	client := &http.Client{Transport: transport}
	res := executeCORSRequest(context.Background(), client, corsFetchRequest{
		Doc:    mustParseURL(t, "http://localhost:3000/page"),
		Method: http.MethodGet,
		Target: mustParseURL(t, "http://127.0.0.1:8080/api"),
	})
	if res.err != nil {
		t.Fatalf("local page request blocked: %v", res.err)
	}
	if res.status != 200 || string(res.body) != "ok" {
		t.Fatalf("res = %+v, want 200 ok", res)
	}
}

func TestPrivNetAllowsPublicToPublic(t *testing.T) {
	transport := &corsTransport{fn: func(req *http.Request) (*http.Response, error) {
		return makeResponse(req, 200, "200 OK", "ok", http.Header{
			"Access-Control-Allow-Origin": {"*"},
		}), nil
	}}
	client := &http.Client{Transport: transport}
	res := executeCORSRequest(context.Background(), client, corsFetchRequest{
		Doc:    mustParseURL(t, "https://example.com/page"),
		Method: http.MethodGet,
		Target: mustParseURL(t, "https://93.184.216.34/data"),
	})
	if res.err != nil {
		t.Fatalf("public request blocked: %v", res.err)
	}
	if res.status != 200 {
		t.Fatalf("status = %d, want 200", res.status)
	}
}

func TestPrivNetBlocksEventSource(t *testing.T) {
	var hits atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		hits.Add(1)
		return makeResponse(req, 200, "200 OK", "", http.Header{
			"Content-Type": {"text/event-stream"},
		}), nil
	})}
	s, logs := fetchSession(t, client, `<html><body></body></html>`)
	s.run([]Script{{Name: "inline", Source: `
		var es = new EventSource("http://127.0.0.1:8080/events");
		es.onerror = function() { console.log("es-error", es.readyState); };
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: es-error 2")
	})
	if hits.Load() != 0 {
		t.Fatalf("blocked EventSource reached the network %d times", hits.Load())
	}
}

func TestPrivNetBlocksDynamicScript(t *testing.T) {
	var hits atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		hits.Add(1)
		return makeResponse(req, 200, "200 OK", `console.log("lib-loaded");`, http.Header{
			"Content-Type": {"text/javascript"},
		}), nil
	})}
	s, logs := fetchSession(t, client, `<html><body></body></html>`)
	s.run([]Script{{Name: "inline", Source: `
		var lib = document.createElement("script");
		lib.src = "http://127.0.0.1:8080/lib.js";
		document.getElementsByTagName("head")[0].appendChild(lib);
	`}})
	if !strings.Contains(logs.String(), "privnet") {
		t.Fatalf("dynamic script block not logged:\n%s", logs.String())
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked dynamic script reached the network %d times", hits.Load())
	}
}
