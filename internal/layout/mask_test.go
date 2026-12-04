package layout

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/png"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/datauri"
)

// circleSVG is a 20x20 SVG with an opaque circle in the middle and
// transparent corners, the shape of a typical icon mask.
const circleSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><circle cx="10" cy="10" r="8" fill="black"/></svg>`

func circleMaskURI() string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(circleSVG))
}

func decodeItemPNG(t *testing.T, src string) image.Image {
	t.Helper()
	data, isData, err := datauri.Decode(src)
	if !isData || err != nil {
		t.Fatalf("src is not a data URI: %.40s", src)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode tinted mask: %v", err)
	}
	return img
}

// Issue #352: a Codex-style icon (background-color + mask-image)
// must paint the tinted mask shape, not a solid square.
func TestMaskIconPaintsTintedShape(t *testing.T) {
	html := `<body style="margin:0"><div style="width:20px;height:20px;background-color:red;mask-image:url(` + circleMaskURI() + `);mask-size:20px;mask-position:center;mask-repeat:no-repeat"></div></body>`
	pages := run(t, html)
	for _, f := range fills(pages) {
		if f.Fill != nil && f.Fill.R > 0.9 && f.W > 10 {
			t.Errorf("masked icon still paints a solid fill: %+v", f)
		}
	}
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the tinted mask)", len(bgs))
	}
	bg := bgs[0]
	if !strings.HasPrefix(bg.Src, "data:image/png;base64,") {
		t.Fatalf("mask src = %.40s, want a tinted PNG data URI", bg.Src)
	}
	if !bgNear(bg.TileW, 15) || !bgNear(bg.TileH, 15) || bg.RepeatX || bg.RepeatY {
		t.Errorf("mask tile = %v x %v repeat %v %v, want 15x15 no-repeat", bg.TileW, bg.TileH, bg.RepeatX, bg.RepeatY)
	}
	img := decodeItemPNG(t, bg.Src)
	b := img.Bounds()
	_, _, _, centerA := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if centerA < 0xf000 {
		t.Errorf("mask center alpha = %#x, want nearly opaque", centerA)
	}
	r, g, bl, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if r < 0xf000 || g > 0x1000 || bl > 0x1000 {
		t.Errorf("mask center color = (%#x,%#x,%#x), want red", r, g, bl)
	}
	_, _, _, cornerA := img.At(0, 0).RGBA()
	if cornerA != 0 {
		t.Errorf("mask corner alpha = %#x, want 0 (transparent)", cornerA)
	}
}

// A mask image that cannot be loaded paints nothing: falling back
// to the solid background color would restore the black square.
func TestMaskBrokenImagePaintsNothing(t *testing.T) {
	html := `<body style="margin:0"><div style="width:20px;height:20px;background-color:red;mask-image:url(no-such-icon.png);mask-size:20px"></div></body>`
	pages := run(t, html)
	if got := bgItems(pages); len(got) != 0 {
		t.Errorf("%d background images, want 0", len(got))
	}
	for _, f := range fills(pages) {
		if f.Fill != nil && f.Fill.R > 0.9 && f.W > 10 {
			t.Errorf("broken mask fell back to a solid fill: %+v", f)
		}
	}
}

// With a background image present the mask path stays off and the
// ordinary painting is kept.
func TestMaskWithBackgroundImageKeepsLegacyPaint(t *testing.T) {
	uri := solidDataURI(t, 20, 20, "png")
	html := `<body style="margin:0"><div style="width:20px;height:20px;background-color:red;background-image:url(` + uri + `);mask-image:url(` + circleMaskURI() + `)"></div></body>`
	pages := run(t, html)
	var red bool
	for _, f := range fills(pages) {
		if f.Fill != nil && f.Fill.R > 0.9 {
			red = true
		}
	}
	if !red {
		t.Error("mask + background-image should keep the solid background color")
	}
	bgs := bgItems(pages)
	if len(bgs) != 1 || bgs[0].Src != uri {
		t.Errorf("background images = %+v, want the original background image only", bgs)
	}
}

// A translucent background color tints with its own alpha.
func TestMaskTranslucentColor(t *testing.T) {
	html := `<body style="margin:0"><div style="width:20px;height:20px;background-color:rgba(255,0,0,0.5);mask-image:url(` + circleMaskURI() + `);mask-size:20px"></div></body>`
	pages := run(t, html)
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1", len(bgs))
	}
	img := decodeItemPNG(t, bgs[0].Src)
	b := img.Bounds()
	_, _, _, a := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if a < 0x6000 || a > 0x9000 {
		t.Errorf("center alpha = %#x, want about 0x8000 (50%%)", a)
	}
}
