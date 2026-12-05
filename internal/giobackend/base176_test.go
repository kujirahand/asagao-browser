package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func parseBaseDoc(t *testing.T, html string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLocalBaseDir(t *testing.T) {
	dir := filepath.Clean("/site/pages")
	cases := []struct {
		name string
		html string
		want string
	}{
		{"no base", `<html><body>x</body></html>`, dir},
		{"subdir", `<html><head><base href="assets/"></head></html>`, filepath.Join(dir, "assets")},
		{"file href", `<html><head><base href="assets/main.html"></head></html>`, filepath.Join(dir, "assets")},
		{"nested", `<html><head><base href="a/b/"></head></html>`, filepath.Join(dir, "a", "b")},
		{"parent ignored", `<html><head><base href="../shared/"></head></html>`, dir},
		{"root ignored", `<html><head><base href="/etc/"></head></html>`, dir},
		{"http ignored", `<html><head><base href="https://example.com/app/"></head></html>`, dir},
		{"file url inside", `<html><head><base href="file:///site/pages/assets/"></head></html>`, filepath.Join(dir, "assets")},
		{"dot", `<html><head><base href="./"></head></html>`, dir},
		{"query ignored", `<html><head><base href="assets/?v=1"></head></html>`, filepath.Join(dir, "assets")},
		{"escaped", `<html><head><base href="assets%20v2/"></head></html>`, filepath.Join(dir, "assets v2")},
	}
	for _, c := range cases {
		if got := localBaseDir(parseBaseDoc(t, c.html), dir); got != c.want {
			t.Errorf("%s: localBaseDir = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseFileLocalBaseDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "index.html")
	html := `<html><head><base href="assets/"></head><body><p>x</p></body></html>`
	if err := os.WriteFile(page, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(page)
	if err != nil {
		t.Fatal(err)
	}
	defer parsed.Session.Close()
	if parsed.BaseDir != filepath.Join(root, "assets") {
		t.Errorf("BaseDir = %q, want %q", parsed.BaseDir, filepath.Join(root, "assets"))
	}
}

func TestParseFileLocalBaseDirParentIgnored(t *testing.T) {
	root := t.TempDir()
	page := filepath.Join(root, "index.html")
	html := `<html><head><base href="../outside/"></head><body><p>x</p></body></html>`
	if err := os.WriteFile(page, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseFile(page)
	if err != nil {
		t.Fatal(err)
	}
	defer parsed.Session.Close()
	if parsed.BaseDir != root {
		t.Errorf("BaseDir = %q, want the file's directory %q", parsed.BaseDir, root)
	}
}
