package render

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// TestImageItemOpacity: an ImageItem with Opacity selects a /ca ExtGState
// before it paints, and a following opaque item resets it; an item
// without Opacity references no ExtGState at all.
func TestImageItemOpacity(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 10, 10)
	render := func(items ...layout.Item) (string, string) {
		page := &layout.Page{Width: 200, Height: 100, Items: items}
		var buf bytes.Buffer
		if err := Render([]*layout.Page{page}, nil, dir, false, &buf); err != nil {
			t.Fatal(err)
		}
		return contentStreams(buf.Bytes()), buf.String()
	}
	_, raw := render(layout.ImageItem{Src: "a.png", Dir: dir, X: 0, Y: 0, W: 60, H: 60})
	if strings.Contains(raw, "ExtGState") {
		t.Errorf("opaque image referenced an ExtGState:\n%s", raw)
	}
	stream, raw := render(
		layout.ImageItem{Src: "a.png", Dir: dir, X: 0, Y: 0, W: 60, H: 60, Opacity: 0.5},
		layout.BackgroundImageItem{Src: "a.png", Dir: dir, X: 70, Y: 0, W: 60, H: 60, TileW: 10, TileH: 10, RepeatX: true, RepeatY: true, Opacity: 0.5},
		layout.ImageItem{Src: "a.png", Dir: dir, X: 140, Y: 0, W: 50, H: 50},
	)
	if !strings.Contains(raw, "/ca 0.5") || !strings.Contains(raw, "/ca 1") {
		t.Errorf("output lacks the translucent and reset ExtGStates:\n%s", raw)
	}
	// One gs for the translucent images (the second keeps the first's
	// state) and one back to opaque for the last.
	if n := strings.Count(stream, " gs\n"); n != 2 {
		t.Errorf("gs operators = %d, want 2:\n%s", n, stream)
	}
}

// TestOpacityGroupForm: an opacity group is drawn into a transparency
// group Form XObject painted with the group alpha (Issue #695).
func TestOpacityGroupForm(t *testing.T) {
	red := css.Color{R: 1, A: 1}
	page := &layout.Page{Width: 200, Height: 100, Items: []layout.Item{
		layout.ClipItem{X: -1e6, Y: -1e6, W: 2e6, H: 2e6, Opacity: 0.5},
		layout.RectItem{W: 10, H: 10, Fill: &red},
		layout.RectItem{X: 5, W: 10, H: 10, Fill: &red},
		layout.ClipItem{End: true},
	}}
	var buf bytes.Buffer
	if err := Render([]*layout.Page{page}, nil, "", false, &buf); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	for _, want := range []string{"/Subtype /Form", "/Group << /S /Transparency >>", "/ca 0.5", "/CA 0.5", "/Fm0 "} {
		if !strings.Contains(raw, want) {
			t.Errorf("output lacks %q:\n%s", want, raw)
		}
	}
	if stream := contentStreams(buf.Bytes()); !strings.Contains(stream, "/Fm0 Do") {
		t.Errorf("content does not paint the group:\n%s", stream)
	}
}
