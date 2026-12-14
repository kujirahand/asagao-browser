//go:build browser

package runcmd

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

const (
	// visiblePageGap is the vertical gap between pages in px, the
	// same value the viewer uses.
	visiblePageGap = 16
	// visibleRefresh is how often the window re-lays out the tab.
	visibleRefresh = 500 * time.Millisecond
	// visibleLineStep is the scroll distance of an arrow key in px.
	visibleLineStep = 40
)

// runVisible runs the script on its own goroutine and shows tab in an
// observation-only window on the main goroutine (Issue #305). When the
// script ends the window closes and the script's exit code is
// returned; when the user closes the window first the exit code is 1.
//
// Like the viewer, the window goroutine ends the process: app.Main
// does not return on every platform. cleanup is therefore run before
// exiting, so the temporary profile does not outlive the run.
func runVisible(runScript func() int, tab *browser.Tab, stderr io.Writer, cleanup func()) int {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("asagao run -visible"), app.Size(unit.Dp(900), unit.Dp(700)))
		code, finished := runWindow(w, runScript, tab)
		if finished {
			cleanup()
		} else {
			// The user closed the window while the script was
			// still running: cleanup can block on the busy tab, so
			// bound it. The process exits right after; a profile
			// directory that could not be removed in time is the
			// accepted cost of the forced exit.
			done := make(chan struct{})
			go func() {
				cleanup()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
		os.Exit(code)
	}()
	app.Main()
	return 1
}

// runWindow drives the window event loop and returns the exit code
// and whether the script had finished (false means the user closed
// the window first and the script is still running).
func runWindow(w *app.Window, runScript func() int, tab *browser.Tab) (int, bool) {
	done := make(chan int, 1)
	go func() {
		done <- runScript()
		w.Perform(system.ActionClose)
	}()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tick := time.NewTicker(visibleRefresh)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				w.Invalidate()
			}
		}
	}()

	renderer := giobackend.NewRenderer()
	var (
		ops        op.Ops
		tag        = new(int)
		scrollY    int
		title      string
		focused    bool
		cachedDoc  *giobackend.Document
		cachedOK   bool
		cachedGen  uint64
		cachedTime time.Time
	)
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			select {
			case code := <-done:
				return code, true
			default:
				return 1, false
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			viewport := gtx.Constraints.Max

			// Re-laying out on every frame event is wasteful
			// during scrolls and resizes: reuse the last layout
			// until the refresh interval passes or the tab
			// navigates (its generation changes).
			doc, ok := cachedDoc, cachedOK
			if gen := tab.Gen(); !ok || gen != cachedGen || time.Since(cachedTime) >= visibleRefresh {
				doc, ok = tab.LayoutForDisplay(renderer)
				cachedDoc, cachedOK, cachedGen, cachedTime = doc, ok, gen, time.Now()
			}
			total := 0
			if ok {
				total = visibleTotalHeight(doc, viewport.X)
			}
			maxScroll := max(total-viewport.Y, 0)

			if !focused {
				gtx.Execute(key.FocusCmd{Tag: tag})
				focused = true
			}
			scrollY += visibleScrollDelta(gtx, tag)
			scrollY = visibleKeyScroll(gtx, tag, viewport.Y, scrollY, maxScroll)
			scrollY = min(max(scrollY, 0), maxScroll)

			// Background first, then the pages.
			bg := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
			if ok {
				bg = doc.Background
			}
			paint.FillShape(gtx.Ops, bg, clip.Rect{Max: viewport}.Op())
			area := clip.Rect{Max: viewport}.Push(gtx.Ops)
			event.Op(gtx.Ops, tag)
			area.Pop()
			if ok {
				drawVisiblePages(gtx.Ops, doc, viewport, scrollY)
			}

			if t := visibleTitle(tab); t != title {
				title = t
				w.Option(app.Title(title))
			}
			e.Frame(gtx.Ops)
		}
	}
}

// visibleTitle is the window title for the tab's current page.
func visibleTitle(tab *browser.Tab) string {
	loc := tab.Location()
	if loc == "" {
		return "asagao run -visible"
	}
	if t := tab.Title(); t != "" {
		return fmt.Sprintf("%s — %s", t, loc)
	}
	return loc
}

// visibleTotalHeight is the height in px of all pages scaled to the
// viewport width, including the gaps between them.
func visibleTotalHeight(doc *giobackend.Document, width int) int {
	total := 0
	for i, page := range doc.Pages {
		k := float32(width) / float32(page.Width)
		total += int(page.Height * float64(k))
		if i > 0 {
			total += visiblePageGap
		}
	}
	return total
}

// visibleScrollDelta returns the scroll distance in px the wheel
// requested since the last frame.
func visibleScrollDelta(gtx layout.Context, tag event.Tag) int {
	delta := 0
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  tag,
			Kinds:   pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6},
		})
		if !ok {
			return delta
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Scroll {
			delta += int(math.Round(float64(pe.Scroll.Y)))
		}
	}
}

// visibleKeyScroll applies the scroll keys (arrows, PageUp/PageDown,
// Home/End) pressed since the last frame to scrollY and returns the
// new position, unclamped.
func visibleKeyScroll(gtx layout.Context, tag event.Tag, viewH, scrollY, maxScroll int) int {
	for _, name := range []key.Name{
		key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
	} {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: tag, Name: name})
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			switch ke.Name {
			case key.NameUpArrow:
				scrollY -= visibleLineStep
			case key.NameDownArrow:
				scrollY += visibleLineStep
			case key.NamePageUp:
				scrollY -= viewH * 9 / 10
			case key.NamePageDown:
				scrollY += viewH * 9 / 10
			case key.NameHome:
				scrollY = 0
			case key.NameEnd:
				scrollY = maxScroll
			}
		}
	}
	return scrollY
}

// drawVisiblePages paints the pages stacked vertically, scaled to the
// viewport width and scrolled by scrollY px. It is a simplified
// internal/viewer drawVisiblePages: no selection, no controls.
func drawVisiblePages(ops *op.Ops, doc *giobackend.Document, viewport image.Point, scrollY int) {
	if viewport.X <= 0 || viewport.Y <= 0 {
		return
	}
	defer clip.Rect{Max: viewport}.Push(ops).Pop()
	originY := -scrollY
	for _, page := range doc.Pages {
		k := float32(viewport.X) / float32(page.Width)
		pageH := int(page.Height * float64(k))
		if originY+pageH >= 0 && originY < viewport.Y {
			offset := op.Offset(image.Pt(0, originY)).Push(ops)
			scale := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(k, k))).Push(ops)
			minY := float64(-originY) / float64(k)
			maxY := float64(-originY+viewport.Y) / float64(k)
			page.DrawPinned(ops, minY, maxY-minY, true)
			page.DrawScaled(ops, minY, maxY, float64(k))
			page.DrawPinned(ops, minY, maxY-minY, false)
			scale.Pop()
			offset.Pop()
		}
		originY += pageH + visiblePageGap
	}
}
