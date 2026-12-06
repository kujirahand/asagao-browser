//go:build asagao_js

package scripting

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDocumentCookieBasicAndExpiry(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/app/page", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("empty", JSON.stringify(document.cookie));
		document.cookie = "a=1; path=/";
		document.cookie = "b=hello; path=/app";
		document.cookie = "other=x; path=/other";
		document.cookie = "secret=1; HttpOnly"; // must be ignored by JS
		console.log("set", document.cookie);

		// overwrite a
		document.cookie = "a=2; path=/";
		console.log("updated", document.cookie);

		// delete b via Max-Age=0
		document.cookie = "b=; path=/app; max-age=0";
		console.log("deleted-b", document.cookie);

		// timed cookie
		document.cookie = "temp=yes; path=/; max-age=10";
		console.log("with-temp", document.cookie);
	`}})
	ts.waitJob(t)

	ts.clk.Advance(11 * time.Second)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("after-expire", document.cookie);
	`}})
	ts.waitJob(t)

	got := ts.logs.String()
	for _, want := range []string{
		`log: empty ""`,
		`log: set a=1; b=hello`,
		`log: updated a=2; b=hello`,
		`log: deleted-b a=2`,
		`log: with-temp a=2; temp=yes`,
		`log: after-expire a=2`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestDocumentCookieSharedWithHTTPJar(t *testing.T) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("https://example.com/")
	jar.SetCookies(u, []*http.Cookie{{Name: "srv", Value: "from-server", Path: "/", HttpOnly: true}})

	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.setHTTPClient(&http.Client{Jar: jar})
	ts.run([]Script{{Name: "inline", Source: `
		console.log("initial", document.cookie === "");
		cookieStore.get("srv").then(function(cookie) { console.log("cookie-store", cookie === null); });
		document.cookie = "cli=from-js; path=/";
		console.log("after-js", document.cookie);
	`}})
	ts.waitJob(t)

	got := ts.logs.String()
	if !strings.Contains(got, "log: initial true") || !strings.Contains(got, "log: cookie-store true") {
		t.Fatalf("expected HttpOnly cookie to stay hidden:\n%s", got)
	}
	if !strings.Contains(got, "cli=from-js") {
		t.Fatalf("expected js cookie in document.cookie:\n%s", got)
	}
	// Verify jar also received cli=from-js
	found := false
	for _, c := range jar.Cookies(u) {
		if c.Name == "cli" && c.Value == "from-js" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected http.CookieJar to receive cookie written via document.cookie")
	}
}

func TestCookieStoreAPI(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/sub/index.html", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("inst", cookieStore instanceof CookieStore);
		var events = [];
		cookieStore.addEventListener("change", function(e) {
			events.push("ch:" + e.changed.map(function(c){return c.name+"="+c.value;}).join(",") +
				"|del:" + e.deleted.map(function(c){return c.name;}).join(","));
		});

		cookieStore.set("theme", "dark").then(function() {
			return cookieStore.set({ name: "lang", value: "ja", path: "/", sameSite: "strict" });
		}).then(function() {
			return cookieStore.get("lang");
		}).then(function(c) {
			console.log("get-lang", c.name, c.value, c.path, c.sameSite);
			return cookieStore.getAll();
		}).then(function(all) {
			console.log("all-count", all.length);
			console.log("doc-cookie", document.cookie);
			return cookieStore.delete("theme");
		}).then(function() {
			return cookieStore.get("theme");
		}).then(function(missing) {
			console.log("after-del", missing);
			console.log("events", events.join(" ; "));
		});
	`}})
	ts.waitJob(t)

	got := ts.logs.String()
	for _, want := range []string{
		"log: inst true",
		"log: get-lang lang ja / strict",
		"log: all-count 2",
		"log: doc-cookie theme=dark; lang=ja",
		"log: after-del null",
		"log: events ch:theme=dark|del: ; ch:lang=ja|del: ; ch:|del:theme",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestCookieStoreCrossOriginURLRejected(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/app/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		cookieStore.set({ name: "mine", value: "1" }).then(function() {
			return cookieStore.getAll({ url: "https://other.example/" });
		}).then(function(list) {
			console.log("cross-origin accepted", list.length);
		}).catch(function(e) {
			console.log("cross-origin", e.name);
			return cookieStore.getAll({ url: "https://example.com/app/x" });
		}).then(function(list) {
			if (list) {
				console.log("same-origin", list.length, list[0].name);
			}
		});
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	if !strings.Contains(got, "log: cross-origin TypeError") {
		t.Fatalf("cross-origin cookieStore URL not rejected:\n%s", got)
	}
	if !strings.Contains(got, "log: same-origin 1 mine") {
		t.Fatalf("same-origin cookieStore URL failed:\n%s", got)
	}
}
