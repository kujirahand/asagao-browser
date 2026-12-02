package svgimg

import (
	"image/color"
	"testing"
)

const rectSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="#ff0000"/></svg>`

func TestIsSVG(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{rectSVG, true},
		{"<?xml version=\"1.0\"?>\n" + rectSVG, true},
		{"<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\">\n<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 432 370\"></svg>", true},
		{"<!-- comment --><svg></svg>", true},
		{"\xef\xbb\xbf<svg></svg>", true},
		{"<html><body>x</body></html>", false},
		{"<svgx></svgx>", false},
		{"not an image", false},
		{"", false},
	}
	for _, c := range cases {
		if got := IsSVG([]byte(c.in)); got != c.want {
			t.Errorf("IsSVG(%q) = %v, want %v", c.in[:min(30, len(c.in))], got, c.want)
		}
	}
}

func TestConfig(t *testing.T) {
	cases := []struct {
		in   string
		w, h int
	}{
		{rectSVG, 40, 20},
		{`<svg viewBox="0 0 432 370"></svg>`, 432, 370},
		{`<svg width="250" viewBox="0 0 432 370"></svg>`, 250, 214},
		{`<svg height="185" viewBox="0 0 432 370"></svg>`, 216, 185},
		{`<svg width="72pt" height="36pt"></svg>`, 96, 48},
		{`<svg width="25.4mm" height="25.4mm"></svg>`, 96, 96},
		{`<svg></svg>`, 300, 150},
		{`<svg width="100"></svg>`, 100, 50},
		{`<svg width='30' height='10'></svg>`, 30, 10},
	}
	for _, c := range cases {
		w, h, ok := Config([]byte(c.in))
		if !ok || w != c.w || h != c.h {
			t.Errorf("Config(%s) = %d,%d,%v; want %d,%d,true", c.in, w, h, ok, c.w, c.h)
		}
	}
	if _, _, ok := Config([]byte("<html>")); ok {
		t.Error("Config of a non-SVG should not be ok")
	}
}

func TestConfigEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		in   string
		w, h int
	}{
		{"spaces around =", `<svg width = "40" height = "20"></svg>`, 40, 20},
		{"svg inside a comment is not the root", `<!-- <svg width="1" height="1"> --><svg width="400" height="200"></svg>`, 400, 200},
		{"NaN width falls back", `<svg width="NaN" viewBox="0 0 200 100"></svg>`, 200, 100},
		{"Inf height falls back", `<svg width="50" height="Inf" viewBox="0 0 200 100"></svg>`, 50, 25},
		{"percent of viewBox", `<svg width="50%" viewBox="0 0 200 100"></svg>`, 100, 50},
	}
	for _, c := range cases {
		w, h, ok := Config([]byte(c.in))
		if !ok || w != c.w || h != c.h {
			t.Errorf("%s: Config = %d,%d,%v; want %d,%d,true", c.name, w, h, ok, c.w, c.h)
		}
	}
}

func TestCouldBeSVG(t *testing.T) {
	for _, in := range []string{"", "<", "<s", "<!--", "<!-- long comment stil", "<?xml version=", "<svg", "<svg width="} {
		if !CouldBeSVG([]byte(in)) {
			t.Errorf("CouldBeSVG(%q) = false, want true", in)
		}
	}
	for _, in := range []string{"<html>", "\x89PNG", "<div", "text"} {
		if CouldBeSVG([]byte(in)) {
			t.Errorf("CouldBeSVG(%q) = true, want false", in)
		}
	}
}

// Malformed inputs must produce errors, never panics.
func TestMalformedSVGNoPanic(t *testing.T) {
	inputs := []string{
		`<svg width="40" height="20"><rect`,
		`<svg viewBox="0 0 100 100"><path d="M z z z"/></svg>`,
		`<svg><g><g><path d="!!!!"/></g></g></svg>`,
		`<svg width="99999999999999999999" height="1"></svg>`,
		"<svg\x00binary\xff</svg>",
	}
	for _, in := range inputs {
		_, _ = Decode([]byte(in))
		_, _ = Rasterize([]byte(in), 10, 10)
	}
}

func TestRasterizePixels(t *testing.T) {
	img, err := Rasterize([]byte(rectSVG), 40, 20)
	if err != nil {
		t.Fatal(err)
	}
	c := img.At(20, 10)
	want := color.RGBA{255, 0, 0, 255}
	if c != want {
		t.Errorf("center pixel = %v, want %v", c, want)
	}
	// A circle in a viewBox-only SVG, rasterized at another size.
	const circle = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><circle cx="50" cy="50" r="40" fill="#0000ff"/></svg>`
	img2, err := Rasterize([]byte(circle), 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := img2.At(25, 25); got != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("circle center = %v, want blue", got)
	}
	if got := img2.At(1, 1); got != (color.RGBA{0, 0, 0, 0}) {
		t.Errorf("corner = %v, want transparent", got)
	}
	// Scaling check: a rect covering only the left half of the
	// viewBox must stay in the left half at any raster size.
	const half = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="50" height="100" fill="#00ff00"/></svg>`
	img3, err := Rasterize([]byte(half), 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	if got := img3.At(10, 25); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("left half = %v, want green", got)
	}
	if got := img3.At(40, 25); got != (color.RGBA{0, 0, 0, 0}) {
		t.Errorf("right half = %v, want transparent (viewBox not scaled to the target)", got)
	}
}

func TestDecodeUsesIntrinsicSize(t *testing.T) {
	img, err := Decode([]byte(rectSVG))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 40 || b.Dy() != 20 {
		t.Errorf("bounds = %v, want 40x20", b)
	}
}

func TestParseViewBoxAndExplicitSize(t *testing.T) {
	for _, tc := range []struct {
		vb string
		ok bool
	}{
		{"0 0 100 50", true},
		{"0,0,100,50", true},
		{"0 0 x y", false},
		{"0 0 Inf 100", false},
		{"0 0 NaN 100", false},
		{"0-10 20 30", false}, // compact sign-separated form: not read, like Config
		{"0 0 -5 100", false},
	} {
		if _, _, ok := ParseViewBox(tc.vb); ok != tc.ok {
			t.Errorf("ParseViewBox(%q) ok=%v, want %v", tc.vb, ok, tc.ok)
		}
	}
	const ns = `xmlns="http://www.w3.org/2000/svg"`
	for _, tc := range []struct {
		svg  string
		want bool
	}{
		{`<svg ` + ns + ` width="10" height="10"/>`, true},
		{`<svg ` + ns + ` width="200"/>`, true},
		{`<svg ` + ns + ` viewBox="0 0 100 50"/>`, true},
		{`<svg ` + ns + ` width="invalid"/>`, false},
		{`<svg ` + ns + ` width="100%"/>`, false},
		{`<svg ` + ns + `/>`, false},
	} {
		if got := HasExplicitSize([]byte(tc.svg)); got != tc.want {
			t.Errorf("HasExplicitSize(%s) = %v, want %v", tc.svg, got, tc.want)
		}
	}
}
