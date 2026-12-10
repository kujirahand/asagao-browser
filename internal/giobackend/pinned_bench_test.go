package giobackend

import (
	"testing"

	"gioui.org/op"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// benchPinnedPage builds a long page of n plain rect items; when
// withPins is set, a few pinned rects are mixed in (a fixed header
// and a below-layer backdrop).
func benchPinnedPage(n int, withPins bool) *Page {
	red := css.Color{R: 1, A: 1}
	items := make([]layout.Item, 0, n+2)
	var pins []*layout.Pin
	if withPins {
		below := &layout.Pin{Kind: layout.PinFixed, X: 0, Y: 0, W: 600, H: 2000, ZIndex: -1, Seq: 0}
		header := &layout.Pin{Kind: layout.PinFixed, X: 0, Y: 0, W: 600, H: 40, ZAuto: true, Seq: 1}
		items = append(items,
			layout.RectItem{X: 0, Y: 0, W: 600, H: 2000, Fill: &red, Pin: below},
			layout.RectItem{X: 0, Y: 0, W: 600, H: 40, Fill: &red, Pin: header},
		)
		pins = []*layout.Pin{below, header}
	}
	for i := 0; i < n; i++ {
		items = append(items, layout.RectItem{X: 0, Y: float64(i * 20), W: 100, H: 10, Fill: &red})
	}
	return &Page{
		Width: 600, Height: float64(n * 20), builder: testBuilder(),
		bands: map[int]*pageBand{}, Pins: pins, items: items,
	}
}

// BenchmarkDrawPinnedNoPinsScroll is one scroll frame's pinned pass
// (the viewer calls DrawPinned twice per visible page per frame)
// on a long page without any pinned subtree — the common case.
func BenchmarkDrawPinnedNoPinsScroll(b *testing.B) {
	page := benchPinnedPage(20000, false)
	var ops op.Ops
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ops.Reset()
		page.DrawPinned(&ops, 5000, 800, true)
		page.DrawPinned(&ops, 5000, 800, false)
	}
}

// BenchmarkDrawPinnedWithPinsScroll is the same frame pass on a
// long page that does have pinned subtrees.
func BenchmarkDrawPinnedWithPinsScroll(b *testing.B) {
	page := benchPinnedPage(20000, true)
	var ops op.Ops
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ops.Reset()
		page.DrawPinned(&ops, 5000, 800, true)
		page.DrawPinned(&ops, 5000, 800, false)
	}
}
