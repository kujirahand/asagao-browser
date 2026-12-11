package css

import "strings"

// Logical properties (CSS Logical Properties 1) and the flex-flow
// shorthand are mapped onto the physical longhands the engine knows.
// The engine lays out horizontal-tb, left-to-right text only, so the
// inline axis is horizontal (start = left, end = right) and the block
// axis vertical (start = top, end = bottom).

// logicalSide maps a logical side keyword to a physical side.
var logicalSide = map[string]string{
	"inline-start": "left", "inline-end": "right",
	"block-start": "top", "block-end": "bottom",
}

// logicalAxis maps a logical axis to its start and end physical sides.
var logicalAxis = map[string][2]string{
	"inline": {"left", "right"},
	"block":  {"top", "bottom"},
}

// logicalCorner maps logical corner radii to the physical ones.
var logicalCorner = map[string]string{
	"border-start-start-radius": "border-top-left-radius",
	"border-start-end-radius":   "border-top-right-radius",
	"border-end-start-radius":   "border-bottom-left-radius",
	"border-end-end-radius":     "border-bottom-right-radius",
}

// logicalSizes maps logical sizing properties to physical ones the
// engine supports.
var logicalSizes = map[string]string{
	"inline-size":                   "width",
	"block-size":                    "height",
	"min-inline-size":               "min-width",
	"max-inline-size":               "max-width",
	"min-block-size":                "min-height",
	"max-block-size":                "max-height",
	"contain-intrinsic-inline-size": "contain-intrinsic-width",
	"contain-intrinsic-block-size":  "contain-intrinsic-height",
}

// logicalProps returns the physical properties a logical property or
// flex-flow sets, without values; ok is false for other properties.
func logicalProps(prop string) ([]string, bool) {
	if p, ok := logicalSizes[prop]; ok {
		return []string{p}, true
	}
	if p, ok := logicalCorner[prop]; ok {
		return []string{p}, true
	}
	if prop == "flex-flow" {
		return []string{"flex-direction", "flex-wrap"}, true
	}
	group, rest, ok := splitLogical(prop)
	if !ok {
		return nil, false
	}
	var out []string
	for _, side := range rest.sides {
		name := group + "-" + side
		if group == "inset" {
			name = side
		}
		if rest.part != "" {
			name += "-" + rest.part
		}
		out = append(out, name)
	}
	return out, true
}

type logicalRest struct {
	sides []string // physical sides, in value order
	part  string   // "", "width", "style" or "color" for borders
}

// splitLogical parses margin-, padding-, inset- and border- logical
// properties such as padding-inline, margin-block-start, inset-inline
// and border-block-end-width.
func splitLogical(prop string) (group string, rest logicalRest, ok bool) {
	for _, g := range []string{"margin", "padding", "inset", "border"} {
		if !strings.HasPrefix(prop, g+"-") {
			continue
		}
		tail := prop[len(g)+1:]
		if g == "border" {
			for _, part := range []string{"width", "style", "color"} {
				if strings.HasSuffix(tail, "-"+part) {
					rest.part = part
					tail = strings.TrimSuffix(tail, "-"+part)
					break
				}
			}
		}
		if s, ok := logicalSide[tail]; ok {
			rest.sides = []string{s}
			return g, rest, true
		}
		if a, ok := logicalAxis[tail]; ok {
			rest.sides = a[:]
			return g, rest, true
		}
		return "", logicalRest{}, false
	}
	return "", logicalRest{}, false
}

// expandLogical turns a logical declaration into physical ones. ok is
// false when prop is not a logical property (or flex-flow).
func expandLogical(prop, val string) (out [][2]string, ok bool) {
	if p, ok := logicalSizes[prop]; ok {
		return [][2]string{{p, val}}, true
	}
	if p, ok := logicalCorner[prop]; ok {
		return [][2]string{{p, val}}, true
	}
	if prop == "flex-flow" {
		// flex-flow is a shorthand: an omitted component resets to its
		// initial value (flex-direction: row, flex-wrap: nowrap).
		toks := strings.Fields(strings.ToLower(val))
		if len(toks) == 0 {
			return nil, true // empty value: the declaration is invalid
		}
		dir, wrap := "row", "nowrap"
		for _, tok := range toks {
			switch tok {
			case "row", "row-reverse", "column", "column-reverse":
				dir = tok
			case "nowrap", "wrap", "wrap-reverse":
				wrap = tok
			default:
				return nil, true // invalid: the whole declaration is ignored
			}
		}
		return [][2]string{{"flex-direction", dir}, {"flex-wrap", wrap}}, true
	}
	group, rest, ok := splitLogical(prop)
	if !ok {
		return nil, false
	}
	names, _ := logicalProps(prop)
	if len(names) == 1 {
		return [][2]string{{names[0], val}}, true
	}
	// A two-sided axis property: one value sets both sides, two set
	// start and end. The border-block / border-inline shorthands take
	// one border value for both sides.
	if group == "border" && rest.part == "" {
		return [][2]string{{names[0], val}, {names[1], val}}, true
	}
	toks := splitTokens(strings.TrimSpace(val))
	switch len(toks) {
	case 1:
		return [][2]string{{names[0], toks[0]}, {names[1], toks[0]}}, true
	case 2:
		return [][2]string{{names[0], toks[0]}, {names[1], toks[1]}}, true
	}
	return nil, true
}
