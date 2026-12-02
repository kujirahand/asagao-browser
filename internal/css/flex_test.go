package css

import "testing"

// flexStyle computes the style of the first div carrying the given inline
// style text.
func flexStyle(t *testing.T, style string) *Style {
	t.Helper()
	doc, styles := compute(t, `<body><div style="`+style+`">x</div></body>`)
	return styles.Style(find(doc.Body, "div"))
}

func TestFlexLonghands(t *testing.T) {
	s := flexStyle(t, "display:flex; flex-direction:column; flex-wrap:wrap; justify-content:space-between; align-items:center")
	if s.Display != "flex" || s.FlexDirection != "column" || s.FlexWrap != "wrap" ||
		s.JustifyContent != "space-between" || s.AlignItems != "center" {
		t.Errorf("container props = %+v", s)
	}
	if s.AlignSelf != "auto" || s.FlexGrow != 0 || s.FlexShrink != 1 || s.FlexBasis != nil {
		t.Errorf("item defaults changed: %+v", s)
	}
	s = flexStyle(t, "flex-grow:2; flex-shrink:0; flex-basis:120px; align-self:flex-end")
	if s.FlexGrow != 2 || s.FlexShrink != 0 || s.AlignSelf != "flex-end" {
		t.Errorf("item props = %+v", s)
	}
	if s.FlexBasis == nil || *s.FlexBasis != (Length{120, UnitPX}) {
		t.Errorf("basis = %v", s.FlexBasis)
	}
	s = flexStyle(t, "flex-basis:auto; justify-content:end; align-items:start")
	if s.FlexBasis != nil || s.JustifyContent != "flex-end" || s.AlignItems != "flex-start" {
		t.Errorf("keyword normalization = %+v", s)
	}
}

func TestFlexShorthand(t *testing.T) {
	tests := []struct {
		in           string
		grow, shrink float64
		basis        *Length
	}{
		{"flex:1", 1, 1, &Length{0, UnitPercent}},
		{"flex:2 0", 2, 0, &Length{0, UnitPercent}},
		{"flex:0 0 50%", 0, 0, &Length{50, UnitPercent}},
		{"flex:120px", 1, 1, &Length{120, UnitPX}},
		{"flex:1 30px", 1, 1, &Length{30, UnitPX}},
		{"flex:none", 0, 0, nil},
		{"flex:auto", 1, 1, nil},
		{"flex:initial", 0, 1, nil},
		{"flex:1 auto", 1, 1, nil},
	}
	for _, tt := range tests {
		s := flexStyle(t, tt.in)
		if s.FlexGrow != tt.grow || s.FlexShrink != tt.shrink {
			t.Errorf("%s: grow/shrink = %v/%v, want %v/%v", tt.in, s.FlexGrow, s.FlexShrink, tt.grow, tt.shrink)
		}
		if (s.FlexBasis == nil) != (tt.basis == nil) || (s.FlexBasis != nil && *s.FlexBasis != *tt.basis) {
			t.Errorf("%s: basis = %v, want %v", tt.in, s.FlexBasis, tt.basis)
		}
	}
	// An invalid shorthand leaves the previous values alone.
	s := flexStyle(t, "flex-grow:3; flex:bogus")
	if s.FlexGrow != 3 {
		t.Errorf("invalid flex overwrote grow: %v", s.FlexGrow)
	}
}

func TestGapProperties(t *testing.T) {
	s := flexStyle(t, "gap:8px 16px")
	if s.RowGap != (Length{8, UnitPX}) || s.ColumnGap != (Length{16, UnitPX}) {
		t.Errorf("gap = %v %v", s.RowGap, s.ColumnGap)
	}
	s = flexStyle(t, "gap:5px; row-gap:normal")
	if s.RowGap != (Length{}) || s.ColumnGap != (Length{5, UnitPX}) {
		t.Errorf("gap longhand = %v %v", s.RowGap, s.ColumnGap)
	}
}

func TestFlexNotInherited(t *testing.T) {
	doc, styles := compute(t, `<body><div style="display:flex; flex-direction:column; gap:9px"><p>x</p></div></body>`)
	p := styles.Style(find(doc.Body, "p"))
	if p.FlexDirection != "row" || p.RowGap != (Length{}) || p.Display == "flex" {
		t.Errorf("flex props leaked to child: %+v", p)
	}
}
