package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #593: a <button> with in-flow block-level children stays a form
// control (inline, registered in Page.Controls), but its size comes from
// the layout of those children and they are drawn inside it. Buttons
// holding only text are unchanged.

// buttonLayout lays out src continuously and returns the controls and the
// border boxes of the elements with an id.
func buttonLayout(t *testing.T, src string) ([]Control, map[string]BoxGeometry) {
	t.Helper()
	// Two passes: Options.Boxes selects the geometry-only path, which
	// returns no pages, so controls come from a second, plain layout.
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
	doc2, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	opt2 := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true}
	pages, err := Layout(doc2, css.ComputeStyles(doc2, doc2.StylesheetText), invoiceFonts(t), opt2)
	if err != nil {
		t.Fatal(err)
	}
	return allControls(pages), out
}

func TestButtonKidsSizeFromChild(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div id="c" style="display:inline-flex;height:40pt;padding:0 12pt;font-size:14pt">ABC</div></button></body>`)
	c, ok := g["c"]
	if !ok {
		t.Fatalf("child has no BoxGeometry: %+v", g)
	}
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	boxNear(t, "child height", c.Height, 40)
	boxNear(t, "button width", cs[0].W, c.Width)
	boxNear(t, "button height", cs[0].H, 40)
	boxNear(t, "child x", c.X, cs[0].X)
	boxNear(t, "child y", c.Y, cs[0].Y)
}

func TestButtonKidsPaddingBorder(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:3pt 5pt;border:2pt solid #000;margin:0">`+
		`<div id="c" style="height:40pt;width:30pt">x</div></button></body>`)
	c, ok := g["c"]
	if !ok || len(cs) != 1 {
		t.Fatalf("child box %v, controls %d", ok, len(cs))
	}
	boxNear(t, "button width", cs[0].W, 30+2*5+2*2)
	boxNear(t, "button height", cs[0].H, 40+2*3+2*2)
	boxNear(t, "child x", c.X-cs[0].X, 5+2)
	boxNear(t, "child y", c.Y-cs[0].Y, 3+2)
}

func TestButtonKidsCSSHeightWins(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;height:60pt">`+
		`<div style="height:20pt;width:30pt">x</div></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button height", cs[0].H, 60)
	boxNear(t, "button width", cs[0].W, 30)
}

func TestButtonKidsNowrapBandStaysInline(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><div style="white-space:nowrap;overflow-x:auto">`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">a</div></button>`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">b</div></button>`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">c</div></button>`+
		`</div></body>`)
	if len(cs) != 3 {
		t.Fatalf("Controls = %d, want 3", len(cs))
	}
	for i, c := range cs {
		boxNear(t, "width", c.W, 50)
		boxNear(t, "height", c.H, 40)
		if i > 0 {
			boxNear(t, "same row", c.Y, cs[0].Y)
			if c.X < cs[i-1].X+50-0.01 {
				t.Errorf("button %d x = %v, want >= %v (side by side)", i, c.X, cs[i-1].X+50)
			}
		}
	}
}

func TestButtonKidsInFlexItem(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><div style="display:flex">`+
		`<button style="padding:5pt;border:0;margin:0"><div id="c" style="height:40pt;width:50pt">a</div></button></div></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button width", cs[0].W, 60)
	boxNear(t, "button height", cs[0].H, 50)
	if _, ok := g["c"]; !ok {
		t.Error("child has no BoxGeometry in a flex item button")
	}
}

func TestButtonKidsCSSWidthSizesWholeBox(t *testing.T) {
	// A CSS width sizes the whole control box, as for other controls,
	// not just the content the children flow into.
	cs, g := buttonLayout(t, `<body style="margin:0">`+
		`<button style="padding:5pt;border:0;margin:0;width:80pt"><div id="c" style="height:40pt">a</div></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button width", cs[0].W, 80)
	boxNear(t, "button height", cs[0].H, 50)
	c, ok := g["c"]
	if !ok {
		t.Fatalf("child has no BoxGeometry: %+v", g)
	}
	boxNear(t, "child width", c.Width, 70)
	boxNear(t, "child x", c.X-cs[0].X, 5)
}

func TestButtonTextOnlyStaysLabel(t *testing.T) {
	pages := run(t, `<body style="margin:0"><button>OK</button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
}

func TestButtonKidsInlineOnlyStaysLabel(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button><span>OK</span></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	if cs[0].H > 40 {
		t.Errorf("label button height = %v, want one line", cs[0].H)
	}
}

func TestButtonKidsDisplayKinds(t *testing.T) {
	kids := []struct{ name, child string }{
		{"block", `<div id="c" style="display:block;height:40pt">x</div>`},
		{"flex", `<div id="c" style="display:flex;height:40pt">x</div>`},
		{"inline-flex", `<div id="c" style="display:inline-flex;height:40pt">x</div>`},
		{"grid", `<div id="c" style="display:grid;height:40pt">x</div>`},
		{"table", `<table id="c" style="height:40pt"><tr><td>x</td></tr></table>`},
	}
	for _, k := range kids {
		t.Run(k.name, func(t *testing.T) {
			cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
				k.child+`</button></body>`)
			if len(cs) != 1 || cs[0].Kind != "button" {
				t.Fatalf("Controls = %+v, want one button", cs)
			}
			bg, ok := g["c"]
			if !ok {
				t.Fatalf("child has no BoxGeometry: %+v", g)
			}
			if k.name == "table" {
				// <table style="height:..."> does not reach its specified height
				// even in normal flow (a known limitation of table layout, not
				// specific to button), so check that the button follows the
				// child's laid-out height instead of expecting 40pt.
				boxNear(t, "button height", cs[0].H, bg.Height)
				return
			}
			boxNear(t, "button height", cs[0].H, 40)
		})
	}
}

func TestButtonSVGOnlyStaysLabel(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button>`+
		`<svg width="10" height="10"><rect width="10" height="10" fill="red"/></svg></button></body>`)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	if cs[0].H >= 40 {
		t.Errorf("svg-only button height = %v, want about one line (< 40)", cs[0].H)
	}
}

func TestButtonKidsAbsolute(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="position:absolute;top:10pt;left:10pt;padding:0;border:0;margin:0">`+
		`<div style="height:40pt;width:50pt">x</div></button></body>`)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	boxNear(t, "button height", cs[0].H, 40)
	boxNear(t, "button width", cs[0].W, 50)
}

func TestButtonKidsMultipleLines(t *testing.T) {
	one, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div>line</div></button></body>`)
	two, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div>line</div><div>line</div></button></body>`)
	if len(one) != 1 || len(two) != 1 {
		t.Fatalf("Controls = %d, %d, want 1 each", len(one), len(two))
	}
	if two[0].H <= one[0].H+1 {
		t.Errorf("two-line button height = %v, want > one-line %v", two[0].H, one[0].H)
	}
}
