package giobackend

import (
	"math"
	"testing"

	"gioui.org/op"

	"github.com/kujirahand/asagao-browser/internal/text"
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

func newScaledTestPage(h float64) *Page {
	return &Page{
		Width:   600,
		Height:  h,
		builder: &builder{glyphs: map[glyphKey][]text.Segment{}},
		bands:   map[int]*pageBand{},
	}
}

// TestDrawScaledSnapsBandsToDevicePixels checks that every band boundary
// lands on an integer device pixel for arbitrary display scales (Issue #801).
func TestDrawScaledSnapsBandsToDevicePixels(t *testing.T) {
	for _, k := range []float64{1.167, 2.334, 1.3, 0.97, 4.0 / 3, 8.0 / 3} {
		p := newScaledTestPage(bandHeight*7 + 41.3)
		var ops op.Ops
		p.DrawScaled(&ops, 0, p.Height, k)
		n := int(math.Ceil(p.Height/p.bandHeightPt())) - 1
		for idx := 0; idx <= n; idx++ {
			top, bottom := p.bandTopBottom(idx)
			if px := top * k; math.Abs(px-math.Round(px)) > 1e-6 {
				t.Errorf("k=%v band %d top %v pt = %v px, not an integer", k, idx, top, px)
			}
			if idx < n {
				if px := bottom * k; math.Abs(px-math.Round(px)) > 1e-6 {
					t.Errorf("k=%v band %d bottom %v pt = %v px, not an integer", k, idx, bottom, px)
				}
			}
		}
	}
}

// TestDrawScaledResetsBandsOnScaleChange checks that changing the scale
// discards the recorded bands and band index and re-records with the new
// band count.
func TestDrawScaledResetsBandsOnScaleChange(t *testing.T) {
	p := newScaledTestPage(bandHeight * 6)
	var ops op.Ops
	p.DrawScaled(&ops, 0, p.Height, 1)
	if len(p.bands) != 6 || p.bandIdx == nil {
		t.Fatalf("k=1: bands=%d bandIdx nil=%v, want 6 bands and an index", len(p.bands), p.bandIdx == nil)
	}
	old := p.bands[0]
	p.DrawScaled(&ops, 0, p.Height, 1) // same scale: cache kept
	if p.bands[0] != old {
		t.Errorf("same scale re-recorded band 0")
	}
	// k=1.167 makes bandPx=301 and bh≈257.93pt, so the same page needs
	// 7 bands instead of 6: both the count and the index must change.
	p.DrawScaled(&ops, 0, p.Height, 1.167)
	want := int(math.Ceil(p.Height / p.bandHeightPt()))
	if want == 6 {
		t.Fatalf("test setup: k=1.167 should change the band count, bh=%v", p.bandHeightPt())
	}
	if len(p.bands) != want {
		t.Errorf("k=1.167: bands=%d, want %d", len(p.bands), want)
	}
	if p.bands[0] == old {
		t.Errorf("scale change kept the old band 0")
	}
	if bi := p.getBandIndex(); len(bi.bandLists) != want {
		t.Errorf("k=1.167: bandIdx has %d bands, want %d", len(bi.bandLists), want)
	}
}
