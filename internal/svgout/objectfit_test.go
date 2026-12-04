package svgout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// TestImageClip: an ImageItem with a clip (object-fit: cover and
// friends) is wrapped in a clipPath group; one without is not.
func TestImageClip(t *testing.T) {
	dir := t.TempDir()
	pngFile(t, dir, "a.png")
	render := func(it layout.ImageItem) string {
		p := &layout.Page{Width: 200, Height: 100, Items: []layout.Item{it}}
		out, err := Render([]*layout.Page{p}, nil, dir, false, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return string(out[0])
	}
	clipped := render(layout.ImageItem{Src: "a.png", Dir: dir, X: -30, Y: 0, W: 120, H: 60,
		ClipX: 0, ClipY: 0, ClipW: 60, ClipH: 60})
	if !strings.Contains(clipped, "<clipPath") || !strings.Contains(clipped, `clip-path="url(#`) {
		t.Errorf("clipped image has no clipPath:\n%s", clipped)
	}
	if !strings.Contains(clipped, `width="120"`) {
		t.Errorf("clipped image must keep its concrete width:\n%s", clipped)
	}
	plain := render(layout.ImageItem{Src: "a.png", Dir: dir, X: 0, Y: 0, W: 60, H: 60})
	if strings.Contains(plain, "<clipPath") {
		t.Errorf("unclipped image must not gain a clipPath:\n%s", plain)
	}
}
