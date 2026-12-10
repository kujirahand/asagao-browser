package svgout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// TestImageOpacity: an image or background with Opacity gets an opacity
// attribute; an opaque one does not.
func TestImageOpacity(t *testing.T) {
	dir := t.TempDir()
	pngFile(t, dir, "a.png")
	render := func(it layout.Item) string {
		p := &layout.Page{Width: 200, Height: 100, Items: []layout.Item{it}}
		out, err := Render([]*layout.Page{p}, nil, dir, false, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return string(out[0])
	}
	if s := render(layout.ImageItem{Src: "a.png", Dir: dir, W: 60, H: 60, Opacity: 0.5}); !strings.Contains(s, `opacity="0.5"`) {
		t.Errorf("image lacks opacity:\n%s", s)
	}
	if s := render(layout.ImageItem{Src: "a.png", Dir: dir, W: 60, H: 60}); strings.Contains(s, "opacity=") {
		t.Errorf("opaque image gained an opacity attribute:\n%s", s)
	}
	bg := layout.BackgroundImageItem{Src: "a.png", Dir: dir, W: 60, H: 60, TileW: 10, TileH: 10, RepeatX: true, RepeatY: true, Opacity: 0.25}
	if s := render(bg); !strings.Contains(s, `opacity="0.25"`) {
		t.Errorf("background lacks opacity:\n%s", s)
	}
}
