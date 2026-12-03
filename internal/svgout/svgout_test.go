package svgout

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func testFonts(t *testing.T) *text.FontSet {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	return fonts
}

func black() css.Color { return css.Color{} }

func red() css.Color { return css.Color{R: 1} }

// checkXML fails unless data parses as well-formed XML.
func checkXML(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v\n%s", err, data)
		}
	}
}

func pngFile(t *testing.T, dir, name string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

const tinySVG = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="#00f"/></svg>`

func allItemsPage(dir string) *layout.Page {
	fill := red()
	stroke := black()
	return &layout.Page{
		Width: 200, Height: 100, Scale: 1,
		Items: []layout.Item{
			layout.RectItem{X: 1, Y: 2, W: 30, H: 20, Fill: &fill, Stroke: &stroke, LineWidth: 2},
			layout.RectItem{X: 40, Y: 2, W: 30, H: 20, Fill: &fill, RadiusX: [4]float64{5, 5, 5, 5}, RadiusY: [4]float64{5, 5, 5, 5}},
			layout.TextItem{Text: "Hello <&> world", X: 5, Y: 50, Size: 12, Color: black(), Underline: true},
			layout.LineItem{X1: 0, Y1: 60, X2: 100, Y2: 60, LineWidth: 1, Color: black()},
			layout.LineItem{X1: 0, Y1: 62, X2: 100, Y2: 62, LineWidth: 1, Color: black(), Style: "dashed"},
			layout.LineItem{X1: 0, Y1: 64, X2: 100, Y2: 64, LineWidth: 1, Color: black(), Style: "dotted"},
			layout.ClipItem{X: 0, Y: 0, W: 100, H: 80},
			layout.ImageItem{Src: "pic.png", Dir: dir, X: 10, Y: 70, W: 8, H: 8},
			layout.ImageItem{Src: "pic.svg", Dir: dir, X: 30, Y: 70, W: 8, H: 8},
			layout.ClipItem{End: true},
			layout.BackgroundImageItem{Src: "pic.png", Dir: dir, X: 120, Y: 10, W: 60, H: 40, OriginX: 120, OriginY: 10, TileW: 10, TileH: 10, RepeatX: true, RepeatY: true},
			layout.GradientItem{X: 120, Y: 60, W: 60, H: 30, GradX: 120, GradY: 60, GradW: 60, GradH: 30, VX: 1, LineLen: 60,
				Stops: []layout.GradientStopF{{Pos: 0, Color: red()}, {Pos: 1, Color: black()}}},
		},
	}
}

func renderOne(t *testing.T, p *layout.Page, fonts *text.FontSet, dir string, opts Options) string {
	t.Helper()
	out, err := Render([]*layout.Page{p}, fonts, dir, false, opts)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("got %d documents, want 1", len(out))
	}
	checkXML(t, out[0])
	return string(out[0])
}

func TestRenderAllItemTypesTextMode(t *testing.T) {
	fonts := testFonts(t)
	dir := t.TempDir()
	pngFile(t, dir, "pic.png")
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(tinySVG), 0o644); err != nil {
		t.Fatal(err)
	}
	got := renderOne(t, allItemsPage(dir), fonts, dir, Options{})
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg"`,
		`viewBox="0 0 200 100"`,
		`<rect width="200" height="100" fill="#ffffff"/>`, // page background
		`<rect x="1" y="2" width="30" height="20" fill="#ff0000" stroke="#000000" stroke-width="2"/>`,
		`<path d="M45 2`, // rounded rectangle
		`>Hello &lt;&amp;&gt; world</text>`,
		`text-decoration="underline"`,
		`stroke-dasharray="3 2"`,
		`stroke-linecap="round" stroke-dasharray="0 2"`,
		`<clipPath id="clip`,
		`clip-path="url(#clip`,
		`data:image/png;base64,`,
		`<pattern id="bgpat`,
		`<linearGradient id="grad`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "data-item-index") {
		t.Error("data attributes written without Debug")
	}
	// Two images (PNG and rasterized SVG) are embedded, plus the tile.
	if n := strings.Count(got, "data:image/png;base64,"); n < 3 {
		t.Errorf("embedded PNG data URIs = %d, want at least 3", n)
	}
	// The clip group is closed.
	if strings.Count(got, "<g") != strings.Count(got, "</g>") {
		t.Errorf("unbalanced <g> groups:\n%s", got)
	}
}

func TestRenderOutlineMode(t *testing.T) {
	fonts := testFonts(t)
	dir := t.TempDir()
	p := &layout.Page{Width: 100, Height: 40, Scale: 1, Items: []layout.Item{
		layout.TextItem{Text: "Hi", X: 5, Y: 20, Size: 16, Color: red()},
	}}
	got := renderOne(t, p, fonts, dir, Options{TextMode: TextModeOutline})
	if strings.Contains(got, "<text") {
		t.Errorf("outline mode wrote a <text> element:\n%s", got)
	}
	if !strings.Contains(got, `<path d="M`) || !strings.Contains(got, `fill="#ff0000"`) {
		t.Errorf("outline mode wrote no glyph path:\n%s", got)
	}
	asText := renderOne(t, p, fonts, dir, Options{TextMode: TextModeText})
	if !strings.Contains(asText, ">Hi</text>") {
		t.Errorf("text mode lacks the string:\n%s", asText)
	}
}

func TestRenderDebugAttributes(t *testing.T) {
	fonts := testFonts(t)
	dir := t.TempDir()
	pngFile(t, dir, "pic.png")
	if err := os.WriteFile(filepath.Join(dir, "pic.svg"), []byte(tinySVG), 0o644); err != nil {
		t.Fatal(err)
	}
	got := renderOne(t, allItemsPage(dir), fonts, dir, Options{Debug: true})
	for _, want := range []string{
		`data-item-index="0" data-item-type="rect"`,
		`data-item-index="2" data-item-type="text" data-text="Hello &lt;&amp;&gt; world"`,
		`data-item-type="line"`,
		`data-item-type="clip"`,
		`data-item-type="image"`,
		`data-item-type="background"`,
		`data-item-type="gradient"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Debug output lacks %q\n%s", want, got)
		}
	}
	if strings.Count(got, "<g") != strings.Count(got, "</g>") {
		t.Errorf("unbalanced <g> groups:\n%s", got)
	}
}

func TestRenderScaledPageAndUnclosedClip(t *testing.T) {
	fill := red()
	p := &layout.Page{Width: 50, Height: 50, Scale: 0.5, Items: []layout.Item{
		layout.ClipItem{X: 0, Y: 0, W: 10, H: 10},
		layout.RectItem{X: 0, Y: 0, W: 5, H: 5, Fill: &fill},
		layout.ClipItem{End: true},
		layout.ClipItem{End: true}, // stray end is ignored
		layout.ClipItem{X: 1, Y: 1, W: 4, H: 4},
	}}
	got := renderOne(t, p, nil, "", Options{})
	if !strings.Contains(got, `<g transform="scale(0.5)">`) {
		t.Errorf("no page scale transform:\n%s", got)
	}
	if strings.Count(got, "<g") != strings.Count(got, "</g>") {
		t.Errorf("unbalanced <g> groups:\n%s", got)
	}
}

func TestRenderAlphaAndMissingImage(t *testing.T) {
	fill := css.Color{R: 0, G: 0, B: 1, A: 0.5, HasAlpha: true}
	p := &layout.Page{Width: 50, Height: 50, Scale: 1, Items: []layout.Item{
		layout.RectItem{X: 0, Y: 0, W: 5, H: 5, Fill: &fill},
		layout.ImageItem{Src: "nope.png", Dir: t.TempDir(), X: 0, Y: 0, W: 5, H: 5},
		layout.ImageItem{Src: "../outside.png", Dir: t.TempDir(), X: 0, Y: 0, W: 5, H: 5},
	}}
	got := renderOne(t, p, nil, t.TempDir(), Options{})
	if !strings.Contains(got, `fill="#0000ff" fill-opacity="0.5"`) {
		t.Errorf("alpha not written:\n%s", got)
	}
	if strings.Contains(got, "<image") {
		t.Errorf("unreadable image was embedded:\n%s", got)
	}
}

func TestRenderImageConfinement(t *testing.T) {
	// A real image outside rootDir: embedded only with allowExternal.
	root := t.TempDir()
	outside := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(outside, "outside.png")
	if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &layout.Page{Width: 20, Height: 20, Scale: 1, Items: []layout.Item{
		layout.ImageItem{Src: name, Dir: root, X: 1, Y: 1, W: 4, H: 4},
	}}
	out, err := Render([]*layout.Page{p}, nil, root, false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out[0]), "<image") {
		t.Errorf("image outside rootDir was embedded without allowExternal:\n%s", out[0])
	}
	out, err = Render([]*layout.Page{p}, nil, root, true, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out[0]), "<image") {
		t.Errorf("image outside rootDir was not embedded with allowExternal:\n%s", out[0])
	}
}

func TestRenderDataURIImage(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	src := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	p := &layout.Page{Width: 20, Height: 20, Scale: 1, Items: []layout.Item{
		layout.ImageItem{Src: src, X: 1, Y: 1, W: 4, H: 4},
	}}
	got := renderOne(t, p, nil, "", Options{})
	if !strings.Contains(got, `<image x="1" y="1" width="4" height="4"`) {
		t.Errorf("data URI image missing:\n%s", got)
	}
}

func TestRenderRejectsBadInput(t *testing.T) {
	if _, err := Render([]*layout.Page{{Width: 10, Height: 10}}, nil, "", false, Options{TextMode: "bogus"}); err == nil {
		t.Error("unknown text mode accepted")
	}
	if _, err := Render([]*layout.Page{{Width: 0, Height: 10}}, nil, "", false, Options{}); err == nil {
		t.Error("zero-width page accepted")
	}
	out, err := Render(nil, nil, "", false, Options{})
	if err != nil || len(out) != 0 {
		t.Errorf("no pages: got %d documents, err %v", len(out), err)
	}
}

func TestRenderMultiplePages(t *testing.T) {
	pages := []*layout.Page{{Width: 10, Height: 10, Scale: 1}, {Width: 20, Height: 30, Scale: 1}}
	out, err := Render(pages, nil, "", false, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("got %d documents, want 2", len(out))
	}
	for _, o := range out {
		checkXML(t, o)
	}
	if !strings.Contains(string(out[1]), `viewBox="0 0 20 30"`) {
		t.Errorf("second page has the wrong size:\n%s", out[1])
	}
}
