package css

import "strings"

// BoxShadow is one shadow of a box-shadow list. Color is nil for
// currentColor. The lengths are unresolved; layout resolves them
// against the element's font size and the viewport.
type BoxShadow struct {
	Inset              bool
	X, Y, Blur, Spread Length
	Color              *Color
}

// parseBoxShadow parses a box-shadow value. The second result is
// false for an invalid value, in which case the declaration is
// dropped and any earlier value stands. "none" parses to a nil list.
func parseBoxShadow(val string) ([]BoxShadow, bool) {
	if strings.EqualFold(strings.TrimSpace(val), "none") {
		return nil, true
	}
	parts := splitTop(val, ',')
	out := make([]BoxShadow, 0, len(parts))
	for _, part := range parts {
		sh, ok := parseOneShadow(part)
		if !ok {
			return nil, false
		}
		out = append(out, sh)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func parseOneShadow(part string) (BoxShadow, bool) {
	var sh BoxShadow
	var lens []Length
	colorSeen, insetSeen := false, false
	for _, tok := range splitTokens(strings.TrimSpace(part)) {
		lt := strings.ToLower(tok)
		switch {
		case lt == "inset":
			if insetSeen {
				return sh, false
			}
			insetSeen = true
			sh.Inset = true
		case lt == "currentcolor":
			if colorSeen {
				return sh, false
			}
			colorSeen = true
		default:
			if l, ok := ParseLength(tok); ok {
				lens = append(lens, l)
				continue
			}
			if c, ok := ParseColor(tok); ok {
				if colorSeen {
					return sh, false
				}
				colorSeen = true
				cc := c
				sh.Color = &cc
				continue
			}
			return sh, false
		}
	}
	if len(lens) < 2 || len(lens) > 4 {
		return sh, false
	}
	sh.X, sh.Y = lens[0], lens[1]
	if len(lens) >= 3 {
		sh.Blur = lens[2]
		// A negative blur radius is invalid (unless hidden in a
		// calc(), whose sign cannot be known here).
		if sh.Blur.Calc == nil && sh.Blur.Value < 0 {
			return sh, false
		}
	}
	if len(lens) == 4 {
		sh.Spread = lens[3]
	}
	return sh, true
}
