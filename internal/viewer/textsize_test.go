//go:build browser

package viewer

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/css"
)

func TestTextSizeSliderMapping(t *testing.T) {
	for pos, want := range map[float32]int{-1: 200, 0: 200, 0.25: 150, 0.5: 100, 0.75: 80, 1: 50, 2: 50} {
		if got := textSizeAt(pos); got != want {
			t.Errorf("textSizeAt(%v) = %d, want %d", pos, got, want)
		}
	}
	for v := textSizeMin; v <= textSizeMax; v += textSizeStep {
		if got := textSizeAt(textSizePos(v)); got != v {
			t.Errorf("%d%% round-trips to %d%%", v, got)
		}
	}
}

func TestTextSizePanel(t *testing.T) {
	p := newTextSizePanel()
	if p.zoom() != (css.TextZoom{Text: 1, Line: 1}) {
		t.Fatalf("initial zoom = %v", p.zoom())
	}
	p.open = true
	var router input.Router
	sh := text.NewShaper()
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(800, 600)), Source: router.Source()}
		p.poll(gtx)
		p.layout(gtx, sh, 80)
		router.Frame(&ops)
	}
	press := func(x, y float32) {
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
	}
	release := func(x, y float32) {
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, y)})
	}
	click := func(x, y float32) { press(x, y); release(x, y); frame() }
	frame()
	frame()

	// The panel is 400 wide at (394, 86); rows start at y=122 and 184.
	const plusX, trackL, trackR, minusX, resetX = 424, 454, 630, 660, 732
	const textY, lineY, closeY = 138, 200, 240
	check := func(step string, size, line int) {
		t.Helper()
		if p.text.percent != size || p.line.percent != line {
			t.Errorf("%s: text %d%% line %d%%, want %d%% %d%%", step, p.text.percent, p.line.percent, size, line)
		}
	}
	click(plusX, textY)
	check("[+]", 110, 100)
	click(minusX, lineY)
	check("[-] of the line row", 110, 90)
	click(resetX, textY)
	check("original size", 100, 90)
	press(trackL+2, textY)
	frame()
	check("press on the left end", 200, 90)
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(trackR, textY)})
	frame()
	check("drag to the right end", 50, 90)
	release(trackR, textY)
	frame()
	click(minusX, textY)
	check("[-] at the minimum", 50, 90)

	click(500, 95)
	if !p.open {
		t.Error("a click inside the panel closed it")
	}
	click(100, 400)
	if p.open {
		t.Error("a click outside did not close the panel")
	}
	p.open = true
	frame()
	click(resetX, closeY)
	if p.open {
		t.Error("the close button did not close the panel")
	}
	check("after closing", 50, 90)
}
