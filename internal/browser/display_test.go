package browser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestLayoutForDisplay(t *testing.T) {
	tab := NewTab(nil)
	defer tab.Close()
	r := giobackend.NewRenderer()

	if doc, ok := tab.LayoutForDisplay(r); ok || doc != nil {
		t.Fatalf("empty tab: got (%v, %v), want (nil, false)", doc, ok)
	}

	page := filepath.Join(t.TempDir(), "page.html")
	src := `<!DOCTYPE html><html><head><title>Display</title></head><body><p>Hello visible window</p></body></html>`
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := tab.Get(page); err != nil {
		t.Fatal(err)
	}
	doc, ok := tab.LayoutForDisplay(r)
	if !ok || doc == nil {
		t.Fatal("loaded tab: LayoutForDisplay reported no document")
	}
	if len(doc.Pages) == 0 {
		t.Error("document has no pages")
	}
	if got := tab.Title(); got != "Display" {
		t.Errorf("Title = %q, want Display", got)
	}
}
