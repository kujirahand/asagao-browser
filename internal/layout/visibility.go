package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// invisibleSubtree reports whether nothing in the subtree of n is
// painted because of visibility: n is hidden (or collapsed) and no
// rendered descendant turns visibility back on. Such an out-of-flow
// box takes no space, so it can be skipped as a whole.
func invisibleSubtree(n *dom.Node, st *css.Style, styles *css.Computed) bool {
	if st.Visibility == "visible" {
		return false
	}
	var visible func(n *dom.Node) bool
	visible = func(n *dom.Node) bool {
		for _, c := range styles.LayoutChildren(n) {
			if c.IsText() {
				continue
			}
			cs := styles.Style(c)
			if cs == nil || cs.Display == "none" {
				continue
			}
			if cs.Visibility == "visible" || visible(c) {
				return true
			}
		}
		return false
	}
	return !visible(n)
}

// dropInvisible removes the painted primitives of in-flow boxes that
// are hidden by visibility: hidden (or collapse), or that lie inside a
// box whose clip-path encloses no area: their space is kept, but their
// text, images and backgrounds are not drawn. Primitives that do not
// record their source node (borders, form controls) are kept.
func (l *layouter) dropInvisible() {
	clipped := map[*dom.Node]bool{}
	transparent := map[*dom.Node]bool{}
	var underTransparent func(*dom.Node) bool
	underTransparent = func(n *dom.Node) bool {
		if n == nil {
			return false
		}
		if v, ok := transparent[n]; ok {
			return v
		}
		v := false
		if st := l.styles.Style(n); !n.IsText() && st.Transparent && !st.Animated {
			v = true
		} else {
			v = underTransparent(n.Parent)
		}
		transparent[n] = v
		return v
	}
	var underEmptyClip func(n *dom.Node) bool
	underEmptyClip = func(n *dom.Node) bool {
		if n == nil {
			return false
		}
		if v, ok := clipped[n]; ok {
			return v
		}
		v := false
		if st := l.styles.Style(n); st != nil && !n.IsText() && st.EmptyClipPath {
			v = true
		} else {
			v = underEmptyClip(n.Parent)
		}
		clipped[n] = v
		return v
	}
	out := l.prims[:0]
	for _, p := range l.prims {
		// Invisible controls and links remain interactive.
		if p.kind != pControl && p.kind != pLink && p.kind != pTarget && p.kind != pBox {
			source := p.from
			if source == nil {
				source = p.node
			}
			if underTransparent(source) {
				continue
			}
		}
		if p.from != nil {
			if st := l.styles.Style(p.from); st != nil && st.Visibility != "visible" {
				continue
			}
			if underEmptyClip(p.from) {
				continue
			}
		}
		out = append(out, p)
	}
	l.prims = out
}
