package raster

import (
	"image/color"
	"testing"
)

func near(a, b uint8) bool {
	d := int(a) - int(b)
	return d >= -3 && d <= 3
}

// opacityPixel renders src at 2px/pt and returns the pixel at (10, 10),
// inside a box that starts at the page origin.
func opacityPixel(t *testing.T, src string) color.NRGBA {
	t.Helper()
	fonts := testFonts(t)
	imgs, err := Render(layoutPages(t, fonts, src), fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	return at(t, imgs[0], 10, 10)
}

func TestOpacityBlendsOverWhite(t *testing.T) {
	red := solidURI(t, 8, 8, color.NRGBA{R: 255, A: 255})
	for name, src := range map[string]string{
		"background-color": `<body style="margin:0"><div style="width:40pt;height:20pt;background:red;opacity:0.5"></div></body>`,
		"nested":           `<body style="margin:0"><div style="opacity:0.5"><div style="width:40pt;height:20pt;background:red"></div></div></body>`,
		"image":            `<body style="margin:0"><img src="` + red + `" style="display:block;width:40pt;height:20pt;opacity:0.5"></body>`,
		"background-image": `<body style="margin:0"><div style="width:40pt;height:20pt;background:url(` + red + `);opacity:0.5"></div></body>`,
	} {
		if c := opacityPixel(t, src); !near(c.R, 255) || !near(c.G, 128) || !near(c.B, 128) {
			t.Errorf("%s: pixel = %+v, want about (255,128,128)", name, c)
		}
	}
	// opacity:1 stays opaque red.
	src := `<body style="margin:0"><div style="width:40pt;height:20pt;background:red;opacity:1"></div></body>`
	if c := opacityPixel(t, src); c.G > 3 || c.B > 3 {
		t.Errorf("opacity:1 pixel = %+v, want red", c)
	}
}
