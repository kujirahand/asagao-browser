package svgimg

import (
	"strings"
	"testing"
)

// The raster limits keep a hostile SVG (huge width/height or
// viewBox) from allocating gigabytes in Decode/Rasterize, including
// for callers that never check the size themselves (Issue #330).
func TestCheckRasterSize(t *testing.T) {
	tests := []struct {
		w, h int
		ok   bool
	}{
		{1, 1, true},
		{MaxDim, 1, true},               // exactly one side at the cap
		{MaxDim + 1, 1, false},          // one side over the cap
		{1, MaxDim + 1, false},          // other side over the cap
		{6000, 5500, true},              // exactly MaxPixels in total
		{6000, 5501, false},             // one row over MaxPixels
		{0, 10, false},                  // zero is invalid
		{10, -1, false},                 // negative is invalid
		{100000, 100000, false},         // the OOM case from Issue #330
		{1073741824, 1073741824, false}, // huge even on a 32-bit int; the product is int64
	}
	for _, tt := range tests {
		if err := checkRasterSize(tt.w, tt.h); (err == nil) != tt.ok {
			t.Errorf("checkRasterSize(%d, %d) err = %v, want ok=%v", tt.w, tt.h, err, tt.ok)
		}
	}
}

func TestDecodeRejectsOversizedSVG(t *testing.T) {
	const ns = `xmlns="http://www.w3.org/2000/svg"`
	for _, svg := range []string{
		`<svg ` + ns + ` width="100000" height="100000"><rect width="10" height="10"/></svg>`,
		`<svg ` + ns + ` width="8193" height="10"><rect width="10" height="10"/></svg>`,
		`<svg ` + ns + ` viewBox="0 0 100000 100000"><rect width="10" height="10"/></svg>`,
		`<svg ` + ns + ` width="6000" height="5501"><rect width="10" height="10"/></svg>`,
	} {
		if _, err := Decode([]byte(svg)); err == nil {
			t.Errorf("Decode(%s...) succeeded, want a size-limit error", svg[:60])
		}
	}
	// A size exactly at the side cap still decodes.
	img, err := Decode([]byte(`<svg ` + ns + ` width="8192" height="2"><rect width="8192" height="2"/></svg>`))
	if err != nil {
		t.Fatalf("Decode at the cap: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 8192 || b.Dy() != 2 {
		t.Fatalf("Decode at the cap bounds = %v, want 8192x2", b)
	}
}

func TestRasterizeRejectsOversized(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`)
	if _, err := Rasterize(svg, 8193, 10); err == nil || !strings.Contains(err.Error(), "exceeds the limit") {
		t.Fatalf("Rasterize(8193x10) err = %v, want a size-limit error", err)
	}
}
