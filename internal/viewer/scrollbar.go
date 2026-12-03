//go:build browser

package viewer

import (
	"image"
	"image/color"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

const (
	// scrollbarHitWidth is the width of the right-edge hover-detection strip in dp.
	// It uses pointer.PassOp so it never steals clicks from right-aligned page content.
	scrollbarHitWidth = 16
	// scrollbarTrackWidth is the width of the visible, clickable scrollbar track in dp.
	// It matches windowPadding (8dp) so the clickable track sits in the right window
	// margin and does not overlap page content.
	scrollbarTrackWidth = windowPadding
	// scrollbarThumbWidth is the width of the draggable thumb in dp.
	scrollbarThumbWidth = 6
	// scrollbarTrackPad is the vertical inset from the toolbar and bottom window edge in dp.
	scrollbarTrackPad = 2
	// scrollbarThumbMinLen is the minimum height of the thumb in dp.
	scrollbarThumbMinLen = 32
)

// smartScrollbar implements a vertical overlay scrollbar that stays hidden
// until the pointer hovers over the right-edge hover strip or drags the thumb.
// Hover detection (hoverTag, pass-through) is separated from click/drag
// handling (dragTag, active only over the visible track) so right-aligned page
// links and buttons remain clickable.
type smartScrollbar struct {
	hoverTag   int // event tag for the pass-through hover zone
	dragTag    int // event tag for the visible clickable/draggable track
	hovered    bool
	dragging   bool
	dragID     pointer.ID
	grabOffset float64 // Y offset from the top of the thumb when drag began (px)
}

// pageItemHeight returns the vertical height (px) occupied by one page item in
// the viewer's vertical list, matching list.Layout in main.go.
func pageItemHeight(page *giobackend.Page, winW int) int {
	if page == nil || page.Width <= 0 || winW <= 0 {
		return pageGap
	}
	k := float32(winW) / float32(page.Width)
	return int(page.Height*float64(k)) + pageGap
}

// totalContentHeight returns the sum of all page item heights (px) at winW.
func totalContentHeight(doc *giobackend.Document, winW int) int {
	if doc == nil || winW <= 0 {
		return 0
	}
	total := 0
	for _, p := range doc.Pages {
		total += pageItemHeight(p, winW)
	}
	return total
}

// scrollOffsetPx converts a Gio list.Position into an absolute scroll offset
// in pixels from the top of the document.
func scrollOffsetPx(doc *giobackend.Document, pos layout.Position, winW int) int {
	if doc == nil || len(doc.Pages) == 0 {
		return 0
	}
	y := pos.Offset
	first := pos.First
	if first < 0 {
		first = 0
	}
	if first > len(doc.Pages) {
		first = len(doc.Pages)
	}
	for i := 0; i < first; i++ {
		y += pageItemHeight(doc.Pages[i], winW)
	}
	if y < 0 {
		return 0
	}
	return y
}

// setScrollOffsetPx updates pos so that the document is scrolled to scrollY px
// (clamped to [0, totalH-viewH]).
func setScrollOffsetPx(doc *giobackend.Document, pos *layout.Position, winW, viewH, scrollY int) {
	if doc == nil || len(doc.Pages) == 0 || winW <= 0 || viewH <= 0 {
		pos.First = 0
		pos.Offset = 0
		return
	}
	totalH := totalContentHeight(doc, winW)
	maxScroll := totalH - viewH
	if maxScroll <= 0 {
		pos.First = 0
		pos.Offset = 0
		return
	}
	if scrollY < 0 {
		scrollY = 0
	} else if scrollY > maxScroll {
		scrollY = maxScroll
	}
	cum := 0
	for i, p := range doc.Pages {
		h := pageItemHeight(p, winW)
		if scrollY < cum+h || i == len(doc.Pages)-1 {
			pos.First = i
			pos.Offset = scrollY - cum
			return
		}
		cum += h
	}
}

// scrollbarThumb computes the thumb's vertical offset and height (in px)
// within a track of length trackLen. Returns (0, 0) when the content does not
// overflow the viewport.
func scrollbarThumb(trackLen, totalH, viewH, scrollY, minThumb int) (thumbY, thumbH int) {
	if trackLen <= 0 || viewH <= 0 || totalH <= viewH {
		return 0, 0
	}
	maxScroll := totalH - viewH
	if scrollY < 0 {
		scrollY = 0
	} else if scrollY > maxScroll {
		scrollY = maxScroll
	}
	thumbH = int(math.Round(float64(trackLen) * float64(viewH) / float64(totalH)))
	if thumbH < minThumb {
		thumbH = minThumb
	}
	if thumbH > trackLen {
		thumbH = trackLen
	}
	travel := trackLen - thumbH
	if travel > 0 {
		thumbY = int(math.Round(float64(travel) * float64(scrollY) / float64(maxScroll)))
	}
	return thumbY, thumbH
}

// scrollYForThumb converts a thumb top offset (px within trackLen) back to a
// document scroll offset in [0, totalH-viewH].
func scrollYForThumb(thumbY, trackLen, thumbH, totalH, viewH int) int {
	maxScroll := totalH - viewH
	travel := trackLen - thumbH
	if maxScroll <= 0 || travel <= 0 {
		return 0
	}
	if thumbY < 0 {
		thumbY = 0
	} else if thumbY > travel {
		thumbY = travel
	}
	return int(math.Round(float64(thumbY) * float64(maxScroll) / float64(travel)))
}

// scrollbarColors chooses translucent track and thumb colors with good
// contrast against the page background.
func scrollbarColors(bg color.NRGBA, dragging bool) (track, thumb color.NRGBA) {
	luma := 0.299*float64(bg.R) + 0.587*float64(bg.G) + 0.114*float64(bg.B)
	if luma < 128 {
		track = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x18}
		if dragging {
			thumb = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xb0}
		} else {
			thumb = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x78}
		}
		return track, thumb
	}
	track = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x14}
	if dragging {
		thumb = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x99}
	} else {
		thumb = color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x66}
	}
	return track, thumb
}

// visible reports whether the scrollbar should currently be drawn.
func (sb *smartScrollbar) visible() bool {
	return sb.hovered || sb.dragging
}

// resetDrag clears any active drag state (for example on page navigation).
func (sb *smartScrollbar) resetDrag() {
	sb.dragging = false
}

// poll processes pointer events for the scrollbar before list.Layout so any
// drag, track click, or wheel scroll over the scrollbar takes effect on the
// same frame.
func (sb *smartScrollbar) poll(gtx layout.Context, doc *giobackend.Document, pos *layout.Position, winW, viewH, barPx int, fullSize image.Point) {
	pad := gtx.Dp(unit.Dp(scrollbarTrackPad))
	hitW := gtx.Dp(unit.Dp(scrollbarHitWidth))
	trackW := gtx.Dp(unit.Dp(scrollbarTrackWidth))
	trackLen := fullSize.Y - barPx - 2*pad
	totalH := totalContentHeight(doc, winW)
	if totalH <= viewH || viewH <= 0 || trackLen <= 0 {
		sb.hovered = false
		sb.dragging = false
		return
	}

	// 1. Poll the pass-through hover zone.
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &sb.hoverTag,
			Kinds:  pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Enter, pointer.Move:
			sb.hovered = true
		case pointer.Leave, pointer.Cancel:
			sb.hovered = false
		}
	}

	// 2. Poll the visible clickable/draggable track.
	minThumb := gtx.Dp(unit.Dp(scrollbarThumbMinLen))
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &sb.dragTag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6},
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			if pe.Source == pointer.Mouse && !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			if sb.dragging {
				continue
			}
			sb.hovered = true
			sb.dragging = true
			sb.dragID = pe.PointerID
			gtx.Execute(pointer.GrabCmd{Tag: &sb.dragTag, ID: pe.PointerID})
			scrollY := scrollOffsetPx(doc, *pos, winW)
			thumbY, thumbH := scrollbarThumb(trackLen, totalH, viewH, scrollY, minThumb)
			y := float64(pe.Position.Y)
			if y >= float64(thumbY) && y <= float64(thumbY+thumbH) {
				sb.grabOffset = y - float64(thumbY)
			} else {
				// Clicking on the track jumps the thumb center to the click
				// position and lets the user keep dragging seamlessly.
				sb.grabOffset = float64(thumbH) / 2
				newThumbY := int(math.Round(y - sb.grabOffset))
				newScrollY := scrollYForThumb(newThumbY, trackLen, thumbH, totalH, viewH)
				setScrollOffsetPx(doc, pos, winW, viewH, newScrollY)
			}
		case pointer.Drag:
			if !sb.dragging || pe.PointerID != sb.dragID {
				continue
			}
			scrollY := scrollOffsetPx(doc, *pos, winW)
			_, thumbH := scrollbarThumb(trackLen, totalH, viewH, scrollY, minThumb)
			newThumbY := int(math.Round(float64(pe.Position.Y) - sb.grabOffset))
			newScrollY := scrollYForThumb(newThumbY, trackLen, thumbH, totalH, viewH)
			setScrollOffsetPx(doc, pos, winW, viewH, newScrollY)
		case pointer.Release:
			if !sb.dragging || pe.PointerID != sb.dragID {
				continue
			}
			sb.dragging = false
			// Position is relative to trackX = fullSize.X - trackW; the hover
			// strip extends (hitW - trackW) pixels to the left of trackX.
			minHoverX := -float32(max(hitW-trackW, 0))
			if pe.Position.X < minHoverX || pe.Position.X > float32(trackW) ||
				pe.Position.Y < 0 || pe.Position.Y > float32(trackLen) {
				sb.hovered = false
			}
		case pointer.Cancel:
			// Gio emits cancellation without the original pointer ID.
			sb.resetDrag()
			sb.hovered = false
		case pointer.Scroll:
			if pe.Scroll.Y != 0 {
				curY := scrollOffsetPx(doc, *pos, winW)
				newY := curY + int(math.Round(float64(pe.Scroll.Y)))
				setScrollOffsetPx(doc, pos, winW, viewH, newY)
			}
		}
	}
}

// layout registers the pass-through right-edge hover strip and, when visible,
// draws the scrollbar and registers click/drag handling only over the drawn track.
func (sb *smartScrollbar) layout(gtx layout.Context, doc *giobackend.Document, pos layout.Position, winW, viewH, barPx int, fullSize image.Point, bg color.NRGBA) {
	pad := gtx.Dp(unit.Dp(scrollbarTrackPad))
	trackLen := fullSize.Y - barPx - 2*pad
	totalH := totalContentHeight(doc, winW)
	if totalH <= viewH || viewH <= 0 || trackLen <= 0 || fullSize.X <= 0 {
		return
	}
	hitW := min(gtx.Dp(unit.Dp(scrollbarHitWidth)), fullSize.X)
	trackW := min(gtx.Dp(unit.Dp(scrollbarTrackWidth)), fullSize.X)
	trackTop := barPx + pad

	// When visible, draw the track/thumb and accept clicks/drags only on the
	// drawn track (which sits inside the right window padding).
	if sb.visible() {
		minThumb := gtx.Dp(unit.Dp(scrollbarThumbMinLen))
		scrollY := scrollOffsetPx(doc, pos, winW)
		thumbY, thumbH := scrollbarThumb(trackLen, totalH, viewH, scrollY, minThumb)
		if thumbH > 0 {
			trackX := fullSize.X - trackW
			off := op.Offset(image.Pt(trackX, trackTop)).Push(gtx.Ops)

			trackRect := image.Rect(0, 0, trackW, trackLen)
			cs := clip.Rect(trackRect).Push(gtx.Ops)
			event.Op(gtx.Ops, &sb.dragTag)
			pointer.CursorDefault.Add(gtx.Ops)
			cs.Pop()

			thumbW := min(gtx.Dp(unit.Dp(scrollbarThumbWidth)), trackW)
			thumbX := (trackW - thumbW) / 2
			trackCol, thumbCol := scrollbarColors(bg, sb.dragging)
			paint.FillShape(gtx.Ops, trackCol, clip.UniformRRect(trackRect, trackW/2).Op(gtx.Ops))
			thumbRect := image.Rect(thumbX, thumbY, thumbX+thumbW, thumbY+thumbH)
			paint.FillShape(gtx.Ops, thumbCol, clip.UniformRRect(thumbRect, thumbW/2).Op(gtx.Ops))

			off.Pop()
		}
	}

	// Register the pass-through hover zone on top so hover stays continuous
	// across both the page-edge margin and the track, while clicks/scrolls
	// outside the drawn track always pass through to the page underneath.
	hitX := fullSize.X - hitW
	off := op.Offset(image.Pt(hitX, trackTop)).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	cs := clip.Rect(image.Rect(0, 0, hitW, trackLen)).Push(gtx.Ops)
	event.Op(gtx.Ops, &sb.hoverTag)
	cs.Pop()
	pass.Pop()
	off.Pop()
}
