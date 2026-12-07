//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestNavigatorSetLanguages checks that SetLanguages (Issue #458) changes
// navigator.language / navigator.languages even though the session was
// created, and navigator installed, before the call.
func TestNavigatorSetLanguages(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setLanguages([]string{"ja-JP", "ja", "en-US", "en"})
	s.run([]Script{{Name: "inline", Source: `
		console.log(navigator.language, navigator.languages.join("|"));
	`}})
	if got, want := logs.String(), "log: ja-JP ja-JP|ja|en-US|en"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}

	// An empty list restores the default resolution.
	s.setLanguages(nil)
	if got, want := s.languages(), DefaultLanguages(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("languages() = %v, want %v", got, want)
	}
}

// TestXHRAcceptLanguage checks that a session's XHR sends Accept-Language
// matching navigator.languages, and that an author-set value wins.
func TestXHRAcceptLanguage(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{}
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			mu.Lock()
			got[req.URL.Path] = req.Header.Get("Accept-Language")
			mu.Unlock()
			return makeResponse(req, 200, "200 OK", "ok", http.Header{"Content-Type": {"text/plain"}}), nil
		}),
	}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.setLanguages([]string{"ja", "en-US", "en"})
	s.run([]Script{{Name: "inline", Source: `
		var a = new XMLHttpRequest();
		a.addEventListener("load", function() { console.log("a"); });
		a.open("get", "/default");
		a.send();
		var b = new XMLHttpRequest();
		b.addEventListener("load", function() { console.log("b"); });
		b.open("get", "/author");
		b.setRequestHeader("Accept-Language", "de");
		b.send();
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		l := logs.String()
		return strings.Contains(l, "log: a") && strings.Contains(l, "log: b")
	})
	mu.Lock()
	defer mu.Unlock()
	if want := "ja,en-US;q=0.9,en;q=0.8"; got["/default"] != want {
		t.Errorf("Accept-Language = %q, want %q", got["/default"], want)
	}
	if got["/author"] != "de" {
		t.Errorf("author Accept-Language = %q, want de", got["/author"])
	}
}

// TestFetchAcceptLanguage checks the same for fetch.
func TestFetchAcceptLanguage(t *testing.T) {
	var mu sync.Mutex
	var seen string
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			mu.Lock()
			seen = req.Header.Get("Accept-Language")
			mu.Unlock()
			return makeResponse(req, 200, "200 OK", "ok", http.Header{"Content-Type": {"text/plain"}}), nil
		}),
	}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.setLanguages([]string{"fr-FR", "fr", "en-US", "en"})
	s.run([]Script{{Name: "inline", Source: `
		fetch("/api").then(function() { console.log("done"); });
	`}})
	waitUntil(t, 2*time.Second, func() bool { return strings.Contains(logs.String(), "log: done") })
	mu.Lock()
	defer mu.Unlock()
	if want := "fr-FR,fr;q=0.9,en-US;q=0.8,en;q=0.7"; seen != want {
		t.Errorf("Accept-Language = %q, want %q", seen, want)
	}
}
