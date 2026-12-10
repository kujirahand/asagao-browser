package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// floatBox is the margin box of a floated element in flow coordinates.
type floatBox struct {
	left             bool
	x0, x1, top, bot float64
}

// isFloated reports whether n is laid out as a float. Replaced controls and
// frames keep their inline behavior.
func isFloated(n *dom.Node, st *css.Style) bool {
	if st.Float != "left" && st.Float != "right" {
		return false
	}
	switch n.Tag {
	case "input", "select", "textarea", "button", "progress", "meter", "iframe", "br":
		return false
	}
	return st.Display != "none"
}

// floatEdges returns the left and right limits of the line band [top, bot)
// inside the container [x0, x1] once the floats overlapping it are removed.
func (l *layouter) floatEdges(top, bot, x0, x1 float64) (lx, rx float64) {
	lx, rx = x0, x1
	for _, f := range l.floats {
		if f.top < bot && f.bot > top {
			if f.left {
				lx = max(lx, f.x1)
			} else {
				rx = min(rx, f.x0)
			}
		}
	}
	return lx, max(rx, lx)
}

// nextFloatBottom returns the smallest bottom, below top, of a float that
// overlaps the band [top, bot), or top when there is none.
func (l *layouter) nextFloatBottom(top, bot float64) float64 {
	next := top
	for _, f := range l.floats {
		if f.top < bot && f.bot > top && (next == top || f.bot < next) {
			next = f.bot
		}
	}
	return next
}

// floatsBottom returns the lowest bottom of any float.
func (l *layouter) floatsBottom() float64 {
	var b float64
	for _, f := range l.floats {
		b = max(b, f.bot)
	}
	return b
}

// clearFloats moves y below the floats that st's clear property names.
func (l *layouter) clearFloats(st *css.Style, y float64) float64 {
	if st.Clear == "" || st.Clear == "none" {
		return y
	}
	for _, f := range l.floats {
		if st.Clear == "both" || (st.Clear == "left") == f.left {
			y = max(y, f.bot)
		}
	}
	return y
}

// clearBlock moves y below the floats that st's clear property names and
// resets sibling margin collapsing when clearance actually advances y.
func (l *layouter) clearBlock(st *css.Style, y float64) float64 {
	if ny := l.clearFloats(st, y); ny > y {
		l.lastMB = 0
		return ny
	}
	return y
}

// placeInlineFloats places the floated descendants of an inline run member
// (for example an <img> inside a link) before the run's lines are broken.
func (l *layouter) placeInlineFloats(n *dom.Node, x, y, cw float64) {
	l.placeInlineFloatsHref(n, x, y, cw, "", nil)
}

func (l *layouter) placeInlineFloatsHref(n *dom.Node, x, y, cw float64, href string, linkNode *dom.Node) {
	if n.IsText() {
		return
	}
	if n.Tag == "a" {
		href = n.Attr["href"]
		linkNode = n
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			continue
		}
		cs := l.styles.Style(c)
		switch {
		case cs.Display == "none":
		case isFloated(c, cs):
			l.placeFloatHref(c, cs, x, y, cw, href, linkNode)
		case !isBlockLevel(cs.Display):
			l.placeInlineFloatsHref(c, x, y, cw, href, linkNode)
		}
	}
}

// placeFloat lays out the floated element n at the top of the line band at
// y, against the left or right edge of the container [x, x+cw], below any
// floats that leave it no room, and records it so later lines avoid it.
// The float is its own block formatting context: it has no floats inside
// from outside, and its units are one unbreakable unit.
func (l *layouter) placeFloat(n *dom.Node, st *css.Style, x, y, cw float64) {
	l.placeFloatHref(n, st, x, y, cw, "", nil)
}

func (l *layouter) placeFloatHref(n *dom.Node, st *css.Style, x, y, cw float64, href string, linkNode *dom.Node) {
	l.step()
	if l.err != nil {
		return
	}
	ownLink := n.Tag == "a" && n.Attr["href"] != ""
	if ownLink {
		href = n.Attr["href"]
		linkNode = n
	}
	fs := st.FontSize.Value
	bm := l.boxMetrics(st, cw)
	margins := bm.m[css.Left] + bm.m[css.Right]
	var contentW float64
	var outerW float64
	var img *imgBox
	resolved := *st
	// The width below is a resolved content-box width.
	resolved.BorderBox, resolved.MinWidth, resolved.MaxWidth = false, nil, nil
	for i := 0; i < 4; i++ {
		resolved.Margin[i] = css.Length{Value: bm.m[i], Unit: css.UnitPT}
		resolved.Padding[i] = css.Length{Value: bm.p[i], Unit: css.UnitPT}
	}
	switch {
	case n.Tag == "img" || n.Tag == "canvas" || n.Tag == "svg":
		img = l.nodeImageBox(st, n, n.Attr["src"], cw)
		if img == nil {
			return
		}
		contentW = max(img.w, 0)
		outerW = contentW + margins
	case st.Display == "table":
		if st.Width != nil {
			tw := max(st.Width.ResolveVP(l.vp, fs, css.RootFontSize, cw), bm.hExtra())
			w := css.Length{Value: tw, Unit: css.UnitPT}
			resolved.Width = &w
			outerW = tw + margins
		} else {
			avail := max(cw-margins-bm.hExtra(), 0)
			mn, mx := l.contentWidthsB(n, st, avail, true)
			contentW = max(min(max(mn, min(mx, avail)), avail), 0)
			outerW = contentW + bm.hExtra() + margins
		}
	case st.Width != nil:
		contentW, _ = l.cssWidth(st, bm, cw)
		w := css.Length{Value: contentW, Unit: css.UnitPT}
		resolved.Width = &w
		outerW = contentW + bm.hExtra() + margins
	default:
		avail := max(cw-margins-bm.hExtra(), 0)
		mn, mx := l.contentWidthsB(n, st, avail, true)
		contentW = l.clampWidth(st, max(min(max(mn, min(mx, avail)), avail), 0), bm, cw)
		w := css.Length{Value: contentW, Unit: css.UnitPT}
		resolved.Width = &w
		outerW = contentW + bm.hExtra() + margins
	}

	saved, savedMB := l.floats, l.lastMB
	run := func(fx, fy float64) float64 {
		l.floats, l.lastMB = nil, 0
		l.noUnits++
		defer func() { l.noUnits--; l.floats, l.lastMB = saved, savedMB }()
		if img != nil {
			ix, iy := fx+bm.m[css.Left], fy+bm.m[css.Top]
			l.emitShadows(n, ix, iy, img.w, img.h)
			l.emit(img.primAt(ix, iy, n))
			if href != "" && img.w > 0 && img.h > 0 {
				l.emit(prim{kind: pLink, x: ix, y: iy, w: img.w, h: img.h, text: href, node: linkNode})
			}
			return bm.m[css.Top] + img.h + bm.m[css.Bottom]
		}
		var bh float64
		if resolved.Display == "table" {
			bh = l.table(n, &resolved, fx, fy, outerW) - fy
		} else {
			bh = l.block(n, &resolved, fx, fy, outerW) - fy
		}
		bh = max(bh, l.floatsBottom()-fy)
		// blockWH already emits pLink for an <a> element's own href; emit
		// here for inherited links (e.g. a floated element inside <a>) or
		// table-display links.
		if href != "" && (!ownLink || resolved.Display == "table") {
			bx, by := fx+bm.m[css.Left], fy+bm.m[css.Top]
			bw, boxH := outerW-margins, bh-bm.m[css.Top]-bm.m[css.Bottom]
			if bw > 0 && boxH > 0 {
				l.emit(prim{kind: pLink, x: bx, y: by, w: bw, h: boxH, text: href, node: linkNode})
			}
		}
		return bh
	}
	var h float64
	l.scratch(func() { h = run(0, 0) })
	if l.err != nil {
		return
	}

	left := st.Float == "left"
	ty := y
	for _, f := range l.floats {
		ty = max(ty, f.top) // a float never sits above an earlier one
	}
	ty = l.clearFloats(st, ty)
	var fx float64
	for tries := 0; ; tries++ {
		lx, rx := l.floatEdges(ty, ty+max(h, 0.01), x, x+cw)
		if rx-lx >= outerW-0.01 || tries > len(l.floats) {
			fx = lx
			if !left {
				fx = rx - outerW
			}
			break
		}
		ny := l.nextFloatBottom(ty, ty+max(h, 0.01))
		if ny <= ty {
			fx = lx
			if !left {
				fx = rx - outerW
			}
			break
		}
		ty = ny
	}
	run(fx, ty)
	if h > 0 {
		l.addUnit(ty, ty+h)
	}
	l.floats = append(l.floats, floatBox{left: left, x0: fx, x1: fx + outerW, top: ty, bot: ty + h})
}

// cellFlow lays out a table cell's content as its own block formatting
// context: floats outside do not narrow it, and floats inside stay in it.
// A float that sticks out below the content makes the cell taller.
func (l *layouter) cellFlow(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	saved := l.floats
	l.floats = nil
	end, _ := l.flow(n, st, x, y, cw)
	end = max(end, l.floatsBottom())
	l.floats = saved
	return end
}
