package giobackend

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #521: an absolutely positioned submit button inside a
// positioned form inside a z-indexed wrapper (the DuckDuckGo html
// page) must register as a control and win the hit test over the
// form that encloses it.
func TestAbsoluteSubmitControlHit(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head><style>
.wrap{position:absolute;z-index:12;left:0;top:0;width:600px}
form.search{position:relative;background:#fff;width:400px;height:36px}
input.q{position:relative;z-index:1;width:300px;height:30px}
input.btn{position:absolute;z-index:2;right:0;top:0;width:36px;height:31px}
</style></head><body style="margin:0">
<div class="wrap"><form class="search" action="/html/" method="post">
<input class="q" id="q" type="text" name="q">
<input class="btn" id="btn" type="submit" value="">
</form></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	var q, btn *dom.Node
	var bx, by, bw, bh float64
	for _, p := range d.Pages {
		for _, c := range p.Controls {
			switch c.Node.Attr["id"] {
			case "q":
				q = c.Node
				if c.Kind != "text" {
					t.Errorf("q kind = %q, want text", c.Kind)
				}
			case "btn":
				btn = c.Node
				bx, by, bw, bh = c.X, c.Y, c.W, c.H
				if c.Kind != "submit" {
					t.Errorf("btn kind = %q, want submit", c.Kind)
				}
			}
		}
	}
	if q == nil || btn == nil {
		t.Fatalf("controls missing: q=%v btn=%v", q != nil, btn != nil)
	}

	var formBox *ElementBox
	boxes := d.ElementBoxes()
	for i, b := range boxes {
		if b.Node.Tag == "form" {
			formBox = &boxes[i]
		}
	}
	if formBox == nil {
		t.Fatal("no box for the form")
	}
	if bx < formBox.X+formBox.W-40 || by < formBox.Y-0.01 || by > formBox.Y+formBox.H {
		t.Errorf("btn at (%g,%g) not at the right end of form (%g,%g,%g,%g)",
			bx, by, formBox.X, formBox.Y, formBox.W, formBox.H)
	}

	// The viewer treats the last box containing the point as topmost.
	cx, cy := bx+bw/2, by+bh/2
	var top *dom.Node
	for _, b := range boxes {
		if b.Contains(cx, cy) {
			top = b.Node
		}
	}
	if top != btn {
		t.Errorf("hit at (%g,%g) = %v, want the submit button", cx, cy, top)
	}
}

// Two overlapping positioned siblings in one stacking context: the
// higher z-index wins the hit even when it comes first in the
// document (a key truncated to the shared context segment would
// leave the decision to document order and pick the wrong box).
func TestElementBoxesHitZOrderSiblings(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head><style>
.ctx{position:relative;width:200px;height:200px}
#hi{position:absolute;z-index:2;left:0;top:0;width:100px;height:100px;background:#f00}
#lo{position:absolute;z-index:1;left:0;top:0;width:100px;height:100px;background:#00f}
</style></head><body><div class="ctx"><div id="hi"></div><div id="lo"></div></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	boxes := d.ElementBoxes()
	var last *ElementBox
	for i := range boxes {
		if boxes[i].Contains(30, 30) {
			b := boxes[i]
			last = &b
		}
	}
	if last == nil || last.Node.Attr["id"] != "hi" {
		got := "<none>"
		if last != nil {
			got = last.Node.Attr["id"]
		}
		t.Errorf("hit at overlap = %q, want %q (z-index 2 over z-index 1)", got, "hi")
	}
}

// Within one stacking context, a z-index:2 element that comes FIRST
// in the document still paints (and hits) above a later positioned
// z-index:auto sibling covering it: the local segment of the key
// decides, not document order.
func TestElementBoxesHitLocalSegmentBeatsDocOrder(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head><style>
.ctx{position:absolute;z-index:12;left:0;top:0;width:200px;height:200px}
#btn{position:absolute;z-index:2;left:0;top:0;width:100px;height:100px;background:#f00}
#cover{position:absolute;left:0;top:0;width:100px;height:100px;background:#00f}
</style></head><body><div class="ctx"><div id="btn"></div><div id="cover"></div></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	boxes := d.ElementBoxes()
	var last *ElementBox
	for i := range boxes {
		if boxes[i].Contains(30, 30) {
			b := boxes[i]
			last = &b
		}
	}
	if last == nil || last.Node.Attr["id"] != "btn" {
		got := "<none>"
		if last != nil {
			got = last.Node.Attr["id"]
		}
		t.Errorf("hit at overlap = %q, want %q (z-index 2 local segment over z-auto sibling)", got, "btn")
	}
}
