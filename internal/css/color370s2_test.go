package css

import (
	"math"
	"testing"
)

func nearTol(a, b, tol float64) bool { return math.Abs(a-b) < tol }

// Issue #370 stage 2: color(), relative colors, and color-mix() in
// the non-sRGB spaces. Expected values were computed independently
// from the CSS Color 4 matrices (and cross-checked against the
// reference values in the spec examples), not copied from the
// implementation's output.

func TestColorFuncPredefinedSpaces(t *testing.T) {
	checkColor(t, "color(srgb 1 0 0)", 1, 0, 0, 1, 1e-9)
	checkColor(t, "color(srgb 50% 0% 0% / 50%)", 0.5, 0, 0, 0.5, 1e-9)
	checkColor(t, "color(srgb none none none)", 0, 0, 0, 1, 1e-9)
	// srgb-linear is gamma-encoded on the way out.
	checkColor(t, "color(srgb-linear 0.25 0.5 0.75)", 0.537099, 0.735357, 0.880825, 1, 1e-4)
	// display-p3 primaries clip to the sRGB primaries; a mid color
	// lands inside the gamut and pins the matrix.
	checkColor(t, "color(display-p3 1 0 0)", 1, 0, 0, 1, 1e-9)
	checkColor(t, "color(display-p3 0.25 0.5 0.75)", 0.124076, 0.507346, 0.771127, 1, 1e-4)
	checkColor(t, "color(display-p3-linear 0.1 0.3 0.6)", 0.260096, 0.591234, 0.817210, 1, 1e-4)
	checkColor(t, "color(a98-rgb 0.2 0.4 0.6)", 0, 0.400621, 0.612559, 1, 1e-3)
	checkColor(t, "color(prophoto-rgb 0.3 0.5 0.7)", 0, 0.606331, 0.777502, 1, 1e-3)
	checkColor(t, "color(rec2020 0.25 0.5 0.75)", 0, 0.565528, 0.799510, 1, 1e-3)
	checkColor(t, "color(xyz 0.25 0.4 0.1)", 0.417450, 0.743356, 0.215123, 1, 1e-4)
	checkColor(t, "color(xyz-d65 0.5 0.5 0.5)", 0.799209, 0.718060, 0.704423, 1, 1e-4)
	checkColor(t, "color(xyz-d50 0.5 0.5 0.5)", 0.743884, 0.725692, 0.811893, 1, 1e-4)
	// Percentages in color() are fractions of 1.
	checkColor(t, "color(display-p3 25% 50% 75%)", 0.124076, 0.507346, 0.771127, 1, 1e-4)
	for _, bad := range []string{
		"color(foo 1 0 0)", "color(srgb 1 0)", "color(srgb 1 0 0 0)",
		"color(srgb 1 0 0 / )", "color(1 0 0)",
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestRelativeColors(t *testing.T) {
	checkColor(t, "rgb(from red r g b)", 1, 0, 0, 1, 1e-9)
	// Channel keywords may be reordered.
	checkColor(t, "rgb(from #336699 b g r)", 0.6, 0.4, 0.2, 1, 1e-9)
	// calc() may reference channels: b of #336699 is 0.6, halved in
	// the 0..255 scale gives 0.3.
	checkColor(t, "rgb(from #336699 r g calc(b * 0.5))", 0.2, 0.4, 0.3, 1, 1e-6)
	// An omitted alpha keeps the origin's alpha.
	checkColor(t, "rgb(from rgba(255, 0, 0, 0.4) r g b)", 1, 0, 0, 0.4, 1e-9)
	checkColor(t, "rgb(from red r g b / 0.5)", 1, 0, 0, 0.5, 1e-9)
	checkColor(t, "rgb(from rgba(255, 0, 0, 0.4) r g b / alpha)", 1, 0, 0, 0.4, 1e-9)
	checkColor(t, "rgb(from rgba(255, 0, 0, 0.4) r g b / calc(alpha * 0.5))", 1, 0, 0, 0.2, 1e-9)
	// Percentage channels of a relative color also accept bare
	// numbers, read as the percentage value (CSS Color 5), and
	// channel keywords inside calc() are numbers in that scale.
	checkColor(t, "hsl(from red h 50 50)", 0.75, 0.25, 0.25, 1, 1e-9)
	checkColor(t, "hsl(from red h calc(s - 20) l)", 0.9, 0.1, 0.1, 1, 1e-9)
	checkColor(t, "hwb(from red h 50 0)", 1, 0.5, 0.5, 1, 1e-9)
	// Any CSS whitespace may follow "from".
	checkColor(t, "rgb(from\nred r g b)", 1, 0, 0, 1, 1e-9)
	// The origin is converted to the function's space first.
	checkColor(t, "hsl(from red h s l)", 1, 0, 0, 1, 1e-9)
	checkColor(t, "hsl(from hsl(120 100% 25%) h s calc(l * 0.5))", 0, 0.25, 0, 1, 1e-9)
	checkColor(t, "oklch(from oklch(0.7 0.1 180) l c calc(h + 90))", 0.525821, 0.609075, 0.867245, 1, 2e-3)
	// A relative color that re-emits every channel equals the
	// absolute form, in every space.
	for _, fn := range []string{"lab", "lch", "oklab", "oklch", "hwb"} {
		abs := "lab(50 20 -30)"
		if fn == "lch" || fn == "oklch" {
			abs = fn + "(0.5 0.1 200)"
			if fn == "lch" {
				abs = "lch(50 40 200)"
			}
		}
		if fn == "oklab" {
			abs = "oklab(0.5 0.1 -0.05)"
		}
		if fn == "hwb" {
			abs = "hwb(200 10% 20%)"
		}
		names := map[string]string{
			"lab": "l a b", "lch": "l c h", "oklab": "l a b", "oklch": "l c h", "hwb": "h w b",
		}
		want, ok := ParseColor(abs)
		if !ok {
			t.Fatalf("ParseColor(%q) failed", abs)
		}
		got, ok := ParseColor(fn + "(from " + abs + " " + names[fn] + ")")
		if !ok {
			t.Errorf("ParseColor(relative %s) failed", fn)
			continue
		}
		// The round trip goes through XYZ / LMS matrix inverses, so
		// it is pinned to 1e-4 rather than near()'s 1e-6.
		const tol = 1e-4
		if !nearTol(got.R, want.R, tol) || !nearTol(got.G, want.G, tol) || !nearTol(got.B, want.B, tol) || !nearTol(got.A, want.A, tol) {
			t.Errorf("%s relative = %+v, want %+v", fn, got, want)
		}
	}
	for _, bad := range []string{
		"rgb(from currentColor r g b)", "rgb(from nope r g b)",
		"rgb(from red r g)", "rgb(from red r g b x)", "hsl(from red x s l)",
		"rgb(red r g b)", "lab(from red l a)",
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestColorMixOtherSpaces(t *testing.T) {
	// Oklab midpoint of red and blue (spec reference values).
	checkColor(t, "color-mix(in oklab, red, blue)", 0.550441, 0.325621, 0.636501, 1, 1e-3)
	// Percentage normalization matches the srgb rules.
	checkColor(t, "color-mix(in oklab, red 20%, blue 20%)", 0.550441, 0.325621, 0.636501, 0.4, 1e-3)
	// Alpha premultiplies the non-hue channels.
	checkColor(t, "color-mix(in oklab, rgba(255, 0, 0, 0.5), blue)", 0.396310, 0.304690, 0.761275, 0.75, 1e-3)
	// Lab (D50) midpoint of red and blue: red is (54.29, 80.81, 69.89),
	// blue is (29.57, 68.29, -112.02).
	checkColor(t, "color-mix(in lab, red, blue)", 0.756872, 0, 0.533955, 1, 1e-3)
	// Oklch midpoint with the shorter hue arc.
	checkColor(t, "color-mix(in oklch, red, blue)", 0.729906, 0, 0.760083, 1, 2e-3)
	// Hue methods: red is 0deg, blue is 240deg.
	checkColor(t, "color-mix(in hsl, red, blue)", 1, 0, 1, 1, 1e-9)            // shorter: midpoint 300deg
	checkColor(t, "color-mix(in hsl longer hue, red, blue)", 0, 1, 0, 1, 1e-9) // longer: midpoint 120deg
	checkColor(t, "color-mix(in hsl increasing hue, red, blue)", 0, 1, 0, 1, 1e-9)
	checkColor(t, "color-mix(in hsl decreasing hue, red, blue)", 1, 0, 1, 1, 1e-9)
	// HWB follows the same hue rules.
	checkColor(t, "color-mix(in hwb, red, blue)", 1, 0, 1, 1, 1e-9)
	checkColor(t, "color-mix(in hwb longer hue, red, blue)", 0, 1, 0, 1, 1e-9)
	// A powerless hue (white has no saturation) takes the other
	// color's hue: hsl(240, 50%, 75%).
	checkColor(t, "color-mix(in hsl, white, blue)", 0.625, 0.625, 0.875, 1, 1e-9)
	// Mixing a hue with itself keeps the hue even for longer.
	checkColor(t, "color-mix(in hsl longer hue, red, red)", 1, 0, 0, 1, 1e-9)
	for _, bad := range []string{
		"color-mix(in hsl sideways hue, red, blue)",
		"color-mix(in srgb longer hue, red, blue)",
		"color-mix(in xyz, red, blue)",
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}
