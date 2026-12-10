package layout

import (
	"math"
	"testing"
)

// The ch tests use the embedded Go Regular fixture font, whose '0'
// advance is 0.556em — not the 0.5em the engine used to approximate
// ch with — so the assertions below distinguish the real resolution
// from the approximation deterministically, on any machine.

// TestChWidthUsesZeroAdvance: a box sized in ch must come out as wide
// as the same number of '0' glyphs in the element's font.
func TestChWidthUsesZeroAdvance(t *testing.T) {
	pages := layoutWithFonts(t, `<body style="margin:0">`+
		`<div style="width:10ch;font-size:16px;background:#eee">x</div>`+
		`<div style="display:inline-block;font-size:16px;background:#ddd">0000000000</div>`+
		`<div style="width:calc(10ch);font-size:16px;background:#ccc">x</div>`+
		`</body>`, Options{}, invoiceFonts(t))
	rects := filledRects(pages[0])
	if len(rects) != 3 {
		t.Fatalf("filled rects = %d, want 3", len(rects))
	}
	plain, zeros, calc := rects[0].W, rects[1].W, rects[2].W
	if math.Abs(plain-zeros) > 0.5 {
		t.Errorf("width:10ch = %vpt, ten '0' glyphs = %vpt; they must agree", plain, zeros)
	}
	if math.Abs(calc-zeros) > 0.5 {
		t.Errorf("width:calc(10ch) = %vpt, ten '0' glyphs = %vpt; they must agree", calc, zeros)
	}
}

// TestChMarginUsesZeroAdvance: margins resolve through the same
// font-aware path (boxMetrics), so a 10ch margin offsets the box by
// exactly the width of ten '0' glyphs.
func TestChMarginUsesZeroAdvance(t *testing.T) {
	pages := layoutWithFonts(t, `<body style="margin:0">`+
		`<div style="margin-left:10ch;font-size:16px;background:#eee">x</div>`+
		`<div style="display:inline-block;font-size:16px;background:#ddd">0000000000</div>`+
		`</body>`, Options{}, invoiceFonts(t))
	rects := filledRects(pages[0])
	if len(rects) != 2 {
		t.Fatalf("filled rects = %d, want 2", len(rects))
	}
	if d := rects[0].X - rects[1].W; math.Abs(d) > 0.5 {
		t.Errorf("margin-left:10ch starts at %vpt, ten '0' glyphs are %vpt wide; offset = %v", rects[0].X, rects[1].W, d)
	}
}
