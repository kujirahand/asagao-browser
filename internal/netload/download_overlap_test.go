package netload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestDownloadOverlapsStylesheetAndImages proves the stylesheet and a
// document image are fetched concurrently: the stylesheet handler
// blocks until the image request has arrived, so a serialized
// (stylesheets first) implementation cannot finish in time.
func TestDownloadOverlapsStylesheetAndImages(t *testing.T) {
	imgStarted := make(chan struct{})
	var once sync.Once
	png := []byte("\x89PNG\r\n\x1a\n dummy")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<!doctype html><html><head><link rel="stylesheet" href="/a.css"></head><body><img src="/one.png"></body></html>`))
		case "/a.css":
			select {
			case <-imgStarted:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "text/css")
			w.Write([]byte(`body{background:url(/two.png)}`))
		case "/one.png":
			once.Do(func() { close(imgStarted) })
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case "/two.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc, err := (&Loader{}).Load(ctx, Request{URL: srv.URL + "/page.html"})
	if err != nil {
		t.Fatalf("Load did not complete (fetches serialized?): %v", err)
	}
	defer doc.Cleanup()
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, fileName(srv.URL+"/one.png")) {
		t.Errorf("img not localized: %s", page)
	}
	if !strings.Contains(page, fileName(srv.URL+"/two.png")) {
		t.Errorf("css url() image not localized: %s", page)
	}
}
