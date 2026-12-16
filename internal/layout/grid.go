package layout

import (
	"math"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// gridContent places items in DOM order, in equal-width columns and
// content-sized rows. Each row is a pagination unit, as with flex rows.
func (l *layouter) gridContent(n *dom.Node, st *css.Style, x, y, cw, height float64, heightDefinite bool, parentH float64, parentOK bool) float64 {
	items := l.flexItems(n, st, x, y, cw)
	if len(items) == 0 || l.err != nil {
		return y
	}
	colGap := max(l.resolveLen(st, &st.ColumnGap, cw), 0)
	// The height is zero when the grid has no definite block size.
	rowGap := max(l.resolveLen(st, &st.RowGap, height), 0)
	if st.NamedGrid != nil {
		return l.namedGridContent(items, st, x, y, cw, height, heightDefinite, parentH, parentOK, colGap, rowGap)
	}
	if strings.HasPrefix(st.GridAutoFlow, "column") && st.GridColumns.Repeat == "" {
		return l.columnFlowGridContent(items, st, x, y, cw, colGap, rowGap)
	}
	columns, minimum := 1, 0.0
	if st.GridColumns.Repeat != "" {
		minimum = max(l.resolveLen(st, &st.GridColumns.Min, cw), 0)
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
				if w, ok := l.itemContentWidth(it.node, it.st, it.bm, track); ok {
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

// maxGridColumns caps the columns of a named grid, implicit ones
// included (explicit templates are already limited to 32 tracks by
// the parser). Definite placements and spans past it clamp to the
// last allowed column, so a value such as grid-column: 10000 cannot
// blow up the track arrays or the placement scan.
const maxGridColumns = 32

// resolveGridAxis turns a parsed grid-column or grid-row value into
// a starting cell and a span in a grid whose explicit part has tracks
// tracks. definite reports whether the value names the starting
// line; a definite end line combined with a span implies the start.
// Negative lines count from the end of the explicit grid. A start
// line of -1 sits at the end of the explicit grid, where no explicit
// track exists, so one implicit track follows it; positive lines past
// the explicit grid also create implicit tracks (the caller grows its
// grid to fit). An end line without a span or start line means span 1. limit, when positive, is the
// largest track count the axis may reach: start and span clamp to it
// (columns pass maxGridColumns; rows grow without bound and pass 0).
func resolveGridAxis(gl css.GridLine, tracks int, limit int) (start, span int, definite bool) {
	span = gl.Span
	line := gl.Start
	if line == 0 && gl.End != 0 && span > 0 {
		line = gl.End - span
	}
	if line == 0 && gl.End != 0 {
		// Only the end line is given ("auto / 5"): the span is 1 and the
		// start cell sits one before the end line. A negative end line
		// is resolved against the explicit grid's tracks+1 lines first.
		end := gl.End - 1
		if gl.End < 0 {
			end = tracks + 1 + gl.End
		}
		cell := max(end-1, 0)
		if limit > 0 {
			cell = min(cell, limit-1)
		}
		return cell, 1, true
	}
	if line != 0 {
		cell := line - 1
		if line < 0 {
			cell = tracks + 1 + line
		}
		cell = max(cell, 0)
		if limit > 0 {
			cell = min(cell, limit-1)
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
		if limit > 0 {
			span = min(span, limit-cell)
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
// the page). A definite column or a span past the explicit grid
// creates implicit columns (Issue #761), so the grid has as many
// columns as the explicit ones, the furthest definite end line and
// the widest span need, up to maxGridColumns; the count is returned
// with the areas. Rows grow without bound.
func gridItemAreas(items []*flexItem, grid *css.NamedGrid) ([]css.GridArea, int) {
	explicit := len(grid.Columns)
	areas := make([]css.GridArea, len(items))
	if explicit == 0 {
		return areas, 0
	}
	limit := max(explicit, maxGridColumns)
	// Named areas lie inside the explicit grid, so only the other
	// items can widen it.
	columns := explicit
	for _, it := range items {
		if it.node == nil {
			continue
		}
		if _, ok := grid.Areas[it.st.GridArea]; ok {
			continue
		}
		col, cspan, colDef := resolveGridAxis(it.st.GridColumn, explicit, limit)
		if !colDef {
			col = 0
		}
		columns = max(columns, min(col+cspan, limit))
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
		col, cspan, colDef = resolveGridAxis(it.st.GridColumn, explicit, limit)
		row, rspan, rowDef = resolveGridAxis(it.st.GridRow, grid.Rows, 0)
		// columns already covers every definite end line and span, so
		// this is a safety net: an item wider than the grid could
		// never fit and the placement scan below would not terminate.
		cspan = min(cspan, columns)
		if colDef {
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
	return areas, columns
}

// gridColumnTracks returns the explicit column tracks of grid padded
// with auto tracks (the default grid-auto-columns) up to columns.
func gridColumnTracks(grid *css.NamedGrid, columns int) []css.GridTrack {
	tracks := grid.Columns
	if columns > len(tracks) {
		tracks = append([]css.GridTrack(nil), tracks...)
		for len(tracks) < columns {
			tracks = append(tracks, css.GridTrack{Auto: true})
		}
	}
	return tracks
}

func (l *layouter) namedGridContent(items []*flexItem, st *css.Style, x, y, cw, height float64, heightDefinite bool, parentH float64, parentOK bool, colGap, rowGap float64) float64 {
	grid := st.NamedGrid
	areas, columns := gridItemAreas(items, grid)
	// Implicit columns behave as grid-auto-columns: auto.
	tracks := gridColumnTracks(grid, columns)
	rows := grid.Rows
	for _, area := range areas {
		rows = max(rows, area.RowEnd)
	}

	widths := make([]float64, columns)
	minimums := make([]float64, columns)
	free := cw - float64(columns-1)*colGap
	flexTracks := 0
	for i, track := range tracks {
		widths[i] = max(0, l.resolveLen(st, &track.Size, cw))
		if track.Flex {
			flexTracks++
		}
	}
	for i, it := range items {
		area := areas[i]
		if area.ColEnd-area.Col != 1 || it.node == nil {
			continue
		}
		track := tracks[area.Col]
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
		for i, track := range tracks {
			if track.Auto || track.MaxContent {
				shrinkable += widths[i] - minimums[i]
			}
		}
		if shrinkable > 0 {
			ratio := min(-free/shrinkable, 1)
			for i, track := range tracks {
				if track.Auto || track.MaxContent {
					widths[i] -= (widths[i] - minimums[i]) * ratio
				}
			}
			free += shrinkable * ratio
		}
	}
	if flexTracks == 0 {
		for _, track := range tracks {
			if track.Auto {
				flexTracks++
			}
		}
		for i, track := range tracks {
			if track.Auto {
				widths[i] += max(free, 0) / float64(flexTracks)
			}
		}
	} else {
		// Flex tracks share the free space in proportion to their
		// factors (the parser always sets FlexFactor for a flex
		// track, so an explicit 0fr gets nothing). When the factors
		// sum to less than 1, only that fraction of the free space
		// is distributed and the rest is left over (CSS Grid §7.7).
		var total float64
		for _, track := range tracks {
			if track.Flex {
				total += track.FlexFactor
			}
		}
		if total > 0 {
			denominator := max(total, 1)
			for i, track := range tracks {
				if track.Flex {
					widths[i] += max(free, 0) * track.FlexFactor / denominator
				}
			}
		}
	}

	xs := gridOffsets(x, widths, colGap)
	content := make([]float64, rows)
	for i, it := range items {
		area := areas[i]
		width := xs[area.ColEnd] - xs[area.Col] - colGap
		if it.node != nil {
			it.bm = l.boxMetrics(it.st, width)
		}
		it.w = max(width-it.outerW(0), 0)
		if it.node != nil {
			if w, ok := l.itemContentWidth(it.node, it.st, it.bm, width); ok {
				it.w = w
			}
		}
		it.h = l.flexMeasure(it, width)
		if area.RowEnd-area.Row == 1 {
			content[area.Row] = max(content[area.Row], it.h)
		}
	}
	heights, fixed := gridRowHeights(l, st, grid.RowTracks, content, height, heightDefinite)
	contentTotal := float64(rows-1) * rowGap
	for _, h := range heights {
		contentTotal += h
	}
	effH, effOK := height, heightDefinite
	if st.MinHeight != nil || st.MaxHeight != nil {
		bm := l.boxMetrics(st, cw)
		base := contentTotal
		if effOK {
			base = effH
		}
		if c := l.clampHeight(st, base, bm, parentH, parentOK); c != base {
			effH, effOK = c, true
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
		if deficit := it.h - available; deficit > 0 {
			// Fixed rows keep their size; the deficit is shared
			// equally by the rows of the span that may still grow
			// (the track sizing algorithm distributes a spanning
			// item's excess over its spanned tracks), and is lost
			// (the item overflows) when every row it spans is
			// fixed.
			grow := 0
			for r := area.Row; r < area.RowEnd; r++ {
				if !fixed[r] {
					grow++
				}
			}
			if grow > 0 {
				share := deficit / float64(grow)
				for r := area.Row; r < area.RowEnd; r++ {
					if !fixed[r] {
						heights[r] += share
					}
				}
			}
		}
	}
	if effOK && len(grid.RowTracks) > 0 {
		// Flex rows are resolved the way CSS Grid finds the size
		// of an fr: the space the non-flex rows and the gaps leave
		// of the definite height (the flex rows' own minimums are
		// not subtracted) is shared in proportion to the factors,
		// and a row whose base exceeds its share is frozen at its
		// base while the rest share what is left. A factor sum
		// below 1 distributes only that fraction (CSS Grid §7.7).
		leftover := effH - float64(rows-1)*rowGap
		var active []int
		for i := range heights {
			if i < len(grid.RowTracks) && grid.RowTracks[i].Flex {
				if grid.RowTracks[i].FlexFactor > 0 {
					active = append(active, i)
				}
			} else {
				leftover -= heights[i]
			}
		}
		for len(active) > 0 && leftover > 0 {
			var total float64
			for _, i := range active {
				total += grid.RowTracks[i].FlexFactor
			}
			denominator := max(total, 1)
			froze := false
			var rest []int
			for _, i := range active {
				if heights[i] > leftover*grid.RowTracks[i].FlexFactor/denominator {
					leftover -= heights[i]
					froze = true
				} else {
					rest = append(rest, i)
				}
			}
			active = rest
			if !froze {
				for _, i := range active {
					heights[i] = leftover * grid.RowTracks[i].FlexFactor / denominator
				}
				break
			}
		}
	}
	// align-content: normal behaves as stretch for grid: when the
	// container's height, clamped by min-height and max-height
	// (percentages against the containing block, border-box aware),
	// exceeds the rows and gaps, the auto rows share the excess
	// equally (Issue #830). Fixed, flex, min-content and
	// max-content rows do not grow.
	if effOK {
		excess := effH - float64(rows-1)*rowGap
		for _, h := range heights {
			excess -= h
		}
		if excess > 0 {
			var growable []int
			for i := range heights {
				if fixed[i] {
					continue
				}
				if i < len(grid.RowTracks) {
					t := grid.RowTracks[i]
					if t.Flex || t.MinContent || t.MaxContent {
						continue
					}
				}
				growable = append(growable, i)
			}
			for _, i := range growable {
				heights[i] += excess / float64(len(growable))
			}
		}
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

// gridRowHeights resolves the base height of every row from the
// explicit row tracks (grid-template-rows, or the row sizes of a
// grid-template shorthand) and the content heights. A fixed-length
// track gives its size and is marked fixed, so a spanning item's
// deficit cannot grow it. A flex track's base is its minimum: the
// length of a minmax(<length>, <flex>) — the content height does
// not raise it — or, for a bare <flex> whose minimum is auto, the
// content height. (The parser makes minmax(0, <flex>) look like a
// bare <flex>, so that form also floors at its content.) The
// caller grows flex bases into a definite height. Auto,
// min-content and max-content tracks and implicit rows keep their
// content height. A percentage track against an indefinite height
// behaves as auto.
func gridRowHeights(l *layouter, st *css.Style, tracks []css.GridTrack, content []float64, height float64, heightDefinite bool) (heights []float64, fixed []bool) {
	heights = make([]float64, len(content))
	fixed = make([]bool, len(content))
	for i := range content {
		heights[i] = content[i]
		if i >= len(tracks) {
			continue
		}
		track := tracks[i]
		switch {
		case track.Flex:
			if track.Size.Unit != css.UnitNone || track.Size.Value != 0 {
				// minmax(<length>, <flex>): the minimum is the
				// length. A percentage minimum against an
				// indefinite height behaves as auto (content).
				if !(track.Size.HasPercent() && !heightDefinite) {
					heights[i] = max(0, l.resolveLen(st, &track.Size, height))
				}
			}
			// A bare <flex> keeps the content height as its base.
		case track.Auto || track.MinContent || track.MaxContent:
			// Content-sized, as before grid-template-rows was read.
		default:
			if track.Size.HasPercent() && !heightDefinite {
				continue
			}
			heights[i] = max(0, l.resolveLen(st, &track.Size, height))
			fixed[i] = true
		}
	}
	return heights, fixed
}

// gridRowSpanStart turns an item's grid-row into a row span and a
// 0-based definite start row for column-flow placement; start is -1
// when the row is automatic. Negative lines count from the end of an
// explicit row grid that a column-flow grid without templates does
// not have, so they are treated as automatic.
func gridRowSpanStart(gl css.GridLine) (span, start int) {
	span = gl.Span
	if span == 0 && gl.Start != 0 && gl.End != 0 && gl.End > gl.Start {
		span = gl.End - gl.Start
	}
	if span < 1 {
		span = 1
	}
	start = -1
	if gl.Start > 0 {
		start = gl.Start - 1
	} else if gl.Start == 0 && gl.End != 0 {
		if s := gl.End - span; s >= 1 {
			start = s - 1
		}
	}
	return span, start
}

// gridColSpanStart turns an item's grid-column into a column span and
// a 0-based definite start column for column-flow placement, with the
// same rules as gridRowSpanStart (start is -1 when automatic).
func gridColSpanStart(gl css.GridLine) (span, start int) {
	return gridRowSpanStart(gl)
}

// columnFlowPlace assigns each item a (col,row) cell for grid-auto-flow: column.
// spans[i] / colSpans[i] are the item's row / column spans (>=1), starts[i] /
// colStarts[i] its definite 0-based row / column start or -1 for auto.
// Rows R = max(1, max span, max(start+span) for definite rows); columns grow
// as needed. Occupancy covers each item's whole rectangle. Items definite on
// both axes go first, exactly where they ask (they may overlap each other).
// The rest follow in document order from a cursor that moves column-major:
//   - a definite row takes the first column at/after the cursor column whose
//     rectangle at that row is free; as in CSS sparse packing, a start above
//     the cursor row cannot go back up the cursor column, so it moves on;
//   - a definite column takes its first free row there, or a new row band
//     below the others (growing R) when no row fits;
//   - an automatic item takes the first free rectangle in column-major order.
//
// With dense, each search starts from the origin instead of the cursor,
// so later items backfill holes left by earlier ones.
func columnFlowPlace(spans, starts, colSpans, colStarts []int, dense bool) (cols, rows []int, ncols, nrows int) {
	nrows = 1
	for i, span := range spans {
		nrows = max(nrows, span)
		if starts[i] >= 0 {
			nrows = max(nrows, starts[i]+span)
		}
	}
	cols, rows = make([]int, len(spans)), make([]int, len(spans))
	used := map[[2]int]bool{} // [col, row]
	free := func(col, row, cspan, rspan int) bool {
		for c := col; c < col+cspan; c++ {
			for r := row; r < row+rspan; r++ {
				if used[[2]int{c, r}] {
					return false
				}
			}
		}
		return true
	}
	place := func(i, col, row int) {
		for c := col; c < col+colSpans[i]; c++ {
			for r := row; r < row+spans[i]; r++ {
				used[[2]int{c, r}] = true
			}
		}
		cols[i], rows[i] = col, row
		ncols = max(ncols, col+colSpans[i])
	}
	placed := make([]bool, len(spans))
	for i := range spans {
		if starts[i] >= 0 && colStarts[i] >= 0 {
			place(i, colStarts[i], starts[i])
			placed[i] = true
		}
	}
	curCol, curRow := 0, 0
	for i, span := range spans {
		if placed[i] {
			continue
		}
		cspan := colSpans[i]
		col, row := curCol, curRow
		if dense {
			col, row = 0, 0
		}
		switch {
		case starts[i] >= 0:
			if !dense && starts[i] < row {
				col++
			}
			row = starts[i]
			for !free(col, row, cspan, span) {
				col++
			}
		case colStarts[i] >= 0:
			col = colStarts[i]
			for row = 0; row+span <= nrows && !free(col, row, cspan, span); row++ {
			}
			if row+span > nrows {
				row = nrows
				nrows += span
			}
		default:
			// A fresh column is empty and span <= nrows, so this ends.
			for row+span > nrows || !free(col, row, cspan, span) {
				row++
				if row+span > nrows {
					col, row = col+1, 0
				}
			}
		}
		place(i, col, row)
		curCol, curRow = col, row+span
		if curRow >= nrows {
			curCol, curRow = col+1, 0
		}
	}
	return cols, rows, ncols, nrows
}

// columnFlowGridContent lays out a grid with grid-auto-flow: column
// and no column template: items fill the implicit rows top to bottom,
// then start a new auto-sized column, so the grid grows sideways
// (Issue #438: GitHub's marquee is one horizontal band of grid items
// each spanning two rows). Columns are as wide as their widest item's
// max-content contribution; rows are content-sized as in
// namedGridContent.
func (l *layouter) columnFlowGridContent(items []*flexItem, st *css.Style, x, y, cw, colGap, rowGap float64) float64 {
	spans := make([]int, len(items))
	starts := make([]int, len(items))
	colSpans := make([]int, len(items))
	colStarts := make([]int, len(items))
	for i, it := range items {
		// An anonymous item carries the container's style, whose
		// zero GridLine is span 1 and automatic.
		var row, col css.GridLine
		if it.node != nil {
			row, col = it.st.GridRow, it.st.GridColumn
		}
		spans[i], starts[i] = gridRowSpanStart(row)
		colSpans[i], colStarts[i] = gridColSpanStart(col)
	}
	dense := strings.Contains(st.GridAutoFlow, "dense")
	cols, rows, ncols, nrows := columnFlowPlace(spans, starts, colSpans, colStarts, dense)

	outer := make([]float64, len(items))
	for i, it := range items {
		var content float64
		if it.node != nil {
			it.bm = l.boxMetrics(it.st, cw)
			if w, ok := l.itemContentWidth(it.node, it.st, it.bm, cw); ok {
				content = w
			} else {
				_, mx := l.contentWidths(it.node, it.st, cw)
				content = l.clampWidth(it.st, mx, it.bm, cw)
			}
		} else {
			var segs []seg
			for _, c := range it.run {
				l.collect(c, &segs)
			}
			_, content = l.inlineWidths(segs, cw)
		}
		outer[i] = it.outerW(content)
	}
	// Single-column items size their column first; an item spanning
	// several columns then shares any deficit against the tracks and
	// gaps it crosses equally between them.
	widths := make([]float64, ncols)
	for i := range items {
		if colSpans[i] == 1 {
			widths[cols[i]] = max(widths[cols[i]], outer[i])
		}
	}
	for i := range items {
		if colSpans[i] == 1 {
			continue
		}
		have := colGap * float64(colSpans[i]-1)
		for _, w := range widths[cols[i] : cols[i]+colSpans[i]] {
			have += w
		}
		if outer[i] > have {
			add := (outer[i] - have) / float64(colSpans[i])
			for c := cols[i]; c < cols[i]+colSpans[i]; c++ {
				widths[c] += add
			}
		}
	}
	// Auto tracks stretch to fill a definite inline size (CSS Grid
	// content distribution, as in namedGridContent's auto tracks):
	// with width: max-content the container is exactly the tracks'
	// sum, so nothing is distributed then.
	if ncols > 0 {
		total := colGap * float64(ncols-1)
		for _, w := range widths {
			total += w
		}
		if total < cw {
			extra := (cw - total) / float64(ncols)
			for i := range widths {
				widths[i] += extra
			}
		}
	}

	xs := gridOffsets(x, widths, colGap)
	// An item's track is the columns it spans plus the gaps between them.
	trackW := func(i int) float64 {
		return xs[cols[i]+colSpans[i]] - xs[cols[i]] - colGap
	}
	heights := make([]float64, nrows)
	for i, it := range items {
		width := trackW(i)
		it.w = max(width-it.outerW(0), 0)
		if it.node != nil {
			if w, ok := l.itemContentWidth(it.node, it.st, it.bm, width); ok {
				it.w = w
			}
		}
		it.h = l.flexMeasure(it, width)
		if spans[i] == 1 {
			heights[rows[i]] = max(heights[rows[i]], it.h)
		}
	}
	for i, it := range items {
		if spans[i] == 1 {
			continue
		}
		end := rows[i] + spans[i]
		available := float64(spans[i]-1) * rowGap
		for _, h := range heights[rows[i]:end] {
			available += h
		}
		heights[end-1] += max(it.h-available, 0)
	}
	ys := gridOffsets(y, heights, rowGap)
	l.noUnits++
	for i, it := range items {
		height := ys[rows[i]+spans[i]] - ys[rows[i]] - rowGap
		l.flexPlaceItem(it, st, xs[cols[i]], ys[rows[i]], trackW(i), height)
	}
	l.noUnits--
	bottom := ys[nrows] - rowGap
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
