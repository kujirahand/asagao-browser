//go:build asagao_js

package scripting

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHeadersRequestResponseAndFormData(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/app/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		// Headers
		var h = new Headers({ "X-One": "1" });
		h.append("x-one", "2");
		h.set("X-Two", "two");
		console.log("hdr", h instanceof Headers, h.get("X-ONE"), h.has("x-two"), [...h.keys()].join(","));
		h.delete("x-two");
		console.log("hdr-del", h.has("x-two"));

		// Request
		var req = new Request("/api/items", {
			method: "post",
			headers: h,
			body: JSON.stringify({ ok: true })
		});
		console.log("req", req instanceof Request, req.method, req.url, req.headers instanceof Headers, req.headers.get("x-one"));

		// Response
		var resp = new Response("hello", { status: 201, statusText: "Created", headers: { "X-R": "v" } });
		console.log("resp", resp instanceof Response, resp.status, resp.ok, resp.headers.get("x-r"));
		var jresp = Response.json({ n: 7 }, { status: 202 });
		console.log("jresp", jresp.status, jresp.headers.get("content-type"));
		var redir = Response.redirect("/next", 301);
		console.log("redir", redir.status, redir.headers.get("location"));

		// FormData
		var fd = new FormData();
		fd.append("a", "1");
		fd.append("a", "2");
		fd.set("b", "3");
		console.log("fd", fd instanceof FormData, fd.get("a"), fd.getAll("a").join(","), fd.has("b"));

		Promise.all([req.json(), resp.text(), jresp.json()]).then(function(res) {
			console.log("bodies", res[0].ok, res[1], res[2].n);
		});
	`}})

	waitUntil(t, 2*time.Second, func() bool {
		return strings.Contains(ts.logs.String(), "log: bodies ")
	})

	got := ts.logs.String()
	for _, want := range []string{
		"log: hdr true 1, 2 true x-one,x-two",
		"log: hdr-del false",
		"log: req true POST https://example.com/api/items true 1, 2",
		"log: resp true 201 true v",
		"log: jresp 202 application/json",
		"log: redir 301 https://example.com/next",
		"log: fd true 1 1,2 true",
		"log: bodies true hello 7",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestFetchWithFormDataBlobStreamAndAbort(t *testing.T) {
	var seenCT string
	var seenBody string
	blockCh := make(chan struct{})
	defer close(blockCh)

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/upload":
			seenCT = req.Header.Get("Content-Type")
			b, _ := io.ReadAll(req.Body)
			seenBody = string(b)
			return makeResponse(req, 200, "200 OK", "uploaded", http.Header{"Content-Type": {"text/plain"}, "Set-Cookie": {"sid=private; HttpOnly"}}), nil
		case "/slow":
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-blockCh:
				return makeResponse(req, 200, "200 OK", "late", nil), nil
			}
		default:
			return makeResponse(req, 404, "404 Not Found", "nope", nil), nil
		}
	})}
	s, logs := fetchSession(t, client, `<html><body></body></html>`)
	s.run([]Script{{Name: "inline", Source: `
		// Pre-aborted signal
		var ac0 = new AbortController();
		var abortFired = false;
		ac0.signal.addEventListener("abort", function() { abortFired = true; });
		ac0.abort();
		console.log("ac0", ac0.signal.aborted, abortFired, ac0.signal.reason.name);

		fetch("/upload", { signal: ac0.signal }).catch(function(e) {
			console.log("pre-aborted", e.name);
		});

		// In-flight abort
		var ac1 = new AbortController();
		fetch("/slow", { signal: ac1.signal }).catch(function(e) {
			console.log("inflight-aborted", e.name);
		});
		setTimeout(function() { ac1.abort(); }, 10);

		// FormData upload + Response.blob() / Response.body
		var fd = new FormData();
		fd.append("field", "val");
		fd.append("file", new File(["abc"], "a.txt", { type: "text/plain" }));
		fetch(new Request("/upload", { method: "POST", body: fd })).then(function(r) {
			console.log("resp-types", r instanceof Response, r.headers instanceof Headers, r.body instanceof ReadableStream);
			console.log("filtered-headers", new Headers(r.headers).has("Set-Cookie"));
			return r.blob();
		}).then(function(bl) {
			return bl.text();
		}).then(function(txt) {
			console.log("upload-res", txt);
		});
	`}})

	// Advance fake clock to trigger ac1.abort()
	time.Sleep(20 * time.Millisecond)
	s.clk.(*fakeClock).Advance(20 * time.Millisecond)

	waitUntil(t, 2*time.Second, func() bool {
		l := logs.String()
		return strings.Contains(l, "log: upload-res ") && strings.Contains(l, "log: inflight-aborted ")
	})

	got := logs.String()
	for _, want := range []string{
		"log: ac0 true true AbortError",
		"log: pre-aborted AbortError",
		"log: inflight-aborted AbortError",
		"log: resp-types true true true",
		"log: upload-res uploaded",
		"log: filtered-headers false",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if !strings.HasPrefix(seenCT, "multipart/form-data; boundary=") {
		t.Errorf("Content-Type = %q, want multipart/form-data", seenCT)
	}
	if !strings.Contains(seenBody, `name="field"`) || !strings.Contains(seenBody, `filename="a.txt"`) {
		t.Errorf("unexpected multipart body:\n%s", seenBody)
	}
}

func TestResponseBodyConsumption(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/", "<html></html>")
	ts.run([]Script{{Name: "inline", Source: `
		(async () => {
			const r = new Response("hello");
			const reader = r.body.getReader();
			console.log("locked", r.bodyUsed);
			try { r.clone(); } catch (e) { console.log("clone", e.name); }
			try { await r.text(); } catch (e) { console.log("locked-text", e.name); }
			await reader.read();
			reader.releaseLock();
			console.log("read", r.bodyUsed);
			try { await r.text(); } catch (e) { console.log("read-text", e.name); }
			const consumed = new Response("hello");
			const stream = consumed.body;
			await consumed.text();
			console.log("consumed", (await stream.getReader().read()).done);
		})();
	`}})
	ts.waitJob(t)
	for _, want := range []string{"locked false", "clone TypeError", "locked-text TypeError", "read true", "read-text TypeError", "consumed true"} {
		if !strings.Contains(ts.logs.String(), "log: "+want) {
			t.Errorf("missing %q in logs:\n%s", want, ts.logs.String())
		}
	}
}

func TestRequestBodyUsedSharingAndFormDataType(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       io.NopCloser(strings.NewReader("a=1")),
			Request:    req,
		}, nil
	})}
	ts, logs := fetchSession(t, client, `<html><body></body></html>`)
	_ = ts
	ts.run([]Script{{Name: "inline", Source: `
		var req = new Request("/submit", { method: "POST", body: "hello" });
		req.text().then(function(t) {
			console.log("req-text", t, req.bodyUsed);
			return fetch(req);
		}).then(function() {
			console.log("fetch-after-consume accepted");
		}).catch(function(e) {
			console.log("fetch-after-consume", e.name);
		}).then(function() {
			var req2 = new Request("/submit", { method: "POST", body: "world" });
			return fetch(req2).then(function(res) {
				console.log("after-fetch bodyUsed", req2.bodyUsed);
				return res.formData();
			});
		}).then(function() {
			console.log("formdata-plaintext accepted");
		}).catch(function(e) {
			console.log("formdata-plaintext", e.name);
		}).then(function() {
			var req3 = new Request("/x", { method: "POST", body: "z" });
			var req4 = new Request(req3);
			console.log("ctor-consumes", req3.bodyUsed, req4.bodyUsed);
			try {
				var req5 = new Request(req3);
				console.log("ctor-after-consume accepted");
			} catch (e) {
				console.log("ctor-after-consume", e.name);
			}
		});
	`}})
	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(logs.String(), "log: ctor-after-consume ")
	})
	got := logs.String()
	for _, want := range []string{
		"log: req-text hello true",
		"log: fetch-after-consume TypeError",
		"log: after-fetch bodyUsed true",
		"log: formdata-plaintext TypeError",
		"log: ctor-consumes true false",
		"log: ctor-after-consume TypeError",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
