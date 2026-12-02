//go:build asagao_js

package scripting

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCacheStorageAndCacheBasic(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/app/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		console.log("inst", caches instanceof CacheStorage);
		caches.open("v1").then(function(cache) {
			console.log("cache-inst", cache instanceof Cache);
			return cache.put("/data.json?v=1", {
				status: 200,
				statusText: "OK",
				headers: { "Content-Type": "application/json" },
				body: '{"x":42}'
			}).then(function() { return cache; });
		}).then(function(cache) {
			return caches.has("v1").then(function(has) {
				console.log("has-v1", has);
				return cache.match("/data.json?v=1");
			}).then(function(res) {
				return res.json();
			}).then(function(data) {
				console.log("matched-json", data.x);
				return cache.match("/data.json", { ignoreSearch: true });
			}).then(function(res2) {
				return res2.text();
			}).then(function(txt) {
				console.log("ignore-search", txt);
				return caches.match("/data.json?v=1");
			}).then(function(res3) {
				return res3.text();
			}).then(function(txt) {
				console.log("global-match", txt);
				return cache.keys();
			}).then(function(ks) {
				console.log("cache-keys", ks.length, ks[0].url);
				return caches.keys();
			}).then(function(names) {
				console.log("cache-names", names.join(","));
				return cache.delete("/data.json?v=1");
			}).then(function(del) {
				console.log("deleted-entry", del);
				return caches.delete("v1");
			}).then(function(delCache) {
				console.log("deleted-cache", delCache);
				return caches.has("v1");
			}).then(function(hasAfter) {
				console.log("has-after", hasAfter);
			});
		});
	`}})
	ts.waitJob(t)

	got := ts.logs.String()
	for _, want := range []string{
		"log: inst true",
		"log: cache-inst true",
		"log: has-v1 true",
		"log: matched-json 42",
		`log: ignore-search {"x":42}`,
		`log: global-match {"x":42}`,
		"log: cache-keys 1 https://example.com/data.json?v=1",
		"log: cache-names v1",
		"log: deleted-entry true",
		"log: deleted-cache true",
		"log: has-after false",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestCacheWithFetchAndAddAll(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/a.txt":
			return makeResponse(req, 200, "200 OK", "alpha", http.Header{"Content-Type": {"text/plain"}}), nil
		case "/b.txt":
			return makeResponse(req, 200, "200 OK", "beta", http.Header{"Content-Type": {"text/plain"}}), nil
		default:
			return makeResponse(req, 404, "404 Not Found", "nope", nil), nil
		}
	})}
	s, logs := fetchSession(t, client, `<html><body></body></html>`)
	s.run([]Script{{Name: "inline", Source: `
		caches.open("assets").then(function(cache) {
			return fetch("/a.txt").then(function(res) {
				var cloned = res.clone();
				return cache.put("/a.txt", cloned).then(function() { return res.text(); });
			}).then(function(origText) {
				console.log("orig", origText);
				return cache.addAll(["/b.txt", "/missing"]).catch(function() {
					return cache.match("/b.txt");
				}).then(function(missing) {
					console.log("failed-batch", missing === undefined);
					return cache.addAll(["/b.txt"]);
				});
			}).then(function() {
				return cache.matchAll();
			}).then(function(all) {
				console.log("all-len", all.length);
				return Promise.all(all.map(function(r) { return r.text(); }));
			}).then(function(texts) {
				console.log("cached-texts", texts.join(","));
			});
		}).catch(function(e) { console.log("err", e); });
	`}})
	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: cached-texts ")
	})
	got := logs.String()
	for _, want := range []string{
		"log: orig alpha",
		"log: failed-batch true",
		"log: all-len 2",
		"log: cached-texts alpha,beta",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestCacheAddAllBatchCapAndVary(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/app/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		caches.open("v").then(function(cache) {
			return cache.addAll({ length: 1000000000 }).then(function() {
				console.log("addall accepted");
			}).catch(function(e) {
				console.log("addall", e.name);
			}).then(function() { return cache; });
		}).then(function(cache) {
			return cache.put(new Request("/lang", { headers: { "Accept-Language": "en" } }),
				new Response("hello", { headers: { "Vary": "Accept-Language" } }))
			.then(function() { return cache; });
		}).then(function(cache) {
			return cache.match(new Request("/lang", { headers: { "Accept-Language": "ja" } }))
			.then(function(res) {
				console.log("vary-ja", res === undefined ? "miss" : "hit");
				return cache.match(new Request("/lang", { headers: { "Accept-Language": "en" } }));
			}).then(function(res2) {
				console.log("vary-en", res2 === undefined ? "miss" : "hit");
				return cache.match(new Request("/lang", { headers: { "Accept-Language": "ja" } }), { ignoreVary: true });
			}).then(function(res3) {
				console.log("vary-ignored", res3 === undefined ? "miss" : "hit");
			});
		});
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: addall TypeError",
		"log: vary-ja miss",
		"log: vary-en hit",
		"log: vary-ignored hit",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
