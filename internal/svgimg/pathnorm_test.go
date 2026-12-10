package svgimg

import (
	"image/color"
	"testing"
)

func TestNormalizePathData(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"packed flags", "M100 25a20 20 0 0020 20", "M 100 25 a 20 20 0 0 0 20 20"},
		{"packed flags and number", "M0 0a313.5 313.5 0 006.771.104", "M 0 0 a 313.5 313.5 0 0 0 6.771 .104"},
		{"separated arc", "M0 0a20 20 0 0 0 20 20", "M 0 0 a 20 20 0 0 0 20 20"},
		{"separated arc commas", "M0,0A20,20,0,1,1,20,20", "M 0 0 A 20 20 0 1 1 20 20"},
		{"packed numbers", "M10-20L.5.5", "M 10 -20 L .5 .5"},
		{"exponent", "M1e2-2E-1", "M 1e2 -2E-1"},
		{"implicit lineto", "M0 0 10 10 20 20z", "M 0 0 10 10 20 20 z"},
		{"repeated arc", "M0 0a5 5 0 1010 0 5 5 0 10-10 0", "M 0 0 a 5 5 0 1 0 10 0 5 5 0 1 0 -10 0"},
		{"hv", "M0 0H10V20h-5v5Z", "M 0 0 H 10 V 20 h -5 v 5 Z"},
	}
	for _, c := range cases {
		if got := normalizePathData(c.in); got != c.want {
			t.Errorf("%s: normalizePathData(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestNormalizePathDataBroken(t *testing.T) {
	for _, in := range []string{
		"10 20",
		"L10 10",
		"M10",
		"M10 10 L",
		"M10 10 L 5",
		"M0 0 a5 5 0 2 0 10 10",
		"M0 0 x",
		"M0 0 L 1 -",
		"M0 0 Z 5",
	} {
		if got := normalizePathData(in); got != in {
			t.Errorf("normalizePathData(%q) = %q, want unchanged", in, got)
		}
	}
}

func TestNormalizeSVGPaths(t *testing.T) {
	in := `<svg><path id="a" d="M0 0a1 1 0 0010 0"/><path d='M1-1'/><rect width="1"/></svg>`
	want := `<svg><path id="a" d="M 0 0 a 1 1 0 0 0 10 0"/><path d='M 1 -1'/><rect width="1"/></svg>`
	if got := string(normalizeSVGPaths([]byte(in))); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	none := []byte(`<svg><rect id="x" width="1"/></svg>`)
	if got := normalizeSVGPaths(none); string(got) != string(none) {
		t.Errorf("no d attribute: got %q", got)
	}
}

func TestRasterizePackedArcFlags(t *testing.T) {
	// A circle drawn with two arcs whose flags are packed without
	// separators, as emitted by SVGO.
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><path fill="#ff0000" d="M10 50a40 40 0 1080 0a40 40 0 10-80 0z"/></svg>`
	img, err := Rasterize([]byte(svg), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	red := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if img.At(x, y) == (color.RGBA{255, 0, 0, 255}) {
				red++
			}
		}
	}
	// A radius-40 circle covers about 5026 pixels.
	if red < 4500 {
		t.Errorf("red pixels = %d, want >= 4500", red)
	}
}

func TestNormalizePathDataBadCommas(t *testing.T) {
	for _, in := range []string{"M,0 0", "M0,,0", "M0 0,", "M0 0 L1,,1"} {
		if got := normalizePathData(in); got != in {
			t.Errorf("normalizePathData(%q) = %q, want unchanged", in, got)
		}
	}
	if got := normalizePathData("   "); got != "   " {
		t.Errorf("normalizePathData(blank) = %q, want unchanged", got)
	}
}

func TestNormalizeSVGPathsSkipsTextAndScript(t *testing.T) {
	in := `<svg><text> d="M0-1"</text><script>var s = ' d="M0-1"';</script><path d="M0 0a1 1 0 0010 0"/><!-- d="M0-1" --></svg>`
	want := `<svg><text> d="M0-1"</text><script>var s = ' d="M0-1"';</script><path d="M 0 0 a 1 1 0 0 0 10 0"/><!-- d="M0-1" --></svg>`
	if got := string(normalizeSVGPaths([]byte(in))); got != want {
		t.Errorf("normalizeSVGPaths:\n got %s\nwant %s", got, want)
	}
}
