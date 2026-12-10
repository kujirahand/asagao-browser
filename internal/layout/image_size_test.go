package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/goregular"
)

// layoutImage lays out src. baseDir resolves relative image paths.
func layoutImage(t *testing.T, src, baseDir string) []*Page {
	t.Helper()
	path := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	fonts, err := text.LoadFontSet([]string{filepath.Dir(path)}, path, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{
		PageWidth: 595.28, PageHeight: 841.89, BaseDir: baseDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func solidPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func assertImageSize(t *testing.T, src string, wantW, wantH float64) {
	t.Helper()
	items := imageItems(layoutImage(t, src, t.TempDir()))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-wantW) > 0.01 || math.Abs(items[0].H-wantH) > 0.01 {
		t.Errorf("size = %vx%v, want %vx%v", items[0].W, items[0].H, wantW, wantH)
	}
}

func TestImageWidthAndHeight(t *testing.T) {
	uri := testPNGDataURI(t, 40, 20)
	img := `<img src="` + uri + `" `
	cases := []struct {
		name         string
		attrs        string
		wantW, wantH float64
	}{
		{"intrinsic", ``, 30, 15},
		{"width only", `style="width:80px"`, 60, 30},
		{"height only", `style="height:80px"`, 120, 60},
		{"attr height", `height="80"`, 120, 60},
		{"both", `style="width:80px;height:80px"`, 60, 60},
		{"css beats attr", `height="80" style="height:40px"`, 60, 30},
		{"percent height ignored", `style="height:50%"`, 30, 15},
		{"zero height ignored", `style="height:0"`, 30, 15},
		{"pt height", `style="height:40pt"`, 80, 40},
		{"mm height", `style="height:20mm"`, 20 * 72 / 25.4 * 2, 20 * 72 / 25.4},
		{"em height", `style="font-size:16px;height:5em"`, 120, 60},
		{"attr both", `width="80" height="40"`, 60, 30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertImageSize(t, `<body><p>`+img+c.attrs+`></p></body>`, c.wantW, c.wantH)
		})
	}
}

// Issue #438: an image that fails to load keeps a box sized from its width
// and height attributes.
func TestImageUnloadedAttributeFallback(t *testing.T) {
	box := func(attrs string) string {
		return `<style>img{height:auto;max-width:100%;display:block}</style>` +
			`<div style="width:430px"><img src="https://example.invalid/x.jpg" ` + attrs + `></div>`
	}
	assertImageSize(t, box(`width="1000" height="420"`), 322.5, 135.45)
	for _, attrs := range []string{`width="1000"`, ``, `width="100%" height="420"`, `width="10.5" height="4"`, `width="0" height="4"`, `width="+100" height="4"`} {
		if items := imageItems(layoutImage(t, box(attrs), t.TempDir())); len(items) != 0 {
			t.Errorf("attrs %q: got %d image items, want 0", attrs, len(items))
		}
	}
	// A percentage CSS size sizes the image from its container, so the
	// attribute pair does not give it a box.
	pct := `<style>img{width:100%;height:100%}</style>` +
		`<div style="width:430px"><img src="https://example.invalid/x.jpg" width="1000" height="420"></div>`
	if items := imageItems(layoutImage(t, pct, t.TempDir())); len(items) != 0 {
		t.Errorf("percentage-sized unloaded img: got %d image items, want 0", len(items))
	}
	// An inline unloaded image keeps no box: its line-layout handling is
	// out of the fallback's scope.
	inl := `<div style="width:430px"><p><img src="https://example.invalid/x.jpg" width="1000" height="420"></p></div>`
	if items := imageItems(layoutImage(t, inl, t.TempDir())); len(items) != 0 {
		t.Errorf("inline unloaded img: got %d image items, want 0", len(items))
	}
}

// Issue #438: min/max limits apply to images.
func TestImageMinMaxLimits(t *testing.T) {
	uri := testPNGDataURI(t, 1000, 420)
	img := func(style string) string { return `<img src="` + uri + `" style="` + style + `">` }
	assertImageSize(t, `<div style="width:430px">`+img("max-width:100%")+`</div>`, 322.5, 135.45)
	assertImageSize(t, img("max-width:200px"), 150, 63)
	assertImageSize(t, img("width:500px;height:500px;max-width:200px"), 150, 375)
	assertImageSize(t, img("max-height:100px"), 100*0.75*1000/420, 75)
}

func TestImageFileHeight(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "red.png"), solidPNG(t, 40, 20), 0o644); err != nil {
		t.Fatal(err)
	}
	items := imageItems(layoutImage(t, `<body><p><img src="red.png" style="height:80px"></p></body>`, dir))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	if math.Abs(items[0].W-120) > 0.01 || math.Abs(items[0].H-60) > 0.01 {
		t.Errorf("size = %vx%v, want 120x60", items[0].W, items[0].H)
	}
	if items[0].Src != "red.png" || items[0].Dir != dir {
		t.Errorf("src=%q dir=%q, want red.png in %s", items[0].Src, items[0].Dir, dir)
	}
}
