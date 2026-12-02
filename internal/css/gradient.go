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

// GradientStop is one color stop. When HasPos is false the position is
// filled in by layout, spacing unpositioned stops evenly.
type GradientStop struct {
	Color  Color
	Pos    Length
	HasPos bool
}

// Gradient is a parsed linear-gradient(). Angle is in degrees, 0 pointing up
// and increasing clockwise (90 is right, 180 is down). It is ignored when
// Corner is non-zero, where the direction depends on the box size.
type Gradient struct {
	Angle  float64
	Corner int
	Stops  []GradientStop
}

const gradientPrefix = "linear-gradient("

// isGradientToken reports whether t starts a linear-gradient() function.
func isGradientToken(t string) bool {
	t = strings.TrimSpace(t)
	return len(t) >= len(gradientPrefix) && strings.EqualFold(t[:len(gradientPrefix)], gradientPrefix)
}

// parseLinearGradient parses a whole linear-gradient(...) value. Any
// malformed part rejects the entire gradient.
func parseLinearGradient(v string) (*Gradient, bool) {
	v = strings.TrimSpace(v)
	if !isGradientToken(v) || v[len(v)-1] != ')' {
		return nil, false
	}
	args := splitTopLevel(v[len(gradientPrefix):len(v)-1], ',')
	g := &Gradient{Angle: 180}
	if first := strings.TrimSpace(args[0]); isDirection(first) {
		if !g.parseDirection(first) {
			return nil, false
		}
		args = args[1:]
	}
	if len(args) < 2 {
		return nil, false
	}
	for _, a := range args {
		st, ok := parseGradientStop(a)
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

// parseGradientStop parses `<color> [<position>]`. A second position
// (double-position stop) is rejected.
func parseGradientStop(s string) (GradientStop, bool) {
	ts := splitTokens(s)
	if len(ts) < 1 || len(ts) > 2 {
		return GradientStop{}, false
	}
	c, ok := ParseColor(ts[0])
	if !ok {
		return GradientStop{}, false
	}
	st := GradientStop{Color: c}
	if len(ts) == 2 {
		l, ok := ParseLength(ts[1])
		if !ok || (l.Unit == UnitNone && l.Value != 0) {
			return GradientStop{}, false
		}
		st.Pos, st.HasPos = l, true
	}
	return st, true
}
