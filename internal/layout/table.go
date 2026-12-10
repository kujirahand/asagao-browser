package layout

import (
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// maxTableCols limits the columns of one table (colspans included), which
// size several per-column arrays.
const maxTableCols = 10000

type tcell struct {
	n          *dom.Node
	st         *css.Style
	bm         boxm
	col, span  int
	rowspan    int
	height     float64 // natural border-box height of the content
	need       float64 // height the rows must provide (height, or a CSS height minimum)
	minW, maxW float64 // outer (border-box) widths
	fixed      float64 // outer width, or -1
	pct        float64 // percentage of the table width, or -1
}

type trow struct {
	n     *dom.Node
	gn    *dom.Node // enclosing row group (thead/tbody/tfoot), or nil
	st    *css.Style
	cells []*tcell
	group int
	head  bool
	anon  bool
}

func (l *layouter) newTableCell(cc *dom.Node, ccs *css.Style, cw float64) *tcell {
	span, rowspan := 1, 1
	if v, err := strconv.Atoi(cc.Attr["colspan"]); err == nil && v > 1 {
		span = min(v, 1000)
	}
	if v, err := strconv.Atoi(cc.Attr["rowspan"]); err == nil && v > 1 {
		rowspan = min(v, 1000)
	} else if errors.Is(err, strconv.ErrRange) && v > 0 {
		rowspan = 1000
	}
	tc := &tcell{n: cc, st: ccs, span: span, rowspan: rowspan, fixed: -1, pct: -1}
	tc.bm = l.boxMetrics(ccs, cw)
	extra := tc.bm.hExtra()
	mn, mx := l.contentWidths(cc, ccs, cw)
	tc.minW, tc.maxW = mn+extra, mx+extra
	if w := ccs.Width; w != nil {
		// Only a plain percentage is a column-share weight;
		// calc() (even with a % term) resolves against cw as a fixed width.
		if w.Unit == css.UnitPercent {
			tc.pct = w.Value
		} else {
			tc.fixed = w.ResolveVP(l.vp, ccs.FontSize.Value, css.RootFontSize, cw) + extra
		}
	}
	return tc
}

func (l *layouter) collectRows(n *dom.Node, out *[]*trow, cw float64) {
	group := 0
	seenHead := false
	var collect func(*dom.Node, int, bool)
	collect = func(parent *dom.Node, groupID int, head bool) {
		var pending *trow
		flushPending := func() {
			if pending != nil {
				*out = append(*out, pending)
				pending = nil
			}
		}
		for _, c := range l.styles.LayoutChildren(parent) {
			if c.IsText() {
				continue
			}
			cs := l.styles.Style(c)
			switch cs.Display {
			case "table-cell":
				// Anonymous table-row generation (CSS 2.1 17.2.1): wrap
				// consecutive direct table-cell children in an anonymous row.
				if pending == nil {
					pending = &trow{group: groupID, head: head, anon: true}
					if parent != n {
						pending.gn = parent
					}
				}
				pending.cells = append(pending.cells, l.newTableCell(c, cs, cw))
			case "table-row-group":
				flushPending()
				group++
				isHead := c.Tag == "thead" && !seenHead
				if c.Tag == "thead" {
					seenHead = true
				}
				collect(c, group, isHead)
				group++
				groupID = group
			case "table-row":
				flushPending()
				r := &trow{n: c, st: cs, group: groupID, head: head}
				if parent != n {
					r.gn = parent
				}
				for _, cc := range l.styles.LayoutChildren(c) {
					if cc.IsText() {
						continue
					}
					ccs := l.styles.Style(cc)
					if ccs.Display != "table-cell" {
						continue
					}
					r.cells = append(r.cells, l.newTableCell(cc, ccs, cw))
				}
				*out = append(*out, r)
			default:
				flushPending()
				if parent == n {
					group++
					groupID = group
				}
			}
		}
		flushPending()
	}
	collect(n, 0, false)
}

// pageSim mirrors pagination while table units are being emitted.
// breakAt is the flow y of the page started by the last feed that returned true.
type pageSim struct {
	cur           float64
	placed, force bool
	keep          bool
	keepTop       float64
	breakAt       float64
}

func (s *pageSim) wouldBreak(u unit, avail float64) bool {
	return !u.forced && s.placed && (s.force || u.bottom-s.cur > avail+pageEps)
}
func (s *pageSim) feed(u unit, avail float64) bool {
	if u.forced {
		s.force = true
		s.keep = false
		return false
	}
	// keep-with-next: the previous fragment asked not to be split from this
	// one. Move both to the next page when they fit there together. If they
	// do not, allow the break so a tall follower cannot loop or leave a
	// blank page.
	if s.keep && s.placed && !s.force && u.bottom-s.cur > avail+pageEps && u.bottom-s.keepTop <= avail+pageEps {
		s.breakAt = s.keepTop
		s.cur = s.keepTop
		s.placed, s.force = true, false
		// The chain continues; keepTop stays at the chain's start.
		s.keep = u.keepWithNext
		return true
	}
	broke := s.wouldBreak(u, avail)
	if broke {
		s.cur = u.top
		s.breakAt = u.top
	}
	s.placed, s.force = true, false
	// keepTop is set only when a chain starts, not for each link.
	if u.keepWithNext && !s.keep {
		s.keepTop = u.top
	}
	if broke && u.keepWithNext {
		s.keepTop = u.top
	}
	s.keep = u.keepWithNext
	return broke
}

// tableColWidths returns the per-column width prescriptions of the
// table's <colgroup> and <col> elements, in column order: fixed[i] is
// an absolute width and pct[i] a percentage of the table width, -1
// when the column prescribes neither. A colgroup with <col> children
// contributes its columns (its own width and span are ignored, as
// the HTML standard says); a colgroup without <col> children stands
// for span columns of its own width. The width comes from the
// computed style, which covers both CSS width and the width
// attribute (a presentational hint in the cascade).
func (l *layouter) tableColWidths(n *dom.Node, fs, cw float64) (fixed, pct []float64) {
	spanOf := func(node *dom.Node) int {
		if v, err := strconv.Atoi(node.Attr["span"]); err == nil && v > 1 {
			return min(v, maxTableCols)
		}
		return 1
	}
	add := func(node *dom.Node) {
		st := l.styles.Style(node)
		f, p := -1.0, -1.0
		if w := st.Width; w != nil {
			if w.Unit == css.UnitPercent {
				p = w.Value
			} else {
				f = w.ResolveVP(l.vp, st.FontSize.Value, css.RootFontSize, cw)
			}
		}
		for i, span := 0, spanOf(node); i < span; i++ {
			fixed = append(fixed, f)
			pct = append(pct, p)
		}
	}
	for _, c := range n.Children {
		switch c.Tag {
		case "col":
			add(c)
		case "colgroup":
			var cols []*dom.Node
			for _, g := range c.Children {
				if g.Tag == "col" {
					cols = append(cols, g)
				}
			}
			if len(cols) == 0 {
				add(c)
			} else {
				for _, col := range cols {
					add(col)
				}
			}
		}
	}
	return fixed, pct
}

// colBg holds the background styles that paint one table column:
// the colgroup layer first, then the col layer over it (the CSS table
// painting order, Issue #370 stage 3). Either may be nil.
type colBg struct {
	group, col         *css.Style
	groupNode, colNode *dom.Node
}

// tableColBackgrounds returns the per-column background layers of the
// table's <colgroup> and <col> elements, in column order, following
// the same span rules as tableColWidths.
func (l *layouter) tableColBackgrounds(n *dom.Node) []colBg {
	spanOf := func(node *dom.Node) int {
		if v, err := strconv.Atoi(node.Attr["span"]); err == nil && v > 1 {
			return min(v, maxTableCols)
		}
		return 1
	}
	var out []colBg
	for _, c := range n.Children {
		switch c.Tag {
		case "col":
			st := l.styles.Style(c)
			for i, span := 0, spanOf(c); i < span; i++ {
				out = append(out, colBg{col: st, colNode: c})
			}
		case "colgroup":
			gst := l.styles.Style(c)
			var cols []*dom.Node
			for _, g := range c.Children {
				if g.Tag == "col" {
					cols = append(cols, g)
				}
			}
			if len(cols) == 0 {
				for i, span := 0, spanOf(c); i < span; i++ {
					out = append(out, colBg{group: gst, groupNode: c})
				}
			} else {
				for _, col := range cols {
					st := l.styles.Style(col)
					for i, span := 0, spanOf(col); i < span; i++ {
						out = append(out, colBg{group: gst, groupNode: c, col: st, colNode: col})
					}
				}
			}
		}
	}
	return out
}

// emitColumnBackgrounds paints the colgroup and col background colors
// under one row segment, in that order. Painting per row segment
// keeps the fills correct when a block is re-emitted for a repeated
// thead or split across pages.
func (l *layouter) emitColumnBackgrounds(colBgs []colBg, tx, y float64, colX []float64, h float64) {
	for j, cb := range colBgs {
		if j+1 >= len(colX) {
			break
		}
		w := colX[j+1] - colX[j]
		if !(w > 0) || !(h > 0) {
			continue
		}
		if cb.group != nil && cb.group.BackgroundColor != nil {
			l.emit(prim{kind: pFill, x: tx + colX[j], y: y, w: w, h: h, color: *cb.group.BackgroundColor, from: cb.groupNode})
		}
		if cb.col != nil && cb.col.BackgroundColor != nil {
			l.emit(prim{kind: pFill, x: tx + colX[j], y: y, w: w, h: h, color: *cb.col.BackgroundColor, from: cb.colNode})
		}
	}
}

// table lays out a table box. Widths follow a simple algorithm: explicit
// cell widths first, then the remaining columns get their max-content width
// (surplus shared equally), shrinking towards min-content when space is short.
func (l *layouter) table(n *dom.Node, st *css.Style, x, y, cw float64) float64 {
	return l.tableW(n, st, x, y, cw, nil)
}

// tableW is table with an optional flex-resolved content width.
func (l *layouter) tableW(n *dom.Node, st *css.Style, x, y, cw float64, widthOverride *float64) float64 {
	if l.err != nil {
		return 0
	}
	var rows []*trow
	l.collectRows(n, &rows, cw)
	if len(rows) == 0 {
		// A table with ordinary children needs an anonymous row and cell.
		// Until those boxes are constructed, lay out the children as a block
		// rather than dropping them entirely (e.g. Wikipedia thumbnails).
		fallback := *st
		// A display:table box cannot establish a container. This block-layout
		// fallback must not gain eligibility merely by changing its display.
		fallback.Display = "block"
		fallback.ContainerType = ""
		fallback.ContainerName = nil
		switch {
		case widthOverride != nil:
			fallback.Width = &css.Length{Value: *widthOverride, Unit: css.UnitPT}
			fallback.BorderBox = false
		case st.Width != nil:
			// A table's width includes its padding and border.
			fallback.BorderBox = true
		case st.WidthKeyword == "":
			// An auto-width table shrinks to fit its content.
			bm := l.boxMetrics(st, cw)
			avail := max(cw-bm.m[css.Left]-bm.m[css.Right]-bm.hExtra(), 0)
			mn, mx := l.contentWidths(n, st, avail)
			w := l.clampWidth(st, max(min(max(mn, min(mx, avail)), avail), 0), bm, cw)
			fallback.Width = &css.Length{Value: w, Unit: css.UnitPT}
			fallback.BorderBox, fallback.MinWidth, fallback.MaxWidth = false, nil, nil
		}
		return l.block(n, &fallback, x, y, cw)
	}
	for _, child := range n.Children {
		if child.Tag != "caption" {
			continue
		}
		style := l.styles.Style(child)
		if style.Display != "none" {
			y = l.block(child, style, x, y, cw)
		}
	}
	fs := st.FontSize.Value
	bm := l.boxMetrics(st, cw)

	ncols := 0
	busy := make([]int, 0)
	end := 0
	for i, r := range rows {
		if i == end {
			end = i + 1
			for end < len(rows) && rows[end].group == r.group {
				end++
			}
		}
		col := 0
		for _, c := range r.cells {
			c.rowspan = min(c.rowspan, end-i)
			for {
				if col+c.span > maxTableCols {
					l.err = fmt.Errorf("layout: table has too many columns (%d)", col+c.span)
					return 0
				}
				conflict := -1
				l.charge(c.span)
				if l.err != nil {
					return 0
				}
				for j := col; j < col+c.span && j < len(busy); j++ {
					if busy[j] > i {
						conflict = j
						break
					}
				}
				if conflict < 0 {
					break
				}
				col = conflict + 1
			}
			c.col = col
			for len(busy) < col+c.span {
				busy = append(busy, 0)
			}
			for j := col; j < col+c.span; j++ {
				busy[j] = i + c.rowspan
			}
			col += c.span
			ncols = max(ncols, col)
		}
	}
	// Sibling margin collapsing, as in block().
	overlap := 0.0
	if l.lastMB >= 0 && bm.m[css.Top] >= 0 {
		overlap = min(l.lastMB, bm.m[css.Top])
	}
	top := y + bm.m[css.Top] - overlap
	if ncols == 0 {
		l.lastMB = bm.m[css.Bottom]
		return top + bm.b[css.Top] + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Bottom] + bm.m[css.Bottom]
	}

	fixed := make([]float64, ncols)
	pct := make([]float64, ncols)
	minW := make([]float64, ncols)
	maxW := make([]float64, ncols)
	for i := range fixed {
		fixed[i], pct[i] = -1, -1
	}
	// Column widths prescribed by <colgroup>/<col> seed the same
	// fixed/pct slots the cells feed; the wider prescription wins,
	// as when several cells share a column.
	colFixed, colPct := l.tableColWidths(n, fs, cw)
	for i := 0; i < ncols && i < len(colFixed); i++ {
		fixed[i] = max(fixed[i], colFixed[i])
		pct[i] = max(pct[i], colPct[i])
	}
	for _, r := range rows {
		for _, c := range r.cells {
			if c.span != 1 {
				continue
			}
			fixed[c.col] = max(fixed[c.col], c.fixed)
			pct[c.col] = max(pct[c.col], c.pct)
			minW[c.col] = max(minW[c.col], c.minW)
			maxW[c.col] = max(maxW[c.col], c.maxW)
		}
	}
	// Spanning cells only widen their columns when those are too narrow.
	for _, r := range rows {
		for _, c := range r.cells {
			if c.span == 1 {
				continue
			}
			var sMin, sMax float64
			for i := c.col; i < c.col+c.span; i++ {
				sMin += minW[i]
				sMax += maxW[i]
			}
			for i := c.col; i < c.col+c.span; i++ {
				if sMin < c.minW {
					minW[i] += (c.minW - sMin) / float64(c.span)
				}
				if sMax < c.maxW {
					maxW[i] += (c.maxW - sMax) / float64(c.span)
				}
			}
		}
	}

	extras := bm.hExtra()
	avail := cw - bm.m[css.Left] - bm.m[css.Right]
	autoWidth := st.Width == nil && widthOverride == nil
	var tableW float64
	pref := make([]float64, ncols)
	var sumPref float64
	if autoWidth {
		for i := range pref {
			switch {
			case fixed[i] >= 0:
				pref[i] = fixed[i]
			case pct[i] >= 0:
				pref[i] = max(maxW[i], minW[i])
			default:
				pref[i] = maxW[i]
			}
			sumPref += pref[i]
		}
		tableW = min(avail, sumPref+extras)
	} else if widthOverride != nil {
		tableW = max(*widthOverride+extras, extras)
	} else {
		tableW = max(st.Width.ResolveVP(l.vp, fs, css.RootFontSize, cw), extras)
	}
	contentW := tableW - extras

	widths := make([]float64, ncols)
	if autoWidth && sumPref <= contentW+1e-6 {
		copy(widths, pref)
	} else {
		done := make([]bool, ncols)
		rem := contentW
		nAuto := 0
		for i := range widths {
			switch {
			case fixed[i] >= 0:
				widths[i], done[i] = fixed[i], true
			case pct[i] >= 0:
				widths[i], done[i] = contentW*pct[i]/100, true
			default:
				nAuto++
				continue
			}
			rem -= widths[i]
		}
		if nAuto > 0 {
			var sumMin, sumMax float64
			for i := range widths {
				if !done[i] {
					sumMin += minW[i]
					sumMax += max(maxW[i], minW[i])
				}
			}
			rem = max(rem, 0)
			switch {
			case rem >= sumMax:
				// Every auto column gets its max-content width; the surplus is shared equally.
				extra := (rem - sumMax) / float64(nAuto)
				for i := range widths {
					if !done[i] {
						widths[i] = max(maxW[i], minW[i]) + extra
					}
				}
			case rem > sumMin:
				// Shrink from max-content towards min-content proportionally.
				t := (rem - sumMin) / (sumMax - sumMin)
				for i := range widths {
					if !done[i] {
						widths[i] = minW[i] + (max(maxW[i], minW[i])-minW[i])*t
					}
				}
			default:
				for i := range widths {
					if !done[i] {
						widths[i] = minW[i]
					}
				}
			}
			nAuto = 0
		}
		if nAuto == 0 && !autoWidth {
			// All columns are fixed: scale them to fill the table.
			var sum float64
			for _, w := range widths {
				sum += w
			}
			if sum > 0 && sum < contentW-1e-6 {
				for i := range widths {
					widths[i] *= contentW / sum
				}
			}
		}
	}
	colX := make([]float64, ncols+1)

	left := x + bm.m[css.Left]
	if st.TextAlign == "center" && tableW+bm.m[css.Left]+bm.m[css.Right] < cw {
		left = x + (cw-tableW)/2
	}
	tx := left + bm.b[css.Left] + bm.p[css.Left]
	for i, w := range widths {
		colX[i+1] = colX[i] + w
	}

	l.breakBefore(st)
	shadowSlots, colorSlot, imageSlot := l.reserveBackground(st)
	before := len(l.units)
	if id := n.Attr["id"]; id != "" {
		l.emit(prim{kind: pTarget, x: left, y: top, w: top, id: id})
	}
	yy := top + bm.b[css.Top] + bm.p[css.Top]
	// Measure all cells before distributing spanning-cell height.
	heights := make([]float64, len(rows))
	type spanning struct {
		row  int
		cell *tcell
	}
	var spans []spanning
	for i, r := range rows {
		for _, c := range r.cells {
			cellW := colX[c.col+c.span] - colX[c.col]
			innerW := max(cellW-c.bm.hExtra(), 0)
			var ch float64
			l.scratch(func() { ch = l.cellFlow(c.n, c.st, 0, 0, innerW) })
			if l.err != nil {
				return 0
			}
			c.height = c.bm.b[css.Top] + c.bm.p[css.Top] + ch + c.bm.p[css.Bottom] + c.bm.b[css.Bottom]
			// A specified height is a border-box minimum for the cell (as in
			// browsers, where table-cell height acts as a minimum). Percentages
			// are ignored: a cell has no definite base for them. It raises the
			// rows only, so the content stays vertically centred as before;
			// taller content still wins.
			c.need = c.height
			if h := c.st.Height; h != nil && !h.HasPercent() {
				c.need = max(c.need, h.ResolveVP(l.vp, c.st.FontSize.Value, css.RootFontSize, 0))
			}
			if c.rowspan == 1 {
				heights[i] = max(heights[i], c.need)
			} else {
				spans = append(spans, spanning{i, c})
			}
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].row+spans[i].cell.rowspan < spans[j].row+spans[j].cell.rowspan })
	for _, sp := range spans {
		end := sp.row + sp.cell.rowspan
		var h float64
		for _, v := range heights[sp.row:end] {
			h += v
		}
		if h < sp.cell.need {
			heights[end-1] += sp.cell.need - h
		}
	}
	type block struct {
		start, end int
		height     float64
	}
	var blocks []block
	for i := 0; i < len(rows); {
		end := i + 1
		for j := i; j < end; j++ {
			for _, c := range rows[j].cells {
				end = max(end, j+c.rowspan)
			}
		}
		var h float64
		for _, v := range heights[i:end] {
			h += v
		}
		blocks = append(blocks, block{i, end, h})
		i = end
	}
	// anchors is false for repeated headings, so an id is emitted once.
	colBgs := l.tableColBackgrounds(n)
	// rowY records the top of each row as first emitted (repeated
	// headings are not recorded), for the row and row group geometry.
	// It is only needed when geometry is collected, so the slices are
	// only allocated then and the drawing path pays nothing for them.
	var rowY []float64
	var rowSeen []bool
	if l.opt.Boxes != nil {
		rowY = make([]float64, len(rows))
		rowSeen = make([]bool, len(rows))
	}
	emitBlock := func(blk block, y float64, anchors bool) {
		pos := y
		for i := blk.start; i < blk.end; i++ {
			l.emitColumnBackgrounds(colBgs, tx, pos, colX, heights[i])
			if rows[i].n != nil {
				l.emitBackground(rows[i].n, rows[i].st, tx, pos, contentW, heights[i], boxm{}, [4]float64{}, [4]float64{})
			}
			pos += heights[i]
		}
		pos = y
		for i := blk.start; i < blk.end; i++ {
			if anchors && l.opt.Boxes != nil {
				rowY[i], rowSeen[i] = pos, true
			}
			if rows[i].n != nil {
				if id := rows[i].n.Attr["id"]; anchors && id != "" {
					l.emit(prim{kind: pTarget, x: tx, y: pos, w: pos, id: id})
				}
			}
			for _, c := range rows[i].cells {
				if l.err != nil {
					return
				}
				var h float64
				for _, v := range heights[i : i+c.rowspan] {
					h += v
				}
				cx := tx + colX[c.col]
				cellW := colX[c.col+c.span] - colX[c.col]
				innerW := max(cellW-c.bm.hExtra(), 0)
				if id := c.n.Attr["id"]; anchors && id != "" {
					l.emit(prim{kind: pTarget, x: cx, y: pos, w: pos, id: id})
				}
				l.emitBackground(c.n, c.st, cx, pos, cellW, h, c.bm, [4]float64{}, [4]float64{})
				cy := pos + c.bm.b[css.Top] + c.bm.p[css.Top] + (h-c.height)/2
				l.noUnits++
				l.cellFlow(c.n, c.st, cx+c.bm.b[css.Left]+c.bm.p[css.Left], cy, innerW)
				l.noUnits--
				l.drawBorders(c.n, c.st, c.bm, cx, pos, cellW, h, [4]float64{}, [4]float64{})
				if anchors && l.opt.Boxes != nil {
					l.emit(prim{kind: pBox, node: c.n, x: cx, y: pos, w: cellW, h: h,
						lw: c.bm.b[css.Left] + c.bm.b[css.Right], base: c.bm.b[css.Top] + c.bm.b[css.Bottom]})
				}
			}
			pos += heights[i]
		}
	}
	// Only the first thead is repeatable; preserve all groups in source order.
	headStart, headEnd := -1, -1
	for i, b := range blocks {
		if rows[b.start].head {
			headStart = i
			group := rows[b.start].group
			headEnd = i
			for headEnd < len(blocks) && rows[blocks[headEnd].start].group == group {
				headEnd++
			}
			break
		}
	}
	repeat := l.noUnits == 0 && !l.opt.Continuous && !l.opt.NoRepeatThead && headStart >= 0
	var sim pageSim
	if repeat {
		l.charge(len(l.units))
		for _, u := range l.units {
			sim.feed(u, l.avail())
		}
	}
	var headH float64
	if repeat {
		for _, b := range blocks[headStart:headEnd] {
			headH += b.height
		}
	}
	register := func(top, bottom float64) {
		if bottom > top {
			l.addUnit(top, bottom)
			if repeat {
				sim.feed(unit{top: top, bottom: bottom}, l.avail())
			}
		}
	}
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		if repeat && i == headStart {
			start := yy
			for ; i < headEnd; i++ {
				emitBlock(blocks[i], yy, true)
				if l.err != nil {
					return 0
				}
				yy += blocks[i].height
			}
			if i < len(blocks) {
				emitBlock(blocks[i], yy, true)
				if l.err != nil {
					return 0
				}
				yy += blocks[i].height
			}
			register(start, yy)
			continue
		}
		start := yy
		if repeat && i >= headEnd && sim.wouldBreak(unit{top: yy, bottom: yy + b.height}, l.avail()) && headH+b.height <= l.avail() {
			for _, hb := range blocks[headStart:headEnd] {
				emitBlock(hb, yy, false)
				yy += hb.height
			}
		}
		emitBlock(b, yy, true)
		yy += b.height
		register(start, yy)
		if l.err != nil {
			return 0
		}
	}
	if l.opt.Boxes != nil {
		// Rows span the table's content width and carry no border of
		// their own; a row group is the union of its rows.
		type span struct{ top, bottom float64 }
		groups := map[*dom.Node]*span{}
		var order []*dom.Node
		for i, r := range rows {
			if !rowSeen[i] {
				continue
			}
			if r.n != nil {
				l.emit(prim{kind: pBox, node: r.n, x: tx, y: rowY[i], w: contentW, h: heights[i]})
			}
			if r.gn == nil {
				continue
			}
			g := groups[r.gn]
			if g == nil {
				g = &span{top: rowY[i], bottom: rowY[i] + heights[i]}
				groups[r.gn] = g
				order = append(order, r.gn)
			}
			g.top = min(g.top, rowY[i])
			g.bottom = max(g.bottom, rowY[i]+heights[i])
		}
		for _, gn := range order {
			g := groups[gn]
			l.emit(prim{kind: pBox, node: gn, x: tx, y: g.top, w: contentW, h: g.bottom - g.top})
		}
	}
	bottom := yy + bm.p[css.Bottom] + bm.b[css.Bottom]
	if l.opt.Boxes != nil {
		l.emit(prim{kind: pBox, node: n, x: left, y: top, w: tableW, h: bottom - top,
			lw: bm.b[css.Left] + bm.b[css.Right], base: bm.b[css.Top] + bm.b[css.Bottom]})
	}
	rx, ry := boxRadii(l.vp, st, tableW, bottom-top)
	l.finishBackground(n, st, shadowSlots, colorSlot, imageSlot, left, top, tableW, bottom-top, bm, rx, ry)
	l.drawBorders(n, st, bm, left, top, tableW, bottom-top, rx, ry)
	// page-break-inside: avoid keeps the table whole when it fits on one
	// page. A taller table stays in row units so it can split.
	if !(st.PageBreakInsideAvoid && bottom-top <= l.avail() && l.mergeUnits(before, top, bottom)) {
		l.extendUnits(before, top, bottom)
	}
	l.finishBreakAfter(st, before)
	l.lastMB = bm.m[css.Bottom]
	return bottom + bm.m[css.Bottom]
}
