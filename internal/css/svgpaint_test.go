package css

import "testing"

// The SVG presentation properties parse into the computed style and
// inherit, as SVG requires (Issue #823).
func TestSVGPaintComputedAndInherited(t *testing.T) {
	doc, styles := compute(t, `<html><head><style>
		button svg { fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: bevel; fill-opacity: 0.5; }
		button { color: #123456; }
	</style></head><body><button><svg viewBox="0 0 20 20"><rect x="3" y="3" width="13" height="13"/></svg></button></body></html>`)
	rect := find(doc.Body, "rect")
	if rect == nil {
		t.Fatal("no rect element")
	}
	st := styles.Style(rect)
	if st.Fill == nil || !st.Fill.None {
		t.Errorf("fill = %+v, want none inherited from the svg rule", st.Fill)
	}
	if st.Stroke == nil || st.Stroke.Color == nil {
		t.Fatalf("stroke = %+v, want a color paint", st.Stroke)
	}
	// currentColor resolves against the element's own color, which
	// the rect inherits from the button (#123456).
	if got := *st.Stroke.Color; got.R*255 != 0x12 || got.G*255 != 0x34 || got.B*255 != 0x56 {
		t.Errorf("stroke color = %v, want #123456", got)
	}
	if st.StrokeWidth == nil || st.StrokeWidth.Value != 1.8 {
		t.Errorf("stroke-width = %v, want 1.8", st.StrokeWidth)
	}
	if st.StrokeLinecap != "round" || st.StrokeLinejoin != "bevel" {
		t.Errorf("linecap/linejoin = %q/%q, want round/bevel", st.StrokeLinecap, st.StrokeLinejoin)
	}
	if st.FillOpacity == nil || *st.FillOpacity != 0.5 {
		t.Errorf("fill-opacity = %v, want 0.5", st.FillOpacity)
	}
	if st.StrokeOpacity != nil {
		t.Errorf("stroke-opacity = %v, want nil (unspecified)", *st.StrokeOpacity)
	}
}

// A url() paint keeps its reference and its optional fallback color.
func TestSVGPaintURL(t *testing.T) {
	p, ok := parseSVGPaint("url(#Gradient1) red")
	if !ok {
		t.Fatal("parseSVGPaint(url) failed")
	}
	if p.URL != "url(#Gradient1)" || p.None {
		t.Errorf("paint = %+v, want the url reference kept verbatim", p)
	}
	if p.Color == nil || p.Color.R != 1 || p.Color.G != 0 || p.Color.B != 0 {
		t.Errorf("fallback color = %v, want red", p.Color)
	}
	if _, ok := parseSVGPaint("1px"); ok {
		t.Error("parseSVGPaint(1px) succeeded, want failure")
	}
	if !svgPaintValue("none") || !svgPaintValue("#333") || svgPaintValue("bogus") {
		t.Error("svgPaintValue disagrees with parseSVGPaint")
	}
}

// A declaration on the element itself overrides the inherited paint.
func TestSVGPaintOverride(t *testing.T) {
	doc, styles := compute(t, `<html><head><style>
		svg { fill: none; }
		rect { fill: #ff0000; }
	</style></head><body><svg viewBox="0 0 20 20"><rect x="3" y="3" width="13" height="13"/></svg></body></html>`)
	st := styles.Style(find(doc.Body, "rect"))
	if st.Fill == nil || st.Fill.None || st.Fill.Color == nil {
		t.Fatalf("fill = %+v, want the rect's own red paint", st.Fill)
	}
	if got := *st.Fill.Color; got.R != 1 || got.G != 0 || got.B != 0 {
		t.Errorf("fill color = %v, want red", got)
	}
}
