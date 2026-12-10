package raster

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	pageW = 200.0
	pageH = 100.0
)

// testFonts loads Go Regular so results do not depend on system fonts.
func testFonts(t *testing.T) *text.FontSet {
	t.Helper()
	path := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	fonts, err := text.LoadFontSet([]string{filepath.Dir(path)}, path, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return fonts
}

func layoutPages(t *testing.T, fonts *text.FontSet, src string) []*layout.Page {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := layout.Layout(doc, styles, fonts, layout.Options{PageWidth: pageW, PageHeight: pageH, BaseDir: "../../testdata"})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestRenderSize(t *testing.T) {
	fonts := testFonts(t)
	pages := layoutPages(t, fonts, "<p>hello</p>")
	for _, c := range []struct {
		scale float64
		w, h  int
	}{{0, 400, 200}, {1, 200, 100}, {1.5, 300, 150}} {
		imgs, err := Render(pages, fonts, "", false, c.scale)
		if err != nil {
			t.Fatal(err)
		}
		if len(imgs) != 1 {
			t.Fatalf("scale %v: %d images, want 1", c.scale, len(imgs))
		}
		if b := imgs[0].Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("scale %v: size %dx%d, want %dx%d", c.scale, b.Dx(), b.Dy(), c.w, c.h)
		}
	}
}

func TestRenderRect(t *testing.T) {
	fonts := testFonts(t)
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.RectItem{X: 20, Y: 20, W: 100, H: 50, Fill: &css.Color{R: 1}},
	}}
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img := imgs[0]
	if got, want := img.NRGBAAt(140, 90), (color.NRGBA{R: 255, A: 255}); got != want {
		t.Errorf("center pixel = %v, want %v", got, want)
	}
	if got, want := img.NRGBAAt(10, 10), (color.NRGBA{R: 255, G: 255, B: 255, A: 255}); got != want {
		t.Errorf("outside pixel = %v, want white", got)
	}
}

func TestRenderRoundedStrokeAndLines(t *testing.T) {
	fonts := testFonts(t)
	blue := css.Color{B: 1}
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.RectItem{X: 10, Y: 10, W: 80, H: 60, Stroke: &blue, LineWidth: 4,
			RadiusX: [4]float64{10, 10, 10, 10}, RadiusY: [4]float64{10, 10, 10, 10}},
		layout.LineItem{X1: 100, Y1: 20, X2: 190, Y2: 20, LineWidth: 4, Color: css.Color{R: 1}, Style: "dashed"},
		layout.LineItem{X1: 100, Y1: 50, X2: 190, Y2: 50, LineWidth: 4, Color: css.Color{R: 1}, Style: "dotted"},
	}}
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img := imgs[0]
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	// Left edge of the stroked rectangle is blue; its interior stays white.
	if got := img.NRGBAAt(20, 80); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("stroke pixel = %v, want blue", got)
	}
	if got := img.NRGBAAt(90, 80); got != white {
		t.Errorf("interior pixel = %v, want white", got)
	}
	// First dash covers x 100..112 pt, the gap follows.
	if got := img.NRGBAAt(210, 40); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("dash pixel = %v, want red", got)
	}
	if got := img.NRGBAAt(236, 40); got != white {
		t.Errorf("gap pixel = %v, want white", got)
	}
}

func TestRenderAlpha(t *testing.T) {
	fonts := testFonts(t)
	blue := css.Color{B: 1, A: 1, HasAlpha: true}
	red := css.Color{R: 1, A: 0.5, HasAlpha: true}
	clear := css.Color{R: 1, A: 0, HasAlpha: true}
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.RectItem{X: 10, Y: 10, W: 40, H: 40, Fill: &blue},
		layout.RectItem{X: 10, Y: 10, W: 40, H: 40, Fill: &red},
		layout.RectItem{X: 60, Y: 10, W: 40, H: 40, Fill: &blue},
		layout.RectItem{X: 60, Y: 10, W: 40, H: 40, Fill: &clear},
	}}
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	// 50% red over opaque blue.
	got := imgs[0].NRGBAAt(30, 30)
	if got.G != 0 || got.A != 255 || got.R < 120 || got.R > 135 || got.B < 120 || got.B > 135 {
		t.Errorf("blended pixel = %v, want about {128, 0, 127, 255}", got)
	}
	// Alpha 0 leaves the blue underneath.
	if got := imgs[0].NRGBAAt(80, 30); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("transparent pixel = %v, want blue", got)
	}
	// A color literal with no alpha is still opaque red.
	opaque := css.Color{R: 1}
	page2 := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.RectItem{X: 10, Y: 10, W: 40, H: 40, Fill: &blue},
		layout.RectItem{X: 10, Y: 10, W: 40, H: 40, Fill: &opaque},
	}}
	imgs, err = Render([]*layout.Page{page2}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := imgs[0].NRGBAAt(30, 30); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("opaque literal pixel = %v, want red", got)
	}
}

// A fractional-origin opaque rect must go through the rasterizer, which
// blends the half-covered edge pixels; the integer-aligned fast path must
// not snap it to whole pixels.
func TestRenderFractionalRectEdges(t *testing.T) {
	fonts := testFonts(t)
	red := css.Color{R: 1}
	// The width makes the right edge land on a whole pixel (51), so only
	// the origin is fractional: a fast path that ignored the origin's
	// alignment would paint pixel 10 solid red.
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.RectItem{X: 10.5, Y: 10, W: 40.5, H: 40, Fill: &red},
	}}
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := imgs[0].NRGBAAt(30, 30); got != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("interior pixel = %v, want red", got)
	}
	got := imgs[0].NRGBAAt(10, 30)
	if got.R != 255 || got.A != 255 || got.G < 100 || got.G > 160 || got.B != got.G {
		t.Errorf("edge pixel (10,30) = %v, want about {255, 128, 128, 255}", got)
	}
	if got := imgs[0].NRGBAAt(51, 30); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("outside pixel = %v, want white", got)
	}
}

func TestRenderColorEmoji(t *testing.T) {
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skip("no fonts:", err)
	}
	if fonts.Emoji() == nil {
		t.Skip("no supported color emoji font installed")
	}
	pages := layoutPages(t, fonts, "<p style='font-size:30pt'>\U0001F600</p>")
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	b := imgs[0].Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := imgs[0].NRGBAAt(x, y)
			if int(c.R)-int(c.B) > 64 {
				return
			}
		}
	}
	t.Error("no colored emoji pixels were drawn")
}

func TestRenderText(t *testing.T) {
	fonts := testFonts(t)
	pages := layoutPages(t, fonts, "<p style='font-size:24pt'>Hello</p>")
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !hasInk(imgs[0], imgs[0].Bounds()) {
		t.Error("text page is blank")
	}
}

func hasInk(img *image.NRGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if c := img.NRGBAAt(x, y); c.R != 255 || c.G != 255 || c.B != 255 {
				return true
			}
		}
	}
	return false
}

func TestRenderTwoPages(t *testing.T) {
	fonts := testFonts(t)
	pages := layoutPages(t, fonts, "<p>one</p><page-break><p>two</p>")
	imgs, err := Render(pages, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 2 {
		t.Fatalf("got %d images, want 2", len(imgs))
	}
}

func TestRenderClip(t *testing.T) {
	fonts := testFonts(t)
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.ClipItem{X: 0, Y: 0, W: 50, H: 100},
		layout.RectItem{X: 0, Y: 0, W: 200, H: 100, Fill: &css.Color{G: 1}},
		layout.ClipItem{End: true},
	}}
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := imgs[0].NRGBAAt(25, 50); got != (color.NRGBA{G: 255, A: 255}) {
		t.Errorf("inside clip = %v, want green", got)
	}
	if got := imgs[0].NRGBAAt(150, 50); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("outside clip = %v, want white", got)
	}
}

func redPNGDataURI(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// inkBounds is the bounding box of non-white pixels.
func inkBounds(img *image.NRGBA) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y
	found := false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.R == 255 && c.G == 255 && c.B == 255 {
				continue
			}
			found = true
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x+1 > maxX {
				maxX = x + 1
			}
			if y+1 > maxY {
				maxY = y + 1
			}
		}
	}
	if !found {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX, maxY), true
}

func TestRenderImageDrawnSize(t *testing.T) {
	fonts := testFonts(t)
	uri := redPNGDataURI(t, 40, 20)
	// 40×20 px is 30×15 pt. scale 1 maps points to pixels.
	cases := []struct {
		name  string
		style string
		w, h  int
	}{
		{"height only", `height:80px`, 120, 60},
		{"width and height", `width:80px;height:80px`, 60, 60},
		{"width only", `width:80px`, 60, 30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, err := dom.Parse(strings.NewReader(
				`<body style="margin:0"><img src="` + uri + `" style="` + c.style + `"></body>`))
			if err != nil {
				t.Fatal(err)
			}
			styles := css.ComputeStyles(doc, nil)
			pages, err := layout.Layout(doc, styles, fonts, layout.Options{PageWidth: 400, PageHeight: 300})
			if err != nil {
				t.Fatal(err)
			}
			imgs, err := Render(pages, fonts, "", false, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(imgs) != 1 {
				t.Fatalf("got %d pages, want 1", len(imgs))
			}
			box, ok := inkBounds(imgs[0])
			if !ok {
				t.Fatal("image was not drawn")
			}
			if box.Dx() != c.w || box.Dy() != c.h {
				t.Errorf("drawn size = %dx%d, want %dx%d", box.Dx(), box.Dy(), c.w, c.h)
			}
		})
	}
}

func TestRenderImageSkippedWhenMissing(t *testing.T) {
	fonts := testFonts(t)
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.ImageItem{Src: "missing.png", Dir: t.TempDir(), W: 10, H: 10},
	}}
	if _, err := Render([]*layout.Page{page}, fonts, t.TempDir(), false, 1); err != nil {
		t.Fatalf("a missing image must be skipped, got %v", err)
	}
}

func TestRenderRejectsHugeScale(t *testing.T) {
	fonts := testFonts(t)
	page := &layout.Page{Width: pageW, Height: pageH}
	if _, err := Render([]*layout.Page{page}, fonts, "", false, 1e6); err == nil {
		t.Error("expected an error for an oversized bitmap")
	}
}

// The total size of live clip layers is bounded.
func TestRenderClipBudget(t *testing.T) {
	saved := maxClipPixels
	defer func() { maxClipPixels = saved }()
	fonts := testFonts(t)
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.ClipItem{X: 20, Y: 30, W: 10, H: 10},
		layout.ClipItem{X: 25, Y: 35, W: 100, H: 100},
		layout.RectItem{X: 0, Y: 0, W: 200, H: 100, Fill: &css.Color{G: 1}},
		layout.ClipItem{End: true},
		layout.ClipItem{End: true},
	}}
	maxClipPixels = 124 // 100 outer pixels plus 25 intersecting inner pixels
	if _, err := Render([]*layout.Page{page}, fonts, "", false, 1); err == nil {
		t.Fatal("clips over the layer budget were accepted")
	}
	maxClipPixels = 125
	imgs, err := Render([]*layout.Page{page}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := imgs[0].NRGBAAt(27, 37); got != (color.NRGBA{G: 255, A: 255}) {
		t.Errorf("inside both clips = %v, want green", got)
	}
	if got := imgs[0].NRGBAAt(21, 31); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("outside inner clip = %v, want white", got)
	}
}

// BandHeight stays within the per-page bitmap limits for the widths
// and scales the PNG paths use, and reports zero when the width alone
// is out of range (Issue #356).
func TestBandHeight(t *testing.T) {
	for _, tc := range []struct{ w, scale float64 }{
		{595.28, 2}, {595.28, 1}, {595.28, 4}, {200, 2}, {2000, 2},
	} {
		h := BandHeight(tc.w, tc.scale)
		if h <= 0 {
			t.Errorf("BandHeight(%v, %v) = %v, want > 0", tc.w, tc.scale, h)
			continue
		}
		wpx, hpx := math.Round(tc.w*tc.scale), math.Round(h*tc.scale)
		if hpx > maxPageSide || wpx*hpx > maxPagePixels {
			t.Errorf("BandHeight(%v, %v) = %v: bitmap %vx%v exceeds the limits", tc.w, tc.scale, h, wpx, hpx)
		}
	}
	if got := BandHeight(20000, 2); got != 0 {
		t.Errorf("BandHeight(20000, 2) = %v, want 0 (width out of range)", got)
	}
}

// TestRenderEachParallelMatchesSequential renders a multi-page document
// with all pages at once (the parallel path) and page by page (the
// sequential path) and requires pixel-identical bitmaps. The document
// repeats the same image on several pages so the shared decoded-image
// cache is exercised across concurrent page renderers.
func TestRenderEachParallelMatchesSequential(t *testing.T) {
	fonts := testFonts(t)
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	var sb strings.Builder
	for i := 0; i < 12; i++ {
		// Distinct text per paragraph so pages differ and a delivery
		// order mix-up cannot pass unnoticed.
		sb.WriteString(`<p>page text ` + string(rune('a'+i)) + string(rune('a'+i)) + ` with <img src="` + uri + `"> an image</p>`)
	}
	pages := layoutPages(t, fonts, sb.String())
	if len(pages) < 4 {
		t.Fatalf("pages = %d, want at least 4 for the parallel path", len(pages))
	}
	collect := func(ps []*layout.Page) []*image.NRGBA {
		var out []*image.NRGBA
		err := RenderEach(ps, fonts, "../../testdata", false, 2, func(img *image.NRGBA) error {
			out = append(out, img)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := collect(pages)
	if len(all) != len(pages) {
		t.Fatalf("delivered %d pages, want %d", len(all), len(pages))
	}
	for i, p := range pages {
		one := collect([]*layout.Page{p})
		if len(one) != 1 {
			t.Fatalf("page %d: delivered %d bitmaps", i, len(one))
		}
		if !bytes.Equal(all[i].Pix, one[0].Pix) || all[i].Stride != one[0].Stride {
			t.Fatalf("page %d: parallel and sequential bitmaps differ", i)
		}
	}
}
