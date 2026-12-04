package layout

import (
	"math"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// gridContent places items in DOM order, in equal-width columns and
// content-sized rows. Each row is a pagination unit, as with flex rows.
func (l *layouter) gridContent(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	items := l.flexItems(n, st, x, y, cw)
	if len(items) == 0 || l.err != nil {
		return y
	}
	fs := st.FontSize.Value
	colGap := max(st.ColumnGap.ResolveVP(l.vp, fs, css.RootFontSize, cw), 0)
	// An auto-sized grid has an indefinite block size. A percentage
	// row gap does not contribute to its intrinsic height.
	rowGap := max(st.RowGap.ResolveVP(l.vp, fs, css.RootFontSize, 0), 0)
	columns, minimum := 1, 0.0
	if st.GridColumns.Repeat != "" {
		minimum = max(st.GridColumns.Min.ResolveVP(l.vp, fs, css.RootFontSize, cw), 0)
		// Use a 1 CSS px floor when counting tracks, including for minmax(0, 1fr).
		count := math.Floor((cw + colGap) / (max(minimum, 0.75) + colGap))
		columns = int(min(max(count, 1), 10000))
		if st.GridColumns.Repeat == "auto-fit" {
			columns = min(columns, len(items))
		}
	}
	track := max((cw-float64(columns-1)*colGap)/float64(columns), minimum)
	for start := 0; start < len(items) && l.err == nil; start += columns {
		if start > 0 {
			y += rowGap
		}
		row := items[start:min(start+columns, len(items))]
		height := 0.0
		for _, it := range row {
			if it.node != nil {
				it.bm = l.boxMetrics(it.st, track)
			}
			it.w = max(track-it.outerW(0), 0)
			if it.node != nil && it.st.Width != nil {
				it.w = max(it.st.Width.ResolveVP(l.vp, it.st.FontSize.Value, css.RootFontSize, track), 0)
			}
			it.h = l.flexMeasure(it, track)
			height = max(height, it.h)
		}
		l.noUnits++
		for column, it := range row {
			l.flexPlaceItem(it, st, x+float64(column)*(track+colGap), y, track, height)
		}
		l.noUnits--
		if height > 0 {
			l.addUnit(y, y+height)
		}
		y += height
	}
	return y
}
