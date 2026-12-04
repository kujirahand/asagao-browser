package giobackend

import (
	"testing"

	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func testBuilder() *builder {
	return &builder{
		glyphs:   map[glyphKey][]text.Segment{},
		images:   map[string]paint.ImageOp{},
		emojiOps: map[*text.EmojiGlyph]paint.ImageOp{},
		svgSrc:   map[string]svgSource{},
	}
}

func TestShiftItemMovesAllKinds(t *testing.T) {
	red := css.Color{R: 1, A: 1}
	cases := []layout.Item{
		layout.TextItem{X: 1, Y: 2},
		layout.RectItem{X: 1, Y: 2, W: 3, H: 4, Fill: &red},
		layout.LineItem{X1: 1, Y1: 2, X2: 3, Y2: 4},
		layout.ImageItem{X: 1, Y: 2},
		layout.BackgroundImageItem{X: 1, Y: 2, OriginX: 5, OriginY: 6},
		layout.GradientItem{X: 1, Y: 2, GradX: 5, GradY: 6},
		layout.ClipItem{X: 1, Y: 2},
	}
	for _, it := range cases {
		out := shiftItem(it, 10, 20)
		if itemPin(out) != nil {
			t.Errorf("%T: pin appeared", it)
		}
		switch o := out.(type) {
		case layout.TextItem:
			if o.X != 11 || o.Y != 22 {
				t.Errorf("TextItem at %v,%v", o.X, o.Y)
			}
		case layout.RectItem:
			if o.X != 11 || o.Y != 22 {
				t.Errorf("RectItem at %v,%v", o.X, o.Y)
			}
		case layout.LineItem:
			if o.X1 != 11 || o.Y1 != 22 || o.X2 != 13 || o.Y2 != 24 {
				t.Errorf("LineItem = %+v", o)
			}
		case layout.ImageItem:
			if o.X != 11 || o.Y != 22 {
				t.Errorf("ImageItem at %v,%v", o.X, o.Y)
			}
		case layout.BackgroundImageItem:
			if o.X != 11 || o.Y != 22 || o.OriginX != 15 || o.OriginY != 26 {
				t.Errorf("BackgroundImageItem = %+v", o)
			}
		case layout.GradientItem:
			if o.X != 11 || o.Y != 22 || o.GradX != 15 || o.GradY != 26 {
				t.Errorf("GradientItem = %+v", o)
			}
		case layout.ClipItem:
			if o.X != 11 || o.Y != 22 {
				t.Errorf("ClipItem at %v,%v", o.X, o.Y)
			}
		}
	}
}

func TestPinBelow(t *testing.T) {
	if !pinBelow(&layout.Pin{ZIndex: -1}) {
		t.Error("z-index -1 should be below")
	}
	if pinBelow(&layout.Pin{ZIndex: -1, ZAuto: true}) {
		t.Error("auto should not be below")
	}
	if pinBelow(&layout.Pin{ZIndex: 0}) {
		t.Error("z-index 0 should not be below")
	}
	if pinBelow(nil) {
		t.Error("nil should not be below")
	}
}

// DrawPinned draws a fixed item at its scrolled position without
// touching the band cache, and leaves the builder clip stack
// balanced.
func TestDrawPinnedSmoke(t *testing.T) {
	b := testBuilder()
	red := css.Color{R: 1, A: 1}
	pin := &layout.Pin{Kind: layout.PinFixed, X: 0, Y: 0, W: 50, H: 20, VX: 0, VY: 0, ZAuto: true}
	page := &Page{
		Width: 600, Height: 2000, builder: b,
		bands: map[int]*pageBand{},
		Pins:  []*layout.Pin{pin},
		items: []layout.Item{
			layout.RectItem{X: 0, Y: 0, W: 50, H: 20, Fill: &red, Pin: pin},
			layout.RectItem{X: 0, Y: 100, W: 50, H: 20, Fill: &red},
		},
	}
	var ops op.Ops
	page.DrawPinned(&ops, 500, 300, false)
	if len(b.clips) != 0 {
		t.Errorf("clips left open: %d", len(b.clips))
	}
	if len(page.bands) != 0 {
		t.Errorf("DrawPinned recorded bands: %v", page.bands)
	}
	// The band pass must skip the pinned item: drawing the band
	// range records band 0 only from the plain item... the pinned
	// item is at Y=0 (band 0) and the plain one at Y=100 (band 0
	// too); just check the band records without error and the
	// pinned pass above did not corrupt the builder.
	page.Draw(&ops, 0, 200)
	if len(b.clips) != 0 {
		t.Errorf("clips left open after Draw: %d", len(b.clips))
	}
}
