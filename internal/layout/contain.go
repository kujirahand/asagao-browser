package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// inlineSizeContained reports whether n has inline-size containment.
//
// CSS Containment Level 3 applies inline-size containment through
// container-type: inline-size and container-type: size. A contained
// element's own contents contribute zero to its intrinsic inline size.
// contentWidths is the gate because it is the single path that measures an
// element's own content to obtain a width.
//
// Elements without a principal box, non-atomic inline boxes outside a
// blockified context, and table internal boxes are excluded. Replaced
// elements are also excluded, except
// flowing buttons: their block children flow through controlBox and therefore
// participate in sizing.
//
// This is the single extension point for containment. Stage 3 will widen it
// to read a future contain property. Keep it cheap: contentWidths calls it for
// every measured element, so non-containers should cost only a ContainerType
// string comparison.
func (l *layouter) inlineSizeContained(n *dom.Node, st *css.Style, blockified bool) bool {
	if st.ContainerType != "inline-size" && st.ContainerType != "size" {
		return false
	}
	switch st.Display {
	case "none", "contents", "table", "inline-table",
		"table-row", "table-row-group", "table-cell", "table-column",
		"table-column-group", "table-header-group", "table-footer-group",
		"ruby", "ruby-base", "ruby-text", "ruby-base-container",
		"ruby-text-container":
		return false
	}
	if st.Display == "inline" && !blockified {
		return false
	}
	return !isReplacedItem(n.Tag) || l.buttonFlows(n)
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
		size := track.Size.ResolveVP(l.vp, st.FontSize.Value, css.RootFontSize, cw)
		if size > 0 {
			w += size
		}
	}
	if gap := l.resolveLen(st, &st.ColumnGap, cw); gap > 0 {
		w += float64(len(st.NamedGrid.Columns)-1) * gap
	}
	return w, true
}
