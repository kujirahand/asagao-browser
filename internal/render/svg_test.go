package render

import (
	"os"
	"path/filepath"
	"testing"
)

// An SVG file loads through the PDF image path: it is sized
// from its markup, rasterized and counted once (Issue #88).
func TestSVGImageLoads(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="#ff0000"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newTestRenderer(dir, false)
	img, err := r.image("pic.svg", dir)
	if err != nil {
		t.Fatalf("svg image: %v", err)
	}
	if img == nil {
		t.Fatal("svg image is nil")
	}
	if r.totalPixels != 40*20 {
		t.Errorf("totalPixels = %d, want %d", r.totalPixels, 40*20)
	}
}
