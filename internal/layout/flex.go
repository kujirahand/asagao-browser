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
// Scope: row, row-reverse and column directions, wrap and wrap-reverse,
// flex-grow/shrink/basis, gap, justify-content, align-items/align-self
// (baseline reads as flex-start), stretch, and auto margins absorbing
// free space. In the column direction items stack at their natural
// heights, so justify-content has no free space to distribute (block
// heights are content-driven in this engine).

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
	autoL  bool    // margin-left: auto
	autoR  bool    // margin-right: auto
	autoT  bool    // margin-top: auto
	autoB  bool    // margin-bottom: auto
	extraL float64 // free space absorbed by an auto left margin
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
		return l.flexColumn(n, st, x, y, cw)
	}
	// Items stay in DOM order even for row-reverse: flexPlaceLine
	// measures positions from the main-start edge (the right there),
	// which puts the first item at the right without reversing.
	items := l.flexItems(n, st, cw)
	fs := st.FontSize.Value
	colGap := st.ColumnGap.Resolve(fs, css.RootFontSize, cw)
	rowGap := st.RowGap.Resolve(fs, css.RootFontSize, cw)
	lines := flexLines(items, st.FlexWrap, cw, colGap)
	if st.FlexWrap == "wrap-reverse" {
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
	}
	for li, line := range lines {
		if li > 0 {
			y += rowGap
		}
		l.flexResolve(line, cw, colGap)
		lineH := 0.0
		for _, it := range line {
			it.h = l.flexMeasure(it, cw)
			lineH = max(lineH, it.h)
		}
		// A line is one pagination unit, like a table row: it moves to
		// the next page whole rather than splitting between items. A
		// line taller than a page overflows, again like a table row.
		l.noUnits++
		l.flexPlaceLine(line, st, x, y, cw, colGap, lineH)
		l.noUnits--
		if lineH > 0 {
			l.addUnit(y, y+lineH)
		}
		y += lineH
	}
	return y
}

// flexColumn lays out a column-direction container: items stack at their
// natural heights (margins never collapse between flex items), each as
// wide as align-items says — stretched to the content width by default,
// or shrink-to-fit. Item content keeps its own pagination units.
func (l *layouter) flexColumn(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	items := l.flexItems(n, st, cw)
	if st.FlexDirection == "column-reverse" {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	fs := st.FontSize.Value
	rowGap := st.RowGap.Resolve(fs, css.RootFontSize, cw)
	for i, it := range items {
		if i > 0 {
			y += rowGap
		}
		align := st.AlignItems
		if it.node != nil && it.st.AlignSelf != "auto" {
			align = it.st.AlignSelf
		}
		avail := max(cw-it.bm.m[css.Left]-it.bm.m[css.Right]-it.bm.hExtra(), 0)
		switch {
		case it.node != nil && it.st.Width != nil:
			it.w = it.st.Width.Resolve(it.st.FontSize.Value, css.RootFontSize, cw)
		case align == "stretch":
			it.w = avail
		default:
			it.w = min(it.basis, avail)
		}
		off := 0.0
		switch align {
		case "center":
			off = max((cw-it.outerW(it.w))/2, 0)
		case "flex-end":
			off = max(cw-it.outerW(it.w), 0)
		}
		it.extraL = 0
		y += l.flexLayout(it, x+off, y, cw, nil)
	}
	return y
}

// flexLines groups items into lines. With wrap, an item that would pass
// the container's width starts a new line; a lone item may overflow.
func flexLines(items []*flexItem, wrap string, cw, colGap float64) [][]*flexItem {
	if len(items) == 0 {
		return nil
	}
	if wrap != "wrap" && wrap != "wrap-reverse" {
		return [][]*flexItem{items}
	}
	var lines [][]*flexItem
	var line []*flexItem
	used := 0.0
	for _, it := range items {
		w := it.outerW(it.basis)
		add := w
		if len(line) > 0 {
			add += colGap
		}
		if len(line) > 0 && used+add > cw+0.01 {
			lines = append(lines, line)
			line, used = nil, 0
			add = w
		}
		line = append(line, it)
		used += add
	}
	return append(lines, line)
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
		it.autoL = cs.MarginAuto[css.Left]
		it.autoR = cs.MarginAuto[css.Right]
		it.autoT = cs.MarginAuto[css.Top]
		it.autoB = cs.MarginAuto[css.Bottom]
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

// flexResolve distributes one line's width over its items: positive free
// space goes to growers in proportion to flex-grow, a deficit is taken
// from shrinkable items in proportion to flex-shrink × basis, and no
// item shrinks below its min-content width (frozen items leave the
// distribution and the rest is resolved again, as in CSS Flexbox §9.7).
func (l *layouter) flexResolve(items []*flexItem, cw, colGap float64) {
	total := 0.0
	for _, it := range items {
		it.w = it.basis
		total += it.outerW(it.basis)
	}
	if len(items) > 1 {
		total += colGap * float64(len(items)-1)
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
	gaps := 0.0
	if len(items) > 1 {
		gaps = colGap * float64(len(items)-1)
	}
	frozen := make([]bool, len(items))
	for {
		used := gaps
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
		h = l.flexLayout(it, 0, 0, cw, nil)
	})
	return h
}

// flexLayout lays out one item with its margin box at (x, y) and returns
// the margin-box height. A non-nil heightOverride (a border-box height)
// stretches the item's own box; content keeps its natural layout. Floats
// inside the item are contained in it.
func (l *layouter) flexLayout(it *flexItem, x, y, cw float64, heightOverride *float64) float64 {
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
		h = l.inline(segs, it.st, x+it.extraL, y, it.w) - y
	} else if it.node.Tag == "iframe" && it.st.Display == "block" {
		h = l.iframeW(it.node, it.st, x+it.extraL, y, cw, &it.w) - y
	} else if it.st.Display == "table" {
		h = l.tableW(it.node, it.st, x+it.extraL, y, cw, &it.w) - y
	} else {
		h = l.blockWH(it.node, it.st, x+it.extraL, y, cw, &it.w, heightOverride) - y
	}
	h = max(h, l.floatsBottom()-y)
	l.floats = savedFloats
	l.lastMB = savedMB
	return h
}

// flexPlaceLine positions one resolved, measured line: auto margins
// absorb the free space first (justify-content then has no effect), and
// each item is aligned inside the line's height.
func (l *layouter) flexPlaceLine(line []*flexItem, st *css.Style, x, y, cw, colGap, lineH float64) {
	// Positions are computed as distances from the main-start edge:
	// the left for row, the right for row-reverse (the items are
	// already in main order, reversed for row-reverse). justify-content
	// and auto margins are defined against that edge, so flex-start
	// packs to the right in row-reverse, and the auto margin on the
	// main-start side — margin-right there — absorbs first.
	rev := st.FlexDirection == "row-reverse"
	used := colGap * float64(max(len(line)-1, 0))
	autos := 0
	for _, it := range line {
		used += it.outerW(it.w)
		if it.autoL {
			autos++
		}
		if it.autoR {
			autos++
		}
	}
	leftover := max(cw-used, 0)
	start, extra, autoShare := 0.0, 0.0, 0.0
	if autos > 0 {
		autoShare = leftover / float64(autos)
	} else {
		switch st.JustifyContent {
		case "flex-end":
			start = leftover
		case "center":
			start = leftover / 2
		case "space-between":
			if len(line) > 1 {
				extra = leftover / float64(len(line)-1)
			}
		case "space-around":
			if len(line) > 0 {
				extra = leftover / float64(len(line))
				start = extra / 2
			}
		case "space-evenly":
			extra = leftover / float64(len(line)+1)
			start = extra
		}
	}
	pos := start
	for _, it := range line {
		if autoShare > 0 && ((!rev && it.autoL) || (rev && it.autoR)) {
			pos += autoShare
		}
		it.extraL = 0
		ix := x + pos
		if rev {
			ix = x + cw - pos - it.outerW(it.w)
		}
		l.flexPlaceItem(it, st, ix, y, cw, lineH)
		pos += it.outerW(it.w) + colGap + extra
		if autoShare > 0 && ((!rev && it.autoR) || (rev && it.autoL)) {
			pos += autoShare
		}
	}
}

// flexPlaceItem lays out one item at margin-box origin (x, y), aligned
// within the line height.
func (l *layouter) flexPlaceItem(it *flexItem, st *css.Style, x, y, cw, lineH float64) {
	align := st.AlignItems
	if it.node != nil && it.st.AlignSelf != "auto" {
		align = it.st.AlignSelf
	}
	if it.node == nil {
		align = "flex-start" // anonymous items have no box to stretch
	}
	// Cross-axis auto margins absorb the line's free cross space and
	// take precedence over alignment.
	if it.autoT || it.autoB {
		free := max(lineH-it.h, 0)
		off := 0.0
		if it.autoT && it.autoB {
			off = free / 2
		} else if it.autoT {
			off = free
		}
		l.flexLayout(it, x, y+off, cw, nil)
		return
	}
	off := 0.0
	var hov *float64
	switch align {
	case "flex-end":
		off = lineH - it.h
	case "center":
		off = (lineH - it.h) / 2
	case "stretch":
		if it.node != nil && it.st.Height == nil && it.h < lineH {
			h := lineH - it.bm.m[css.Top] - it.bm.m[css.Bottom]
			hov = &h
		}
	}
	l.flexLayout(it, x, y+off, cw, hov)
}
