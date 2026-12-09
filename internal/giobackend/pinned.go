package giobackend

import (
	"image"
	"sort"

	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// Pinned (position:fixed / sticky) drawing for the viewer
// (Issue #284). Items that belong to a pinned subtree are left out
// of the band cache — their position depends on the scroll offset —
// and drawn per frame by DrawPinned in page coordinates, under the
// same transform the viewer uses for Page.Draw.

// itemPin returns the pin an item belongs to, or nil.
func itemPin(it layout.Item) *layout.Pin {
	switch it := it.(type) {
	case layout.TextItem:
		return it.Pin
	case layout.RectItem:
		return it.Pin
	case layout.LineItem:
		return it.Pin
	case layout.ImageItem:
		return it.Pin
	case layout.BackgroundImageItem:
		return it.Pin
	case layout.GradientItem:
		return it.Pin
	case layout.ClipItem:
		return it.Pin
	}
	return nil
}

// shiftItem moves an item by (dx, dy), returning the copy.
func shiftItem(it layout.Item, dx, dy float64) layout.Item {
	switch it := it.(type) {
	case layout.TextItem:
		it.X += dx
		it.Y += dy
		return it
	case layout.RectItem:
		it.X += dx
		it.Y += dy
		return it
	case layout.LineItem:
		it.X1 += dx
		it.X2 += dx
		it.Y1 += dy
		it.Y2 += dy
		return it
	case layout.ImageItem:
		it.X += dx
		it.Y += dy
		it.ClipX += dx
		it.ClipY += dy
		return it
	case layout.BackgroundImageItem:
		it.X += dx
		it.Y += dy
		it.OriginX += dx
		it.OriginY += dy
		return it
	case layout.GradientItem:
		it.X += dx
		it.Y += dy
		it.GradX += dx
		it.GradY += dy
		return it
	case layout.ClipItem:
		it.X += dx
		it.Y += dy
		return it
	}
	return it
}

// pinBelow reports whether a pin paints below the in-flow content:
// a pinned element with a negative integer z-index.
func pinBelow(pin *layout.Pin) bool {
	return pin != nil && !pin.ZAuto && pin.ZIndex < 0
}

// pinZ is a pin's z-index for ordering pinned subtrees among
// themselves; auto counts as 0.
func pinZ(pin *layout.Pin) int {
	if pin == nil || pin.ZAuto {
		return 0
	}
	return pin.ZIndex
}

// pinnedItem is one item and the pin it belongs to.
type pinnedItem struct {
	it  layout.Item
	pin *layout.Pin
}

// pinnedIndex is the page's pinned items split by paint layer and
// sorted for drawing: below holds the pins that paint under the
// in-flow content, above the rest.
type pinnedIndex struct {
	below, above []pinnedItem
}

// getPinnedIndex builds the page's pinned index on first use and
// returns the cached one afterwards. A page's items and their pins
// never change after layout (ApplyLoadedImage refuses pinned
// images, and addPlaintextEditors drops this index when it rewrites
// items), so the split and the sort stay valid for the page's life.
// Like the band cache, this relies on Draw being called serially
// for a page.
func (p *Page) getPinnedIndex() *pinnedIndex {
	if p.pinnedIdx != nil {
		return p.pinnedIdx
	}
	idx := &pinnedIndex{}
	for _, it := range p.items {
		pin := itemPin(it)
		if pin == nil {
			continue
		}
		pi := pinnedItem{it, pin}
		if pinBelow(pin) {
			idx.below = append(idx.below, pi)
		} else {
			idx.above = append(idx.above, pi)
		}
	}
	byZ := func(items []pinnedItem) {
		sort.SliceStable(items, func(i, j int) bool {
			zi, zj := pinZ(items[i].pin), pinZ(items[j].pin)
			if zi != zj {
				return zi < zj
			}
			return items[i].pin.Seq < items[j].pin.Seq
		})
	}
	byZ(idx.below)
	byZ(idx.above)
	p.pinnedIdx = idx
	return idx
}

// DrawPinned draws the page's pinned items for one scroll state:
// scrollY is the viewport top in page coordinates and viewH the
// viewport height, both in points. below selects the paint layer:
// pins with a negative z-index are drawn before (below) the band
// content, the rest after it. The caller sets up the page transform
// (offset and scale), exactly as for Draw.
func (p *Page) DrawPinned(ops *op.Ops, scrollY, viewH float64, below bool) {
	if p == nil || p.builder == nil {
		return
	}
	if len(p.Pins) == 0 {
		// No pinned subtree: items only carry a pin when the page
		// has one (layout stamps pins only alongside Page.Pins), so
		// there is nothing to draw — and no reason to scan the items
		// on every frame.
		return
	}
	viewTop, viewBottom := scrollY, scrollY+viewH
	// Pinned subtrees paint among themselves by (z-index, document
	// order): the item list's paint order cannot be reused, because
	// fixed subtrees are laid out deferred and would always paint
	// last, covering sticky subtrees that follow them in the tree.
	// The split and the sort are cached in the pinned index.
	idx := p.getPinnedIndex()
	subset := idx.above
	if below {
		subset = idx.below
	}
	clipDepth := 0
	var clips []clip.Stack // this drawing's own clip stack
	for _, pi := range subset {
		it, pin := pi.it, pi.pin
		dx, dy := pin.Offset(scrollY, viewH)
		shifted := shiftItem(it, dx, dy)
		if ci, ok := shifted.(layout.ClipItem); ok {
			if ci.End {
				if clipDepth > 0 {
					clipDepth--
					if n := len(clips); n > 0 {
						clips[n-1].Pop()
						clips = clips[:n-1]
					}
				}
				continue
			}
			r := clip.Rect{Min: image.Pt(int(ci.X), int(ci.Y)), Max: image.Pt(int(ci.X+ci.W+0.5), int(ci.Y+ci.H+0.5))}
			clips = append(clips, r.Push(ops))
			clipDepth++
			continue
		}
		if yMin, yMax, ok := itemYRange(shifted); ok && (yMax < viewTop || yMin > viewBottom) {
			continue
		}
		p.builder.itemInBand(ops, shifted, viewTop, viewBottom, &clips, nil)
	}
	for len(clips) > 0 && clipDepth > 0 {
		s := clips[len(clips)-1]
		clips = clips[:len(clips)-1]
		s.Pop()
		clipDepth--
	}
}

// HasPins reports whether the page has any pinned subtree.
func (p *Page) HasPins() bool {
	return p != nil && len(p.Pins) > 0
}
