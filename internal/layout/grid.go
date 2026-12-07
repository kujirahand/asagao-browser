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

// resolveGridAxis turns a parsed grid-column or grid-row value into
// a starting cell and a span within an explicit grid of tracks
// tracks. definite reports whether the value names the starting
// line; a definite end line combined with a span implies the start.
// Implicit columns are not created, so a column start beyond the
// explicit grid clamps to its last track (clampToGrid); rows grow
// without bound and only resolve negative lines against tracks.
func resolveGridAxis(gl css.GridLine, tracks int, clampToGrid bool) (start, span int, definite bool) {
	span = gl.Span
	line := gl.Start
	if line == 0 && gl.End != 0 && span > 0 {
		line = gl.End - span
	}
	if line != 0 {
		cell := line - 1
		if line < 0 {
			cell = tracks + 1 + line
		}
		cell = max(cell, 0)
		if clampToGrid {
			cell = min(cell, max(tracks-1, 0))
		}
		if span == 0 && gl.End != 0 {
			end := gl.End - 1
			if gl.End < 0 {
				end = tracks + 1 + gl.End
			}
			span = end - cell
		}
		if span < 1 {
			span = 1
		}
		return cell, span, true
	}
	if span < 1 {
		span = 1
	}
	return 0, span, false
}

// gridItemAreas assigns every item its cell rectangle in a named
// grid: named grid-area items first, then items whose row is
// definite, then the rest in row-major order from a shared cursor
// (sparse packing). An item's grid-column / grid-row span is honored
// (Issue #441: Primer's brand grid is repeat(12, minmax(0, 1fr)) and
// its single column child spans all twelve tracks; placing it in
// the first track alone squeezed the whole hero into one twelfth of
// the page). Spans are clamped to the explicit columns; rows grow
// without bound.
func gridItemAreas(items []*flexItem, grid *css.NamedGrid) []css.GridArea {
	columns := len(grid.Columns)
	areas := make([]css.GridArea, len(items))
	if columns == 0 {
		return areas
	}
	occupied := map[int]bool{}
	mark := func(a css.GridArea) {
		for r := a.Row; r < a.RowEnd; r++ {
			for c := a.Col; c < a.ColEnd && c < columns; c++ {
				occupied[r*columns+c] = true
			}
		}
	}
	fits := func(row, col, rspan, cspan int) bool {
		if col < 0 || col+cspan > columns {
			return false
		}
		for r := row; r < row+rspan; r++ {
			for c := col; c < col+cspan; c++ {
				if occupied[r*columns+c] {
					return false
				}
			}
		}
		return true
	}
	placed := make([]bool, len(items))
	for i, it := range items {
		if it.node == nil {
			continue
		}
		if area, ok := grid.Areas[it.st.GridArea]; ok {
			areas[i], placed[i] = area, true
			mark(area)
		}
	}
	axes := func(it *flexItem) (col, cspan int, colDef bool, row, rspan int, rowDef bool) {
		if it.node == nil {
			return 0, 1, false, 0, 1, false
		}
		col, cspan, colDef = resolveGridAxis(it.st.GridColumn, columns, true)
		row, rspan, rowDef = resolveGridAxis(it.st.GridRow, grid.Rows, false)
		cspan = min(cspan, columns)
		if colDef {
			// A span running past the last track is cut there;
			// otherwise no row could ever fit the item and the
			// placement scan below would not terminate.
			cspan = min(cspan, columns-col)
		}
		return
	}
	// Items locked to a row go before the cursor pass, as in CSS.
	for i, it := range items {
		if placed[i] {
			continue
		}
		col, cspan, colDef, row, rspan, rowDef := axes(it)
		if !rowDef {
			continue
		}
		if !colDef {
			col = 0
			for !fits(row, col, rspan, cspan) && col+cspan < columns {
				col++
			}
		}
		areas[i] = css.GridArea{Row: row, Col: col, RowEnd: row + rspan, ColEnd: col + cspan}
		placed[i] = true
		mark(areas[i])
	}
	cursor := 0
	for i, it := range items {
		if placed[i] {
			continue
		}
		col, cspan, colDef, _, rspan, _ := axes(it)
		cell := cursor
		for {
			row, at := cell/columns, cell%columns
			if colDef {
				at = col
				if fits(row, at, rspan, cspan) {
					cell = row*columns + at
					break
				}
				cell = (row + 1) * columns
				continue
			}
			if at+cspan <= columns && fits(row, at, rspan, cspan) {
				break
			}
			cell++
		}
		row, at := cell/columns, cell%columns
		areas[i] = css.GridArea{Row: row, Col: at, RowEnd: row + rspan, ColEnd: at + cspan}
		placed[i] = true
		mark(areas[i])
		cursor = cell + cspan
	}
	return areas
}

func (l *layouter) namedGridContent(items []*flexItem, st *css.Style, x, y, cw, colGap, rowGap float64) float64 {
	grid := st.NamedGrid
	columns := len(grid.Columns)
	rows := grid.Rows
	areas := gridItemAreas(items, grid)
	for _, area := range areas {
		rows = max(rows, area.RowEnd)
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
