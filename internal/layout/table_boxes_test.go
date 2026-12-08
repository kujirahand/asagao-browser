package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

func tableBoxes(t *testing.T, src string) map[string]BoxGeometry {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	boxes := map[*dom.Node]BoxGeometry{}
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true, Boxes: boxes}
	if _, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt); err != nil {
		t.Fatal(err)
	}
	out := map[string]BoxGeometry{}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if g, ok := boxes[n]; ok {
				out[id] = g
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	return out
}

func boxNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.01 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// Table, row group, row and cell boxes are recorded with border-box sizes
// that follow the specified cell sizes, not the cells' text.
func TestTableBoxesGeometry(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table id="t" style="border-spacing:0"><tbody id="tb">`+
		`<tr id="r1"><td id="a" style="width:60pt;height:30pt;padding:0;border:2pt solid #000">x</td>`+
		`<td id="b" style="width:40pt;padding:0">y</td></tr>`+
		`<tr id="r2"><td id="c" colspan="2" style="padding:0;height:50pt">z</td></tr>`+
		`</tbody></table></body>`)
	for _, id := range []string{"t", "tb", "r1", "r2", "a", "b", "c"} {
		if _, ok := g[id]; !ok {
			t.Fatalf("no box for #%s: %+v", id, g)
		}
	}
	a, b, c := g["a"], g["b"], g["c"]
	boxNear(t, "a.Width (60 + 2*2 border)", a.Width, 64)
	boxNear(t, "a.ClientWidth", a.ClientWidth, 60)
	boxNear(t, "a.Height", a.Height, 30)
	boxNear(t, "a.ClientHeight", a.ClientHeight, 26)
	boxNear(t, "b.Width", b.Width, 40)
	boxNear(t, "b.X", b.X, a.X+a.Width)
	boxNear(t, "b.Height spans its row", b.Height, a.Height)
	boxNear(t, "c.Width (colspan)", c.Width, a.Width+b.Width)
	boxNear(t, "c.Height", c.Height, 50)
	boxNear(t, "c.Y", c.Y, a.Y+a.Height)

	r1, r2, tb, tbl := g["r1"], g["r2"], g["tb"], g["t"]
	boxNear(t, "r1.Width", r1.Width, a.Width+b.Width)
	boxNear(t, "r1.Height", r1.Height, 30)
	boxNear(t, "r1.Y", r1.Y, a.Y)
	boxNear(t, "r2.Y", r2.Y, r1.Y+r1.Height)
	boxNear(t, "r2.Height", r2.Height, 50)
	boxNear(t, "tbody.Height", tb.Height, 80)
	boxNear(t, "tbody.Width", tb.Width, r1.Width)
	boxNear(t, "table.Width", tbl.Width, r1.Width)
	boxNear(t, "table.Height", tbl.Height, 80)
}

// The table's own border and padding enlarge its box but not its rows.
func TestTableBoxesBorderAndPadding(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table id="t" style="border-spacing:0;border:3pt solid #000;padding:4pt">`+
		`<tr id="r"><td id="c" style="width:50pt;padding:0">x</td></tr></table></body>`)
	tbl, r, c := g["t"], g["r"], g["c"]
	boxNear(t, "table.Width", tbl.Width, 50+2*3+2*4)
	boxNear(t, "table.ClientWidth", tbl.ClientWidth, 50+2*4)
	boxNear(t, "r.Width", r.Width, 50)
	boxNear(t, "r.X", r.X, tbl.X+3+4)
	boxNear(t, "c.X", c.X, r.X)
	boxNear(t, "table.Height", tbl.Height, r.Height+2*3+2*4)
}
