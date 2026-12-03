package css

import (
	"math"
	"testing"
)

func TestParseLinearGradient(t *testing.T) {
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	tests := []struct {
		in     string
		angle  float64
		corner int
		stops  int
	}{
		{"linear-gradient(red, blue)", 180, 0, 2},
		{"linear-gradient(to right, red, blue)", 90, 0, 2},
		{"linear-gradient(to top, red, blue)", 0, 0, 2},
		{"linear-gradient(to left, red, blue)", 270, 0, 2},
		{"linear-gradient(45deg, red, blue)", 45, 0, 2},
		{"linear-gradient(0.25turn, red, blue)", 90, 0, 2},
		{"linear-gradient(100grad, red, blue)", 90, 0, 2},
		{"linear-gradient(3.14159265358979rad, red, blue)", 180, 0, 2},
		{"linear-gradient(0, red, blue)", 0, 0, 2},
		{"linear-gradient(to top right, red, blue)", 180, GradCornerTop | GradCornerRight, 2},
		{"linear-gradient(to left bottom, red, blue)", 180, GradCornerLeft | GradCornerBottom, 2},
		{"LINEAR-GRADIENT(To Right, RED, Blue)", 90, 0, 2},
		{"linear-gradient(rgb(255, 0, 0), rgba(0, 0, 255, 0.5) 80%, #00ff00 20px)", 180, 0, 3},
		{"linear-gradient(90deg, red 10%, yellow, blue 2em)", 90, 0, 3},
	}
	for _, tt := range tests {
		g, ok := parseLinearGradient(tt.in)
		if !ok {
			t.Errorf("%q: rejected", tt.in)
			continue
		}
		if tt.corner == 0 && !near(g.Angle, tt.angle) || g.Corner != tt.corner || len(g.Stops) != tt.stops {
			t.Errorf("%q = angle %v corner %d stops %d, want %v %d %d", tt.in, g.Angle, g.Corner, len(g.Stops), tt.angle, tt.corner, tt.stops)
		}
	}

	g, _ := parseLinearGradient("linear-gradient(rgb(255, 0, 0), rgba(0, 0, 255, 0.5) 80%, #00ff00 20px)")
	if g.Stops[0].Color.R != 1 || g.Stops[0].HasPos {
		t.Errorf("stop 0 = %+v", g.Stops[0])
	}
	if g.Stops[1].Color.Alpha() != 0.5 || !g.Stops[1].HasPos || g.Stops[1].Pos != (Length{Value: 80, Unit: UnitPercent}) {
		t.Errorf("stop 1 = %+v", g.Stops[1])
	}
	if !g.Stops[2].HasPos || g.Stops[2].Pos != (Length{Value: 20, Unit: UnitPX}) {
		t.Errorf("stop 2 = %+v", g.Stops[2])
	}
}

func TestParseLinearGradientInvalid(t *testing.T) {
	for _, in := range []string{
		"linear-gradient(red)",
		"linear-gradient(to right, red)",
		"linear-gradient(to right)",
		"linear-gradient()",
		"radial-gradient(red, blue)", // other kinds go through parseGradient
		"repeating-linear-gradient(red, blue)",
		"conic-gradient(red, blue)",
		"gradient(red, blue)",
		"linear-gradient(red 10% 20%, blue)",
		"linear-gradient(red, blue 10% 20%)",
		"linear-gradient(red, notacolor)",
		"linear-gradient(red, 50%, blue)",
		"linear-gradient(red,, blue)",
		"linear-gradient(to middle, red, blue)",
		"linear-gradient(to top bottom, red, blue)",
		"linear-gradient(to top top, red, blue)",
		"linear-gradient(to, red, blue)",
		"linear-gradient(45, red, blue)",
		"linear-gradient(deg, red, blue)",
		"linear-gradient(red 5, blue)",
		"linear-gradient(red, blue",
		"url(a.png)",
	} {
		if g, ok := parseLinearGradient(in); ok {
			t.Errorf("%q accepted: %+v", in, g)
		}
	}
}

func TestParseRadialGradient(t *testing.T) {
	g, ok := parseGradient("radial-gradient(red, blue)")
	if !ok || g.Kind != GradRadial || g.Circle || g.HasSize || g.Extent != RadialFarthestCorner || len(g.Stops) != 2 {
		t.Fatalf("default radial = %+v, %v", g, ok)
	}
	if g.PosX != (Length{Value: 50, Unit: UnitPercent}) || g.PosY != (Length{Value: 50, Unit: UnitPercent}) {
		t.Errorf("default center = %+v %+v, want 50%% 50%%", g.PosX, g.PosY)
	}
	g, ok = parseGradient("radial-gradient(circle closest-side at 25% 75%, red, blue)")
	if !ok || !g.Circle || g.Extent != RadialClosestSide ||
		g.PosX != (Length{Value: 25, Unit: UnitPercent}) || g.PosY != (Length{Value: 75, Unit: UnitPercent}) {
		t.Errorf("circle closest-side at = %+v, %v", g, ok)
	}
	g, ok = parseGradient("radial-gradient(40px 20px at left top, red, blue)")
	if !ok || g.Circle || !g.HasSize || g.SizeX != (Length{Value: 40, Unit: UnitPX}) || g.SizeY != (Length{Value: 20, Unit: UnitPX}) ||
		g.PosX.Value != 0 || g.PosY.Value != 0 {
		t.Errorf("ellipse sized = %+v, %v", g, ok)
	}
	g, ok = parseGradient("radial-gradient(30px, red, blue)")
	if !ok || !g.Circle || !g.HasSize || g.SizeX != (Length{Value: 30, Unit: UnitPX}) {
		t.Errorf("circle radius = %+v, %v", g, ok)
	}
	g, ok = parseGradient("repeating-radial-gradient(circle, red 10px, blue 20px)")
	if !ok || !g.Repeating || g.Kind != GradRadial {
		t.Errorf("repeating radial = %+v, %v", g, ok)
	}
	for _, bad := range []string{
		"radial-gradient(circle 10px 20px, red, blue)",
		"radial-gradient(ellipse 10px, red, blue)",
		"radial-gradient(circle 50%, red, blue)",
		"radial-gradient(closest-side 10px, red, blue)",
		"radial-gradient(at, red, blue)",
		"radial-gradient(red)",
	} {
		if g, ok := parseGradient(bad); ok {
			t.Errorf("%q accepted: %+v", bad, g)
		}
	}
}

func TestParseConicGradient(t *testing.T) {
	g, ok := parseGradient("conic-gradient(from 90deg at 25% 75%, red 0deg, blue 180deg, green)")
	if !ok || g.Kind != GradConic || !near(g.From, 90) || len(g.Stops) != 3 ||
		g.PosX != (Length{Value: 25, Unit: UnitPercent}) || g.PosY != (Length{Value: 75, Unit: UnitPercent}) {
		t.Fatalf("conic = %+v, %v", g, ok)
	}
	// Stop angles become percentages of the turn.
	if st := g.Stops[1]; !st.HasPos || st.Pos.Unit != UnitPercent || !near(st.Pos.Value, 50) {
		t.Errorf("180deg stop = %+v, want 50%%", st)
	}
	g, ok = parseGradient("repeating-conic-gradient(red 0turn, blue 0.25turn)")
	if !ok || !g.Repeating || !near(g.Stops[1].Pos.Value, 25) {
		t.Errorf("repeating conic = %+v, %v", g, ok)
	}
	if _, ok := parseGradient("conic-gradient(red 10px, blue)"); ok {
		t.Error("conic stop with a length accepted")
	}
	s := gradDivStyle(t, "background: conic-gradient(red, blue)")
	if s.BackgroundGradient == nil || s.BackgroundGradient.Kind != GradConic {
		t.Errorf("background shorthand conic = %+v", s.BackgroundGradient)
	}
	s = gradDivStyle(t, "background-image: radial-gradient(circle, red, blue)")
	if s.BackgroundGradient == nil || s.BackgroundGradient.Kind != GradRadial || !s.BackgroundGradient.Circle {
		t.Errorf("background-image radial = %+v", s.BackgroundGradient)
	}
	g, ok = parseGradient("repeating-linear-gradient(45deg, red 0, blue 10px)")
	if !ok || g.Kind != GradLinear || !g.Repeating || !near(g.Angle, 45) {
		t.Errorf("repeating linear = %+v, %v", g, ok)
	}
}

func gradDivStyle(t *testing.T, style string) *Style {
	t.Helper()
	doc, styles := compute(t, `<body><div style="`+style+`">x</div></body>`)
	return styles.Style(find(doc.Body, "div"))
}

func TestBackgroundGradientProperty(t *testing.T) {
	s := gradDivStyle(t, "background-image: linear-gradient(to right, red, blue)")
	if s.BackgroundGradient == nil || s.BackgroundGradient.Angle != 90 || s.BackgroundImage != "" {
		t.Errorf("background-image: gradient = %+v, image = %q", s.BackgroundGradient, s.BackgroundImage)
	}
	// An invalid gradient leaves the value unchanged.
	s = gradDivStyle(t, "background-image: linear-gradient(red); background-color: red")
	if s.BackgroundGradient != nil {
		t.Errorf("invalid gradient applied: %+v", s.BackgroundGradient)
	}
}

func TestBackgroundGradientShorthand(t *testing.T) {
	s := gradDivStyle(t, "background: linear-gradient(45deg, rgb(255, 0, 0) 0%, blue 100%) no-repeat")
	if s.BackgroundGradient == nil || s.BackgroundGradient.Angle != 45 || len(s.BackgroundGradient.Stops) != 2 {
		t.Fatalf("shorthand gradient = %+v", s.BackgroundGradient)
	}
	if s.BackgroundImage != "" || s.BackgroundColor != nil {
		t.Errorf("image = %q, color = %v", s.BackgroundImage, s.BackgroundColor)
	}
	// The color alongside a gradient is still read.
	s = gradDivStyle(t, "background: green linear-gradient(red, blue)")
	if s.BackgroundGradient == nil || s.BackgroundColor == nil || s.BackgroundColor.G == 0 {
		t.Errorf("color + gradient: %+v %v", s.BackgroundGradient, s.BackgroundColor)
	}
	// Only the first layer is used.
	s = gradDivStyle(t, "background: linear-gradient(red, blue), url(a.png)")
	if s.BackgroundGradient == nil || s.BackgroundImage != "" {
		t.Errorf("layers: gradient %+v image %q", s.BackgroundGradient, s.BackgroundImage)
	}
	// An invalid gradient drops the whole shorthand, keeping earlier longhands.
	s = gradDivStyle(t, "background-color: green; background: linear-gradient(red) blue")
	if s.BackgroundGradient != nil || s.BackgroundColor == nil || s.BackgroundColor.G == 0 {
		t.Errorf("invalid shorthand: %+v %v", s.BackgroundGradient, s.BackgroundColor)
	}
	// The shorthand resets the gradient.
	s = gradDivStyle(t, "background-image: linear-gradient(red, blue); background: red")
	if s.BackgroundGradient != nil {
		t.Errorf("shorthand did not reset the gradient: %+v", s.BackgroundGradient)
	}
}

func TestBackgroundGradientURLExclusive(t *testing.T) {
	s := gradDivStyle(t, "background-image: linear-gradient(red, blue); background-image: url(a.png)")
	if s.BackgroundGradient != nil || s.BackgroundImage != "a.png" {
		t.Errorf("url after gradient: %+v %q", s.BackgroundGradient, s.BackgroundImage)
	}
	s = gradDivStyle(t, "background-image: url(a.png); background-image: linear-gradient(red, blue)")
	if s.BackgroundGradient == nil || s.BackgroundImage != "" {
		t.Errorf("gradient after url: %+v %q", s.BackgroundGradient, s.BackgroundImage)
	}
	s = gradDivStyle(t, "background-image: linear-gradient(red, blue); background-image: none")
	if s.BackgroundGradient != nil || s.BackgroundImage != "" {
		t.Errorf("none: %+v %q", s.BackgroundGradient, s.BackgroundImage)
	}
	// url() and a gradient in one shorthand layer are not valid together.
	s = gradDivStyle(t, "background: url(a.png) linear-gradient(red, blue)")
	if s.BackgroundGradient != nil || s.BackgroundImage != "" {
		t.Errorf("url + gradient shorthand applied: %+v %q", s.BackgroundGradient, s.BackgroundImage)
	}
}
