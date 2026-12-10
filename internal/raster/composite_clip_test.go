package raster

import (
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/draw"
)

// patternNRGBA fills r with a deterministic mix of transparent, opaque and
// translucent pixels. With translucentOnly, no pixel is fully transparent
// or fully opaque.
func patternNRGBA(r image.Rectangle, seed uint32, translucentOnly bool) *image.NRGBA {
	img := image.NewNRGBA(r)
	x := seed
	next := func() uint8 {
		x = x*1664525 + 1013904223
		return uint8(x >> 24)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			c := color.NRGBA{R: next(), G: next(), B: next(), A: next()}
			k := next() % 4
			if translucentOnly {
				if c.A == 0 || c.A == 255 {
					c.A = 100
				}
			} else if k == 0 {
				c.A = 0
			} else if k == 1 {
				c.A = 255
			}
			img.SetNRGBA(xx, y, c)
		}
	}
	return img
}

func within2(a, b uint8) bool {
	d := int(a) - int(b)
	return d >= -2 && d <= 2
}

func TestCompositeClipMatchesDraw(t *testing.T) {
	base := image.Rect(0, 0, 40, 30)
	for _, rect := range []image.Rectangle{base, image.Rect(5, 7, 33, 25)} {
		for _, alpha := range []float64{1, 0.5, 0.2, 0.83} {
			for _, translucentDst := range []bool{false, true} {
				src := patternNRGBA(rect, 11, false)
				dst := patternNRGBA(base, 29, translucentDst)
				want := image.NewNRGBA(base)
				copy(want.Pix, dst.Pix)
				if alpha < 1 {
					mask := image.NewUniform(color.Alpha{A: uint8(alpha*255 + 0.5)})
					draw.DrawMask(want, rect, src, rect.Min, mask, image.Point{}, draw.Over)
				} else {
					draw.Draw(want, rect, src, rect.Min, draw.Over)
				}
				compositeClip(dst, rect, src, alpha)
				for y := base.Min.Y; y < base.Max.Y; y++ {
					for x := base.Min.X; x < base.Max.X; x++ {
						g, w := dst.NRGBAAt(x, y), want.NRGBAAt(x, y)
						if !within2(g.R, w.R) || !within2(g.G, w.G) || !within2(g.B, w.B) || !within2(g.A, w.A) {
							t.Fatalf("rect=%v alpha=%v translucentDst=%v (%d,%d): got %v want %v",
								rect, alpha, translucentDst, x, y, g, w)
						}
					}
				}
			}
		}
	}
}

func TestCompositeClipEmptyLayerLeavesDst(t *testing.T) {
	base := image.Rect(0, 0, 16, 16)
	dst := patternNRGBA(base, 5, true)
	before := append([]uint8(nil), dst.Pix...)
	layer := image.Rect(2, 2, 12, 12)
	for _, alpha := range []float64{1, 0.4} {
		compositeClip(dst, layer, image.NewNRGBA(layer), alpha)
		for i, v := range dst.Pix {
			if v != before[i] {
				t.Fatalf("alpha=%v: byte %d changed", alpha, i)
			}
		}
	}
}
