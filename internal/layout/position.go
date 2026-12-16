package layout

import (
	"math"
	"sort"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// paintSeg is one segment of a hierarchical paint key: a paint layer
// (0 negative z-index, 1 in-flow, 2 positioned z-index auto/0, 3
// positive z-index), the z-index ordering within that layer, and seq,
// a document-order tie-breaker. Sibling contexts with equal layer
// and z paint in tree order, each atomically, because seq is compared
// before the next segment is looked at.
type paintSeg struct{ layer, z, seq int }

// primPaintKey classifies a primitive into a hierarchical paint key,
// following the CSS stacking order. Walking from the outermost
// ancestor to the node, every positioned element with an integer
// z-index — and every flex/grid item with one, positioned or not —
// creates a stacking context and contributes one segment
// (z<0 layer 0, z==0 layer 2, z>0 layer 3) whose seq is the
// document-order index of that element. Positioned elements with
// z-index auto create no context. When the node itself is not a
// context root, a final local segment places it inside its innermost
// context: (2,0) if a positioned element lies between the node and
// that context, with seq of the nearest such z-index:auto element (so
// a z:0 context and a z-auto sibling follow tree order), otherwise
// (1,0,0) for plain in-flow content, which ties and keeps emission
// order. A context root's own background ends at its context
// segment, so it sorts before everything inside the context
// (shorter prefix first). order maps elements to document-order
// indices; missing elements get seq 0.
func (l *layouter) primPaintKey(p *prim, order map[*dom.Node]int) []paintSeg {
	n := p.from
	if n == nil {
		n = p.node
	}
	var ctx []paintSeg // innermost first
	local := paintSeg{1, 0, 0}
	for m := n; m != nil; m = m.Parent {
		if m.IsText() {
			continue
		}
		st := l.styles.Style(m)
		if st == nil {
			continue
		}
		if st.Position == "static" && !l.zIndexItem(m, st) {
			continue
		}
		if st.ZIndexAuto {
			// A z-index:auto flex/grid item creates no context and
			// keeps its in-flow layer; only a positioned z-auto box
			// raises the local segment, as before.
			if st.Position != "static" && len(ctx) == 0 && local.layer != 2 {
				local = paintSeg{2, 0, order[m]}
			}
			continue
		}
		switch {
		case st.ZIndex < 0:
			ctx = append(ctx, paintSeg{0, st.ZIndex, order[m]})
		case st.ZIndex > 0:
			ctx = append(ctx, paintSeg{3, st.ZIndex, order[m]})
		default:
			ctx = append(ctx, paintSeg{2, 0, order[m]})
		}
	}
	key := make([]paintSeg, 0, len(ctx)+1)
	for i := len(ctx) - 1; i >= 0; i-- {
		key = append(key, ctx[i])
	}
	if n == nil || !l.isContextRoot(n) {
		key = append(key, local)
	}
	return key
}

// isContextRoot reports whether the element creates a stacking
// context: positioned with an integer z-index, or a flex/grid item
// with an integer z-index.
func (l *layouter) isContextRoot(n *dom.Node) bool {
	if n.IsText() {
		return false
	}
	st := l.styles.Style(n)
	if st == nil || st.ZIndexAuto {
		return false
	}
	return st.Position != "static" || l.zIndexItem(n, st)
}

// zIndexItem reports whether the element is a flex or grid item,
// the one case where z-index applies to a non-positioned box
// (CSS Flexbox §5.4.1, CSS Grid §9.2): a static child of a flex or
// grid container participates in z-ordering like a positioned box.
// Callers combine it with their own z-index checks. inline-grid is
// absent on purpose: layout does not treat it as a grid container,
// so its children are not grid items.
func (l *layouter) zIndexItem(n *dom.Node, st *css.Style) bool {
	if st.Position != "static" {
		return false
	}
	p := n.Parent
	if p == nil || p.IsText() {
		return false
	}
	pst := l.styles.Style(p)
	if pst == nil {
		return false
	}
	switch pst.Display {
	case "flex", "inline-flex", "grid":
		return true
	}
	return false
}

// comparePaintKeys orders two keys lexicographically by layer, z and
// seq; a key that is a prefix of the other sorts first.
func comparePaintKeys(a, b []paintSeg) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i].layer != b[i].layer {
			return a[i].layer - b[i].layer
		}
		if a[i].z != b[i].z {
			if a[i].z < b[i].z {
				return -1
			}
			return 1
		}
		if a[i].seq != b[i].seq {
			if a[i].seq < b[i].seq {
				return -1
			}
			return 1
		}
	}
	return len(a) - len(b)
}

// documentOrder numbers every element under the document root in tree
// order, walking the same way buildPins does.
func (l *layouter) documentOrder() map[*dom.Node]int {
	order := map[*dom.Node]int{}
	if l.docRoot != nil {
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			order[n] = len(order)
			for _, c := range l.styles.LayoutChildren(n) {
				walk(c)
			}
		}
		walk(l.docRoot)
	}
	return order
}

// sortPrimsByPaintOrder stable-sorts the primitives into z-index
// paint order. It runs after every measurement that indexes into
// the primitive list (absRanges, box geometry) and before
// pagination, which emits page items in primitive order.
func (l *layouter) sortPrimsByPaintOrder() {
	order := l.documentOrder()
	keys := make([][]paintSeg, len(l.prims))
	idx := make([]int, len(l.prims))
	for i := range l.prims {
		keys[i] = l.primPaintKey(&l.prims[i], order)
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		return comparePaintKeys(keys[idx[i]], keys[idx[j]]) < 0
	})
	sorted := make([]prim, len(l.prims))
	for i, k := range idx {
		sorted[i] = l.prims[k]
	}
	l.prims = sorted
}

// primIsFixed reports whether the primitive belongs to a
// position:fixed subtree: any fixed ancestor-or-self makes the
// whole subtree repeat on every page of paged output.
func (l *layouter) primIsFixed(p *prim) bool {
	n := p.from
	if n == nil {
		n = p.node
	}
	for m := n; m != nil; m = m.Parent {
		if m.IsText() {
			continue
		}
		if st := l.styles.Style(m); st != nil && st.Position == "fixed" {
			return true
		}
	}
	return false
}

// buildPins builds the Pin metadata of every position:fixed and
// position:sticky block box, in flow coordinates (Issue #284). A
// sticky element whose containing block was never recorded (its
// parent is not a block box) gets no pin: it cannot be clamped, so
// it is left unpinned rather than stuck wrongly.
func (l *layouter) buildPins() map[*dom.Node]*Pin {
	if len(l.boxes) == 0 {
		return nil
	}
	byNode := make(map[*dom.Node]*boxEntry, len(l.boxes))
	for i := range l.boxes {
		byNode[l.boxes[i].node] = &l.boxes[i]
	}
	// Document order of every element, for Pin.Seq: positioned
	// subtrees are laid out deferred (fixed ones last), so neither
	// box order nor primitive order reflects tree order.
	seq := map[*dom.Node]int{}
	if l.docRoot != nil {
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			seq[n] = len(seq)
			for _, c := range l.styles.LayoutChildren(n) {
				walk(c)
			}
		}
		walk(l.docRoot)
	}
	pins := map[*dom.Node]*Pin{}
	for i := range l.boxes {
		b := &l.boxes[i]
		st := l.styles.Style(b.node)
		if st == nil || (st.Position != "fixed" && st.Position != "sticky") {
			continue
		}
		pin := &Pin{Node: b.node, X: b.bx, Y: b.by, W: b.bw, H: b.bh,
			ZIndex: st.ZIndex, ZAuto: st.ZIndexAuto, Seq: seq[b.node]}
		if st.Position == "fixed" {
			pin.Kind = PinFixed
			// The viewport position a fixed box keeps is its
			// natural position at scroll 0: the viewer treats the
			// page's top as the viewport top.
			pin.VX = b.bx
			pin.VY = b.by
		} else {
			pin.Kind = PinSticky
			var cb *boxEntry
			for anc := b.node.Parent; anc != nil; anc = anc.Parent {
				if e, ok := byNode[anc]; ok {
					cb = e
					break
				}
			}
			if cb == nil {
				continue
			}
			pin.CBX, pin.CBY, pin.CBW, pin.CBH = cb.cx, cb.cy, cb.cw, cb.ch
			pin.Top, pin.Right, pin.Bottom, pin.Left = math.NaN(), math.NaN(), math.NaN(), math.NaN()
			if v := st.Inset[css.Top]; v != nil {
				pin.Top = l.resolveLen(st, v, cb.ch)
			}
			if v := st.Inset[css.Bottom]; v != nil {
				pin.Bottom = l.resolveLen(st, v, cb.ch)
			}
			if v := st.Inset[css.Left]; v != nil {
				pin.Left = l.resolveLen(st, v, cb.cw)
			}
			if v := st.Inset[css.Right]; v != nil {
				pin.Right = l.resolveLen(st, v, cb.cw)
			}
		}
		pins[b.node] = pin
	}
	if len(pins) == 0 {
		return nil
	}
	return pins
}

// primPin returns the Pin governing the primitive: the OUTERMOST
// pinned ancestor-or-self of its source node, or nil. A pinned
// element inside another pinned subtree does not pin independently
// — the whole subtree moves rigidly with the outer pin (so a sticky
// box inside a fixed bar rides the bar instead of sticking on its
// own, and an inner z-index cannot escape an outer negative
// z-index layer).
func primPin(pins map[*dom.Node]*Pin, p *prim) *Pin {
	if len(pins) == 0 {
		return nil
	}
	n := p.from
	if n == nil {
		n = p.node
	}
	var found *Pin
	for m := n; m != nil; m = m.Parent {
		if m.IsText() {
			continue
		}
		if pin, ok := pins[m]; ok {
			found = pin
		}
	}
	return found
}

// posCtx is the containing block for absolutely positioned descendants:
// the padding box of the nearest positioned ancestor, or the initial
// containing block (the page's content box) at the bottom of the stack.
// h is set when the owning block closes, because an auto-height ancestor
// knows its height only after its in-flow content is laid out.
type posCtx struct {
	x, y, w, h float64
	pending    []posPending
}

// posPending is an absolutely positioned element waiting for its
// containing block to close. staticX/staticY record where the element
// would have started in flow, for when both insets of an axis are auto.
type posPending struct {
	n                *dom.Node
	st               *css.Style
	staticX, staticY float64
}

// rootPosCtx returns the initial containing block, creating it on first
// use. It is also the registration target of position:fixed elements.
func (l *layouter) rootPosCtx() *posCtx {
	if len(l.posStack) == 0 {
		l.posStack = append(l.posStack, &posCtx{
			x: l.opt.MarginLeft,
			y: 0,
			w: l.opt.PageWidth - l.opt.MarginLeft - l.opt.MarginRight,
			h: l.opt.PageHeight - l.opt.MarginTop - l.opt.MarginBottom,
		})
	}
	return l.posStack[0]
}

func (l *layouter) pushPosCtx(x, y, w float64) *posCtx {
	ctx := &posCtx{x: x, y: y, w: w}
	l.posStack = append(l.posStack, ctx)
	return ctx
}

func (l *layouter) popPosCtx() {
	l.posStack = l.posStack[:len(l.posStack)-1]
}

// deferAbsolute registers an out-of-flow element with its containing
// block: the root context for position:fixed, the nearest positioned
// ancestor otherwise. The element is laid out when that block closes.
// A visibility:hidden element is still laid out: it paints nothing
// (dropInvisible removes its primitives), but scripts read the box
// through offsetHeight / getBoundingClientRect — e.g. a pulldown menu
// that opens to the height of its hidden content (Issue #803).
func (l *layouter) deferAbsolute(n *dom.Node, st *css.Style, staticX, staticY float64, fixed bool) {
	if st.EmptyClip || st.EmptyClipPath {
		return
	}
	ctx := l.rootPosCtx()
	if !fixed {
		ctx = l.posStack[len(l.posStack)-1]
	}
	ctx.pending = append(ctx.pending, posPending{
		n: n, st: st, staticX: staticX, staticY: staticY,
	})
}

// flushPosCtx lays out every element deferred to ctx. The caller
// guarantees ctx.h is final. It drains in batches: laying out a
// root-level element can defer a position:fixed descendant back into
// the root context, and that element belongs to this same flush.
func (l *layouter) flushPosCtx(ctx *posCtx) {
	for len(ctx.pending) > 0 {
		pending := ctx.pending
		ctx.pending = nil
		start := len(l.prims)
		for _, p := range pending {
			l.layoutAbsolute(p, ctx)
		}
		l.recordAbsRange(start)
	}
}

// recordAbsRange notes the primitive range an out-of-flow flush
// emitted. The ranges are only measured at the end of Layout, from
// the primitives' final positions, so a relative ancestor shifting
// them afterwards (up or down) is accounted for exactly — and
// ordinary in-flow content never extends the page this way.
func (l *layouter) recordAbsRange(start int) {
	if len(l.prims) > start {
		l.absRanges = append(l.absRanges, [2]int{start, len(l.prims)})
	}
}

// absExtent returns the lowest bottom edge over all recorded
// out-of-flow ranges, reading the primitives as they now stand.
func (l *layouter) absExtent() float64 {
	bottom := 0.0
	for _, r := range l.absRanges {
		for i := r[0]; i < r[1] && i < len(l.prims); i++ {
			p := &l.prims[i]
			b := p.y + p.h
			if p.kind == pText {
				b = p.y + p.size // text prims carry no height; the baseline plus a font size is a safe bound
			}
			bottom = max(bottom, b)
		}
	}
	return bottom
}

// applyInlineRelative shifts the primitives in [start, len(prims))
// that belong to inline-level boxes with position:relative inside
// the block box n. Block boxes apply their own shift in blockWH;
// this pass covers the inline content in between. A primitive is
// owned by n when the walk from its source node reaches n through
// inline-level boxes only, accumulating their relative shifts; a
// different block-level ancestor owns it instead (and has applied
// its own pass already), so every blockWH running this pass over a
// range that contains its descendants' primitives is safe.
func (l *layouter) applyInlineRelative(start int, n *dom.Node, cw, hb float64) {
	for i := start; i < len(l.prims); i++ {
		p := &l.prims[i]
		if p.from == nil {
			continue
		}
		dx, dy := 0.0, 0.0
		owned := false
		for m := p.from; m != nil; m = m.Parent {
			if m == n {
				owned = true
				break
			}
			st := l.styles.Style(m)
			if isBlockLevel(st.Display) || st.Position == "absolute" || st.Position == "fixed" {
				break // out of flow: an inline containing block placed it already
			}
			if st.Position == "relative" {
				sx, sy := l.relativeShift(st, cw, hb)
				dx += sx
				dy += sy
			}
		}
		if !owned {
			continue
		}
		if dx != 0 || dy != 0 {
			p.x += dx
			p.y += dy
			if p.kind == pBgImage {
				p.ox += dx
				p.oy += dy
			}
			if p.kind == pGradient {
				p.gx += dx
				p.gy += dy
			}
		}
	}
}

// extractInlineAbsolutes walks one member of an inline run and
// defers every absolutely positioned descendant it finds through
// inline-level boxes (a block-level box handles its own subtree
// through flow). collectBg skips such subtrees, so without this
// pass an abspos box nested inside a <span> would vanish instead
// of being taken out of flow. The static position is approximated
// by the run's origin (x, y): the exact line position is not known
// while the run is being collected, and explicit insets are exact.
func (l *layouter) extractInlineAbsolutes(n *dom.Node, x, y float64) {
	l.extractInline(n, x, y, nil)
}

// inlineCB is an inline-level positioned box (position:relative or
// sticky on an inline or non-atomic inline-block) acting as the
// containing block of the absolutely positioned elements collected
// beneath it. Its rectangle is known only after the run is laid out.
type inlineCB struct {
	node    *dom.Node
	pending []posPending
}

// extractInline is extractInlineAbsolutes with the nearest positioned
// inline-level ancestor within the run (nil when there is none).
// Atomic inline boxes lay out as blocks that push their own posCtx, so
// they never become an inlineCB.
func (l *layouter) extractInline(n *dom.Node, x, y float64, cb *inlineCB) {
	if n.IsText() {
		return
	}
	st := l.styles.Style(n)
	if st == nil || st.Display == "none" {
		return
	}
	if st.Position == "absolute" || st.Position == "fixed" {
		if cb != nil && st.Position == "absolute" {
			if !st.EmptyClip && !st.EmptyClipPath {
				cb.pending = append(cb.pending, posPending{n: n, st: st, staticX: x, staticY: y})
			}
			return
		}
		l.deferAbsolute(n, st, x, y, st.Position == "fixed")
		return
	}
	if isBlockLevel(st.Display) {
		return
	}
	if (st.Position == "relative" || st.Position == "sticky") &&
		!inlineBlockAtomic(n, st, l.styles) && !inlineBlockMaskBox(n, st) &&
		!inlineBlockContainerBox(n, st) && !inlineBlockSizedBox(n, st) && st.Display != "inline-flex" {
		cb = &inlineCB{node: n}
		l.inlineCBs = append(l.inlineCBs, cb)
	}
	// A positioned atomic inline-block is laid out as a block container
	// with its own containing-block context, so its absolutely
	// positioned descendants are extracted by that layout. Descending
	// into it here would steal them into the outer run's context and
	// place them against the wrong block (Issue #813).
	if (st.Position == "relative" || st.Position == "sticky") &&
		(inlineBlockAtomic(n, st, l.styles) || inlineBlockMaskBox(n, st) ||
			inlineBlockContainerBox(n, st) || inlineBlockSizedBox(n, st)) {
		return
	}
	for _, c := range l.styles.LayoutChildren(n) {
		l.extractInline(c, x, y, cb)
	}
}

// takeInlineCBs returns the inline containing blocks collected since
// the last call. Call it right after the run's extraction loop, before
// the run is laid out (laying out nested content may extract again).
func (l *layouter) takeInlineCBs() []*inlineCB {
	cbs := l.inlineCBs
	l.inlineCBs = nil
	return cbs
}

// flushInlineCBs lays out the absolutely positioned elements deferred to
// inline containing blocks, after the run that produced prims[start:]
// has been laid out. The block is approximated by the union of the
// box's in-flow primitives (padding and border are not included; text
// spans its measured width and roughly its font height), shifted by the
// box's own and its inline ancestors' relative offsets, which
// applyInlineRelative applies to the in-flow primitives later. With no
// in-flow primitive it collapses to an empty box at the run origin.
func (l *layouter) flushInlineCBs(cbs []*inlineCB, start int, x, y, cw float64) {
	for _, cb := range cbs {
		if len(cb.pending) == 0 {
			continue
		}
		minX, minY, maxX, maxY := x, y, x, y
		found := false
		for i := start; i < len(l.prims); i++ {
			p := &l.prims[i]
			if !l.inFlowOf(p, cb.node) {
				continue
			}
			var x0, y0, x1, y1 float64
			switch p.kind {
			case pFill, pImage, pBgImage, pControl, pGradient:
				x0, y0, x1, y1 = p.x, p.y, p.x+p.w, p.y+p.h
			case pText:
				w := 0.0
				asc, desc := p.size, p.size*0.3
				if p.face != nil {
					w = p.face.Measure(p.text, p.size)
					asc, desc = p.face.LineAscent(p.size), p.face.LineDescent(p.size)
				}
				x0, y0, x1, y1 = p.x, p.y-asc, p.x+w, p.y+desc
			default:
				continue
			}
			if !found {
				minX, minY, maxX, maxY = x0, y0, x1, y1
				found = true
				continue
			}
			minX, minY = min(minX, x0), min(minY, y0)
			maxX, maxY = max(maxX, x1), max(maxY, y1)
		}
		dx, dy := 0.0, 0.0
		for m := cb.node; m != nil; m = m.Parent {
			ms := l.styles.Style(m)
			if ms == nil || isBlockLevel(ms.Display) {
				break
			}
			if ms.Position == "relative" {
				sx, sy := l.relativeShift(ms, cw, 0)
				dx += sx
				dy += sy
			}
		}
		l.flushPosCtx(&posCtx{x: minX + dx, y: minY + dy, w: maxX - minX, h: maxY - minY, pending: cb.pending})
	}
}

// inFlowOf reports whether p was generated by node cb or a descendant
// of it that is not itself out of flow.
func (l *layouter) inFlowOf(p *prim, cb *dom.Node) bool {
	n := p.from
	if n == nil {
		n = p.node
	}
	for m := n; m != nil; m = m.Parent {
		if m == cb {
			return true
		}
		if m.IsText() {
			continue
		}
		if ms := l.styles.Style(m); ms != nil && (ms.Position == "absolute" || ms.Position == "fixed") {
			return false
		}
	}
	return false
}

// layoutAbsolute lays out one out-of-flow element against its containing
// block. The element takes no space in flow: like a float, it is laid
// out with units suppressed and the float list cleared, and its extent
// is recorded as a primitive range so continuous pages can grow to cover it.
func (l *layouter) layoutAbsolute(p posPending, ctx *posCtx) {
	fs := p.st.FontSize.Value
	bm := l.boxMetrics(p.st, ctx.w)

	var left, right, top, bottom float64
	hasLeft := p.st.Inset[css.Left] != nil
	hasRight := p.st.Inset[css.Right] != nil
	hasTop := p.st.Inset[css.Top] != nil
	hasBottom := p.st.Inset[css.Bottom] != nil
	if hasLeft {
		left = l.resolveLen(p.st, p.st.Inset[css.Left], ctx.w)
	}
	if hasRight {
		right = l.resolveLen(p.st, p.st.Inset[css.Right], ctx.w)
	}
	if hasTop {
		top = l.resolveLen(p.st, p.st.Inset[css.Top], ctx.h)
	}
	if hasBottom {
		bottom = l.resolveLen(p.st, p.st.Inset[css.Bottom], ctx.h)
	}

	// An open modal dialog sits in the viewport's top layer: its UA style
	// (position: fixed; inset: 0; margin: auto; fit-content size) centers
	// it on each axis where the insets are zero and the margins auto. An
	// author who sets other insets or margins keeps the usual positioning
	// on that axis.
	modal := p.n.Tag == "dialog" && p.n.DialogModal
	vw, vh := l.vp.W, l.vp.H
	if vw <= 0 || vh <= 0 {
		vw, vh = ctx.w, ctx.h
	}
	centerX := modal && hasLeft && hasRight && left == 0 && right == 0 &&
		p.st.MarginAuto[css.Left] && p.st.MarginAuto[css.Right]
	centerY := modal && hasTop && hasBottom && top == 0 && bottom == 0 &&
		p.st.MarginAuto[css.Top] && p.st.MarginAuto[css.Bottom]
	if modal {
		// The backdrop covers the viewport and paints under the dialog.
		if c := l.styles.BackdropColor(p.n); c != nil {
			l.emit(prim{kind: pFill, x: 0, y: 0, w: vw, h: vh, color: *c, from: p.n})
		}
	}

	// The width follows the block rules, except that left+right with an
	// auto width stretches the box between the two insets, and an auto
	// width with at most one inset shrinks to fit the content (the
	// CSS shrink-to-fit formula over the engine's content widths). A
	// modal dialog never stretches: the UA style gives it a fit-content
	// size, so with both insets set it still shrinks to fit, whether it
	// ends up centered or placed by author insets.
	var contentW float64
	switch {
	case p.st.Width != nil:
		contentW, _ = l.cssWidth(p.st, bm, ctx.w)
	case hasLeft && hasRight && !centerX && !modal:
		contentW = l.clampWidth(p.st, ctx.w-left-right-bm.m[css.Left]-bm.m[css.Right]-bm.hExtra(), bm, ctx.w)
	default:
		avail := ctx.w - bm.m[css.Left] - bm.m[css.Right] - bm.hExtra()
		if hasLeft {
			avail -= left
		}
		if hasRight {
			avail -= right
		}
		mn, mx := l.contentWidths(p.n, p.st, ctx.w)
		contentW = l.clampWidth(p.st, min(max(mn, avail), mx), bm, ctx.w)
	}
	contentW = max(contentW, 0)
	boxW := contentW + bm.hExtra()

	// An explicit height applies to positioned boxes even though plain
	// blocks ignore it (Issue #170); blockWH's override only grows the
	// box, so taller content still wins.
	var heightOverride *float64
	if p.st.Height != nil {
		h := l.resolveBoxHeight(p.st, p.st.Height, bm, ctx.h) + bm.vExtra()
		heightOverride = &h
	}
	if heightOverride == nil && hasTop && hasBottom && !centerY && !modal {
		// Both vertical insets set with an auto height: the box
		// stretches between them, as it does horizontally. A modal
		// dialog keeps its fit-content height instead (see above).
		h := max(ctx.h-top-bottom-bm.m[css.Top]-bm.m[css.Bottom], 0)
		heightOverride = &h
	}
	// A form control never collapses below its intrinsic height, even
	// when its in-flow children (an empty icon span) have none. This is
	// a floor only: an explicit height or a top+bottom stretch above
	// still wins.
	// controlBox answers for any tag (its switch has no default), so
	// gate on the control tags, as replacedSize and the flex path do.
	var control *ctrlBox
	switch p.n.Tag {
	case "input", "select", "textarea", "button", "progress", "meter":
		control = l.controlBox(p.n, p.st, ctx.w)
	}
	if heightOverride == nil && control != nil {
		// control.h is the control's total height as drawn in flow
		// (its frame included), and heightOverride is a total box
		// height here (see the explicit-height branch above), so the
		// floor is control.h itself: adding bm.vExtra() would count
		// the element's own padding and border twice.
		h := control.h
		heightOverride = &h
	}

	// A bottom-anchored or vertically centered box must know its own
	// height before it can be placed, so measure it in a scratch pass at
	// the origin.
	var boxH float64
	if (hasBottom && !hasTop) || centerY {
		var ret float64
		savedMB := l.lastMB
		l.lastMB = 0
		l.scratch(func() {
			ret = l.blockWH(p.n, p.st, 0, 0, ctx.w, &contentW, heightOverride)
		})
		l.lastMB = savedMB
		boxH = ret - bm.m[css.Top] - bm.m[css.Bottom]
		if heightOverride != nil && boxH < *heightOverride {
			boxH = *heightOverride
		}
	}

	var boxLeft float64
	switch {
	case hasLeft:
		boxLeft = ctx.x + left + bm.m[css.Left]
	case hasRight:
		boxLeft = ctx.x + ctx.w - right - bm.m[css.Right] - boxW
	default:
		boxLeft = p.staticX + bm.m[css.Left]
	}
	if centerX {
		boxLeft = max((vw-boxW)/2, 0)
	}
	var boxTop float64
	switch {
	case hasTop:
		boxTop = ctx.y + top + bm.m[css.Top]
	case hasBottom:
		boxTop = ctx.y + ctx.h - bottom - bm.m[css.Bottom] - boxH
	default:
		boxTop = p.staticY + bm.m[css.Top]
	}
	if centerY {
		boxTop = max((vh-boxH)/2, 0)
	}

	savedMB, savedFloats := l.lastMB, l.floats
	l.lastMB, l.floats = 0, nil
	l.noUnits++
	bwStart := len(l.prims)
	ret := l.blockWH(p.n, p.st,
		boxLeft-bm.m[css.Left], boxTop-bm.m[css.Top], ctx.w,
		&contentW, heightOverride)
	l.noUnits--
	l.lastMB, l.floats = savedMB, savedFloats

	// A positioned form control must register like an in-flow one: the
	// viewer builds every click target from Page.Controls, and an
	// <input> (like the gauge elements progress/meter) has no child
	// content to draw its own frame and label.
	if control != nil {
		boxH = ret - boxTop - bm.m[css.Bottom]
		if heightOverride != nil && boxH < *heightOverride {
			boxH = *heightOverride
		}
		control.w, control.h = boxW, boxH
		ctrlStart := len(l.prims)
		if p.n.Tag == "input" || p.n.Tag == "progress" || p.n.Tag == "meter" {
			if control.kind == ctrlText {
				face := l.face(control.st)
				cfs := control.st.FontSize.Value
				control.base = boxH/2 + (face.LineAscent(cfs)-face.LineDescent(cfs))/2
			}
			control.bgOwned = true
			l.emitControl(control, boxLeft, boxTop)
		}
		l.emit(prim{kind: pControl, node: p.n, text: control.kindName,
			x: boxLeft, y: boxTop, w: boxW, h: boxH,
			fs: fs, base: control.base, color: p.st.Color})
		// blockWH shifted what it drew; the control face is emitted
		// here, after it returns, so shift it by the same amount
		// (Issue #832).
		if dx, dy := l.transformShift(p.st, boxW, boxH); dx != 0 || dy != 0 {
			l.shiftPrimRange(ctrlStart, len(l.prims), dx, dy)
		}
	}
	// A positioned replaced element that draws a picture (<img>,
	// <canvas>, <svg>) has no children for blockWH to flow, so its
	// own image prim is never created there (Issue #763: the
	// aspect-ratio thumbnail box on news.mynavi.jp). Emit it from
	// the box blockWH just laid out.
	if p.n.Tag == "img" || p.n.Tag == "canvas" || p.n.Tag == "svg" {
		// blockWH applied the transform to what it drew (the box's
		// own background and borders), resolving percentages against
		// the layout box; the picture is emitted after it returns, so
		// shift it here (Issue #832).
		imgStart := len(l.prims)
		drawnH := l.emitAbsoluteImage(p, boxLeft, boxTop, contentW, ret, bm, heightOverride, ctx.w)
		// The percentage base is the drawn border box: with an auto
		// height the layout box is empty and the picture's height
		// comes from the intrinsic ratio inside emitAbsoluteImage.
		// Correct what blockWH already shifted by the difference, so
		// the box's own background and borders move with the picture.
		dx, dy := l.transformShift(p.st, boxW, drawnH+bm.vExtra())
		if dx != 0 || dy != 0 {
			l.shiftPrimRange(imgStart, len(l.prims), dx, dy)
			ax, ay := l.transformShift(p.st, boxW, ret-boxTop-bm.m[css.Bottom])
			if ddx, ddy := dx-ax, dy-ay; ddx != 0 || ddy != 0 {
				l.shiftPrimRange(bwStart, imgStart, ddx, ddy)
			}
		}
	}
}

// emitAbsoluteImage draws the picture of a positioned <img>, <canvas>
// or <svg> from the box layoutAbsolute just computed. The picture
// fills the content box; when the box height is auto with no
// constraint (a width-only image) it falls back to the intrinsic
// ratio, as a browser does. An image that cannot be loaded draws
// nothing, like its in-flow counterpart.
// emitAbsoluteImage returns the content height it drew at, or 0 when
// it drew nothing.
func (l *layouter) emitAbsoluteImage(p posPending, boxLeft, boxTop, contentW, ret float64, bm boxm, heightOverride *float64, cbW float64) float64 {
	box := l.nodeImageBox(p.st, p.n, p.n.Attr["src"], cbW)
	if box == nil {
		return 0
	}
	boxH := ret - boxTop - bm.m[css.Bottom]
	w, h := contentW, boxH-bm.vExtra()
	if h <= 0 {
		// A height imposed by the offsets or given explicitly stays
		// empty; only an unconstrained auto height falls back to the
		// ratio nodeImageBox already derived (min/max-height applied).
		if heightOverride != nil || p.st.Height != nil {
			return 0
		}
		h = box.h
	}
	if w <= 0 || h <= 0 {
		return 0
	}
	box.w, box.h = w, h
	l.emit(box.primAt(boxLeft+bm.b[css.Left]+bm.p[css.Left], boxTop+bm.b[css.Top]+bm.p[css.Top], p.n))
	return h
}

// shiftPrims moves every primitive emitted since index start by
// (dx, dy). It implements position:relative: the box keeps its flow
// position (and its pagination units), only the drawing moves. A
// pFrame's child items are relative to the frame's origin and need no
// shift; background tile and gradient origins are absolute and do.
func (l *layouter) shiftPrims(start int, dx, dy float64) {
	l.shiftPrimRange(start, len(l.prims), dx, dy)
}

// shiftPrimRange is shiftPrims over the primitive range [start, end).
// primClip is a clip rectangle in flow coordinates, stamped on
// the primitives an overflow box clips (Issue #384). cx and cy say
// which axes clip: an axis that does not clip (a visible axis next
// to a clip axis) leaves the rectangle's extent on that axis
// unused.
type primClip struct {
	x, y, w, h float64
	cx, cy     bool
}

// intersectPrimClip combines two clips: an axis clips when either
// side clips it, and its extent is the overlap of the extents of
// the sides that clip it.
func intersectPrimClip(a, b *primClip) *primClip {
	axis := func(av, aw float64, ac bool, bv, bw float64, bc bool) (float64, float64) {
		switch {
		case ac && bc:
			lo := max(av, bv)
			return lo, max(min(av+aw, bv+bw)-lo, 0)
		case ac:
			return av, aw
		case bc:
			return bv, bw
		}
		return av, aw
	}
	out := &primClip{cx: a.cx || b.cx, cy: a.cy || b.cy}
	out.x, out.w = axis(a.x, a.w, a.cx, b.x, b.w, b.cx)
	out.y, out.h = axis(a.y, a.h, a.cy, b.y, b.h, b.cy)
	return out
}

// escapesBox reports whether a primitive belongs to a fixed or
// sticky subtree rooted strictly inside box. Such a subtree moves
// in a different frame than the box (a fixed box against the
// viewport, a sticky box against the scroll position), so the
// box's clip must not be stamped on it. A fixed or sticky box
// itself shares its frame with its content and does not count.
func (l *layouter) escapesBox(p *prim, box *dom.Node) bool {
	n := p.from
	if n == nil {
		n = p.node
	}
	for m := n; m != nil && m != box; m = m.Parent {
		if m.IsText() {
			continue
		}
		if st := l.styles.Style(m); st != nil && (st.Position == "fixed" || st.Position == "sticky") {
			return true
		}
	}
	return false
}

// stampClip assigns clip c to the primitives in [start, end),
// intersecting with any clip already present (nested overflow
// boxes). Primitives positioned against an outside containing
// block never fall in the range: they are flushed when that block
// closes.
func (l *layouter) stampClip(start, end int, c *primClip, box *dom.Node) {
	for i := start; i < end && i < len(l.prims); i++ {
		p := &l.prims[i]
		if l.escapesBox(p, box) || p.from == box {
			// Fixed and sticky subtrees rooted inside the box
			// move in a different frame; the box's own
			// primitives (its list marker, say) are not content.
			continue
		}
		if p.clip == nil {
			p.clip = c
		} else {
			p.clip = intersectPrimClip(p.clip, c)
		}
	}
}

func (l *layouter) shiftPrimRange(start, end int, dx, dy float64) {
	for i := start; i < end && i < len(l.prims); i++ {
		p := &l.prims[i]
		p.x += dx
		p.y += dy
		if p.kind == pBgImage {
			p.ox += dx
			p.oy += dy
		}
		if p.kind == pGradient {
			p.gx += dx
			p.gy += dy
		}
		if p.clip != nil {
			// The clip is shared with primitives outside the
			// shifted range: copy it before moving (Issue #384).
			c := *p.clip
			c.x += dx
			c.y += dy
			p.clip = &c
		}
	}
	// Box entries whose box emitted into the shifted range move
	// with their drawing, so Pin metadata built from them stays in
	// the same coordinates as the primitives.
	for i := range l.boxes {
		b := &l.boxes[i]
		if b.primStart >= start && b.primStart < end {
			b.bx += dx
			b.by += dy
			b.cx += dx
			b.cy += dy
		}
	}
}

// cbCtx is a containing block for the purpose of relative offsets:
// the deferred percentage resolution of position:relative boxes.
// A relative box cannot resolve a percentage top/bottom while it is
// being laid out (its containing block's height is not final), so
// blockWH defers every relative shift to the containing block's
// cbCtx, which is finalized when that block closes. h is the content
// height and definite says whether it was determined independently
// of the content (an explicit height, a flex stretch, the initial
// containing block); a percentage against an indefinite height
// resolves to 0, as in CSS 2.1.
type cbCtx struct {
	h        float64
	definite bool
	pending  []relPending
}

// relPending is one deferred relative shift. A block entry (node
// nil) shifts the primitive range [start, end) by its style's
// insets. An inline entry (node set) instead rescans the primitives
// from start for inline-level relative boxes owned by node, as
// applyInlineRelative does.
type relPending struct {
	start, end int
	st         *css.Style
	cw         float64
	node       *dom.Node
}

func (l *layouter) pushCbCtx() *cbCtx {
	ctx := &cbCtx{}
	l.relStack = append(l.relStack, ctx)
	return ctx
}

func (l *layouter) popCbCtx() {
	l.relStack = l.relStack[:len(l.relStack)-1]
}

// cbHeight reports the content height a block presents to its
// children's percentage offsets, and whether that height is
// definite. heightOverride is a border-box height imposed by flex
// stretch or by positioned layout; an explicit non-percentage
// height property is definite as well.
func (l *layouter) cbHeight(st *css.Style, bm boxm, heightOverride *float64) (float64, bool) {
	if heightOverride != nil {
		h := *heightOverride - bm.p[css.Top] - bm.p[css.Bottom] - bm.b[css.Top] - bm.b[css.Bottom]
		return max(h, 0), true
	}
	if st.Height != nil && !st.Height.HasPercent() {
		return l.resolveBoxHeight(st, st.Height, bm, 0), true
	}
	return 0, false
}

// cbDef is one entry of the layouter's definite-height stack: the
// content height a block presents to its children while they are
// laid out (Issue #390). Unlike cbCtx, which is finalized when a
// box closes for the sake of deferred relative offsets, this stack
// is resolved top-down before the children flow: a height counts
// as definite only when it comes from a specified height, from a
// percentage resolved against a definite containing block, or from
// an imposed height (flex stretch, positioned layout) — never from
// the content itself.
type cbDef struct {
	h  float64
	ok bool
}

func (l *layouter) pushCbDef(h float64, ok bool) {
	l.cbDefStack = append(l.cbDefStack, cbDef{h: h, ok: ok})
}

func (l *layouter) popCbDef() {
	l.cbDefStack = l.cbDefStack[:len(l.cbDefStack)-1]
}

// cbDefHeight reports the definite content height of the block
// whose children are being laid out now: the percentage base for
// the heights of those children.
func (l *layouter) cbDefHeight() (float64, bool) {
	if len(l.cbDefStack) == 0 {
		return 0, false
	}
	top := l.cbDefStack[len(l.cbDefStack)-1]
	return top.h, top.ok
}

// resolveHeightPct is cbHeight plus percentage resolution: a
// percentage height (including a calc() containing one) resolves
// against base when the containing block's height is definite,
// and the result is itself definite for the box's children.
func (l *layouter) resolveHeightPct(st *css.Style, bm boxm, heightOverride *float64, base float64, baseOK bool) (float64, bool) {
	if h, ok := l.cbHeight(st, bm, heightOverride); ok {
		return h, true
	}
	if st.Height != nil && st.Height.HasPercent() && baseOK {
		return l.resolveBoxHeight(st, st.Height, bm, base), true
	}
	return 0, false
}

// applyRelPending resolves every shift deferred to ctx, in the
// order the boxes closed. ctx.h is the percentage base for vertical
// insets; it counts only when ctx.definite is set.
func (l *layouter) applyRelPending(ctx *cbCtx) {
	base := 0.0
	if ctx.definite {
		base = ctx.h
	}
	for _, p := range ctx.pending {
		if p.node != nil {
			l.applyInlineRelative(p.start, p.node, p.cw, base)
			continue
		}
		if dx, dy := l.relativeShift(p.st, p.cw, base); dx != 0 || dy != 0 {
			l.shiftPrimRange(p.start, p.end, dx, dy)
		}
	}
	ctx.pending = nil
}

// deferRelative registers a closed relative box's shift with its
// containing block (the context now on top of the stack). With no
// containing context — which Layout never produces, but a direct
// block call could — the shift applies at once against a zero base.
func (l *layouter) deferRelative(start int, st *css.Style, cw float64) {
	if len(l.relStack) == 0 {
		if dx, dy := l.relativeShift(st, cw, 0); dx != 0 || dy != 0 {
			l.shiftPrims(start, dx, dy)
		}
		return
	}
	ctx := l.relStack[len(l.relStack)-1]
	ctx.pending = append(ctx.pending, relPending{start: start, end: len(l.prims), st: st, cw: cw})
}

// relativeShift resolves the visual offset of a position:relative box.
// left wins over right and top over bottom. Percentage vertical
// insets resolve against hb, the containing block's height, which
// the caller passes as 0 while that height is indefinite.
func (l *layouter) relativeShift(st *css.Style, cw, hb float64) (dx, dy float64) {
	switch {
	case st.Inset[css.Left] != nil:
		dx = l.resolveLen(st, st.Inset[css.Left], cw)
	case st.Inset[css.Right] != nil:
		dx = -l.resolveLen(st, st.Inset[css.Right], cw)
	}
	switch {
	case st.Inset[css.Top] != nil:
		dy = l.resolveLen(st, st.Inset[css.Top], hb)
	case st.Inset[css.Bottom] != nil:
		dy = -l.resolveLen(st, st.Inset[css.Bottom], hb)
	}
	return dx, dy
}

// transformShift resolves a translate-only transform into a visual
// offset. Percentages refer to the element's own border box
// (ownW/ownH), per CSS Transforms (Issue #832).
func (l *layouter) transformShift(st *css.Style, ownW, ownH float64) (dx, dy float64) {
	if !st.TransformOK {
		return 0, 0
	}
	if st.TransformTX != nil {
		dx = l.resolveLen(st, st.TransformTX, ownW)
	}
	if st.TransformTY != nil {
		dy = l.resolveLen(st, st.TransformTY, ownH)
	}
	return dx, dy
}
