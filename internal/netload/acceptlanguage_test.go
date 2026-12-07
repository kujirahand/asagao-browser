package netload

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// TestLoadAcceptLanguage checks that Accept-Language (Issue #458) is
// sent for the main document and for subresources alike: the explicit
// value of the request or the Loader when given, the environment's
// default otherwise.
func TestLoadAcceptLanguage(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	record := func(path string, r *http.Request) {
		mu.Lock()
		seen[path] = r.Header.Get("Accept-Language")
		mu.Unlock()
	}
	get := func(path string) string {
		mu.Lock()
		defer mu.Unlock()
		return seen[path]
	}
	reset := func() {
		mu.Lock()
		seen = map[string]string{}
		mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		record("/page", r)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head><link rel="stylesheet" href="/style.css"></head><body><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		record("/style.css", r)
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, `p { color: red }`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		record("/img.png", r)
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const custom = "ja,en-US;q=0.9,en;q=0.8"
	ld := &Loader{AcceptLanguage: custom}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/page"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Fatalf("failed = %v, want none", doc.Failed)
	}
	for _, path := range []string{"/page", "/style.css", "/img.png"} {
		if got := get(path); got != custom {
			t.Errorf("Accept-Language for %s = %q, want %q", path, got, custom)
		}
	}

	// A per-request value wins over the Loader's.
	reset()
	doc2, err := ld.Load(context.Background(), Request{URL: srv.URL + "/page", AcceptLanguage: "fr"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc2.Cleanup()
	for _, path := range []string{"/page", "/style.css", "/img.png"} {
		if got := get(path); got != "fr" {
			t.Errorf("Accept-Language for %s = %q, want %q", path, got, "fr")
		}
	}

	// No configuration: the header resolved from the environment.
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "ja_JP.UTF-8")
	reset()
	doc3, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc3.Cleanup()
	want := scripting.AcceptLanguageHeader(scripting.ResolveLanguages(""))
	if want != "ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7" {
		t.Fatalf("resolved default = %q", want)
	}
	for _, path := range []string{"/page", "/style.css", "/img.png"} {
		if got := get(path); got != want {
			t.Errorf("Accept-Language for %s = %q, want %q", path, got, want)
		}
	}
}
