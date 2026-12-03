//go:build browser

package viewer

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/kujirahand/html2pdf-go/internal/giobackend"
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
	winW := 500
	viewH := fullSize.Y - barPx - 8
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

	// Initial frame registers the hit area; scrollbar starts hidden.
	runFrame()
	if sb.visible() {
		t.Fatal("scrollbar should be hidden initially")
	}

	// Move pointer into the right-edge hit zone (x = 515 in [504, 520], y = 100).
	runFrame(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Position: f32.Pt(515, 100),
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

	// Press on the track below the thumb -> jumps scroll position immediately.
	runFrame(pointer.Event{
		Kind:      pointer.Press,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(515, 450),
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
}

func TestSmartScrollbarWheelScrollAndShortDoc(t *testing.T) {
	doc := makeTestDoc(2000)
	sb := new(smartScrollbar)
	var pos layout.Position
	var router input.Router
	var ops op.Ops

	fullSize := image.Pt(520, 600)
	barPx := 44
	winW := 500
	viewH := fullSize.Y - barPx - 8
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

	// Register hit area, then scroll wheel while hovering the scrollbar strip.
	runFrame(doc)
	runFrame(doc, pointer.Event{
		Kind:     pointer.Scroll,
		Source:   pointer.Mouse,
		Position: f32.Pt(515, 200),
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
