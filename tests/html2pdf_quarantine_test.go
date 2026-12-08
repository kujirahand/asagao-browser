//go:build quarantine

// Tests quarantined from the normal CI run. TestTheadBackgroundEmbeddedOnce
// is kept out until the RenderEach deadlock (Issue #555) is confirmed stable.
// Run it with `just test-quarantine`.

package tests

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	pngpkg "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
	"golang.org/x/image/font/gofont/goregular"
)

// A thead background that repeats on every page is embedded once.
func TestTheadBackgroundEmbeddedOnce(t *testing.T) {
	dir := t.TempDir()
	font := filepath.Join(dir, "regular.ttf")
	if err := os.WriteFile(font, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var png bytes.Buffer
	if err := pngpkg.Encode(&png, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bg.png"), png.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th style="background-image:url(bg.png)">H</th></tr></thead><tbody>`)
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, `<tr><td style="padding:8px">R%03d</td></tr>`, i)
	}
	b.WriteString(`</tbody></table>`)
	opt := &html2pdf.Options{BaseDir: dir, FontFile: font, PageWidth: 280, PageHeight: 240, Margin: 16}
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(b.String()), &buf, opt); err != nil {
		t.Fatal(err)
	}
	pdf := buf.Bytes()
	pages := bytes.Count(pdf, []byte("/Type /Page")) - bytes.Count(pdf, []byte("/Type /Pages"))
	if pages < 3 {
		t.Fatalf("pages = %d, want at least 3", pages)
	}
	if n := bytes.Count(pdf, []byte("/Subtype /Image")); n != 1 {
		t.Fatalf("image objects = %d, want 1 across %d pages", n, pages)
	}
	pngs, err := html2pdf.ConvertPNG([]byte(b.String()), opt, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pngs) != pages {
		t.Fatalf("PNG pages = %d, PDF pages = %d", len(pngs), pages)
	}
}
