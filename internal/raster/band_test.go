package raster

import (
	"image"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// bandTestPage builds a page whose items cross every band boundary:
// rectangles, text, a diagonal gradient, and content inside plain,
// nested and opacity-group clips.
func bandTestPage() *layout.Page {
	red := css.Color{R: 1}
	blue := css.Color{B: 1}
	green := css.Color{G: 0.6}
	black := css.Color{}
	halfBlack := css.Color{A: 0.5, HasAlpha: true}
	return &layout.Page{Width: 100, Height: 61, Items: []layout.Item{
		layout.RectItem{X: 5, Y: 3, W: 40, H: 30, Fill: &red, Stroke: &blue, LineWidth: 3},
		layout.RectItem{X: 30, Y: 10.5, W: 60, H: 20.25, Fill: &halfBlack,
			RadiusX: [4]float64{6, 6, 6, 6}, RadiusY: [4]float64{6, 6, 6, 6}},
		layout.TextItem{Text: "Band edge", X: 4, Y: 22, Size: 18, Color: black},
		layout.TextItem{Text: "wrap", X: 50, Y: 41.3, Size: 14, Color: blue, Underline: true},
		layout.GradientItem{
			X: 8, Y: 28, W: 84, H: 25, GradX: 8, GradY: 28, GradW: 84, GradH: 25,
			VX: 0.6, VY: 0.8, LineLen: 0.6*84 + 0.8*25,
			Stops: []layout.GradientStopF{{Pos: 0, Color: red}, {Pos: 0.5, Color: halfBlack}, {Pos: 1, Color: blue}},
		},
		layout.ClipItem{X: 12, Y: 15, W: 70, H: 40},
		layout.RectItem{X: 0, Y: 0, W: 100, H: 61, Fill: &green},
		layout.TextItem{Text: "clipped text", X: 10, Y: 35, Size: 16, Color: red},
		layout.ClipItem{X: 20, Y: 20, W: 30, H: 25},
		layout.RectItem{X: 0, Y: 0, W: 100, H: 61, Fill: &blue},
		layout.ClipItem{End: true},
		layout.ClipItem{End: true},
		layout.ClipItem{X: -1000, Y: -1000, W: 3000, H: 3000, Opacity: 0.5},
		layout.RectItem{X: 55, Y: 5, W: 35, H: 50, Fill: &red},
		layout.RectItem{X: 60, Y: 20, W: 35, H: 38, Fill: &blue},
		layout.ClipItem{End: true},
		layout.LineItem{X1: 2, Y1: 2, X2: 98, Y2: 59, LineWidth: 2, Color: black},
	}}
}

// assembleBands renders pages[0] in bands and stitches them into one image,
// checking that the bands are contiguous and full width.
func assembleBands(t *testing.T, w, h int, bandPx int, scale float64) *image.NRGBA {
	t.Helper()
	fonts := testFonts(t)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	next := 0
	err := RenderEachBanded([]*layout.Page{bandTestPage()}, fonts, "", false, scale, bandPx, func(page int, band *image.NRGBA) error {
		b := band.Bounds()
		if page != 0 {
			t.Errorf("page = %d, want 0", page)
		}
		if b.Min.X != 0 || b.Max.X != w || b.Min.Y != next {
			t.Errorf("band bounds %v, want x 0..%d starting at row %d", b, w, next)
		}
		for y := b.Min.Y; y < b.Max.Y; y++ {
			o := band.PixOffset(0, y)
			copy(out.Pix[out.PixOffset(0, y):], band.Pix[o:o+w*4])
		}
		next = b.Max.Y
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if next != h {
		t.Fatalf("bands covered %d rows, want %d", next, h)
	}
	return out
}

func TestRenderEachBandedMatchesRenderPage(t *testing.T) {
	fonts := testFonts(t)
	for _, scale := range []float64{1, 1.5} {
		want, err := renderPage(bandTestPage(), fonts, "", false, scale, newImageCache())
		if err != nil {
			t.Fatal(err)
		}
		w, h := want.Bounds().Dx(), want.Bounds().Dy()
		// Bands of 2 rows, 1 row (bandPx below the width), 7 rows and
		// the whole page.
		for _, bandPx := range []int{2 * w, 1, 7 * w, h * w} {
			got := assembleBands(t, w, h, bandPx, scale)
			samePixelsBanded(t, got, want)
		}
	}
}

// samePixelsBanded compares banded and whole-page rendering. The two
// agree everywhere except at rasterized edges (vector fill and glyph
// outlines), where re-rasterizing one band at a time restarts the
// scanline coverage accumulation and can round slightly differently
// (observed: one level on fill edges, two on a single glyph edge).
// Every channel must still be within 2 — the tolerance the raster
// package already uses against the standard draw implementation —
// and anything larger is a real band-boundary bug.
func samePixelsBanded(t *testing.T, got, want *image.NRGBA) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds = %v, want %v", got.Bounds(), want.Bounds())
	}
	b := want.Bounds()
	diffs := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g, w := got.NRGBAAt(x, y), want.NRGBAAt(x, y)
			for _, pair := range [][2]uint8{{g.R, w.R}, {g.G, w.G}, {g.B, w.B}, {g.A, w.A}} {
				d := int(pair[0]) - int(pair[1])
				if d < -2 || d > 2 {
					if diffs < 10 {
						t.Errorf("pixel (%d,%d) = %v, want %v (channel off by %d)", x, y, g, w, d)
					}
					diffs++
					break
				}
			}
		}
	}
	if diffs > 0 {
		t.Fatalf("%d pixels differ by more than 2", diffs)
	}
}
