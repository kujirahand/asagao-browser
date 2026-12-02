package layout

import (
	"github.com/kujirahand/html2pdf-go/internal/css"
	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// Flex layout (CSS Flexbox, row direction). A flex container's frame is
// the ordinary block frame (see blockW); flexContent lays out the items
// inside the content box. Flex items are blockified: their float is
// ignored, as the spec requires, and each item is its own block
// formatting context, so floats inside an item stay inside it.
//
// Step 2 scope: row and row-reverse, nowrap, flex-grow/shrink/basis.
// Wrapping, gaps, alignment and the column direction arrive in later
// steps; a column container falls back to normal flow for now.

// flexItem is one flex item: an element child, or an anonymous item
// wrapping a run of inline content (text and inline elements).
type flexItem struct {
	node   *dom.Node   // nil for an anonymous item
	run    []*dom.Node // anonymous item content
	st     *css.Style
	bm     boxm
	basis  float64 // flex base size: content-box width before flexing
	minW   float64 // min-content width: the shrink floor
	grow   float64
	shrink float64
	w      float64 // resolved content-box width
	h      float64 // measured margin-box height at w
}

// outerW is the item's margin-box width at content width w.
func (it *flexItem) outerW(w float64) float64 {
	return w + it.bm.hExtra() + it.bm.m[css.Left] + it.bm.m[css.Right]
}

// flexContent lays out the children of a flex container whose content box
// has x-origin x and width cw, starting at y. It returns the y below the
// content.
func (l *layouter) flexContent(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	l.step()
	if l.err != nil {
		return y
	}
	if st.FlexDirection == "column" || st.FlexDirection == "column-reverse" {
		// Column direction is a later step; normal flow is the fallback.
		return l.flow(n, st, x, y, cw)
	}
	items := l.flexItems(n, st, cw)
	if st.FlexDirection == "row-reverse" {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	l.flexResolve(items, cw)
	lineH := 0.0
	for _, it := range items {
		it.h = l.flexMeasure(it, cw)
		lineH = max(lineH, it.h)
	}
	cx := x
	for _, it := range items {
		l.flexPlace(it, cx, y, cw)
		cx += it.outerW(it.w)
	}
	return y + lineH
}

// flexItems collects the container's items in document order. Runs of
// inline content become anonymous items; whitespace-only runs vanish, as
// they do between blocks.
func (l *layouter) flexItems(n *dom.Node, st *css.Style, cw float64) []*flexItem {
	var items []*flexItem
	var run []*dom.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		if !isWhitespaceRun(run) {
			it := &flexItem{run: run, st: st, shrink: 1}
			var segs []seg
			for _, c := range run {
				l.collect(c, &segs)
			}
			it.minW, it.basis = l.inlineWidths(segs, cw)
			items = append(items, it)
		}
		run = nil
	}
	for _, c := range n.Children {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" {
			continue
		}
		flush()
		it := &flexItem{node: c, st: cs, grow: cs.FlexGrow, shrink: cs.FlexShrink}
		it.bm = l.boxMetrics(cs, cw)
		fs := cs.FontSize.Value
		mn, mx := l.contentWidths(c, cs, cw)
		it.minW = mn
		switch {
		case cs.FlexBasis != nil:
			it.basis = cs.FlexBasis.Resolve(fs, css.RootFontSize, cw)
		case cs.FlexBasisContent:
			// flex-basis: content — the content size, ignoring width.
			it.basis = mx
		case cs.Width != nil:
			it.basis = cs.Width.Resolve(fs, css.RootFontSize, cw)
		default:
			it.basis = mx
		}
		it.basis = max(it.basis, 0)
		items = append(items, it)
	}
	flush()
	return items
}

// flexResolve distributes the container's width over the items: positive
// free space goes to growers in proportion to flex-grow, a deficit is
// taken from shrinkable items in proportion to flex-shrink × basis, and
// no item shrinks below its min-content width (frozen items leave the
// distribution and the rest is resolved again, as in CSS Flexbox §9.7).
func (l *layouter) flexResolve(items []*flexItem, cw float64) {
	total := 0.0
	for _, it := range items {
		it.w = it.basis
		total += it.outerW(it.basis)
	}
	free := cw - total
	if free > 0 {
		grow := 0.0
		for _, it := range items {
			grow += it.grow
		}
		if grow > 0 {
			for _, it := range items {
				it.w = it.basis + free*it.grow/grow
			}
		}
		return
	}
	if free == 0 {
		return
	}
	// Each round restarts the unfrozen items from their bases and
	// distributes the space the frozen items leave, as in §9.7;
	// restarting from the previous round's widths would count the
	// shrink already applied twice.
	frozen := make([]bool, len(items))
	for {
		used := 0.0
		scaled := 0.0
		for i, it := range items {
			if frozen[i] {
				used += it.outerW(it.w)
			} else {
				used += it.outerW(it.basis)
				if it.shrink > 0 {
					scaled += it.shrink * it.basis
				}
			}
		}
		free := cw - used
		if free >= 0 || scaled == 0 {
			for i, it := range items {
				if !frozen[i] {
					it.w = it.basis
				}
			}
			return
		}
		froze := false
		for i, it := range items {
			if frozen[i] {
				continue
			}
			if it.shrink == 0 {
				it.w = it.basis
				continue
			}
			w := it.basis + free*it.shrink*it.basis/scaled
			if w < it.minW {
				w = it.minW
				frozen[i] = true
				froze = true
			}
			it.w = w
		}
		if !froze {
			return
		}
	}
}

// flexMeasure returns the item's margin-box height at its resolved width,
// laying it out in scratch space as its own formatting context.
func (l *layouter) flexMeasure(it *flexItem, cw float64) float64 {
	var h float64
	l.scratch(func() {
		h = l.flexLayout(it, 0, 0, cw)
	})
	return h
}

// flexLayout lays out one item with its margin box at (x, y) and returns
// the margin-box height. Floats inside the item are contained in it.
func (l *layouter) flexLayout(it *flexItem, x, y, cw float64) float64 {
	savedFloats := l.floats
	l.floats = nil
	savedMB := l.lastMB
	l.lastMB = 0
	var h float64
	if it.node == nil {
		var segs []seg
		for _, c := range it.run {
			l.collect(c, &segs)
		}
		h = l.inline(segs, it.st, x, y, it.w) - y
	} else if it.node.Tag == "iframe" && it.st.Display == "block" {
		h = l.iframeW(it.node, it.st, x, y, cw, &it.w) - y
	} else if it.st.Display == "table" {
		h = l.tableW(it.node, it.st, x, y, cw, &it.w) - y
	} else {
		h = l.blockW(it.node, it.st, x, y, cw, &it.w) - y
	}
	h = max(h, l.floatsBottom()-y)
	l.floats = savedFloats
	l.lastMB = savedMB
	return h
}

// flexPlace lays out one item for real at margin-box origin (x, y).
func (l *layouter) flexPlace(it *flexItem, x, y, cw float64) {
	l.flexLayout(it, x, y, cw)
}
