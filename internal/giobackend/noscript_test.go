package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/scripting"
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
