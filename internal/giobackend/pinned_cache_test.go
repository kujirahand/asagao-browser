package giobackend

import (
	"testing"

	"gioui.org/op"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// The pinned index splits items by paint layer and sorts each layer
// by (z-index, document order), regardless of the item order.
func TestPinnedIndexSplitAndSort(t *testing.T) {
	red := css.Color{R: 1, A: 1}
	pinA := &layout.Pin{Kind: layout.PinFixed, ZIndex: 2, Seq: 3}
	pinB := &layout.Pin{Kind: layout.PinFixed, ZAuto: true, Seq: 1}
	pinC := &layout.Pin{Kind: layout.PinFixed, ZIndex: -1, Seq: 2}
	pinD := &layout.Pin{Kind: layout.PinFixed, ZIndex: -5, Seq: 9}
	page := &Page{
		Width: 600, Height: 2000, builder: testBuilder(),
		bands: map[int]*pageBand{},
		Pins:  []*layout.Pin{pinA, pinB, pinC, pinD},
		items: []layout.Item{
			layout.RectItem{X: 0, Y: 0, W: 10, H: 10, Fill: &red, Pin: pinA},
			layout.RectItem{X: 0, Y: 20, W: 10, H: 10, Fill: &red, Pin: pinC},
			layout.RectItem{X: 0, Y: 40, W: 10, H: 10, Fill: &red},
			layout.RectItem{X: 0, Y: 60, W: 10, H: 10, Fill: &red, Pin: pinB},
			layout.ClipItem{X: 0, Y: 60, W: 10, H: 10, Pin: pinB},
			layout.RectItem{X: 0, Y: 80, W: 10, H: 10, Fill: &red, Pin: pinD},
		},
	}
	idx := page.getPinnedIndex()

	wantAbove := []*layout.Pin{pinB, pinB, pinA}
	if len(idx.above) != len(wantAbove) {
		t.Fatalf("above = %d items, want %d", len(idx.above), len(wantAbove))
	}
	for i, want := range wantAbove {
		if idx.above[i].pin != want {
			t.Errorf("above[%d].pin = %p, want %p", i, idx.above[i].pin, want)
		}
	}
	// The two pinB items keep their item order (stable sort).
	if _, ok := idx.above[0].it.(layout.RectItem); !ok {
		t.Errorf("above[0].it = %T, want RectItem (stable order)", idx.above[0].it)
	}
	if _, ok := idx.above[1].it.(layout.ClipItem); !ok {
		t.Errorf("above[1].it = %T, want ClipItem (stable order)", idx.above[1].it)
	}

	wantBelow := []*layout.Pin{pinD, pinC}
	if len(idx.below) != len(wantBelow) {
		t.Fatalf("below = %d items, want %d", len(idx.below), len(wantBelow))
	}
	for i, want := range wantBelow {
		if idx.below[i].pin != want {
			t.Errorf("below[%d].pin = %p, want %p", i, idx.below[i].pin, want)
		}
	}
}

// DrawPinned builds the index once and reuses it on later frames:
// the same index pointer must come back, so a scroll frame never
// rescans or resorts the page's items.
func TestPinnedIndexReusedAcrossFrames(t *testing.T) {
	red := css.Color{R: 1, A: 1}
	pin := &layout.Pin{Kind: layout.PinFixed, X: 0, Y: 0, W: 50, H: 20, ZAuto: true}
	page := &Page{
		Width: 600, Height: 2000, builder: testBuilder(),
		bands: map[int]*pageBand{},
		Pins:  []*layout.Pin{pin},
		items: []layout.Item{
			layout.RectItem{X: 0, Y: 0, W: 50, H: 20, Fill: &red, Pin: pin},
			layout.RectItem{X: 0, Y: 100, W: 50, H: 20, Fill: &red},
		},
	}
	var ops op.Ops
	page.DrawPinned(&ops, 0, 300, false)
	first := page.pinnedIdx
	if first == nil {
		t.Fatal("pinnedIdx not built after first DrawPinned")
	}
	page.DrawPinned(&ops, 500, 300, false)
	page.DrawPinned(&ops, 900, 300, true)
	if page.pinnedIdx != first {
		t.Errorf("pinnedIdx rebuilt across frames: %p -> %p", first, page.pinnedIdx)
	}
	if got := page.getPinnedIndex(); got != first {
		t.Errorf("getPinnedIndex = %p, want cached %p", got, first)
	}
}

// A page without pinned subtrees must not even build the index:
// DrawPinned returns before scanning the items.
func TestDrawPinnedNoPinsBuildsNoIndex(t *testing.T) {
	red := css.Color{R: 1, A: 1}
	page := &Page{
		Width: 600, Height: 2000, builder: testBuilder(),
		bands: map[int]*pageBand{},
		items: []layout.Item{
			layout.RectItem{X: 0, Y: 0, W: 50, H: 20, Fill: &red},
			layout.RectItem{X: 0, Y: 100, W: 50, H: 20, Fill: &red},
		},
	}
	var ops op.Ops
	page.DrawPinned(&ops, 0, 300, true)
	page.DrawPinned(&ops, 0, 300, false)
	if page.pinnedIdx != nil {
		t.Errorf("pinnedIdx built for a page without pins: %+v", page.pinnedIdx)
	}
}
