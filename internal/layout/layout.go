package layout

import (
	"fmt"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/text"
)

type primKind int

const (
	pNone primKind = iota
	pLink
	pTarget
	pFill
	pHLine // horizontal line at y from x to x+w
	pVLine // vertical line at x from y to y+h
	pText
	pImage
	pRoundStroke // rounded rectangle outline; x, y, w, h is the path, lw its width
	pFrame       // iframe document: items relative to x, y, clipped to w x h
	pBgImage     // background image clipped to the border box x, y, w, h
	pGradient    // linear-gradient background clipped to the border box x, y, w, h
	pControl     // form control: node, text is its Control.Kind; x, y, w, h its box
	pBox         // measured border box, emitted only for geometry queries
	pLabel       // clickable text run of a <label>: node is the label; x, y, w, h its box
	pInlineBox   // one line fragment of an inline element's border box, emitted only for geometry queries; lw and base carry its horizontal and vertical padding+border
)

// prim is a drawing primitive in flow coordinates.
type prim struct {
	kind       primKind
	x, y, w, h float64
	lw         float64
	color      css.Color
	text       string
	size       float64
	bold       bool
	italic     bool
	face       *text.Face
	underline  bool
	strike     bool
	level      int
	id         string
	node       *dom.Node // the form control of a pControl, or of the pText that labels it
	// anchor, for a pControl merged from a frame's page, is the
	// iframe element in this document: it gives the control its
	// document-order position (see addHidden).
	anchor *dom.Node
	// clip, when set, clips this primitive to a rectangle in flow
	// coordinates: the padding box of an ancestor with a non-visible
	// overflow (Issue #384).
	clip *primClip
	// from is the node the primitive was generated from (a text node, an
	// element), for Item.Source; nil when unknown. Unlike node it carries no
	// control semantics.
	from *dom.Node
	fs   float64 // font size in points, for a pControl
	base float64 // baseline offset from the top, in points, for a pControl
	src  string
	dir  string // directory a pImage or pBgImage src resolves against
	// opacity is the alpha of a pImage or pBgImage from the element's
	// effective opacity; zero means not set (opaque). Set by dropInvisible.
	opacity float64
	// groups are the opacity groups (Issue #695) the primitive paints
	// in, outermost first. Set by dropInvisible; paginate emits them
	// as ClipItem pairs with Opacity.
	groups []opGroup
	// ofit, oposX, oposY, oiw, oih, ofs and orootFS carry the object-fit
	// data of a pImage: the keyword, the object-position, the intrinsic
	// size in points and the font and root font sizes for resolving
	// position lengths. paginate
	// turns them into the concrete rect (and clip) of the ImageItem.
	ofit     string
	oposX    css.Length
	oposY    css.Length
	oiw, oih float64
	ofs      float64
	orootFS  float64
	// rx and ry are corner radii for pFill, pRoundStroke and pBgImage
	// (top-left, top-right, bottom-right, bottom-left); all zero means square.
	rx, ry [4]float64
	// ox, oy, tw, th and repX, repY place the pBgImage tile. (ox, oy) is the
	// top-left of one tile in flow coordinates; tw, th is the tile size.
	ox, oy, tw, th float64
	repX, repY     bool
	// gx, gy, gw, gh are the gradient area (the padding box) of a pGradient,
	// (vx, vy) the unit direction of the gradient line, lineLen its length
	// and stops the resolved color stops. rx and ry clip it as for pBgImage.
	gx, gy, gw, gh  float64
	vx, vy, lineLen float64
	stops           []GradientStopF
	// gkind, gcx, gcy, grx, gry, gfrom and grepeat are the radial and
	// conic geometry and the repeat flag; see GradientItem.
	gkind    int
	gcx, gcy float64
	grx, gry float64
	gfrom    float64
	grepeat  bool
	// style is the line style for pHLine and pVLine: "" or "solid",
	// "dashed" or "dotted".
	style string
	// items is the first page of the frame document for pFrame.
	items []Item
}

// unit is an atomic vertical extent that pagination never splits, or a
// forced page break marker. keepWithNext asks pagination to keep this
// fragment with the following content when the two fit on one page.
type unit struct {
	top, bottom  float64
	forced       bool
	keepWithNext bool
}

type layouter struct {
	// printRun restricts the flowed children of wrappers that fragment
	// at named page boundaries. Its zero value leaves layout unchanged.
	printRun      printRun
	styles        *css.Computed
	fonts         *text.FontSet
	documentFonts *documentFonts
	opt           Options
	prims         []prim
	// fragSeen and fragLast track, during one inline() call in geometry
	// mode, which inline elements already started (the left padding and
	// border belong to the first fragment) and where each one's latest
	// fragment sits in prims (the last fragment gets the right side).
	fragSeen     map[*dom.Node]bool
	fragLast     map[*dom.Node]fragEnd
	units        []unit
	noUnits      int                        // >0 while laying out table cell content
	measureDepth int                        // >0 while measuring intrinsic sizes; contentWidths is also the inline-size containment gate (see contain.go) and contentWidths/inlineWidths must stay measurement-only, never size a box that is drawn as-is
	cwMemo       map[cwKey]cwVal            // memo for contentWidths (Issue #658)
	svgMemo      map[*dom.Node]string       // memo for inlineSVGSource (Issue #658)
	flexMemo     map[flexMeasureKey]float64 // memo for flexMeasure (Issue #658)
	markers      []*marker
	insideMarker *marker
	// pendingID is the id of an empty inline element, waiting for the next
	// text to attach to.
	pendingID string
	imgs      map[string]*imgInfo
	// maskTint caches tinted mask images (see mask.go) as data URIs,
	// keyed by source, color and pixel size; "" marks a failure.
	maskTint map[string]string
	srcs     map[*dom.Node]*ItemSource // memo for srcOf
	paths    map[*dom.Node]string      // memo for nodePath
	// lastMB is the bottom margin of the previous block-level sibling in
	// the current flow, for sibling margin collapsing. flow() saves and
	// restores it so nested flows start with a clean state.
	lastMB float64
	// skip is a child flow() must not lay out in place: a fieldset's
	// legend, which blockWH positions on the fieldset's top border
	// itself. blockWH saves and restores it around the flow.
	skip *dom.Node
	// err is the first error from an iframe's document or a tripped limit.
	err error
	// floats are the floated boxes of the current block formatting context,
	// in flow coordinates. Table cells and floats start with none.
	floats []floatBox
	// posStack holds the containing blocks for absolutely positioned
	// elements (see position.go); index 0 is the initial containing
	// block. absRanges records the primitive ranges the out-of-flow
	// flushes emitted; Layout measures them at the end so continuous
	// pages grow to cover positioned content.
	// docRoot is the document body, for document-order numbering
	// in buildPins.
	docRoot   *dom.Node
	posStack  []*posCtx
	inlineCBs []*inlineCB // collected by extractInline for the run being laid out
	absRanges [][2]int
	// boxes records the final border and content boxes of every
	// block-level box (see boxEntry), for building the Pin metadata
	// of position:fixed / sticky subtrees (Issue #284). Entries are
	// appended when a box closes and shifted with its primitives.
	boxes []boxEntry
	// relStack holds the containing-block heights used to resolve
	// percentage relative offsets (see position.go); every blockWH
	// pushes one context for its children and finalizes it on close.
	relStack []*cbCtx
	// cbDefStack is the definite-height stack (Issue #390): one
	// entry per block whose children are being laid out.
	cbDefStack []cbDef
	// vp is the viewport of the document being laid out, taken from
	// the Computed; viewport units resolve against it.
	vp css.Viewport
	// containerStack holds, per query container (container-type:
	// inline-size or size) whose subtree is being laid out, the
	// container state to restore when it closes (Issue #662). While
	// it is non-empty vp.ContainerW is the innermost container's content
	// width, which cqw / cqmin / cqmax resolve against, and vp.ContainerH
	// is the innermost size container's content height, which cqh resolves
	// against. The two axes are tracked independently: an inline-size
	// container replaces only the width.
	containerStack []containerState
}

// containerState is the saved container scope of a layouter: the width
// cqw units resolve against, the height cqh units resolve against, and
// whether each container axis is in scope at all (a container may be 0
// wide or a size container 0 tall, so either dimension alone is no sentinel).
type containerState struct {
	w    float64
	set  bool
	h    float64
	hSet bool
}

// pushContainer makes w the width cqw units resolve against until the
// matching popContainer. hSet is true only for a size container whose
// height is settled; otherwise the enclosing height scope is inherited
// unchanged.
func (l *layouter) pushContainer(w, h float64, hSet bool) {
	l.containerStack = append(l.containerStack, containerState{
		l.vp.ContainerW, l.vp.ContainerWSet,
		l.vp.ContainerH, l.vp.ContainerHSet,
	})
	l.vp.ContainerW, l.vp.ContainerWSet = max(w, 0), true
	if hSet {
		l.vp.ContainerH, l.vp.ContainerHSet = max(h, 0), true
	}
}

// popContainer ends the innermost pushContainer.
func (l *layouter) popContainer() {
	n := len(l.containerStack) - 1
	prev := l.containerStack[n]
	l.vp.ContainerW, l.vp.ContainerWSet = prev.w, prev.set
	l.vp.ContainerH, l.vp.ContainerHSet = prev.h, prev.hSet
	l.containerStack = l.containerStack[:n]
}

// resolveContainerQueries gives the cascade the laid-out content box of the
// query container n (w, h in pt) so that its @container rules are evaluated
// against the real size. When a result changes, the subtree of n has been
// re-styled, so block-in-inline promotion is applied to it again (the
// re-styled nodes start from unpromoted styles). It must run before any
// child of n is read. A document without @container rules returns at once.
//
// The re-styling is charged to the work budget one unit per re-styled node
// (the delta of Computed.ContainerRewalks), the same unit step uses, so a
// hostile document that makes every container re-style a large subtree
// still ends in the work-limit error.
func (l *layouter) resolveContainerQueries(n *dom.Node, w, h float64, hKnown bool) {
	if l.styles == nil {
		return
	}
	before := l.styles.ContainerRewalks()
	changed := l.styles.ResolveContainer(n, w/0.75, h/0.75, hKnown)
	l.charge(l.styles.ContainerRewalks() - before)
	if !changed {
		return
	}
	// n itself is a block container here and keeps its style; only its
	// children were re-styled.
	for _, c := range l.styles.LayoutChildren(n) {
		promoteBlockInInline(c, l.styles)
	}
}

// maxLayoutWork bounds the work one document may cause. Nested tables lay
// out their cells repeatedly at every level, so cost grows exponentially
// with depth; this turns a hostile document into an error instead of a
// hang. A variable so tests can lower it.
var maxLayoutWork = 30_000_000

// step counts one unit of layout work and records an error once the budget
// is spent. The counter is shared by every nested layout of one conversion
// (Options.work). Callers check l.err to unwind.
func (l *layouter) step() {
	l.charge(1)
}

// charge adds n units of layout work to the shared budget. Text layout is
// charged per rune (see paragraphs), so a document cannot hide expensive
// content inside a moderate number of calls: re-laying out a large text
// costs in proportion to its length every time.
func (l *layouter) charge(n int) {
	if l.err != nil {
		return
	}
	if l.opt.work == nil {
		l.opt.work = new(int)
	}
	*l.opt.work += n
	if *l.opt.work > maxLayoutWork {
		l.err = fmt.Errorf("layout: document is too complex (work limit %d exceeded)", maxLayoutWork)
	}
}

// boxm holds resolved margin, padding, and border widths (top, right, bottom, left).
type boxm struct{ m, p, b [4]float64 }

func (bm boxm) hExtra() float64 {
	return bm.p[css.Right] + bm.p[css.Left] + bm.b[css.Right] + bm.b[css.Left]
}

func (l *layouter) boxMetrics(st *css.Style, cw float64) boxm {
	var bm boxm
	for i := 0; i < 4; i++ {
		bm.m[i] = l.resolveLen(st, &st.Margin[i], cw)
		bm.p[i] = max(0, l.resolveLen(st, &st.Padding[i], cw))
		if s := st.BorderStyle[i]; s != "none" && s != "hidden" && s != "" {
			bm.b[i] = max(0, l.resolveLen(st, &st.BorderWidth[i], cw))
		}
	}
	return bm
}

func (l *layouter) emit(p prim) { l.prims = append(l.prims, p) }

func (l *layouter) reserve() int {
	l.prims = append(l.prims, prim{})
	return len(l.prims) - 1
}

func (l *layouter) addUnit(top, bottom float64) {
	if l.noUnits == 0 {
		l.units = append(l.units, unit{top: top, bottom: bottom})
	}
}

func (l *layouter) forceBreak() {
	if l.noUnits == 0 && !l.opt.Continuous {
		l.units = append(l.units, unit{forced: true})
	}
}

// breakBefore inserts a forced page break when the box asks for one. Inside
// a table cell (noUnits > 0) and on inline layout it does nothing.
func (l *layouter) breakBefore(st *css.Style) {
	if st.PageBreakBefore {
		l.forceBreak()
	}
}

// finishBreakAfter records keep-with-next and a forced break after the box
// whose units start at index before.
func (l *layouter) finishBreakAfter(st *css.Style, before int) {
	if st.PageBreakAfterAvoid {
		l.markKeepWithNext(before)
	}
	if st.PageBreakAfter {
		l.forceBreak()
	}
}

// markKeepWithNext marks the last fragment of the box just laid out so
// pagination can keep it with the following content.
func (l *layouter) markKeepWithNext(before int) {
	if l.noUnits > 0 {
		return
	}
	for i := len(l.units) - 1; i >= before && i >= 0; i-- {
		if !l.units[i].forced {
			l.units[i].keepWithNext = true
			return
		}
	}
}

// isBareWhitespace reports whether a pending inline run consists only
// of whitespace text nodes (no elements at all).
func isBareWhitespace(run []*dom.Node) bool {
	if len(run) == 0 {
		return false
	}
	for _, n := range run {
		if !n.IsText() || strings.Trim(n.Text, " \t\n\r\f\v") != "" {
			return false
		}
	}
	return true
}

// isWhitespaceRun reports whether a pending inline run contains nothing
// but whitespace text and elements that do not paint their own backgrounds.
func (l *layouter) isWhitespaceRun(run []*dom.Node) bool {
	var check func(n *dom.Node) bool
	check = func(n *dom.Node) bool {
		if n.IsText() {
			// Only ASCII whitespace counts; U+00A0 (&nbsp;) is visible content.
			return strings.Trim(n.Text, " \t\n\r\f\v") == ""
		}
		if n.Tag == "input" && strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			return true // draws no box
		}
		if n.Tag == "br" || n.Tag == "q" || n.Tag == "img" || n.Tag == "canvas" || n.Tag == "svg" || n.Tag == "input" || n.Tag == "select" || n.Tag == "textarea" || n.Tag == "button" || n.Tag == "progress" || n.Tag == "meter" {
			return false
		}
		if st := l.styles.Style(n); st != nil &&
			(st.BackgroundImage != "" || st.BackgroundGradient != nil || maskApplies(st)) {
			return false
		}
		for _, c := range l.styles.LayoutChildren(n) {
			if !check(c) {
				return false
			}
		}
		return true
	}
	for _, n := range run {
		if !check(n) {
			return false
		}
	}
	return true
}

// avail returns the usable height of one page.
func (l *layouter) avail() float64 {
	return l.opt.PageHeight - l.opt.MarginTop - l.opt.MarginBottom
}

// mergeUnits replaces the units added since index before with a single
// unit covering [top, bottom]. It reports false (and changes nothing)
// when a forced page break sits among them.
func (l *layouter) mergeUnits(before int, top, bottom float64) bool {
	if l.noUnits > 0 {
		return false
	}
	// Like the box's own page-break-after, keep-with-next comes only from
	// the last inner unit; a heading followed by more content must not glue
	// the whole box to what follows it.
	keep := false
	// The merged unit must still cover content that overflows the box
	// itself: a box with a definite height (say height:100% on body)
	// does not grow with its contents, but the contents are drawn past
	// its bottom all the same. Merging them into the box's own extent
	// would tell pagination the document ends at the box's bottom and
	// strand the overflow where no page (or scroll position) reaches.
	merged := unit{top: top, bottom: bottom}
	for i := before; i < len(l.units); i++ {
		if l.units[i].forced {
			return false
		}
		keep = l.units[i].keepWithNext
		merged.top = min(merged.top, l.units[i].top)
		merged.bottom = max(merged.bottom, l.units[i].bottom)
	}
	merged.keepWithNext = keep
	// A merged unit taller than one page cannot be kept together
	// anyway, and in paginated output it would swallow the page
	// breaks inside it. Decline then, so the caller falls back to
	// extending the inner units over the box and they stay
	// splittable (in continuous output they still size the page).
	if merged.bottom-merged.top > l.avail() {
		return false
	}
	if len(l.units) == before {
		l.units = append(l.units, merged)
		return true
	}
	l.units[before] = merged
	l.units = l.units[:before+1]
	return true
}

// extendUnits stretches the units added since index before to cover a
// box's border and padding, so they stay on the same page as its content.
func (l *layouter) extendUnits(before int, top, bottom float64) {
	first, last := -1, -1
	for i := before; i < len(l.units); i++ {
		if !l.units[i].forced {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return
	}
	l.units[first].top = min(l.units[first].top, top)
	l.units[last].bottom = max(l.units[last].bottom, bottom)
}

// scratch runs f and discards everything it emitted; used for measuring.
// boxEntry is one block-level box's final geometry in flow
// coordinates: the border box (bx, by, bw, bh) and the content box
// (cx, cy, cw, ch). primStart is the index of the first primitive
// the box emitted, so relative shifts of a range containing it can
// move the entry with its drawing.
type boxEntry struct {
	node      *dom.Node
	primStart int
	bx, by    float64
	bw, bh    float64
	cx, cy    float64
	cw, ch    float64
}

func (l *layouter) scratch(f func()) {
	loadprofile.Count("layout.scratch")
	np, nu, nf := len(l.prims), len(l.units), len(l.floats)
	nb := len(l.boxes)
	defer func() { l.boxes = l.boxes[:nb] }()
	mk := append([]*marker(nil), l.markers...)
	imk := l.insideMarker
	savedAbsRanges := len(l.absRanges)
	defer func() { l.absRanges = l.absRanges[:savedAbsRanges] }()
	// Absolutely positioned elements a measuring pass defers must not
	// survive it: the real pass defers them again. The stack depth is
	// balanced by blockWH's push/pop, so only the pending lengths of
	// the contexts present at entry need restoring.
	pending := make([]int, len(l.posStack))
	for i, ctx := range l.posStack {
		pending[i] = len(ctx.pending)
	}
	relPending := make([]int, len(l.relStack))
	for i, ctx := range l.relStack {
		relPending[i] = len(ctx.pending)
	}
	f()
	l.prims, l.units, l.markers, l.insideMarker = l.prims[:np], l.units[:nu], mk, imk
	if len(l.floats) >= nf {
		l.floats = l.floats[:nf]
	}
	for i, n := range pending {
		if i < len(l.posStack) {
			l.posStack[i].pending = l.posStack[i].pending[:n]
		}
	}
	for i, n := range relPending {
		if i < len(l.relStack) {
			l.relStack[i].pending = l.relStack[i].pending[:n]
		}
	}
}

// face returns the face for st's font-family list and weight.
func (l *layouter) face(st *css.Style) *text.Face {
	return l.documentFonts.face(l.fonts, st)
}

// faceForRune returns the face that draws r in st: the style's face, or the
// default face when the style's face lacks a glyph that the default has.
func (l *layouter) faceForRune(st *css.Style, r rune) *text.Face {
	f := l.face(st)
	if f.GlyphID(r) == 0 {
		if fb := l.fonts.FallbackFor(f, r, st.Bold()); fb != nil {
			return fb
		}
	}
	return f
}

// fontUnits returns the point sizes of the font-relative ch and ex
// units for st. 1ch is the advance of the '0' glyph in the element's
// font (the CSS definition), falling back to 0.5em when the face has
// no usable '0' advance. 1ex stays approximated as 0.5em: the engine
// does not read x-height metrics, and 0.5em is the spec's own
// fallback when the x-height cannot be determined.
func (l *layouter) fontUnits(st *css.Style) (chPt, exPt float64) {
	exPt = st.FontSize.Value * 0.5
	chPt = exPt
	if f := l.faceForRune(st, '0'); f != nil {
		if adv := f.Advance('0', st.FontSize.Value); adv > 0 {
			chPt = adv
		}
	}
	return chPt, exPt
}

// resolveLen resolves v against st's own font metrics, so ch (also
// inside calc() and min()/max()/clamp()) uses the real '0' advance of
// the element's font. The font is consulted only when v actually
// contains a ch term; other lengths take the plain ResolveVP path,
// so ordinary layout performs no extra face lookups. Call sites
// without the element's style at hand keep ResolveVP's 0.5em
// approximation.
func (l *layouter) resolveLen(st *css.Style, v *css.Length, percentBase float64) float64 {
	if v == nil {
		return 0
	}
	if !v.HasCh() {
		return v.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), percentBase)
	}
	chPt, exPt := l.fontUnits(st)
	return v.ResolveFont(l.vp, st.FontSize.Value, st.RemBase(), percentBase, chPt, exPt)
}

// metrics returns the line-box ascent and descent contributed by st,
// including half-leading from its line-height.
func (l *layouter) metrics(st *css.Style) (asc, desc float64) {
	f, fs := l.face(st), st.FontSize.Value
	a, d := f.LineAscent(fs), f.LineDescent(fs)
	lh := a + d
	if st.LineHeightPt > 0 {
		lh = st.LineHeightPt
	} else if st.LineHeight > 0 {
		lh = st.LineHeight * fs
	}
	if st.LineScale > 0 {
		lh *= st.LineScale
	}
	half := (lh - (a + d)) / 2
	return a + half, d + half
}

func isBlockLevel(display string) bool {
	switch display {
	case "block", "list-item", "table", "table-row", "table-cell", "table-row-group", "table-caption", "flex", "inline-flex", "grid":
		return true
	}
	return false
}

// isFlexDisplay reports whether display makes the element a flex
// container. In normal flow inline-flex is laid out as an atomic inline box
// (Issue #609) and keeps its internal flex layout; a block-level flex
// container is laid out as before.
func isFlexDisplay(display string) bool {
	return display == "flex" || display == "inline-flex"
}

// boxRadii resolves the border radii of a w x h border box. X percentages
// refer to the box width and Y percentages to the box height. Following CSS
// (§5.5), if the radii on any side add up to more than that side's length,
// all radii are scaled down by the same factor.
func boxRadii(vp css.Viewport, st *css.Style, w, h float64) (rx, ry [4]float64) {
	fs := st.FontSize.Value
	for i := 0; i < 4; i++ {
		rx[i] = max(0, st.BorderRadiusX[i].ResolveVP(vp, fs, st.RemBase(), w))
		ry[i] = max(0, st.BorderRadiusY[i].ResolveVP(vp, fs, st.RemBase(), h))
		if rx[i] == 0 || ry[i] == 0 {
			// A corner with a zero radius on either axis is square.
			rx[i], ry[i] = 0, 0
		}
	}
	f := 1.0
	fit := func(sum, length float64) {
		if sum > length && sum > 0 {
			f = min(f, length/sum)
		}
	}
	fit(rx[css.TopLeft]+rx[css.TopRight], w)
	fit(rx[css.BottomLeft]+rx[css.BottomRight], w)
	fit(ry[css.TopLeft]+ry[css.BottomLeft], h)
	fit(ry[css.TopRight]+ry[css.BottomRight], h)
	if f < 1 {
		for i := 0; i < 4; i++ {
			rx[i] *= f
			ry[i] *= f
		}
	}
	return rx, ry
}

// isRounded reports whether any corner has a non-zero radius.
func isRounded(rx, ry [4]float64) bool {
	for i := 0; i < 4; i++ {
		if rx[i] > 0 && ry[i] > 0 {
			return true
		}
	}
	return false
}

// drawBorders draws the borders of a box. With rounded corners and a uniform
// border (same width and color on every side) it emits one rounded stroke;
// borders that differ per side fall back to four straight lines, which ignore
// the radii. The rounded stroke is solid only, so a box with any dashed,
// dotted or double side also falls back to straight lines.
func (l *layouter) drawBorders(n *dom.Node, st *css.Style, bm boxm, x, y, w, h float64, rx, ry [4]float64) {
	start := len(l.prims)
	defer func() {
		for i := start; i < len(l.prims); i++ {
			l.prims[i].from = n
		}
	}()
	b := bm.b
	allSolid := true
	for _, s := range st.BorderStyle {
		if s != "solid" {
			allSolid = false
		}
	}
	if allSolid && isRounded(rx, ry) && b[0] > 0 && b[0] == b[1] && b[0] == b[2] && b[0] == b[3] &&
		st.BorderColor[0] == st.BorderColor[1] && st.BorderColor[0] == st.BorderColor[2] && st.BorderColor[0] == st.BorderColor[3] {
		// Stroke along the middle of the border: inset the box by half the
		// width and shrink the radii to match.
		half := b[0] / 2
		p := prim{kind: pRoundStroke, x: x + half, y: y + half, w: max(w-b[0], 0), h: max(h-b[0], 0), lw: b[0], color: st.BorderColor[0]}
		for i := 0; i < 4; i++ {
			p.rx[i] = max(rx[i]-half, 0)
			p.ry[i] = max(ry[i]-half, 0)
		}
		l.emit(p)
		return
	}
	if b[css.Top] > 0 {
		l.emitBorderLine(pHLine, x, y+b[css.Top]/2, w, b[css.Top], st.BorderColor[css.Top], st.BorderStyle[css.Top])
	}
	if b[css.Bottom] > 0 {
		l.emitBorderLine(pHLine, x, y+h-b[css.Bottom]/2, w, b[css.Bottom], st.BorderColor[css.Bottom], st.BorderStyle[css.Bottom])
	}
	if b[css.Left] > 0 {
		l.emitBorderLine(pVLine, x+b[css.Left]/2, y, h, b[css.Left], st.BorderColor[css.Left], st.BorderStyle[css.Left])
	}
	if b[css.Right] > 0 {
		l.emitBorderLine(pVLine, x+w-b[css.Right]/2, y, h, b[css.Right], st.BorderColor[css.Right], st.BorderStyle[css.Right])
	}
}

// firstLegendChild returns a fieldset's first legend element child, the
// one the HTML rendering rules place on the fieldset's top border. Any
// later legend is an ordinary block.
func firstLegendChild(fieldset *dom.Node) *dom.Node {
	for _, c := range fieldset.Children {
		if !c.IsText() && c.Tag == "legend" {
			return c
		}
	}
	return nil
}

// measureLegend lays the legend out in a scratch pass at the fieldset's
// content width to learn its height, and measures its text to learn how
// much of the top border it interrupts: the gap starts at the legend's
// left margin edge (x is the fieldset's content x) and spans the text
// plus the legend's own padding and border.
func (l *layouter) measureLegend(legend *dom.Node, st *css.Style, x, cw float64) (h, gapX, gapW float64) {
	savedMB := l.lastMB
	l.lastMB = 0
	l.scratch(func() {
		h = l.block(legend, st, x, 0, cw)
	})
	l.lastMB = savedMB
	lbm := l.boxMetrics(st, cw)
	gapX = x + lbm.m[css.Left]
	gapW = lbm.hExtra()
	face := l.face(st)
	for _, r := range nodeText(legend) {
		gapW += face.Advance(r, st.FontSize.Value)
	}
	return h, gapX, gapW
}

// drawFieldsetBorders draws a fieldset's borders with a gap in the top
// border behind the legend: the other three sides (and the vertical
// extents) come from drawBorders with the top width zeroed, then the top
// border is emitted as the two segments outside [gapX, gapX+gapW].
func (l *layouter) drawFieldsetBorders(n *dom.Node, st *css.Style, bm boxm, x, y, w, h, gapX, gapW float64) {
	start := len(l.prims)
	defer func() {
		for i := start; i < len(l.prims); i++ {
			l.prims[i].from = n
		}
	}()
	noTop := bm
	noTop.b[css.Top] = 0
	l.drawBorders(n, st, noTop, x, y, w, h, [4]float64{}, [4]float64{})
	lw := bm.b[css.Top]
	ly := y + lw/2
	color, style := st.BorderColor[css.Top], st.BorderStyle[css.Top]
	if gapX > x {
		l.emitBorderLine(pHLine, x, ly, gapX-x, lw, color, style)
	}
	if end := gapX + gapW; end < x+w {
		l.emitBorderLine(pHLine, end, ly, x+w-end, lw, color, style)
	}
}

// emitBorderLine emits one border side centered on (x, y) with length n
// along its axis (width for pHLine, height for pVLine). A double border of
// width lw becomes two solid lines of lw/3, offset by lw/3 either side of the
// center, so the PDF layer only needs to know about dashes and dots.
func (l *layouter) emitBorderLine(kind primKind, x, y, n, lw float64, color css.Color, style string) {
	mk := func(x, y, lw float64, style string) prim {
		p := prim{kind: kind, x: x, y: y, lw: lw, color: color, style: style}
		if kind == pHLine {
			p.w = n
		} else {
			p.h = n
		}
		return p
	}
	if style != "double" {
		l.emit(mk(x, y, lw, style))
		return
	}
	third := lw / 3
	if kind == pHLine {
		l.emit(mk(x, y-third, third, ""))
		l.emit(mk(x, y+third, third, ""))
	} else {
		l.emit(mk(x-third, y, third, ""))
		l.emit(mk(x+third, y, third, ""))
	}
}

// block lays out element n as a block box inside a containing block whose
// content box has x-origin x and width cw, starting at flow position y.
// It returns the y position below the box including its bottom margin.
func (l *layouter) block(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	return l.blockW(n, st, x, y, cw, nil)
}

// blockW is block with an optional forced content-box width, used by flex
// layout where the flex algorithm, not the width property, decides how
// wide an item is. cw is still the containing block's width, used to
// resolve percentages in margins and padding.
func (l *layouter) blockW(n *dom.Node, st *css.Style, x, y, cw float64, widthOverride *float64) float64 {
	return l.blockWH(n, st, x, y, cw, widthOverride, nil)
}

// blockWH is blockW with an optional minimum border-box height, used by
// flex stretch: the box grows to the height, its background and borders
// cover it, and content keeps its natural layout at the top.
func (l *layouter) blockWH(n *dom.Node, st *css.Style, x, y, cw float64, widthOverride, heightOverride *float64) float64 {
	edges := l.printRun.edges[n]
	st = fragmentStyle(st, edges)
	// primStart marks where this box's drawing begins, so a relative
	// box can shift everything it emitted once its size is known.
	primStart := len(l.prims)
	// floatStart marks the floats that existed before this box's
	// subtree is laid out, so a block formatting context can grow to
	// contain the floats placed inside it (Issue #832).
	floatStart := len(l.floats)
	// The definite height of this box's containing block: the
	// percentage base for this box's own height (Issue #390).
	parentH, parentOK := l.cbDefHeight()
	// This box is the containing block of its children: their
	// percentage relative offsets resolve against its height, which
	// is known only when the box closes (see finalizeCbCtx).
	ownCb := l.pushCbCtx()
	fs := st.FontSize.Value
	bm := l.boxMetrics(st, cw)
	// This box's own definite content height, resolved top-down so
	// its children can resolve percentage heights against it while
	// they flow (Issue #390).
	ownH, ownOK := l.resolveHeightPct(st, bm, heightOverride, parentH, parentOK)
	l.pushCbDef(ownH, ownOK)
	// A percentage height that cannot resolve against an indefinite
	// containing block behaves as auto (CSS Sizing 3), so the
	// aspect-ratio transfers below apply to it as they do to an
	// unspecified height.
	heightAuto := st.Height == nil || !ownOK
	var contentW float64
	if widthOverride != nil {
		contentW = *widthOverride
	} else if w, ok := l.cssWidth(st, bm, cw); ok {
		contentW = w
	} else if st.WidthKeyword != "" {
		// An intrinsic width keyword sizes the box from its content
		// instead of filling the containing block (Issue #438: GitHub's
		// marquee list is width: max-content inside an overflow: hidden
		// wrapper and must stay one wide band).
		mn, mx := l.contentWidths(n, st, cw)
		avail := cw - bm.m[css.Left] - bm.m[css.Right] - bm.hExtra()
		w := mx
		switch st.WidthKeyword {
		case "min-content":
			w = mn
		case "fit-content":
			w = min(max(mn, avail), mx)
		}
		contentW = l.clampWidth(st, w, bm, cw)
	} else if st.AspectRatio > 0 && ownOK && widthOverride == nil {
		// The ratio transfers the final height, i.e. after the
		// min/max-height clamp that the height itself goes through
		// below: height:200px with max-height:100px and a 1/1 ratio
		// makes a 100x100 box, not a 200-wide one.
		if rw, ok := ratioContentWidth(st, bm, l.clampHeight(st, ownH, bm, parentH, parentOK)); ok {
			contentW = l.clampWidth(st, rw, bm, cw)
		}
	} else {
		contentW = l.clampWidth(st, cw-bm.m[css.Left]-bm.m[css.Right]-bm.hExtra(), bm, cw)
	}
	contentW = max(contentW, 0)
	if heightAuto && heightOverride == nil && !ownOK {
		if rh, ok := ratioContentHeight(st, bm, contentW); ok && rh > 0 {
			// Clamp before publishing the height: children resolve
			// percentage heights against the final height, so the
			// definite height must already include min/max-height.
			// The stack top is this box's own entry, pushed above
			// and popped only when this box closes.
			rh = l.clampHeight(st, rh, bm, parentH, parentOK)
			ownH, ownOK = rh, true
			if len(l.cbDefStack) > 0 {
				l.cbDefStack[len(l.cbDefStack)-1] = cbDef{h: rh, ok: true}
			}
		}
	}
	// A query container (Issue #662): its content width is final here, so
	// cqw units in the subtree resolve against it; for a size container,
	// cqh units resolve against its settled content height. The box's own
	// width, margins and padding were resolved above against the enclosing
	// container, as in CSS. Popped just before blockWH returns.
	blockC := l.blockSizeContained(n, st)
	ciH := 0.0
	hC, hCOK := ownH, ownOK
	if blockC {
		loadprofile.Count("layout.blockSizeContained")
		if !ownOK {
			ciH = l.containIntrinsicHeight(st, parentH, parentOK)
			hC = l.clampHeight(st, ciH, bm, parentH, parentOK)
		}
		hCOK = true
	}

	// Block-axis containment settles a size container's auto height here, before
	// any child is laid out, so height queries and (later) cqh read a definite
	// value and no circularity arises. A specified height is used as-is.
	establishesContainer := l.styles.ContainerEligible(n, st)
	if establishesContainer {
		l.pushContainer(contentW, hC, hCOK && st.ContainerType == "size")
		l.resolveContainerQueries(n, contentW, hC, hCOK && st.ContainerType == "size")
	}
	boxX := x + bm.m[css.Left]
	boxW := contentW + bm.hExtra()
	if widthOverride == nil {
		// Auto horizontal margins share the space a narrower box
		// leaves (CSS 2.2 §10.3.3): both auto centers the box, a lone
		// auto left margin pushes it to the right.
		free := cw - bm.m[css.Left] - bm.m[css.Right] - boxW
		switch {
		case free <= 0:
		case st.MarginAuto[css.Left] && st.MarginAuto[css.Right]:
			boxX += free / 2
		case st.MarginAuto[css.Left]:
			boxX += free
		}
	}
	// Sibling margin collapsing (CSS 2.1 §8.3.1, simplified): the gap
	// between two block siblings is max(prev bottom margin, this top
	// margin), not their sum. y already includes the previous margin, so
	// shift up by the overlap. Parent/child collapsing is done only for the
	// bottom side (a last child's bottom margin escapes an auto-height
	// parent, see below); a first child's top margin does not collapse
	// with its parent's yet. Negative margins are not collapsed.
	overlap := 0.0
	if l.lastMB >= 0 && bm.m[css.Top] >= 0 {
		overlap = min(l.lastMB, bm.m[css.Top])
	}
	top := y + bm.m[css.Top] - overlap
	l.breakBefore(st)
	shadowSlots, colorSlot, imageSlot := l.reserveBackground(st)
	before := len(l.units)

	cx := boxX + bm.b[css.Left] + bm.p[css.Left]
	var ownOutside, savedInside *marker
	var hasInside bool
	if st.Display == "list-item" {
		if m := l.newMarker(n, st, cx); m != nil {
			if st.ListStylePosition == "inside" {
				savedInside, hasInside = l.insideMarker, true
				l.insideMarker = m
			} else {
				ownOutside = m
				l.markers = append(l.markers, m)
			}
		}
	}
	// A fieldset's first legend child straddles the top border instead
	// of taking an in-flow line inside it (the HTML rendering rules):
	// the visible box starts halfway down the legend, the content
	// starts below the legend, and the legend itself is laid out at the
	// box's top after the flow. legendH is 0 when there is no legend.
	var legend *dom.Node
	var legendSt *css.Style
	var legendH, legendGapX, legendGapW float64
	boxTop := top
	if n.Tag == "fieldset" && st.Display != "grid" && !isFlexDisplay(st.Display) {
		if lg := firstLegendChild(n); lg != nil {
			if lst := l.styles.Style(lg); lst.Display != "none" {
				legend, legendSt = lg, lst
				legendH, legendGapX, legendGapW = l.measureLegend(legend, legendSt, cx, contentW)
				boxTop = top + legendH/2
			}
		}
	}
	// A positioned box is the containing block for its absolutely
	// positioned descendants; they are laid out when it closes, once
	// its padding box (in particular its height) is final.
	var pctx *posCtx
	if st.Position != "static" {
		pctx = l.pushPosCtx(boxX+bm.b[css.Left], boxTop+bm.b[css.Top],
			contentW+bm.p[css.Left]+bm.p[css.Right])
	}
	// A non-visible overflow clips the box's content to its
	// padding box (Issue #384); Style.OverflowClips applies the
	// computed-value adjustment between the axes. contentStart
	// marks where the content's primitives begin; they are
	// stamped once the height is final.
	clipX, clipY := st.OverflowClips()
	clipsContent := clipX || clipY
	contentStart := len(l.prims)
	var end float64
	effMB := bm.m[css.Bottom] // bottom margin after parent/child collapsing
	if st.Display == "grid" {
		end = l.gridContent(n, st, cx, top+bm.b[css.Top]+bm.p[css.Top], contentW, ownH, ownOK, parentH, parentOK)
	} else if isFlexDisplay(st.Display) {
		end = l.flexContent(n, st, cx, top+bm.b[css.Top]+bm.p[css.Top], contentW, bm, ownH, ownOK, parentH, parentOK)
	} else if legend != nil {
		contentY := max(boxTop+bm.b[css.Top], top+legendH) + bm.p[css.Top]
		prevSkip := l.skip
		l.skip = legend
		end, _ = l.flow(n, st, cx, contentY, contentW)
		l.skip = prevSkip
	} else {
		var endMB float64
		end, endMB = l.flow(n, st, cx, top+bm.b[css.Top]+bm.p[css.Top], contentW)
		// Bottom parent/child collapsing (CSS 2.2 §8.3.1): the last
		// child's bottom margin escapes an auto-height parent that has
		// no bottom padding or border and does not clip, and merges
		// with the parent's own bottom margin. Flex items and absolute
		// boxes (widthOverride set), floats and fixed/absolute boxes
		// establish their own formatting context and never collapse.
		// A block-contained box is treated as having no content, so its
		// last child's bottom margin does not escape either (effMB stays
		// the box's own bottom margin).
		if endMB > 0 && bm.m[css.Bottom] >= 0 && st.Height == nil && heightOverride == nil &&
			widthOverride == nil && !isFloated(n, st) && st.Position != "absolute" && st.Position != "fixed" &&
			bm.p[css.Bottom] == 0 && bm.b[css.Bottom] == 0 && !clipsContent && !blockC {
			end -= endMB
			effMB = max(bm.m[css.Bottom], endMB)
		}
	}
	if hasInside {
		l.insideMarker = savedInside
	}
	if ownOutside != nil {
		// If the list item had no inline line to attach its outside marker to
		// (e.g. an empty <li> or one containing only empty blocks), emit the
		// marker at the first line position of the box.
		for i, m := range l.markers {
			if m == ownOutside {
				l.markers = append(l.markers[:i], l.markers[i+1:]...)
				contentTop := top + bm.b[css.Top] + bm.p[css.Top]
				asc, desc := l.metrics(st)
				l.emitOutsideMarker(ownOutside, contentTop+asc)
				if end <= contentTop {
					end = contentTop + asc + desc
				}
				break
			}
		}
	}
	if edges&continuation == 0 && (n.Attr["id"] != "" || len(n.Tag) == 2 && n.Tag[0] == 'h' && n.Tag[1] >= '1' && n.Tag[1] <= '6') {
		level := 0
		if len(n.Tag) == 2 && n.Tag[0] == 'h' && n.Tag[1] >= '1' && n.Tag[1] <= '6' {
			level = int(n.Tag[1] - '0')
		}
		targetY := top
		if before < len(l.units) {
			targetY = l.units[before].top
		}
		l.emit(prim{kind: pTarget, x: boxX, y: top, w: targetY, id: n.Attr["id"], level: level, text: nodeText(n)})
	}
	// Block-axis containment: the children were laid out above and
	// overflow the box, but they contribute no height to it. Their
	// height is discarded first; the specified-height, aspect-ratio,
	// heightOverride and min/max-height processing below still applies
	// unchanged, including the heightOverride stretch on top of the
	// contained height.
	if blockC && heightAuto {
		contentStartY := top + bm.b[css.Top] + bm.p[css.Top]
		if legend != nil {
			contentStartY = max(boxTop+bm.b[css.Top], top+legendH) + bm.p[css.Top]
		}
		// The contain-intrinsic height (ciH), settled before the children were
		// laid out, is the box's content height; min/max-height processing below
		// still clamps it.
		end = contentStartY + ciH
	}
	// A block that clips its content establishes a block formatting
	// context, so with an automatic height it grows to contain floats
	// placed inside it (CSS 2.2 §10.6.7; Issue #832: mainichi.jp's
	// overflow:hidden <dl> items must contain their floated logo <dt>,
	// or the clip cuts the logo). Floats from nested formatting
	// contexts are in the list too, but the nested box already reaches
	// their bottom, so counting them again is harmless.
	if clipsContent && heightAuto {
		for _, f := range l.floats[floatStart:] {
			end = max(end, f.bot)
		}
	}
	bottom := end + bm.p[css.Bottom] + bm.b[css.Bottom]
	if l.opt.Continuous && dom.PlaintextEditor(n) {
		// An empty editing host still has a line for the caret. Text edits
		// can also introduce literal line breaks without adding DOM elements.
		lines := 1
		for _, child := range n.Children {
			lines += strings.Count(child.Text, "\n")
		}
		ascent, descent := l.metrics(st)
		bottom = max(bottom, top+bm.b[css.Top]+bm.p[css.Top]+float64(lines)*(ascent+descent)+bm.p[css.Bottom]+bm.b[css.Bottom])
	}
	// Pop the container scope while resolving this box's own height
	// lengths below: a container's own lengths resolve against the
	// enclosing container, not against itself. Restore it after the clamp.
	if establishesContainer {
		l.popContainer()
	}

	// A specified height sets the content-box height (Issues #155
	// and #380): the box is exactly that tall, so an empty element
	// with a height and a background still paints, and content
	// taller than the height overflows without growing the box
	// (nothing clips it yet). height:0 counts: image-replacement
	// headings pair it with padding-top and a background sprite.
	// A percentage height resolves against the containing block's
	// definite height when there is one (Issue #390); without one
	// it falls back to auto.
	if st.Height != nil && !st.Height.HasPercent() {
		h := l.resolveBoxHeight(st, st.Height, bm, 0)
		bottom = top + bm.b[css.Top] + bm.p[css.Top] + h + bm.p[css.Bottom] + bm.b[css.Bottom]
	} else if st.Height != nil && parentOK {
		h := l.resolveBoxHeight(st, st.Height, bm, parentH)
		bottom = top + bm.b[css.Top] + bm.p[css.Top] + h + bm.p[css.Bottom] + bm.b[css.Bottom]
	}
	if heightAuto && heightOverride == nil {
		if rh, ok := ratioContentHeight(st, bm, contentW); ok {
			bottom = top + bm.b[css.Top] + bm.p[css.Top] + rh + bm.p[css.Bottom] + bm.b[css.Bottom]
		}
	}
	if heightOverride != nil && *heightOverride > bottom-top {
		bottom = top + *heightOverride
	}
	// min-height and max-height clamp the content height whether it
	// came from height or from the content (CSS 2.2 §10.7).
	if st.MinHeight != nil || st.MaxHeight != nil {
		contentH := bottom - boxTop - bm.vExtra()
		bottom += l.clampHeight(st, contentH, bm, parentH, parentOK) - contentH
	}

	// Restore the scope for the rest of finalization: legends and
	// positioned descendants are part of the container's subtree.
	if establishesContainer {
		l.pushContainer(contentW, hC, hCOK && st.ContainerType == "size")
	}
	var clip *primClip
	if clipsContent {
		clip = &primClip{
			x: boxX + bm.b[css.Left], y: boxTop + bm.b[css.Top],
			w:  contentW + bm.p[css.Left] + bm.p[css.Right],
			h:  (bottom - bm.b[css.Bottom]) - (boxTop + bm.b[css.Top]),
			cx: clipX, cy: clipY,
		}
		l.stampClip(contentStart, len(l.prims), clip, n)
	}
	// Record the final box for Pin metadata (Issue #284). The
	// content box is what a sticky child's containing block clamps
	// to. Relative shifts applied later move the entry with the
	// box's primitives (see shiftPrimRange).
	{
		contentTop := top + bm.b[css.Top] + bm.p[css.Top]
		if legend != nil {
			contentTop = max(boxTop+bm.b[css.Top], top+legendH) + bm.p[css.Top]
		}
		contentBottom := bottom - bm.b[css.Bottom] - bm.p[css.Bottom]
		l.boxes = append(l.boxes, boxEntry{
			node: n, primStart: primStart,
			bx: boxX, by: boxTop, bw: boxW, bh: bottom - boxTop,
			cx: cx, cy: contentTop, cw: contentW,
			ch: max(contentBottom-contentTop, 0),
		})
	}

	rx, ry := boxRadii(l.vp, st, boxW, bottom-boxTop)
	l.finishBackground(n, st, shadowSlots, colorSlot, imageSlot, boxX, boxTop, boxW, bottom-boxTop, bm, rx, ry)
	if legend != nil && bm.b[css.Top] > 0 && !isRounded(rx, ry) {
		l.drawFieldsetBorders(n, st, bm, boxX, boxTop, boxW, bottom-boxTop, legendGapX, legendGapW)
	} else {
		l.drawBorders(n, st, bm, boxX, boxTop, boxW, bottom-boxTop, rx, ry)
	}
	if legend != nil {
		// The legend paints over the top border line; only its text
		// width interrupts the border (see drawFieldsetBorders), even
		// though the legend box itself spans the content width.
		savedMB := l.lastMB
		l.block(legend, legendSt, cx, top, contentW)
		l.lastMB = savedMB
	}
	if n.Tag == "a" && n.Attr["href"] != "" && boxW > 0 && bottom-top > 0 {
		l.emit(prim{kind: pLink, x: boxX, y: top, w: boxW, h: bottom - top, text: n.Attr["href"], node: n})
	}
	if n.Tag == "summary" && n.Parent != nil && n.Parent.Tag == "details" && boxW > 0 && bottom-top > 0 {
		l.emit(prim{kind: pControl, node: n, text: "summary", x: boxX, y: top, w: boxW, h: bottom - top, fs: fs})
		start := len(l.prims)
		l.emitDisclosureMarker(n.Parent, st, boxX+2, top+bm.b[css.Top]+bm.p[css.Top]+fs*0.55)
		for i := start; i < len(l.prims); i++ {
			l.prims[i].from = n
		}
	}
	// Inline-level position:relative boxes inside this block shift
	// only their own drawing; blockWH's range shift below cannot see
	// them individually. The shift is deferred to this box's
	// finalizeCbCtx, when its height (the percentage base) is known.
	ownCb.pending = append(ownCb.pending, relPending{start: primStart, node: n, cw: cw})
	if pctx != nil {
		// The padding box is final now: lay out the deferred
		// absolutely positioned descendants against it. This runs
		// before the relative shift below so their primitives fall
		// inside the shifted range and move with the box.
		pctx.h = (bottom - bm.b[css.Bottom]) - pctx.y
		absStart := len(l.prims)
		l.flushPosCtx(pctx)
		if clip != nil {
			// Descendants positioned against this box are its
			// content for clipping purposes (Issue #384).
			l.stampClip(absStart, len(l.prims), clip, n)
		}
		l.popPosCtx()
	}
	if l.opt.Boxes != nil {
		l.emit(prim{kind: pBox, node: n, x: boxX, y: boxTop, w: boxW, h: bottom - boxTop,
			lw: bm.b[css.Left] + bm.b[css.Right], base: bm.b[css.Top] + bm.b[css.Bottom]})
	}
	// The box's height is final: resolve the deferred relative
	// shifts of everything inside it, then defer this box's own
	// relative shift to its containing block, whose height may not
	// be known yet either.
	l.popCbCtx()
	// A height resolved from a percentage is definite too, so it
	// also serves as the base for relative percentage offsets.
	ownCb.h, ownCb.definite = ownH, ownOK
	l.applyRelPending(ownCb)
	// A translate-only transform moves the drawing like a relative
	// offset, never the flow (Issue #832).
	if dx, dy := l.transformShift(st, boxW, bottom-boxTop); dx != 0 || dy != 0 {
		l.shiftPrimRange(primStart, len(l.prims), dx, dy)
	}
	if st.Position == "relative" {
		l.deferRelative(primStart, st, cw)
	}
	hasBorder := bm.b[css.Top]+bm.b[css.Right]+bm.b[css.Bottom]+bm.b[css.Left] > 0
	hasBg := st.BackgroundColor != nil || st.BackgroundImage != "" || st.BackgroundGradient != nil
	// A bordered or filled box, or one with page-break-inside: avoid, that
	// fits on one page is kept together. A taller box stays in pieces so
	// pagination can split it instead of overflowing or looping.
	keepTogether := (hasBorder || hasBg || st.PageBreakInsideAvoid) && bottom-top <= l.avail()
	if len(l.units) == before && bottom > top {
		l.addUnit(top, bottom)
	} else if keepTogether && l.mergeUnits(before, top, bottom) {
		// One unit covers the whole box.
	} else {
		l.extendUnits(before, top, bottom)
	}
	l.finishBreakAfter(st, before)
	l.lastMB = effMB
	l.popCbDef()
	if establishesContainer {
		l.popContainer()
	}
	return bottom + effMB
}

// iframeSize returns the content-box size of an <iframe>: the CSS (or
// width/height attribute) size, or the HTML default of 300x150 px. cw is the
// width a percentage width refers to.
func iframeSize(vp css.Viewport, st *css.Style, cw float64) (w, h float64) {
	fs := st.FontSize.Value
	w, h = 300*0.75, 150*0.75
	if st.Width != nil {
		w = st.Width.ResolveVP(vp, fs, st.RemBase(), cw)
	}
	if st.Height != nil && !st.Height.HasPercent() {
		h = st.Height.ResolveVP(vp, fs, st.RemBase(), 0)
	}
	return max(w, 0), max(h, 0)
}

// iframe lays out element n as a block-level embedded box. Its content box is
// the CSS or attribute size, or the HTML default of 300x150 px, and the frame
// document is placed in it. Margin, padding, border and background work as
// for a block; the box is one unbreakable unit.
func (l *layouter) iframe(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	return l.iframeW(n, st, x, y, cw, nil)
}

// iframeW is iframe with an optional flex-resolved content width.
func (l *layouter) iframeW(n *dom.Node, st *css.Style, x, y, cw float64, widthOverride *float64) float64 {
	bm := l.boxMetrics(st, cw)
	contentW, contentH := iframeSize(l.vp, st, cw)
	if widthOverride != nil {
		contentW = max(*widthOverride, 0)
	}
	boxX := x + bm.m[css.Left]
	boxW := contentW + bm.hExtra()
	boxH := contentH + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Top] + bm.b[css.Bottom]
	// Sibling margin collapsing, as in block.
	overlap := 0.0
	if l.lastMB >= 0 && bm.m[css.Top] >= 0 {
		overlap = min(l.lastMB, bm.m[css.Top])
	}
	top := y + bm.m[css.Top] - overlap
	l.breakBefore(st)
	bottom := top + boxH

	// Layout has no error path through block and flow, so the first frame
	// error is kept for Layout to return; later frames are skipped.
	var fp *Page
	var live bool
	if contentW > 0 && contentH > 0 && l.err == nil {
		var err error
		if fp, live, err = l.iframePage(n, contentW, contentH); err != nil {
			l.err = err
		}
	}
	rx, ry := boxRadii(l.vp, st, boxW, boxH)
	l.emitBackground(n, st, boxX, top, boxW, boxH, bm, rx, ry)
	if fp != nil {
		ox, oy := boxX+bm.b[css.Left]+bm.p[css.Left], top+bm.b[css.Top]+bm.p[css.Top]
		l.emit(prim{kind: pFrame, from: n, x: ox, y: oy, w: contentW, h: contentH, items: fp.Items})
		links, targets := frameNav(fp, ox, oy, contentW, contentH)
		for _, lk := range links {
			l.emit(prim{kind: pLink, text: lk.Href, x: lk.X, y: lk.Y, w: lk.W, h: lk.H, node: lk.Node})
		}
		for _, t := range targets {
			if t.ID != "" {
				l.emit(prim{kind: pTarget, id: t.ID, x: t.X, y: t.Y, w: t.Y, level: t.Level, text: t.Title})
			}
		}
		// A live frame document's own form controls become controls
		// of this page, so a host can focus and edit them like any
		// other control; their nodes stay the frame tree's, and the
		// host routes input by node. Only a live page qualifies
		// (a static page's nodes are discarded with the layout),
		// and only the kinds a host drives through the session:
		// state-driven kinds (checkbox, radio, select, range) are
		// left static, as are hidden inputs, which carry no box.
		if live {
			for _, c := range fp.Controls {
				if !frameControlImportable(c.Kind) {
					continue
				}
				l.emit(prim{kind: pControl, node: c.Node, text: c.Kind, x: ox + c.X, y: oy + c.Y, w: c.W, h: c.H, fs: c.FontSize, base: c.Baseline, color: c.TextColor, anchor: n})
			}
		}
	}
	l.drawBorders(n, st, bm, boxX, top, boxW, boxH, rx, ry)
	before := len(l.units)
	if bottom > top {
		l.addUnit(top, bottom)
	}
	l.finishBreakAfter(st, before)
	l.lastMB = bm.m[css.Bottom]
	return bottom + bm.m[css.Bottom]
}

// flow lays out the children of n inside a content box and returns the end y.
// Consecutive inline-level children form anonymous inline runs.
//
// endMB is the bottom margin of the last in-flow block-level child when it is
// the last thing placed (end includes it), or 0 when inline content, a float
// or nothing follows it. Callers use it for parent/child margin collapsing.
func (l *layouter) flow(n *dom.Node, st *css.Style, x, y, cw float64) (end float64, endMB float64) {
	l.step()
	if l.err != nil {
		return 0, 0
	}
	savedMB := l.lastMB
	l.lastMB = 0
	defer func() { l.lastMB = savedMB }()
	var openQ, closeQ string
	if n.Tag == "q" {
		openQ, closeQ = quoteMarks(quoteDepth(n))
	}
	var run []*dom.Node
	flush := func(closing bool) {
		hasClose := closing && closeQ != ""
		if len(run) == 0 && l.insideMarker == nil && openQ == "" && !hasClose {
			return
		}
		// A run of bare whitespace text generates no line box, so it
		// must not break margin adjacency either (the same rule
		// flushRun applies between block siblings): only real inline
		// content clears the previous block's bottom margin. Element
		// nodes never count as whitespace here, even when their
		// content is: an inline-block or bordered inline still
		// generates a box.
		wsOnly := l.insideMarker == nil && openQ == "" && !hasClose && isBareWhitespace(run)
		var segs []seg
		if l.insideMarker != nil {
			segs = append(segs, insideMarkerSegs(l.insideMarker)...)
			l.insideMarker = nil
		}
		if openQ != "" {
			segs = append(segs, seg{kind: segText, text: openQ, st: st, label: labelOf(n), src: n})
			openQ = ""
		}
		l.pendingID = "" // an empty element's id never crosses into another run
		for _, c := range run {
			l.placeInlineFloats(c, x, y, cw)
			l.extractInlineAbsolutes(c, x, y)
		}
		inlineCBs := l.takeInlineCBs()
		runX, runY, runStart := x, y, len(l.prims)
		for _, c := range run {
			l.collect(c, &segs)
		}
		run = run[:0]
		if hasClose {
			segs = append(segs, seg{kind: segText, text: closeQ, st: st, label: labelOf(n), src: n})
			closeQ = ""
		}
		y = l.inline(segs, st, x, y, cw)
		l.flushInlineCBs(inlineCBs, runStart, runX, runY, cw)
		if !wsOnly {
			l.lastMB = 0 // inline content breaks margin adjacency
		}
	}
	// flushRun flushes pending inline content before a block-level
	// sibling. A run of pure whitespace (the newlines between elements
	// in the source) is dropped instead: it must not break margin
	// adjacency, matching how browsers treat whitespace-only text
	// between blocks.
	flushRun := func() {
		if l.isWhitespaceRun(run) {
			run = run[:0]
			if l.insideMarker != nil || openQ != "" {
				flush(false)
			}
			return
		}
		flush(false)
	}
	children := l.styles.LayoutChildren(n)
	if subset, ok := l.printRun.children[n]; ok {
		children = subset
	}
	for _, c := range children {
		if c.IsText() {
			run = append(run, c)
			continue
		}
		if c == l.skip {
			continue
		}
		cs := l.styles.Style(c)
		switch {
		case cs.Display == "none":
		case cs.Position == "absolute" || cs.Position == "fixed":
			flushRun()
			l.deferAbsolute(c, cs, x, y, cs.Position == "fixed")
		case isFloated(c, cs):
			l.placeFloat(c, cs, x, y, cw)
		case c.Tag == "iframe" && cs.Display == "block":
			flushRun()
			y = l.clearBlock(cs, y)
			y = l.iframe(c, cs, x, y, cw)
		case cs.Display == "table":
			flushRun()
			y = l.clearBlock(cs, y)
			y = l.table(c, cs, x, y, cw)
		case isReplacedItem(c.Tag) && isBlockLevel(cs.Display):
			// Keep the replaced element or form control on a line of its own.
			flushRun()
			y = l.clearBlock(cs, y)
			run = append(run, c)
			flushRun()
		case cs.Display == "inline-flex":
			// An inline-flex container takes part in the line as an
			// atomic inline box (Issue #609); its flex layout is kept
			// inside the box. An explicit width is honoured by the
			// atomic box itself.
			run = append(run, c)
		case isBlockLevel(cs.Display):
			flushRun()
			y = l.clearBlock(cs, y)
			y = l.block(c, cs, x, y, cw)
		default:
			run = append(run, c)
		}
	}
	flush(true)
	return y, l.lastMB
}

// frameControlImportable reports whether a live frame's control of
// this kind may join the containing page: text entry, textareas and
// buttons, which a host operates through the owning session.
// Checkbox, radio, select and range controls are driven by the
// host's own form state for the top document, so a frame's stay
// static.
func frameControlImportable(kind string) bool {
	switch kind {
	case "textarea", "button", "submit", "reset", "image",
		"text", "password", "search", "email", "url", "tel", "number",
		"date", "time", "datetime-local", "month", "week":
		return true
	}
	return false
}
