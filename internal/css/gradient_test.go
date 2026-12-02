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
		"radial-gradient(red, blue)",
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
