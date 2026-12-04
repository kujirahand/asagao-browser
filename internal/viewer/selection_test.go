//go:build browser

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

	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

func TestTextSelectionPointerAndCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "select.html")
	if err := os.WriteFile(path, []byte(`<!doctype html><a href="#target">Text to select</a>
<p id="target">Second line</p><input value="editor value">`), 0600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(path, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	t.Cleanup(lp.parsed.Session.Close)
	st := &browserState{page: lp}
	st.rebuild()
	c := st.page.clicks[0]
	l := c.link
	scale := float32(1.5)
	top := 22
	var ops op.Ops
	var router input.Router
	links := 0
	frame := func() {
		t.Helper()
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source()}
		st.pollElements(gtx)
		st.pollSelectionKeys(gtx)
		for st.nextLinkClick(gtx, c) {
			links++
		}
		offset := op.Offset(image.Pt(13, top)).Push(&ops)
		s := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(&ops)
		r := clip.Rect{
			Min: image.Pt(int(l.X), int(l.Y)),
			Max: image.Pt(round(l.X+l.W), round(l.Y+l.H)),
		}.Push(&ops)
		c.click.Add(&ops)
		r.Pop()
		st.layoutElemAreas(gtx, 0, scale)
		s.Pop()
		offset.Pop()
		router.Frame(&ops)
	}
	mouse := func(kind pointer.Kind, x, y float64) pointer.Event {
		pe := pointer.Event{Kind: kind, Source: pointer.Mouse, PointerID: 1,
			Position: f32.Pt(13+float32(x)*scale, float32(top)+float32(y)*scale)}
		if kind != pointer.Release {
			pe.Buttons = pointer.ButtonPrimary
		}
		return pe
	}
	x0, x1, y := l.X+0.5, l.X+l.W-0.5, l.Y+l.H/2
	frame()
	router.Queue(mouse(pointer.Press, x0, y), mouse(pointer.Move, x0+1, y), mouse(pointer.Release, x0+1, y))
	frame()
	if links != 1 || st.selection.anchor != st.selection.focus {
		t.Fatalf("click with small movement: links = %d, selection = %+v", links, st.selection)
	}
	router.Queue(mouse(pointer.Press, x0, y), mouse(pointer.Move, x1, y), mouse(pointer.Release, x1, y))
	frame()
	if links != 1 || st.selection.anchor == st.selection.focus {
		t.Fatalf("link drag: links = %d, selection = %+v", links, st.selection)
	}
	// Scrolling changes the page origin, while the selected runes stay put.
	top -= 8
	frame()
	for _, mod := range []key.Modifiers{key.ModCtrl, key.ModCommand} {
		router.Queue(key.Event{Name: "C", Modifiers: mod, State: key.Press})
		frame()
		mime, copied, ok := router.WriteClipboard()
		if !ok || mime != clipboardMIME || string(copied) != "Text to select" {
			t.Errorf("copy with %v = %q (%q, %v)", mod, copied, mime, ok)
		}
	}
	p := st.page.doc.Pages[0].Controls[0]
	router.Queue(mouse(pointer.Press, p.X+3, p.Y+p.H/2), mouse(pointer.Move, x1, y), mouse(pointer.Release, x1, y))
	frame()
	if st.selection.doc != nil {
		t.Fatal("a drag starting inside the editor selected page text")
	}
	router.Queue(mouse(pointer.Press, x0, y), mouse(pointer.Move, x1, y), mouse(pointer.Release, x1, y))
	frame()
	if st.selection.anchor == st.selection.focus {
		t.Fatal("could not reselect link text")
	}
	if scripting.New().Enabled() {
		if _, _, err := lp.parsed.Session.Eval(`document.querySelector("a").textContent = "Changed by JS"`, "selection relayout"); err != nil {
			t.Fatal(err)
		}
		st.updatePage(layout.Context{Ops: &ops, Source: router.Source()})
	} else {
		st.relayout()
	}
	if st.selection.doc != nil {
		t.Fatal("selection survived relayout")
	}
}

func TestSelectionAcrossPages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pages.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
	<style>span {user-select: none} p::selection {color: red; background-color: lime}</style>
	<p>First word <span>excluded</span></p><p>Second line</p>`), 0600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(path, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	t.Cleanup(lp.parsed.Session.Close)
	page := lp.doc.Pages[0]
	lp.doc.Pages = append(lp.doc.Pages, &giobackend.Page{Width: page.Width, Height: page.Height}, page)
	st := &browserState{page: lp}
	st.rebuild()

	var router input.Router
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Source: router.Source()}
	st.pollSelectionKeys(gtx)
	router.Frame(ops)
	router.Queue(key.Event{Name: "A", State: key.Press, Modifiers: key.ModCommand})
	st.pollSelectionKeys(gtx)
	if got := st.selection.copy(); got != "First word \nSecond line\nFirst word \nSecond line" {
		t.Fatalf("selected all text = %q", got)
	}
	s := &st.selection
	s.page, s.focusPage, s.anchor, s.focus = s.focusPage, s.page, s.focus, s.anchor
	if got := s.copy(); got != "First word \nSecond line\nFirst word \nSecond line" {
		t.Fatalf("reverse selection = %q", got)
	}
	// A pointer below the viewport scrolls down and moves the focus to the
	// corresponding page, without changing the original anchor.
	const width, viewHeight = 590, 40
	pos := layout.Position{}
	setScrollOffsetPx(lp.doc, &pos, width, viewHeight, pageItemHeight(page, width)*2-viewHeight)
	before := scrollOffsetPx(lp.doc, pos, width)
	s.page, s.held, s.dragging, s.pointerAt = 0, true, true, f32.Pt(500, viewHeight+10)
	s.followPointer(gtx, &pos, width, viewHeight)
	if scrollOffsetPx(lp.doc, pos, width) <= before || s.focusPage != 2 || s.page != 0 {
		t.Fatalf("edge scroll = %+v, focus page = %d", pos, s.focusPage)
	}
}
