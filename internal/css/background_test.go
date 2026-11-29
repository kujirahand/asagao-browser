package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/warn"
)

func TestBackgroundLonghands(t *testing.T) {
	doc, cs := compute(t, `<style>
div { background-image: url("Img.PNG"); background-repeat: no-repeat; background-position: right bottom; background-size: cover }
p { background-image: none }
span { background-repeat: repeat-x; background-position: 10px; background-size: 50% auto }
i { background-position: 4px top; background-size: contain }
b { background-repeat: repeat no-repeat; background-position: center; background-size: auto 20px }
</style><div></div><p></p><span></span><i></i><b></b>`)
	d := cs.Style(find(doc.Body, "div"))
	if d.BackgroundImage != "Img.PNG" || d.BackgroundRepeatX || d.BackgroundRepeatY {
		t.Errorf("div image/repeat = %q %v %v", d.BackgroundImage, d.BackgroundRepeatX, d.BackgroundRepeatY)
	}
	if d.BackgroundPosX.Value != 100 || d.BackgroundPosY.Value != 100 || d.BackgroundSize != BgSizeCover {
		t.Errorf("div position/size = %+v %+v %d", d.BackgroundPosX, d.BackgroundPosY, d.BackgroundSize)
	}
	if cs.Style(find(doc.Body, "p")).BackgroundImage != "" {
		t.Error("background-image: none should clear the image")
	}
	sp := cs.Style(find(doc.Body, "span"))
	if !sp.BackgroundRepeatX || sp.BackgroundRepeatY || sp.BackgroundPosX.Value != 10 || sp.BackgroundPosY.Value != 50 {
		t.Errorf("span = repeat %v %v pos %+v %+v", sp.BackgroundRepeatX, sp.BackgroundRepeatY, sp.BackgroundPosX, sp.BackgroundPosY)
	}
	if sp.BackgroundSize != BgSizeLengths || sp.BackgroundSizeWAuto || !sp.BackgroundSizeHAuto || sp.BackgroundSizeW.Value != 50 {
		t.Errorf("span size = %d %+v auto %v %v", sp.BackgroundSize, sp.BackgroundSizeW, sp.BackgroundSizeWAuto, sp.BackgroundSizeHAuto)
	}
	it := cs.Style(find(doc.Body, "i"))
	if it.BackgroundPosX.Unit != UnitPX || it.BackgroundPosX.Value != 4 || it.BackgroundPosY.Value != 0 || it.BackgroundSize != BgSizeContain {
		t.Errorf("i = %+v %+v size %d", it.BackgroundPosX, it.BackgroundPosY, it.BackgroundSize)
	}
	bo := cs.Style(find(doc.Body, "b"))
	if !bo.BackgroundRepeatX || bo.BackgroundRepeatY || bo.BackgroundPosX.Value != 50 || bo.BackgroundPosY.Value != 50 {
		t.Errorf("b repeat/pos = %v %v %+v %+v", bo.BackgroundRepeatX, bo.BackgroundRepeatY, bo.BackgroundPosX, bo.BackgroundPosY)
	}
	if bo.BackgroundSize != BgSizeLengths || !bo.BackgroundSizeWAuto || bo.BackgroundSizeHAuto || bo.BackgroundSizeH.Value != 20 {
		t.Errorf("b size = %d auto %v %v %+v", bo.BackgroundSize, bo.BackgroundSizeWAuto, bo.BackgroundSizeHAuto, bo.BackgroundSizeH)
	}
}

func TestBackgroundShorthand(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { background: url(a.png) center/cover no-repeat red }
.b { background-image: url(a.png); background: #eee }
.c { background: red; background-image: url("x y.png") }
.d { background: transparent }
.e { background: none }
.f { background-color: navy }
</style><div class="a"></div><div class="b"></div><div class="c"></div><div class="d"></div><div class="e"></div><div class="f"></div>`)
	a := cs.Style(findClass(doc.Body, "a"))
	if a.BackgroundImage != "a.png" || a.BackgroundSize != BgSizeCover || a.BackgroundRepeatX || a.BackgroundRepeatY {
		t.Errorf("a = %q size %d repeat %v %v", a.BackgroundImage, a.BackgroundSize, a.BackgroundRepeatX, a.BackgroundRepeatY)
	}
	if a.BackgroundPosX.Value != 50 || a.BackgroundPosY.Value != 50 || a.BackgroundColor == nil || a.BackgroundColor.R != 1 {
		t.Errorf("a position/color = %+v %+v %+v", a.BackgroundPosX, a.BackgroundPosY, a.BackgroundColor)
	}
	b := cs.Style(findClass(doc.Body, "b"))
	if b.BackgroundImage != "" || b.BackgroundColor == nil {
		t.Errorf("shorthand should reset the image: %+v", b.BackgroundImage)
	}
	c := cs.Style(findClass(doc.Body, "c"))
	if c.BackgroundImage != "x y.png" || c.BackgroundColor == nil || c.BackgroundColor.R != 1 {
		t.Errorf("longhand after shorthand = %q %+v", c.BackgroundImage, c.BackgroundColor)
	}
	if cs.Style(findClass(doc.Body, "d")).BackgroundColor != nil || cs.Style(findClass(doc.Body, "e")).BackgroundColor != nil {
		t.Error("transparent and none should clear the color")
	}
	if cs.Style(findClass(doc.Body, "f")).BackgroundColor == nil {
		t.Error("background-color was cleared")
	}
}

func TestBackgroundWarnings(t *testing.T) {
	w := new(warn.Collector)
	parseSheetW(`p {
		background-image: url(a.png);
		background-repeat: no-repeat;
		background-position: center;
		background-size: cover;
		background: url(a.png) center / cover no-repeat red;
	}`, w)
	if got := w.Sorted(); len(got) > 0 {
		t.Fatalf("supported background warned: %+v", got)
	}
	w = new(warn.Collector)
	parseSheetW(`p { background-image: linear-gradient(red, blue); background-repeat: space; background: url(a.png), url(b.png) }`, w)
	got := w.Sorted()
	kinds := map[string]bool{}
	for _, v := range got {
		kinds[v.Kind+":"+v.Key] = true
	}
	for _, k := range []string{
		"css-value:background-image: linear-gradient(red, blue)",
		"css-value:background-repeat: space",
		"css-value:background: url(a.png), url(b.png)",
	} {
		if !kinds[k] {
			t.Errorf("missing %s in %+v", k, got)
		}
	}
}

func TestBackgroundPositionPairs(t *testing.T) {
	cases := []struct {
		in   string
		x, y float64
		xu   Unit
	}{
		{"left top", 0, 0, UnitPercent},
		{"top left", 0, 0, UnitPercent},
		{"center", 50, 50, UnitPercent},
		{"bottom", 50, 100, UnitPercent},
		{"10px 20px", 10, 20, UnitPX},
		{"left 10px", 0, 10, UnitPercent},
		{"10px top", 10, 0, UnitPX},
	}
	for _, tc := range cases {
		var s Style
		if !s.setBackgroundPosition(tc.in) {
			t.Errorf("%s rejected", tc.in)
			continue
		}
		if s.BackgroundPosX.Value != tc.x || s.BackgroundPosX.Unit != tc.xu || s.BackgroundPosY.Value != tc.y {
			t.Errorf("%s = %+v %+v", tc.in, s.BackgroundPosX, s.BackgroundPosY)
		}
	}
	var s Style
	if s.setBackgroundPosition("left right") || s.setBackgroundPosition("right 10px bottom 20px") {
		t.Error("invalid position was accepted")
	}
}

func findClass(n *dom.Node, class string) *dom.Node {
	if n.Attr != nil && strings.Contains(" "+n.Attr["class"]+" ", " "+class+" ") {
		return n
	}
	for _, c := range n.Children {
		if r := findClass(c, class); r != nil {
			return r
		}
	}
	return nil
}
