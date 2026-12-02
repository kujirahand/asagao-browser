package raster

import (
	"encoding/base64"
	"testing"
)

// An SVG <img> renders end to end: layout sizes it and the
// rasterizer draws the rasterized pixels (Issue #88).
func TestRenderSVGImage(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="#ff0000"/></svg>`
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	fonts := testFonts(t)
	pages := layoutPages(t, fonts, `<p><img src="`+uri+`"></p>`)
	imgs, err := Render(pages, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 1 {
		t.Fatalf("%d images, want 1", len(imgs))
	}
	img := imgs[0]
	red := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r > 0xC000 && g < 0x4000 && bl < 0x4000 {
				red++
			}
		}
	}
	if red < 100 {
		t.Errorf("only %d red pixels, want the 40x20 SVG rect rendered", red)
	}
}
