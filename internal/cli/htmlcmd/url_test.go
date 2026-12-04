package htmlcmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// urlServer serves a page at /page.html that uses a relative stylesheet
// (which recolours the text) and a relative image, plus a redirect and a
// Markdown document.
func urlServer(t *testing.T) *httptest.Server {
	t.Helper()
	// A 1x1 transparent PNG.
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><link rel="stylesheet" href="style.css"></head>` +
			`<body><p id="t">URLPDFTEXT</p><img src="pic.png" width="20" height="20"></body></html>`))
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`p { color: #ff0000; font-size: 40pt; }`))
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page.html", http.StatusFound)
	})
	mux.HandleFunc("/notes.md", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte("# Title\n\nMARKDOWNURLTEXT\n"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func runURLToPDF(t *testing.T, bin, url string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pdf")
	if b, err := exec.Command(bin, "-format", "pdf", "-o", out, url).CombinedOutput(); err != nil {
		t.Fatalf("run %s: %v\n%s", url, err, b)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("output is not a PDF: %.20q", pdf)
	}
	return pdf
}

func TestURLInputToPDF(t *testing.T) {
	bin := buildCLI(t)
	srv := urlServer(t)
	pdf := runURLToPDF(t, bin, srv.URL+"/page.html")
	// The page text is drawn (as glyphs), so check the PDF structure and
	// that the relative image was embedded: a PDF without the image is
	// noticeably smaller and has no image XObject.
	if !bytes.Contains(pdf, []byte("/Image")) && !bytes.Contains(pdf, []byte("/XObject")) {
		t.Errorf("PDF has no embedded image; the relative <img> was not resolved")
	}
}

func TestURLInputRelativeCSSApplies(t *testing.T) {
	bin := buildCLI(t)
	srv := urlServer(t)
	out := filepath.Join(t.TempDir(), "out.svg")
	if b, err := exec.Command(bin, "-format", "svg", "-o", out, srv.URL+"/page.html").CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, b)
	}
	svg, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// style.css sets the paragraph colour to red; without resolving the
	// relative stylesheet the SVG keeps the default black text.
	if !bytes.Contains(svg, []byte("#ff0000")) {
		t.Errorf("SVG does not use the relative stylesheet's colour:\n%s", svg)
	}
	if !bytes.Contains(svg, []byte("data:image")) {
		t.Errorf("SVG does not embed the relative image:\n%s", svg)
	}
}

func TestURLInputRedirectAndMarkdown(t *testing.T) {
	bin := buildCLI(t)
	srv := urlServer(t)
	_ = runURLToPDF(t, bin, srv.URL+"/redir")
	_ = runURLToPDF(t, bin, srv.URL+"/notes.md")
}

func TestURLInputDefaultOutputName(t *testing.T) {
	bin := buildCLI(t)
	srv := urlServer(t)
	dir := t.TempDir()
	cmd := exec.Command(bin, "-format", "pdf", srv.URL+"/page.html")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "page.pdf")); err != nil {
		t.Fatalf("default output page.pdf not created: %v", err)
	}
}

func TestURLInputNotHTMLFails(t *testing.T) {
	bin := buildCLI(t)
	srv := urlServer(t)
	out := filepath.Join(t.TempDir(), "out.pdf")
	b, err := exec.Command(bin, "-format", "pdf", "-o", out, srv.URL+"/pic.png").CombinedOutput()
	if err == nil {
		t.Fatalf("expected failure for an image URL, got success\n%s", b)
	}
	if !strings.Contains(string(b), "did not return an HTML") {
		t.Fatalf("error does not explain the cause:\n%s", b)
	}
}

// TestURLInputMissingPageRenders: a 404 page that carries a body is
// a real document (a custom not-found page), so it converts like a
// browser renders it (Issue #304). http.NotFoundHandler answers
// with a plain-text body.
func TestURLInputMissingPageRenders(t *testing.T) {
	bin := buildCLI(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "out.pdf")
	if b, err := exec.Command(bin, "-format", "pdf", "-o", out, srv.URL+"/nope.html").CombinedOutput(); err != nil {
		t.Fatalf("expected success for a 404 page with a body: %v\n%s", err, b)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output PDF not created: %v", err)
	}
}

// TestURLInputServerErrorFails: a 5xx response is not rendered, so
// the conversion still fails (Issue #304).
func TestURLInputServerErrorFails(t *testing.T) {
	bin := buildCLI(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("<html><body>boom</body></html>"))
	}))
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "out.pdf")
	if b, err := exec.Command(bin, "-format", "pdf", "-o", out, srv.URL+"/nope.html").CombinedOutput(); err == nil {
		t.Fatalf("expected failure for a 500 page\n%s", b)
	}
}
