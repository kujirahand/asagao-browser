package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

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

// vExtra is the vertical padding and border of the box.
func (bm boxm) vExtra() float64 {
	return bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Top] + bm.b[css.Bottom]
}

// resolveBoxHeight resolves a height-like length to a content-box
// height: with box-sizing: border-box the vertical padding and border
// are taken off, never going below 0. base is the percentage base.
func (l *layouter) resolveBoxHeight(st *css.Style, v *css.Length, bm boxm, base float64) float64 {
	h := v.ResolveVP(l.vp, st.FontSize.Value, css.RootFontSize, base)
	if st.BorderBox {
		h -= bm.vExtra()
	}
	return max(h, 0)
}

// clampHeight applies max-height and then min-height to a content-box
// height h, as CSS 2.2 §10.7 does (min-height wins over max-height). A
// percentage value is ignored while the percentage base is indefinite
// (baseOK false), like a percentage height.
func (l *layouter) clampHeight(st *css.Style, h float64, bm boxm, base float64, baseOK bool) float64 {
	usable := func(v *css.Length) bool {
		return v != nil && (baseOK || !v.HasPercent())
	}
	if usable(st.MaxHeight) {
		h = min(h, l.resolveBoxHeight(st, st.MaxHeight, bm, base))
	}
	if usable(st.MinHeight) {
		h = max(h, l.resolveBoxHeight(st, st.MinHeight, bm, base))
	}
	return h
}

// cssWidth returns the content-box width given by st.Width, clamped by
// min-width and max-width. ok is false for width: auto.
func (l *layouter) cssWidth(st *css.Style, bm boxm, cw float64) (float64, bool) {
	if st.Width == nil {
		return 0, false
	}
	return l.clampWidth(st, l.resolveBoxWidth(st, st.Width, bm, cw), bm, cw), true
}

// itemContentWidth returns the content-box width an item's own width
// property gives it: a length via cssWidth, or an intrinsic keyword
// (max-content / min-content / fit-content) resolved against the
// item's content. ok is false for width: auto.
func (l *layouter) itemContentWidth(n *dom.Node, st *css.Style, bm boxm, cw float64) (float64, bool) {
	if w, ok := l.cssWidth(st, bm, cw); ok {
		return w, true
	}
	if st.WidthKeyword == "" || n == nil {
		return 0, false
	}
	mn, mx := l.contentWidths(n, st, cw)
	w := mx
	switch st.WidthKeyword {
	case "min-content":
		w = mn
	case "fit-content":
		avail := cw - bm.m[css.Left] - bm.m[css.Right] - bm.hExtra()
		w = min(max(mn, avail), mx)
	}
	return l.clampWidth(st, w, bm, cw), true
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

// ratioContentHeight derives a content-box height from contentW using
// st.AspectRatio. Per CSS Sizing 4 the ratio applies to the border box
// when box-sizing is border-box, and to the content box otherwise.
func ratioContentHeight(st *css.Style, bm boxm, contentW float64) (float64, bool) {
	if st.AspectRatio <= 0 {
		return 0, false
	}
	if st.BorderBox {
		borderH := (contentW + bm.hExtra()) / st.AspectRatio
		return max(borderH-bm.vExtra(), 0), true
	}
	return contentW / st.AspectRatio, true
}

// ratioContentWidth derives a content-box width from contentH using
// st.AspectRatio. Per CSS Sizing 4 the ratio applies to the border box
// when box-sizing is border-box, and to the content box otherwise.
func ratioContentWidth(st *css.Style, bm boxm, contentH float64) (float64, bool) {
	if st.AspectRatio <= 0 {
		return 0, false
	}
	if st.BorderBox {
		borderW := (contentH + bm.vExtra()) * st.AspectRatio
		return max(borderW-bm.hExtra(), 0), true
	}
	return contentH * st.AspectRatio, true
}
