package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/pdf"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func opaquePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// Painting the same background on many pages embeds the image once.
func TestRepeatedBackgroundEmbeddedOnce(t *testing.T) {
	dir := t.TempDir()
	opaquePNG(t, filepath.Join(dir, "bg.png"), 4, 4)
	var buf bytes.Buffer
	r := &renderer{
		w:       pdf.NewWriter(&buf),
		rootDir: dir,
		pdfFont: map[*text.Face]*pdf.Font{},
		images:  map[string]*pdf.Image{},
	}
	it := layout.BackgroundImageItem{
		Src: "bg.png", Dir: dir,
		X: 0, Y: 0, W: 40, H: 20,
		TileW: 8, TileH: 8,
		RepeatX: true, RepeatY: true,
	}
	const pages = 6
	for i := 0; i < pages; i++ {
		pg := r.w.AddPage(100, 80)
		if err := r.item(pg, it); err != nil {
			t.Fatal(err)
		}
	}
	if r.totalPixels != 16 {
		t.Fatalf("decoded pixels = %d, want 16", r.totalPixels)
	}
	if err := r.w.Close(); err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(buf.Bytes(), []byte("/Subtype /Image")); n != 1 {
		t.Fatalf("image objects = %d, want 1 across %d pages", n, pages)
	}
}
