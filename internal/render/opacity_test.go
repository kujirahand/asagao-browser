package render

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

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
