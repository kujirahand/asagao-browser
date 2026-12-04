package css

import "strings"

// GridColumns describes a single column or auto-repeated equal columns.
type GridColumns struct {
	Repeat string // auto-fill or auto-fit, empty for a single column
	Min    Length
}

func parseGridColumns(v string) (GridColumns, bool) {
	v = strings.TrimSpace(v)
	if v == "none" || v == "1fr" {
		return GridColumns{}, true
	}
	if !strings.HasPrefix(v, "repeat(") || !strings.HasSuffix(v, ")") {
		return GridColumns{}, false
	}
	mode, track, ok := strings.Cut(v[len("repeat("):len(v)-1], ",")
	mode, track = strings.TrimSpace(mode), strings.TrimSpace(track)
	if !ok || (mode != "auto-fill" && mode != "auto-fit") ||
		!strings.HasPrefix(track, "minmax(") || !strings.HasSuffix(track, ")") {
		return GridColumns{}, false
	}
	minimum, fraction, ok := strings.Cut(track[len("minmax("):len(track)-1], ",")
	if !ok || strings.TrimSpace(fraction) != "1fr" {
		return GridColumns{}, false
	}
	length, ok := ParseLength(strings.TrimSpace(minimum))
	if !ok || length.Value < 0 || (length.Unit == UnitNone && length.Value != 0) ||
		length.Unit == UnitCalc || length.Unit == UnitMath {
		return GridColumns{}, false
	}
	return GridColumns{Repeat: mode, Min: length}, true
}
