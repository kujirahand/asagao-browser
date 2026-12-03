package raster

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

func solidURI(t *testing.T, w, h int, c color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func at(t *testing.T, img image.Image, x, y int) color.NRGBA {
	t.Helper()
	c, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if !ok {
		t.Fatalf("pixel %d,%d is not NRGBA", x, y)
	}
	return c
}

func TestBackgroundImagePixels(t *testing.T) {
	fonts := testFonts(t)
	red := solidURI(t, 8, 8, color.NRGBA{R: 255, A: 255})
	// 8px → 6pt tile at the padding-box origin. The box is 40×20pt.
	src := `<body style="margin:0"><div style="width:40pt;padding-top:20pt;background-color:blue;background-image:url(` + red + `);background-repeat:no-repeat"></div></body>`
	pages := layoutPages(t, fonts, src)
	imgs, err := Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img := imgs[0]
	// scale 2: 6pt covers pixels 0..12. A point further right is the blue color.
	if c := at(t, img, 2, 2); c.R < 200 || c.B > 30 {
		t.Errorf("image pixel = %+v, want red", c)
	}
	if c := at(t, img, 40, 4); c.B < 200 || c.R > 30 {
		t.Errorf("color pixel = %+v, want blue", c)
	}

	// border-radius clips both the color and the image. A 20pt radius on a
	// 40×20 box is scaled to 10pt, so the top-left pixel sits outside the curve.
	src = `<body style="margin:0"><div style="width:40pt;padding-top:20pt;background-color:blue;background-image:url(` + red + `);background-size:cover;border-radius:20pt"></div></body>`
	pages = layoutPages(t, fonts, src)
	imgs, err = Render(pages, fonts, "", false, 2)
	if err != nil {
		t.Fatal(err)
	}
	img = imgs[0]
	if c := at(t, img, 0, 0); c.R < 250 || c.G < 250 || c.B < 250 {
		t.Errorf("rounded corner = %+v, want the page white", c)
	}
	if c := at(t, img, 40, 20); c.R < 200 {
		t.Errorf("cover center = %+v, want the red image", c)
	}

	// A 2×1 image, left red and right blue, repeated every 10pt.
	strip := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	strip.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	strip.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, strip); err != nil {
		t.Fatal(err)
	}
	page := &layout.Page{Width: pageW, Height: pageH, Items: []layout.Item{
		layout.BackgroundImageItem{
			Src: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
			X:   0, Y: 0, W: 30, H: 10,
			OriginX: 0, OriginY: 0, TileW: 10, TileH: 10,
			RepeatX: true, RepeatY: true,
		},
	}}
	imgs, err = Render([]*layout.Page{page}, fonts, "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	img = imgs[0]
	if c := at(t, img, 2, 2); c.R < 200 {
		t.Errorf("first tile left = %+v, want red", c)
	}
	if c := at(t, img, 7, 2); c.B < 200 {
		t.Errorf("first tile right = %+v, want blue", c)
	}
	if c := at(t, img, 12, 2); c.R < 200 {
		t.Errorf("second tile left = %+v, want red", c)
	}
	if c := at(t, img, 32, 2); c.R < 250 || c.B < 250 {
		t.Errorf("outside the clip = %+v, want white", c)
	}
}

// The same background URL is decoded once, however many times it is painted.
func TestBackgroundDecodedOnce(t *testing.T) {
	uri := solidURI(t, 4, 4, color.NRGBA{R: 255, A: 255})
	r := &renderer{
		scale:  1,
		k:      1,
		dst:    image.NewNRGBA(image.Rect(0, 0, 8, 8)),
		images: map[string]image.Image{},
		failed: map[string]error{},
	}
	it := layout.BackgroundImageItem{Src: uri, W: 8, H: 8, TileW: 4, TileH: 4, RepeatX: true, RepeatY: true}
	for i := 0; i < 5; i++ {
		r.background(it)
	}
	if r.totalPixels != 16 {
		t.Fatalf("decoded pixels = %d, want 16", r.totalPixels)
	}
}
