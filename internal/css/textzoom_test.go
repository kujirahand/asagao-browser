package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestTextZoom(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="a"><p id="b">x</p><p id="c">y</p></div>`))
	if err != nil {
		t.Fatal(err)
	}
	sheet := SheetsOf([]string{`#a{font-size:10pt;line-height:20pt} #b{font-size:2em} #c{line-height:1.5;width:5rem}`})
	compute := func(z TextZoom) *Computed {
		return ComputeStylesOpts(doc, sheet, nil, ComputeOptions{Media: DefaultMedia(), Zoom: z})
	}
	div := doc.Body.Children[0]
	b, c := div.Children[0], div.Children[1]

	z := compute(TextZoom{Text: 1.5, Line: 2})
	// A nested em size is scaled once, not once per level.
	for _, tc := range []struct {
		name      string
		n         *dom.Node
		size, lhp float64
	}{{"a", div, 15, 30}, {"b", b, 30, 30}, {"text of b", b.Children[0], 30, 30}, {"c", c, 15, 0}} {
		st := z.Style(tc.n)
		if st.FontSize.Value != tc.size || st.LineHeightPt != tc.lhp || st.LineScale != 2 {
			t.Errorf("%s: size=%v lineHeightPt=%v lineScale=%v", tc.name, st.FontSize.Value, st.LineHeightPt, st.LineScale)
		}
	}
	if z.Style(c).RemBase() != compute(TextZoom{}).Style(c).RemBase() {
		t.Error("the text zoom changed the rem base")
	}
	if z.Style(b) != z.Style(b) {
		t.Error("Style returned different pointers for one node")
	}
	if st := compute(TextZoom{}).Style(b); st.FontSize.Value != 20 || st.LineScale != 0 {
		t.Errorf("zero zoom changed the style: %v %v", st.FontSize.Value, st.LineScale)
	}
}
