package netload

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestLoadOrigins checks that Document.Origins maps each localized file
// name back to the URL it came from (Issue #649).
func TestLoadOrigins(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><body><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	// The localized name is whatever the rewritten src says.
	src := ""
	for _, part := range strings.Split(string(b), `"`) {
		if strings.HasSuffix(part, ".png") && !strings.Contains(part, "/") {
			src = part
		}
	}
	if src == "" {
		t.Fatalf("no localized img src in %s", b)
	}
	if got := doc.Origins[src]; got != srv.URL+"/img.png" {
		t.Errorf("Origins[%q] = %q, want %q", src, got, srv.URL+"/img.png")
	}
}
