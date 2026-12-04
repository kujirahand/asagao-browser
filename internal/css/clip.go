package css

import "strings"

// isEmptyClipRect recognizes the empty legacy clip rectangles used to
// visually hide text while keeping it in the document.
func isEmptyClipRect(value string) bool {
	if !strings.HasPrefix(value, "rect(") || !strings.HasSuffix(value, ")") {
		return false
	}
	args := value[len("rect(") : len(value)-1]
	parts := strings.Split(args, ",")
	if len(parts) == 1 {
		parts = strings.Fields(args)
	}
	if len(parts) != 4 {
		return false
	}
	var edges [4]Length
	for i, part := range parts {
		length, ok := ParseLength(part)
		if !ok || length.HasPercent() || length.Unit == UnitCalc || length.Unit == UnitMath ||
			(length.Unit == UnitNone && length.Value != 0) {
			return false
		}
		if length.Value == 0 {
			length = Length{}
		}
		edges[i] = length
	}
	return edges[Top] == edges[Bottom] || edges[Right] == edges[Left]
}

// isEmptyClipPath recognizes clip-path basic shapes that enclose no
// area, the modern way to visually hide text while keeping it in the
// document: rect() with equal opposite edges (rect(0 0 0 0)), inset()
// whose opposite insets add up to 100% or more (inset(50%)), and a
// zero-radius circle() or ellipse().
func isEmptyClipPath(value string) bool {
	value = strings.TrimSpace(value)
	open := strings.IndexByte(value, '(')
	if open < 0 || !strings.HasSuffix(value, ")") {
		return false
	}
	name, args := value[:open], strings.TrimSpace(value[open+1:len(value)-1])
	if i := strings.Index(args, " round "); i >= 0 {
		args = args[:i]
	}
	switch name {
	case "rect":
		return isEmptyClipRect("rect(" + args + ")")
	case "inset":
		parts := strings.Fields(args)
		if len(parts) == 0 || len(parts) > 4 {
			return false
		}
		var pct [4]float64
		for i, part := range parts {
			l, ok := ParseLength(part)
			switch {
			case !ok:
				return false
			case l.Unit == UnitPercent:
				pct[i] = l.Value
			case l.Value == 0 && (l.Unit == UnitNone || l.Unit == UnitPX || l.Unit == UnitPT):
				pct[i] = 0
			default:
				return false // a length inset depends on the box size
			}
		}
		// Expand 1–4 values like margin: top, right, bottom, left.
		switch len(parts) {
		case 1:
			pct[1], pct[2], pct[3] = pct[0], pct[0], pct[0]
		case 2:
			pct[2], pct[3] = pct[0], pct[1]
		case 3:
			pct[3] = pct[1]
		}
		return pct[0]+pct[2] >= 100 || pct[1]+pct[3] >= 100
	case "circle", "ellipse":
		fields := strings.Fields(args)
		if at := indexOf(fields, "at"); at >= 0 {
			fields = fields[:at]
		}
		if len(fields) == 0 {
			return false
		}
		for _, f := range fields {
			l, ok := ParseLength(f)
			if ok && l.Value == 0 && l.Unit != UnitCalc && l.Unit != UnitMath {
				return true
			}
		}
	}
	return false
}

func indexOf(xs []string, s string) int {
	for i, x := range xs {
		if x == s {
			return i
		}
	}
	return -1
}
