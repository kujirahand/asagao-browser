package css

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func styleOf(t *testing.T, doc *dom.Document, comp *Computed, tag string) *Style {
	t.Helper()
	var found *Style
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == tag && found == nil {
			found = comp.Style(n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	if found == nil {
		t.Fatalf("no <%s> found", tag)
	}
	return found
}

func TestPositionParsing(t *testing.T) {
	doc, comp := compute(t, `<div style="position:absolute; left:10px; top:-5px; right:auto">x</div>`)
	st := styleOf(t, doc, comp, "div")
	if st.Position != "absolute" {
		t.Errorf("Position = %q, want absolute", st.Position)
	}
	if st.Inset[Left] == nil || st.Inset[Left].Value != 10 {
		t.Errorf("Inset[Left] = %v, want 10px", st.Inset[Left])
	}
	if st.Inset[Top] == nil || st.Inset[Top].Value != -5 {
		t.Errorf("Inset[Top] = %v, want -5px (negatives allowed)", st.Inset[Top])
	}
	if st.Inset[Right] != nil {
		t.Errorf("Inset[Right] = %v, want nil for auto", st.Inset[Right])
	}
	if st.Inset[Bottom] != nil {
		t.Errorf("Inset[Bottom] = %v, want nil (unset)", st.Inset[Bottom])
	}
}

func TestPositionDefaultsAndSticky(t *testing.T) {
	doc, comp := compute(t, `<div>x</div><span style="position:sticky; top:1px">y</span>`)
	st := styleOf(t, doc, comp, "div")
	if st.Position != "static" {
		t.Errorf("default Position = %q, want static", st.Position)
	}
	sp := styleOf(t, doc, comp, "span")
	if sp.Position != "sticky" {
		t.Errorf("sticky Position = %q, want sticky", sp.Position)
	}
	if sp.Inset[Top] == nil {
		t.Error("top should still parse next to a position value")
	}
}

func TestZIndexParsing(t *testing.T) {
	doc, comp := compute(t, `<div style="position:absolute; z-index:-3">x</div>`)
	st := styleOf(t, doc, comp, "div")
	if st.ZIndexAuto || st.ZIndex != -3 {
		t.Errorf("z-index:-3 = %d (auto %v), want -3, not auto", st.ZIndex, st.ZIndexAuto)
	}
	doc2, comp2 := compute(t, `<div style="z-index:auto">x</div><span style="z-index:1px">y</span>`)
	st2 := styleOf(t, doc2, comp2, "div")
	if !st2.ZIndexAuto {
		t.Error("z-index:auto should set ZIndexAuto")
	}
	sp := styleOf(t, doc2, comp2, "span")
	if !sp.ZIndexAuto {
		t.Error("z-index:1px is invalid and should leave the value auto")
	}
}

func TestInsetShorthand(t *testing.T) {
	doc, comp := compute(t, `<div style="inset: 1px auto 2px">x</div>`)
	st := styleOf(t, doc, comp, "div")
	if st.Inset[Top] == nil || st.Inset[Top].Value != 1 {
		t.Errorf("Inset[Top] = %v, want 1px", st.Inset[Top])
	}
	if st.Inset[Right] != nil || st.Inset[Left] != nil {
		t.Errorf("Inset[Right/Left] = %v/%v, want nil for auto", st.Inset[Right], st.Inset[Left])
	}
	if st.Inset[Bottom] == nil || st.Inset[Bottom].Value != 2 {
		t.Errorf("Inset[Bottom] = %v, want 2px", st.Inset[Bottom])
	}

	doc2, comp2 := compute(t, `<div style="inset: 1px bogus">x</div>`)
	st2 := styleOf(t, doc2, comp2, "div")
	for i, l := range st2.Inset {
		if l != nil {
			t.Errorf("invalid inset set Inset[%d] = %v, want all nil", i, l)
		}
	}
}

func TestPositionPercentAndCalc(t *testing.T) {
	doc, comp := compute(t, `<div style="position:fixed; left:50%; top:calc(10px + 5%)">x</div>`)
	st := styleOf(t, doc, comp, "div")
	if st.Position != "fixed" {
		t.Errorf("Position = %q, want fixed", st.Position)
	}
	if st.Inset[Left] == nil || !st.Inset[Left].HasPercent() {
		t.Errorf("Inset[Left] = %v, want a percentage length", st.Inset[Left])
	}
	if st.Inset[Top] == nil || st.Inset[Top].Unit != UnitCalc {
		t.Errorf("Inset[Top] = %+v, want a calc length", st.Inset[Top])
	}
}
