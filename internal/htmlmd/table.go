package htmlmd

import (
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// renderTable renders a <table> as a GitHub-flavored Markdown table, or
// "" when the table has no cells. The header row is the first row of
// <thead>, or the first row overall when there is no <thead>. colspan is
// padded with empty cells; rowspan is ignored (the rows below get empty
// cells; the plan's simple rule does not track them).
func (c *converter) renderTable(t *dom.Node) string {
	var headRows, bodyRows [][]string
	var walk func(n *dom.Node, inHead bool)
	walk = func(n *dom.Node, inHead bool) {
		for _, ch := range n.Children {
			if c.excluded(ch) {
				continue
			}
			switch ch.Tag {
			case "thead":
				walk(ch, true)
			case "tbody", "tfoot":
				walk(ch, false)
			case "tr":
				row := c.tableRow(ch)
				if inHead {
					headRows = append(headRows, row)
				} else {
					bodyRows = append(bodyRows, row)
				}
			case "table":
				// A nested table is flattened into its cell's text by
				// the cell renderer, not expanded here.
			default:
				walk(ch, inHead)
			}
		}
	}
	walk(t, false)

	var header []string
	rows := bodyRows
	if len(headRows) > 0 {
		header = headRows[0]
		rows = append(headRows[1:], bodyRows...)
	} else if len(bodyRows) > 0 {
		header = bodyRows[0]
		rows = bodyRows[1:]
	}
	cols := len(header)
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return ""
	}
	pad := func(r []string) []string {
		for len(r) < cols {
			r = append(r, "")
		}
		return r
	}
	var b strings.Builder
	writeRow := func(r []string) {
		b.WriteString("| ")
		b.WriteString(strings.Join(pad(r), " | "))
		b.WriteString(" |\n")
	}
	writeRow(header)
	seps := make([]string, cols)
	for i := range seps {
		seps[i] = "---"
	}
	b.WriteString("| ")
	b.WriteString(strings.Join(seps, " | "))
	b.WriteString(" |\n")
	for _, r := range rows {
		writeRow(r)
	}
	return strings.TrimRight(b.String(), "\n")
}

// tableRow renders one <tr> as its cell texts, expanding colspan.
func (c *converter) tableRow(tr *dom.Node) []string {
	var cells []string
	for _, ch := range tr.Children {
		if ch.Tag != "th" && ch.Tag != "td" || c.excluded(ch) {
			continue
		}
		cells = append(cells, c.cellText(ch))
		span := 1
		if v, err := strconv.Atoi(strings.TrimSpace(ch.Attr["colspan"])); err == nil && v > 1 {
			span = v
		}
		if span > 1000 {
			span = 1000 // the HTML limit; an unchecked span would OOM
		}
		for i := 1; i < span; i++ {
			cells = append(cells, "")
		}
	}
	return cells
}

// cellText is the one-line text of a cell: blocks are flattened to
// spaces, nested tables become their text, and '|' is escaped.
func (c *converter) cellText(cell *dom.Node) string {
	var b strings.Builder
	var rec func(n *dom.Node)
	rec = func(n *dom.Node) {
		if n.IsText() {
			b.WriteString(escapeText(c.text(n)))
			return
		}
		if n.IsComment() || c.excluded(n) {
			return
		}
		if n.Tag == "br" {
			b.WriteByte(' ')
			return
		}
		if isBlockTag(n.Tag) {
			b.WriteByte(' ')
		}
		switch n.Tag {
		case "a", "strong", "b", "em", "i", "del", "s", "strike", "code", "kbd", "samp":
			b.WriteString(c.inline(n))
			return
		}
		if n.Tag == "img" {
			b.WriteString(c.image(n))
		} else {
			for _, ch := range n.Children {
				rec(ch)
			}
		}
		if isBlockTag(n.Tag) {
			b.WriteByte(' ')
		}
	}
	for _, ch := range cell.Children {
		rec(ch)
	}
	s := finalizeInline(strings.ReplaceAll(b.String(), brMark, " "))
	return strings.ReplaceAll(s, "|", "\\|")
}
