//go:build browser

package viewer

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
)

// Scroll-follow for pinned subtrees (position:fixed / sticky,
// Issue #284). The drawing side lives in giobackend (DrawPinned);
// this file keeps the per-frame scroll state the interactive
// overlays (links, form controls, labels, selects) need to place
// their hit areas at the pinned position, and the shared offset
// helper they all use.

// pinView is one page's scroll state in points: the viewport top
// in page coordinates and the viewport height.
type pinView struct {
	scrollY float64
	viewH   float64
}

// updatePinViews recomputes every page's pinView from the list
// position. Call once per frame before laying out the overlays.
func (st *browserState) updatePinViews(doc *giobackend.Document, first, offset, winW, viewH int) {
	if len(st.pinViews) != len(doc.Pages) {
		st.pinViews = make([]pinView, len(doc.Pages))
	}
	for i, page := range doc.Pages {
		if page.Width <= 0 {
			continue
		}
		k := float64(winW) / page.Width
		oy := pageOriginY(doc, first, offset, i, winW)
		st.pinViews[i] = pinView{scrollY: -float64(oy) / k, viewH: float64(viewH) / k}
	}
}

// pinOffset returns the displacement (points) of a pinned element
// on a page at the current scroll state; (0, 0) for unpinned
// elements and pages without pin state.
func (st *browserState) pinOffset(page int, pin *hlayout.Pin) (dx, dy float64) {
	if pin == nil || page < 0 || page >= len(st.pinViews) {
		return 0, 0
	}
	v := st.pinViews[page]
	return pin.Offset(v.scrollY, v.viewH)
}

// pinShifted returns a copy of a link or control rect moved by its
// pin offset on the page.
func (st *browserState) pinShiftedLink(page int, l hlayout.Link) hlayout.Link {
	dx, dy := st.pinOffset(page, l.Pin)
	l.X += dx
	l.Y += dy
	return l
}

func (st *browserState) pinShiftedControl(page int, c hlayout.Control) hlayout.Control {
	dx, dy := st.pinOffset(page, c.Pin)
	c.X += dx
	c.Y += dy
	return c
}

// pagePinMap returns the node -> Pin map of a page, built lazily
// from the document's pins and cached per document.
func (st *browserState) pagePinMap(page int) map[*dom.Node]*hlayout.Pin {
	doc := st.page.doc
	if doc == nil || page < 0 || page >= len(doc.Pages) {
		return nil
	}
	if st.pinDoc != doc {
		st.pinDoc = doc
		st.pinMaps = nil
	}
	for len(st.pinMaps) <= page {
		st.pinMaps = append(st.pinMaps, nil)
	}
	if st.pinMaps[page] == nil {
		m := map[*dom.Node]*hlayout.Pin{}
		for _, pin := range doc.Pages[page].Pins {
			m[pin.Node] = pin
		}
		st.pinMaps[page] = m
	}
	return st.pinMaps[page]
}

// pinForNode returns the pin governing n on the page: the
// OUTERMOST pinned ancestor-or-self, matching the layout's rule
// (see layout.Pin).
func (st *browserState) pinForNode(page int, n *dom.Node) *hlayout.Pin {
	m := st.pagePinMap(page)
	if len(m) == 0 {
		return nil
	}
	var found *hlayout.Pin
	for a := n; a != nil; a = a.Parent {
		if pin, ok := m[a]; ok {
			found = pin
		}
	}
	return found
}

// hitBoxPinned is hitBox with pinned subtrees taken at their
// scrolled position: a box inside a pinned subtree is tested at its
// pin-shifted position and returned shifted, so event offsets are
// relative to the visual box. A pinned box hits above unpinned
// content under it — except negative z-index pins, which stay
// below.
func (st *browserState) hitBoxPinned(page int, x, y float64) *giobackend.ElementBox {
	if len(st.pagePinMap(page)) == 0 {
		return hitBox(st.elemBoxes, page, x, y)
	}
	// Candidates are ranked the way DrawPinned paints: pinned
	// subtrees above unpinned content (negative z-index pins
	// below), ordered among themselves by (z-index, document
	// order) — the last one in that order is on top.
	var above, plain, below *giobackend.ElementBox
	var abovePin *hlayout.Pin
	for i := range st.elemBoxes {
		b := &st.elemBoxes[i]
		if b.Page != page {
			continue
		}
		pin := st.pinForNode(page, b.Node)
		if pin == nil {
			if b.Contains(x, y) {
				plain = b
			}
			continue
		}
		dx, dy := st.pinOffset(page, pin)
		sb := *b
		sb.X += dx
		sb.Y += dy
		if !sb.Contains(x, y) {
			continue
		}
		if !pin.ZAuto && pin.ZIndex < 0 {
			below = &sb
			continue
		}
		if abovePin == nil || pinZOrder(pin) > pinZOrder(abovePin) ||
			(pinZOrder(pin) == pinZOrder(abovePin) && pin.Seq >= abovePin.Seq) {
			above, abovePin = &sb, pin
		}
	}
	if above != nil {
		return above
	}
	if plain != nil {
		return plain
	}
	return below
}

// pinZOrder is a pin's z-index for hit ordering; auto counts as 0.
func pinZOrder(pin *hlayout.Pin) int {
	if pin == nil || pin.ZAuto {
		return 0
	}
	return pin.ZIndex
}
