package rendercmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The document of a remote iframe is fetched and drawn: its text shows up in
// the rendered output (Issue #817).
func TestRenderURLWithRemoteIframeDocument(t *testing.T) {
	skipWithoutFonts(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><p>framehost</p><iframe src="/widget/child.html?id=1" width="300" height="100"></iframe></body></html>`)
	})
	mux.HandleFunc("/widget/child.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><p>remotechildtext</p></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", "-settle", "20ms", srv.URL + "/host.html"}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if !strings.Contains(out.String(), "framehost") {
		t.Errorf("page text missing: %q", out.String())
	}
	if !strings.Contains(out.String(), "remotechildtext") {
		t.Errorf("frame text missing: %q", out.String())
	}
}

// A local file frame in a subdirectory keeps the pre-#817 behavior:
// layout loads it from its own directory, so its text (resolved
// relative to the frame file, not the page) is drawn.
func TestRenderFileWithLocalSubdirIframe(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "child.html"),
		[]byte(`<html><body><p>localchildtext</p></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page,
		[]byte(`<html><body><p>localpage</p><iframe src="sub/child.html" width="300" height="100"></iframe></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	if err := run([]string{"-format", "text", "-o", "-", page}, &out, &errb); err != nil {
		t.Fatalf("run: %v\n%s", err, errb.String())
	}
	if !strings.Contains(out.String(), "localchildtext") {
		t.Errorf("local frame text missing: %q", out.String())
	}
}
