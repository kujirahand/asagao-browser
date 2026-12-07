//go:build browser

package viewer

import (
	"image"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

func TestScaleScrollDelta(t *testing.T) {
	tests := []struct {
		name    string
		d       float32
		pxPerDp float32
		want    float32
	}{
		{"one notch", 10, 1, 60},
		{"three notches", 30, 1, 180},
		{"negative notch", -10, 1, -60},
		{"negative notches", -20, 1, -120},
		{"continuous mid-range accelerates", 7.3, 1, 17.958},
		{"continuous negative mid-range accelerates", -3.5, 1, -5.95},
		{"continuous tiny barely accelerates", 1.5, 1, 1.95},
		{"continuous tiny negative", -1, 1, -1.2},
		{"zero", 0, 1, 0},
		{"zero scale unchanged", 10, 0, 10},
		{"one notch at 2x", 20, 2, 120},
		{"two notches at 2x", 40, 2, 240},
		{"continuous at 2x accelerates", 7.3, 2, 12.629},
		// Boundary conditions around the notch classification: just
		// below a notch the continuous acceleration is almost at its
		// cap, an exact notch takes the full wheel step, and just
		// above it (outside wheelEpsilon) the cap applies.
		{"just below one notch", 9.9, 1, 29.502},
		{"just below one notch negative", -9.9, 1, -29.502},
		{"within epsilon of one notch at 2x", 20.005, 2, 120},
		{"outside epsilon of one notch at 2x", 20.02, 2, 60.06},
		// Measured macOS trackpad deltas (Retina, pxPerDp = 2): almost
		// none are notch multiples, so they must accelerate instead of
		// passing through at 1:1 (Issue #469 recurrence).
		{"mac trackpad gesture at 2x triples", 46, 2, 138},
		{"mac trackpad flick at 2x triples", 148, 2, 444},
		{"mac trackpad slow at 2x accelerates", 14, 2, 33.6},
		{"mac trackpad creep at 2x near 1:1", 3, 2, 3.9},
		{"mac trackpad negative at 2x triples", -42, 2, -126},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scaleScrollDelta(tt.d, tt.pxPerDp)
			if math.Abs(float64(got-tt.want)) > 1e-4 {
				t.Errorf("scaleScrollDelta(%v, %v) = %v, want %v", tt.d, tt.pxPerDp, got, tt.want)
			}
		})
	}
}

func TestScrollActionForKey(t *testing.T) {
	tests := []struct {
		name string
		key  key.Name
		mods key.Modifiers
		want scrollAction
	}{
		{"end", key.NameEnd, 0, scrollEnd},
		{"home", key.NameHome, 0, scrollHome},
		{"page down", key.NamePageDown, 0, scrollPageDown},
		{"page up", key.NamePageUp, 0, scrollPageUp},
		{"shift page down", key.NamePageDown, key.ModShift, scrollPageDown},
		{"space", key.NameSpace, 0, scrollPageDown},
		{"shift space", key.NameSpace, key.ModShift, scrollPageUp},
		{"down arrow", key.NameDownArrow, 0, scrollLineDown},
		{"up arrow", key.NameUpArrow, 0, scrollLineUp},
		{"shift down arrow", key.NameDownArrow, key.ModShift, scrollNone},
		{"shift end", key.NameEnd, key.ModShift, scrollNone},
		{"ctrl end", key.NameEnd, key.ModCtrl, scrollNone},
		{"cmd down", key.NameDownArrow, key.ModCommand, scrollNone},
		{"alt space", key.NameSpace, key.ModAlt, scrollNone},
		{"ctrl space", key.NameSpace, key.ModCtrl, scrollNone},
		{"letter", key.Name("A"), 0, scrollNone},
		{"left arrow", key.NameLeftArrow, 0, scrollNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollActionForKey(tt.key, tt.mods); got != tt.want {
				t.Errorf("scrollActionForKey(%q, %v) = %v, want %v", tt.key, tt.mods, got, tt.want)
			}
		})
	}
}

func TestScrollTarget(t *testing.T) {
	const viewH, maxScroll = 500, 2000
	tests := []struct {
		name string
		a    scrollAction
		cur  int
		want int
	}{
		{"end", scrollEnd, 100, maxScroll},
		{"home", scrollHome, 900, 0},
		{"page down", scrollPageDown, 100, 100 + 450},
		{"page up", scrollPageUp, 1000, 1000 - 450},
		{"line down", scrollLineDown, 100, 148},
		{"line up", scrollLineUp, 100, 52},
		{"page up clamps at 0", scrollPageUp, 100, 0},
		{"line up clamps at 0", scrollLineUp, 10, 0},
		{"page down clamps at max", scrollPageDown, 1900, maxScroll},
		{"line down clamps at max", scrollLineDown, 1990, maxScroll},
		{"none keeps position", scrollNone, 700, 700},
		{"out of range cur is clamped", scrollNone, 5000, maxScroll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollTarget(tt.a, tt.cur, viewH, maxScroll); got != tt.want {
				t.Errorf("scrollTarget(%v, %d) = %d, want %d", tt.a, tt.cur, got, tt.want)
			}
		})
	}
	if got := scrollTarget(scrollPageDown, 0, viewH, 0); got != 0 {
		t.Errorf("no overflow: got %d, want 0", got)
	}
}

// TestWheelOverlayPassesClicksButConsumesScroll is the regression test
// for Issue #480: the wheel handler covers the whole page area on top
// of the content, so without pass-through registration it swallows
// every Press/Release and page links can never be clicked. With
// PassOp, clicks reach the handler below, while scroll is still
// absorbed by the wheel handler first (and passes through untouched
// while a text editor has focus).
func TestWheelOverlayPassesClicksButConsumesScroll(t *testing.T) {
	var router input.Router
	var ops op.Ops
	size := image.Pt(600, 400)
	under := new(struct{}) // stands in for a link's gesture handler
	var w wheelScroll
	var pos layout.Position
	editorFocused := false
	var gotPress, gotRelease bool
	var gotScrollY float32

	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size)}
		// Content first, wheel on top, mirroring run()'s order.
		cs := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
		event.Op(gtx.Ops, under)
		cs.Pop()
		w.layout(gtx, size)
		w.poll(gtx, nil, &pos, size.X, size.Y, editorFocused)
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target:  under,
				Kinds:   pointer.Press | pointer.Release | pointer.Scroll,
				ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000},
			})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok {
				switch pe.Kind {
				case pointer.Press:
					gotPress = true
				case pointer.Release:
					gotRelease = true
				case pointer.Scroll:
					gotScrollY += pe.Scroll.Y
				}
			}
		}
		router.Frame(&ops)
	}
	at := f32.Pt(100, 100)

	frame() // Register the hit areas.
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	frame()
	if !gotPress || !gotRelease {
		t.Errorf("click did not reach the handler below the wheel overlay: press=%v release=%v", gotPress, gotRelease)
	}

	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 10)})
	frame()
	if gotScrollY != 0 {
		t.Errorf("wheel overlay did not absorb the scroll: handler below got %v", gotScrollY)
	}

	editorFocused = true
	frame() // The range-0 filter takes effect from the next frame's delivery.
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 10)})
	frame()
	if gotScrollY != 10 {
		t.Errorf("editor focused: scroll should pass through to the handler below, got %v", gotScrollY)
	}
}
