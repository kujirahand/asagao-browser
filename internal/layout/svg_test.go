package layout

import (
	"encoding/base64"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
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

// An SVG file whose <svg tag sits beyond the first sniff
// chunk (a long leading comment) is still detected.
func TestSVGFileLongProlog(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	dir := t.TempDir()
	content := "<!--" + strings.Repeat("x", 6000) + "-->" + svgRect
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(content), 0o644); err != nil {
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
	if items := imageItems(pages); len(items) != 1 {
		t.Fatalf("got %d image items, want 1 (long-prolog SVG)", len(items))
	}
}

// An SVG larger than maxSVGFileBytes is not sized (it falls
// back to unusable) instead of being read without bound.
func TestSVGFileOverReadLimit(t *testing.T) {
	saved := maxSVGFileBytes
	maxSVGFileBytes = 1024
	defer func() { maxSVGFileBytes = saved }()
	dir := t.TempDir()
	content := "<!--" + strings.Repeat("x", 100000) + "-->" + svgRect
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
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
	if items := imageItems(pages); len(items) != 0 {
		t.Fatalf("got %d image items, want 0 (SVG over the read limit)", len(items))
	}
}

// The wiki float structure with an SVG: the floated image
// produces an item at the floated width (Issue #88; text wrap
// itself is covered by the float tests, and the float-in-flex
// case stays Issue #83).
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

// decodeInlineSVG renders html, takes the single inline-SVG image
// item, and returns its serialized SVG source and rasterized bitmap.
func decodeInlineSVG(t *testing.T, html string) (string, image.Image) {
	t.Helper()
	items := imageItems(run(t, html))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	payload := strings.TrimPrefix(items[0].Src, "data:image/svg+xml;base64,")
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	bitmap, err := svgimg.DecodeOf(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), bitmap
}

// Stylesheet fill / stroke declarations reach inline SVG icons
// (Issue #823, the n3s widget buttons): with fill:none and a stroke
// from CSS, the reload arc, the fullscreen rect and the close cross
// draw as outlines instead of solid black shapes (or, for the
// stroke-only cross, nothing at all).
func TestInlineSVGCSSFillStroke(t *testing.T) {
	const page = `<html><head><style>
		button svg { display:block; width:20px; height:20px; fill:none; stroke:#333333; stroke-width:1.8; stroke-linecap:round; stroke-linejoin:round; }
	</style></head><body><button><svg viewBox="0 0 20 20"><rect x="3.5" y="3.5" width="13" height="13" rx="1.5"/></svg></button></body></html>`
	src, bitmap := decodeInlineSVG(t, page)
	for _, want := range []string{`fill="none"`, `stroke="#333333"`, `stroke-width="1.8"`, `stroke-linecap="round"`} {
		if !strings.Contains(src, want) {
			t.Errorf("serialized SVG lacks %s:\n%s", want, src)
		}
	}
	// The rect's center is unpainted (fill:none) and its edge is the
	// #333 stroke.
	if _, _, _, a := bitmap.At(10, 10).RGBA(); a != 0 {
		t.Errorf("rect center alpha = %#x, want 0 (fill:none)", a)
	}
	r, g, b, a := bitmap.At(3, 10).RGBA()
	if a == 0 || r>>8 != 0x33 || g>>8 != 0x33 || b>>8 != 0x33 {
		t.Errorf("rect edge pixel = %v, want opaque #333333", bitmap.At(3, 10))
	}
}

// The stroke-only cross of the close button becomes visible once CSS
// strokes are honored (Issue #823).
func TestInlineSVGCSSStrokeOnlyPath(t *testing.T) {
	const page = `<html><head><style>
		button svg { fill:none; stroke:#333333; stroke-width:1.8; }
	</style></head><body><button><svg viewBox="0 0 20 20" width="20" height="20"><path d="M5 5l10 10M15 5L5 15"/></svg></button></body></html>`
	_, bitmap := decodeInlineSVG(t, page)
	if _, _, _, a := bitmap.At(10, 10).RGBA(); a == 0 {
		t.Error("cross center is transparent, want the stroke drawn")
	}
}

// A CSS paint overrides a presentation attribute on the same element
// (CSS wins over presentation attributes, Issue #823).
func TestInlineSVGCSSOverridesAttribute(t *testing.T) {
	const page = `<html><head><style>
		svg { fill: none; stroke: #0000ff; }
	</style></head><body><svg viewBox="0 0 20 20" width="20" height="20"><rect x="3.5" y="3.5" width="13" height="13" fill="#ff0000"/></svg></body></html>`
	src, bitmap := decodeInlineSVG(t, page)
	if !strings.Contains(src, `fill="none"`) || strings.Contains(src, `fill="#ff0000"`) {
		t.Errorf("serialized SVG should carry the CSS fill, not the attribute:\n%s", src)
	}
	if _, _, _, a := bitmap.At(10, 10).RGBA(); a != 0 {
		t.Errorf("rect center alpha = %#x, want 0 (CSS fill:none beats the red attribute)", a)
	}
}

// stroke: currentColor in CSS resolves against the element's color
// when the SVG is serialized (Issue #823).
func TestInlineSVGCSSCurrentColorStroke(t *testing.T) {
	const page = `<html><head><style>
		div { color: #123456; }
		svg { fill: none; stroke: currentColor; }
	</style></head><body><div><svg viewBox="0 0 20 20" width="20" height="20"><rect x="3.5" y="3.5" width="13" height="13"/></svg></div></body></html>`
	src, _ := decodeInlineSVG(t, page)
	if !strings.Contains(src, `stroke="#123456"`) {
		t.Errorf("serialized SVG should resolve currentColor to #123456:\n%s", src)
	}
}

func TestInlineSVGIcons(t *testing.T) {
	const icon = `<svg width="16" height="16" viewBox="0 0 8 8" fill="currentColor"><path d="M0 0H8V8H0Z"/></svg>`
	items := imageItems(run(t, `<body style="color:#123456"><p>Inline `+icon+` icon</p><div style="display:flex">`+icon+`</div><button type="button" style="color:inherit">`+icon+`</button><div style="display:none">`+icon+`</div></body>`))
	if len(items) != 3 {
		t.Fatalf("got %d visible icons, want 3", len(items))
	}
	for _, item := range items {
		if item.W != 12 || item.H != 12 {
			t.Fatalf("icon size = %v x %v, want 12 x 12 points", item.W, item.H)
		}
		payload := strings.TrimPrefix(item.Src, "data:image/svg+xml;base64,")
		data, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		bitmap, err := svgimg.DecodeOf(data)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, a := bitmap.At(12, 12).RGBA()
		if r>>8 != 0x12 || g>>8 != 0x34 || b>>8 != 0x56 || a != 0xffff {
			t.Errorf("pixel at (12, 12) = %v, want opaque #123456", bitmap.At(12, 12))
		}
	}
}
