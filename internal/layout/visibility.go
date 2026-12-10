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
// box whose clip-path encloses no area or whose effective opacity is 0:
// their space is kept, but their text, images and backgrounds are not
// drawn. Primitives that do not record their source node (form
// controls) are kept.
//
// A partial opacity is applied to the primitives instead: the product of
// the opacity of the source element and its ancestors multiplies the
// alpha of each primitive. This is not group opacity (the element is
// not composited as a whole), so overlapping descendants blend
// slightly differently than in a browser.
func (l *layouter) dropInvisible() {
	clipped := map[*dom.Node]bool{}
	opacities := map[*dom.Node]float64{}
	// effOpacity is the product of the opacity of n and its ancestors.
	// Animated elements count as opaque (see css.Style.Animated).
	var effOpacity func(*dom.Node) float64
	effOpacity = func(n *dom.Node) float64 {
		if n == nil {
			return 1
		}
		if v, ok := opacities[n]; ok {
			return v
		}
		v := effOpacity(n.Parent)
		if !n.IsText() {
			if st := l.styles.Style(n); st != nil && !st.Animated {
				v *= st.Opacity
			}
		}
		opacities[n] = v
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
			if v := effOpacity(source); v <= 0 {
				continue
			} else if v < 1 {
				p.applyOpacity(v)
			}
		} else if p.kind == pControl {
			// A control stays interactive but its live editor draws
			// with the text color, so that carries the opacity.
			if v := effOpacity(p.node); v > 0 && v < 1 {
				p.applyOpacity(v)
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

// scaleAlpha multiplies the alpha of c by v (0..1).
func scaleAlpha(c css.Color, v float64) css.Color {
	c.A = c.Alpha() * v
	c.HasAlpha = true
	return c
}

// scaleStops returns a copy of stops with every color's alpha multiplied
// by v. The input is shared with the style cache and must not change.
func scaleStops(stops []GradientStopF, v float64) []GradientStopF {
	out := make([]GradientStopF, len(stops))
	for i, s := range stops {
		out[i] = GradientStopF{Pos: s.Pos, Color: scaleAlpha(s.Color, v)}
	}
	return out
}

// applyOpacity multiplies the alpha of everything p paints by v, 0 < v < 1.
// A control carries its text color for the live editors, so that scales too.
func (p *prim) applyOpacity(v float64) {
	switch p.kind {
	case pFill, pRoundStroke, pHLine, pVLine, pText, pControl:
		p.color = scaleAlpha(p.color, v)
	case pGradient:
		p.stops = scaleStops(p.stops, v)
	case pImage, pBgImage:
		p.opacity = v
	case pFrame:
		items := make([]Item, len(p.items))
		for i, it := range p.items {
			items[i] = scaleItemOpacity(it, v)
		}
		p.items = items
	}
}

// scaleItemOpacity returns it with its painted alpha multiplied by v.
func scaleItemOpacity(it Item, v float64) Item {
	switch it := it.(type) {
	case TextItem:
		it.Color = scaleAlpha(it.Color, v)
		return it
	case RectItem:
		if it.Fill != nil {
			c := scaleAlpha(*it.Fill, v)
			it.Fill = &c
		}
		if it.Stroke != nil {
			c := scaleAlpha(*it.Stroke, v)
			it.Stroke = &c
		}
		return it
	case LineItem:
		it.Color = scaleAlpha(it.Color, v)
		return it
	case ImageItem:
		it.Opacity = it.Alpha() * v
		return it
	case BackgroundImageItem:
		it.Opacity = it.Alpha() * v
		return it
	case GradientItem:
		it.Stops = scaleStops(it.Stops, v)
		return it
	}
	return it
}
