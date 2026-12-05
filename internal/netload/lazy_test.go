package netload

import (
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

var lazyTestPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x04, 0x00, 0x00, 0x00, 0xb5, 0x1c, 0x0c,
	0x02, 0x00, 0x00, 0x00, 0x0b, 0x49, 0x44, 0x41,
	0x54, 0x78, 0xda, 0x63, 0x64, 0x60, 0x60, 0x00,
	0x00, 0x00, 0x06, 0x00, 0x02, 0x30, 0x81, 0xd0,
	0x2f, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
	0x44, 0xae, 0x42, 0x60, 0x82,
}

func lazyTestServer(t *testing.T) (*httptest.Server, *int32, *int32) {
	t.Helper()

	var eagerHits int32
	var lazyHits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><img src="/eager.png"><img loading="lazy" src="/lazy.png">`))
	})
	mux.HandleFunc("/eager.png", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&eagerHits, 1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(lazyTestPNG)
	})
	mux.HandleFunc("/lazy.png", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&lazyHits, 1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(lazyTestPNG)
	})
	return httptest.NewServer(mux), &eagerHits, &lazyHits
}

func TestLazyImagesDeferredNotFetched(t *testing.T) {
	srv, eagerHits, lazyHits := lazyTestServer(t)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		URL:        srv.URL + "/",
		LazyImages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	lazyAbs := srv.URL + "/lazy.png"
	if got := atomic.LoadInt32(eagerHits); got != 1 {
		t.Fatalf("eager image hits = %d, want 1", got)
	}
	if got := atomic.LoadInt32(lazyHits); got != 0 {
		t.Fatalf("lazy image hits = %d, want 0", got)
	}
	if len(doc.Deferred) != 1 || doc.Deferred[0] != lazyAbs {
		t.Fatalf("Deferred = %#v, want [%q]", doc.Deferred, lazyAbs)
	}

	index, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(index)
	if !strings.Contains(got, `src="asagao-lazy.png"`) {
		t.Fatalf("localized HTML does not contain lazy placeholder: %s", got)
	}
	if !strings.Contains(got, `data-asagao-lazy-src="`+lazyAbs+`"`) {
		t.Fatalf("localized HTML does not contain deferred URL: %s", got)
	}
	ph, err := os.Open(filepath.Join(filepath.Dir(doc.Path), lazyPlaceholderName))
	if err != nil {
		t.Fatalf("lazy placeholder missing: %v", err)
	}
	defer ph.Close()
	cfg, err := png.DecodeConfig(ph)
	if err != nil {
		t.Fatalf("lazy placeholder is not a PNG: %v", err)
	}
	if cfg.Width != 300 || cfg.Height != 150 {
		t.Fatalf("lazy placeholder size = %dx%d, want 300x150 (default replaced-element size)", cfg.Width, cfg.Height)
	}
}

func TestLazyImagesFetchDeferred(t *testing.T) {
	srv, _, lazyHits := lazyTestServer(t)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		URL:        srv.URL + "/",
		LazyImages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	lazyAbs := srv.URL + "/lazy.png"
	name, err := doc.FetchDeferred(lazyAbs)
	if err != nil {
		t.Fatal(err)
	}
	if want := fileName(lazyAbs); name != want {
		t.Fatalf("FetchDeferred name = %q, want %q", name, want)
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(doc.Path), name))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != string(lazyTestPNG) {
		t.Fatal("deferred image contents differ")
	}
	if got := atomic.LoadInt32(lazyHits); got != 1 {
		t.Fatalf("lazy image hits = %d, want 1", got)
	}

	again, err := doc.FetchDeferred(lazyAbs)
	if err != nil {
		t.Fatal(err)
	}
	if again != name {
		t.Fatalf("second FetchDeferred name = %q, want %q", again, name)
	}
	if got := atomic.LoadInt32(lazyHits); got != 1 {
		t.Fatalf("lazy image hits after second fetch = %d, want 1", got)
	}
}

func TestLazyImagesDisabledByDefault(t *testing.T) {
	srv, _, lazyHits := lazyTestServer(t)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(lazyHits); got != 1 {
		t.Fatalf("lazy image hits = %d, want 1", got)
	}
	if len(doc.Deferred) != 0 {
		t.Fatalf("Deferred = %#v, want empty", doc.Deferred)
	}
}

func TestLazyImagesCaseInsensitive(t *testing.T) {
	var lazyHits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<img loading="LAZY" src="/lazy.png">`))
	})
	mux.HandleFunc("/lazy.png", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&lazyHits, 1)
		_, _ = w.Write(lazyTestPNG)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		URL:        srv.URL + "/",
		LazyImages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(&lazyHits); got != 0 {
		t.Fatalf("lazy image hits = %d, want 0", got)
	}
	if want := srv.URL + "/lazy.png"; len(doc.Deferred) != 1 || doc.Deferred[0] != want {
		t.Fatalf("Deferred = %#v, want [%q]", doc.Deferred, want)
	}
}

func TestFetchDeferredUnavailable(t *testing.T) {
	if _, err := (&Document{}).FetchDeferred("https://example.test/image.png"); err == nil {
		t.Fatal("FetchDeferred returned nil error without a deferred fetcher")
	}
}

func TestFetchDeferredAfterLoadContextCancel(t *testing.T) {
	srv, _, lazyHits := lazyTestServer(t)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	doc, err := (&Loader{}).Load(ctx, Request{
		URL:        srv.URL + "/",
		LazyImages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	cancel()

	// The load's context is gone, but a deferred fetch is a new
	// request on the document's lifetime and must still work.
	if _, err := doc.FetchDeferred(srv.URL + "/lazy.png"); err != nil {
		t.Fatalf("FetchDeferred after cancel: %v", err)
	}
	if got := atomic.LoadInt32(lazyHits); got != 1 {
		t.Fatalf("lazy image hits = %d, want 1", got)
	}
}

func TestLazyImageAlsoEagerElsewhere(t *testing.T) {
	// The same URL used by an eager <img> and a lazy <img>: the
	// eager copy is downloaded once, and the lazy element points
	// at that file instead of being deferred.
	var hits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><img src="/shared.png"><img loading="lazy" src="/shared.png">`))
	})
	mux.HandleFunc("/shared.png", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(lazyTestPNG)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		URL:        srv.URL + "/",
		LazyImages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("shared image hits = %d, want 1", got)
	}
	if len(doc.Deferred) != 0 {
		t.Fatalf("Deferred = %v, want empty", doc.Deferred)
	}
	index, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(index)
	if strings.Contains(got, "data-asagao-lazy-src") {
		t.Fatalf("localized HTML defers an eagerly downloaded image: %s", got)
	}
	if strings.Contains(got, `src="asagao-lazy.png"`) {
		t.Fatalf("localized HTML uses the placeholder for a downloaded image: %s", got)
	}
}
