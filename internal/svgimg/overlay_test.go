package svgimg

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// solidPNGURI returns a data: URI of a w x h PNG filled with c.
func solidPNGURI(t *testing.T, w, h int, c color.NRGBA) string {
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

// countNonWhite counts pixels in r that are not (near) white.
func countNonWhite(img *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if p.A != 0 && (p.R < 200 || p.G < 200 || p.B < 200) {
				n++
			}
		}
	}
	return n
}

func whiteBackground(w, h int, body string, extra string) []byte {
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%d" height="%d" %s><rect x="-1000" y="-1000" width="9000" height="9000" fill="#ffffff"/>%s</svg>`, w, h, extra, body))
}

func requireFonts(t *testing.T) {
	t.Helper()
	if defaultOverlayFonts() == nil {
		t.Skip("no system fonts available")
	}
}

func TestRasterizeDrawsText(t *testing.T) {
	requireFonts(t)
	svg := whiteBackground(200, 60,
		`<text x="10" y="40" font-size="30" fill="#000000" textLength="120" lengthAdjust="spacing">Hello</text>`, "")
	img, err := Rasterize(svg, 200, 60)
	if err != nil {
		t.Fatal(err)
	}
	if n := countNonWhite(img, image.Rect(10, 10, 140, 45)); n < 100 {
		t.Errorf("text area has %d dark pixels, want >= 100", n)
	}
	if n := countNonWhite(img, image.Rect(150, 0, 200, 60)); n != 0 {
		t.Errorf("area right of the text has %d dark pixels, want 0", n)
	}
	// textLength spreads the glyphs to ~120 units: ink must reach near x=130.
	if n := countNonWhite(img, image.Rect(105, 10, 135, 45)); n == 0 {
		t.Error("textLength did not stretch the text to its width")
	}
}

func TestRasterizeTextFillNoneAndTransformSkipped(t *testing.T) {
	requireFonts(t)
	svg := whiteBackground(200, 60,
		`<text x="10" y="40" font-size="30" fill="none">Hello</text>`+
			`<text x="10" y="40" font-size="30" transform="translate(50 0)">Hello</text>`, "")
	img, err := Rasterize(svg, 200, 60)
	if err != nil {
		t.Fatal(err)
	}
	if n := countNonWhite(img, img.Bounds()); n != 0 {
		t.Errorf("fill=none / transformed text drew %d pixels, want 0", n)
	}
}

// dominantColor reports whether most dark pixels in r are reddish or bluish.
func dominantColor(img *image.RGBA, r image.Rectangle) string {
	var red, blue int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if p.R > 150 && p.B < 100 {
				red++
			}
			if p.B > 150 && p.R < 100 {
				blue++
			}
		}
	}
	switch {
	case red > blue && red > 20:
		return "red"
	case blue > red && blue > 20:
		return "blue"
	}
	return ""
}

func TestRasterizeTextStyleCascade(t *testing.T) {
	requireFonts(t)
	// The last style="" declaration wins: blue, not red.
	svg := whiteBackground(200, 60,
		`<text x="10" y="40" font-size="30" style="fill:#ff0000; fill:#0000ff">Hello</text>`, "")
	img, err := Rasterize(svg, 200, 60)
	if err != nil {
		t.Fatal(err)
	}
	if got := dominantColor(img, image.Rect(10, 10, 140, 45)); got != "blue" {
		t.Errorf("duplicate fill: dominant = %q, want blue", got)
	}
	// Note: an invalid fill anywhere makes oksvg reject the whole
	// document before the overlay runs, so the overlay's own
	// ignore-invalid-fill guard is not reachable through Rasterize
	// and is not tested here.
}

func TestRasterizeTextConcurrent(t *testing.T) {
	requireFonts(t)
	svg := whiteBackground(200, 60,
		`<text x="10" y="40" font-size="30" fill="#000000">Hello</text>`, "")
	// The overlay font set is shared between goroutines; run under
	// -race this fails if FaceFor / Advance mutate it unsafely.
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			img, err := Rasterize(svg, 200, 60)
			if err == nil && countNonWhite(img, image.Rect(10, 10, 140, 45)) < 100 {
				err = fmt.Errorf("text not drawn")
			}
			done <- err
		}()
	}
	for i := 0; i < 8; i++ {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

func TestRasterizeDrawsDataURIImage(t *testing.T) {
	uri := solidPNGURI(t, 4, 4, color.NRGBA{R: 255, A: 255})
	svg := whiteBackground(100, 100,
		fmt.Sprintf(`<image x="20" y="30" width="40" height="40" xlink:href="%s"/>`, uri), "")
	img, err := Rasterize(svg, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(40, 50); got.R < 240 || got.G > 15 || got.B > 15 {
		t.Errorf("pixel inside image = %v, want red", got)
	}
	if got := img.RGBAAt(10, 50); got.R < 240 || got.G < 240 || got.B < 240 {
		t.Errorf("pixel outside image = %v, want white", got)
	}
}

func TestRasterizeImageAspectRatio(t *testing.T) {
	uri := solidPNGURI(t, 10, 10, color.NRGBA{B: 255, A: 255})
	body := func(par string) []byte {
		return whiteBackground(100, 100,
			fmt.Sprintf(`<image x="0" y="0" width="100" height="40" preserveAspectRatio="%s" href="%s"/>`, par, uri), "")
	}
	meet, err := Rasterize(body("xMidYMid meet"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	// 10x10 into 100x40: a centred 40x40 square at x 30..70.
	if got := meet.RGBAAt(50, 20); got.B < 240 || got.R > 15 {
		t.Errorf("meet centre = %v, want blue", got)
	}
	if got := meet.RGBAAt(10, 20); got.R < 240 {
		t.Errorf("meet margin = %v, want white", got)
	}
	none, err := Rasterize(body("none"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := none.RGBAAt(10, 20); got.B < 240 || got.R > 15 {
		t.Errorf("none stretched pixel = %v, want blue", got)
	}
}

func TestRasterizeOverlayHonoursViewBoxScale(t *testing.T) {
	// A 100x50 user-unit canvas drawn at 400x200 (scale 4): the image at
	// (10,10) 20x20 covers pixels 40..120.
	uri := solidPNGURI(t, 2, 2, color.NRGBA{G: 255, A: 255})
	svg := []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="#ffffff"/><image x="10" y="10" width="20" height="20" href="%s"/></svg>`, uri))
	img, err := Rasterize(svg, 400, 200)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(80, 80); got.G < 240 || got.R > 15 || got.B > 15 {
		t.Errorf("scaled image centre = %v, want green", got)
	}
	if got := img.RGBAAt(30, 80); got.R < 240 || got.B < 240 {
		t.Errorf("left of scaled image = %v, want white", got)
	}
	if got := img.RGBAAt(130, 80); got.R < 240 || got.B < 240 {
		t.Errorf("right of scaled image = %v, want white", got)
	}

	requireFonts(t)
	// Text in the same scaled canvas: baseline y=40 -> pixel 160, size 20
	// -> 80px tall, so ink sits around x 40.., y 90..165.
	svg = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="#ffffff"/><text x="10" y="40" font-size="20" fill="#000">H</text></svg>`)
	img, err = Rasterize(svg, 400, 200)
	if err != nil {
		t.Fatal(err)
	}
	if n := countNonWhite(img, image.Rect(40, 85, 160, 168)); n < 200 {
		t.Errorf("scaled text area has %d dark pixels, want >= 200", n)
	}
	if n := countNonWhite(img, image.Rect(0, 0, 400, 80)); n != 0 {
		t.Errorf("area above the scaled text has %d dark pixels, want 0", n)
	}
}

func TestRasterizeExternalImageSkipped(t *testing.T) {
	svg := whiteBackground(50, 50, `<image x="0" y="0" width="50" height="50" href="missing.png"/>`, "")
	img, err := Rasterize(svg, 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	if n := countNonWhite(img, img.Bounds()); n != 0 {
		t.Errorf("external image drew %d pixels, want 0", n)
	}
}
