package giobackend

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestParseFileStandaloneSVG(t *testing.T) {
	dir := t.TempDir()
	svgPath := filepath.Join(dir, "sample.svg")
	svgData := `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">
  <rect x="0" y="0" width="200" height="100" fill="#ff0000"/>
</svg>`
	if err := os.WriteFile(svgPath, []byte(svgData), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := ParseFile(svgPath)
	if err != nil {
		t.Fatalf("ParseFile(%q) failed: %v", svgPath, err)
	}
	defer p.Session.Close()

	if p.Doc.Title != "sample.svg" {
		t.Errorf("Title = %q, want %q", p.Doc.Title, "sample.svg")
	}

	imgNode := findFirstTag(p.Doc.Body, "img")
	if imgNode == nil {
		t.Fatalf("expected an <img> element in wrapped SVG document")
	}
	if !strings.HasPrefix(imgNode.Attr["src"], "data:image/svg+xml;base64,") {
		t.Errorf("img src = %q, want data:image/svg+xml;base64,... prefix", imgNode.Attr["src"])
	}

	r := NewRenderer()
	doc, err := r.Layout(p)
	if err != nil {
		t.Fatalf("Layout failed: %v", err)
	}
	if len(doc.Pages) != 1 {
		t.Fatalf("len(Pages) = %d, want 1", len(doc.Pages))
	}

	pngFiles, err := r.Export(p, "png")
	if err != nil {
		t.Fatalf("Export(png) failed: %v", err)
	}
	if len(pngFiles) != 1 {
		t.Fatalf("len(pngFiles) = %d, want 1", len(pngFiles))
	}
	img, err := png.Decode(bytes.NewReader(pngFiles[0]))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	if !hasColor(img, func(r, g, b, a uint8) bool { return r >= 240 && g <= 15 && b <= 15 && a >= 240 }) {
		t.Errorf("no red pixels found in %v image", img.Bounds())
	}
}

func TestParseFileStandalonePNG(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "green.png")
	srcImg := solidRGBA(80, 60, color.RGBA{R: 0, G: 200, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, srcImg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pngPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	p, err := ParseFile(pngPath)
	if err != nil {
		t.Fatalf("ParseFile(%q) failed: %v", pngPath, err)
	}
	defer p.Session.Close()

	if p.Doc.Title != "green.png" {
		t.Errorf("Title = %q, want %q", p.Doc.Title, "green.png")
	}
	imgNode := findFirstTag(p.Doc.Body, "img")
	if imgNode == nil {
		t.Fatalf("expected an <img> element in wrapped PNG document")
	}
	if !strings.HasPrefix(imgNode.Attr["src"], "data:image/png;base64,") {
		t.Errorf("img src = %q, want data:image/png;base64,... prefix", imgNode.Attr["src"])
	}

	r := NewRenderer()
	doc, err := r.Layout(p)
	if err != nil {
		t.Fatalf("Layout failed: %v", err)
	}
	if len(doc.Pages) != 1 {
		t.Fatalf("len(Pages) = %d, want 1", len(doc.Pages))
	}

	pngFiles, err := r.Export(p, "png")
	if err != nil {
		t.Fatalf("Export(png) failed: %v", err)
	}
	outImg, err := png.Decode(bytes.NewReader(pngFiles[0]))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	if !hasColor(outImg, func(r, g, b, a uint8) bool { return r <= 15 && g >= 185 && b <= 15 && a >= 240 }) {
		t.Errorf("no green pixels found in %v image", outImg.Bounds())
	}
}

func TestDetectStandaloneImageFormats(t *testing.T) {
	src := solidRGBA(32, 24, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf, jpgBuf, gifBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpgBuf, src, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifBuf, src, nil); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		data     []byte
		wantMIME string
		wantW    int
		wantOK   bool
	}{
		{"png", pngBuf.Bytes(), "image/png", 32, true},
		{"jpeg", jpgBuf.Bytes(), "image/jpeg", 32, true},
		{"gif", gifBuf.Bytes(), "image/gif", 32, true},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="50" height="40"></svg>`), "image/svg+xml", 50, true},
		{"html", []byte(`<!DOCTYPE html><html><body><p>hello</p></body></html>`), "", 0, false},
	}
	for _, tc := range cases {
		mime, w, ok := detectStandaloneImage(tc.data)
		if ok != tc.wantOK || mime != tc.wantMIME || w != tc.wantW {
			t.Errorf("%s: detectStandaloneImage = (%q, %d, %v), want (%q, %d, %v)",
				tc.name, mime, w, ok, tc.wantMIME, tc.wantW, tc.wantOK)
		}
	}
}

func TestParseFileAtStandaloneSVGUsesURLBasename(t *testing.T) {
	dir := t.TempDir()
	svgPath := filepath.Join(dir, "image.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("https://example.com/assets/kujira.svg")
	p, err := ParseFileAt(svgPath, u)
	if err != nil {
		t.Fatalf("ParseFileAt failed: %v", err)
	}
	defer p.Session.Close()
	if p.Doc.Title != "kujira.svg" {
		t.Errorf("Title = %q, want %q", p.Doc.Title, "kujira.svg")
	}
}

func TestWrapImageHTMLScaling(t *testing.T) {
	small := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100"></svg>`)
	if s := string(wrapImageHTML(small, "image/svg+xml", 200, "small.svg")); strings.Contains(s, "width:100%") {
		t.Errorf("small image should not force width:100%%: %s", s)
	}
	wide := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="600"></svg>`)
	if s := string(wrapImageHTML(wide, "image/svg+xml", 1200, "wide.svg")); !strings.Contains(s, "width:100%") {
		t.Errorf("wide image should include width:100%%: %s", s)
	}
}

func findFirstTag(n *dom.Node, tag string) *dom.Node {
	if n == nil {
		return nil
	}
	if n.Tag == tag {
		return n
	}
	for _, c := range n.Children {
		if found := findFirstTag(c, tag); found != nil {
			return found
		}
	}
	return nil
}

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func hasColor(img image.Image, match func(r, g, b, a uint8) bool) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r0, g0, b0, a0 := img.At(x, y).RGBA()
			if match(uint8(r0>>8), uint8(g0>>8), uint8(b0>>8), uint8(a0>>8)) {
				return true
			}
		}
	}
	return false
}
