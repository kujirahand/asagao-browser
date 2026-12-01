package netload

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadLocalizesResources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head>
<link rel="stylesheet" href="/style.css">
<style>h1 { background: url(/bg.png) }</style>
</head><body><h1>hi</h1><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, `p { background: url("img2.png") }`)
	})
	png := []byte{0x89, 'P', 'N', 'G'}
	for _, p := range []string{"/img.png", "/bg.png", "/img2.png"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			w.Write(png)
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.Base.String() != srv.URL+"/page" {
		t.Errorf("base = %v", doc.Base)
	}
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	// The linked stylesheet is inlined and remote references are
	// rewritten to hashed local file names.
	if strings.Contains(html, "<link") {
		t.Errorf("stylesheet link not inlined: %s", html)
	}
	for _, want := range []string{"background: url(", ".png)"} {
		if !strings.Contains(html, want) {
			t.Errorf("localized html missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "/img.png") || strings.Contains(html, "/bg.png") {
		t.Errorf("remote image reference left in place: %s", html)
	}
	// Three downloaded resources sit next to index.html.
	entries, err := os.ReadDir(filepath.Dir(doc.Path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("temp dir = %v, want index.html + 3 resources", names)
	}
}

func TestLoadHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := Load(srv.URL); err == nil {
		t.Error("want error for 404")
	}
}
