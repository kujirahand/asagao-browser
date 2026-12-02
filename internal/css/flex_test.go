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
	if s.FlexBasis == nil || *s.FlexBasis != (Length{Value: 120, Unit: UnitPX}) {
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
		{"flex:1", 1, 1, &Length{Value: 0, Unit: UnitPercent}},
		{"flex:2 0", 2, 0, &Length{Value: 0, Unit: UnitPercent}},
		{"flex:0 0 50%", 0, 0, &Length{Value: 50, Unit: UnitPercent}},
		{"flex:120px", 1, 1, &Length{Value: 120, Unit: UnitPX}},
		{"flex:1 30px", 1, 1, &Length{Value: 30, Unit: UnitPX}},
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
	if s.RowGap != (Length{Value: 8, Unit: UnitPX}) || s.ColumnGap != (Length{Value: 16, Unit: UnitPX}) {
		t.Errorf("gap = %v %v", s.RowGap, s.ColumnGap)
	}
	s = flexStyle(t, "gap:5px; row-gap:normal")
	if s.RowGap != (Length{}) || s.ColumnGap != (Length{Value: 5, Unit: UnitPX}) {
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

func TestFlexInvalidDeclarationsDropped(t *testing.T) {
	// gap is atomic: an invalid component drops the whole declaration.
	doc, styles := compute(t, `<style>p { gap: 8px; gap: 8px bogus }</style><p>x</p>`)
	ps := styles.Style(find(doc.Body, "p"))
	if ps.RowGap.Value != 8 || ps.ColumnGap.Value != 8 {
		t.Errorf("invalid gap overwrote: row=%v col=%v, want 8/8", ps.RowGap.Value, ps.ColumnGap.Value)
	}
	doc, styles = compute(t, `<style>p { gap: 8px; gap: normal }</style><p>x</p>`)
	ps = styles.Style(find(doc.Body, "p"))
	if ps.RowGap.Value != 0 || ps.ColumnGap.Value != 0 {
		t.Errorf("gap normal = %v/%v, want 0/0", ps.RowGap.Value, ps.ColumnGap.Value)
	}
	// A second basis token invalidates the flex shorthand.
	doc, styles = compute(t, `<style>p { flex: 2; flex: 1 auto 100px }</style><p>x</p>`)
	ps = styles.Style(find(doc.Body, "p"))
	if ps.FlexGrow != 2 {
		t.Errorf("double-basis flex applied: grow=%v, want 2 (unchanged)", ps.FlexGrow)
	}
	// flex-basis: content is distinct from auto.
	doc, styles = compute(t, `<style>p { flex-basis: content }</style><p>x</p>`)
	ps = styles.Style(find(doc.Body, "p"))
	if !ps.FlexBasisContent || ps.FlexBasis != nil {
		t.Errorf("basis content: content=%v basis=%v, want true/nil", ps.FlexBasisContent, ps.FlexBasis)
	}
}
