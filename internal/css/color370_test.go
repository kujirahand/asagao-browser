package css

import "testing"

// Issue #370, stage 1: light-dark(), system colors, calc() in color
// components, "none" in the hue position, and strict background-color
// values.

func mustParseColor(t *testing.T, s string) Color {
	t.Helper()
	c, ok := ParseColor(s)
	if !ok {
		t.Fatalf("ParseColor(%q) failed", s)
	}
	return c
}

func TestLightDark(t *testing.T) {
	red := mustParseColor(t, "red")
	tests := []struct {
		in   string
		want Color
	}{
		{"light-dark(red, blue)", red},
		{"light-dark(#123456, #ffffff)", mustParseColor(t, "#123456")},
		{"light-dark(rgb(1, 2, 3), blue)", mustParseColor(t, "rgb(1, 2, 3)")},
		{"light-dark(light-dark(red, green), blue)", red},
		{"light-dark(color-mix(in srgb, red, blue), green)", mustParseColor(t, "color-mix(in srgb, red, blue)")},
		{"light-dark(currentColor, blue)", CurrentColor},
		{"LIGHT-DARK(RED, BLUE)", red},
	}
	for _, tt := range tests {
		if got := mustParseColor(t, tt.in); got != tt.want {
			t.Errorf("ParseColor(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	// Both arguments must be valid colors, and there must be exactly two.
	for _, bad := range []string{
		"light-dark(red, nope)", "light-dark(nope, blue)",
		"light-dark(red)", "light-dark(red, blue, green)", "light-dark()",
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestLightDarkThroughCascade(t *testing.T) {
	doc, cs := compute(t, `<style>:root { --c: light-dark(#111111, #eeeeee) } p { background-color: var(--c) }</style><p>x</p>`)
	if got := cs.Style(find(doc.Body, "p")).BackgroundColor; got == nil || *got != mustParseColor(t, "#111111") {
		t.Errorf("var() light-dark background = %v, want #111111", got)
	}
	doc, cs = compute(t, `<p style="background-color: light-dark(red, blue)">x</p>`)
	if got := cs.Style(find(doc.Body, "p")).BackgroundColor; got == nil || *got != mustParseColor(t, "red") {
		t.Errorf("inline light-dark background = %v, want red", got)
	}
}

func TestSystemColors(t *testing.T) {
	tests := map[string]uint32{
		"canvas": 0xffffff, "canvastext": 0x000000,
		"buttonface": 0xf0f0f0, "buttontext": 0x000000, "buttonborder": 0x767676,
		"field": 0xffffff, "fieldtext": 0x000000,
		"highlight": 0x3390ff, "highlighttext": 0xffffff,
		"linktext": 0x0000ee, "visitedtext": 0x551a8b, "activetext": 0xff0000,
		"graytext": 0x6d6d6d,
		"mark":     0xffff00, "marktext": 0x000000,
		"accentcolor": 0x0078d4, "accentcolortext": 0xffffff,
		"selecteditem": 0x3390ff, "selecteditemtext": 0xffffff,
	}
	for name, hex := range tests {
		want := rgb8(int(hex>>16), int(hex>>8&0xff), int(hex&0xff))
		if got := mustParseColor(t, name); got != want {
			t.Errorf("ParseColor(%q) = %+v, want %+v (#%06x)", name, got, want, hex)
		}
	}
	// Keywords are case-insensitive (ParseColor lowercases its input).
	if got := mustParseColor(t, "ButtonFace"); got != mustParseColor(t, "#f0f0f0") {
		t.Errorf("ButtonFace = %+v, want #f0f0f0 (the UA button background)", got)
	}
	doc, cs := compute(t, `<p style="background-color: Canvas; color: CanvasText">x</p>`)
	st := cs.Style(find(doc.Body, "p"))
	if st.BackgroundColor == nil || *st.BackgroundColor != mustParseColor(t, "#ffffff") {
		t.Errorf("Canvas background = %v, want white", st.BackgroundColor)
	}
	if st.Color != mustParseColor(t, "#000000") {
		t.Errorf("CanvasText color = %+v, want black", st.Color)
	}
}

func TestCalcInColorComponents(t *testing.T) {
	tests := []struct {
		in   string
		want Color
	}{
		{"rgb(calc(255), 0, 0)", mustParseColor(t, "rgb(255, 0, 0)")},
		{"rgb(calc(255 / 2), 0, 0)", mustParseColor(t, "rgb(127.5, 0, 0)")},
		{"rgb(calc(100%), 0%, 0%)", mustParseColor(t, "rgb(100%, 0%, 0%)")},
		{"rgb(min(255, 128), 0, 0)", mustParseColor(t, "rgb(128, 0, 0)")},
		{"rgb(255 0 0 / calc(0.5))", mustParseColor(t, "rgb(255 0 0 / 0.5)")},
		{"rgb(255 0 0 / calc(50%))", mustParseColor(t, "rgb(255 0 0 / 50%)")},
		{"rgb(min(100%, 50%) 0% 0%)", mustParseColor(t, "rgb(50% 0% 0%)")},
		{"hsl(calc(120) 100% 50%)", mustParseColor(t, "hsl(120 100% 50%)")},
		{"hsl(calc(240) calc(100%) calc(50%))", mustParseColor(t, "hsl(240 100% 50%)")},
		{"hwb(calc(120) 0% 0%)", mustParseColor(t, "hwb(120 0% 0%)")},
		{"lab(calc(54.29) 80.8 69.89)", mustParseColor(t, "lab(54.29 80.8 69.89)")},
		{"oklch(0.7 0.1 calc(180))", mustParseColor(t, "oklch(0.7 0.1 180)")},
		{"rgba(0, 0, 0, calc(0.25))", mustParseColor(t, "rgba(0, 0, 0, 0.25)")},
	}
	for _, tt := range tests {
		got, ok := ParseColor(tt.in)
		if !ok {
			t.Errorf("ParseColor(%q) failed, want %+v", tt.in, tt.want)
			continue
		}
		if !near(got.R, tt.want.R) || !near(got.G, tt.want.G) || !near(got.B, tt.want.B) || !near(got.Alpha(), tt.want.Alpha()) {
			t.Errorf("ParseColor(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	// Length terms and angle units have no meaning in a color component,
	// and a percentage is not a hue. A length term stays a length even
	// when its coefficient cancels to zero (calc(1px - 1px), calc(0px)).
	for _, bad := range []string{
		"rgb(calc(1px), 0, 0)", "rgb(calc(1em), 0, 0)",
		"rgb(255 0 0 / calc(1px))",
		"rgb(calc(1px - 1px) 0 0)", "rgb(calc(0px) 0 0)", "rgb(calc(0 * 1px) 0 0)",
		"rgba(0, 0, 0, calc(1px - 1px))",
		"hsl(calc(0.5turn) 100% 50%)", "hsl(calc(50%) 100% 50%)",
		"hsl(120 calc(1) 50%)", // a bare-number calc is not a percentage
	} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestHueNone(t *testing.T) {
	if got := mustParseColor(t, "hsl(none none none)"); got != mustParseColor(t, "hsl(0 0% 0%)") {
		t.Errorf("hsl(none none none) = %+v, want black", got)
	}
	if got := mustParseColor(t, "hwb(none 0% 0%)"); got != mustParseColor(t, "hwb(0 0% 0%)") {
		t.Errorf("hwb(none 0%% 0%%) = %+v, want red", got)
	}
	if got, want := mustParseColor(t, "lch(50% 20 none)"), mustParseColor(t, "lch(50% 20 0)"); got != want {
		t.Errorf("lch hue none = %+v, want %+v", got, want)
	}
	if got, want := mustParseColor(t, "oklch(0.5 0.1 none)"), mustParseColor(t, "oklch(0.5 0.1 0)"); got != want {
		t.Errorf("oklch hue none = %+v, want %+v", got, want)
	}
}

func TestBackgroundColorStrictValues(t *testing.T) {
	bg := func(src string) *Color {
		doc, cs := compute(t, src)
		return cs.Style(find(doc.Body, "p")).BackgroundColor
	}
	// An invalid value drops the whole declaration: the color from the
	// earlier valid declaration survives.
	green := mustParseColor(t, "green")
	for _, bad := range []string{"red blue", "red bogus", "bogus red", "red url(x.png)", "transparent junk"} {
		src := `<style>p { background-color: green } p { background-color: ` + bad + ` }</style><p>x</p>`
		if got := bg(src); got == nil || *got != green {
			t.Errorf("background-color: %s after green = %v, want green kept", bad, got)
		}
		if supported["background-color"](bad) {
			t.Errorf("lint check accepts background-color: %s, want it to agree with the cascade", bad)
		}
	}
	// A single valid value still applies, including the new color forms.
	if got := bg(`<p style="background-color: red">x</p>`); got == nil || *got != mustParseColor(t, "red") {
		t.Errorf("single red = %v", got)
	}
	if got := bg(`<p style="background-color: light-dark(red, blue)">x</p>`); got == nil || *got != mustParseColor(t, "red") {
		t.Errorf("light-dark = %v, want red", got)
	}
	// transparent and none still clear (none is a documented extension).
	for _, v := range []string{"transparent", "none"} {
		src := `<style>p { background-color: green } p { background-color: ` + v + ` }</style><p>x</p>`
		if got := bg(src); got != nil {
			t.Errorf("background-color: %s = %v, want cleared", v, got)
		}
	}
	// The background shorthand was already strict through
	// backgroundValue; an invalid shorthand leaves earlier longhands alone.
	src := `<style>p { background-color: green } p { background: red bogus }</style><p>x</p>`
	if got := bg(src); got == nil || *got != green {
		t.Errorf("background: red bogus after green = %v, want green kept", got)
	}
	src = `<style>p { background-color: green } p { background: blue }</style><p>x</p>`
	if got := bg(src); got == nil || *got != mustParseColor(t, "blue") {
		t.Errorf("background: blue after green = %v, want blue", got)
	}
}
