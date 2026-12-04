package giobackend

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// TestShiftItemImageClip: a pinned subtree is shifted as a whole, so
// shiftItem must move an ImageItem's clip together with its rect.
func TestShiftItemImageClip(t *testing.T) {
	it := shiftItem(layout.ImageItem{X: 1, Y: 2, W: 30, H: 40, ClipX: 3, ClipY: 4, ClipW: 50, ClipH: 60}, 10, 20)
	im, ok := it.(layout.ImageItem)
	if !ok {
		t.Fatalf("shiftItem returned %T, want layout.ImageItem", it)
	}
	if im.X != 11 || im.Y != 22 || im.ClipX != 13 || im.ClipY != 24 {
		t.Errorf("shifted = %+v", im)
	}
}
