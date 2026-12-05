//go:build browser

package viewer

import (
	"image"
	"io"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

type textSelection struct {
	doc             *giobackend.Document
	anchor, focus   giobackend.TextPosition
	page, focusPage int
	pointerAt       f32.Point // pixels relative to the page viewport
	id              pointer.ID
	start           f32.Point // pixels relative to the page at press time
	held, dragging  bool
}

type selectionClick struct {
	page, count int
	at          f32.Point
	time        time.Duration
}

type selectionRelease struct {
	page int
	at   image.Point // matches gesture.Click's rounded page coordinates
}

func (st *browserState) startTextSelection(a *elemArea, pe pointer.Event) {
	page := st.page.doc.Pages[a.page]
	x, y := float64(pe.Position.X), float64(pe.Position.Y)
	for _, c := range page.Controls {
		if c.W > 0 && c.H > 0 && x >= c.X && x < c.X+c.W && y >= c.Y && y < c.Y+c.H {
			return
		}
	}
	model := page.SelectableText()
	if pos, ok := model.Hit(x, y, false); ok {
		st.selection = textSelection{
			doc: st.page.doc, anchor: pos, focus: pos, page: a.page, focusPage: a.page, id: pe.PointerID,
			start: pe.Position.Mul(a.scale), held: true,
		}
	}
}

// extendTextSelection returns true once the press has become a drag,
// even if the pointer ends up back at the anchor.
func (st *browserState) extendTextSelection(gtx layout.Context, a *elemArea, pe pointer.Event) bool {
	s := &st.selection
	if !s.held || s.page != a.page || s.id != pe.PointerID {
		return false
	}
	if !s.dragging {
		delta := pe.Position.Mul(a.scale).Sub(s.start)
		slop := float32(gtx.Dp(unit.Dp(4)))
		if delta.X*delta.X+delta.Y*delta.Y < slop*slop {
			return false
		}
		s.dragging = true
		if pe.Kind == pointer.Drag {
			gtx.Execute(pointer.GrabCmd{Tag: &a.tag, ID: pe.PointerID})
		}
		gtx.Execute(key.FocusCmd{})
	}
	s.pointerAt = pe.Position.Mul(a.scale).Add(f32.Pt(0, float32(a.origin)))
	s.focus, _ = s.doc.Pages[a.page].SelectableText().Hit(float64(pe.Position.X), float64(pe.Position.Y), true)
	s.focusPage = a.page
	st.selectionClick = selectionClick{}
	if pe.Kind == pointer.Release {
		// A release can reach the link alongside this area if the grab
		// was deferred or the movement was first seen on release.
		st.selectionReleases = append(st.selectionReleases, selectionRelease{page: a.page, at: pe.Position.Round()})
	}
	return true
}

func (st *browserState) nextLinkClick(gtx layout.Context, c *linkClick) bool {
	for {
		ev, ok := c.click.Update(gtx.Source)
		if !ok {
			return false
		}
		if ev.Kind != gesture.KindClick {
			continue
		}
		if ev.Source == pointer.Mouse {
			release := selectionRelease{page: c.page, at: ev.Position}
			if slices.Contains(st.selectionReleases, release) {
				continue
			}
		}
		c.mods = ev.Modifiers
		return true
	}
}

func (st *browserState) pollSelectionKeys(gtx layout.Context) {
	if st.editorFocused(gtx) {
		return
	}
	for _, mod := range []key.Modifiers{key.ModCtrl, key.ModCommand} {
		for {
			ev, ok := gtx.Event(key.Filter{Name: "A", Required: mod})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				st.selectAll()
			}
		}
		if !st.selection.hasRange() {
			continue
		}
		for {
			ev, ok := gtx.Event(key.Filter{Name: "C", Required: mod})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				value := st.selection.copy()
				if value != "" {
					gtx.Execute(clipboard.WriteCmd{Type: clipboardMIME, Data: io.NopCloser(strings.NewReader(value))})
				}
			}
		}
	}
}

func (s textSelection) draw(ops *op.Ops, page int, minY, maxY float64) {
	first, last, ok := s.pageRange(page)
	if !ok {
		return
	}
	s.doc.Pages[page].DrawSelection(ops, first, last, minY, maxY)
}

func (st *browserState) finishSelectionClick(gtx layout.Context, a *elemArea, pe pointer.Event) bool {
	s := &st.selection
	if !s.held || s.page != a.page || s.id != pe.PointerID {
		st.selectionClick = selectionClick{}
		return false
	}
	at := pe.Position.Mul(a.scale)
	prev := st.selectionClick
	delta := at.Sub(prev.at)
	slop := float32(gtx.Dp(unit.Dp(4)))
	count := 1
	if prev.count > 0 && prev.page == a.page && pe.Time >= prev.time &&
		pe.Time-prev.time <= 300*time.Millisecond && delta.X*delta.X+delta.Y*delta.Y <= slop*slop {
		count = prev.count%3 + 1
	}
	st.selectionClick = selectionClick{page: a.page, count: count, at: at, time: pe.Time}
	if count == 1 {
		return false
	}
	model := s.doc.Pages[a.page].SelectableText()
	s.anchor, s.focus = model.ClickRange(s.anchor, float64(pe.Position.X), count == 3)
	gtx.Execute(key.FocusCmd{})
	st.selectionReleases = append(st.selectionReleases, selectionRelease{page: a.page, at: pe.Position.Round()})
	return true
}

func (st *browserState) selectAll() {
	doc := st.page.doc
	if doc == nil {
		return
	}
	var s textSelection
	for i, page := range doc.Pages {
		a, b, ok := page.SelectableText().Bounds()
		if !ok {
			continue
		}
		if s.doc == nil {
			s.doc, s.page, s.anchor = doc, i, a
		}
		s.focusPage, s.focus = i, b
	}
	st.selection = s
}

func (s textSelection) hasRange() bool {
	return s.doc != nil && (s.page != s.focusPage || s.anchor != s.focus)
}

func (s textSelection) pageRange(page int) (giobackend.TextPosition, giobackend.TextPosition, bool) {
	if !s.hasRange() || page < min(s.page, s.focusPage) || page > max(s.page, s.focusPage) {
		return giobackend.TextPosition{}, giobackend.TextPosition{}, false
	}
	first, last, ok := s.doc.Pages[page].SelectableText().Bounds()
	if s.page == s.focusPage {
		return s.anchor, s.focus, ok
	}
	a, b, from, to := s.anchor, s.focus, s.page, s.focusPage
	if from > to {
		a, b, from, to = b, a, to, from
	}
	if page == from {
		first = a
	}
	if page == to {
		last = b
	}
	return first, last, ok
}

func (s textSelection) copy() string {
	var parts []string
	for i := min(s.page, s.focusPage); i <= max(s.page, s.focusPage); i++ {
		if a, b, ok := s.pageRange(i); ok {
			if value := s.doc.Pages[i].SelectableText().Copy(a, b); value != "" {
				parts = append(parts, value)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func (s *textSelection) followPointer(gtx layout.Context, pos *layout.Position, width, height int) {
	if !s.dragging || width <= 0 || height <= 0 {
		return
	}
	y := int(s.pointerAt.Y)
	scroll := scrollOffsetPx(s.doc, *pos, width)
	if s.held {
		edge := min(gtx.Dp(unit.Dp(24)), height/2)
		step := gtx.Dp(unit.Dp(18))
		delta := min(0, y-edge) + max(0, y-(height-edge))
		if delta != 0 {
			setScrollOffsetPx(s.doc, pos, width, height, scroll+max(-step, min(step, delta)))
			if newScroll := scrollOffsetPx(s.doc, *pos, width); newScroll != scroll {
				scroll = newScroll
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second / 60)})
			}
		}
	}
	y = scroll + max(0, min(height-1, y))
	for i, p := range s.doc.Pages {
		h := pageItemHeight(p, width)
		if y < h || i == len(s.doc.Pages)-1 {
			k := float64(width) / p.Width
			if focus, ok := p.SelectableText().Hit(float64(s.pointerAt.X)/k, float64(y)/k, true); ok {
				s.focusPage, s.focus = i, focus
			}
			break
		}
		y -= h
	}
	if !s.held {
		s.dragging = false
	}
}

// Keep the grabbed page area alive while scrolling has moved it out of the list.
func (st *browserState) keepSelectionTarget(gtx layout.Context, pos layout.Position, width int) {
	s := st.selection
	if !s.held || !s.dragging || width <= 0 || (s.page >= pos.First && s.page < pos.First+pos.Count) {
		return
	}
	a := st.elemAreas[s.page]
	a.origin = -scrollOffsetPx(s.doc, pos, width)
	for _, p := range s.doc.Pages[:s.page] {
		a.origin += pageItemHeight(p, width)
	}
	offset := op.Offset(image.Pt(0, a.origin)).Push(gtx.Ops)
	scale := float32(width) / float32(s.doc.Pages[s.page].Width)
	transform := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops)
	hidden := clip.Rect{}.Push(gtx.Ops)
	st.layoutElemAreas(gtx, s.page, scale)
	hidden.Pop()
	transform.Pop()
	offset.Pop()
}
