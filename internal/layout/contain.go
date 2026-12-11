package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// inlineSizeContained reports whether n has inline-size containment.
//
// The eligibility authority is css.Computed.SizeContainment; this function
// is the layout-side entry point. Inline-size containment comes from
// container-type: inline-size / size or from the contain property, and a
// contained element's contents do not contribute to its intrinsic inline
// size.
//
// contentWidths is the gate because it is the only path that measures an
// element's own content for a width. Keep it cheap: contentWidths calls it
// for every measured element, so an uncontained element should cost only a
// couple of field comparisons.
func (l *layouter) inlineSizeContained(n *dom.Node, st *css.Style) bool {
	inline, _ := l.styles.SizeContainment(n, st)
	return inline
}

// blockSizeContained is the layout-side entry point for block-axis containment.
// container-type: size and contain: size contain the block axis, so a contained
// element's contents do not contribute to its height. blockWH is the gate
// because every height in this engine is settled there.
func (l *layouter) blockSizeContained(n *dom.Node, st *css.Style) bool {
	_, block := l.styles.SizeContainment(n, st)
	return block
}

// containIntrinsicWidth returns the content-box width that
// contain-intrinsic-width substitutes for the content width of a
// size-contained box (Issue #662 stage 3 PR-4). The length is the
// substituted content size itself, so it is resolved directly without
// the box-sizing conversion resolveBoxWidth would apply. ok is false
// when no contain-intrinsic-width is specified, in which case the
// substituted width is 0.
func (l *layouter) containIntrinsicWidth(st *css.Style, cw float64) (float64, bool) {
	if st.ContainIntrinsicW == nil {
		return 0, false
	}
	return max(l.resolveLen(st, st.ContainIntrinsicW, cw), 0), true
}

// containIntrinsicHeight returns the content-box height that
// contain-intrinsic-height substitutes for the content height of a
// size-contained box. The length is the substituted content size
// itself, so it is resolved directly without the box-sizing conversion
// resolveBoxHeight would apply. It is 0 when no
// contain-intrinsic-height is specified, and a percentage value counts
// as 0 while the containing height is indefinite (baseOK false), like
// the unusable values in clampHeight.
func (l *layouter) containIntrinsicHeight(st *css.Style, base float64, baseOK bool) float64 {
	if st.ContainIntrinsicH == nil || (st.ContainIntrinsicH.HasPercent() && !baseOK) {
		return 0
	}
	return max(l.resolveLen(st, st.ContainIntrinsicH, base), 0)
}

// containedGridWidth reports the intrinsic width contributed by explicit fixed
// tracks of a contained grid. Its items contribute nothing.
func (l *layouter) containedGridWidth(st *css.Style, cw float64) (float64, bool) {
	if (st.Display != "grid" && st.Display != "inline-grid") ||
		st.NamedGrid == nil || len(st.NamedGrid.Columns) == 0 {
		return 0, false
	}

	w := 0.0
	for _, track := range st.NamedGrid.Columns {
		if track.Flex || track.MinContent || track.Auto || track.MaxContent {
			continue
		}
		size := track.Size.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), cw)
		if size > 0 {
			w += size
		}
	}
	if gap := l.resolveLen(st, &st.ColumnGap, cw); gap > 0 {
		w += float64(len(st.NamedGrid.Columns)-1) * gap
	}
	return w, true
}
