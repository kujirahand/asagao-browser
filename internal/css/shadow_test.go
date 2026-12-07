package css

import "testing"

func TestParseBoxShadow(t *testing.T) {
	one, ok := parseBoxShadow("0 0 0 3px #3969ef")
	if !ok || len(one) != 1 {
		t.Fatalf("DDG ring: %+v, %v", one, ok)
	}
	sh := one[0]
	if sh.Inset || sh.Color == nil {
		t.Fatalf("DDG ring shadow: %+v", sh)
	}
	if sh.X.Value != 0 || sh.Y.Value != 0 || sh.Blur.Value != 0 || sh.Spread.Value != 3 {
		t.Errorf("lengths = %v %v %v %v, want 0 0 0 3", sh.X, sh.Y, sh.Blur, sh.Spread)
	}
	if c := *sh.Color; c.R != 0x39/255.0 || c.G != 0x69/255.0 || c.B != 0xef/255.0 {
		t.Errorf("color = %+v, want #3969ef", c)
	}

	if ss, ok := parseBoxShadow("none"); !ok || ss != nil {
		t.Errorf("none = %+v, %v", ss, ok)
	}
	// Color first, inset last, rgba() with commas inside a list.
	two, ok := parseBoxShadow("rgba(0, 0, 0, 0.35) 1px 2px 4px, inset 0 0 6px 2px red")
	if !ok || len(two) != 2 {
		t.Fatalf("two shadows: %+v, %v", two, ok)
	}
	if two[0].Color == nil || two[0].Blur.Value != 4 {
		t.Errorf("first shadow: %+v", two[0])
	}
	if !two[1].Inset || two[1].Spread.Value != 2 {
		t.Errorf("second shadow: %+v", two[1])
	}
	// currentColor leaves Color nil.
	cc, ok := parseBoxShadow("1px 1px currentColor")
	if !ok || len(cc) != 1 || cc[0].Color != nil {
		t.Errorf("currentColor: %+v, %v", cc, ok)
	}
	for _, bad := range []string{
		"1px",                 // too few lengths
		"1px 2px 3px 4px 5px", // too many lengths
		"1px 2px -4px",        // negative blur
		"1px 2px red blue",    // two colors
		"inset inset 1px 2px", // repeated inset
		"1px 2px wobbly",      // unknown token
		"",                    // empty
	} {
		if _, ok := parseBoxShadow(bad); ok {
			t.Errorf("parseBoxShadow(%q) succeeded, want invalid", bad)
		}
	}
}

func TestBoxShadowCascade(t *testing.T) {
	doc, comp := compute(t, `<style>div { box-shadow: 1px 2px red } div { box-shadow: nope }</style><div>x</div>`)
	if st := styleOf(t, doc, comp, "div"); len(st.BoxShadows) != 1 {
		t.Fatalf("invalid later declaration dropped the value: %+v", st.BoxShadows)
	}
	doc, comp = compute(t, `<style>div { box-shadow: 1px 2px red } div { box-shadow: none }</style><div>x</div>`)
	if st := styleOf(t, doc, comp, "div"); st.BoxShadows != nil {
		t.Errorf("none did not clear: %+v", st.BoxShadows)
	}
}
