// Issue #662 stage 3 PR-4: the contain and contain-intrinsic-*
// properties — parsing and the SizeContainment aggregation.

package css

import "testing"

func TestContainParsing(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  uint8
	}{
		{"size", "size", containSize},
		{"inline-size", "inline-size", containInlineSize},
		{"layout paint", "layout paint", containLayout | containPaint},
		{"strict", "strict", containSize | containLayout | containStyle | containPaint},
		{"content", "content", containLayout | containStyle | containPaint},
		{"none", "none", 0},
		{"size layout", "size layout", containSize | containLayout},
		{"duplicate", "size size", 0},
		{"size and inline-size", "size inline-size", 0},
		{"unknown", "bogus", 0},
		{"none with size", "none size", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc, c := cqCompute(t, `<style>div { contain: `+tc.value+`; }</style><div></div>`)
			style := c.Style(find(doc.Body, "div"))
			if style.Contain != tc.want {
				t.Errorf("Contain = %d, want %d", style.Contain, tc.want)
			}
		})
	}
}

func TestContainIntrinsicParsing(t *testing.T) {
	tests := []struct {
		name     string
		property string
		value    string
		wantW    *Length
		wantH    *Length
	}{
		{"width", "contain-intrinsic-width", "100px", &Length{Value: 100, Unit: UnitPX}, nil},
		{"width none", "contain-intrinsic-width", "none", nil, nil},
		{"width auto", "contain-intrinsic-width", "auto 100px", &Length{Value: 100, Unit: UnitPX}, nil},
		{"width auto tab", "contain-intrinsic-width", "auto\t100px", &Length{Value: 100, Unit: UnitPX}, nil},
		{"width auto newline", "contain-intrinsic-width", "auto\n100px", &Length{Value: 100, Unit: UnitPX}, nil},
		{"size auto tab", "contain-intrinsic-size", "auto\t100px 200px", &Length{Value: 100, Unit: UnitPX}, &Length{Value: 200, Unit: UnitPX}},
		{"width auto invalid", "contain-intrinsic-width", "auto", nil, nil},
		{"width negative invalid", "contain-intrinsic-width", "-5px", nil, nil},
		{"width bogus invalid", "contain-intrinsic-width", "bogus", nil, nil},
		{"size two values", "contain-intrinsic-size", "300px 200px", &Length{Value: 300, Unit: UnitPX}, &Length{Value: 200, Unit: UnitPX}},
		{"size one value", "contain-intrinsic-size", "150px", &Length{Value: 150, Unit: UnitPX}, &Length{Value: 150, Unit: UnitPX}},
		{"size none width", "contain-intrinsic-size", "none 200px", nil, &Length{Value: 200, Unit: UnitPX}},
		{"size auto width", "contain-intrinsic-size", "auto 100px 200px", &Length{Value: 100, Unit: UnitPX}, &Length{Value: 200, Unit: UnitPX}},
		{"size too many values", "contain-intrinsic-size", "1px 2px 3px", nil, nil},
		{"logical inline", "contain-intrinsic-inline-size", "120px", &Length{Value: 120, Unit: UnitPX}, nil},
		{"logical block", "contain-intrinsic-block-size", "80px", nil, &Length{Value: 80, Unit: UnitPX}},
	}

	check := func(t *testing.T, name string, got, want *Length) {
		t.Helper()
		if (got == nil) != (want == nil) {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
		if got != nil && (got.Value != want.Value || got.Unit != want.Unit) {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc, c := cqCompute(t, `<style>div { `+tc.property+`: `+tc.value+`; }</style><div></div>`)
			style := c.Style(find(doc.Body, "div"))
			check(t, "ContainIntrinsicW", style.ContainIntrinsicW, tc.wantW)
			check(t, "ContainIntrinsicH", style.ContainIntrinsicH, tc.wantH)
		})
	}
}

func TestContainSizeContainment(t *testing.T) {
	tests := []struct {
		name         string
		tag          string
		style        string
		wantInline   bool
		wantBlock    bool
		wantEligible bool
	}{
		{"contain size", "div", "contain:size", true, true, false},
		{"contain inline-size", "div", "contain:inline-size", true, false, false},
		{"contain strict", "div", "contain:strict", true, true, false},
		{"contain content", "div", "contain:content", false, false, false},
		{"contain layout paint", "div", "contain:layout paint", false, false, false},
		{"container and contain size", "div", "container-type:inline-size;contain:size", true, true, true},
		{"container and contain inline-size", "div", "container-type:inline-size;contain:inline-size", true, false, true},
		{"replaced element", "img", "contain:size", false, false, false},
		{"intrinsic size alone", "div", "contain-intrinsic-width:100px", false, false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc, c := cqCompute(t, `<style>`+tc.tag+` { `+tc.style+`; }</style><`+tc.tag+`></`+tc.tag+`>`)
			node := find(doc.Body, tc.tag)
			style := c.Style(node)
			inline, block := c.SizeContainment(node, style)

			if inline != tc.wantInline || block != tc.wantBlock {
				t.Errorf("SizeContainment = (%v, %v), want (%v, %v)", inline, block, tc.wantInline, tc.wantBlock)
			}
			if got := c.ContainerEligible(node, style); got != tc.wantEligible {
				t.Errorf("ContainerEligible = %v, want %v", got, tc.wantEligible)
			}
		})
	}
}

func TestContainIntrinsicCalcWithSpaces(t *testing.T) {
	doc, c := cqCompute(t, `<style>div { contain-intrinsic-width: calc(100px - 10px); }</style><div></div>`)
	if st := c.Style(find(doc.Body, "div")); st.ContainIntrinsicW == nil {
		t.Fatal("ContainIntrinsicW is nil")
	}
}
