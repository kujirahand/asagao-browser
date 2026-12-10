package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Box shadows (Issue #484). A shadow paints behind its element's
// background: reserveBackground reserves its slots before the
// background color slot, and finishBackground / emitBackground fill
// them once the border box is known. Replaced elements (images)
// emit theirs directly before the image primitive.
//
// The rendering is an approximation of CSS Backgrounds 3: an outset
// shadow is the border box expanded by the spread (plus the blur
// radius, feathered with three translucent layers when a blur is
// set), and an inset shadow is a rounded stroke just inside the
// border box, without feathering.

// resolvedShadow is one box-shadow with its lengths resolved to
// points. For an outset shadow, expands/alphas describe the painted
// layers from the outermost (painted first) to the innermost. For an
// inset shadow, lw is the stroke width of the inner ring.
type resolvedShadow struct {
	inset   bool
	drop    bool // resolved to an invalid value (a calc() blur below zero)
	ox, oy  float64
	color   css.Color
	expands []float64
	alphas  []float64
	lw      float64
}

func (l *layouter) resolveShadow(st *css.Style, sh css.BoxShadow) resolvedShadow {
	fs := st.FontSize.Value
	res := func(v css.Length) float64 {
		return v.ResolveVP(l.vp, fs, css.RootFontSize, 0)
	}
	rs := resolvedShadow{inset: sh.Inset, ox: res(sh.X), oy: res(sh.Y)}
	rs.color = st.Color
	if sh.Color != nil {
		rs.color = *sh.Color
	}
	blur, spread := res(sh.Blur), res(sh.Spread)
	if blur < 0 {
		// A negative blur radius is invalid; a plain negative length
		// is rejected by the parser, so this is a calc() outcome.
		rs.drop = true
		return rs
	}
	if sh.Inset {
		rs.lw = spread
		if rs.lw <= 0 {
			rs.lw = blur
		}
		return rs
	}
	if blur <= 0 {
		rs.expands = []float64{spread}
		rs.alphas = []float64{1}
		return rs
	}
	rs.expands = []float64{spread + blur, spread + blur*2/3, spread + blur/3}
	rs.alphas = []float64{0.3, 0.55, 0.8}
	return rs
}

// shadowSlotCount returns how many primitive slots the element's
// shadows occupy. finishBackground regenerates the same shadows
// with the border box; a layer that ends up empty for a tiny box
// simply leaves its slot blank.
func (l *layouter) shadowSlotCount(st *css.Style) int {
	if st == nil {
		return 0
	}
	n := 0
	for _, sh := range st.BoxShadows {
		rs := l.resolveShadow(st, sh)
		if rs.drop {
			continue
		}
		if rs.inset {
			if rs.lw > 0 {
				n++
			}
			continue
		}
		n += len(rs.expands)
	}
	return n
}

// shadowPrims builds the shadow primitives for the border box
// (boxX, boxY, boxW, boxH) with corner radii rx, ry. The list is in
// paint order: the last shadow of the CSS list comes first, so the
// first-listed shadow ends up on top, as CSS requires.
func (l *layouter) shadowPrims(n *dom.Node, st *css.Style, boxX, boxY, boxW, boxH float64, rx, ry [4]float64) []prim {
	if st == nil || len(st.BoxShadows) == 0 || boxW <= 0 || boxH <= 0 {
		return nil
	}
	var out []prim
	for i := len(st.BoxShadows) - 1; i >= 0; i-- {
		rs := l.resolveShadow(st, st.BoxShadows[i])
		if rs.drop {
			continue
		}
		if rs.inset {
			if rs.lw <= 0 {
				continue
			}
			w, h := boxW-rs.lw, boxH-rs.lw
			if w <= 0 || h <= 0 {
				continue
			}
			var srx, sry [4]float64
			for c := 0; c < 4; c++ {
				srx[c] = max(rx[c]-rs.lw/2, 0)
				sry[c] = max(ry[c]-rs.lw/2, 0)
			}
			out = append(out, prim{kind: pRoundStroke,
				x: boxX + rs.lw/2 + rs.ox, y: boxY + rs.lw/2 + rs.oy, w: w, h: h,
				lw: rs.lw, color: rs.color, rx: srx, ry: sry, from: n})
			continue
		}
		for li, expand := range rs.expands {
			w, h := boxW+2*expand, boxH+2*expand
			if w <= 0 || h <= 0 {
				// A negative spread shrank this layer away entirely.
				continue
			}
			col := rs.color
			if a := rs.alphas[li]; a < 1 {
				col.A *= a
				col.HasAlpha = true
			}
			var srx, sry [4]float64
			for c := 0; c < 4; c++ {
				srx[c] = max(rx[c]+expand, 0)
				sry[c] = max(ry[c]+expand, 0)
			}
			// An unblurred, unspread shadow on a square box is clipped
			// out of the border box, even when its background is transparent.
			// A one-axis offset leaves a single outside strip.
			if len(rs.expands) == 1 && expand == 0 && rx == [4]float64{} && ry == [4]float64{} && (rs.ox == 0 || rs.oy == 0) {
				p := prim{kind: pFill, color: col, from: n}
				switch {
				case rs.ox > 0:
					p.x, p.y, p.w, p.h = max(boxX+boxW, boxX+rs.ox), boxY, min(rs.ox, boxW), boxH
				case rs.ox < 0:
					p.x, p.y, p.w, p.h = boxX+rs.ox, boxY, min(-rs.ox, boxW), boxH
				case rs.oy > 0:
					p.x, p.y, p.w, p.h = boxX, max(boxY+boxH, boxY+rs.oy), boxW, min(rs.oy, boxH)
				case rs.oy < 0:
					p.x, p.y, p.w, p.h = boxX, boxY+rs.oy, boxW, min(-rs.oy, boxH)
				}
				out = append(out, p)
				continue
			}
			out = append(out, prim{kind: pFill,
				x: boxX + rs.ox - expand, y: boxY + rs.oy - expand,
				w: w, h: h,
				color: col, rx: srx, ry: sry, from: n})
		}
	}
	return out
}

// emitShadows emits an element's shadows in place, for elements
// whose background is not painted through reserveBackground (images
// in inline and float layout). The given box is the rect the image
// is drawn into. The inline and float paths do not paint an image's
// border or padding, so the shadow hugs the drawn image; block and
// flex images go through finishBackground with the true border box.
func (l *layouter) emitShadows(n *dom.Node, x, y, w, h float64) {
	if n == nil {
		return
	}
	st := l.styles.Style(n)
	if st == nil || len(st.BoxShadows) == 0 {
		return
	}
	rx, ry := boxRadii(l.vp, st, w, h)
	for _, p := range l.shadowPrims(n, st, x, y, w, h, rx, ry) {
		l.emit(p)
	}
}
