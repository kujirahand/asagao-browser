package netload

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A remote iframe document is fetched and localized: the parent's src
// becomes the saved file, the file holds the child's text, and the child's
// own subresources point at local files.
func TestLoadFetchesIframeDocument(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n dummy")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/parent.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!doctype html><html><body><p>parenttext</p><iframe src="/sub/child.html?id=7"></iframe></body></html>`))
		case "/sub/child.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!doctype html><html><body><p>childtext</p><img src="pic.png"><script src="app.js"></script></body></html>`))
		case "/sub/pic.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case "/sub/app.js":
			w.Header().Set("Content-Type", "application/javascript")
			w.Write([]byte(`var x = 1;`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc, err := (&Loader{}).Load(ctx, Request{URL: srv.URL + "/parent.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()

	abs := srv.URL + "/sub/child.html?id=7"
	frameName := frameFileName(abs)
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, `src="`+frameName+`"`) {
		t.Errorf("iframe src not rewritten to %s:\n%s", frameName, page)
	}
	if !strings.Contains(page, `data-asagao-src="`+abs+`"`) {
		t.Errorf("original frame URL not kept in data-asagao-src:\n%s", page)
	}
	child, err := os.ReadFile(filepath.Join(filepath.Dir(doc.Path), frameName))
	if err != nil {
		t.Fatalf("frame file not saved: %v", err)
	}
	cs := string(child)
	if !strings.Contains(cs, "childtext") {
		t.Errorf("frame file lacks the child text:\n%s", cs)
	}
	for _, u := range []string{srv.URL + "/sub/pic.png", srv.URL + "/sub/app.js"} {
		if !strings.Contains(cs, `"`+fileName(u)+`"`) {
			t.Errorf("child subresource %s not rewritten to %s:\n%s", u, fileName(u), cs)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(doc.Path), fileName(u))); err != nil {
			t.Errorf("child subresource %s not downloaded: %v", u, err)
		}
	}
	if len(doc.Failed) != 0 {
		t.Errorf("Failed = %v, want none", doc.Failed)
	}
}

// A frame that cannot be fetched does not fail the load; its src stays the
// absolute URL (an empty frame).
func TestLoadIframeFetchFailureLeavesAbsoluteSrc(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/parent.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!doctype html><html><body><p>parenttext</p><iframe src="/missing.html"></iframe></body></html>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc, err := (&Loader{}).Load(ctx, Request{URL: srv.URL + "/parent.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, `src="`+srv.URL+`/missing.html"`) {
		t.Errorf("failed frame should keep its absolute src:\n%s", page)
	}
	if strings.Contains(page, "data-asagao-src") {
		t.Errorf("failed frame should not get data-asagao-src:\n%s", page)
	}
	found := false
	for _, f := range doc.Failed {
		if f == srv.URL+"/missing.html" {
			found = true
		}
	}
	if !found {
		t.Errorf("Failed = %v, want it to list the frame URL", doc.Failed)
	}
}

// A non-HTML response is not treated as a frame document.
func TestLoadIframeNonHTMLIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/parent.html":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<!doctype html><html><body><iframe src="/data.json"></iframe></body></html>`))
		case "/data.json":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"a":1}`))
		}
	}))
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/parent.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), `src="`+srv.URL+`/data.json"`) {
		t.Errorf("non-HTML frame should keep its absolute src:\n%s", b)
	}
}

// A frame that embeds itself is fetched once and does not recurse.
func TestLoadIframeCycleTerminates(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><html><body><p>loop</p><iframe src="/self.html"></iframe></body></html>`))
	}))
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/self.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()
	if n := hits.Load(); n != 2 {
		t.Errorf("server hits = %d, want 2 (page + one frame fetch)", n)
	}
}

// The load-wide frame budget stops a page from fanning the loader out
// into an unbounded tree of distinct frame URLs. The per-document cap
// alone would allow 4 + 4*8 = 36 documents here (each document under
// its own cap); the shared budget stops the whole load at
// maxFrameDocuments.
func TestLoadFrameBudgetCapsFanOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch {
		case r.URL.Path == "/parent.html":
			var sb strings.Builder
			sb.WriteString(`<!doctype html><html><body>`)
			for i := 0; i < 4; i++ {
				fmt.Fprintf(&sb, `<iframe src="/mid?n=%d"></iframe>`, i)
			}
			sb.WriteString(`</body></html>`)
			w.Write([]byte(sb.String()))
		case r.URL.Path == "/mid":
			var sb strings.Builder
			sb.WriteString(`<!doctype html><html><body>`)
			for i := 0; i < 8; i++ {
				fmt.Fprintf(&sb, `<iframe src="/leaf?n=%s-%d"></iframe>`, r.URL.Query().Get("n"), i)
			}
			sb.WriteString(`</body></html>`)
			w.Write([]byte(sb.String()))
		default:
			w.Write([]byte(`<!doctype html><html><body><p>leaf</p></body></html>`))
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc, err := (&Loader{}).Load(ctx, Request{URL: srv.URL + "/parent.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()

	entries, err := os.ReadDir(filepath.Dir(doc.Path))
	if err != nil {
		t.Fatal(err)
	}
	frames := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "frame-") {
			frames++
		}
	}
	if frames != maxFrameDocuments {
		t.Errorf("fetched frame documents = %d, want the load-wide cap %d", frames, maxFrameDocuments)
	}
	if len(doc.Failed) != 0 {
		t.Errorf("frames past the budget are not failures, got %v", doc.Failed)
	}
}

// A frame whose response is not HTML (an image here) is not a load
// failure: the frame keeps its absolute src and Failed stays empty.
func TestLoadIframeNonHTMLIsNotAFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/parent.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!doctype html><html><body><iframe src="/pic.png"></iframe></body></html>`))
		case "/pic.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n dummy"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc, err := (&Loader{}).Load(ctx, Request{URL: srv.URL + "/parent.html"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("non-HTML frame recorded as failed: %v", doc.Failed)
	}
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `src="`+srv.URL+`/pic.png"`) {
		t.Errorf("non-HTML frame src should stay absolute:\n%s", b)
	}
}
