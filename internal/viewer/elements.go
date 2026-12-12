//go:build browser

package viewer

import (
	"fmt"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Generic element pointer input (Issue #286).
//
// Until now only links, form controls, labels and summaries turned
// pointer input into script events. Ordinary elements (div, p,
// span, ...) now receive mousedown / mouseup / click as well: one
// pass-through pointer area per page reports presses and releases
// in page coordinates, the deepest element box under the point is
// the target, and the events go to the page session as MouseEvents.
//
// Elements with a dedicated click path (links, controls, labels,
// summaries, selects, ranges) keep that path for click: the generic
// path fires mousedown / mouseup for them but not a second click.
// A press also moves script focus: to the nearest focusable
// ancestor of the target, or away from the current element when the
// target is not focusable (as a click on empty page area does in a
// browser).

// elemArea is the pointer target of one page. tag is its own
// address, used as the Gio event tag.
type elemArea struct {
	page   int
	tag    int
	scale  float32
	origin int
}

// pressState remembers where the current press started, so the
// release can tell a click (same element) from a drag off it.
type pressState struct {
	node *dom.Node
	page int
	x, y float64
}

// buildElemAreas makes one pointer area per page of doc. Areas are
// reused across rebuilds when the page count is unchanged: a Gio
// event tag is the area's identity, and a press / release pair that
// straddles a script-triggered relayout (a mousedown handler that
// changes the DOM is the common case) must keep reporting to the
// same tag, or the release is lost.
func (st *browserState) buildElemAreas(doc *giobackend.Document) []*elemArea {
	if doc == nil {
		return nil
	}
	if len(st.elemAreas) == len(doc.Pages) {
		return st.elemAreas
	}
	out := make([]*elemArea, len(doc.Pages))
	for i := range doc.Pages {
		out[i] = &elemArea{page: i, scale: 1}
	}
	return out
}

// dedicatedClick reports whether n (or one of its ancestors) has a
// dedicated click path that already dispatches the click event, so
// the generic path must not dispatch a second one.
func (st *browserState) dedicatedClick(n *dom.Node) bool {
	set := map[*dom.Node]bool{}
	for _, c := range st.page.clicks {
		set[c.link.Node] = true
	}
	for _, c := range st.checkables {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.submits {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.buttons {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.summaries {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.selects {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.ranges {
		set[c.ctrl.Node] = true
	}
	for _, c := range st.labels {
		set[c.label] = true
	}
	for _, w := range st.widgets {
		set[w.ctrl.Node] = true
	}
	for a := n; a != nil; a = a.Parent {
		if set[a] {
			return true
		}
	}
	return false
}

// hitBox returns the element box on page that a point (x, y)
// hits. ElementBoxes lists boxes in paint order (z-index layers,
// then document order within each layer), so the *last* box
// containing the point is the topmost element there. (The earlier
// smallest-area rule picked the elements *under* a full-size
// overlay, because the overlay's box is the largest.)
// visibility:hidden and pointer-events:none elements are not
// excluded because ElementBox carries no style information.
func hitBox(boxes []giobackend.ElementBox, page int, x, y float64) *giobackend.ElementBox {
	var best *giobackend.ElementBox
	for i := range boxes {
		if boxes[i].Page != page || !boxes[i].Contains(x, y) {
			continue
		}
		best = &boxes[i]
	}
	return best
}

// hitElement returns the element a point hits (see hitBox).
func hitElement(boxes []giobackend.ElementBox, page int, x, y float64) *dom.Node {
	if b := hitBox(boxes, page, x, y); b != nil {
		return b.Node
	}
	return nil
}

// focusableAncestor returns n or its nearest ancestor that can take
// script focus, or nil.
func focusableAncestor(n *dom.Node) *dom.Node {
	for a := n; a != nil; a = a.Parent {
		if scripting.IsFocusable(a) {
			return a
		}
	}
	return nil
}

// pollElements processes the page pointer areas: presses and
// releases become mousedown / mouseup / click dispatches.
func (st *browserState) pollElements(gtx layout.Context) {
	st.selectionReleases = st.selectionReleases[:0]
	if st.page.parsed == nil || st.page.doc == nil || st.currentDialog() != nil {
		return
	}
	// While the context menu or its info panel is up (Issue #784),
	// the page underneath gets no pointer input: the menu overlays
	// the page, so a press meant for a menu row would otherwise also
	// land on the element below it.
	if st.contextMenuActive() {
		return
	}
	sess := st.page.parsed.Session
	for _, a := range st.elemAreas {
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target: &a.tag,
				Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			})
			if !ok {
				break
			}
			pe, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			x, y := float64(pe.Position.X), float64(pe.Position.Y)
			switch pe.Kind {
			case pointer.Press:
				if pe.Source == pointer.Mouse && pe.Buttons.Contain(pointer.ButtonSecondary) {
					// Right click: a contextmenu event, then the
					// popup menu unless a listener prevented it
					// (Issue #784). No selection change, press
					// state or focus move: the release finds no
					// press and is ignored.
					box := st.hitBoxPinned(a.page, x, y)
					if target := contextMenuTarget(box, st.page.doc); target != nil {
						ox, oy := x, y
						if box != nil {
							ox, oy = x-box.X, y-box.Y
						}
						if _, prevented := sess.DispatchMouse("contextmenu", target, scripting.MouseData{
							ClientX: x, ClientY: y, OffsetX: ox, OffsetY: oy,
							Button: 2, Buttons: 2, Detail: 0,
						}); prevented {
							continue
						}
					}
					st.openContextMenu(gtx, a, pe.Position, box)
					continue
				}
				if pe.Source == pointer.Mouse && pe.Buttons != 0 && !pe.Buttons.Contain(pointer.ButtonPrimary) {
					continue
				}
				st.selection = textSelection{}
				box := st.hitBoxPinned(a.page, x, y)
				if box == nil {
					if pe.Source == pointer.Mouse {
						st.startTextSelection(a, pe)
					}
					continue
				}
				target := box.Node
				st.press = &pressState{node: target, page: a.page, x: x, y: y}
				btn := 0
				if pe.Source == pointer.Mouse && pe.Buttons.Contain(pointer.ButtonSecondary) {
					btn = 2
				}
				// Focus moves after mousedown, and not at all when
				// a listener prevented the default (browser order).
				ran, prevented := sess.DispatchMouse("mousedown", target, scripting.MouseData{
					ClientX: x, ClientY: y, OffsetX: x - box.X, OffsetY: y - box.Y,
					Button: btn, Buttons: 1, Detail: 0,
				})
				if ran {
					fmt.Printf("JS MOUSEDOWN %s\n", target.Tag)
				}
				if !prevented {
					st.moveScriptFocus(focusableAncestor(target))
					if pe.Source == pointer.Mouse {
						st.startTextSelection(a, pe)
					}
				}
			case pointer.Drag:
				st.extendTextSelection(gtx, a, pe)
			case pointer.Cancel:
				if st.selection.held && st.selection.page == a.page {
					st.selection.held = false
				}
				// A canceled pointer fires no mouseup (browsers
				// fire pointercancel instead, which is not
				// implemented); the press is simply dropped.
				st.press = nil
			case pointer.Release:
				selected := st.extendTextSelection(gtx, a, pe)
				if !selected && pe.Source == pointer.Mouse {
					selected = st.finishSelectionClick(gtx, a, pe)
				}
				if st.selection.page == a.page && st.selection.id == pe.PointerID {
					st.selection.held = false
				}
				if st.press == nil {
					continue
				}
				press := st.press
				st.press = nil
				box := st.hitBoxPinned(a.page, x, y)
				if box == nil {
					// Released where no element is laid out:
					// no mouseup and no click (a browser would
					// target the document element, which has no
					// box here).
					continue
				}
				target := box.Node
				if ran, _ := sess.DispatchMouse("mouseup", target, scripting.MouseData{
					ClientX: x, ClientY: y, OffsetX: x - box.X, OffsetY: y - box.Y,
					Button: 0, Buttons: 0, Detail: 0,
				}); ran {
					fmt.Printf("JS MOUSEUP %s\n", target.Tag)
				}
				if selected || target != press.node {
					continue
				}
				st.markActivated(target)
				if st.dedicatedClick(target) {
					continue // the dedicated path dispatches the click
				}
				if ran, _ := sess.DispatchMouse("click", target, scripting.MouseData{
					ClientX: x, ClientY: y, OffsetX: x - box.X, OffsetY: y - box.Y,
					Button: 0, Buttons: 0, Detail: 1,
				}); ran {
					fmt.Printf("JS CLICK %s\n", target.Tag)
				}
			}
		}
	}
}

// moveScriptFocus moves the session's script focus to n (nil blurs
// the current element) and remembers the target for keyboard
// forwarding.
func (st *browserState) moveScriptFocus(n *dom.Node) {
	if st.page.parsed == nil {
		return
	}
	sess := st.page.parsed.Session
	if n == nil {
		if cur := sess.FocusedElement(); cur != nil {
			sess.BlurElement(cur)
		}
		st.focusNode = nil
		return
	}
	sess.FocusElement(n)
	st.focusNode = n
}

// layoutElemAreas registers the pass-through pointer area of page
// over the whole page, inside the page's scaled coordinate system
// (so event positions arrive in page points). It must be registered
// after the page's dedicated targets: Gio hit-tests from the last
// registered area down, and a non-pass area blocks everything below
// it, so the page area goes on top and PassOp lets the events fall
// through to the dedicated targets underneath as well.
func (st *browserState) layoutElemAreas(gtx layout.Context, page int, scale float32) {
	a := st.elemAreas[page]
	a.scale = scale
	p := st.page.doc.Pages[page]
	r := clip.Rect{Max: image.Pt(round(p.Width), round(p.Height))}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.tag)
	pass.Pop()
	r.Pop()
}
