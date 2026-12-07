//go:build browser

package viewer

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// Mouse wheel scrolling (Issue #469).
//
// Gio hands a wheel notch to widget.List as 10dp, which is only 6-10px
// on screen, so a long page takes thousands of notches to scroll
// through. wheelScroll sits on top of the list and turns whole notches
// into wheelNotchDp each, like other browsers; the list underneath
// never sees the wheel. It polls raw pointer.Scroll events rather than
// gesture.Scroll, whose Update would also claim touch drags (with
// fling) that the list itself must keep handling.
//
// The handler is registered pass-through (pointer.PassOp): Gio's hit
// matching stops at the foremost non-pass-through area and skips the
// sibling areas below it, so a plain full-area tag would swallow every
// Press/Release on the page and links would never be clicked (Issue
// #480). Pass-through lets matching continue to the handlers below,
// which receive Press/Release as before (this filter only matches
// Scroll). Scroll events are still consumed here first: delivery is
// foremost-first and each handler's ScrollRange clamps what remains,
// so this handler's ±1e6 range absorbs the whole delta before the
// list sees it. With an editor focused the range is 0 and the delta
// passes through untouched.

const (
	// wheelUnitDp is the size Gio reports for one wheel notch, in dp.
	wheelUnitDp = 10
	// wheelNotchDp is the distance one wheel notch scrolls, in dp.
	wheelNotchDp = 60
	// wheelEpsilon is how far (in px) a delta may be from a whole
	// number of notches and still count as wheel input.
	wheelEpsilon = 0.01
)

// scaleScrollDelta converts a scroll delta d (px) into the distance to scroll.
//
// pointer.Event.Scroll values reach the viewer in px (the scrollbar's
// poll in scrollbar.go adds them to the px scroll offset as-is); one
// notch is wheelUnitDp * pxPerDp px. A delta that is a whole number of
// notches is treated as a wheel and rescaled to wheelNotchDp per notch;
// any other delta (a trackpad's continuous movement) is returned as is.
func scaleScrollDelta(d, pxPerDp float32) float32 {
	unit := wheelUnitDp * pxPerDp
	if unit <= 0 {
		return d
	}
	notches := float64(d / unit)
	rounded := math.Round(notches)
	if rounded == 0 || math.Abs(float64(d)-rounded*float64(unit)) > wheelEpsilon {
		return d
	}
	return float32(rounded) * wheelNotchDp * pxPerDp
}

// wheelScroll handles the wheel over the whole page area. The zero
// value is ready to use; the struct itself is the event tag.
type wheelScroll struct{}

// poll applies this frame's wheel movement before list.Layout. Only
// the vertical delta moves the page; the horizontal one is consumed
// and dropped. While an editor has focus the accepted range is 0, so
// the events pass through to the list and text areas keep their own
// wheel handling; the range is part of the filter, following the
// scrollbar's poll, so it takes effect from the next frame's delivery.
func (w *wheelScroll) poll(gtx layout.Context, doc *giobackend.Document, pos *layout.Position, winW, viewH int, editorFocused bool) {
	limit := int(1e6)
	if editorFocused {
		limit = 0
	}
	r := pointer.ScrollRange{Min: -limit, Max: limit}
	var dy float32
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  w,
			Kinds:   pointer.Scroll,
			ScrollX: r,
			ScrollY: r,
		})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Scroll {
			dy += pe.Scroll.Y
		}
	}
	if dy == 0 || doc == nil {
		return
	}
	delta := scaleScrollDelta(dy, gtx.Metric.PxPerDp)
	cur := scrollOffsetPx(doc, *pos, winW)
	setScrollOffsetPx(doc, pos, winW, viewH, cur+int(math.Round(float64(delta))))
}

// layout registers the page area as the wheel target. Call it after
// the list and before the scrollbar so the scrollbar strip keeps
// priority for the events over it. The PassOp is load-bearing: without
// it this full-area tag is the foremost hit area and every click on
// the page dies here instead of reaching the handlers below (Issue
// #480).
func (w *wheelScroll) layout(gtx layout.Context, size image.Point) {
	cs := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, w)
	pass.Pop()
	cs.Pop()
}
