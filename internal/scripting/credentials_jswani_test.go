//go:build asagao_js

package scripting

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

// Issue #245: the credentials mode controls whether cookies are sent
// (and stored) at all, per request and per redirect hop.

// cookieRecorder collects "METHOD URL cookie=<header>" lines for
// every request the fake transport sees, in arrival order.
type cookieRecorder struct {
	mu   sync.Mutex
	seen []string
}

func (r *cookieRecorder) record(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, fmt.Sprintf("%s %s cookie=%q", req.Method, req.URL, req.Header.Get("Cookie")))
}

func (r *cookieRecorder) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

// cookieClient returns a client with a real jar seeded with a
// "session" cookie for both the document origin (example.com) and
// the cross origin (other.example), answering through fn.
func cookieClient(rec *cookieRecorder, fn func(req *http.Request) (*http.Response, error)) (*http.Client, http.CookieJar) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		panic(err)
	}
	for host, val := range map[string]string{"example.com": "doc", "other.example": "other"} {
		u, _ := url.Parse("https://" + host + "/")
		jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: val}})
	}
	return &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec.record(req)
			return fn(req)
		}),
		Jar: jar,
	}, jar
}

func TestFetchCredentialsCookieSending(t *testing.T) {
	acao := http.Header{
		"Access-Control-Allow-Origin":      {"https://example.com"},
		"Access-Control-Allow-Credentials": {"true"},
	}
	for _, tc := range []struct {
		name string
		url  string
		init string // fetch init fragment, "" for defaults
		want string // expected Cookie header on the data request
	}{
		{"same-origin omit", "https://example.com/data", `, {credentials: "omit"}`, ""},
		{"same-origin default", "https://example.com/data", "", "session=doc"},
		{"same-origin include", "https://example.com/data", `, {credentials: "include"}`, "session=doc"},
		{"cross-origin default", "https://other.example/data", "", ""},
		{"cross-origin omit", "https://other.example/data", `, {credentials: "omit"}`, ""},
		{"cross-origin include", "https://other.example/data", `, {credentials: "include"}`, "session=other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &cookieRecorder{}
			client, _ := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
				return makeResponse(req, 200, "200 OK", "body", acao), nil
			})
			s, logs := fetchSession(t, client, `<p>x</p>`)
			s.run([]Script{{Name: "inline", Source: `
				fetch("` + tc.url + `"` + tc.init + `)
					.then(function(r) { console.log("ok", r.status); })
					.catch(function(e) { console.log("ng"); });
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "ok") || strings.Contains(logs.String(), "ng")
			})
			if got := logs.String(); !strings.Contains(got, "log: ok 200") {
				t.Fatalf("fetch did not resolve: %s", got)
			}
			lines := rec.lines()
			if len(lines) != 1 {
				t.Fatalf("requests = %v, want exactly one", lines)
			}
			if want := fmt.Sprintf("GET %s cookie=%q", tc.url, tc.want); lines[0] != want {
				t.Errorf("request = %s, want %s", lines[0], want)
			}
		})
	}
}

// With credentials: "omit" the response's Set-Cookie is not stored
// either; with "include" it is (the control case proving the jar in
// this harness really stores).
func TestFetchOmitDoesNotStoreCookies(t *testing.T) {
	run := func(t *testing.T, init string) http.CookieJar {
		rec := &cookieRecorder{}
		client, jar := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
			hdr := http.Header{"Set-Cookie": {"fresh=1; Path=/"}}
			return makeResponse(req, 200, "200 OK", "body", hdr), nil
		})
		s, logs := fetchSession(t, client, `<p>x</p>`)
		s.run([]Script{{Name: "inline", Source: `
			fetch("https://example.com/data"` + init + `)
				.then(function(r) { console.log("ok"); })
				.catch(function(e) { console.log("ng"); });
		`}})
		waitUntil(t, 2*time.Second, func() bool {
			return strings.Contains(logs.String(), "ok") || strings.Contains(logs.String(), "ng")
		})
		return jar
	}
	docURL, _ := url.Parse("https://example.com/")
	jar := run(t, `, {credentials: "omit"}`)
	for _, c := range jar.Cookies(docURL) {
		if c.Name == "fresh" {
			t.Error("omit fetch stored the response cookie")
		}
	}
	jar = run(t, `, {credentials: "include"}`)
	found := false
	for _, c := range jar.Cookies(docURL) {
		if c.Name == "fresh" {
			found = true
		}
	}
	if !found {
		t.Error("include fetch did not store the response cookie")
	}
}

// A same-origin fetch in the default mode that redirects cross-origin
// sends cookies on the first hop only.
func TestFetchCredentialsRedirectDropsCookies(t *testing.T) {
	rec := &cookieRecorder{}
	client, _ := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "example.com" {
			hdr := http.Header{"Location": {"https://other.example/data"}}
			return makeResponse(req, 302, "302 Found", "", hdr), nil
		}
		hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
		return makeResponse(req, 200, "200 OK", "landed", hdr), nil
	})
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://example.com/jump")
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("ng"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "ng")
	})
	if got := logs.String(); !strings.Contains(got, "log: body landed") {
		t.Fatalf("redirected fetch did not resolve: %s", got)
	}
	lines := rec.lines()
	if len(lines) != 2 {
		t.Fatalf("requests = %v, want two hops", lines)
	}
	if want := `GET https://example.com/jump cookie="session=doc"`; lines[0] != want {
		t.Errorf("hop 1 = %s, want %s", lines[0], want)
	}
	if want := `GET https://other.example/data cookie=""`; lines[1] != want {
		t.Errorf("hop 2 = %s, want %s", lines[1], want)
	}
}

func TestXHRCredentialsCookieSending(t *testing.T) {
	acao := http.Header{
		"Access-Control-Allow-Origin":      {"https://example.com"},
		"Access-Control-Allow-Credentials": {"true"},
	}
	for _, tc := range []struct {
		name string
		url  string
		cred bool
		want string
	}{
		{"cross-origin without credentials", "https://other.example/data", false, ""},
		{"cross-origin with credentials", "https://other.example/data", true, "session=other"},
		{"same-origin without credentials", "https://example.com/data", false, "session=doc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &cookieRecorder{}
			client, _ := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
				return makeResponse(req, 200, "200 OK", "xhr-body", acao), nil
			})
			s, logs := fetchSession(t, client, `<p>x</p>`)
			cred := "false"
			if tc.cred {
				cred = "true"
			}
			s.run([]Script{{Name: "inline", Source: `
				var xhr = new XMLHttpRequest();
				xhr.open("GET", "` + tc.url + `");
				xhr.withCredentials = ` + cred + `;
				xhr.addEventListener("load", function() { console.log("load", xhr.status); });
				xhr.addEventListener("error", function() { console.log("error"); });
				xhr.send();
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "load") || strings.Contains(logs.String(), "error")
			})
			if got := logs.String(); !strings.Contains(got, "log: load 200") {
				t.Fatalf("XHR did not load: %s", got)
			}
			lines := rec.lines()
			if len(lines) != 1 {
				t.Fatalf("requests = %v, want exactly one", lines)
			}
			if want := fmt.Sprintf("GET %s cookie=%q", tc.url, tc.want); lines[0] != want {
				t.Errorf("request = %s, want %s", lines[0], want)
			}
		})
	}
}

func TestEventSourceCredentialsCookieSending(t *testing.T) {
	for _, tc := range []struct {
		name string
		url  string
		opts string
		want string
	}{
		{"without credentials", "https://other.example/events", "", ""},
		{"with credentials", "https://other.example/events", `, {withCredentials: true}`, "session=other"},
		{"same-origin without credentials", "https://example.com/events", "", "session=doc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &cookieRecorder{}
			client, _ := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: 200,
					Status:     "200 OK",
					Header: http.Header{
						"Content-Type":                     {"text/event-stream"},
						"Access-Control-Allow-Origin":      {"https://example.com"},
						"Access-Control-Allow-Credentials": {"true"},
					},
					Body:    io.NopCloser(strings.NewReader("data: hi\n\n")),
					Request: req,
				}, nil
			})
			s, logs := fetchSession(t, client, "<html></html>")
			s.run([]Script{{Name: "inline", Source: `
				const es = new EventSource("` + tc.url + `"` + tc.opts + `);
				es.onmessage = (e) => console.log("msg", e.data);
				es.onerror = () => console.log("err", es.readyState);
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "msg") || strings.Contains(logs.String(), "err")
			})
			if got := logs.String(); !strings.Contains(got, "log: msg hi") {
				t.Fatalf("event was not delivered: %s", got)
			}
			lines := rec.lines()
			if len(lines) == 0 {
				t.Fatal("no request recorded")
			}
			if want := fmt.Sprintf("GET %s cookie=%q", tc.url, tc.want); lines[0] != want {
				t.Errorf("request = %s, want %s", lines[0], want)
			}
		})
	}
}

// A preflight never carries credentials: even for an include-mode
// request the OPTIONS goes out without cookies and with the
// cookie store suppressed, while the actual request follows the
// mode. The recorder also notes the store-suppression marker so
// the wiring from executeCORSRequest is covered, not just the
// transport half in netload.
func TestFetchPreflightCarriesNoCookies(t *testing.T) {
	for _, tc := range []struct {
		name       string
		init       string
		wantCookie string
		wantSupp   bool
	}{
		{"omit", `, {method: "PUT", credentials: "omit"}`, "", true},
		{"include", `, {method: "PUT", credentials: "include"}`, "session=other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var seen []string
			jar, _ := cookiejar.New(nil)
			for host, val := range map[string]string{"example.com": "doc", "other.example": "other"} {
				u, _ := url.Parse("https://" + host + "/")
				jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: val}})
			}
			client := &http.Client{Jar: jar, Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				mu.Lock()
				seen = append(seen, fmt.Sprintf("%s cookie=%q suppressed=%v", req.Method, req.Header.Get("Cookie"), reqguard.CookieStoreSuppressed(req.Context())))
				mu.Unlock()
				if req.Method == http.MethodOptions {
					hdr := http.Header{
						"Access-Control-Allow-Origin":      {"https://example.com"},
						"Access-Control-Allow-Methods":     {"PUT"},
						"Access-Control-Allow-Credentials": {"true"},
					}
					return makeResponse(req, 200, "200 OK", "", hdr), nil
				}
				hdr := http.Header{
					"Access-Control-Allow-Origin":      {"https://example.com"},
					"Access-Control-Allow-Credentials": {"true"},
				}
				return makeResponse(req, 200, "200 OK", "done", hdr), nil
			})}
			s, logs := fetchSession(t, client, `<p>x</p>`)
			s.run([]Script{{Name: "inline", Source: `
				fetch("https://other.example/data"` + tc.init + `)
					.then(function(r) { console.log("ok", r.status); })
					.catch(function(e) { console.log("ng"); });
			`}})
			waitUntil(t, 2*time.Second, func() bool {
				return strings.Contains(logs.String(), "ok") || strings.Contains(logs.String(), "ng")
			})
			if got := logs.String(); !strings.Contains(got, "log: ok 200") {
				t.Fatalf("fetch did not resolve: %s (seen %v)", got, seen)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(seen) != 2 {
				t.Fatalf("requests = %v, want OPTIONS + PUT", seen)
			}
			if want := `OPTIONS cookie="" suppressed=true`; seen[0] != want {
				t.Errorf("preflight = %s, want %s", seen[0], want)
			}
			if want := fmt.Sprintf("PUT cookie=%q suppressed=%v", tc.wantCookie, tc.wantSupp); seen[1] != want {
				t.Errorf("request = %s, want %s", seen[1], want)
			}
		})
	}
}

// With credentials: "omit" a redirect sends no cookies on any hop.
func TestFetchOmitRedirectSendsNoCookies(t *testing.T) {
	rec := &cookieRecorder{}
	client, _ := cookieClient(rec, func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "example.com" {
			hdr := http.Header{"Location": {"https://other.example/data"}}
			return makeResponse(req, 302, "302 Found", "", hdr), nil
		}
		hdr := http.Header{"Access-Control-Allow-Origin": {"https://example.com"}}
		return makeResponse(req, 200, "200 OK", "landed", hdr), nil
	})
	s, logs := fetchSession(t, client, `<p>x</p>`)
	s.run([]Script{{Name: "inline", Source: `
		fetch("https://example.com/jump", {credentials: "omit"})
			.then(function(r) { return r.text(); })
			.then(function(txt) { console.log("body", txt); })
			.catch(function(e) { console.log("ng"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "body") || strings.Contains(logs.String(), "ng")
	})
	lines := rec.lines()
	if len(lines) != 2 {
		t.Fatalf("requests = %v, want two hops", lines)
	}
	for i, line := range lines {
		if !strings.HasSuffix(line, `cookie=""`) {
			t.Errorf("hop %d = %s, want no cookie", i+1, line)
		}
	}
}
