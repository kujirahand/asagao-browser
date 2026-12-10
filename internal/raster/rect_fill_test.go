package raster

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func within(a, b uint8, tol int) bool {
	d := int(a) - int(b)
	return d >= -tol && d <= tol
}

// TestRectFillFractionalTranslucent: a fractional, translucent rect over a
// white page and inside a transparent clip layer. Interior pixels get the
// plain source-over result, edge pixels are scaled by their coverage, and a
// transparent destination keeps a correct alpha.
func TestRectFillFractionalTranslucent(t *testing.T) {
	col := color.NRGBA{R: 255, A: 128}
	// x: 10.5..30.5, y: 10.25..20.75
	const x, y, right, bottom = 10.5, 10.25, 30.5, 20.75

	white := image.NewNRGBA(image.Rect(0, 0, 50, 40))
	draw.Draw(white, white.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	(&renderer{dst: white}).rectFill(col, x, y, right, bottom)

	layer := image.NewNRGBA(image.Rect(0, 0, 50, 40))
	(&renderer{dst: layer}).rectFill(col, x, y, right, bottom)

	// A clip layer's bounds start at the clip rectangle, not at the
	// origin; absolute coordinates must still land on the same pixels.
	shifted := image.NewNRGBA(image.Rect(5, 5, 55, 45))
	(&renderer{dst: shifted}).rectFill(col, x, y, right, bottom)
	if c := shifted.NRGBAAt(20, 15); c.R != 255 || !within(c.A, 128, 2) {
		t.Errorf("shifted interior = %v, want A about 128", c)
	}
	if c := shifted.NRGBAAt(10, 15); c.R != 255 || !within(c.A, 64, 2) {
		t.Errorf("shifted left edge = %v, want A about 64", c)
	}

	// Interior (cov 1): 50% red over white is (255,127,127); over clear it
	// is the source itself.
	if c := white.NRGBAAt(20, 15); c.R != 255 || !within(c.G, 127, 2) || !within(c.B, 127, 2) || c.A != 255 {
		t.Errorf("white interior = %v", c)
	}
	if c := layer.NRGBAAt(20, 15); c.R != 255 || c.G != 0 || c.B != 0 || !within(c.A, 128, 2) {
		t.Errorf("layer interior = %v", c)
	}
	// Left edge pixel x=10: coverage 0.5 -> effective alpha 64.
	if c := white.NRGBAAt(10, 15); !within(c.G, 191, 2) || c.A != 255 {
		t.Errorf("white left edge = %v, want G about 191", c)
	}
	if c := layer.NRGBAAt(10, 15); c.R != 255 || c.G != 0 || !within(c.A, 64, 2) {
		t.Errorf("layer left edge = %v, want A about 64", c)
	}
	// Top-left corner pixel (10,10): coverage 0.5*0.75 -> alpha about 48.
	if c := layer.NRGBAAt(10, 10); c.R != 255 || !within(c.A, 48, 2) {
		t.Errorf("layer corner = %v, want A about 48", c)
	}
	// Bottom edge pixel y=20: coverage 0.75 -> alpha 96.
	if c := layer.NRGBAAt(20, 20); !within(c.A, 96, 2) {
		t.Errorf("layer bottom edge = %v, want A about 96", c)
	}
	// Outside stays untouched.
	if c := white.NRGBAAt(31, 15); c != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("white outside = %v", c)
	}
	if c := layer.NRGBAAt(9, 15); c.A != 0 {
		t.Errorf("layer outside = %v", c)
	}
	if c := layer.NRGBAAt(20, 21); c.A != 0 {
		t.Errorf("layer below = %v", c)
	}
}

// A rect thinner than a pixel has no interior and is blended by coverage.
func TestRectFillSubPixel(t *testing.T) {
	layer := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	(&renderer{dst: layer}).rectFill(color.NRGBA{B: 255, A: 255}, 2.25, 5.5, 12.75, 6.0)
	// y coverage 0.5 -> alpha 128; the left pixel is also 0.75 covered in x.
	if c := layer.NRGBAAt(5, 5); c.B != 255 || !within(c.A, 128, 2) {
		t.Errorf("middle = %v, want A about 128", c)
	}
	if c := layer.NRGBAAt(2, 5); !within(c.A, 96, 2) {
		t.Errorf("left = %v, want A about 96", c)
	}
	if c := layer.NRGBAAt(5, 6); c.A != 0 {
		t.Errorf("below = %v", c)
	}
}
