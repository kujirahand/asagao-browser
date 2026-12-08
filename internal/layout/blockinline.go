package layout

import (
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
// elements have), display: contents and display: inline-block are
// promoted, and only when they hold block-level content; an inline-block
// with inline content only stays inline, as does inline-table. Replaced
// elements are never promoted. The promotion is written into the computed
// styles; it is idempotent, so laying out the same styles again is
// unaffected.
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
	return st.Display == "inline" || st.Display == "contents" || st.Display == "inline-block"
}

// buttonFlows reports whether the <button> n has an in-flow block-level
// child (a div, a flex or grid container, an inline-flex, a table, ...).
// Such a button stays a form control, but controlBox sizes it from its
// children's layout and emitControl flows them inside it (Issue #593)
// instead of drawing a flattened text label. A button holding only text,
// an SVG icon or inline elements is a plain label control.
func (l *layouter) buttonFlows(n *dom.Node) bool {
	if n == nil || n.Tag != "button" || l.styles == nil {
		return false
	}
	for _, c := range l.styles.LayoutChildren(n) {
		if c.IsText() {
			continue
		}
		cs := l.styles.Style(c)
		if cs != nil && cs.Display != "none" && isBlockLevel(cs.Display) && !outOfFlow(c, cs) {
			return true
		}
	}
	return false
}
