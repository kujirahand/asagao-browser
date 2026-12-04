package layout

import "github.com/kujirahand/asagao-browser/internal/css"

// resolveBoxWidth resolves a width-like length (width, min-width,
// max-width) to a content-box width: with box-sizing: border-box the
// horizontal padding and border are taken off, never going below 0.
func (l *layouter) resolveBoxWidth(st *css.Style, v *css.Length, bm boxm, cw float64) float64 {
	w := v.ResolveVP(l.vp, st.FontSize.Value, css.RootFontSize, cw)
	if st.BorderBox {
		w -= bm.hExtra()
	}
	return max(w, 0)
}

// cssWidth returns the content-box width given by st.Width, clamped by
// min-width and max-width. ok is false for width: auto.
func (l *layouter) cssWidth(st *css.Style, bm boxm, cw float64) (float64, bool) {
	if st.Width == nil {
		return 0, false
	}
	return l.clampWidth(st, l.resolveBoxWidth(st, st.Width, bm, cw), bm, cw), true
}

// clampWidth applies max-width and then min-width to a content-box
// width w, as CSS 2.2 §10.4 does (min-width wins over max-width).
func (l *layouter) clampWidth(st *css.Style, w float64, bm boxm, cw float64) float64 {
	if st.MaxWidth != nil {
		w = min(w, l.resolveBoxWidth(st, st.MaxWidth, bm, cw))
	}
	if st.MinWidth != nil {
		w = max(w, l.resolveBoxWidth(st, st.MinWidth, bm, cw))
	}
	return w
}
