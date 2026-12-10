package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

// atomicBox is a measured atomic inline-level box (an inline-block with
// block content, or an inline-flex container): a box that takes part in
// an inline run as one unbreakable unit, sized and drawn by laying out
// its subtree as a block (Issue #609).
type atomicBox struct {
	node     *dom.Node
	st       *css.Style
	w, h     float64 // border box
	base     float64 // baseline offset from the border-box top; h when the box has no line box
	ml, mr   float64
	mt, mb   float64
	contentW float64 // resolved content-box width, reused when drawing
}

// atomicBoxOf measures the atomic inline-level box n in a containing
// block of width cw. The width is the specified one or, for width: auto,
// the shrink-to-fit width; the height and the baseline come from laying
// the subtree out as a block in a scratch pass. It returns nil when the
// layout failed.
func (l *layouter) atomicBoxOf(n *dom.Node, st *css.Style, cw float64) *atomicBox {
	loadprofile.Count("layout.atomicBoxOf")
	bm := l.boxMetrics(st, cw)
	ab := &atomicBox{
		node: n, st: st,
		ml: bm.m[css.Left], mr: bm.m[css.Right],
		mt: bm.m[css.Top], mb: bm.m[css.Bottom],
	}
	if w, ok := l.cssWidth(st, bm, cw); ok {
		ab.contentW = w
	} else {
		mn, mx := l.contentWidthsB(n, st, cw, true)
		avail := max(cw-ab.ml-ab.mr-bm.hExtra(), 0)
		ab.contentW = l.clampWidth(st, min(max(mn, avail), mx), bm, cw)
	}
	ab.contentW = max(ab.contentW, 0)
	if l.err != nil {
		return nil
	}
	found := false
	l.scratch(func() {
		primBefore := len(l.prims)
		savedMB, savedFloats := l.lastMB, l.floats
		l.lastMB, l.floats = 0, nil
		l.blockWH(n, st, 0, 0, cw, &ab.contentW, nil)
		l.lastMB, l.floats = savedMB, savedFloats
		for i := len(l.boxes) - 1; i >= 0; i-- {
			be := l.boxes[i]
			if be.node != n {
				continue
			}
			found = true
			ab.w, ab.h = be.bw, be.bh
			ab.base = be.bh
			// Only text inside the box's own vertical extent sets the
			// baseline: out-of-flow text (e.g. an absolutely positioned
			// descendant placed far below) must not pull it down.
			last, hasText := 0.0, false
			for _, p := range l.prims[primBefore:] {
				if p.kind == pText && be.by < p.y && p.y <= be.by+be.bh {
					last, hasText = max(last, p.y), true
				}
			}
			if hasText {
				ab.base = last - be.by
			}
			break
		}
	})
	if l.err != nil || !found {
		return nil
	}
	return ab
}

// emitAtomic draws the atomic box ab. x is the left edge of its margin
// box and borderTop the top of its border box.
func (l *layouter) emitAtomic(ab *atomicBox, x, borderTop, cw float64) {
	savedMB, savedFloats := l.lastMB, l.floats
	l.lastMB, l.floats = 0, nil
	l.blockWH(ab.node, ab.st, x, borderTop-ab.mt, cw, &ab.contentW, nil)
	l.lastMB, l.floats = savedMB, savedFloats
}
