//go:build browser && asagao_js

package viewer

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func loadTestPage(t *testing.T, src string) (*browserState, loadedPage) {
	t.Helper()
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		t.Cleanup(lp.cleanup)
	}
	st := &browserState{page: lp}
	st.relayout()
	return st, lp
}

func findByID286(root *dom.Node, id string) *dom.Node {
	var found *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == id && found == nil {
			found = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
}

func boxOf(st *browserState, id string) (giobackend.ElementBox, bool) {
	for _, b := range st.elemBoxes {
		if b.Node.Attr["id"] == id {
			return b, true
		}
	}
	return giobackend.ElementBox{}, false
}

func TestHitElementPrefersDeepest(t *testing.T) {
	outer := &dom.Node{Tag: "div", Attr: map[string]string{"id": "outer"}}
	inner := &dom.Node{Tag: "span", Attr: map[string]string{"id": "inner"}, Parent: outer}
	outer.Children = []*dom.Node{inner}
	boxes := []giobackend.ElementBox{
		{Node: outer, Page: 0, X: 0, Y: 0, W: 100, H: 100},
		{Node: inner, Page: 0, X: 10, Y: 10, W: 20, H: 10},
		{Node: inner, Page: 1, X: 10, Y: 10, W: 20, H: 10},
	}
	if got := hitElement(boxes, 0, 15, 15); got != inner {
		t.Errorf("hit inside = %v, want inner", got)
	}
	if got := hitElement(boxes, 0, 50, 50); got != outer {
		t.Errorf("hit outside inner = %v, want outer", got)
	}
	if got := hitElement(boxes, 0, 500, 500); got != nil {
		t.Errorf("hit nowhere = %v, want nil", got)
	}
	if got := hitElement(boxes, 1, 15, 15); got != inner {
		t.Errorf("hit page 1 = %v, want inner", got)
	}
}

// A press and release on an ordinary element dispatch mousedown,
// mouseup and click to its script listeners, with coordinates, and
// move script focus to a focusable target.
func TestGenericElementMouseEvents(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="d" tabindex="0">hello</div><p id="out">none</p>
<script>
var d = document.getElementById("d"), out = document.getElementById("out");
var seq = [];
d.addEventListener("mousedown", function(e) { seq.push("down:" + Math.round(e.clientX) + "," + Math.round(e.clientY) + ":" + (e instanceof MouseEvent)); });
d.addEventListener("mouseup", function() { seq.push("up"); });
d.addEventListener("click", function() { seq.push("click"); out.textContent = seq.join("/"); });
d.addEventListener("focus", function() { seq.push("focus"); });
</script>`)
	box, ok := boxOf(st, "d")
	if !ok {
		t.Fatal("no element box for #d")
	}
	cx, cy := float32(box.X+box.W/2), float32(box.Y+box.H/2)

	var ops op.Ops
	var router input.Router
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(),
			Constraints: layout.Exact(image.Pt(int(box.X+box.W)+50, int(box.Y+box.H)+50))}
		st.pollElements(gtx)
		area := clip.Rect{Max: image.Pt(int(box.X+box.W)+50, int(box.Y+box.H)+50)}.Push(gtx.Ops)
		st.layoutElemAreas(gtx, 0, 1)
		area.Pop()
		router.Frame(&ops)
	}
	frame() // register the pointer area
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame() // mousedown + focus
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame() // mouseup + click

	out := findByID286(lp.doc.DOM.Body, "out")
	if out == nil || len(out.Children) == 0 {
		t.Fatal("no output text")
	}
	got := out.Children[0].Text
	wantPrefix := "down:"
	if len(got) < len(wantPrefix) || got[:len(wantPrefix)] != wantPrefix || got[len(got)-len("/focus/up/click"):] != "/focus/up/click" {
		t.Errorf("sequence = %q, want down:<x>,<y>:true/focus/up/click", got)
	}
	if !contains(got, ":true/") {
		t.Errorf("mousedown was not a MouseEvent: %q", got)
	}
	d := findByID286(lp.doc.DOM.Body, "d")
	if focused := lp.parsed.Session.FocusedElement(); focused != d {
		t.Errorf("focused = %v, want #d", focused)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Keys go to the focused element's keydown / keyup listeners.
func TestPollKeysForwardsToFocused(t *testing.T) {
	st, lp := loadTestPage(t, `<button id="b">B</button><p id="out">none</p>
<script>
var b = document.getElementById("b");
b.addEventListener("keydown", function(e) { document.getElementById("out").textContent = "key:" + e.key + ":" + e.code + ":" + e.keyCode; });
</script>`)
	b := findByID286(lp.doc.DOM.Body, "b")
	st.moveScriptFocus(b)

	var ops op.Ops
	var router input.Router
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(),
			Constraints: layout.Exact(image.Pt(200, 100))}
		st.pollKeys(gtx, 200, 100)
		router.Frame(&ops)
	}
	frame() // register the key target
	// A plain press of the A key reports key "a" (browsers report
	// the produced character; Gio names the key "A" either way).
	router.Queue(key.Event{Name: "A", State: key.Press})
	frame()
	out := findByID286(lp.doc.DOM.Body, "out")
	if out == nil || len(out.Children) == 0 || out.Children[0].Text != "key:a:KeyA:65" {
		var got string
		if out != nil && len(out.Children) > 0 {
			got = out.Children[0].Text
		}
		t.Errorf("out = %q, want key:a:KeyA:65", got)
	}
	// With Shift held the same key reports "A".
	router.Queue(key.Event{Name: "A", State: key.Press, Modifiers: key.ModShift})
	frame()
	if len(out.Children) == 0 || out.Children[0].Text != "key:A:KeyA:65" {
		var got string
		if len(out.Children) > 0 {
			got = out.Children[0].Text
		}
		t.Errorf("out = %q, want key:A:KeyA:65 with Shift", got)
	}
}

// The hit test follows the painting order (document order), not
// the box size: an overlay that comes after a paragraph in the
// document is what a click on the paragraph's area hits, because
// the overlay paints over it.
func TestHitElementPaintOrder(t *testing.T) {
	para := &dom.Node{Tag: "p", Attr: map[string]string{"id": "para"}}
	overlay := &dom.Node{Tag: "div", Attr: map[string]string{"id": "overlay"}}
	boxes := []giobackend.ElementBox{
		{Node: para, Page: 0, X: 0, Y: 0, W: 50, H: 10},
		{Node: overlay, Page: 0, X: 0, Y: 0, W: 100, H: 100},
	}
	if got := hitElement(boxes, 0, 10, 5); got != overlay {
		t.Errorf("hit = %v, want the overlay (painted last)", got)
	}
	// Reversed document order: now the paragraph paints last.
	boxes[0], boxes[1] = boxes[1], boxes[0]
	if got := hitElement(boxes, 0, 10, 5); got != para {
		t.Errorf("hit = %v, want the paragraph (painted last)", got)
	}
}

// Press on one element and release on another: the release element
// gets mouseup, and neither gets click.
func TestMouseUpOnReleaseElementNoClick(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="a">AAA</div><div id="b">BBB</div><p id="out">none</p>
<script>
var out = document.getElementById("out"), seq = [];
["a","b"].forEach(function(id) {
  var el = document.getElementById(id);
  el.addEventListener("mousedown", function() { seq.push("down:" + id); });
  el.addEventListener("mouseup", function() { seq.push("up:" + id); });
  el.addEventListener("click", function() { seq.push("click:" + id); out.textContent = seq.join("/"); });
});
</script>`)
	boxA, okA := boxOf(st, "a")
	boxB, okB := boxOf(st, "b")
	if !okA || !okB {
		t.Fatal("missing element boxes")
	}
	var ops op.Ops
	var router input.Router
	maxPt := image.Pt(int(boxB.X+boxB.W)+50, int(boxB.Y+boxB.H)+50)
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(maxPt)}
		st.pollElements(gtx)
		area := clip.Rect{Max: maxPt}.Push(gtx.Ops)
		st.layoutElemAreas(gtx, 0, 1)
		area.Pop()
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(float32(boxA.X+boxA.W/2), float32(boxA.Y+boxA.H/2))})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(float32(boxB.X+boxB.W/2), float32(boxB.Y+boxB.H/2))})
	frame()
	// The output only changes on click; read the sequence through a
	// fresh Eval instead.
	if v, _, err := lp.parsed.Session.Eval(`document.getElementById("out").textContent`, "t"); err != nil || v != "none" {
		t.Errorf("out = %q, %v; want none (no click fired)", v, err)
	}
}

// A pointer cancel drops the press without mouseup or click.
func TestPointerCancelDropsPress(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="d">hello</div><p id="out">none</p>
<script>
var d = document.getElementById("d"), seq = [];
d.addEventListener("mousedown", function() { seq.push("down"); });
d.addEventListener("mouseup", function() { seq.push("up"); document.getElementById("out").textContent = seq.join("/"); });
d.addEventListener("click", function() { seq.push("click"); document.getElementById("out").textContent = seq.join("/"); });
</script>`)
	box, ok := boxOf(st, "d")
	if !ok {
		t.Fatal("no element box for #d")
	}
	cx, cy := float32(box.X+box.W/2), float32(box.Y+box.H/2)
	var ops op.Ops
	var router input.Router
	maxPt := image.Pt(int(box.X+box.W)+50, int(box.Y+box.H)+50)
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(maxPt)}
		st.pollElements(gtx)
		area := clip.Rect{Max: maxPt}.Push(gtx.Ops)
		st.layoutElemAreas(gtx, 0, 1)
		area.Pop()
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Cancel, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	out := findByID286(lp.doc.DOM.Body, "out")
	if out == nil || len(out.Children) == 0 || out.Children[0].Text != "none" {
		t.Errorf("out changed after cancel: %+v", out)
	}
	if st.press != nil {
		t.Error("press state survived cancel/release")
	}
}

// For an element with a dedicated click path (a checkbox), the
// generic mouse events still arrive in browser order around the
// dedicated click: mousedown, mouseup, click.
func TestDedicatedClickOrderAfterMouseUp(t *testing.T) {
	st, lp := loadTestPage(t, `<input type="checkbox" id="c"><p id="out">none</p>
<script>
var c = document.getElementById("c"), seq = [];
c.addEventListener("mousedown", function() { seq.push("down"); });
c.addEventListener("mouseup", function() { seq.push("up"); });
c.addEventListener("click", function() { seq.push("click"); document.getElementById("out").textContent = seq.join("/"); });
</script>`)
	if len(st.checkables) != 1 {
		t.Fatalf("checkables: %d", len(st.checkables))
	}
	ct := st.checkables[0].ctrl
	cx, cy := float32(ct.X+ct.W/2), float32(ct.Y+ct.H/2)
	var ops op.Ops
	var router input.Router
	maxPt := image.Pt(400, 200)
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(maxPt)}
		// Same poll and layout order as the viewer's frame loop:
		// generic areas register last (topmost, pass-through).
		st.pollElements(gtx)
		st.pollChecks(gtx)
		area := clip.Rect{Max: maxPt}.Push(gtx.Ops)
		st.layoutChecks(gtx, 0)
		st.layoutElemAreas(gtx, 0, 1)
		area.Pop()
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	out := findByID286(lp.doc.DOM.Body, "out")
	if out == nil || len(out.Children) == 0 || out.Children[0].Text != "down/up/click" {
		var got string
		if out != nil && len(out.Children) > 0 {
			got = out.Children[0].Text
		}
		t.Errorf("sequence = %q, want down/up/click", got)
	}
}

// A mousedown handler that changes the DOM triggers a relayout
// (and a rebuild) between press and release; the pair must still
// deliver mouseup and click. Regression test: rebuilds used to
// replace the pointer areas (new Gio tags) and clear the press
// state, losing the release.
func TestClickSurvivesRelayoutBetweenPressAndRelease(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="d">hello</div><p id="out">none</p>
<script>
var d = document.getElementById("d"), out = document.getElementById("out"), seq = [];
d.addEventListener("mousedown", function() { seq.push("down"); out.textContent = seq.join("/"); });
d.addEventListener("mouseup", function() { seq.push("up"); });
d.addEventListener("click", function() { seq.push("click"); out.textContent = seq.join("/"); });
</script>`)
	box, ok := boxOf(st, "d")
	if !ok {
		t.Fatal("no element box for #d")
	}
	cx, cy := float32(box.X+box.W/2), float32(box.Y+box.H/2)
	var ops op.Ops
	var router input.Router
	maxPt := image.Pt(int(box.X+box.W)+50, int(box.Y+box.H)+50)
	frame := func() {
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(maxPt)}
		st.pollElements(gtx)
		area := clip.Rect{Max: maxPt}.Push(gtx.Ops)
		st.layoutElemAreas(gtx, 0, 1)
		area.Pop()
		router.Frame(&ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	st.relayout() // the mousedown handler changed the DOM
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(cx, cy)})
	frame()
	out := findByID286(lp.doc.DOM.Body, "out")
	if out == nil || len(out.Children) == 0 || out.Children[0].Text != "down/up/click" {
		var got string
		if out != nil && len(out.Children) > 0 {
			got = out.Children[0].Text
		}
		t.Errorf("sequence = %q, want down/up/click", got)
	}
}

// While a press is in flight, updatePage must not relayout: the
// rebuild would replace the click widgets and eat the click (a
// generic mousedown dispatch is itself a session job, so it would
// trigger this on every press). Regression test for link clicks
// breaking under the generic mouse path.
func TestRelayoutDeferredDuringPress(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="d">hello</div>`)
	if _, _, err := lp.parsed.Session.Eval(`document.getElementById("d").textContent = "changed"`, "t"); err != nil {
		t.Fatal(err)
	}
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(image.Pt(200, 100))}
	before := st.page.doc
	st.press = &pressState{node: findByID286(lp.doc.DOM.Body, "d"), page: 0}
	st.updatePage(gtx)
	if st.page.doc != before {
		t.Fatal("relayout ran during a press")
	}
	st.press = nil
	st.updatePage(gtx)
	if st.page.doc == before {
		t.Fatal("relayout did not run after the press ended")
	}
}
