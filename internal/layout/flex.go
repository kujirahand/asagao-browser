package layout

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

// Flex layout (CSS Flexbox, row direction). A flex container's frame is
// the ordinary block frame (see blockW); flexContent lays out the items
// inside the content box. Flex items are blockified: their float is
// ignored, as the spec requires, and each item is its own block
// formatting context, so floats inside an item stay inside it.
//
// Scope: row, row-reverse and column directions (wrap in the row
// direction; column wrap is not supported), flex-grow/shrink/basis,
// gap, justify-content, align-items/align-self (baseline reads as
// flex-start), stretch, and auto margins absorbing free space. In the
// column direction, grow/shrink and justify-content apply when the
// container has a definite height.

// flexItem is one flex item: an element child, or an anonymous item
// wrapping a run of inline content (text and inline elements).
type flexItem struct {
	node   *dom.Node   // nil for an anonymous item
	run    []*dom.Node // anonymous item content
	st     *css.Style
	bm     boxm
	basis  float64 // flex base size: content-box width before flexing
	minW   float64 // min-content width or min-width: the shrink floor
	capW   float64 // max-width as a content-box width, when hasCap
	hasCap bool
	maxW   float64 // max-content width: the column cross-size default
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

// clampMain clamps a main-axis content width by the item's max-width
// and its explicit min-width.
func (it *flexItem) clampMain(w float64) float64 {
	if it.hasCap {
		w = min(w, it.capW)
	}
	if it.node != nil && it.st.MinWidth != nil {
		w = max(w, it.minW)
	}
	return w
}

// minOrZero is the content-box min-width of st, or 0 when it is auto.
func (l *layouter) minOrZero(st *css.Style, bm boxm, cw float64) float64 {
	if st.MinWidth == nil {
		return 0
	}
	return l.resolveBoxWidth(st, st.MinWidth, bm, cw)
}

// outerW is the item's margin-box width at content width w.
func (it *flexItem) outerW(w float64) float64 {
	return w + it.bm.hExtra() + it.bm.m[css.Left] + it.bm.m[css.Right]
}

// vExtra is the item's vertical padding plus border.
func (it *flexItem) vExtra() float64 {
	return it.bm.p[css.Top] + it.bm.p[css.Bottom] + it.bm.b[css.Top] + it.bm.b[css.Bottom]
}

// outerH is the item's margin-box height at content height h.
func (it *flexItem) outerH(h float64) float64 {
	return h + it.vExtra() + it.bm.m[css.Top] + it.bm.m[css.Bottom]
}

// flexContent lays out the children of a flex container whose content box
// has x-origin x and width cw, starting at y. It returns the y below the
// content.
func (l *layouter) flexContent(n *dom.Node, st *css.Style, x, y, cw float64, bm boxm, ownH float64, ownOK bool, parentH float64, parentOK bool) float64 {
	l.step()
	if l.err != nil {
		return y
	}
	if st.FlexDirection == "column" || st.FlexDirection == "column-reverse" {
		defH, hasH := l.cbDefHeight() // this container's own resolved height (Issue #390)
		return l.flexColumn(n, st, x, y, cw, defH, hasH)
	}
	// Items stay in DOM order even for row-reverse: flexPlaceLine
	// measures positions from the main-start edge (the right there),
	// which puts the first item at the right without reversing.
	items := l.flexItems(n, st, x, y, cw)
	colGap := l.resolveLen(st, &st.ColumnGap, cw)
	rowGap := l.resolveLen(st, &st.RowGap, cw)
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
		// A single-line flex container aligns items within its content
		// height, including space introduced by min-height.
		if st.FlexWrap == "nowrap" {
			if ownOK {
				lineH = ownH
			}
			lineH = l.clampHeight(st, lineH, bm, parentH, parentOK)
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

// flexColumn lays out a column-direction container. Cross-axis widths
// follow align-items (stretch by default); the main axis stacks the
// items at their flexed heights: a definite flex-basis sets the base
// height, and when the container has a definite height, flex-grow and
// flex-shrink distribute the difference and justify-content positions
// the stack. column-reverse measures positions from the bottom (the
// main-start edge). Column wrap is not supported. Item content keeps
// its own pagination units.
func (l *layouter) flexColumn(n *dom.Node, st *css.Style, x, y, cw, defH float64, hasH bool) float64 {
	items := l.flexItems(n, st, x, y, cw)
	rev := st.FlexDirection == "column-reverse"
	rowGap := l.resolveLen(st, &st.RowGap, cw)

	// Cross axis first (widths), then measure natural heights and
	// resolve each item's flex base height.
	bases := make([]float64, len(items))
	for _, it := range items {
		align := st.AlignItems
		if it.node != nil && it.st.AlignSelf != "auto" {
			align = it.st.AlignSelf
		}
		avail := max(cw-it.bm.m[css.Left]-it.bm.m[css.Right]-it.bm.hExtra(), 0)
		switch {
		case it.node != nil && it.st.Width != nil:
			it.w, _ = l.cssWidth(it.st, it.bm, cw)
		case align == "stretch":
			it.w = avail
			if it.node != nil {
				it.w = l.clampWidth(it.st, it.w, it.bm, cw)
			}
		default:
			// flex-basis is the main-axis size in a column; it must
			// not leak into the cross width.
			it.w = min(it.maxW, avail)
			if it.node != nil {
				it.w = l.clampWidth(it.st, it.w, it.bm, cw)
			}
		}
		it.h = l.flexMeasure(it, cw)
	}
	for i, it := range items {
		natural := max(it.h-it.vExtra()-it.bm.m[css.Top]-it.bm.m[css.Bottom], 0)
		bases[i] = natural
		if it.node == nil || it.st.FlexBasisContent {
			continue
		}
		if b := it.st.FlexBasis; b != nil {
			if b.HasPercent() {
				if hasH {
					bases[i] = l.resolveBoxHeight(it.st, b, it.bm, defH)
				}
			} else {
				bases[i] = l.resolveBoxHeight(it.st, b, it.bm, cw)
			}
		}
	}

	gaps := 0.0
	if len(items) > 1 {
		gaps = rowGap * float64(len(items)-1)
	}
	total := gaps
	for i, it := range items {
		total += it.outerH(bases[i])
	}
	contH := total
	targets := bases
	start, extra := 0.0, 0.0
	if hasH {
		contH = defH
		targets = flexColumnFlex(l, items, bases, cw, defH, gaps)
		used := gaps
		for i, it := range items {
			used += it.outerH(targets[i])
		}
		leftover := max(defH-used, 0)
		switch st.JustifyContent {
		case "flex-end":
			start = leftover
		case "center":
			start = leftover / 2
		case "space-between":
			if len(items) > 1 {
				extra = leftover / float64(len(items)-1)
			}
		case "space-around":
			if len(items) > 0 {
				extra = leftover / float64(len(items))
				start = extra / 2
			}
		case "space-evenly":
			extra = leftover / float64(len(items)+1)
			start = extra
		}
	}

	pos := start
	for i, it := range items {
		align := st.AlignItems
		if it.node != nil && it.st.AlignSelf != "auto" {
			align = it.st.AlignSelf
		}
		off := 0.0
		switch align {
		case "center":
			off = max((cw-it.outerW(it.w))/2, 0)
		case "flex-end":
			off = max(cw-it.outerW(it.w), 0)
		}
		iy := y + pos
		if rev {
			iy = y + contH - pos - it.outerH(targets[i])
		}
		var hov *float64
		if targets[i] != bases[i] || (it.node != nil && it.st.FlexBasis != nil && !it.st.FlexBasisContent) {
			h := targets[i] + it.vExtra()
			hov = &h
		}
		it.extraL = 0
		l.flexLayout(it, x+off, iy, cw, hov)
		pos += it.outerH(targets[i]) + rowGap + extra
	}
	return y + contH
}

// flexColumnFlex distributes a column container's definite free height
// over the items: positive space goes to growers, a deficit is taken
// from shrinkable items in proportion to flex-shrink × base height,
// freezing at each item's min-content height (its height at its
// min-content width). It returns the target content heights.
func flexColumnFlex(l *layouter, items []*flexItem, bases []float64, cw, defH, gaps float64) []float64 {
	targets := append([]float64(nil), bases...)
	total := gaps
	for i, it := range items {
		total += it.outerH(bases[i])
	}
	free := defH - total
	if free > 0 {
		grow := 0.0
		for _, it := range items {
			grow += it.grow
		}
		if grow > 0 {
			for i, it := range items {
				targets[i] = bases[i] + free*it.grow/grow
			}
		}
		return targets
	}
	if free == 0 {
		return targets
	}
	mins := make([]float64, len(items))
	for i, it := range items {
		if it.shrink <= 0 {
			mins[i] = bases[i]
			continue
		}
		saved := it.w
		it.w = min(it.minW, saved)
		h := l.flexMeasure(it, cw)
		it.w = saved
		mins[i] = max(h-it.vExtra()-it.bm.m[css.Top]-it.bm.m[css.Bottom], 0)
	}
	// The same restart-from-base rounds as the row shrink resolution.
	frozen := make([]bool, len(items))
	for {
		used := gaps
		scaled := 0.0
		for i, it := range items {
			if frozen[i] {
				used += it.outerH(targets[i])
			} else {
				used += it.outerH(bases[i])
				if it.shrink > 0 {
					scaled += it.shrink * bases[i]
				}
			}
		}
		free := defH - used
		if free >= 0 || scaled == 0 {
			for i := range items {
				if !frozen[i] {
					targets[i] = bases[i]
				}
			}
			return targets
		}
		froze := false
		for i, it := range items {
			if frozen[i] {
				continue
			}
			if it.shrink == 0 {
				targets[i] = bases[i]
				continue
			}
			h := bases[i] + free*it.shrink*bases[i]/scaled
			if h < mins[i] {
				h = mins[i]
				frozen[i] = true
				froze = true
			}
			targets[i] = h
		}
		if !froze {
			return targets
		}
	}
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
// they do between blocks. x, y is the container's content-box origin,
// used as the static position of out-of-flow children.
func (l *layouter) flexItems(n *dom.Node, st *css.Style, x, y, cw float64) []*flexItem {
	grid := st.Display == "grid"
	var items []*flexItem
	var run []*dom.Node
	flush := func() {
		if len(run) == 0 {
			return
		}
		if !l.isWhitespaceRun(run) {
			it := &flexItem{run: run, st: st, shrink: 1}
			if !grid {
				var segs []seg
				for _, c := range run {
					l.collect(c, &segs)
				}
				it.minW, it.basis = l.inlineWidths(segs, cw)
			}
			items = append(items, it)
		}
		run = nil
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		cs := l.styles.Style(c)
		if cs.Display == "none" {
			continue
		}
		if c.Tag == "input" && strings.EqualFold(strings.TrimSpace(c.Attr["type"]), "hidden") {
			// A hidden input generates no box (it is still registered
			// as a hidden Control by the document walk), so it is not
			// a flex item and takes no part in the distribution.
			continue
		}
		if cs.Position == "absolute" || cs.Position == "fixed" {
			// Out-of-flow children of a flex container are not flex
			// items. Their static position is where the child would
			// have been placed as the container's sole flex item
			// (the CSS Flexbox static-position rule); explicit
			// insets are exact regardless.
			if cs.EmptyClip || cs.EmptyClipPath {
				continue
			}
			sx, sy := x, y
			if !grid {
				sx, sy = l.flexStaticPosition(c, cs, st, x, y, cw)
			}
			l.deferAbsolute(c, cs, sx, sy, cs.Position == "fixed")
			continue
		}
		flush()
		it := &flexItem{node: c, st: cs, grow: cs.FlexGrow, shrink: cs.FlexShrink}
		it.autoL = cs.MarginAuto[css.Left]
		it.autoR = cs.MarginAuto[css.Right]
		it.autoT = cs.MarginAuto[css.Top]
		it.autoB = cs.MarginAuto[css.Bottom]
		if grid {
			items = append(items, it)
			continue
		}
		it.bm = l.boxMetrics(cs, cw)
		mn, mx := l.contentWidths(c, cs, cw)
		if flexItemMinIsZero(c, cs) {
			// A scroll container's automatic minimum size is zero
			// (CSS Flexbox 4.5): the item may shrink below its
			// contents, which are clipped or scrolled instead of
			// forcing the item (and its container) wider (Issue #829).
			mn = 0
		}
		it.minW = mn
		it.maxW = mx
		switch {
		case cs.FlexBasis != nil:
			it.basis = l.resolveBoxWidth(cs, cs.FlexBasis, it.bm, cw)
		case cs.FlexBasisContent:
			// flex-basis: content — the content size, ignoring width.
			it.basis = mx
		case cs.Width != nil:
			it.basis = l.resolveBoxWidth(cs, cs.Width, it.bm, cw)
		case cs.WidthKeyword != "":
			// An intrinsic width keyword resolves against the item's
			// content, as itemContentWidth does for grid items.
			switch cs.WidthKeyword {
			case "min-content":
				it.basis = mn
			case "fit-content":
				avail := cw - it.bm.m[css.Left] - it.bm.m[css.Right] - it.bm.hExtra()
				it.basis = min(max(mn, avail), mx)
			default:
				it.basis = mx
			}
		default:
			it.basis = mx
		}
		it.basis = max(it.basis, 0)
		// An explicit min-width replaces the automatic minimum (the
		// min-content width) as the shrink floor; min-width: 0 lets
		// the item shrink below its content. The hypothetical main
		// size is the basis clamped by min-width and max-width.
		if cs.MinWidth != nil {
			it.minW = l.resolveBoxWidth(cs, cs.MinWidth, it.bm, cw)
		}
		if cs.MaxWidth != nil {
			it.capW = l.resolveBoxWidth(cs, cs.MaxWidth, it.bm, cw)
			it.hasCap = true
			it.minW = min(it.minW, max(it.capW, l.minOrZero(cs, it.bm, cw)))
		}
		it.basis = it.clampMain(it.basis)
		items = append(items, it)
	}
	flush()
	return items
}

// isScrollContainerX reports whether a box is a scroll container
// in the inline axis: its computed overflow-x is hidden, scroll or
// auto, applying the CSS Overflow 3 adjustment Style.OverflowClips
// documents (a visible axis computes to auto, and a clip axis to
// hidden, when the other axis is neither visible nor clip).
// Replaced elements and tables are not scroll containers even with
// an overflow value, so they never qualify (Issue #829).
func isScrollContainerX(c *dom.Node, cs *css.Style) bool {
	if c != nil && isReplacedItem(c.Tag) {
		return false
	}
	if cs.Display == "table" || cs.Display == "inline-table" {
		return false
	}
	ox, oy := cs.OverflowX, cs.OverflowY
	if ox == "visible" && oy != "visible" && oy != "clip" {
		ox = "auto"
	}
	if ox == "clip" && oy != "visible" && oy != "clip" {
		ox = "hidden"
	}
	switch ox {
	case "hidden", "scroll", "auto":
		return true
	}
	return false
}

// flexItemMinIsZero reports whether a flex item's automatic minimum
// size is zero under CSS Flexbox 4.5: an item that is a scroll
// container in the inline axis has an automatic minimum of zero,
// because its contents are clipped or scrolled rather than forcing
// the item wider. This holds even with a definite width: the
// specified size suggestion caps only the content-based minimum of
// a non-scroll container, never the zero minimum of a scroll
// container. An explicit min-width replaces the automatic minimum,
// so it disables the zeroing (Issue #829).
func flexItemMinIsZero(c *dom.Node, cs *css.Style) bool {
	return cs.MinWidth == nil && isScrollContainerX(c, cs)
}

// flexItemFloorWidth returns the width a flex item contributes to
// its container's min-content size in place of its own min-content
// width: the item's shrink floor, when that floor is below the
// min-content width. Only a scroll container has such a floor: its
// explicit min-width when one is set (a percentage min-width cannot
// be resolved against an indefinite width and is ignored, as
// elsewhere in intrinsic sizing) and zero otherwise. ok is false
// when no floor applies, leaving the min-content contribution in
// place (Issue #829).
func (l *layouter) flexItemFloorWidth(c *dom.Node, cs *css.Style, bm boxm, cw float64) (float64, bool) {
	if !isScrollContainerX(c, cs) {
		return 0, false
	}
	if cs.MinWidth != nil && !cs.MinWidth.HasPercent() {
		return l.resolveBoxWidth(cs, cs.MinWidth, bm, cw), true
	}
	return 0, true
}

// flexStaticPosition computes the static position of an out-of-flow
// child of a flex container: the margin-box origin the child would
// have had as the container's sole flex item, with justify-content
// distributing the main-axis free space around that one item and
// align-items / align-self placing it on the cross axis. A
// container whose cross (row) or main (column) size is indefinite
// sizes to the item, so the offset on that axis is 0.
func (l *layouter) flexStaticPosition(c *dom.Node, cs, contSt *css.Style, x, y, cw float64) (float64, float64) {
	it := &flexItem{node: c, st: cs, shrink: 1}
	it.bm = l.boxMetrics(cs, cw)
	_, mx := l.contentWidths(c, cs, cw)
	it.basis = mx
	if w, ok := l.cssWidth(cs, it.bm, cw); ok {
		it.basis = w
	}
	it.basis = max(it.basis, 0)
	it.w = min(it.basis, max(cw-it.bm.hExtra()-it.bm.m[css.Left]-it.bm.m[css.Right], 0))
	outerW := it.outerW(it.w)
	it.h = l.flexMeasure(it, cw) // margin-box height at w
	outerH := it.h

	align := contSt.AlignItems
	if cs.AlignSelf != "auto" {
		align = cs.AlignSelf
	}
	contH, hasContH := 0.0, false
	if contSt.Height != nil && !contSt.Height.HasPercent() {
		contH, hasContH = max(l.resolveLen(contSt, contSt.Height, 0), 0), true
	}
	justify := func(free float64) float64 {
		switch contSt.JustifyContent {
		case "center", "space-around", "space-evenly":
			return max(free, 0) / 2
		case "flex-end":
			return max(free, 0)
		}
		return 0
	}
	cross := func(align string, free float64) float64 {
		switch align {
		case "center":
			return max(free, 0) / 2
		case "flex-end":
			return max(free, 0)
		}
		return 0
	}
	if contSt.FlexDirection == "column" || contSt.FlexDirection == "column-reverse" {
		sx := x + cross(align, cw-outerW)
		sy := y
		if hasContH {
			off := justify(contH - outerH)
			if contSt.FlexDirection == "column-reverse" {
				sy = y + contH - outerH - off
			} else {
				sy = y + off
			}
		}
		return sx, sy
	}
	sx := x + justify(cw-outerW)
	if contSt.FlexDirection == "row-reverse" {
		sx = x + cw - outerW - justify(cw-outerW)
	}
	sy := y
	if hasContH {
		sy = y + cross(align, contH-outerH)
	}
	return sx, sy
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
				it.w = it.clampMain(it.basis + free*it.grow/grow)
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

// maxFlexMeasureMemo bounds layouter.flexMemo; once full, new results
// are computed but no longer stored.
const maxFlexMeasureMemo = 65536

// flexMeasureKey identifies one flexMeasure result. The measured height
// depends only on the item's node (or anonymous run), its style, its
// resolved width and the containing width: the measurement always runs
// inside scratch space (measureDepth >= 1 regardless of the caller), image
// sizes are resolved write-once by loadImage, and flexLayout contains the
// item's floats, so a result stays valid for the layouter's lifetime.
type flexMeasureKey struct {
	node   *dom.Node
	st     *css.Style
	w, cw  float64
	runLen int // >0 only for an anonymous item, keyed by its first run node
}

// flexMeasure returns the item's margin-box height at its resolved width,
// laying it out in scratch space as its own formatting context. Results
// are memoized per layouter (Issue #658): nested flex containers measure
// the same item at the same width over and over (288,948 calls for 279
// distinct keys on a frozen GitHub page).
func (l *layouter) flexMeasure(it *flexItem, cw float64) float64 {
	loadprofile.Count("layout.flexMeasure")
	key, ok := flexMeasureKeyOf(it, cw)
	if !ok {
		return l.flexMeasureRun(it, cw)
	}
	if h, hit := l.flexMemo[key]; hit {
		loadprofile.Count("layout.flexMeasureHit")
		return h
	}
	h := l.flexMeasureRun(it, cw)
	// A result computed after l.err was set is a partial one: don't fix it.
	if l.err == nil && len(l.flexMemo) < maxFlexMeasureMemo {
		if l.flexMemo == nil {
			l.flexMemo = make(map[flexMeasureKey]float64)
		}
		l.flexMemo[key] = h
	}
	return h
}

func flexMeasureKeyOf(it *flexItem, cw float64) (flexMeasureKey, bool) {
	if it.node != nil {
		return flexMeasureKey{node: it.node, st: it.st, w: it.w, cw: cw}, true
	}
	if len(it.run) > 0 {
		return flexMeasureKey{node: it.run[0], st: it.st, w: it.w, cw: cw, runLen: len(it.run)}, true
	}
	return flexMeasureKey{}, false
}

func (l *layouter) flexMeasureRun(it *flexItem, cw float64) float64 {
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
			l.extractInlineAbsolutes(c, x, y)
		}
		inlineCBs := l.takeInlineCBs()
		runStart := len(l.prims)
		for _, c := range it.run {
			l.collect(c, &segs)
		}
		h = l.inline(segs, it.st, x+it.extraL, y, it.w) - y
		l.flushInlineCBs(inlineCBs, runStart, x+it.extraL, y, it.w)
	} else if it.node.Tag == "iframe" && it.st.Display == "block" {
		h = l.iframeW(it.node, it.st, x+it.extraL, y, cw, &it.w) - y
	} else if it.st.Display == "table" {
		h = l.tableW(it.node, it.st, x+it.extraL, y, cw, &it.w) - y
	} else if isReplacedItem(it.node.Tag) {
		h = l.flexReplaced(it, x+it.extraL, y, cw, heightOverride)
	} else {
		h = l.blockWH(it.node, it.st, x+it.extraL, y, cw, &it.w, heightOverride) - y
	}
	h = max(h, l.floatsBottom()-y)
	l.floats = savedFloats
	l.lastMB = savedMB
	return h
}

// isReplacedItem reports whether tag is a replaced element or a form
// control: an element whose box is its own intrinsic content (a control
// drawn by controlBox, an image or canvas drawn as a picture), not a
// container whose children flow inside it.
func isReplacedItem(tag string) bool {
	switch tag {
	case "input", "select", "textarea", "button", "progress", "meter", "img", "canvas", "svg":
		return true
	}
	return false
}

// replacedSize returns the intrinsic size of a replaced element or form
// control n. ok is false when the element draws nothing: a hidden input
// or an image that cannot be loaded.
func (l *layouter) replacedSize(n *dom.Node, st *css.Style, cw float64) (w, h float64, ok bool) {
	switch n.Tag {
	case "input", "select", "textarea", "button", "progress", "meter":
		c := l.controlBox(n, st, cw)
		if c == nil {
			return 0, 0, false
		}
		// The flex item adds the button's padding and border itself.
		return max(0, c.w-c.extraW), max(0, c.h-c.extraH), true
	case "img", "canvas", "svg":
		img := l.nodeImageBox(st, n, n.Attr["src"], cw)
		if img == nil {
			return 0, 0, false
		}
		return img.w, img.h, true
	}
	return 0, 0, false
}

// flexReplaced lays out one flex item that is a replaced element or a
// form control (Issue #288). Unlike blockWH, its children are not
// flowed — a button's label, a select's options and a textarea's text
// are the control's own content, drawn by emitControl — and the
// control itself is drawn and registered at the flex-resolved width.
// Margins, padding, border and background work as for a block box.
// It returns the item's margin-box height.
func (l *layouter) flexReplaced(it *flexItem, x, y, cw float64, heightOverride *float64) float64 {
	n, st := it.node, it.st
	primStart := len(l.prims)
	bm := l.boxMetrics(st, cw)
	boxX := x + bm.m[css.Left]
	top := y + bm.m[css.Top]
	contentW := max(it.w, 0)
	boxW := contentW + bm.hExtra()

	var contentH float64
	var control *ctrlBox
	var image *imgBox
	switch n.Tag {
	case "input", "select", "textarea", "button", "progress", "meter":
		control = l.controlBox(n, st, cw)
		if control == nil {
			return bm.m[css.Top] + bm.m[css.Bottom]
		}
		contentH = max(0, control.h-control.extraH)
	case "img", "canvas", "svg":
		image = l.nodeImageBox(st, n, n.Attr["src"], cw)
		if image == nil {
			return bm.m[css.Top] + bm.m[css.Bottom]
		}
		contentH = image.h
		// A flex-resolved width replaces the intrinsic width. Keep
		// the aspect ratio unless a CSS height pins the other side
		// (sizeImage has already applied a CSS height to image.h).
		if (st.Height == nil || st.Height.HasPercent()) && image.w > 0 {
			contentH = image.h * contentW / image.w
		}
		image.w, image.h = contentW, contentH
	}
	boxH := contentH + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Top] + bm.b[css.Bottom]
	if heightOverride != nil && *heightOverride > boxH {
		boxH = *heightOverride
	}

	l.breakBefore(st)
	shadowSlots, colorSlot, imageSlot := l.reserveBackground(st)
	before := len(l.units)
	contentX := boxX + bm.b[css.Left] + bm.p[css.Left]
	contentY := top + bm.b[css.Top] + bm.p[css.Top]
	if control != nil {
		// A control is drawn over its whole border box, as in the
		// inline layout: its frame is the element's box, so the
		// element's padding and border are part of the control's own
		// size, not an offset inside it.
		control.w, control.h = boxW, boxH
		control.bgOwned = true
		if control.kind == ctrlText {
			// The text baseline sits in the middle of the field;
			// keep it there when the box is stretched.
			face := l.face(control.st)
			fs := control.st.FontSize.Value
			control.base = boxH/2 + (face.LineAscent(fs)-face.LineDescent(fs))/2
		}
		l.emitControl(control, boxX, top)
		l.emit(prim{kind: pControl, node: n, text: control.kindName,
			x: boxX, y: top, w: control.w, h: control.h,
			fs: st.FontSize.Value, base: control.base, color: st.Color})
	} else {
		image.h = contentH
		l.emit(image.primAt(contentX, contentY, n))
	}
	rx, ry := boxRadii(l.vp, st, boxW, boxH)
	l.finishBackground(n, st, shadowSlots, colorSlot, imageSlot, boxX, top, boxW, boxH, bm, rx, ry)
	l.drawBorders(n, st, bm, boxX, top, boxW, boxH, rx, ry)
	if l.opt.Boxes != nil {
		l.emit(prim{kind: pBox, node: n, x: boxX, y: top, w: boxW, h: boxH,
			lw: bm.b[css.Left] + bm.b[css.Right], base: bm.b[css.Top] + bm.b[css.Bottom]})
	}
	l.applyInlineRelative(primStart, n, cw, 0)
	if st.Position == "relative" {
		if dx, dy := l.relativeShift(st, cw, 0); dx != 0 || dy != 0 {
			l.shiftPrims(primStart, dx, dy)
		}
	}
	if dx, dy := l.transformShift(st, boxW, boxH); dx != 0 || dy != 0 {
		l.shiftPrims(primStart, dx, dy)
	}
	if boxH > 0 {
		l.addUnit(top, top+boxH)
	}
	l.finishBreakAfter(st, before)
	l.lastMB = bm.m[css.Bottom]
	return boxH + bm.m[css.Top] + bm.m[css.Bottom]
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
		if it.node != nil && (it.st.Height == nil || it.st.Height.HasPercent()) && it.h < lineH {
			h := lineH - it.bm.m[css.Top] - it.bm.m[css.Bottom]
			hov = &h
		}
	}
	l.flexLayout(it, x, y+off, cw, hov)
}
