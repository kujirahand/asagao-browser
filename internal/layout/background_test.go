package layout

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
)

func solidDataURI(t *testing.T, w, h int, format string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 255, 0, 0, 255
	}
	var buf bytes.Buffer
	var err error
	switch format {
	case "gif":
		err = gif.Encode(&buf, img, nil)
	case "jpeg":
		err = jpeg.Encode(&buf, img, nil)
	default:
		err = png.Encode(&buf, img)
		format = "png"
	}
	if err != nil {
		t.Fatal(err)
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func bgItems(pages []*Page) []BackgroundImageItem {
	var out []BackgroundImageItem
	for _, p := range pages {
		for _, it := range p.Items {
			if bg, ok := it.(BackgroundImageItem); ok {
				out = append(out, bg)
			}
		}
	}
	return out
}

func fills(pages []*Page) []RectItem {
	var out []RectItem
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil {
				out = append(out, r)
			}
		}
	}
	return out
}

func bgNear(a, b float64) bool { return math.Abs(a-b) < 0.05 }

func TestBackgroundImageGeometry(t *testing.T) {
	uri := solidDataURI(t, 40, 20, "png")
	// 40×20 px → 30×15 pt. The padding box is 100×40 pt (width plus padding-top).
	box := func(style string) BackgroundImageItem {
		t.Helper()
		pages := run(t, `<body style="margin:0"><div style="width:100pt;padding-top:40pt;`+style+`"></div></body>`)
		got := bgItems(pages)
		if len(got) != 1 {
			t.Fatalf("%s: %d background images, want 1", style, len(got))
		}
		return got[0]
	}
	auto := box("background-image:url(" + uri + ");background-repeat:no-repeat")
	if !bgNear(auto.TileW, 30) || !bgNear(auto.TileH, 15) || auto.RepeatX || auto.RepeatY {
		t.Errorf("auto tile = %v×%v repeat %v %v", auto.TileW, auto.TileH, auto.RepeatX, auto.RepeatY)
	}
	if !bgNear(auto.W, 100) || !bgNear(auto.H, 40) || !bgNear(auto.OriginX, auto.X) || !bgNear(auto.OriginY, auto.Y) {
		t.Errorf("auto box = %+v", auto)
	}
	cover := box("background-image:url(" + uri + ");background-size:cover")
	if !bgNear(cover.TileW, 100) || !bgNear(cover.TileH, 50) {
		t.Errorf("cover tile = %v×%v, want 100×50", cover.TileW, cover.TileH)
	}
	contain := box("background-image:url(" + uri + ");background-size:contain;background-position:center")
	if !bgNear(contain.TileW, 80) || !bgNear(contain.TileH, 40) {
		t.Errorf("contain tile = %v×%v, want 80×40", contain.TileW, contain.TileH)
	}
	if !bgNear(contain.OriginX-contain.X, 10) || !bgNear(contain.OriginY-contain.Y, 0) {
		t.Errorf("contain origin offset = %v,%v", contain.OriginX-contain.X, contain.OriginY-contain.Y)
	}
	pos := box("background-image:url(" + uri + ");background-position:100% 100%;background-repeat:no-repeat")
	if !bgNear(pos.OriginX-pos.X, 70) || !bgNear(pos.OriginY-pos.Y, 25) {
		t.Errorf("100%% origin offset = %v,%v, want 70,25", pos.OriginX-pos.X, pos.OriginY-pos.Y)
	}
	sized := box("background-image:url(" + uri + ");background-size:50pt 10pt;background-repeat:repeat-x")
	if !bgNear(sized.TileW, 50) || !bgNear(sized.TileH, 10) || !sized.RepeatX || sized.RepeatY {
		t.Errorf("explicit size = %v×%v repeat %v %v", sized.TileW, sized.TileH, sized.RepeatX, sized.RepeatY)
	}
	shorthand := box("background:url(" + uri + ") center / contain no-repeat red")
	if !bgNear(shorthand.TileW, 80) || shorthand.RepeatX || shorthand.RepeatY {
		t.Errorf("shorthand tile = %+v", shorthand)
	}
	var red bool
	for _, f := range fills(run(t, `<body style="margin:0"><div style="width:100pt;padding-top:40pt;background:url(`+uri+`) center / contain no-repeat red"></div></body>`)) {
		if f.Fill.R > 0.9 && f.Fill.G < 0.1 {
			red = true
		}
	}
	if !red {
		t.Error("shorthand did not paint the background color under the image")
	}
	radius := box("background-image:url(" + uri + ");border-radius:8px")
	if !bgNear(radius.RadiusX[0], 6) || !bgNear(radius.RadiusY[0], 6) {
		t.Errorf("radius = %v %v, want 6", radius.RadiusX[0], radius.RadiusY[0])
	}
	border := box("background-image:url(" + uri + ");background-repeat:no-repeat;border:10pt solid black")
	if !bgNear(border.W, 120) || !bgNear(border.H, 60) || !bgNear(border.OriginX-border.X, 10) || !bgNear(border.OriginY-border.Y, 10) {
		t.Errorf("bordered box = %+v", border)
	}
}

func TestBackgroundImageFormatsAndBoxes(t *testing.T) {
	for _, format := range []string{"png", "gif", "jpeg"} {
		uri := solidDataURI(t, 8, 8, format)
		pages := run(t, `<body style="margin:0"><table><tr style="background-image:url(`+uri+`)"><td style="padding:0;width:40pt;background-image:url(`+uri+`);background-repeat:no-repeat">x</td></tr></table></body>`)
		got := bgItems(pages)
		if len(got) < 2 {
			t.Fatalf("%s: %d background images, want the cell and the row", format, len(got))
		}
		var cell bool
		for _, bg := range got {
			if bgNear(bg.TileW, 6) && bgNear(bg.TileH, 6) && !bg.RepeatX {
				cell = true
			}
		}
		if !cell {
			t.Errorf("%s: no no-repeat 6pt tile in %+v", format, got)
		}
	}
	uri := solidDataURI(t, 4, 4, "png")
	if n := len(bgItems(run(t, `<body><span style="background-image:url(`+uri+`)">hi</span></body>`))); n != 0 {
		t.Errorf("inline background-image produced %d items", n)
	}
	pages := run(t, `<body style="margin:0"><div style="background-image:url(a.png);background:red;width:20pt;padding-top:10pt">x</div></body>`)
	if n := len(bgItems(pages)); n != 0 {
		t.Errorf("shorthand reset left %d images", n)
	}
}

func TestBackgroundImageConfinement(t *testing.T) {
	base, _, img := outsideFixture(t)
	for _, src := range []string{img, "../secret.png"} {
		doc := fmt.Sprintf(`<div style="background-image:url(%s);width:20pt;padding:10pt"></div>`, src)
		pages, err := layoutErr(t, doc, Options{BaseDir: base})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(bgItems(pages)); n != 0 {
			t.Errorf("background %q outside BaseDir produced %d images", src, n)
		}
		pages, err = layoutErr(t, doc, Options{BaseDir: base, AllowExternalFiles: true})
		if err != nil {
			t.Fatal(err)
		}
		got := bgItems(pages)
		if len(got) != 1 || got[0].Dir != base || !strings.HasSuffix(got[0].Src, "secret.png") && got[0].Src != src {
			t.Errorf("background %q with AllowExternalFiles: %+v", src, got)
		}
	}
	for _, src := range []string{"http://example.com/a.png", "https://example.com/a.png", "//host/a.png"} {
		pages, err := layoutErr(t, fmt.Sprintf(`<div style="width:20pt;padding:10pt;background-image:url(%s)"></div>`, src), Options{AllowExternalFiles: true})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(bgItems(pages)); n != 0 {
			t.Errorf("remote background %q produced %d images", src, n)
		}
	}
}

func TestBackgroundColorStillFills(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="background:#eee;width:10pt;padding-top:10pt"></div></body>`)
	if len(fills(pages)) == 0 {
		t.Fatal("background color was not painted")
	}
	if len(bgItems(pages)) != 0 {
		t.Fatal("color shorthand produced an image")
	}
}
