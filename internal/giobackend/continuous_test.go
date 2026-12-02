package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Issue #54: the browser lays out one continuous page, however long
// the document is, and the page's height is where its content ends.
func TestContinuousPage(t *testing.T) {
	dir := t.TempDir()
	long := "<!DOCTYPE html><html><body>" + strings.Repeat("<p>line of text here</p>", 120) + "</body></html>"
	p := filepath.Join(dir, "long.html")
	os.WriteFile(p, []byte(long), 0o644)
	doc, err := LoadHTML(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Pages) != 1 {
		t.Fatalf("pages = %d, want 1 (no pagination)", len(doc.Pages))
	}
	if h := doc.Pages[0].Height; h < 2000 || h > 4000 {
		t.Errorf("height = %.0f, want the content bottom (~2900)", h)
	}

	short := filepath.Join(dir, "short.html")
	os.WriteFile(short, []byte("<!DOCTYPE html><html><body><p>short</p></body></html>"), 0o644)
	doc2, err := LoadHTML(short)
	if err != nil {
		t.Fatal(err)
	}
	if h := doc2.Pages[0].Height; h > a4Height {
		t.Errorf("short page height = %.0f, want at most a sheet", h)
	}
}

func TestContinuousPageLayout(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		minHeight float64
		maxHeight float64
	}{
		{"forced breaks", `<p style="page-break-after: always">first</p><p>middle</p><p style="break-before: page">last</p>`, 0, a4Height},
		{"iframe", `<p>above</p><iframe style="border:0" height="500" srcdoc="<p>inside</p>"></iframe>`, 375, a4Height},
		{"blank padding", `<p>above</p><div style="padding-bottom:500px"></div>`, 375, a4Height},
		{"over one million points", `<p>first</p><div style="padding-bottom:1000100pt"></div><p>last</p>`, 1_000_100, 1_001_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "index.html")
			if err := os.WriteFile(path, []byte("<!DOCTYPE html><html><body>"+tt.body+"</body></html>"), 0o644); err != nil {
				t.Fatal(err)
			}
			doc, err := LoadHTML(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Pages) != 1 {
				t.Fatalf("pages = %d, want 1", len(doc.Pages))
			}
			if height := doc.Pages[0].Height; height <= tt.minHeight || height > tt.maxHeight {
				t.Errorf("height = %.2f, want (%.2f, %.2f]", height, tt.minHeight, tt.maxHeight)
			}
		})
	}
}
