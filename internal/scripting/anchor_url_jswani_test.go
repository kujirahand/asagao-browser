//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// checkLog fails when the log lacks a wanted fragment or reports
// undefined / an error.
func checkLog(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("log %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "undefined") || strings.Contains(got, "ERR") {
		t.Errorf("log %q contains undefined or ERR", got)
	}
}

func TestAnchorURLPartsAfterSetAttribute(t *testing.T) {
	got := hrefLog(t, "https://www.rakuten.co.jp/", `<html><body></body></html>`, `
		var a = document.createElement("a");
		a.setAttribute("href", "https://www.rakuten.co.jp/search/?q=x#frag");
		console.log("pathname=[" + a.pathname + "] host=[" + a.host + "] protocol=[" + a.protocol + "] search=[" + a.search + "] hash=[" + a.hash + "]");
		var b = document.createElement("a");
		b.setAttribute("href", "https://user:pass@www.rakuten.co.jp:8080/search/?q=x#frag");
		console.log("P=[" + b.protocol + "] H=[" + b.host + "] N=[" + b.hostname + "] O=[" + b.port + "] A=[" + b.pathname + "] S=[" + b.search + "] F=[" + b.hash + "] R=[" + b.origin + "] U=[" + b.username + "] W=[" + b.password + "]");
	`)
	checkLog(t, got,
		"pathname=[/search/] host=[www.rakuten.co.jp] protocol=[https:] search=[?q=x] hash=[#frag]",
		"P=[https:] H=[www.rakuten.co.jp:8080] N=[www.rakuten.co.jp] O=[8080] A=[/search/] S=[?q=x] F=[#frag] R=[https://www.rakuten.co.jp:8080] U=[user] W=[pass]",
	)
}

func TestAnchorURLPartsFromHrefAssignmentRelative(t *testing.T) {
	got := hrefLog(t, "https://example.com/dir/page.html", `<html><body></body></html>`, `
		var a = document.createElement("a");
		a.href = "sub/page.html?y=1#sec";
		console.log(a.href, "A=[" + a.pathname + "] S=[" + a.search + "] F=[" + a.hash + "] H=[" + a.host + "]");
	`)
	checkLog(t, got,
		"https://example.com/dir/sub/page.html?y=1#sec",
		"A=[/dir/sub/page.html] S=[?y=1] F=[#sec] H=[example.com]",
	)
}

func TestAnchorURLPartsInDocument(t *testing.T) {
	got := hrefLog(t, "https://example.com/", `<html><body><a id="a" href="https://x.example.org:8443/p?q=1#h">x</a></body></html>`, `
		var a = document.getElementById("a");
		console.log("P=[" + a.protocol + "] H=[" + a.host + "] N=[" + a.hostname + "] O=[" + a.port + "] A=[" + a.pathname + "] S=[" + a.search + "] F=[" + a.hash + "] R=[" + a.origin + "]");
	`)
	checkLog(t, got,
		"P=[https:] H=[x.example.org:8443] N=[x.example.org] O=[8443] A=[/p] S=[?q=1] F=[#h] R=[https://x.example.org:8443]",
	)
}

func TestAnchorURLPartsNoHref(t *testing.T) {
	got := hrefLog(t, "https://example.com/dir/", `<html><body><a id="a">x</a></body></html>`, `
		var props = ["href", "protocol", "host", "hostname", "port", "pathname", "search", "hash", "origin", "username", "password"];
		var els = [document.getElementById("a"), document.createElement("a")];
		for (var i = 0; i < els.length; i++) {
			var s = "";
			for (var j = 0; j < props.length; j++) { s += "[" + els[i][props[j]] + "]"; }
			console.log("E" + i + s);
			try { console.log("charAt=[" + els[i].pathname.charAt(0) + "]"); } catch (e) { console.log("ERR", String(e)); }
		}
	`)
	empty := strings.Repeat("[]", 11)
	checkLog(t, got, "E0"+empty, "E1"+empty, "charAt=[]")
}

func TestAnchorURLAxiosPattern743(t *testing.T) {
	got := hrefLog(t, "https://www.rakuten.co.jp/", `<html><body></body></html>`, `
		var t = document.createElement("a");
		t.setAttribute("href", "/search/");
		try { console.log("/" === t.pathname.charAt(0) ? "SLASH-OK" : "NO-SLASH"); } catch (e) { console.log("ERR", String(e)); }
		var u = document.createElement("a");
		u.setAttribute("href", "https://www.rakuten.co.jp/ranking/");
		try { console.log("/" === u.pathname.charAt(0) ? "SLASH-OK2" : "NO-SLASH2"); } catch (e) { console.log("ERR", String(e)); }
	`)
	checkLog(t, got, "SLASH-OK", "SLASH-OK2")
}

func TestAnchorURLPartsSetters(t *testing.T) {
	got := hrefLog(t, "https://example.com/", `<html><body></body></html>`, `
		var a = document.createElement("a");
		a.setAttribute("href", "https://example.com/old?a=1#old");
		a.pathname = "/new";
		a.search = "?z=2";
		a.hash = "#newfrag";
		console.log("HREF1=" + a.href);
		a.host = "other.example:9090";
		console.log("HOST=[" + a.hostname + "] PORT=[" + a.port + "]");
		a.port = "";
		console.log("HREF2=" + a.href);
		var b = document.createElement("a");
		b.pathname = "/x";
		console.log("NOHREF=[" + b.href + "]");
	`)
	checkLog(t, got,
		"HREF1=https://example.com/new?z=2#newfrag",
		"HOST=[other.example] PORT=[9090]",
		"HREF2=https://other.example/new?z=2#newfrag",
		"NOHREF=[]",
	)
}

func TestAnchorURLPathnameSetterNoDoubleEncode(t *testing.T) {
	got := hrefLog(t, "https://example.com/", `<html><body><a id="a" href="https://example.com/dir/page.html">x</a></body></html>`, `
		var a = document.getElementById("a");
		a.pathname = "/a%20b";
		console.log("HREF=" + a.href + " PATH=[" + a.pathname + "]");
	`)
	checkLog(t, got, "HREF=https://example.com/a%20b PATH=[/a%20b]")
}

func TestAnchorURLHashSetterNoDoubleEncode(t *testing.T) {
	got := hrefLog(t, "https://example.com/", `<html><body><a id="a" href="https://example.com/dir/page.html">x</a></body></html>`, `
		var a = document.getElementById("a");
		a.hash = "#x%20y";
		console.log("HREF=" + a.href + " HASH=[" + a.hash + "]");
	`)
	checkLog(t, got, "HREF=https://example.com/dir/page.html#x%20y HASH=[#x%20y]")
}

func TestAnchorURLPortSetterValidation(t *testing.T) {
	got := hrefLog(t, "https://example.com/", `<html><body><a id="a" href="https://example.com/dir/page.html">x</a></body></html>`, `
		var a = document.getElementById("a");
		a.port = "abc";
		console.log("ABC=" + a.href + ";");
		a.port = "99999";
		console.log("BIG=" + a.href + ";");
		a.port = "443";
		console.log("DEF=" + a.href + ";");
		a.port = "8080";
		console.log("SET=" + a.href + " PORT=[" + a.port + "]");
		a.port = "";
		console.log("CLR=" + a.href + " PORT=[" + a.port + "]");
	`)
	checkLog(t, got,
		"ABC=https://example.com/dir/page.html;",
		"BIG=https://example.com/dir/page.html;",
		"DEF=https://example.com/dir/page.html;",
		"SET=https://example.com:8080/dir/page.html PORT=[8080]",
		"CLR=https://example.com/dir/page.html PORT=[]",
	)
}

func TestAnchorURLEmptyHrefResolvesToDocument(t *testing.T) {
	got := hrefLog(t, "https://example.com/dir/page.html", `<html><body><a id="a" href="">x</a></body></html>`, `
		var a = document.getElementById("a");
		console.log("A=[" + a.pathname + "] H=[" + a.host + "] O=[" + a.origin + "]");
	`)
	checkLog(t, got, "A=[/dir/page.html] H=[example.com] O=[https://example.com]")
}

func TestAreaURLParts(t *testing.T) {
	got := hrefLog(t, "https://example.org/", `<html><body><map name="m"><area id="r" href="https://example.com/map?x=1"></map></body></html>`, `
		var r = document.getElementById("r");
		console.log("A=[" + r.pathname + "] H=[" + r.host + "] P=[" + r.protocol + "] S=[" + r.search + "]");
	`)
	checkLog(t, got, "A=[/map] H=[example.com] P=[https:] S=[?x=1]")
}
