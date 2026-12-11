//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #572: href reflects as an absolute URL on a / link elements and
// document.baseURI exists, so new URL(link.href, document.baseURI) works.

func hrefLog(t *testing.T, docURL, html, script string) string {
	t.Helper()
	ts := newTestSessionURL(t, docURL, html)
	ts.run([]Script{{Name: "inline", Source: script}})
	ts.waitJob(t)
	return strings.TrimSpace(ts.logs.String())
}

func TestElementHrefReflection(t *testing.T) {
	html := `<html><head><link id="l1" href="https://cdn.example.org/a.ico"><link id="l2" href="/fav.ico"><link id="l3"></head>
<body><a id="a1" href="https://x.example.org/p">x</a><a id="a2" href="sub/page.html">y</a><a id="a3">z</a></body></html>`
	got := hrefLog(t, "https://example.com/dir/page.html", html, `
		var g = function(id) { return document.getElementById(id).href; };
		console.log(g("l1"), g("l2"), "[" + g("l3") + "]", g("a1"), g("a2"), "[" + g("a3") + "]");
	`)
	for _, want := range []string{
		"https://cdn.example.org/a.ico", "https://example.com/fav.ico", "[]",
		"https://x.example.org/p", "https://example.com/dir/sub/page.html",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "undefined") {
		t.Errorf("log %q contains undefined", got)
	}
}

func TestElementHrefResolvesAgainstBase(t *testing.T) {
	html := `<html><head><base href="https://example.com/app/"><link id="l" href="icon.png"></head><body><a id="a" href="../up">u</a></body></html>`
	got := hrefLog(t, "https://example.com/dir/page.html", html, `
		console.log(document.getElementById("l").href, document.getElementById("a").href, document.baseURI);
	`)
	want := "https://example.com/app/icon.png https://example.com/up https://example.com/app/"
	if !strings.Contains(got, want) {
		t.Errorf("log %q, want %q", got, want)
	}
}

func TestElementHrefSetter(t *testing.T) {
	html := `<html><body><a id="a" href="/old">u</a></body></html>`
	got := hrefLog(t, "https://example.com/dir/page.html", html, `
		var a = document.getElementById("a");
		a.href = "/new";
		console.log(a.getAttribute("href"), a.href);
	`)
	if !strings.Contains(got, "/new https://example.com/new") {
		t.Errorf("log %q, want attribute and resolved href updated", got)
	}
}

func TestDocumentBaseURI(t *testing.T) {
	got := hrefLog(t, "https://example.com/dir/page.html", `<html><body></body></html>`,
		`console.log(document.baseURI);`)
	if !strings.Contains(got, "https://example.com/dir/page.html") {
		t.Errorf("baseURI log %q, want the document URL", got)
	}
}

func TestGitHubFaviconSnippet(t *testing.T) {
	html := `<html><head><link class="js-site-favicon" rel="icon" href="/favicon.svg"></head><body></body></html>`
	got := hrefLog(t, "https://example.com/dir/page.html", html, `
		try {
			console.log(new URL(document.querySelector("link").href, document.baseURI).href);
		} catch (e) { console.log("ERR", String(e)); }
	`)
	if !strings.Contains(got, "https://example.com/favicon.svg") || strings.Contains(got, "ERR") {
		t.Errorf("log %q, want absolute favicon URL without error", got)
	}
}
