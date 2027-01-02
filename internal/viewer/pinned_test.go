//go:build browser

package viewer

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
)

// A fixed element's hit box follows the scroll: at scrollY=500 the
// box is hit at its visual position (natural + 500), not at its
// natural position.
func TestHitBoxPinnedFixed(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="bar"><span id="in">x</span></div><p>y</p>`))
	if err != nil {
		t.Fatal(err)
	}
	bar := findByID(doc.Body, "bar")
	inner := findByID(doc.Body, "in")
	if bar == nil || inner == nil {
		t.Fatal("nodes not found")
	}
	pin := &hlayout.Pin{Kind: hlayout.PinFixed, Node: bar, X: 0, Y: 0, W: 50, H: 20, VX: 0, VY: 0, ZAuto: true}
	gdoc := &giobackend.Document{Pages: []*giobackend.Page{{Pins: []*hlayout.Pin{pin}}}}
	st := &browserState{
		pinViews: []pinView{{scrollY: 500, viewH: 300}},
		pageWidgets: pageWidgets{elemBoxes: []giobackend.ElementBox{
			{Node: inner, Page: 0, X: 0, Y: 0, W: 50, H: 20},
		}},
	}
	st.page.doc = gdoc
	box := st.hitBoxPinned(0, 10, 510)
	if box == nil || box.Node != inner {
		t.Fatalf("hit at visual position = %v, want the pinned span", box)
	}
	if box.Y != 500 {
		t.Errorf("returned box Y = %v, want shifted 500", box.Y)
	}
	if box := st.hitBoxPinned(0, 10, 10); box != nil {
		t.Errorf("hit at natural position = %v, want nil (element is pinned to the viewport)", box.Node)
	}
}

// Overlapping pinned boxes hit in paint order: (z-index, document
// order), not in box scan order — an earlier element with
// z-index 10 beats a later one with z-index auto.
func TestHitBoxPinnedZOrder(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="a"><span id="as">x</span></div><div id="b"><span id="bs">y</span></div>`))
	if err != nil {
		t.Fatal(err)
	}
	a, as := findByID(doc.Body, "a"), findByID(doc.Body, "as")
	b, bs := findByID(doc.Body, "b"), findByID(doc.Body, "bs")
	if a == nil || as == nil || b == nil || bs == nil {
		t.Fatal("nodes not found")
	}
	pinA := &hlayout.Pin{Kind: hlayout.PinFixed, Node: a, ZIndex: 10, Seq: 1}
	pinB := &hlayout.Pin{Kind: hlayout.PinFixed, Node: b, ZAuto: true, Seq: 2}
	gdoc := &giobackend.Document{Pages: []*giobackend.Page{{Pins: []*hlayout.Pin{pinA, pinB}}}}
	st := &browserState{
		pinViews: []pinView{{scrollY: 0, viewH: 300}},
		pageWidgets: pageWidgets{elemBoxes: []giobackend.ElementBox{
			{Node: bs, Page: 0, X: 0, Y: 0, W: 50, H: 20}, // scanned last, z auto
			{Node: as, Page: 0, X: 0, Y: 0, W: 50, H: 20}, // z-index 10 wins
		}},
	}
	st.page.doc = gdoc
	box := st.hitBoxPinned(0, 10, 10)
	if box == nil || box.Node != as {
		t.Fatalf("hit = %v, want the z-index 10 element's box", box)
	}
}

// pinShiftedControl moves a sticky control by the pin offset of
// the current scroll state.
func TestPinShiftedControlSticky(t *testing.T) {
	pin := &hlayout.Pin{Kind: hlayout.PinSticky, X: 0, Y: 100, W: 50, H: 20,
		Top: 0, CBY: 0, CBH: 1000, ZAuto: true}
	st := &browserState{pinViews: []pinView{{scrollY: 300, viewH: 400}}}
	c := hlayout.Control{X: 5, Y: 110, W: 50, H: 20, Pin: pin}
	out := st.pinShiftedControl(0, c)
	// Stuck: the pin's top edge sits at scrollY, so dy = 300 - 100.
	if out.Y != 110+200 {
		t.Errorf("shifted Y = %v, want %v", out.Y, 310)
	}
	// Unpinned controls pass through unchanged.
	c2 := hlayout.Control{X: 5, Y: 110}
	if out := st.pinShiftedControl(0, c2); out.Y != 110 {
		t.Errorf("unpinned Y = %v, want 110", out.Y)
	}
}

