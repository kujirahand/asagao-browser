package layout

import (
	"encoding/base64"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/css"
	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/text"
)

func svgDataURI(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

const svgRect = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="#ff0000"/></svg>`

func TestSVGDataURISize(t *testing.T) {
	items := imageItems(run(t, `<body><p>x <img src="`+svgDataURI(svgRect)+`"></p></body>`))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-30) > 0.01 || math.Abs(items[0].H-15) > 0.01 {
		t.Errorf("size = %vx%v, want 30x15 (40x20 px at 0.75)", items[0].W, items[0].H)
	}
}

// A viewBox-only SVG (like kujirahand.svg on the wiki) sizes
// from the viewBox, and a width attribute keeps the ratio.
func TestSVGViewBoxSizeWithWidthAttr(t *testing.T) {
	const whale = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 432 370"><path d="M0 0h432v370H0z"/></svg>`
	items := imageItems(run(t, `<body><p><img src="`+svgDataURI(whale)+`" width="250"></p></body>`))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	wantH := 250.0 * 370.0 / 432.0 * 0.75
	if math.Abs(items[0].W-187.5) > 0.01 || math.Abs(items[0].H-wantH) > 0.5 {
		t.Errorf("size = %vx%v, want 187.5x%v", items[0].W, items[0].H, wantH)
	}
}

func TestSVGFileImage(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(svgRect), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(`<body><p>x <img src="pic.svg"></p></body>`))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	items := imageItems(pages)
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-30) > 0.01 || math.Abs(items[0].H-15) > 0.01 {
		t.Errorf("size = %vx%v, want 30x15", items[0].W, items[0].H)
	}
}

// The wiki float structure with an SVG: the floated image
// produces an item and the following text starts beside it
// (Issue #88; the float-in-flex case stays Issue #83).
func TestSVGFloatedImage(t *testing.T) {
	html := `<body><div style="float:left"><img src="` + svgDataURI(svgRect) + `" width="100"></div><p>aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</p></body>`
	items := imageItems(run(t, html))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-75) > 0.01 {
		t.Errorf("floated svg width = %v, want 75", items[0].W)
	}
}
