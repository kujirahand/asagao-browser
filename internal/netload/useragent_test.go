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

// TestLoadUserAgent checks that a configured User-Agent (Issue #393)
// is sent for the main document and for subresources alike, and that
// an unconfigured load sends scripting.DefaultUserAgent.
func TestLoadUserAgent(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	record := func(path string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			seen[path] = r.UserAgent()
			mu.Unlock()
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		record("/page")(w, r)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head><link rel="stylesheet" href="/style.css"></head><body><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		record("/style.css")(w, r)
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, `p { color: red }`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		record("/img.png")(w, r)
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const custom = "CustomBrowser/1.0 (asagao test)"
	ld := &Loader{UserAgent: custom}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/page"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Fatalf("failed = %v, want none", doc.Failed)
	}
	for _, path := range []string{"/page", "/style.css", "/img.png"} {
		if got := seen[path]; got != custom {
			t.Errorf("User-Agent for %s = %q, want %q", path, got, custom)
		}
	}

	// A per-request User-Agent wins over the Loader's.
	mu.Lock()
	seen = map[string]string{}
	mu.Unlock()
	doc2, err := ld.Load(context.Background(), Request{URL: srv.URL + "/page", UserAgent: "RequestBrowser/2.0"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc2.Cleanup()
	if got := seen["/page"]; got != "RequestBrowser/2.0" {
		t.Errorf("User-Agent for /page = %q, want %q", got, "RequestBrowser/2.0")
	}

	// No configuration at all: the default is sent.
	mu.Lock()
	seen = map[string]string{}
	mu.Unlock()
	doc3, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc3.Cleanup()
	if got := seen["/page"]; got != scripting.DefaultUserAgent {
		t.Errorf("User-Agent for /page = %q, want %q", got, scripting.DefaultUserAgent)
	}
}

// TestLoadUserAgentRedirect checks that the configured User-Agent
// survives a redirect of the main document.
func TestLoadUserAgentRedirect(t *testing.T) {
	var gotUA string
	mux := http.NewServeMux()
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.UserAgent()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><p>landed</p>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const custom = "RedirectBrowser/1.0"
	ld := &Loader{UserAgent: custom}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/redir"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if gotUA != custom {
		t.Errorf("User-Agent after redirect = %q, want %q", gotUA, custom)
	}
}
