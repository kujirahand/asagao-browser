package layout

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// promoteBlockInInline approximates CSS 2.2 §9.2.1.1 ("block-level
// boxes inside inline boxes"). An inline element whose in-flow content
// includes a block-level box is laid out as a block container, so that
// the block (a div, a flex or grid container, a table, ...) keeps its
// own box instead of being flattened into inline text. The engine has
// no split inline boxes, so the element's own inline decorations are
// approximated by those of a block; for the common case of an unstyled
// wrapper (custom elements such as <react-app>, or <a> and <span>
// around blocks) the result matches the split boxes of a browser.
//
// Only display: inline (the initial value, which unknown and custom
// elements have) and display: contents are promoted, and only when they
// hold block-level content. An inline-block is not promoted: one with
// block-level content becomes an atomic inline-level box that takes part
// in the inline run (inlineBlockAtomic, Issue #609), and one with inline
// content only stays inline, as does inline-table. Replaced elements are
// never promoted. The promotion is written into the computed styles; it
// is idempotent, so laying out the same styles again is unaffected.
func promoteBlockInInline(root *dom.Node, styles *css.Computed) {
	if root == nil || styles == nil {
		return
	}
	var visit func(n *dom.Node) bool
	// visit reports whether n, after promotion, is an in-flow
	// block-level box.
	visit = func(n *dom.Node) bool {
		if n.IsText() {
			return false
		}
		st := styles.Style(n)
		if st == nil || st.Display == "none" {
			return false
		}
		if isReplacedItem(n.Tag) {
			return isBlockLevel(st.Display) && !outOfFlow(n, st)
		}
		hasBlock := false
		for _, c := range styles.LayoutChildren(n) {
			if visit(c) {
				hasBlock = true
			}
		}
		if hasBlock && promotable(n, st) {
			st.Display = "block"
		}
		return isBlockLevel(st.Display) && !outOfFlow(n, st)
	}
	visit(root)
}

// outOfFlow reports whether the box of n is taken out of normal flow
// (floated or absolutely positioned).
func outOfFlow(n *dom.Node, st *css.Style) bool {
	return st.Position == "absolute" || st.Position == "fixed" || isFloated(n, st)
}

// promotable reports whether an inline element may become a block
// container because it holds block-level content.
func promotable(n *dom.Node, st *css.Style) bool {
	switch n.Tag {
	case "br", "wbr", "ruby", "rt", "rp", "iframe", "option", "optgroup":
		return false
	}
	return st.Display == "inline" || st.Display == "contents"
}

// inlineBlockAtomic reports whether n is a display: inline-block with an
// in-flow block-level child (a div, a flex or grid container, a table,
// ...). Such an element is an atomic inline-level box: it is laid out as
// a block and takes part in the inline run as one unbreakable unit
// (Issue #609). An inline-block holding only text or inline elements
// stays an ordinary inline.
func inlineBlockAtomic(n *dom.Node, st *css.Style, styles *css.Computed) bool {
	if n == nil || st == nil || st.Display != "inline-block" || styles == nil {
		return false
	}
	for _, c := range styles.LayoutChildren(n) {
		if c.IsText() {
			continue
		}
		cs := styles.Style(c)
		if cs != nil && cs.Display != "none" && isBlockLevel(cs.Display) && !outOfFlow(c, cs) {
			return true
		}
	}
	return false
}

// inlineBlockMaskBox reports whether n is a display: inline-block
// whose background color is painted through a mask image
// (maskApplies). The inline run paints plain background colors
// only, so such a box must take the atomic box path, whose block
// background painting (finishBackground) handles masks
// (Issue #670).
func inlineBlockMaskBox(n *dom.Node, st *css.Style) bool {
	return n != nil && st != nil && st.Display == "inline-block" && maskApplies(st)
}

// inlineBlockContainerBox reports whether n is a display: inline-block
// query container. A text-only inline-block otherwise stays an ordinary
// inline and never establishes a container; a container must take the
// atomic box path so blockWH pushes it and ResolveContainer can re-style
// its subtree (Issue #662 stage 2b).
func inlineBlockContainerBox(n *dom.Node, st *css.Style) bool {
	return n != nil && st != nil && st.Display == "inline-block" &&
		(st.ContainerType == "inline-size" || st.ContainerType == "size")
}

// inlineBlockSizedBox reports whether n is a display: inline-block with
// an explicit width or height. The inline run cannot express a specified
// size (it only measures the text), so such a box must take the atomic
// box path, whose block layout (cssWidth, block height) honors it
// (Issue #813).
func inlineBlockSizedBox(n *dom.Node, st *css.Style) bool {
	return n != nil && st != nil && st.Display == "inline-block" &&
		(st.Width != nil || st.Height != nil)
}

// buttonFlows reports whether the <button> n has an in-flow block-level
// child (a div, a flex or grid container, an inline-flex, a table, ...).
// Such a button stays a form control, but controlBox sizes it from its
// children's layout and emitControl flows them inside it (Issue #593)
// instead of drawing a flattened text label. A button holding only text,
// an SVG icon or inline elements is a plain label control.
//
// A single block-level picture child (svg or canvas) does not make a row
// flex button flow when a label sits beside it (Issue #825), nor when it is
// the button's only in-flow element child with no label (Issue #850): the
// label path centers the icon, whereas the flow path would pin it to the
// top left of the content box. Cases that still flow include a block-level
// child of any other kind, two or more pictures, a picture beside other
// element content with no label text, an out-of-flow child with no label
// text, and a column flex or plain button stacking its block icon (Issue
// #593). Out-of-flow element children (absolute, fixed, floated) count as
// other content: the flow path draws them, the label path would drop them.
// The label test ignores the picture's own text (a <title> or <desc> in the
// svg, a canvas fallback), which is part of the icon. Only inline pictures
// never flow. An <img> is not a picture here: it keeps its alt-text
// semantics in visibleButtonText and the flow path when block-level.
func (l *layouter) buttonFlows(n *dom.Node) bool {
	if n == nil || n.Tag != "button" || l.styles == nil {
		return false
	}
	pictures, blockPictures, others := 0, 0, 0
	var picNode *dom.Node
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			continue
		}
		cs := l.styles.Style(c)
		if cs == nil || cs.Display == "none" {
			continue
		}
		if outOfFlow(c, cs) {
			others++
			continue
		}
		isPicture := c.Tag == "svg" || c.Tag == "canvas"
		if isPicture {
			pictures++
			picNode = c
		} else {
			others++
		}
		if isBlockLevel(cs.Display) {
			if !isPicture {
				return true
			}
			blockPictures++
		}
	}
	switch {
	case blockPictures == 0:
		return false
	case pictures >= 2:
		return true
	}
	st := l.styles.Style(n)
	if st == nil || !isRowFlex(st) {
		return true
	}
	if others > 0 {
		return strings.TrimSpace(l.visibleButtonTextSkip(n, picNode)) == ""
	}
	return false
}

// isRowFlex reports whether st makes its element a flex container
// whose main axis is horizontal: display flex or inline-flex with a
// row direction (the default, row or row-reverse).
func isRowFlex(st *css.Style) bool {
	return isFlexDisplay(st.Display) &&
		st.FlexDirection != "column" && st.FlexDirection != "column-reverse"
}
