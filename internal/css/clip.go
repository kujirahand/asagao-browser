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
