//go:build browser

package giobackend

import "testing"

// svgRasterSize: the intrinsic size is the floor, twice the
// display size (pt to px) wins when larger, and 2048 px caps
// each side keeping the ratio.
func TestSVGRasterSize(t *testing.T) {
	cases := []struct {
		cw, ch   int
		hw, hh   float64
		wantW, h int
	}{
		{40, 20, 0, 0, 40, 20},             // no hint: intrinsic
		{40, 20, 30, 15, 80, 40},           // display 30pt = 40px, x2 = 80
		{400, 200, 30, 15, 400, 200},       // intrinsic larger than the hint
		{100, 100, 3000, 3000, 2048, 2048}, // capped
		{100, 50, 3000, 1500, 2048, 1024},  // cap keeps the ratio
	}
	for _, c := range cases {
		w, h := svgRasterSize(c.cw, c.ch, c.hw, c.hh)
		if w != c.wantW || h != c.h {
			t.Errorf("svgRasterSize(%d,%d, %v,%v) = %d,%d; want %d,%d",
				c.cw, c.ch, c.hw, c.hh, w, h, c.wantW, c.h)
		}
	}
}
