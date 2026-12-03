//go:build browser

package viewer

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func makeTestDoc(heights ...float64) *giobackend.Document {
	pages := make([]*giobackend.Page, len(heights))
	for i, h := range heights {
		pages[i] = &giobackend.Page{Width: 500, Height: h}
	}
	return &giobackend.Document{Pages: pages}
}

func TestScrollOffsetRoundTrip(t *testing.T) {
	// winW = 500 matches page.Width = 500, so k = 1.0 and each page item height is Height + pageGap (16).
	doc := makeTestDoc(1000, 800, 600)
	winW, viewH := 500, 500
	wantTotal := (1000 + pageGap) + (800 + pageGap) + (600 + pageGap)
	if got := totalContentHeight(doc, winW); got != wantTotal {
		t.Fatalf("totalContentHeight = %d, want %d", got, wantTotal)
	}

	var pos layout.Position
	for _, target := range []int{0, 250, 1015, 1016, 1500, wantTotal - viewH} {
		setScrollOffsetPx(doc, &pos, winW, viewH, target)
		if got := scrollOffsetPx(doc, pos, winW); got != target {
			t.Errorf("round-trip scrollY=%d: got %d (pos=%+v)", target, got, pos)
		}
	}

	// Clamping below 0 and beyond maxScroll.
	setScrollOffsetPx(doc, &pos, winW, viewH, -100)
	if got := scrollOffsetPx(doc, pos, winW); got != 0 {
		t.Errorf("negative scrollY clamped to %d, want 0", got)
	}
	setScrollOffsetPx(doc, &pos, winW, viewH, wantTotal+999)
	if got := scrollOffsetPx(doc, pos, winW); got != wantTotal-viewH {
		t.Errorf("overflow scrollY clamped to %d, want %d", got, wantTotal-viewH)
	}
}

func TestScrollbarThumbGeometry(t *testing.T) {
	// Not scrollable when content fits in viewport.
	if y, h := scrollbarThumb(500, 400, 500, 0, 32); y != 0 || h != 0 {
		t.Fatalf("non-scrollable thumb = (%d, %d), want (0, 0)", y, h)
	}

	// Content is 2x viewport: thumb is half the track.
	y, h := scrollbarThumb(400, 1000, 500, 0, 32)
	if y != 0 || h != 200 {
		t.Fatalf("top thumb = (%d, %d), want (0, 200)", y, h)
	}
	// Mid-scroll (scrollY = 250 out of maxScroll = 500) -> thumbY = 100.
	y, h = scrollbarThumb(400, 1000, 500, 250, 32)
	if y != 100 || h != 200 {
		t.Fatalf("mid thumb = (%d, %d), want (100, 200)", y, h)
	}
	// Bottom scroll (scrollY = 500) -> thumbY = 200.
	y, h = scrollbarThumb(400, 1000, 500, 500, 32)
	if y != 200 || h != 200 {
		t.Fatalf("bottom thumb = (%d, %d), want (200, 200)", y, h)
	}

	// Very tall page enforces minThumb.
	y, h = scrollbarThumb(400, 50000, 500, 49500, 32)
	if h != 32 || y != 400-32 {
		t.Fatalf("minThumb bottom = (%d, %d), want (%d, 32)", y, h, 400-32)
	}

	// Inverse mapping.
	if got := scrollYForThumb(100, 400, 200, 1000, 500); got != 250 {
		t.Errorf("scrollYForThumb(100) = %d, want 250", got)
	}
	if got := scrollYForThumb(-50, 400, 200, 1000, 500); got != 0 {
		t.Errorf("scrollYForThumb(-50) = %d, want 0", got)
	}
	if got := scrollYForThumb(999, 400, 200, 1000, 500); got != 500 {
		t.Errorf("scrollYForThumb(999) = %d, want 500", got)
	}
}

func TestScrollbarColorsContrast(t *testing.T) {
	lightTrack, lightThumb := scrollbarColors(color.NRGBA{R: 255, G: 255, B: 255, A: 255}, false)
	_, lightDrag := scrollbarColors(color.NRGBA{R: 255, G: 255, B: 255, A: 255}, true)
	if lightThumb.R != 0 || lightTrack.R != 0 {
		t.Errorf("light bg should use dark scrollbar, got track=%+v thumb=%+v", lightTrack, lightThumb)
	}
	if lightDrag.A <= lightThumb.A {
		t.Errorf("dragging thumb alpha (%d) should be higher than hover (%d)", lightDrag.A, lightThumb.A)
	}

	darkTrack, darkThumb := scrollbarColors(color.NRGBA{R: 20, G: 20, B: 20, A: 255}, false)
	if darkThumb.R != 0xff || darkTrack.R != 0xff {
		t.Errorf("dark bg should use light scrollbar, got track=%+v thumb=%+v", darkTrack, darkThumb)
	}
}

func TestSmartScrollbarHoverAndDrag(t *testing.T) {
	doc := makeTestDoc(2000)
	sb := new(smartScrollbar)
	var pos layout.Position
	var router input.Router
	var ops op.Ops

	fullSize := image.Pt(520, 600)
	barPx := 44
	winW := fullSize.X - 2*windowPadding
	viewH := fullSize.Y - barPx - windowPadding
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	runFrame := func(events ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(fullSize),
		}
		sb.poll(gtx, doc, &pos, winW, viewH, barPx, fullSize)
		sb.layout(gtx, doc, pos, winW, viewH, barPx, fullSize, bg)
		router.Frame(&ops)
		for _, ev := range events {
			router.Queue(ev)
		}
	}

	// Initial frame registers the hover zone; scrollbar starts hidden.
	runFrame()
	if sb.visible() {
		t.Fatal("scrollbar should be hidden initially")
	}

	// Move pointer into the right-edge hover zone (x = 516 in [504, 520], y = 100).
	runFrame(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Position: f32.Pt(516, 100),
	})
	runFrame()
	if !sb.visible() {
		t.Fatal("scrollbar should become visible when hovered")
	}

	// Move pointer back over page content (x = 100) -> scrollbar hides.
	runFrame(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Position: f32.Pt(100, 100),
	})
	runFrame()
	if sb.visible() {
		t.Fatal("scrollbar should hide when cursor leaves the scrollbar zone")
	}

	// Hover over the track first so it becomes visible and active, then press below the thumb.
	runFrame(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Position: f32.Pt(516, 450),
	})
	runFrame()
	if !sb.visible() {
		t.Fatal("scrollbar should be visible after hovering track")
	}

	runFrame(pointer.Event{
		Kind:      pointer.Press,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(516, 450),
	})
	runFrame()
	if !sb.visible() || !sb.dragging {
		t.Fatalf("expected visible & dragging after press, got visible=%v dragging=%v", sb.visible(), sb.dragging)
	}
	afterClick := scrollOffsetPx(doc, pos, winW)
	if afterClick <= 0 {
		t.Fatalf("clicking track below thumb should scroll down, got scrollY=%d", afterClick)
	}

	// Drag horizontally outside the scrollbar strip and down -> stays visible and keeps scrolling.
	// Gio's input.Router converts a Move while pressed into a Drag event.
	runFrame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(200, 560),
	})
	runFrame()
	if !sb.visible() || !sb.dragging {
		t.Fatal("scrollbar must stay visible while dragging outside the strip")
	}
	afterDrag := scrollOffsetPx(doc, pos, winW)
	if afterDrag <= afterClick {
		t.Fatalf("dragging downward should scroll further: afterDrag=%d <= afterClick=%d", afterDrag, afterClick)
	}

	// Release outside the strip -> stops dragging and hides.
	runFrame(pointer.Event{
		Kind:      pointer.Release,
		Source:    pointer.Mouse,
		PointerID: 1,
		Position:  f32.Pt(200, 560),
	})
	runFrame()
	if sb.dragging || sb.visible() {
		t.Fatalf("after release outside strip, expected hidden & not dragging; got visible=%v dragging=%v", sb.visible(), sb.dragging)
	}

	runFrame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(516, 450)})
	runFrame()
	runFrame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: f32.Pt(516, 450)})
	runFrame()
	if !sb.dragging || sb.dragID != 1 {
		t.Fatal("expected a drag with a nonzero pointer ID before cancellation")
	}

	// The router broadcasts cancellation without the original pointer ID.
	runFrame(pointer.Event{Kind: pointer.Cancel})
	runFrame()
	if sb.dragging || sb.visible() {
		t.Fatalf("after cancellation, expected hidden and idle; got visible=%v dragging=%v", sb.visible(), sb.dragging)
	}
}

func TestSmartScrollbarWheelScrollAndShortDoc(t *testing.T) {
	doc := makeTestDoc(2000)
	sb := new(smartScrollbar)
	var pos layout.Position
	var router input.Router
	var ops op.Ops

	fullSize := image.Pt(520, 600)
	barPx := 44
	winW := fullSize.X - 2*windowPadding
	viewH := fullSize.Y - barPx - windowPadding
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	runFrame := func(d *giobackend.Document, events ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(fullSize),
		}
		sb.poll(gtx, d, &pos, winW, viewH, barPx, fullSize)
		sb.layout(gtx, d, pos, winW, viewH, barPx, fullSize, bg)
		router.Frame(&ops)
		for _, ev := range events {
			router.Queue(ev)
		}
	}

	// Hover the track so it becomes visible, then scroll wheel over the track.
	runFrame(doc)
	runFrame(doc, pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Position: f32.Pt(516, 200),
	})
	runFrame(doc)
	runFrame(doc, pointer.Event{
		Kind:     pointer.Scroll,
		Source:   pointer.Mouse,
		Position: f32.Pt(516, 200),
		Scroll:   f32.Pt(0, 120),
	})
	runFrame(doc)
	if got := scrollOffsetPx(doc, pos, winW); got != 120 {
		t.Errorf("wheel scroll over scrollbar = %d, want 120", got)
	}

	// Switching to a short (non-scrollable) document hides the scrollbar.
	shortDoc := makeTestDoc(300)
	sb.hovered = true
	runFrame(shortDoc)
	if sb.visible() {
		t.Error("scrollbar should be hidden for a non-scrollable document")
	}
}

func TestSmartScrollbarDoesNotStealRightEdgeClicks(t *testing.T) {
	fullSize := image.Pt(520, 600)
	barPx := 44
	winW := fullSize.X - 2*windowPadding // 504; page content X is [8, 512]
	viewH := fullSize.Y - barPx - windowPadding
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	// Right-aligned button at the very right edge of the page content: X in [472, 512], Y in [100, 140].
	// Point (510, 120) is 2dp inside the page content AND inside the 16dp hover strip [504, 520].
	btnRect := image.Rect(fullSize.X-windowPadding-40, 100, fullSize.X-windowPadding, 140)
	clickPt := f32.Pt(float32(fullSize.X-windowPadding-2), 120) // x = 510

	runClickScenario := func(t *testing.T, doc *giobackend.Document, hoverFirst bool) (clicked bool, sbVisible bool, sbDragging bool) {
		t.Helper()
		sb := new(smartScrollbar)
		var pos layout.Position
		var btn gesture.Click
		var router input.Router
		var ops op.Ops

		step := func(events ...pointer.Event) {
			ops.Reset()
			gtx := layout.Context{
				Ops:         &ops,
				Source:      router.Source(),
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(fullSize),
			}
			for {
				ev, ok := btn.Update(gtx.Source)
				if !ok {
					break
				}
				if ev.Kind == gesture.KindClick {
					clicked = true
				}
			}
			sb.poll(gtx, doc, &pos, winW, viewH, barPx, fullSize)

			// Draw page button underneath, then scrollbar overlay on top (matching main.go order).
			cs := clip.Rect(btnRect).Push(gtx.Ops)
			btn.Add(gtx.Ops)
			cs.Pop()

			sb.layout(gtx, doc, pos, winW, viewH, barPx, fullSize, bg)
			router.Frame(&ops)
			for _, ev := range events {
				router.Queue(ev)
			}
		}

		// Initial layout frame.
		step()
		if hoverFirst {
			step(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: clickPt})
			step()
		}
		step(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 1, Position: clickPt})
		step(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: clickPt})
		step()
		return clicked, sb.visible(), sb.dragging
	}

	shortDoc := makeTestDoc(300)
	longDoc := makeTestDoc(2000)

	if clicked, _, _ := runClickScenario(t, shortDoc, false); !clicked {
		t.Fatal("baseline: click on right-aligned button in short page did not fire")
	}
	if clicked, _, dragging := runClickScenario(t, longDoc, false); !clicked || dragging {
		t.Fatalf("long page (hidden scrollbar): clicked=%v dragging=%v, want clicked=true dragging=false", clicked, dragging)
	}
	if clicked, vis, dragging := runClickScenario(t, longDoc, true); !clicked || !vis || dragging {
		t.Fatalf("long page (hovered scrollbar): clicked=%v visible=%v dragging=%v, want clicked=true visible=true dragging=false", clicked, vis, dragging)
	}
}
