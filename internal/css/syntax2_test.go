package css

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// Tests for the CSS syntax batch: color functions, new units and length
// functions, !important and CSS-wide keywords, :is/:where/:has/nth-child of,
// @supports/@layer/@import/@container/@scope/@property/@font-face,
// attr()/env() and pseudo-element rules.

func colorNear(c Color, r, g, b, a, tol float64) bool {
	return math.Abs(c.R-r) <= tol && math.Abs(c.G-g) <= tol && math.Abs(c.B-b) <= tol && math.Abs(c.Alpha()-a) <= tol
}

func checkColor(t *testing.T, in string, r, g, b, a, tol float64) {
	t.Helper()
	c, ok := ParseColor(in)
	if !ok {
		t.Errorf("ParseColor(%q) failed", in)
		return
	}
	if !colorNear(c, r, g, b, a, tol) {
		t.Errorf("ParseColor(%q) = (%.4f, %.4f, %.4f, %.4f), want (%.4f, %.4f, %.4f, %.4f)", in, c.R, c.G, c.B, c.Alpha(), r, g, b, a)
	}
}

func TestSyntax2NamedColors(t *testing.T) {
	checkColor(t, "rebeccapurple", 0x66/255.0, 0x33/255.0, 0x99/255.0, 1, 1e-9)
	checkColor(t, "AliceBlue", 0xf0/255.0, 0xf8/255.0, 0xff/255.0, 1, 1e-9)
	checkColor(t, "yellowgreen", 0x9a/255.0, 0xcd/255.0, 0x32/255.0, 1, 1e-9)
	checkColor(t, "lightgoldenrodyellow", 0xfa/255.0, 0xfa/255.0, 0xd2/255.0, 1, 1e-9)
	checkColor(t, "darkslategrey", 0x2f/255.0, 0x4f/255.0, 0x4f/255.0, 1, 1e-9)
	if len(namedColors) != 148 {
		t.Errorf("%d named colors, want the 148 CSS keywords", len(namedColors))
	}
	for _, bad := range []string{"notacolor", "transparentish", "gray1"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestSyntax2HSLAndHWB(t *testing.T) {
	checkColor(t, "hsl(120, 100%, 50%)", 0, 1, 0, 1, 1e-9)
	checkColor(t, "hsl(0 100% 50% / 0.5)", 1, 0, 0, 0.5, 1e-9)
	checkColor(t, "hsla(240, 100%, 50%, 1)", 0, 0, 1, 1, 1e-9)
	checkColor(t, "hsl(180deg 100% 25%)", 0, 0.5, 0.5, 1, 1e-9)
	checkColor(t, "hsl(0.5turn 100% 50%)", 0, 1, 1, 1, 1e-9)
	checkColor(t, "hsl(-120 100% 50%)", 0, 0, 1, 1, 1e-9)
	checkColor(t, "hsl(0, 0%, 100%)", 1, 1, 1, 1, 1e-9)
	checkColor(t, "hwb(0 0% 0%)", 1, 0, 0, 1, 1e-9)
	checkColor(t, "hwb(0 100% 0%)", 1, 1, 1, 1, 1e-9)
	checkColor(t, "hwb(120 20% 20%)", 0.2, 0.8, 0.2, 1, 1e-9)
	checkColor(t, "hwb(0 50% 50% / 25%)", 0.5, 0.5, 0.5, 0.25, 1e-9)
	checkColor(t, "hsl(0 50% 50%)", 0.75, 0.25, 0.25, 1, 1e-9)
	checkColor(t, "hsl(0, 50%, 50%)", 0.75, 0.25, 0.25, 1, 1e-9)
	for _, bad := range []string{"hsl(120, 100%)", "hsl(x, 1%, 1%)", "hwb(0 0%)",
		"hsl(0 50 50)", "hsl(0, 50, 50%)", "hwb(0 50 50)", "hwb(0 50% 50)",
		// The legacy comma syntax and the modern space syntax must not be
		// mixed, and the modern alpha needs its "/".
		"hsl(0, 50% 50%)", "hsl(0 50% 50% 0.5)", "hsl(0, 50%, 50% / 0.5)",
		"rgb(255, 0 0)", "rgb(255 0 0 0.5)", "rgb(255, 0, 0 / 0.5)", "rgb(255 0, 0)",
		// Only rgb()/hsl() have a legacy comma syntax at all, the legacy
		// syntax has no "none", and legacy rgb() does not mix numbers
		// and percentages.
		"lab(50, 20, 30)", "lch(50, 20, 30)", "oklab(0.5, 0.1, 0.1)", "oklch(0.5, 0.1, 30)",
		"hwb(0, 10%, 10%)", "hsl(none, 50%, 50%)", "hsl(0, none, 50%)", "rgba(255, 0, 0, none)",
		"rgb(255, 50%, 0)", "rgb(255, 0%, 0)"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
	// The unmixed forms, including a "/" glued to its neighbours.
	checkColor(t, "hsla(0, 50%, 50%, 0.5)", 0.75, 0.25, 0.25, 0.5, 1e-9)
	checkColor(t, "hsl(0 50% 50%/0.5)", 0.75, 0.25, 0.25, 0.5, 1e-9)
	checkColor(t, "rgb(255 0 0 / 50%)", 1, 0, 0, 0.5, 1e-9)
	checkColor(t, "rgba(255, 0, 0, 0.5)", 1, 0, 0, 0.5, 1e-9)
	// The modern rgb() syntax does mix numbers and percentages.
	checkColor(t, "rgb(255 50% 0)", 1, 0.5, 0, 1, 1e-9)
}

func TestSyntax2LabLikeColors(t *testing.T) {
	checkColor(t, "lab(100% 0 0)", 1, 1, 1, 1, 0.01)
	checkColor(t, "lab(0% 0 0)", 0, 0, 0, 1, 0.01)
	checkColor(t, "lab(54.29 80.8 69.89)", 1, 0, 0, 1, 0.02)
	checkColor(t, "lch(54.29 106.84 40.85)", 1, 0, 0, 1, 0.02)
	checkColor(t, "oklab(1 0 0)", 1, 1, 1, 1, 0.01)
	checkColor(t, "oklab(0 0 0)", 0, 0, 0, 1, 0.01)
	checkColor(t, "oklab(0.62796 0.22486 0.12585)", 1, 0, 0, 1, 0.01)
	checkColor(t, "oklch(0.62796 0.25768 29.2339)", 1, 0, 0, 1, 0.01)
	checkColor(t, "oklch(100% 0 0 / 50%)", 1, 1, 1, 0.5, 0.01)
	// Lightness outside the range is clamped before conversion, so an
	// out-of-range color equals the color at the range end (with a
	// non-zero chroma, clipping the converted RGB would differ).
	for _, pair := range [][2]string{
		{"lab(120 30 20)", "lab(100 30 20)"},
		{"lab(-20 30 20)", "lab(0 30 20)"},
		{"lch(120 40 30)", "lch(100 40 30)"},
		{"oklab(1.2 0.1 0.1)", "oklab(1 0.1 0.1)"},
		{"oklab(-0.2 0.1 0.1)", "oklab(0 0.1 0.1)"},
		{"oklch(120% 0.1 30)", "oklch(100% 0.1 30)"},
		// A negative chroma clamps to 0 instead of flipping the hue.
		{"lch(50 -40 30)", "lch(50 0 30)"},
		{"oklch(0.5 -0.1 30)", "oklch(0.5 0 30)"},
	} {
		a, okA := ParseColor(pair[0])
		b, okB := ParseColor(pair[1])
		if !okA || !okB || a != b {
			t.Errorf("ParseColor(%q) = %+v, %v; want equal to %q (%+v, %v)", pair[0], a, okA, pair[1], b, okB)
		}
	}
	// Out-of-gamut values are clipped to sRGB, not rejected.
	c, ok := ParseColor("oklch(0.7 0.4 150)")
	if !ok || c.R < 0 || c.R > 1 || c.G < 0 || c.G > 1 || c.B < 0 || c.B > 1 {
		t.Errorf("out-of-gamut oklch = %+v, %v; want a clipped color", c, ok)
	}
}

func TestSyntax2ColorMix(t *testing.T) {
	checkColor(t, "color-mix(in srgb, red, blue)", 0.5, 0, 0.5, 1, 1e-9)
	checkColor(t, "color-mix(in srgb, red 25%, blue)", 0.25, 0, 0.75, 1, 1e-9)
	checkColor(t, "color-mix(in srgb, red, blue 25%)", 0.75, 0, 0.25, 1, 1e-9)
	checkColor(t, "color-mix(in srgb, 25% red, blue)", 0.25, 0, 0.75, 1, 1e-9)
	checkColor(t, "color-mix(in srgb, red 100%, blue)", 1, 0, 0, 1, 1e-9)
	// Percentages that do not sum to 100% are normalized; a sum below 100%
	// scales the alpha.
	checkColor(t, "color-mix(in srgb, red 20%, blue 20%)", 0.5, 0, 0.5, 0.4, 1e-9)
	checkColor(t, "color-mix(in srgb, red 30%, blue 90%)", 0.25, 0, 0.75, 1, 1e-9)
	// Alpha premultiplies the channels.
	checkColor(t, "color-mix(in srgb, rgba(255, 0, 0, 0.5), blue)", 1.0/3, 0, 2.0/3, 0.75, 1e-9)
	checkColor(t, "color-mix(in srgb, hsl(0 100% 50%), #0000ff)", 0.5, 0, 0.5, 1, 1e-9)
	for _, bad := range []string{
		"color-mix(in display-p3, red, blue)",
		"color-mix(in lab longer hue, red, blue)",
		"color-mix(red, blue)",
		"color-mix(in srgb, red)",
		"color-mix(in srgb, red 0%, blue 0%)",
		"color-mix(in srgb, red 120%, blue)",
		"color-mix(in srgb, nope, blue)",
		"color-mix(in srgb, currentcolor, blue)",
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestSyntax2CurrentColor(t *testing.T) {
	c, ok := ParseColor("currentColor")
	if !ok || !c.IsCurrentColor() {
		t.Fatalf("ParseColor(currentColor) = %+v, %v", c, ok)
	}
	s := varStyle(t, `<style>
		div { color: #ff0000 }
		p { color: #00ff00; background-color: currentColor; border: 1px solid currentcolor }
	</style><div><p>x</p></div>`)
	green := mustColor(t, "#00ff00")
	if s.Color != green {
		t.Errorf("color = %v, want green", s.Color)
	}
	if s.BackgroundColor == nil || *s.BackgroundColor != green {
		t.Errorf("background-color: currentColor = %v, want the element's own green", s.BackgroundColor)
	}
	for i, bc := range s.BorderColor {
		if bc != green {
			t.Errorf("border color %d = %v, want green", i, bc)
		}
	}
	// color: currentColor on the color property itself is the inherited color.
	s = varStyle(t, `<style>div { color: #ff0000 } p { color: currentColor }</style><div><p>x</p></div>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("color: currentColor = %v, want inherited red", s.Color)
	}
	// The color is resolved after every declaration, whatever their order.
	s = varStyle(t, `<style>p { background-color: currentColor; color: #0000ff }</style><p>x</p>`)
	if s.BackgroundColor == nil || *s.BackgroundColor != mustColor(t, "#0000ff") {
		t.Errorf("background before color = %v, want blue", s.BackgroundColor)
	}
	s = varStyle(t, `<style>p { color: #ff0000; background: linear-gradient(currentColor, blue) }</style><p>x</p>`)
	if s.BackgroundGradient == nil || s.BackgroundGradient.Stops[0].Color != mustColor(t, "#ff0000") {
		t.Errorf("gradient stop currentColor = %+v", s.BackgroundGradient)
	}
	if s.BackgroundGradient.Stops[0].Color.IsCurrentColor() {
		t.Error("currentColor leaked into the computed gradient")
	}
}

func TestSyntax2NewUnits(t *testing.T) {
	vp := Viewport{W: 600, H: 450} // 800x600 px
	const fs, root, base = 10.0, 12.0, 200.0
	tests := []struct {
		in   string
		want float64 // points
	}{
		{"1pc", 12}, {"2pc", 24},
		{"2ch", 10}, {"3ex", 15},
		{"10vw", 60}, {"10vh", 45}, {"10vmin", 45}, {"10vmax", 60},
		{"10svw", 60}, {"10dvw", 60}, {"10lvw", 60},
		{"10svh", 45}, {"10dvh", 45}, {"10lvh", 45},
		{"10svmin", 45}, {"10dvmax", 60}, {"10lvmin", 45},
		{"10cqw", 60}, {"10cqh", 45},
		{"calc(2pc)", 24}, {"calc(2ch + 1em)", 20}, {"calc(1ex * 4)", 20},
		{"calc(50vw - 10px)", 292.5}, {"calc(100vh / 2)", 225},
		{"calc(10vmin + 10vmax)", 105},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tt.in)
			continue
		}
		if got := l.ResolveVP(vp, fs, root, base); !near(got, tt.want) {
			t.Errorf("%q resolved to %v, want %v", tt.in, got, tt.want)
		}
	}
	// fr is not a length.
	for _, bad := range []string{"1fr", "calc(1fr)", "1vq", "1chh"} {
		if _, ok := ParseLength(bad); ok {
			t.Errorf("ParseLength(%q) should fail", bad)
		}
	}
	// A vw term makes a calc() length with no percent dependence.
	l, _ := ParseLength("calc(10vw + 5px)")
	if l.HasPercent() || l.DefinitelyNegative() {
		t.Errorf("calc(10vw + 5px): HasPercent %v DefinitelyNegative %v", l.HasPercent(), l.DefinitelyNegative())
	}
	l, _ = ParseLength("calc(-10vw)")
	if !l.DefinitelyNegative() {
		t.Error("calc(-10vw) should be definitely negative")
	}
}

func TestSyntax2MinMaxClamp(t *testing.T) {
	vp := Viewport{W: 600, H: 450} // 800x600 px
	const fs, root, base = 10.0, 12.0, 200.0
	tests := []struct {
		in   string
		want float64
	}{
		{"min(10px, 20px)", 7.5},
		{"max(10px, 2em)", 20},
		{"MIN(10px, 20px, 5px)", 3.75},
		{"clamp(10px, 50%, 100px)", 75},
		{"clamp(10px, 1px, 100px)", 7.5},
		{"clamp(10px, 20px, 100px)", 15},
		{"min(100% - 20px, 500px)", 185},
		{"max(1px, calc(2px + 3px))", 3.75},
		{"min(max(1px, 2px), 5px)", 1.5},
		{"min(10vw, 100pt)", 60},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tt.in)
			continue
		}
		if l.Unit != UnitMath || l.Fn == nil {
			t.Errorf("ParseLength(%q) = %+v, want UnitMath", tt.in, l)
			continue
		}
		if got := l.ResolveVP(vp, fs, root, base); !near(got, tt.want) {
			t.Errorf("%q resolved to %v, want %v", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"min()", "min(1px,)", "clamp(1px, 2px)", "clamp(1px, 2px, 3px, 4px)", "min(1px, 2)", "max(1px", "min(1px) x", "minx(1px)"} {
		if _, ok := ParseLength(bad); ok {
			t.Errorf("ParseLength(%q) should fail", bad)
		}
	}
	// All-number arguments fold into a number.
	l, ok := ParseLength("max(1, 3, 2)")
	if !ok || l.Unit != UnitNone || l.Value != 3 {
		t.Errorf("max(1, 3, 2) = %+v, %v, want the number 3", l, ok)
	}
	// Guards for negative values see through min() and max().
	if l, _ := ParseLength("min(-1px, 5px)"); !l.DefinitelyNegative() {
		t.Error("min(-1px, 5px) should be definitely negative")
	}
	if l, _ := ParseLength("max(-1px, 5px)"); l.DefinitelyNegative() {
		t.Error("max(-1px, 5px) is not negative")
	}
	// clamp(lo, val, hi) = max(lo, min(val, hi)) is definitely negative
	// exactly when lo is negative and at least one of val/hi is.
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"clamp(-3px, -2px, -1px)", true},
		{"clamp(-1px, 1px, -1px)", true},
		{"clamp(-1px, -1px, 1px)", true},
		{"clamp(1px, 1px, -1px)", false},
		{"clamp(1px, -1px, -2px)", false},
		{"clamp(-1px, 1px, 2px)", false},
	} {
		l, ok := ParseLength(tc.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tc.in)
			continue
		}
		if got := l.DefinitelyNegative(); got != tc.want {
			t.Errorf("%s: DefinitelyNegative() = %v, want %v", tc.in, got, tc.want)
		}
	}
	if l, _ := ParseLength("min(50%, 10px)"); !l.HasPercent() {
		t.Error("min(50%, 10px) should depend on the percentage base")
	}
	if !isCalcValue("clamp(1px, 2px, 3px)") || !isCalcValue("MIN(1px)") {
		t.Error("isCalcValue should cover min/max/clamp")
	}
}

func TestSyntax2UnitsThroughComputeStyles(t *testing.T) {
	src := `<style>
		p { font-size: 5vw; width: min(100%, 300pt); height: 50vh; margin-left: clamp(10pt, 2vw, 20pt) }
	</style><p>x</p>`
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: Media{Type: "screen", Width: 1000, Height: 500}})
	s := styles.Style(find(doc.Body, "p"))
	if !near(s.FontSize.Value, 37.5) {
		t.Errorf("font-size: 5vw = %v pt, want 37.5 (1000px wide viewport)", s.FontSize.Value)
	}
	if s.Width == nil || !near(s.Width.ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 200), 200) || !near(s.Width.ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 500), 300) {
		t.Errorf("width: min(100%%, 300pt) = %+v", s.Width)
	}
	if s.Height == nil || !near(s.Height.ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 0), 187.5) {
		t.Errorf("height: 50vh = %+v, want 187.5pt (500px tall viewport)", s.Height)
	}
	// 2vw = 15pt lies inside the clamp range.
	if got := s.Margin[Left].ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 0); !near(got, 15) {
		t.Errorf("margin-left: clamp(10pt, 2vw, 20pt) = %v, want 15", got)
	}
	// A different viewport changes the result.
	styles = ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: Media{Type: "screen", Width: 400, Height: 500}})
	s = styles.Style(find(doc.Body, "p"))
	if !near(s.FontSize.Value, 15) || !near(s.Margin[Left].ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 0), 10) {
		t.Errorf("400px viewport: font-size %v, margin-left %v; want 15 and 10 (clamped)", s.FontSize.Value, s.Margin[Left].ResolveVP(styles.Viewport(), s.FontSize.Value, RootFontSize, 0))
	}
	// A negative min() cannot slip past the width guard.
	s = varStyle(t, `<style>p { width: min(-1px, 5px) }</style><p>x</p>`)
	if s.Width != nil {
		t.Errorf("negative width accepted: %+v", s.Width)
	}
}

func TestSyntax2Important(t *testing.T) {
	// Author important beats an inline normal declaration.
	s := varStyle(t, `<style>p { color: #ff0000 !important }</style><p style="color: #0000ff">x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("author !important vs inline = %v, want red", s.Color)
	}
	// Inline important beats author important.
	s = varStyle(t, `<style>p { color: #ff0000 !important }</style><p style="color: #0000ff ! important">x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("inline !important vs author !important = %v, want blue", s.Color)
	}
	// Without !important the inline declaration wins as before.
	s = varStyle(t, `<style>p { color: #ff0000 }</style><p style="color: #0000ff">x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("inline vs author = %v, want blue", s.Color)
	}
	// Important beats a more specific normal rule and a later one.
	s = varStyle(t, `<style>p { color: #ff0000 !important } #x { color: #00ff00 } p { color: #0000ff }</style><p id="x">x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("!important vs specificity = %v, want red", s.Color)
	}
	// Among important declarations, specificity and order decide.
	s = varStyle(t, `<style>#x { color: #00ff00 !important } p { color: #ff0000 !important }</style><p id="x">x</p>`)
	if s.Color != mustColor(t, "#00ff00") {
		t.Errorf("important by specificity = %v, want green", s.Color)
	}
	// An author important declaration beats a UA one only through origin:
	// the UA sheet has none, and the flag is stripped from the value.
	doc, styles := compute(t, `<style>a { color: #123456 !important; text-decoration: none!important }</style><a>x</a>`)
	if a := styles.Style(find(doc.Body, "a")); a.Color != mustColor(t, "#123456") || a.TextDecoration != "none" {
		t.Errorf("important with no space = %v %q", a.Color, a.TextDecoration)
	}
	// !important works on custom properties and shorthands.
	s = varStyle(t, `<style>p { --c: #ff0000 !important; margin: 0 !important } p { --c: #00ff00; margin: 10pt }</style><p style="color: var(--c)">x</p>`)
	if s.Color != mustColor(t, "#ff0000") || s.Margin[Top].Value != 0 {
		t.Errorf("custom property / shorthand important = %v margin %+v", s.Color, s.Margin[Top])
	}
	// !important only counts at the very end of the value.
	ds := parseDecls(`color: red !important junk; font-family: "a !important b", serif`)
	if len(ds) != 2 || ds[0].important || ds[0].val != "red !important junk" ||
		ds[1].important || ds[1].val != `"a !important b", serif` {
		t.Errorf("parseDecls with !important not at the end = %+v", ds)
	}
	ds = parseDecls(`color: red ! IMPORTANT `)
	if len(ds) != 1 || !ds[0].important || ds[0].val != "red" {
		t.Errorf("parseDecls with spaced !important = %+v", ds)
	}
	// A "!" inside a value is not an importance flag.
	ds = parseDecls(`background-image: url("a!b.png"); color: red !important`)
	if len(ds) != 2 || ds[0].important || ds[0].val != `url("a!b.png")` || !ds[1].important || ds[1].val != "red" {
		t.Errorf("parseDecls = %+v", ds)
	}
}

func TestSyntax2CSSWideKeywords(t *testing.T) {
	// inherit takes the parent's computed value, even for non-inherited properties.
	s := varStyle(t, `<style>
		div { margin-left: 20pt; background-color: #ff0000; font-size: 20pt; font-weight: bold; text-align: center; line-height: 30pt }
		p { margin-left: inherit; background-color: inherit; font-size: inherit; display: inherit }
	</style><div><p>x</p></div>`)
	if s.Margin[Left] != (Length{Value: 20, Unit: UnitPT}) {
		t.Errorf("margin-left: inherit = %+v", s.Margin[Left])
	}
	if s.BackgroundColor == nil || *s.BackgroundColor != mustColor(t, "#ff0000") {
		t.Errorf("background-color: inherit = %v", s.BackgroundColor)
	}
	if s.FontSize.Value != 20 {
		t.Errorf("font-size: inherit = %v", s.FontSize.Value)
	}
	if s.Display != "block" {
		t.Errorf("display: inherit = %q, want the div's block", s.Display)
	}
	// initial takes the property's initial value, not the UA or parent's.
	s = varStyle(t, `<style>
		body { color: #ff0000; font-weight: bold; text-align: right }
		p { color: initial; font-weight: initial; text-align: initial; margin-top: initial; display: initial; font-size: initial }
	</style><p>x</p>`)
	if s.Color != (Color{}) || s.FontWeight != 400 || s.TextAlign != "left" || s.Margin[Top] != (Length{}) || s.Display != "inline" || s.FontSize.Value != RootFontSize {
		t.Errorf("initial: color %v weight %d align %q margin-top %+v display %q size %v", s.Color, s.FontWeight, s.TextAlign, s.Margin[Top], s.Display, s.FontSize.Value)
	}
	// unset inherits inherited properties and resets the others.
	s = varStyle(t, `<style>
		div { color: #ff0000; margin-left: 10pt; line-height: 40pt }
		p { color: #00ff00; margin-left: 33pt; line-height: unset }
		p { color: unset; margin-left: unset }
	</style><div><p>x</p></div>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("color: unset = %v, want inherited red", s.Color)
	}
	if s.Margin[Left] != (Length{}) {
		t.Errorf("margin-left: unset = %+v, want initial", s.Margin[Left])
	}
	if s.LineHeightPt != 40 {
		t.Errorf("line-height: unset = %v, want inherited 40pt", s.LineHeightPt)
	}
	// revert returns to the user-agent value.
	s = varStyle(t, `<style>p { margin-top: 99pt; margin-top: revert } a { color: #ff0000; color: revert }</style><p>x</p>`)
	if s.Margin[Top] != (Length{Value: 1, Unit: UnitEM}) {
		t.Errorf("margin-top: revert = %+v, want the UA 1em", s.Margin[Top])
	}
	doc, styles := compute(t, `<style>a { color: #ff0000 } a { color: revert }</style><a>x</a>`)
	if got := styles.Style(find(doc.Body, "a")).Color; got != mustColor(t, "blue") {
		t.Errorf("a { color: revert } = %v, want the UA blue", got)
	}
	// Keywords are case-insensitive and may come from var().
	s = varStyle(t, `<style>:root { --k: INHERIT } div { color: #ff0000 } p { color: #00ff00; color: var(--k) }</style><div><p>x</p></div>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("color: var(--k)=INHERIT = %v, want red", s.Color)
	}
	// A shorthand keyword covers every longhand it sets.
	s = varStyle(t, `<style>
		div { margin: 5pt 6pt 7pt 8pt; border: 2px solid #ff0000; background: #00ff00 }
		p { margin: inherit; border-top: inherit; background: inherit }
	</style><div><p>x</p></div>`)
	if s.Margin[Top].Value != 5 || s.Margin[Left].Value != 8 {
		t.Errorf("margin: inherit = %+v", s.Margin)
	}
	if s.BorderStyle[Top] != "solid" || s.BorderStyle[Bottom] != "none" {
		t.Errorf("border-top: inherit styles = %v", s.BorderStyle)
	}
	if s.BackgroundColor == nil || *s.BackgroundColor != mustColor(t, "#00ff00") {
		t.Errorf("background: inherit = %v", s.BackgroundColor)
	}
}

func TestSyntax2AllShorthand(t *testing.T) {
	s := varStyle(t, `<style>
		body { color: #ff0000; font-weight: bold; font-style: italic }
		p { all: initial }
	</style><p style="color: #0000ff">x</p>`)
	// The inline declaration comes after `all`, so it still applies.
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("declaration after all: initial = %v, want blue", s.Color)
	}
	if s.FontWeight != 400 || s.FontStyle != "normal" || s.Display != "inline" || s.Margin[Top] != (Length{}) {
		t.Errorf("all: initial: weight %d style %q display %q margin-top %+v", s.FontWeight, s.FontStyle, s.Display, s.Margin[Top])
	}
	s = varStyle(t, `<style>div { display: flex; color: #ff0000; margin-left: 9pt } p { all: inherit }</style><div><p>x</p></div>`)
	if s.Display != "flex" || s.Color != mustColor(t, "#ff0000") || s.Margin[Left].Value != 9 {
		t.Errorf("all: inherit: display %q color %v margin-left %+v", s.Display, s.Color, s.Margin[Left])
	}
	s = varStyle(t, `<style>body { color: #ff0000 } div { margin-left: 9pt } p { color: #00ff00; margin-left: 5pt; all: unset }</style><div><p>x</p></div>`)
	if s.Color != mustColor(t, "#ff0000") || s.Margin[Left] != (Length{}) {
		t.Errorf("all: unset: color %v margin-left %+v", s.Color, s.Margin[Left])
	}
	s = varStyle(t, `<style>p { margin-top: 77pt; all: revert }</style><p>x</p>`)
	if s.Margin[Top] != (Length{Value: 1, Unit: UnitEM}) {
		t.Errorf("all: revert margin-top = %+v, want the UA 1em", s.Margin[Top])
	}
	// Custom properties are not touched by all.
	s = varStyle(t, `<style>:root { --c: #00ff00 } p { all: initial; color: var(--c) }</style><p>x</p>`)
	if s.Color != mustColor(t, "#00ff00") {
		t.Errorf("custom property after all: initial = %v, want green", s.Color)
	}
}

// matchingTexts compiles sel and returns the text of every matching element
// of the given tag, in document order.
func matchingTexts(t *testing.T, html, sel, tag string) []string {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := CompileSelector(sel)
	if !ok {
		t.Fatalf("CompileSelector(%q) failed", sel)
	}
	var out []string
	for _, n := range findAll(doc.Body, tag) {
		if m.Matches(n) {
			var sb strings.Builder
			var walk func(*dom.Node)
			walk = func(x *dom.Node) {
				if x.IsText() {
					sb.WriteString(x.Text)
				}
				for _, c := range x.Children {
					walk(c)
				}
			}
			walk(n)
			out = append(out, sb.String())
		}
	}
	return out
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestSyntax2IsWhere(t *testing.T) {
	html := `<div class="a"><p>1</p></div><section class="b"><p>2</p></section><p>3</p>`
	if got := matchingTexts(t, html, ":is(.a, .b) p", "p"); !sameStrings(got, []string{"1", "2"}) {
		t.Errorf(":is(.a, .b) p = %v", got)
	}
	if got := matchingTexts(t, html, ":where(div, section) > p", "p"); !sameStrings(got, []string{"1", "2"}) {
		t.Errorf(":where(div, section) > p = %v", got)
	}
	if got := matchingTexts(t, html, "p:is(div > p, section p)", "p"); !sameStrings(got, []string{"1", "2"}) {
		t.Errorf("complex :is() arguments = %v", got)
	}
	// :not() takes complex selectors (Selectors L4): only the p outside
	// .a and .b survives :not(:is(.a, .b) p).
	if got := matchingTexts(t, html, "p:not(:is(.a, .b) p)", "p"); !sameStrings(got, []string{"3"}) {
		t.Errorf("complex :not() argument = %v", got)
	}
	for _, bad := range []string{":is()", ":is()", ":where(::before)"} {
		if _, ok := CompileSelector(bad); ok {
			t.Errorf("CompileSelector(%q) should fail", bad)
		}
	}
	// :is() and :where() take forgiving lists: invalid branches are dropped.
	html2 := `<p class="valid">1</p><p class="other">2</p>`
	if got := matchingTexts(t, html2, ":is(.valid, :unsupported-thing)", "p"); !sameStrings(got, []string{"1"}) {
		t.Errorf(":is(.valid, :unsupported-thing) = %v", got)
	}
	if got := matchingTexts(t, html2, ":where(:unsupported-thing, .valid, )", "p"); !sameStrings(got, []string{"1"}) {
		t.Errorf(":where() with invalid branches = %v", got)
	}
	if _, ok := CompileSelector("p:not(.valid, :unsupported-thing)"); ok {
		t.Error(":not() must stay strict")
	}
	spec := func(sel string) [3]int {
		t.Helper()
		s, ok := parseExtSelector(sel)
		if !ok {
			t.Fatalf("parse %q failed", sel)
		}
		a, b, c := s.specificity()
		return [3]int{a, b, c}
	}
	if got := spec(":where(#a, .b) p"); got != [3]int{0, 0, 1} {
		t.Errorf(":where specificity = %v, want (0,0,1)", got)
	}
	if got := spec(":is(#a, .b) p"); got != [3]int{1, 0, 1} {
		t.Errorf(":is(#a, .b) p specificity = %v, want (1,0,1)", got)
	}
	if got := spec(":is(.a, p.b)"); got != [3]int{0, 1, 1} {
		t.Errorf(":is(.a, p.b) specificity = %v, want (0,1,1)", got)
	}
	// In the cascade: :where() loses to a plain type selector declared later,
	// while :is(#id) outranks a class.
	s := varStyle(t, `<style>:where(#x) p { color: #ff0000 } p { color: #0000ff }</style><div id="x"><p>x</p></div>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf(":where() specificity in the cascade = %v, want blue (later rule)", s.Color)
	}
	s = varStyle(t, `<style>:is(#x) p { color: #ff0000 } div p.k { color: #0000ff }</style><div id="x"><p class="k">x</p></div>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf(":is(#x) specificity in the cascade = %v, want red", s.Color)
	}
}

func TestSyntax2Has(t *testing.T) {
	html := `<div id="a"><p><b>x</b></p></div><div id="b"><p>y</p></div><ul><li>1</li><li>2</li><li class="k">3</li></ul>`
	div := func(sel string) []string {
		t.Helper()
		doc, _ := dom.Parse(strings.NewReader(html))
		m, ok := CompileSelector(sel)
		if !ok {
			t.Fatalf("CompileSelector(%q) failed", sel)
		}
		var ids []string
		for _, n := range findAll(doc.Body, "div") {
			if m.Matches(n) {
				ids = append(ids, n.Attr["id"])
			}
		}
		return ids
	}
	if got := div("div:has(b)"); !sameStrings(got, []string{"a"}) {
		t.Errorf("div:has(b) = %v", got)
	}
	if got := div("div:has(> p > b)"); !sameStrings(got, []string{"a"}) {
		t.Errorf("div:has(> p > b) = %v", got)
	}
	if got := div("div:has(> b)"); len(got) != 0 {
		t.Errorf("div:has(> b) = %v, want none (b is a grandchild)", got)
	}
	if got := div("div:has(p, b)"); !sameStrings(got, []string{"a", "b"}) {
		t.Errorf("div:has(p, b) = %v", got)
	}
	if got := div("div:has(+ div)"); !sameStrings(got, []string{"a"}) {
		t.Errorf("div:has(+ div) = %v", got)
	}
	if got := div("div:has(~ ul)"); !sameStrings(got, []string{"a", "b"}) {
		t.Errorf("div:has(~ ul) = %v", got)
	}
	if got := matchingTexts(t, html, "li:has(+ li)", "li"); !sameStrings(got, []string{"1", "2"}) {
		t.Errorf("li:has(+ li) = %v", got)
	}
	if got := matchingTexts(t, html, "li:has(+ li.k)", "li"); !sameStrings(got, []string{"2"}) {
		t.Errorf("li:has(+ li.k) = %v", got)
	}
	if got := matchingTexts(t, html, "li:has(~ .k)", "li"); !sameStrings(got, []string{"1", "2"}) {
		t.Errorf("li:has(~ .k) = %v", got)
	}
	if _, ok := CompileSelector("div:has()"); ok {
		t.Error("div:has() should fail")
	}
	// :has() takes a forgiving list: the valid branch still matches.
	if got := div("div:has(> p, > :unsupported-thing)"); !sameStrings(got, []string{"a", "b"}) {
		t.Errorf("forgiving :has() = %v", got)
	}
	if _, ok := CompileSelector("div:has(:unsupported-thing)"); ok {
		t.Error("div:has(:unsupported-thing) should fail when no branch parses")
	}
	// A :has() nested inside a :has() is invalid at any depth, so a
	// selector whose only :has() branch nests one fails to compile.
	for _, sel := range []string{
		"div:has(span:has(b))",
		"div:has(:is(span:has(b)))",
		"div:has(:where(span:has(b)))",
		"div:has(:not(span:has(b)))",
		"div:has(:nth-child(1 of span:has(b)))",
	} {
		if _, ok := CompileSelector(sel); ok {
			t.Errorf("CompileSelector(%q) should fail (nested :has())", sel)
		}
	}
	// But the forgiving list keeps a valid branch next to a nested one.
	if got := div("div:has(b, span:has(b))"); !sameStrings(got, []string{"a"}) {
		t.Errorf("forgiving :has() with a nested branch = %v, want [a]", got)
	}
	// In a stylesheet, with :has() counted at its most specific argument.
	doc, styles := compute(t, `<style>div:has(#in) { color: #ff0000 } div.o { color: #0000ff }</style><div class="o"><p id="in">x</p></div>`)
	if got := styles.Style(find(doc.Body, "div")).Color; got != mustColor(t, "#ff0000") {
		t.Errorf("div:has(#in) vs div.o = %v, want red (has counts as #in)", got)
	}
}

func TestSyntax2NthChildOf(t *testing.T) {
	html := `<ul><li class="x">1</li><li>2</li><li class="x">3</li><li class="x">4</li><li>5</li></ul>`
	tests := []struct {
		sel  string
		want []string
	}{
		{"li:nth-child(2 of .x)", []string{"3"}},
		{"li:nth-child(1 of .x)", []string{"1"}},
		{"li:nth-child(odd of .x)", []string{"1", "4"}},
		{"li:nth-child(n+2 of .x)", []string{"3", "4"}},
		{"li:nth-last-child(1 of .x)", []string{"4"}},
		{"li:nth-last-child(2 of .x)", []string{"3"}},
		{"li:nth-last-child(even OF .x)", []string{"3"}},
		{"li:nth-child(2 of li:not(.x))", []string{"5"}},
		{"li:nth-child(2 of .x, li:last-child)", []string{"3"}},
		{"li:nth-child(2)", []string{"2"}},
		{"li:nth-last-child(2)", []string{"4"}},
	}
	for _, tt := range tests {
		if got := matchingTexts(t, html, tt.sel, "li"); !sameStrings(got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.sel, got, tt.want)
		}
	}
	// "of" needs a valid selector list and An+B.
	for _, bad := range []string{"li:nth-child(2 of)", "li:nth-child(2 of ::before)", "li:nth-child(x of .a)", "li:nth-of-type(2 of .x)"} {
		if _, ok := CompileSelector(bad); ok {
			t.Errorf("CompileSelector(%q) should fail", bad)
		}
	}
	s, _ := parseExtSelector("li:nth-child(2 of .x)")
	if a, b, c := s.specificity(); a != 0 || b != 2 || c != 1 {
		t.Errorf("nth-child of specificity = (%d,%d,%d), want (0,2,1)", a, b, c)
	}
}

func TestSyntax2DynamicPseudoClassesNeverMatch(t *testing.T) {
	// Dynamic pseudo-classes are valid selectors (querySelector must not
	// throw), but without a state source they match nothing.
	html := `<p id="t"><a href="#">x</a></p>`
	for _, sel := range []string{"a:hover", "a:focus", "a:active", "a:visited", "a:focus-visible", "p:target", ":is(:hover)", "p:focus-within"} {
		if _, ok := CompileSelector(sel); !ok {
			t.Errorf("CompileSelector(%q) failed, want a valid selector", sel)
			continue
		}
		for _, tag := range []string{"p", "a"} {
			if got := matchingTexts(t, html, sel, tag); len(got) != 0 {
				t.Errorf("%s matched %v without state", sel, got)
			}
		}
	}
	doc, styles := compute(t, `<style>
		a:hover { color: #ff0000 }
		a:focus, a:active, a:visited { color: #ff0000 }
		a:hover:not(.x) { color: #ff0000 }
		:is(a:hover) { color: #ff0000 }
		p:has(a:hover) { color: #ff0000 }
	</style><p><a href="#">x</a></p>`)
	if got := styles.Style(find(doc.Body, "a")).Color; got != mustColor(t, "blue") {
		t.Errorf("a with only dynamic rules = %v, want the UA blue", got)
	}
	if got := styles.Style(find(doc.Body, "p")).Color; got != (Color{}) {
		t.Errorf("p:has(a:hover) matched: %v", got)
	}
}

func TestSyntax2PseudoElementRules(t *testing.T) {
	sel, ok := parseExtSelector("p::before")
	if !ok || sel.pseudoElem != "before" {
		t.Fatalf("parseExtSelector(p::before) = %+v, %v", sel, ok)
	}
	for _, in := range []string{"p:after", "p::placeholder", "input::placeholder", "::backdrop", "li::marker", "p::first-line", "p:first-letter"} {
		s, ok := parseExtSelector(in)
		if !ok || s.pseudoElem == "" {
			t.Errorf("parseExtSelector(%q) = %+v, %v; want a pseudo-element selector", in, s, ok)
		}
	}
	for _, bad := range []string{"p::before p", "p::before:hover", "::", "p:::before"} {
		if _, ok := parseExtSelector(bad); ok {
			t.Errorf("parseExtSelector(%q) should fail", bad)
		}
	}
	if a, b, c := sel.specificity(); a != 0 || b != 0 || c != 2 {
		t.Errorf("p::before specificity = (%d,%d,%d), want (0,0,2)", a, b, c)
	}
	doc, err := dom.Parse(strings.NewReader(`<style>
		p::before { content: "x"; color: #ff0000 }
		p::after, .a { font-weight: bold }
		p::placeholder { color: #ff0000 }
		::backdrop { color: #ff0000 }
		.b { text-align: center }
	</style><p class="a b">t</p>`))
	if err != nil {
		t.Fatal(err)
	}
	w := &warn.Collector{}
	styles := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), w, ComputeOptions{Media: DefaultMedia()})
	s := styles.Style(find(doc.Body, "p"))
	if s.Color != (Color{}) {
		t.Errorf("pseudo-element rule colored the element: %v", s.Color)
	}
	if s.FontWeight != 700 || s.TextAlign != "center" {
		t.Errorf("rules around pseudo-element rules: weight %d align %q; the sheet must keep working", s.FontWeight, s.TextAlign)
	}
	// The declarations of a parsed-but-not-rendered rule are not reported
	// as unsupported properties (content), only the pseudo-element itself.
	var kinds []string
	for _, x := range w.Sorted() {
		kinds = append(kinds, x.Kind+":"+x.Key)
	}
	for _, k := range kinds {
		if strings.HasPrefix(k, "css-property:content") {
			t.Errorf("warnings = %v; content inside a pseudo-element rule should not be reported", kinds)
		}
	}
	found := false
	for _, k := range kinds {
		if strings.HasPrefix(k, "css-pseudo-element:") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want a css-pseudo-element warning", kinds)
	}
}

func TestSyntax2Supports(t *testing.T) {
	tests := []struct {
		cond string
		want bool
	}{
		{"(display: flex)", true},
		{"(display:flex)", true},
		{"(DISPLAY: Flex)", true},
		{"(display: nope)", false},
		{"(no-such-property: 1)", false},
		{"(--custom: anything)", true},
		{"(color: red)", true},
		{"(color: notacolor)", false},
		{"(color: oklch(0.7 0.1 30))", true},
		{"(width: min(10px, 5%))", true},
		{"(width: 10px) and (height: 10px)", true},
		{"(width: 10px) and (height: nope)", false},
		{"(display: nope) or (color: red)", true},
		{"(display: nope) or (color: nope)", false},
		{"not (display: nope)", true},
		{"not (display: flex)", false},
		{"not ((display: flex) and (color: nope))", true},
		{"((display: flex) and (color: red)) or (width: nope)", true},
		{"(color: red !important)", true},
		{"selector(a > b)", true},
		{"selector(a >)", false},
		{"selector(:is(a, b) p)", true},
		{"font-tech(color-COLRv1)", false},
		{"(display: flex) and (color: red) or (width: 1px)", false}, // mixing and/or without parentheses is invalid
		{"", false},
		{"display: flex", false},
	}
	for _, tt := range tests {
		if got := evalSupports(tt.cond); got != tt.want {
			t.Errorf("evalSupports(%q) = %v, want %v", tt.cond, got, tt.want)
		}
	}
	doc, styles := compute(t, `<style>
		@supports (display: flex) { p { color: #ff0000 } }
		@supports (display: nope) { p { font-weight: bold } }
		@supports not (display: nope) { p { text-align: center } }
		@supports (display: flex) and (color: red) { p { font-style: italic } }
		@supports (display: nope) or (color: red) { p { text-decoration: underline } }
		@supports selector(a > b) { p { margin-left: 7pt } }
		@supports (display: flex) { @supports (display: nope) { p { margin-top: 3pt } } }
		@supports (display: flex) { @media print { p { margin-bottom: 4pt } } }
	</style><p>x</p>`)
	s := styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("@supports (display: flex) not applied: %v", s.Color)
	}
	if s.FontWeight == 700 {
		t.Error("@supports (display: nope) applied")
	}
	if s.TextAlign != "center" || !s.Italic() || s.TextDecoration != "underline" || s.Margin[Left].Value != 7 {
		t.Errorf("@supports blocks: align %q italic %v decoration %q margin-left %+v", s.TextAlign, s.Italic(), s.TextDecoration, s.Margin[Left])
	}
	if s.Margin[Top] == (Length{Value: 3, Unit: UnitPT}) {
		t.Error("nested failing @supports applied")
	}
	if s.Margin[Bottom] != (Length{Value: 4, Unit: UnitPT}) {
		t.Errorf("@media inside @supports not applied: %+v", s.Margin[Bottom])
	}
}

func TestSyntax2Layers(t *testing.T) {
	// Later layers beat earlier ones, whatever the specificity.
	s := varStyle(t, `<style>
		@layer base, theme;
		@layer theme { p { color: #0000ff } }
		@layer base { #x { color: #ff0000 } }
	</style><p id="x">x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("later layer vs specificity = %v, want blue", s.Color)
	}
	// The declared order, not the block order, ranks layers.
	s = varStyle(t, `<style>
		@layer b, a;
		@layer a { p { color: #ff0000 } }
		@layer b { p { color: #0000ff } }
	</style><p>x</p>`)
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("@layer b, a order = %v, want red (a is later)", s.Color)
	}
	// Without a statement, first appearance orders the layers.
	s = varStyle(t, `<style>
		@layer a { p { color: #ff0000 } }
		@layer b { p { color: #0000ff } }
	</style><p>x</p>`)
	if s.Color != mustColor(t, "#0000ff") {
		t.Errorf("first-appearance order = %v, want blue", s.Color)
	}
	// Unlayered rules beat every layer, even earlier, less specific ones.
	s = varStyle(t, `<style>
		p { color: #00ff00 }
		@layer a { #x { color: #ff0000 } }
		@layer b { #x { color: #0000ff } }
	</style><p id="x">x</p>`)
	if s.Color != mustColor(t, "#00ff00") {
		t.Errorf("unlayered vs layered = %v, want green", s.Color)
	}
	// Within a layer, specificity and source order apply as usual; a layer
	// can be reopened later in the sheet.
	s = varStyle(t, `<style>
		@layer a { #x { color: #ff0000 } p { color: #0000ff } }
		@layer b { p { font-weight: bold } }
		@layer a { p { text-align: center } }
	</style><p id="x">x</p>`)
	if s.Color != mustColor(t, "#ff0000") || s.FontWeight != 700 || s.TextAlign != "center" {
		t.Errorf("within a layer: color %v weight %d align %q", s.Color, s.FontWeight, s.TextAlign)
	}
	// Anonymous and nested layers parse and apply; nested layers are
	// ordered by first appearance.
	s = varStyle(t, `<style>
		@layer { p { color: #ff0000 } }
		@layer outer { @layer inner { p { text-align: center } } p { font-weight: bold } }
		@layer outer.inner2 { p { font-style: italic } }
	</style><p>x</p>`)
	if s.Color != mustColor(t, "#ff0000") || s.TextAlign != "center" || s.FontWeight != 700 || !s.Italic() {
		t.Errorf("anonymous/nested layers: color %v align %q weight %d italic %v", s.Color, s.TextAlign, s.FontWeight, s.Italic())
	}
	// Layer order spans stylesheets, and an inline style still wins.
	doc, err := dom.Parse(strings.NewReader(`<style>@layer a, b;</style><style>@layer b { p { color: #0000ff } } @layer a { p { color: #ff0000 } }</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	styles := ComputeStyles(doc, doc.StylesheetText)
	if got := styles.Style(find(doc.Body, "p")).Color; got != mustColor(t, "#0000ff") {
		t.Errorf("layer order across sheets = %v, want blue", got)
	}
	s = varStyle(t, `<style>@layer a { p { color: #ff0000 } }</style><p style="color: #00ff00">x</p>`)
	if s.Color != mustColor(t, "#00ff00") {
		t.Errorf("inline vs layered = %v, want green", s.Color)
	}
}

func TestSyntax2Import(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.css", `@import "sub/b.css"; p { color: #112233; font-weight: bold }`)
	write("sub/b.css", `p { color: #445566; text-align: center; font-style: italic } /* @import "nope.css"; */`)
	write("print.css", `p { margin-left: 33pt }`)
	write("loop.css", `@import "loop.css"; p { margin-right: 22pt }`)
	resolve := func(html string, env Media) (*dom.Document, *Computed, []Sheet) {
		t.Helper()
		doc, err := dom.Parse(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		sheets, err := ResolveSheets(doc, dir, dir, false)
		if err != nil {
			t.Fatal(err)
		}
		return doc, ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: env}), sheets
	}
	// Imported sheets come first (nested ones before their importer), so the
	// importing sheet's own rules override them.
	doc, styles, sheets := resolve(`<style>@import url("a.css"); p { text-decoration: underline }</style><p>x</p>`, DefaultMedia())
	if len(sheets) != 3 {
		t.Errorf("%d sheets, want 3 (b.css, a.css, the style element)", len(sheets))
	}
	s := styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#112233") || s.FontWeight != 700 || s.TextAlign != "center" || !s.Italic() || s.TextDecoration != "underline" {
		t.Errorf("imported styles: color %v weight %d align %q italic %v decoration %q", s.Color, s.FontWeight, s.TextAlign, s.Italic(), s.TextDecoration)
	}
	// The importer wins over its imports.
	doc, styles, _ = resolve(`<style>@import "a.css"; p { color: #778899 }</style><p>x</p>`, DefaultMedia())
	if got := styles.Style(find(doc.Body, "p")).Color; got != mustColor(t, "#778899") {
		t.Errorf("importer vs import = %v, want #778899", got)
	}
	// A media list on @import restricts the imported sheet.
	doc, styles, _ = resolve(`<style>@import url(print.css) print;</style><p>x</p>`, Media{Type: "print", Width: 800, Height: 1000})
	if got := styles.Style(find(doc.Body, "p")).Margin[Left]; got != (Length{Value: 33, Unit: UnitPT}) {
		t.Errorf("@import ... print on print = %+v, want 33pt", got)
	}
	doc, styles, _ = resolve(`<style>@import url(print.css) print;</style><p>x</p>`, Media{Type: "screen", Width: 800, Height: 1000})
	if got := styles.Style(find(doc.Body, "p")).Margin[Left]; got == (Length{Value: 33, Unit: UnitPT}) {
		t.Error("@import ... print applied on screen")
	}
	// Remote and missing imports are skipped, not errors, and the rest of
	// the sheet still applies; a self-import terminates.
	doc, styles, _ = resolve(`<style>@import url(https://example.com/x.css); @import "missing.css"; @import "loop.css"; p { color: #010203 }</style><p>x</p>`, DefaultMedia())
	s = styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#010203") || s.Margin[Right] != (Length{Value: 22, Unit: UnitPT}) {
		t.Errorf("remote/missing/loop imports: color %v margin-right %+v", s.Color, s.Margin[Right])
	}
	// A linked sheet resolves its imports relative to itself.
	write("link.css", `@import "sub/b.css"; p { margin-top: 9pt }`)
	doc, styles, _ = resolve(`<link rel="stylesheet" href="link.css"><p>x</p>`, DefaultMedia())
	s = styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#445566") || s.Margin[Top] != (Length{Value: 9, Unit: UnitPT}) {
		t.Errorf("import from a linked sheet: color %v margin-top %+v", s.Color, s.Margin[Top])
	}
	// Without ResolveSheets the statement is still reported, as before.
	d2, err := dom.Parse(strings.NewReader(`<style>@import url("a.css");</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	w := &warn.Collector{}
	ComputeStylesW(d2, d2.StylesheetText, w)
	if got := w.Sorted(); len(got) != 1 || got[0].Kind != "css-at-rule" {
		t.Errorf("unresolved @import warnings = %+v", got)
	}
	// Remote imports in inline sheets are reported like remote links.
	d3, _ := dom.Parse(strings.NewReader(`<style>@import url("https://example.com/x.css");</style><p>x</p>`))
	w = &warn.Collector{}
	WarnRemoteSheets(d3, w)
	if got := w.Sorted(); len(got) != 1 || got[0].Kind != "remote-resource" {
		t.Errorf("remote @import warnings = %+v", got)
	}
}

func TestSyntax2ContainerAndScope(t *testing.T) {
	env := Media{Type: "screen", Width: 800, Height: 600}
	computeEnv := func(src string) (*dom.Document, *Computed) {
		t.Helper()
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		return doc, ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: env})
	}
	// @container conditions are evaluated against an ancestor query
	// container, never the viewport (Issue #662), so the document needs
	// containers: .box is an 800x600 size container named card, and .side
	// is a 400px inline-size container named sidebar.
	doc, styles := computeEnv(`<style>
		.box { container: card / size; width: 800px; height: 600px }
		.side { container: sidebar / inline-size; width: 400px }
		@container (min-width: 500px) { p { color: #ff0000 } }
		@container sidebar (max-width: 500px) { p { font-weight: bold } }
		@container (min-height: 700px) { p { font-style: italic } }
		@container (width >= 800px) { p { text-align: center } }
		@container card (min-width: 100px) and (max-height: 600px) { p { text-decoration: underline } }
		@container not (min-width: 5000px) { p { margin-left: 4pt } }
		@container style(--x: 1) { p { margin-right: 4pt } }
		@container (min-inline-size: 700px) { p { margin-top: 5pt } }
	</style><div class="box"><p>x</p><div class="side"><p>y</p></div></div>`)
	s := styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("@container min-width 500 on an 800px container not applied: %v", s.Color)
	}
	if s.FontWeight == 700 {
		t.Error("named @container sidebar applied outside a sidebar container")
	}
	if s.Italic() {
		t.Error("@container min-height 700 applied on a 600px container")
	}
	// Inside the sidebar container (400px) the named query holds and the
	// unnamed width query reads the nearest container, not the outer one.
	side := styles.Style(findAll(doc.Body, "p")[1])
	if side.FontWeight != 700 {
		t.Error("@container sidebar (max-width: 500px) not applied inside a 400px sidebar container")
	}
	if side.Color == mustColor(t, "#ff0000") {
		t.Error("@container (min-width: 500px) read the outer container instead of the 400px sidebar")
	}
	if s.TextAlign != "center" || s.TextDecoration != "underline" || s.Margin[Left] != (Length{Value: 4, Unit: UnitPT}) || s.Margin[Top] != (Length{Value: 5, Unit: UnitPT}) {
		t.Errorf("@container conditions: align %q decoration %q margin-left %+v margin-top %+v", s.TextAlign, s.TextDecoration, s.Margin[Left], s.Margin[Top])
	}
	if s.Margin[Right] == (Length{Value: 4, Unit: UnitPT}) {
		t.Error("@container style() query applied")
	}
	// Height features also work in @media, in the plain form.
	doc, styles = computeEnv(`<style>@media (min-height: 500px) and (max-height: 700px) { p { color: #ff0000 } } @media (min-height: 601px) { p { font-weight: bold } }</style><p>x</p>`)
	s = styles.Style(find(doc.Body, "p"))
	if s.Color != mustColor(t, "#ff0000") || s.FontWeight == 700 {
		t.Errorf("@media height: color %v weight %d", s.Color, s.FontWeight)
	}

	// @scope prefixes selectors with the root as an ancestor; :scope is the
	// root itself; the limit is ignored.
	doc, styles = computeEnv(`<style>
		@scope (.card) { p { color: #ff0000 } :scope { font-weight: bold } }
		@scope (.card) to (.limit) { b { font-style: italic } }
		@scope (ul) { li:first-child { text-align: center } }
	</style><div class="card"><p>in</p><b>b</b></div><p class="out">out</p><ul><li>1</li><li>2</li></ul>`)
	ps := findAll(doc.Body, "p")
	if got := styles.Style(ps[0]).Color; got != mustColor(t, "#ff0000") {
		t.Errorf("p inside @scope (.card) = %v, want red", got)
	}
	if got := styles.Style(ps[1]).Color; got == mustColor(t, "#ff0000") {
		t.Error("p outside the scope root matched")
	}
	if got := styles.Style(find(doc.Body, "div")).FontWeight; got != 700 {
		t.Errorf(":scope in @scope (.card) did not select the root: weight %d", got)
	}
	if !styles.Style(find(doc.Body, "b")).Italic() {
		t.Error("@scope (.card) to (.limit) rule not applied")
	}
	lis := findAll(doc.Body, "li")
	if styles.Style(lis[0]).TextAlign != "center" || styles.Style(lis[1]).TextAlign == "center" {
		t.Errorf("@scope (ul) li:first-child: %q %q", styles.Style(lis[0]).TextAlign, styles.Style(lis[1]).TextAlign)
	}
}

func TestSyntax2PropertyAndFontFace(t *testing.T) {
	s := varStyle(t, `<style>
		@property --gap { syntax: "<length>"; inherits: false; initial-value: 10pt }
		p { font-size: var(--gap) }
	</style><p>x</p>`)
	if s.FontSize.Value != 10 {
		t.Errorf("registered initial-value = %v pt, want 10", s.FontSize.Value)
	}
	// A declared value overrides the initial value; a fallback does not
	// replace the registered initial value.
	s = varStyle(t, `<style>
		@property --gap { syntax: "<length>"; inherits: true; initial-value: 10pt }
		p { --gap: 20pt; font-size: var(--gap) }
	</style><p>x</p>`)
	if s.FontSize.Value != 20 {
		t.Errorf("declared value over the initial value = %v, want 20", s.FontSize.Value)
	}
	s = varStyle(t, `<style>
		@property --gap { syntax: "<length>"; inherits: false; initial-value: 10pt }
		p { font-size: var(--gap, 30pt) }
	</style><p>x</p>`)
	if s.FontSize.Value != 10 {
		t.Errorf("fallback vs registered initial-value = %v, want 10", s.FontSize.Value)
	}
	// An unregistered name without a fallback is still invalid.
	s = varStyle(t, `<style>body { font-size: 17pt } p { font-size: var(--nope) }</style><p>x</p>`)
	if s.FontSize.Value != 17 {
		t.Errorf("unregistered var = %v, want the inherited 17", s.FontSize.Value)
	}
	// A custom property can refer to a registered one.
	s = varStyle(t, `<style>
		@property --base { syntax: "<length>"; inherits: false; initial-value: 14pt }
		:root { --size: var(--base) }
		p { font-size: var(--size) }
	</style><p>x</p>`)
	if s.FontSize.Value != 14 {
		t.Errorf("custom property through a registered one = %v, want 14", s.FontSize.Value)
	}

	st := newSheetState()
	st.recordProperty(" --x ", `syntax: '*'; inherits: true; initial-value: red`)
	if reg := st.props["--x"]; reg.Syntax != "*" || !reg.Inherits || reg.Initial != "red" || !reg.HasInitial {
		t.Errorf("recorded @property = %+v", reg)
	}
	st.recordProperty("bad", `initial-value: 1`)
	if len(st.props) != 1 {
		t.Errorf("a name without -- was recorded: %v", st.props)
	}

	doc, err := dom.Parse(strings.NewReader(`<style>
		@font-face { font-family: "My Font"; src: url("fonts/my.woff2") format("woff2"), url(my.ttf); font-weight: 700; font-style: italic }
		@font-face { src: url(x.ttf) }
		@keyframes spin { from { color: red } to { color: blue } }
		@-webkit-keyframes spin { from { color: red } }
		@counter-style thumbs { system: cyclic; symbols: "x"; suffix: " " }
		p { font-weight: bold }
	</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	w := &warn.Collector{}
	styles := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), w, ComputeOptions{Media: DefaultMedia()})
	if len(styles.FontFaces) != 1 {
		t.Fatalf("FontFaces = %+v, want the one rule with a family", styles.FontFaces)
	}
	ff := styles.FontFaces[0]
	if ff.Family != "My Font" || len(ff.Src) != 2 || ff.Src[0] != "fonts/my.woff2" || ff.Src[1] != "my.ttf" || ff.Weight != "700" || ff.Style != "italic" {
		t.Errorf("FontFace = %+v", ff)
	}
	if got := styles.Style(find(doc.Body, "p")).FontWeight; got != 700 {
		t.Errorf("rule after the at-rules not applied: weight %d", got)
	}
	// None of these at-rules is reported as unsupported, and their
	// declarations are not checked as ordinary ones.
	if got := w.Sorted(); len(got) != 0 {
		t.Errorf("warnings = %+v, want none", got)
	}
}

func TestSyntax2AtRuleWarnings(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
		@layer a, b;
		@layer a { p { color: red } }
		@supports (display: flex) { p { color: blue } }
		@container (min-width: 1px) { p { color: blue } }
		@scope (div) { p { color: blue } }
		@media print { p { color: blue } }
		@unknown-rule { p { color: red } }
		@charset "utf-8";
	</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	w := &warn.Collector{}
	ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), w, ComputeOptions{Media: DefaultMedia()})
	var keys []string
	for _, x := range w.Sorted() {
		if x.Kind == "css-at-rule" {
			keys = append(keys, x.Key)
		}
	}
	if !sameStrings(keys, []string{"@unknown-rule"}) {
		t.Errorf("css-at-rule warnings = %v, want only @unknown-rule", keys)
	}
}

func TestSyntax2AttrEnv(t *testing.T) {
	s := varStyle(t, `<p data-w="30pt" data-c="#ff0000" data-n="20" style="width: attr(data-w); color: attr(data-c); margin-left: attr(data-n px); margin-top: attr(data-n)pt">x</p>`)
	if s.Width == nil || *s.Width != (Length{Value: 30, Unit: UnitPT}) {
		t.Errorf("width: attr(data-w) = %+v", s.Width)
	}
	if s.Color != mustColor(t, "#ff0000") {
		t.Errorf("color: attr(data-c) = %v", s.Color)
	}
	if s.Margin[Left] != (Length{Value: 20, Unit: UnitPX}) {
		t.Errorf("margin-left: attr(data-n px) = %+v", s.Margin[Left])
	}
	if s.Margin[Top] != (Length{Value: 20, Unit: UnitPT}) {
		t.Errorf("margin-top: attr(data-n)pt = %+v", s.Margin[Top])
	}
	// Fallbacks, and the attribute winning over its fallback.
	s = varStyle(t, `<p data-w="12pt" style="width: attr(data-w, 99pt); height: attr(data-missing, 11pt); margin-left: attr(DATA-W)">x</p>`)
	if s.Width == nil || s.Width.Value != 12 {
		t.Errorf("attr with a present attribute and a fallback = %+v", s.Width)
	}
	if s.Height == nil || *s.Height != (Length{Value: 11, Unit: UnitPT}) {
		t.Errorf("attr fallback = %+v", s.Height)
	}
	if s.Margin[Left].Value != 12 {
		t.Errorf("attribute names are case-insensitive: %+v", s.Margin[Left])
	}
	// No attribute and no fallback: invalid at computed-value time, so the
	// property is unset rather than keeping the earlier declaration.
	s = varStyle(t, `<style>p { width: 50pt }</style><p style="width: attr(data-missing)">x</p>`)
	if s.Width != nil {
		t.Errorf("attr() without value or fallback kept %+v, want unset (auto)", s.Width)
	}
	// Typed attr(): only a bare number converts; otherwise the fallback is
	// used, and without one the declaration is invalid.
	for _, tc := range []struct {
		attr string
		want float64
	}{{"abc", 10}, {"3px", 10}, {"3", 3}} {
		s = varStyle(t, `<p data-w="`+tc.attr+`" style="width: attr(data-w px, 10px)">x</p>`)
		if s.Width == nil || *s.Width != (Length{Value: tc.want, Unit: UnitPX}) {
			t.Errorf("attr(data-w px, 10px) with data-w=%q = %+v, want %vpx", tc.attr, s.Width, tc.want)
		}
	}
	s = varStyle(t, `<style>p { width: 50pt }</style><p data-w="abc" style="width: attr(data-w px)">x</p>`)
	if s.Width != nil {
		t.Errorf("typed attr() on a non-number without fallback kept %+v, want unset", s.Width)
	}
	// env(): the safe-area insets are 0px, unknown names use the fallback.
	s = varStyle(t, `<p style="margin-top: env(safe-area-inset-top); margin-right: env(safe-area-inset-right, 5pt); margin-bottom: env(unknown-name, 7pt); margin-left: 30pt; padding-left: env(unknown-name)">x</p>`)
	if s.Margin[Top] != (Length{Value: 0, Unit: UnitPX}) {
		t.Errorf("env(safe-area-inset-top) = %+v, want 0px", s.Margin[Top])
	}
	if s.Margin[Right] != (Length{Value: 0, Unit: UnitPX}) {
		t.Errorf("env(safe-area-inset-right, 5pt) = %+v, want 0px (known name)", s.Margin[Right])
	}
	if s.Margin[Bottom] != (Length{Value: 7, Unit: UnitPT}) {
		t.Errorf("env(unknown-name, 7pt) = %+v, want the fallback", s.Margin[Bottom])
	}
	if s.Padding[Left] != (Length{}) {
		t.Errorf("env(unknown-name) without fallback = %+v, want unset", s.Padding[Left])
	}
	// Inside calc().
	s = varStyle(t, `<p style="margin-left: calc(10pt + env(safe-area-inset-left))">x</p>`)
	if !near(s.Margin[Left].Resolve(12, 12, 0), 10) {
		t.Errorf("calc with env() = %+v", s.Margin[Left])
	}
	// A var() inside an attr() fallback is expanded too: the cascade
	// substitutes var() and attr() in turns until neither remains.
	s = varStyle(t, `<p style="--fb: 17pt; width: attr(data-w px, var(--fb))">x</p>`)
	if s.Width == nil || *s.Width != (Length{Value: 17, Unit: UnitPT}) {
		t.Errorf("attr fallback var(--fb) = %+v, want 17pt", s.Width)
	}
	s = varStyle(t, `<p data-w="5" style="--fb: 17pt; width: attr(data-w px, var(--fb))">x</p>`)
	if s.Width == nil || *s.Width != (Length{Value: 5, Unit: UnitPX}) {
		t.Errorf("attr value wins over the var() fallback = %+v, want 5px", s.Width)
	}
	s = varStyle(t, `<style>p { width: 50pt }</style><p style="width: attr(data-w px, var(--missing))">x</p>`)
	if s.Width != nil {
		t.Errorf("attr fallback var(--missing) kept %+v, want unset (auto)", s.Width)
	}
	// A var() that only appears once attr() has run — the attribute text
	// itself, or a fallback taken from another attr() — is expanded by a
	// later pass. A single var-then-attr pass left it unresolved.
	s = varStyle(t, `<p data-w="var(--fb)" style="--fb: 23pt; width: attr(data-w)">x</p>`)
	if s.Width == nil || *s.Width != (Length{Value: 23, Unit: UnitPT}) {
		t.Errorf("attr text var(--fb) = %+v, want 23pt", s.Width)
	}
	s = varStyle(t, `<p data-a="var(--fb)" style="--fb: 19pt; width: attr(data-w, attr(data-a))">x</p>`)
	if s.Width == nil || *s.Width != (Length{Value: 19, Unit: UnitPT}) {
		t.Errorf("attr fallback from another attr with var() = %+v, want 19pt", s.Width)
	}

	// The substitution function itself.
	attr := func(name string) (string, bool) {
		v, ok := map[string]string{"a": "1", "b": "two words"}[name]
		return v, ok
	}
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"attr(a)", "1", true},
		{"x attr(a) y attr(b) z", "x 1 y two words z", true},
		{"ATTR(A px)", "1px", true},
		{"attr(b px)", "", false}, // not a number: typed conversion fails
		{"attr(b px, 5px)", "5px", true},
		{"attr(c, none)", "none", true},
		{"attr(c, attr(a))", "1", true},
		{"attr(c)", "", false},
		{"attr(c, env(zzz))", "", false},
		{"attr()", "", false},
		{"attr(a", "", false},
		{`"attr(a)"`, `"attr(a)"`, true}, // inside a string: not a function
		{"myattr(a)", "myattr(a)", true},
		{"env(safe-area-inset-bottom)", "0px", true},
		{"env(safe-area-inset-bottom, 9px)", "0px", true},
		{"env(titlebar-area-height, 9px)", "9px", true},
		{"env(titlebar-area-height)", "", false},
		{"1px attr(a)em", "1px 1em", true},
	}
	for _, tt := range tests {
		got, ok := substituteAttrEnv(tt.in, attr, 0)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("substituteAttrEnv(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSyntax2WarningsForNewValues(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
		p { color: inherit; width: attr(data-w); margin-top: env(safe-area-inset-top); all: unset }
		div { color: hsl(10 20% 30%); width: min(1px, 2px); background: radial-gradient(red, blue); height: 10vh }
		span { all: bogus }
	</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	w := &warn.Collector{}
	ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), w, ComputeOptions{Media: DefaultMedia()})
	var got []string
	for _, x := range w.Sorted() {
		got = append(got, x.Kind+": "+x.Key)
	}
	if !sameStrings(got, []string{"css-value: all: bogus"}) {
		t.Errorf("warnings = %v, want only the bad all value", got)
	}
}

func TestSyntax2ImportParentMedia(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.css", `p { margin-left: 33pt }`)
	write("outer.css", `@import "a.css" (min-width: 500px); p { margin-top: 9pt }`)
	write("leaf.css", `p { margin-right: 22pt }`)
	write("mid.css", `@import "leaf.css" (max-width: 200px);`)
	resolve := func(html string, env Media) (*dom.Document, *Computed) {
		t.Helper()
		doc, err := dom.Parse(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		sheets, err := ResolveSheets(doc, dir, dir, false)
		if err != nil {
			t.Fatal(err)
		}
		return doc, ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: env})
	}
	margin := func(doc *dom.Document, styles *Computed, side int) Length {
		return styles.Style(find(doc.Body, "p")).Margin[side]
	}
	pt33 := Length{Value: 33, Unit: UnitPT}
	// Issue #195: a sheet loaded with media="print" imports with
	// (min-width: 500px). Both conditions must hold (AND).
	doc, styles := resolve(`<link rel="stylesheet" href="outer.css" media="print"><p>x</p>`,
		Media{Type: "print", Width: 800, Height: 1000})
	if got := margin(doc, styles, Left); got != pt33 {
		t.Errorf("print/800: margin-left = %+v, want 33pt (both conditions hold)", got)
	}
	doc, styles = resolve(`<link rel="stylesheet" href="outer.css" media="print"><p>x</p>`,
		Media{Type: "screen", Width: 800, Height: 1000})
	if got := margin(doc, styles, Left); got == pt33 {
		t.Error("screen/800: @import applied although the parent sheet is print-only")
	}
	doc, styles = resolve(`<link rel="stylesheet" href="outer.css" media="print"><p>x</p>`,
		Media{Type: "print", Width: 400, Height: 1000})
	if got := margin(doc, styles, Left); got == pt33 {
		t.Error("print/400: @import applied although (min-width: 500px) fails")
	}
	if got := margin(doc, styles, Top); got != (Length{Value: 9, Unit: UnitPT}) {
		t.Errorf("print/400: the importing sheet's own rule = %+v, want margin-top 9pt", got)
	}
	// The same through a <style media> element.
	doc, styles = resolve(`<style media="print">@import "a.css" (min-width: 500px);</style><p>x</p>`,
		Media{Type: "screen", Width: 800, Height: 1000})
	if got := margin(doc, styles, Left); got == pt33 {
		t.Error("style media=print: @import applied on screen")
	}
	// Nested imports AND all levels: screen AND (min-width: 100px) AND
	// (max-width: 200px).
	pt22 := Length{Value: 22, Unit: UnitPT}
	doc, styles = resolve(`<style media="screen">@import "mid.css" (min-width: 100px);</style><p>x</p>`,
		Media{Type: "screen", Width: 150, Height: 100})
	if got := margin(doc, styles, Right); got != pt22 {
		t.Errorf("nested screen/150: margin-right = %+v, want 22pt", got)
	}
	doc, styles = resolve(`<style media="screen">@import "mid.css" (min-width: 100px);</style><p>x</p>`,
		Media{Type: "screen", Width: 250, Height: 100})
	if got := margin(doc, styles, Right); got == pt22 {
		t.Error("nested screen/250: leaf applied although (max-width: 200px) fails")
	}
	doc, styles = resolve(`<style media="screen">@import "mid.css" (min-width: 100px);</style><p>x</p>`,
		Media{Type: "print", Width: 150, Height: 100})
	if got := margin(doc, styles, Right); got == pt22 {
		t.Error("nested print/150: leaf applied although the outer sheet is screen-only")
	}
}
