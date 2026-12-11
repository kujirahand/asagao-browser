package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// inlineSizeContained reports whether n has inline-size containment.
//
// The eligibility authority is css.Computed.SizeContainment; this function
// is the layout-side entry point. CSS Containment Level 3 applies inline-size
// containment through container-type: inline-size and container-type: size,
// so a contained element's contents do not contribute to its intrinsic inline
// size.
//
// contentWidths is the gate because it is the only path that measures an
// element's own content for a width. Keep it cheap: contentWidths calls it for
// every measured element, so non-containers should cost only a ContainerType
// string comparison.
func (l *layouter) inlineSizeContained(n *dom.Node, st *css.Style) bool {
	inline, _ := l.styles.SizeContainment(n, st)
	return inline
}

// blockSizeContained is the layout-side entry point for block-axis containment.
// container-type: size contains the block axis, so a contained element's contents
// do not contribute to its height. blockWH is the gate because every height in
// this engine is settled there.
func (l *layouter) blockSizeContained(n *dom.Node, st *css.Style) bool {
	_, block := l.styles.SizeContainment(n, st)
	return block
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
