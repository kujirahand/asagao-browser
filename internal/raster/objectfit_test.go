package raster

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// TestRenderObjectFit draws a 40x20 px (30x15 pt) red image end to end
// (HTML -> layout -> raster) and checks the painted bounds: contain must
// letterbox inside the box, and cover must be clipped to the box instead
// of painting its overflowing concrete size.
func TestRenderObjectFit(t *testing.T) {
	fonts := testFonts(t)
	uri := redPNGDataURI(t, 40, 20)
	cases := []struct {
		name  string
		style string
		w, h  int // painted size in pixels (scale 1)
		minX  int
		minY  int
	}{
		// Box 120x90 pt: contain scales by 4 to 120x60, centred
		// vertically (15 pt of empty space above and below).
		{"contain", `width:160px;height:120px;object-fit:contain`, 120, 60, 0, 15},
		// Box 60x60 pt: cover scales by 4 to 120x60; without the clip
		// the paint would be 120 px wide.
		{"cover", `width:80px;height:80px;object-fit:cover`, 60, 60, 0, 0},
		// Box 120x90 pt: none keeps 30x15, centred.
		{"none", `width:160px;height:120px;object-fit:none`, 30, 15, 45, 38},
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
			box, ok := inkBounds(imgs[0])
			if !ok {
				t.Fatal("image was not drawn")
			}
			if box.Dx() != c.w || box.Dy() != c.h || box.Min.X != c.minX || box.Min.Y != c.minY {
				t.Errorf("painted = %v, want %dx%d at %d,%d", box, c.w, c.h, c.minX, c.minY)
			}
		})
	}
}
