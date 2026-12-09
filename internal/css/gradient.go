package css

import (
	"math"
	"strconv"
	"strings"
)

// Corner bits for Gradient.Corner, set by `to top right` style directions.
// Corner is zero when the direction is an angle (a single side keyword such
// as `to right` is stored as its angle instead).
const (
	GradCornerTop    = 1
	GradCornerRight  = 2
	GradCornerBottom = 4
	GradCornerLeft   = 8
)

// Gradient kinds for Gradient.Kind.
const (
	GradLinear = iota
	GradRadial
	GradConic
)

// Radial gradient size keywords for Gradient.Extent. The zero value is the
// CSS default, farthest-corner.
const (
	RadialFarthestCorner = iota
	RadialClosestSide
	RadialFarthestSide
	RadialClosestCorner
)

// GradientStop is one color stop. When HasPos is false the position is
// filled in by layout, spacing unpositioned stops evenly. In a conic
// gradient the position is a percentage of the full turn (angles are
// converted when parsed).
type GradientStop struct {
	Color  Color
	Pos    Length
	HasPos bool
}

// Gradient is a parsed linear-gradient(), radial-gradient() or
// conic-gradient(), or the repeating- variant of the first two (and of
// conic). Angle is in degrees, 0 pointing up and increasing clockwise (90
// is right, 180 is down). It is ignored when Corner is non-zero, where the
// direction depends on the box size.
type Gradient struct {
	Kind      int
	Repeating bool
	Angle     float64
	Corner    int
	Stops     []GradientStop

	// Radial: Circle selects a circle instead of an ellipse. The size is
	// SizeX (and SizeY for an ellipse) when HasSize, else the Extent
	// keyword.
	Circle       bool
	Extent       int
	HasSize      bool
	SizeX, SizeY Length
	PosX, PosY   Length  // center of a radial or conic gradient; default 50% 50%
	From         float64 // conic start angle in degrees, clockwise from the top
}

const gradientPrefix = "linear-gradient("

var gradientPrefixes = [...]struct {
	prefix    string
	kind      int
	repeating bool
}{
	{"linear-gradient(", GradLinear, false},
	{"repeating-linear-gradient(", GradLinear, true},
	{"radial-gradient(", GradRadial, false},
	{"repeating-radial-gradient(", GradRadial, true},
	{"conic-gradient(", GradConic, false},
	{"repeating-conic-gradient(", GradConic, true},
}

// gradientKind identifies the gradient function t starts with.
func gradientKind(t string) (prefixLen, kind int, repeating, ok bool) {
	lt := strings.ToLower(strings.TrimSpace(t))
	for _, p := range gradientPrefixes {
		if strings.HasPrefix(lt, p.prefix) {
			return len(p.prefix), p.kind, p.repeating, true
		}
	}
	return 0, 0, false, false
}

// isGradientToken reports whether t starts a gradient function.
func isGradientToken(t string) bool {
	_, _, _, ok := gradientKind(t)
	return ok
}

// parseLinearGradient parses a whole linear-gradient(...) value (not the
// repeating or the other kinds; see parseGradient). Any malformed part
// rejects the entire gradient.
func parseLinearGradient(v string) (*Gradient, bool) {
	g, ok := parseGradient(v)
	if !ok || g.Kind != GradLinear || g.Repeating {
		return nil, false
	}
	return g, true
}

// parseGradient parses a whole gradient function value of any kind. Any
// malformed part rejects the entire gradient.
func parseGradient(v string) (*Gradient, bool) {
	v = strings.TrimSpace(v)
	n, kind, repeating, ok := gradientKind(v)
	if !ok || v[len(v)-1] != ')' {
		return nil, false
	}
	args := splitTopLevel(v[n:len(v)-1], ',')
	g := &Gradient{
		Kind: kind, Repeating: repeating, Angle: 180,
		PosX: Length{Value: 50, Unit: UnitPercent}, PosY: Length{Value: 50, Unit: UnitPercent},
	}
	first := strings.TrimSpace(args[0])
	switch kind {
	case GradLinear:
		if isDirection(first) {
			if !g.parseDirection(first) {
				return nil, false
			}
			args = args[1:]
		}
	case GradRadial:
		if isRadialConfig(first) {
			if !g.parseRadialConfig(first) {
				return nil, false
			}
			args = args[1:]
		}
	case GradConic:
		if isConicConfig(first) {
			if !g.parseConicConfig(first) {
				return nil, false
			}
			args = args[1:]
		}
	}
	if len(args) < 2 {
		return nil, false
	}
	for _, a := range args {
		st, ok := parseGradientStopKind(a, kind == GradConic)
		if !ok {
			return nil, false
		}
		g.Stops = append(g.Stops, st)
	}
	return g, true
}

// isDirection reports whether the first argument is meant as a direction
// (a `to ...` form or an angle) rather than a color stop.
func isDirection(s string) bool {
	ls := strings.ToLower(s)
	if f := strings.Fields(ls); len(f) > 0 && f[0] == "to" {
		return true
	}
	_, ok := parseAngle(ls)
	return ok
}

func (g *Gradient) parseDirection(s string) bool {
	ls := strings.ToLower(s)
	if a, ok := parseAngle(ls); ok {
		g.Angle = a
		return true
	}
	words := strings.Fields(ls)[1:] // drop "to"
	if len(words) < 1 || len(words) > 2 {
		return false
	}
	var corner int
	for _, w := range words {
		switch w {
		case "top":
			corner |= GradCornerTop
		case "right":
			corner |= GradCornerRight
		case "bottom":
			corner |= GradCornerBottom
		case "left":
			corner |= GradCornerLeft
		default:
			return false
		}
	}
	// Two keywords must name one vertical and one horizontal side.
	if len(words) == 2 {
		vert := corner&(GradCornerTop|GradCornerBottom) != 0
		horiz := corner&(GradCornerLeft|GradCornerRight) != 0
		if !vert || !horiz || words[0] == words[1] {
			return false
		}
	}
	switch corner {
	case GradCornerTop:
		g.Angle = 0
	case GradCornerRight:
		g.Angle = 90
	case GradCornerBottom:
		g.Angle = 180
	case GradCornerLeft:
		g.Angle = 270
	default:
		g.Corner = corner
	}
	return true
}

// radialKeyword reports whether t is a radial shape or size keyword.
func radialKeyword(t string) bool {
	switch t {
	case "circle", "ellipse", "closest-side", "farthest-side", "closest-corner", "farthest-corner", "at":
		return true
	}
	return false
}

// isRadialConfig reports whether the first argument of radial-gradient()
// is the shape/size/position part rather than a color stop. A stop starts
// with a color, never with a keyword or a length.
func isRadialConfig(s string) bool {
	ts := splitTokens(strings.ToLower(s))
	if len(ts) == 0 {
		return false
	}
	if radialKeyword(ts[0]) {
		return true
	}
	_, ok := ParseLength(ts[0])
	return ok
}

// parseRadialConfig parses `[circle | ellipse] [<size>] [at <position>]`.
func (g *Gradient) parseRadialConfig(s string) bool {
	toks := splitTokens(strings.ToLower(s))
	pre, post := toks, []string(nil)
	hasAt := false
	for i, t := range toks {
		if t == "at" {
			pre, post, hasAt = toks[:i], toks[i+1:], true
			break
		}
	}
	shape := ""
	hasExtent := false
	var lens []Length
	for _, t := range pre {
		switch t {
		case "circle", "ellipse":
			if shape != "" {
				return false
			}
			shape = t
		case "closest-side":
			g.Extent, hasExtent = RadialClosestSide, true
		case "farthest-side":
			g.Extent, hasExtent = RadialFarthestSide, true
		case "closest-corner":
			g.Extent, hasExtent = RadialClosestCorner, true
		case "farthest-corner":
			g.Extent, hasExtent = RadialFarthestCorner, true
		default:
			l, ok := ParseLength(t)
			if !ok || l.DefinitelyNegative() {
				return false
			}
			lens = append(lens, l)
		}
	}
	switch {
	case len(lens) > 2 || (len(lens) > 0 && hasExtent):
		return false
	case len(lens) == 1:
		// A single length is a circle radius; it cannot be a percentage.
		if shape == "ellipse" || lens[0].HasPercent() {
			return false
		}
		g.Circle, g.HasSize, g.SizeX = true, true, lens[0]
	case len(lens) == 2:
		if shape == "circle" {
			return false
		}
		g.HasSize, g.SizeX, g.SizeY = true, lens[0], lens[1]
	default:
		g.Circle = shape == "circle"
	}
	if hasAt {
		return g.parseGradientPosition(post)
	}
	return true
}

// parseGradientPosition reads the one or two position tokens after `at`.
func (g *Gradient) parseGradientPosition(toks []string) bool {
	if len(toks) == 0 || len(toks) > 2 {
		return false
	}
	tmp := &Style{}
	if !tmp.setBackgroundPosition(strings.Join(toks, " ")) {
		return false
	}
	g.PosX, g.PosY = tmp.BackgroundPosX, tmp.BackgroundPosY
	return true
}

// isConicConfig reports whether the first argument of conic-gradient() is
// the `from <angle> at <position>` part.
func isConicConfig(s string) bool {
	ts := splitTokens(strings.ToLower(s))
	return len(ts) > 0 && (ts[0] == "from" || ts[0] == "at")
}

// parseConicConfig parses `[from <angle>] [at <position>]`.
func (g *Gradient) parseConicConfig(s string) bool {
	toks := splitTokens(strings.ToLower(s))
	if len(toks) > 0 && toks[0] == "from" {
		if len(toks) < 2 {
			return false
		}
		a, ok := parseAngle(toks[1])
		if !ok {
			return false
		}
		g.From = a
		toks = toks[2:]
	}
	if len(toks) == 0 {
		return true
	}
	if toks[0] != "at" {
		return false
	}
	return g.parseGradientPosition(toks[1:])
}

// parseAngle parses <number>deg|grad|rad|turn (lower-cased) into degrees. A
// bare 0 is accepted.
func parseAngle(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "0" {
		return 0, true
	}
	units := []struct {
		suffix string
		scale  float64
	}{{"deg", 1}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"turn", 360}}
	for _, u := range units {
		if !strings.HasSuffix(s, u.suffix) {
			continue
		}
		num := strings.TrimSuffix(s, u.suffix)
		if num == "" || !isDigit(num[len(num)-1]) && num[len(num)-1] != '.' {
			return 0, false
		}
		f, err := strconv.ParseFloat(num, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f * u.scale, true
	}
	return 0, false
}

// parseGradientStop parses `<color> [<position>]` of a linear or radial
// gradient. A second position (double-position stop) is rejected.
func parseGradientStop(s string) (GradientStop, bool) {
	return parseGradientStopKind(s, false)
}

// parseGradientStopKind is parseGradientStop; with conic set the position
// is an angle or a percentage, stored as a percentage of the turn.
func parseGradientStopKind(s string, conic bool) (GradientStop, bool) {
	ts := splitTokens(s)
	if len(ts) < 1 || len(ts) > 2 {
		return GradientStop{}, false
	}
	// The transparent keyword stays rejected as a stop color: stops are
	// interpolated non-premultiplied, so it would fade through black.
	if strings.EqualFold(ts[0], "transparent") {
		return GradientStop{}, false
	}
	c, ok := ParseColor(ts[0])
	if !ok {
		return GradientStop{}, false
	}
	st := GradientStop{Color: c}
	if len(ts) == 2 {
		if conic {
			if a, ok := parseAngle(strings.ToLower(ts[1])); ok {
				st.Pos, st.HasPos = Length{Value: a / 3.6, Unit: UnitPercent}, true
				return st, true
			}
			l, ok := ParseLength(ts[1])
			if !ok || l.Unit != UnitPercent {
				return GradientStop{}, false
			}
			st.Pos, st.HasPos = l, true
			return st, true
		}
		l, ok := ParseLength(ts[1])
		if !ok || (l.Unit == UnitNone && l.Value != 0) {
			return GradientStop{}, false
		}
		st.Pos, st.HasPos = l, true
	}
	return st, true
}
