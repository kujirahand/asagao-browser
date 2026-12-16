package netload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// Issue #830: Asahi's genre thumbnails are lazysizes-style
// <img data-src="real.jpg" src="loading.jpg" class="lazyload" loading="lazy">.
// The loader used to localize only src, so every thumbnail rendered
// as the 160-byte placeholder and the real image was never fetched.

func dataSrcTestServer(t *testing.T, page string) (*httptest.Server, *int32, *int32) {
	t.Helper()
	var realHits, phHits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/real.png", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&realHits, 1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(lazyTestPNG)
	})
	mux.HandleFunc("/missing.png", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/loading.jpg", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&phHits, 1)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("placeholder"))
	})
	srv := httptest.NewServer(mux)
	return srv, &realHits, &phHits
}

func loadLocalizedHTML(t *testing.T, doc *Document) string {
	t.Helper()
	index, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	return string(index)
}

func TestDataSrcImageFetchedEager830(t *testing.T) {
	srv, realHits, _ := dataSrcTestServer(t,
		`<!doctype html><img data-src="/real.png" src="/loading.jpg" class="lazyload" data-sizes="auto" loading="lazy">`)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(realHits); got != 1 {
		t.Fatalf("real image hits = %d, want 1 (data-src must be fetched)", got)
	}
	realAbs := srv.URL + "/real.png"
	got := loadLocalizedHTML(t, doc)
	if want := `src="` + fileName(realAbs) + `"`; !strings.Contains(got, want) {
		t.Fatalf("localized HTML does not point src at the real image %s: %s", want, got)
	}
	// A lazysizes-style script that later swaps data-src into src
	// must land on the local file, not the remote URL.
	if want := `data-src="` + fileName(realAbs) + `"`; !strings.Contains(got, want) {
		t.Fatalf("localized HTML does not rewrite data-src to the local file %s: %s", want, got)
	}
}

func TestDataSrcOnlyImage830(t *testing.T) {
	srv, realHits, _ := dataSrcTestServer(t,
		`<!doctype html><img data-src="/real.png" class="lazyload">`)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(realHits); got != 1 {
		t.Fatalf("real image hits = %d, want 1", got)
	}
	realAbs := srv.URL + "/real.png"
	got := loadLocalizedHTML(t, doc)
	if want := `src="` + fileName(realAbs) + `"`; !strings.Contains(got, want) {
		t.Fatalf("localized HTML does not point src at the real image %s: %s", want, got)
	}
}

func TestDataSrcDeferredInLazyMode830(t *testing.T) {
	srv, realHits, _ := dataSrcTestServer(t,
		`<!doctype html><img data-src="/real.png" src="/loading.jpg" class="lazyload" loading="lazy">`)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/", LazyImages: true})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	realAbs := srv.URL + "/real.png"
	if got := atomic.LoadInt32(realHits); got != 0 {
		t.Fatalf("real image hits = %d, want 0 (deferred in lazy mode)", got)
	}
	if len(doc.Deferred) != 1 || doc.Deferred[0] != realAbs {
		t.Fatalf("Deferred = %#v, want [%q] (the data-src URL, not the placeholder)", doc.Deferred, realAbs)
	}
	got := loadLocalizedHTML(t, doc)
	if !strings.Contains(got, `data-asagao-lazy-src="`+realAbs+`"`) {
		t.Fatalf("localized HTML does not defer the data-src URL: %s", got)
	}
	if !strings.Contains(got, `src="asagao-lazy.png"`) {
		t.Fatalf("localized HTML does not use the lazy placeholder: %s", got)
	}
	// data-src must not keep the remote URL: a page script swapping
	// data-src into src would defeat the viewer's deferred fetch
	// (which only replaces the placeholder src).
	if strings.Contains(got, `data-src="/real.png"`) {
		t.Fatalf("localized HTML keeps the remote data-src on a deferred image: %s", got)
	}
}

func TestDataSrcFetchFailureFallsBackToSrc830(t *testing.T) {
	srv, _, phHits := dataSrcTestServer(t,
		`<!doctype html><img data-src="/missing.png" src="/loading.jpg" class="lazyload" loading="lazy">`)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := atomic.LoadInt32(phHits); got != 1 {
		t.Fatalf("placeholder hits = %d, want 1", got)
	}
	phAbs := srv.URL + "/loading.jpg"
	got := loadLocalizedHTML(t, doc)
	if want := `src="` + fileName(phAbs) + `"`; !strings.Contains(got, want) {
		t.Fatalf("localized HTML does not fall back to src image %s: %s", want, got)
	}
	// The failed data-src must not survive either: a page script
	// swapping it into src would undo the fallback.
	if want := `data-src="` + fileName(phAbs) + `"`; !strings.Contains(got, want) {
		t.Fatalf("localized HTML keeps the failed data-src: %s", got)
	}
}
