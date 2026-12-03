package svgout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

func TestRenderDebugSourceAttributes(t *testing.T) {
	fonts := testFonts(t)
	dir := t.TempDir()
	pngFile(t, dir, "pic.png")
	fill := red()
	src := layout.ItemSource{Line: 7, Tag: "p", ID: "x", Path: "/html/body/p[1]"}
	p := &layout.Page{Width: 100, Height: 60, Scale: 1, Items: []layout.Item{
		layout.RectItem{X: 1, Y: 2, W: 30, H: 20, Fill: &fill, Source: layout.ItemSource{Tag: "div", Path: "/html/body/div[1]"}},
		layout.TextItem{Text: "Hi", X: 5, Y: 40, Size: 12, Color: black(), Source: src},
		layout.ImageItem{Src: "pic.png", Dir: dir, X: 50, Y: 10, W: 8, H: 8, Source: src},
	}}
	got := renderOne(t, p, fonts, dir, Options{Debug: true})
	for _, want := range []string{
		`data-item-type="text" data-text="Hi" data-src-line="7" data-node-path="/html/body/p[1]"`,
		`data-item-type="image" data-src-line="7" data-node-path="/html/body/p[1]"`,
		`data-item-type="rect" data-node-path="/html/body/div[1]"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q\n%s", want, got)
		}
	}
	if strings.Count(got, "data-src-line") != 2 {
		t.Errorf("data-src-line should be omitted for an unknown line:\n%s", got)
	}
	plain := renderOne(t, p, fonts, dir, Options{})
	if strings.Contains(plain, "data-node-path") || strings.Contains(plain, "data-src-line") {
		t.Error("source attributes written without Debug")
	}
}
