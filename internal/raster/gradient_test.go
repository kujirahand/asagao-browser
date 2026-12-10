package raster

import (
	"image/color"
	"testing"
)

func closeTo(c color.NRGBA, r, g, b uint8, tol int) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, r) <= tol && d(c.G, g) <= tol && d(c.B, b) <= tol
}

func TestLinearGradientPixels(t *testing.T) {
	fonts := testFonts(t)
	// A 100×20pt box at scale 2 is 200×40 px, painted over a white page.
	src := `<body style="margin:0"><div style="width:100pt;padding-top:20pt;background-image:linear-gradient(to right, rgb(255, 0, 0), rgb(0, 0, 255))"></div></body>`
	pages := layoutPages(t, fonts, src)
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img := imgs[0]
	// Pixel centers 0.5, 100.5 and 199.5 are at 0.25%, 50.25% and 99.75% of
	// the 200px line.
	if c := at(t, img, 0, 20); !closeTo(c, 254, 0, 1, 2) {
		t.Errorf("left pixel = %+v, want about red", c)
	}
	if c := at(t, img, 100, 20); !closeTo(c, 127, 0, 128, 3) {
		t.Errorf("center pixel = %+v, want about (127, 0, 128)", c)
	}
	if c := at(t, img, 199, 20); !closeTo(c, 1, 0, 254, 2) {
		t.Errorf("right pixel = %+v, want about blue", c)
	}
	// Past the box the page stays white.
	if c := at(t, img, 210, 20); !closeTo(c, 255, 255, 255, 0) {
		t.Errorf("outside pixel = %+v, want white", c)
	}
	// The gradient is the same on every row of a horizontal gradient.
	if a, b := at(t, img, 60, 2), at(t, img, 60, 38); a != b {
		t.Errorf("rows differ: %+v vs %+v", a, b)
	}
}

func TestLinearGradientRoundedAndAlpha(t *testing.T) {
	fonts := testFonts(t)
	// A 20pt radius on a 40×20 box becomes 10pt, so the top-left pixel is
	// outside the curve while the middle is painted. Half-transparent stops
	// blend with the white page.
	src := `<body style="margin:0"><div style="width:40pt;padding-top:20pt;border-radius:20pt;background-image:linear-gradient(rgba(0, 0, 0, 0.5), rgba(0, 0, 0, 0.5))"></div></body>`
	pages := layoutPages(t, fonts, src)
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img := imgs[0]
	if c := at(t, img, 0, 0); !closeTo(c, 255, 255, 255, 0) {
		t.Errorf("clipped corner = %+v, want white", c)
	}
	if c := at(t, img, 40, 20); !closeTo(c, 127, 127, 127, 2) {
		t.Errorf("blended pixel = %+v, want about gray", c)
	}
}

// TestGradientInsideClipLayerKeepsBackdrop checks that a faint gradient drawn
// inside an overflow clip (a transparent offscreen layer) blends with the
// backdrop instead of turning opaque black (Issue #677, GitHub's Skeleton
// shimmer).
func TestGradientInsideClipLayerKeepsBackdrop(t *testing.T) {
	fonts := testFonts(t)
	src := `<body style="margin:0"><div style="width:100pt;height:20pt;background:rgb(238,238,238);position:relative;overflow:hidden"><div style="position:absolute;top:0;left:0;width:100%;height:100%;background:linear-gradient(75deg,#0000 29%,#00000008 31%,#00000005 70%,#0000 72%)"></div></div></body>`
	pages := layoutPages(t, fonts, src)
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []int{10, 100, 190} {
		if c := at(t, imgs[0], x, 20); !closeTo(c, 236, 236, 236, 8) || c.A != 255 {
			t.Errorf("pixel at x=%d = %+v, want about rgb(238,238,238) opaque", x, c)
		}
	}
}
