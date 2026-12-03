package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// The text control inside <noscript> only reaches the layout when scripts
// are off. Run with and without -tags asagao_js to cover both sides.
func TestNoscriptFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ns.html")
	html := `<html><body><p>x</p><noscript><input type="text" name="fallback"></noscript></body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatalf("LoadHTML: %v", err)
	}
	n := 0
	for _, p := range doc.Pages {
		n += len(p.Controls)
	}
	want := 1
	if scripting.New().Enabled() {
		want = 0
	}
	if n != want {
		t.Errorf("controls = %d, want %d (js enabled: %v)", n, want, scripting.New().Enabled())
	}
}

// An inline style must not resurrect the fallback when scripts are on:
// the subtree is removed, not merely styled away.
func TestNoscriptInlineStyleStillHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ns2.html")
	html := `<html><body><p>x</p><noscript style="display:block"><input type="text" name="fallback"></noscript></body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadHTML(path)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatalf("LoadHTML: %v", err)
	}
	n := 0
	for _, p := range doc.Pages {
		n += len(p.Controls)
	}
	want := 1
	if scripting.New().Enabled() {
		want = 0
	}
	if n != want {
		t.Errorf("controls = %d, want %d (js enabled: %v)", n, want, scripting.New().Enabled())
	}
}

func TestLocalScriptURLReference(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("var a=1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "my app.js"), []byte("var b=2;"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolve := localScript(dir)
	for src, want := range map[string]string{
		"app.js":      "var a=1;",
		"app.js?v=1":  "var a=1;",
		"app.js#ver":  "var a=1;",
		"my%20app.js": "var b=2;",
	} {
		got, ok := resolve(src)
		if !ok || got != want {
			t.Errorf("resolve(%q) = %q, %v; want %q, true", src, got, ok, want)
		}
	}
	for _, src := range []string{"https://example.com/app.js", "//example.com/app.js", "../secret.js", "/etc/passwd"} {
		if _, ok := resolve(src); ok {
			t.Errorf("resolve(%q) succeeded, want refusal", src)
		}
	}
}
