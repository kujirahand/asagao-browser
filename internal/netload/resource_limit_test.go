package netload

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// Issue #386: Request.MaxResources overrides the default cap, and URLs
// cut by the cap are reported in Skipped (document order) without ever
// being requested, while a real download failure stays in Failed.
func TestLoadMaxResourcesOverride(t *testing.T) {
	var mu sync.Mutex
	hits := map[string]int{}
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><body>
<img src="/a.png"><img src="/b.png"><img src="/c.png"><img src="/d.png"><img src="/e.png">
</body></html>`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		if r.URL.Path == "/a.png" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/page", MaxResources: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if len(doc.Failed) != 1 || doc.Failed[0] != srv.URL+"/a.png" {
		t.Errorf("failed = %v, want only /a.png", doc.Failed)
	}
	wantSkipped := []string{srv.URL + "/d.png", srv.URL + "/e.png"}
	if len(doc.Skipped) != len(wantSkipped) {
		t.Fatalf("skipped = %v, want %v", doc.Skipped, wantSkipped)
	}
	for i := range wantSkipped {
		if doc.Skipped[i] != wantSkipped[i] {
			t.Fatalf("skipped = %v, want %v", doc.Skipped, wantSkipped)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{"/d.png", "/e.png"} {
		if hits[p] != 0 {
			t.Errorf("skipped resource %s was requested %d times", p, hits[p])
		}
	}
}

// Issue #386: Request.MaxStylesheets caps linked stylesheets; the rest
// are Skipped, not Failed.
func TestLoadMaxStylesheetsOverride(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head>
<link rel="stylesheet" href="/1.css"><link rel="stylesheet" href="/2.css"><link rel="stylesheet" href="/3.css">
</head><body>x</body></html>`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, "p { color: red }")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/page", MaxStylesheets: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	want := []string{srv.URL + "/2.css", srv.URL + "/3.css"}
	if len(doc.Skipped) != 2 || doc.Skipped[0] != want[0] || doc.Skipped[1] != want[1] {
		t.Errorf("skipped = %v, want %v", doc.Skipped, want)
	}
	// A skipped stylesheet was never fetched, so its <link> keeps the
	// absolute URL (the rewrite for unfetched stylesheets) instead of
	// pointing at a local file that does not exist.
	saved, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `href="`+srv.URL+`/2.css"`) {
		t.Errorf("saved page does not keep the skipped stylesheet href: %s", saved)
	}
}

// Issue #386: when both limits cut, Skipped lists the stylesheet-limit
// cuts first, then the resource-limit cuts, each in document order
// (the order Document.Skipped documents).
func TestLoadSkippedOrderStylesheetsFirst(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head>
<link rel="stylesheet" href="/1.css"><link rel="stylesheet" href="/2.css">
</head><body><img src="/a.png"><img src="/b.png"><img src="/c.png"></body></html>`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Content-Type", "text/css")
			io.WriteString(w, "p { color: red }")
			return
		}
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		URL: srv.URL + "/page", MaxStylesheets: 1, MaxResources: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	want := []string{srv.URL + "/2.css", srv.URL + "/c.png"}
	if len(doc.Skipped) != len(want) || doc.Skipped[0] != want[0] || doc.Skipped[1] != want[1] {
		t.Errorf("skipped = %v, want %v", doc.Skipped, want)
	}
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
}

// Issue #386: a negative MaxStylesheets lifts the stylesheet cap.
func TestLoadMaxStylesheetsUnlimited(t *testing.T) {
	const total = maxStylesheets + 2
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString("<!doctype html><html><head>")
		for i := 0; i < total; i++ {
			fmt.Fprintf(&b, `<link rel="stylesheet" href="/s%02d.css">`, i)
		}
		b.WriteString("</head><body>x</body></html>")
		io.WriteString(w, b.String())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, "p { color: red }")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/page", MaxStylesheets: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 || len(doc.Skipped) != 0 {
		t.Errorf("failed = %v, skipped = %v, want none and none", doc.Failed, doc.Skipped)
	}
}

// Issue #386: a negative MaxResources lifts the cap entirely.
func TestLoadMaxResourcesUnlimited(t *testing.T) {
	const total = maxResources + 5
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString("<!doctype html><html><body>")
		for i := 0; i < total; i++ {
			fmt.Fprintf(&b, `<img src="/img%04d.png">`, i)
		}
		b.WriteString("</body></html>")
		io.WriteString(w, b.String())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".png") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL + "/page", MaxResources: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 || len(doc.Skipped) != 0 {
		t.Errorf("failed = %d, skipped = %d, want 0 and 0", len(doc.Failed), len(doc.Skipped))
	}
}

func TestResolveLimit(t *testing.T) {
	for _, c := range []struct{ v, def, want int }{
		{0, 7, 7},
		{3, 7, 3},
		{100, 7, 100},
		{-1, 7, math.MaxInt},
	} {
		if got := resolveLimit(c.v, c.def); got != c.want {
			t.Errorf("resolveLimit(%d, %d) = %d, want %d", c.v, c.def, got, c.want)
		}
	}
}
