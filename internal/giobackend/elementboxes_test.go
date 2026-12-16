package giobackend

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #286: ElementBoxes maps laid-out items back to their
// elements so the viewer can hit-test ordinary elements.
func TestElementBoxes(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><div id="outer">hello <span id="inner">world</span></div><p id="second">next</p><input type="checkbox" id="chk"></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.Layout(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) == 0 {
		t.Fatal("no pages")
	}
	boxes := d.ElementBoxes()
	byID := map[string]ElementBox{}
	for _, b := range boxes {
		if id := b.Node.Attr["id"]; id != "" {
			byID[id] = b
		}
		if b.W <= 0 || b.H <= 0 {
			t.Errorf("box for %s has no size: %+v", b.Node.Tag, b)
		}
	}
	// "chk" is a form control: its box comes from the page's
	// control geometry, not from a traced item.
	for _, id := range []string{"outer", "inner", "second", "chk"} {
		b, ok := byID[id]
		if !ok {
			t.Errorf("no box for #%s (boxes: %d)", id, len(boxes))
			continue
		}
		if !b.Contains(b.X+b.W/2, b.Y+b.H/2) {
			t.Errorf("box for #%s does not contain its center", id)
		}
	}
	inner, outer := byID["inner"], byID["outer"]
	if inner.X < outer.X || inner.Y < outer.Y {
		t.Errorf("inner box (%v,%v) starts before outer (%v,%v)", inner.X, inner.Y, outer.X, outer.Y)
	}
	if got := (&Document{}).ElementBoxes(); got != nil {
		t.Errorf("empty document boxes = %v, want nil", got)
	}
}

// With LayoutRecordingBoxes, a block's box is its border box: it
// covers padding and border areas even where the element produced
// no traced item (an empty padded div has no items of its own).
func TestElementBoxesRecordedBorderBox(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><div id="pad" style="width:200px; height:40px; padding:10px; border:2px solid #000"></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	var pad *ElementBox
	boxes := d.ElementBoxes()
	for i, b := range boxes {
		if b.Node.Attr["id"] == "pad" {
			pad = &boxes[i]
		}
	}
	if pad == nil {
		t.Fatalf("no box for #pad in %v", boxes)
	}
	// 200px content + 2*10px padding + 2*2px border = 224px wide;
	// layout points are px * 0.75, so 168pt x 48pt.
	if pad.W < 167 || pad.W > 169 || pad.H < 47 || pad.H > 49 {
		t.Errorf("pad box = %vx%v pt, want about 168x48", pad.W, pad.H)
	}
	if !pad.Contains(pad.X+pad.W-1, pad.Y+pad.H-1) {
		t.Error("pad box does not contain its bottom-right padding area")
	}
}

// ElementBoxes orders overlapping positioned boxes by paint order
// (z-index) so hit-testing picks the topmost element rather than a
// lower-z-index backdrop that comes later in the DOM. The menu is a
// child of btn's stacking context (z 99), so it paints above btn's
// own background whatever its z-index: the order is backdrop < btn <
// menu, and an overlap hit goes to the menu.
func TestElementBoxesZIndexOrder(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><body>
		<div id="btn" style="position:fixed;top:10px;right:10px;width:30px;height:24px;z-index:99">
			<nav id="menu" style="position:fixed;top:0;right:0;width:200px;height:100%;z-index:98">item</nav>
		</div>
		<div id="backdrop" style="position:fixed;left:0;top:0;width:100%;height:100%;z-index:97"></div>
	</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	boxes := d.ElementBoxes()
	pos := map[string]int{}
	for i, b := range boxes {
		if id := b.Node.Attr["id"]; id != "" {
			pos[id] = i
		}
	}
	for _, id := range []string{"backdrop", "menu", "btn"} {
		if _, ok := pos[id]; !ok {
			t.Fatalf("missing box for #%s in %+v", id, pos)
		}
	}
	if !(pos["backdrop"] < pos["btn"] && pos["btn"] < pos["menu"]) {
		t.Errorf("paint order = backdrop:%d btn:%d menu:%d, want backdrop < btn < menu",
			pos["backdrop"], pos["btn"], pos["menu"])
	}
}

// Issue #827: a static flex item with an integer z-index is a
// stacking context for hit-testing too, mirroring layout's paint
// order: the item (z-index 2) sorts above a positioned sibling with
// z-index 1 that overlaps it.
func TestElementBoxesFlexItemZIndexOrder(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><body>
		<div style="position:relative;width:200px;height:100px">
			<div style="display:flex"><div id="item" style="z-index:2;width:100px;height:50px;background:#00ff00"></div></div>
			<div id="cover" style="position:absolute;left:0;top:0;width:200px;height:100px;z-index:1;background:#ff0000"></div>
		</div>
	</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	boxes := d.ElementBoxes()
	pos := map[string]int{}
	for i, b := range boxes {
		if id := b.Node.Attr["id"]; id != "" {
			pos[id] = i
		}
	}
	for _, id := range []string{"item", "cover"} {
		if _, ok := pos[id]; !ok {
			t.Fatalf("missing box for #%s in %+v", id, pos)
		}
	}
	if !(pos["cover"] < pos["item"]) {
		t.Errorf("paint order = cover:%d item:%d, want cover < item (flex item z-index 2 above positioned z-index 1)",
			pos["cover"], pos["item"])
	}
}
