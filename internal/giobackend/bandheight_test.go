package giobackend

import (
	"math"
	"testing"
)

// TestBandHeightAlignsToDevicePixels guards the choice of bandHeight:
// the viewer scales page points to device pixels by PxPerDp × 4/3, so
// band boundaries land on integer device pixels — and a band-crossing
// image gets no seam line (Issue #461) — only when bandHeight is a
// multiple of 3pt, for the usual PxPerDp values.
func TestBandHeightAlignsToDevicePixels(t *testing.T) {
	for _, pxPerDp := range []float64{1, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 3} {
		px := bandHeight * pxPerDp * 4 / 3
		if math.Abs(px-math.Round(px)) > 1e-9 {
			t.Errorf("bandHeight %v at PxPerDp %v: boundary at %v px, not an integer device pixel", bandHeight, pxPerDp, px)
		}
	}
}
