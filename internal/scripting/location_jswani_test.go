//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLocationGlobal(t *testing.T) {
	u, _ := url.Parse("https://example.com:8443/dir/page.html?q=1#sec")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		console.log(location.href, location.protocol, location.host, location.hostname,
			location.port, location.pathname, location.search, location.hash, location.origin);
		console.log(window.location === location, document.location === location,
			document.URL, String(location));
		location.href = "/other";
		location.assign("/x");
		console.log(location.href);
	`}})
	want := []string{
		"log: https://example.com:8443/dir/page.html?q=1#sec https: example.com:8443 example.com 8443 /dir/page.html ?q=1 #sec https://example.com:8443",
		"log: true true https://example.com:8443/dir/page.html?q=1#sec https://example.com:8443/dir/page.html?q=1#sec",
		// Assigning href and assign() now request a navigation from the
		// host (Issue #123); with no handler registered the requests are
		// held as pending and the session URL does not change.
		"log: https://example.com:8443/dir/page.html?q=1#sec",
	}
	if got := logs.String(); got != strings.Join(want, "|") {
		t.Errorf("logs:\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
}

// TestLocationAboutBlank checks that a session without a URL still
// defines location (Issue #56: "location is not defined").
func TestLocationAboutBlank(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `console.log(typeof location, location.href, location.origin)`}})
	if got, want := logs.String(), "log: object about:blank null"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

// TestDocumentDomain covers document.domain (Issue #582): the getter,
// relaxing to a parent domain, and SecurityError cases.
func TestDocumentDomain(t *testing.T) {
	const try = `function try_(f) { try { f(); return "ok"; } catch (e) { return e.name; } }`
	run := func(rawURL, src string) string {
		var u *url.URL
		if rawURL != "" {
			u, _ = url.Parse(rawURL)
		}
		logs := &syncLog{}
		s := startSession(parseDoc(t, `<p>x</p>`), u, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
		defer s.close()
		s.run([]Script{{Name: "inline", Source: try + src}})
		return logs.String()
	}
	if got, want := run("https://sub.example.co.jp:8443/dir/page.html",
		`console.log(document.domain, document.domain == null);
		console.log(try_(function() { document.domain = "example.co.jp"; }), document.domain);
		console.log(try_(function() { document.domain = "other.jp"; }), document.domain);
		console.log(try_(function() { document.domain = ""; }), document.domain);`),
		"log: sub.example.co.jp false|log: ok example.co.jp|log: SecurityError example.co.jp|log: SecurityError example.co.jp"; got != want {
		t.Errorf("tuple origin logs:\n got %s\nwant %s", got, want)
	}
	if got, want := run("",
		`console.log("[" + document.domain + "]", try_(function() { document.domain = "example.com"; }));`),
		"log: [] SecurityError"; got != want {
		t.Errorf("about:blank logs = %q, want %q", got, want)
	}
	if got, want := run("http://127.0.0.1:8080/",
		`console.log(document.domain, try_(function() { document.domain = "127.0.0.1"; }));`),
		"log: 127.0.0.1 SecurityError"; got != want {
		t.Errorf("IP host logs = %q, want %q", got, want)
	}
}
