//go:build asagao_js

package scripting

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// corsTransport records every request it sees and answers through fn.
type corsTransport struct {
	seen []string // "METHOD URL" in arrival order
	fn   func(req *http.Request) (*http.Response, error)
}

func (c *corsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.seen = append(c.seen, req.Method+" "+req.URL.String())
	return c.fn(req)
}

func TestFetchCORSBlockedWithoutACAO(t *testing.T) {
	var gotOrigin string
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotOrigin = req.Header.Get("Origin")
		return makeResponse(req, 200, "200 OK", "secret", nil), nil
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://other.example/data")
			.then(function(r) { console.log("resolved", r.status); })
			.catch(function(e) { console.log("rejected"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "rejected") || strings.Contains(logs.String(), "resolved")
	})
	if got := logs.String(); !strings.Contains(got, "log: rejected") {
		t.Errorf("cross-origin fetch without ACAO must reject, logs = %s", got)
	}
	if gotOrigin != "https://example.com" {
		t.Errorf("Origin header = %q, want the document origin", gotOrigin)
	}
}

func TestFetchCORSAllowedWithACAO(t *testing.T) {
	for _, tc := range []struct {
		name string
		acao string
	}{
		{"wildcard", "*"},
		{"exact origin", "https://example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				hdr := http.Header{"Access-Control-Allow-Origin": {tc.acao}}
				return makeResponse(req, 200, "200 OK", "shared", hdr), nil
			})}
			s, logs := fetchSession(t, client, `<p>x</p>`)
			s.run([]Script{{Name: "inline", Source: `
				fetch("https://other.example/data")
					.then(function(r) { return r.text(); })
					.then(function(txt) { console.log("body", txt); })
					.catch(function(e) { console.log("rejected"); });
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
			})
			if got := logs.String(); got != "log: body shared" {
				t.Errorf("logs = %s, want the body to be readable", got)
			}
		})
	}
}

func TestFetchCORSCredentialedMode(t *testing.T) {
	run := func(t *testing.T, hdr http.Header) string {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return makeResponse(req, 200, "200 OK", "shared", hdr), nil
		})}
		s, logs := fetchSession(t, client, `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: `
			fetch("https://other.example/data", { credentials: "include" })
				.then(function(r) { return r.text(); })
				.then(function(txt) { console.log("body", txt); })
				.catch(function(e) { console.log("rejected"); });
		`}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
		})
		return logs.String()
	}
	wild := http.Header{
		"Access-Control-Allow-Origin":      {"*"},
		"Access-Control-Allow-Credentials": {"true"},
	}
	if got := run(t, wild); !strings.Contains(got, "log: rejected") {
		t.Errorf("credentialed fetch with ACAO * must reject, logs = %s", got)
	}
	exact := http.Header{
		"Access-Control-Allow-Origin":      {"https://example.com"},
		"Access-Control-Allow-Credentials": {"true"},
	}
	if got := run(t, exact); got != "log: body shared" {
		t.Errorf("credentialed fetch with exact ACAO + ACAC must resolve, logs = %s", got)
	}
}

func TestFetchCORSPreflight(t *testing.T) {
	newClient := func(preflightOK bool, tr *corsTransport) *http.Client {
		tr.fn = func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodOptions {
				if got := req.Header.Get("Access-Control-Request-Method"); got != "PUT" {
					t.Errorf("ACRM = %q, want PUT", got)
				}
				if got := req.Header.Get("Access-Control-Request-Headers"); !strings.Contains(got, "x-custom") {
					t.Errorf("ACRH = %q, want it to contain x-custom", got)
				}
				if got := req.Header.Get("Origin"); got != "https://example.com" {
					t.Errorf("preflight Origin = %q", got)
				}
				hdr := http.Header{}
				if preflightOK {
					hdr.Set("Access-Control-Allow-Origin", "https://example.com")
					hdr.Set("Access-Control-Allow-Methods", "PUT")
					hdr.Set("Access-Control-Allow-Headers", "X-Custom, Content-Type")
				}
				return makeResponse(req, 204, "204 No Content", "", hdr), nil
			}
			hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
			return makeResponse(req, 200, "200 OK", "put-done", hdr), nil
		}
		return &http.Client{Transport: tr}
	}
	const script = `
		fetch("https://other.example/item", { method: "PUT", headers: { "X-Custom": "1" }, body: "v" })
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("rejected"); });
	`

	t.Run("preflight success sends the real request", func(t *testing.T) {
		tr := &corsTransport{}
		s, logs := fetchSession(t, newClient(true, tr), `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: script}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
		})
		if got := logs.String(); got != "log: body put-done" {
			t.Errorf("logs = %s", got)
		}
		want := []string{"OPTIONS https://other.example/item", "PUT https://other.example/item"}
		if len(tr.seen) != len(want) || tr.seen[0] != want[0] || tr.seen[1] != want[1] {
			t.Errorf("requests = %v, want %v", tr.seen, want)
		}
	})

	t.Run("preflight failure sends no real request", func(t *testing.T) {
		tr := &corsTransport{}
		s, logs := fetchSession(t, newClient(false, tr), `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: script}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "rejected") || strings.Contains(logs.String(), "body")
		})
		if got := logs.String(); !strings.Contains(got, "log: rejected") {
			t.Errorf("logs = %s", got)
		}
		if len(tr.seen) != 1 || !strings.HasPrefix(tr.seen[0], "OPTIONS ") {
			t.Errorf("requests = %v, want only the preflight", tr.seen)
		}
	})
}

func TestFetchCORSRedirectChecksEachHop(t *testing.T) {
	// Same-origin page fetches a local path that redirects to a
	// cross-origin URL. The final response must pass CORS.
	run := func(t *testing.T, finalACAO string) string {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "example.com" {
				hdr := http.Header{"Location": {"https://other.example/data"}}
				return makeResponse(req, 302, "302 Found", "", hdr), nil
			}
			hdr := http.Header{}
			if finalACAO != "" {
				hdr.Set("Access-Control-Allow-Origin", finalACAO)
			}
			return makeResponse(req, 200, "200 OK", "redirected-body", hdr), nil
		})}
		s, logs := fetchSession(t, client, `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: `
			fetch("/jump")
				.then(function(r) { return r.text(); })
				.then(function(txt) { console.log("body", txt); })
				.catch(function(e) { console.log("rejected"); });
		`}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
		})
		return logs.String()
	}
	if got := run(t, ""); !strings.Contains(got, "log: rejected") {
		t.Errorf("redirected cross-origin response without ACAO must reject, logs = %s", got)
	}
	if got := run(t, "*"); got != "log: body redirected-body" {
		t.Errorf("redirected cross-origin response with ACAO must resolve, logs = %s", got)
	}

	// A cross-origin redirect *response* without ACAO must not be
	// followed, even when the final target would allow the origin.
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "other.example" && req.URL.Path == "/jump" {
			hdr := http.Header{"Location": {"https://third.example/data"}}
			return makeResponse(req, 302, "302 Found", "", hdr), nil
		}
		hdr := http.Header{"Access-Control-Allow-Origin": {"*"}}
		return makeResponse(req, 200, "200 OK", "must-not-arrive", hdr), nil
	})}
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://other.example/jump")
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("rejected"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
	})
	if got := logs.String(); !strings.Contains(got, "log: rejected") {
		t.Errorf("cross-origin redirect without ACAO must reject, logs = %s", got)
	}
}

func TestXHRCORS(t *testing.T) {
	run := func(t *testing.T, hdr http.Header, withCreds bool) string {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return makeResponse(req, 200, "200 OK", "xhr-body", hdr), nil
		})}
		s, logs := fetchSession(t, client, `<p>x</p>`)
		cred := "false"
		if withCreds {
			cred = "true"
		}
		s.run([]Script{{Name: "inline", Source: `
			var xhr = new XMLHttpRequest();
			xhr.open("GET", "https://other.example/data");
			xhr.withCredentials = ` + cred + `;
			xhr.addEventListener("load", function() { console.log("load", xhr.status, xhr.responseText); });
			xhr.addEventListener("error", function() { console.log("error", xhr.status); });
			xhr.send();
		`}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "load") || strings.Contains(logs.String(), "error")
		})
		return logs.String()
	}
	if got := run(t, nil, false); !strings.Contains(got, "log: error 0") {
		t.Errorf("XHR without ACAO must fire error with status 0, logs = %s", got)
	}
	acao := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
	if got := run(t, acao, false); !strings.Contains(got, "log: load 200 xhr-body") {
		t.Errorf("XHR with ACAO must load, logs = %s", got)
	}
	wild := http.Header{
		"Access-Control-Allow-Origin":      {"*"},
		"Access-Control-Allow-Credentials": {"true"},
	}
	if got := run(t, wild, true); !strings.Contains(got, "log: error 0") {
		t.Errorf("credentialed XHR with ACAO * must fail, logs = %s", got)
	}
}

func TestEventSourceCORSBlockedWithoutACAO(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("Origin"); got != "https://example.com" {
			t.Errorf("EventSource Origin = %q, want the document origin", got)
		}
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("data: secret\n\n")),
			Request:    req,
		}, nil
	})}
	s, logs := fetchSession(t, client, "<html></html>")
	s.run([]Script{{Name: "inline", Source: `
		const es = new EventSource("https://other.example/events");
		es.onmessage = (e) => console.log("msg", e.data);
		es.onerror = () => console.log("err", es.readyState);
	`}})
	// A CORS failure is fatal: error in CLOSED state (2), no message.
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: err 2")
	})
	if strings.Contains(logs.String(), "msg") {
		t.Errorf("cross-origin event was delivered without CORS opt-in: %s", logs.String())
	}
}

func TestFetchCORSRedirectPreflight(t *testing.T) {
	// A same-origin non-simple request redirected to a cross-origin
	// URL must be preflighted at the new destination before the real
	// request is sent there.
	const script = `
		fetch("/jump", { method: "PUT", headers: { "X-Custom": "1" }, body: "v" })
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("rejected"); });
	`
	run := func(t *testing.T, preflightOK bool) (*corsTransport, string) {
		tr := &corsTransport{}
		tr.fn = func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "example.com":
				hdr := http.Header{"Location": {"https://other.example/item"}}
				return makeResponse(req, 302, "302 Found", "", hdr), nil
			case "other.example":
				if req.Method == http.MethodOptions {
					if got := req.Header.Get("Access-Control-Request-Method"); got != "PUT" {
						t.Errorf("redirect preflight ACRM = %q, want PUT", got)
					}
					hdr := http.Header{}
					if preflightOK {
						hdr.Set("Access-Control-Allow-Origin", "https://example.com")
						hdr.Set("Access-Control-Allow-Methods", "PUT")
						hdr.Set("Access-Control-Allow-Headers", "X-Custom")
					}
					return makeResponse(req, 204, "204 No Content", "", hdr), nil
				}
				hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
				return makeResponse(req, 200, "200 OK", "landed", hdr), nil
			}
			return makeResponse(req, 404, "404 Not Found", "", nil), nil
		}
		s, logs := fetchSession(t, &http.Client{Transport: tr}, `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: script}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
		})
		return tr, logs.String()
	}

	t.Run("preflight at the redirect destination succeeds", func(t *testing.T) {
		tr, got := run(t, true)
		if got != "log: body landed" {
			t.Errorf("logs = %s", got)
		}
		want := []string{
			"PUT https://example.com/jump",
			"OPTIONS https://other.example/item",
			"PUT https://other.example/item",
		}
		if len(tr.seen) != len(want) {
			t.Fatalf("requests = %v, want %v", tr.seen, want)
		}
		for i := range want {
			if tr.seen[i] != want[i] {
				t.Errorf("requests = %v, want %v", tr.seen, want)
				break
			}
		}
	})

	t.Run("failed preflight keeps the request from the destination", func(t *testing.T) {
		tr, got := run(t, false)
		if !strings.Contains(got, "log: rejected") {
			t.Errorf("logs = %s", got)
		}
		for _, seen := range tr.seen {
			if seen == "PUT https://other.example/item" {
				t.Errorf("non-simple request reached the cross-origin destination without a successful preflight: %v", tr.seen)
			}
		}
	})
}

func TestFetchCORSRedirectStripsAuthorization(t *testing.T) {
	var authAtOther, authAtThird string
	tr := &corsTransport{}
	tr.fn = func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "other.example":
			if req.Method == http.MethodOptions {
				hdr := http.Header{
					"Access-Control-Allow-Origin":  {"https://example.com"},
					"Access-Control-Allow-Methods": {"POST"},
					"Access-Control-Allow-Headers": {"Authorization, X-Custom"},
				}
				return makeResponse(req, 204, "204 No Content", "", hdr), nil
			}
			authAtOther = req.Header.Get("Authorization")
			hdr := http.Header{
				"Access-Control-Allow-Origin": {"https://example.com"},
				"Location":                    {"https://third.example/data"},
			}
			return makeResponse(req, 302, "302 Found", "", hdr), nil
		case "third.example":
			if req.Method == http.MethodOptions {
				hdr := http.Header{
					"Access-Control-Allow-Origin":  {"https://example.com"},
					"Access-Control-Allow-Methods": {"GET"},
					"Access-Control-Allow-Headers": {"X-Custom"},
				}
				return makeResponse(req, 204, "204 No Content", "", hdr), nil
			}
			authAtThird = req.Header.Get("Authorization")
			hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
			return makeResponse(req, 200, "200 OK", "done", hdr), nil
		}
		return makeResponse(req, 404, "404 Not Found", "", nil), nil
	}
	s, logs := fetchSession(t, &http.Client{Transport: tr}, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://other.example/jump", { method: "POST",
			headers: { "Authorization": "Bearer secret", "X-Custom": "1" }, body: "v" })
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("rejected"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "rejected")
	})
	if got := logs.String(); got != "log: body done" {
		t.Fatalf("logs = %s", got)
	}
	if authAtOther != "Bearer secret" {
		t.Errorf("Authorization at the first origin = %q, want it sent", authAtOther)
	}
	if authAtThird != "" {
		t.Errorf("Authorization leaked across a cross-origin redirect: %q", authAtThird)
	}
}

func TestCORSBasicAuthNeedsPreflight(t *testing.T) {
	doc, _ := url.Parse("https://example.com/page")
	target, _ := url.Parse("https://other.example/data")
	run := func(t *testing.T, allowHeaders string) (*corsTransport, xhrResult) {
		tr := &corsTransport{}
		tr.fn = func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodOptions {
				if got := req.Header.Get("Access-Control-Request-Headers"); !strings.Contains(got, "authorization") {
					t.Errorf("preflight ACRH = %q, want it to contain authorization", got)
				}
				hdr := http.Header{
					"Access-Control-Allow-Origin":  {"https://example.com"},
					"Access-Control-Allow-Methods": {"GET"},
					"Access-Control-Allow-Headers": {allowHeaders},
				}
				return makeResponse(req, 204, "204 No Content", "", hdr), nil
			}
			if got := req.Header.Get("Authorization"); !strings.HasPrefix(got, "Basic ") {
				t.Errorf("Authorization = %q, want Basic credentials", got)
			}
			hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
			return makeResponse(req, 200, "200 OK", "ok", hdr), nil
		}
		res := executeCORSRequest(context.Background(), &http.Client{Transport: tr}, corsFetchRequest{
			Doc: doc, Method: "GET", Target: target,
			Headers: http.Header{}, User: "u", Pass: "p", HasAuth: true,
		})
		return tr, res
	}

	tr, res := run(t, "Authorization")
	if res.err != nil {
		t.Fatalf("basic-auth request with explicit ACAH failed: %v", res.err)
	}
	if len(tr.seen) != 2 || !strings.HasPrefix(tr.seen[0], "OPTIONS ") {
		t.Errorf("requests = %v, want preflight then GET", tr.seen)
	}

	tr, res = run(t, "X-Other")
	if res.err == nil {
		t.Error("basic-auth request passed a preflight that does not allow Authorization")
	}
	for _, seen := range tr.seen {
		if strings.HasPrefix(seen, "GET ") {
			t.Errorf("request was sent despite the failed preflight: %v", tr.seen)
		}
	}
}
