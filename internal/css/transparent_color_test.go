package css

import "testing"

// transparent is the <color> keyword for rgba(0, 0, 0, 0), so it parses
// as a fully transparent color wherever a color is accepted (Issue #637).
func TestParseColorTransparent(t *testing.T) {
	want, ok := ParseColor("rgba(0, 0, 0, 0)")
	if !ok {
		t.Fatal("rgba(0, 0, 0, 0) did not parse")
	}
	for _, in := range []string{"transparent", "TRANSPARENT", " Transparent "} {
		c, ok := ParseColor(in)
		if !ok {
			t.Errorf("ParseColor(%q) failed", in)
			continue
		}
		if c != want {
			t.Errorf("ParseColor(%q) = %+v, want %+v (rgba(0, 0, 0, 0))", in, c, want)
		}
		if c.Alpha() != 0 {
			t.Errorf("ParseColor(%q).Alpha() = %v, want 0", in, c.Alpha())
		}
		if c.IsCurrentColor() {
			t.Errorf("ParseColor(%q) is currentColor", in)
		}
	}
}

// A transparent border color is an explicit color with alpha 0, through
// the border shorthands and the border-color longhands alike.
func TestBorderColorTransparent(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { border: 1px solid transparent }
.b { border-color: transparent }
.c { border-top: 2px dashed transparent }
.d { border-left-color: transparent }
</style><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div>`)
	tests := []struct {
		class string
		sides []int
	}{
		{"a", []int{Top, Right, Bottom, Left}},
		{"b", []int{Top, Right, Bottom, Left}},
		{"c", []int{Top}},
		{"d", []int{Left}},
	}
	for _, tt := range tests {
		st := cs.Style(findClass(doc.Body, tt.class))
		for _, i := range tt.sides {
			if !st.BorderColorSet(i) {
				t.Errorf(".%s side %d: BorderColorSet = false, want true", tt.class, i)
			}
			if a := st.BorderColor[i].Alpha(); a != 0 {
				t.Errorf(".%s side %d: border color %+v alpha = %v, want 0", tt.class, i, st.BorderColor[i], a)
			}
		}
	}
	a := cs.Style(findClass(doc.Body, "a"))
	if a.BorderStyle[Top] != "solid" || a.BorderWidth[Top].Value != 1 {
		t.Errorf(".a top = %q %+v, want solid 1px", a.BorderStyle[Top], a.BorderWidth[Top])
	}
	// The other sides of .c and .d keep the default (unset) color.
	if c := cs.Style(findClass(doc.Body, "c")); c.BorderColorSet(Bottom) {
		t.Error(".c bottom: BorderColorSet = true, want false")
	}
	if d := cs.Style(findClass(doc.Body, "d")); d.BorderColorSet(Right) {
		t.Error(".d right: BorderColorSet = true, want false")
	}
}

// A gradient stop still rejects the transparent keyword (stops are
// interpolated non-premultiplied, so it would fade through black).
func TestGradientStopTransparentRejected(t *testing.T) {
	for _, v := range []string{
		"linear-gradient(red, transparent)",
		"radial-gradient(TRANSPARENT, red)",
		"conic-gradient(red, transparent 50%)",
	} {
		if _, ok := parseGradient(v); ok {
			t.Errorf("parseGradient(%q) accepted a transparent stop", v)
		}
	}
	if _, ok := parseGradient("linear-gradient(red, rgba(255, 0, 0, 0))"); !ok {
		t.Error("parseGradient rejected an rgba() stop with alpha 0")
	}
}

// color: transparent is a real color with alpha 0 (not currentColor),
// and a border that takes the element's color resolves to it.
func TestTransparentColorProperty(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { color: transparent }
.b { color: transparent; border: 1px solid }
</style><div class="a"></div><div class="b"></div>`)
	a := cs.Style(findClass(doc.Body, "a"))
	if a.Color.Alpha() != 0 {
		t.Errorf(".a color = %+v, want alpha 0", a.Color)
	}
	if a.Color.IsCurrentColor() {
		t.Error(".a color is currentColor, want transparent black")
	}
	b := cs.Style(findClass(doc.Body, "b"))
	for i := 0; i < 4; i++ {
		if b.BorderColor[i].Alpha() != 0 {
			t.Errorf(".b border color side %d = %+v, want alpha 0 (resolved from color)", i, b.BorderColor[i])
		}
		if !b.BorderStyleSet(i) {
			t.Errorf(".b border style side %d: BorderStyleSet = false, want true", i)
		}
	}
	// An explicit border: none sets the style (to none) on every side.
	doc2, cs2 := compute(t, `<style>.c { border: none }</style><div class="c"></div>`)
	c := cs2.Style(findClass(doc2.Body, "c"))
	for i := 0; i < 4; i++ {
		if !c.BorderStyleSet(i) || c.BorderStyle[i] != "none" {
			t.Errorf(".c side %d: style %q set=%v, want none/true", i, c.BorderStyle[i], c.BorderStyleSet(i))
		}
	}
	// The default style has no explicit border style.
	doc3, cs3 := compute(t, `<div class="d"></div>`)
	if d := cs3.Style(findClass(doc3.Body, "d")); d.BorderStyleSet(Top) {
		t.Error(".d: BorderStyleSet = true, want false for the default style")
	}
}

// background-color: transparent still means no background (nil), now
// that ParseColor accepts the keyword too.
func TestBackgroundTransparentStillClears(t *testing.T) {
	doc, cs := compute(t, `<style>
div { background-color: red }
.a { background-color: transparent }
.b { background: transparent }
.c { background: transparent url(a.png) }
</style><div class="a"></div><div class="b"></div><div class="c"></div>`)
	for _, class := range []string{"a", "b", "c"} {
		if bg := cs.Style(findClass(doc.Body, class)).BackgroundColor; bg != nil {
			t.Errorf(".%s background color = %+v, want nil", class, *bg)
		}
	}
}
