package layout

import (
	"math"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// gridContent places items in DOM order, in equal-width columns and
// content-sized rows. Each row is a pagination unit, as with flex rows.
func (l *layouter) gridContent(n *dom.Node, st *css.Style, x, y, cw, height float64) float64 {
	items := l.flexItems(n, st, x, y, cw)
	if len(items) == 0 || l.err != nil {
		return y
	}
	fs := st.FontSize.Value
	colGap := max(st.ColumnGap.ResolveVP(l.vp, fs, css.RootFontSize, cw), 0)
	// The height is zero when the grid has no definite block size.
	rowGap := max(st.RowGap.ResolveVP(l.vp, fs, css.RootFontSize, height), 0)
	if st.NamedGrid != nil {
		return l.namedGridContent(items, st, x, y, cw, colGap, rowGap)
	}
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
			if it.node != nil {
				if w, ok := l.cssWidth(it.st, it.bm, track); ok {
					it.w = w
				}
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

func (l *layouter) namedGridContent(items []*flexItem, st *css.Style, x, y, cw, colGap, rowGap float64) float64 {
	grid := st.NamedGrid
	columns := len(grid.Columns)
	rows := grid.Rows
	areas := make([]css.GridArea, len(items))
	occupied := make([]bool, rows*columns)
	for i, it := range items {
		if it.node == nil {
			continue
		}
		area, ok := grid.Areas[it.st.GridArea]
		if !ok {
			continue
		}
		areas[i] = area
		for row := area.Row; row < area.RowEnd; row++ {
			for col := area.Col; col < area.ColEnd; col++ {
				occupied[row*columns+col] = true
			}
		}
	}
	cursor := 0
	for i, area := range areas {
		if area.RowEnd > 0 {
			continue
		}
		for cursor < len(occupied) && occupied[cursor] {
			cursor++
		}
		row, col := cursor/columns, cursor%columns
		areas[i] = css.GridArea{Row: row, Col: col, RowEnd: row + 1, ColEnd: col + 1}
		rows = max(rows, row+1)
		cursor++
	}

	widths := make([]float64, columns)
	minimums := make([]float64, columns)
	free := cw - float64(columns-1)*colGap
	flexTracks := 0
	for i, track := range grid.Columns {
		widths[i] = max(0, track.Size.ResolveVP(l.vp, st.FontSize.Value, css.RootFontSize, cw))
		if track.Flex {
			flexTracks++
		}
	}
	for i, it := range items {
		area := areas[i]
		if area.ColEnd-area.Col != 1 || it.node == nil {
			continue
		}
		track := grid.Columns[area.Col]
		if !track.MinContent && !track.Auto && !track.MaxContent {
			continue
		}
		bm := l.boxMetrics(it.st, cw)
		width, definite := 0.0, false
		if it.st.Width != nil && !it.st.Width.HasPercent() {
			width, definite = l.cssWidth(it.st, bm, cw)
		}
		minimum := width
		if !definite {
			minimum, width = l.contentWidths(it.node, it.st, cw)
			if track.MinContent {
				width = minimum
			}
		}
		if track.ZeroMin {
			minimum = 0
		}
		extra := bm.hExtra() + bm.m[css.Left] + bm.m[css.Right]
		widths[area.Col] = max(widths[area.Col], width+extra)
		minimums[area.Col] = max(minimums[area.Col], minimum+extra)
	}
	for _, width := range widths {
		free -= width
	}
	if free < 0 {
		var shrinkable float64
		for i, track := range grid.Columns {
			if track.Auto || track.MaxContent {
				shrinkable += widths[i] - minimums[i]
			}
		}
		if shrinkable > 0 {
			ratio := min(-free/shrinkable, 1)
			for i, track := range grid.Columns {
				if track.Auto || track.MaxContent {
					widths[i] -= (widths[i] - minimums[i]) * ratio
				}
			}
			free += shrinkable * ratio
		}
	}
	if flexTracks == 0 {
		for _, track := range grid.Columns {
			if track.Auto {
				flexTracks++
			}
		}
		for i, track := range grid.Columns {
			if track.Auto {
				widths[i] += max(free, 0) / float64(flexTracks)
			}
		}
	} else {
		for i, track := range grid.Columns {
			if track.Flex {
				widths[i] += max(free, 0) / float64(flexTracks)
			}
		}
	}

	xs := gridOffsets(x, widths, colGap)
	heights := make([]float64, rows)
	for i, it := range items {
		area := areas[i]
		width := xs[area.ColEnd] - xs[area.Col] - colGap
		if it.node != nil {
			it.bm = l.boxMetrics(it.st, width)
		}
		it.w = max(width-it.outerW(0), 0)
		if it.node != nil {
			if w, ok := l.cssWidth(it.st, it.bm, width); ok {
				it.w = w
			}
		}
		it.h = l.flexMeasure(it, width)
		if area.RowEnd-area.Row == 1 {
			heights[area.Row] = max(heights[area.Row], it.h)
		}
	}
	for i, it := range items {
		area := areas[i]
		if area.RowEnd-area.Row == 1 {
			continue
		}
		available := float64(area.RowEnd-area.Row-1) * rowGap
		for _, h := range heights[area.Row:area.RowEnd] {
			available += h
		}
		heights[area.RowEnd-1] += max(it.h-available, 0)
	}
	ys := gridOffsets(y, heights, rowGap)
	l.noUnits++
	for i, it := range items {
		area := areas[i]
		width := xs[area.ColEnd] - xs[area.Col] - colGap
		height := ys[area.RowEnd] - ys[area.Row] - rowGap
		l.flexPlaceItem(it, st, xs[area.Col], ys[area.Row], width, height)
	}
	l.noUnits--
	bottom := ys[rows] - rowGap
	if bottom > y {
		l.addUnit(y, bottom)
	}
	return bottom
}

func gridOffsets(start float64, sizes []float64, gap float64) []float64 {
	offsets := make([]float64, len(sizes)+1)
	offsets[0] = start
	for i, size := range sizes {
		offsets[i+1] = offsets[i] + size + gap
	}
	return offsets
}
