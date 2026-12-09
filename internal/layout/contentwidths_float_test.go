package layout

import (
	"strings"
	"testing"
)

// floatItems returns n float li elements of the given width in pt.
func floatItems(n int, side, width, extra string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(`<li style="float:` + side + `;width:` + width + `;height:10pt;` + extra + `">x</li>`)
	}
	return b.String()
}

const floatUL = `<ul style="margin:0;padding:0;list-style:none">`

// Floats side by side sum into the max-content width of a shrink-to-fit
// container (Issue #613).
func TestContentWidthsFloatRowSums(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+floatItems(4, "left", "50pt", "")+`</ul></div></body>`)
	boxNear(t, "ib.Width (4 floats of 50pt)", g["ib"].Width, 200)
}

// Without float, block children still fold into the widest one.
func TestContentWidthsFloatControlNoFloat(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+strings.ReplaceAll(floatItems(4, "left", "50pt", ""), "float:left;", "")+`</ul></div></body>`)
	boxNear(t, "ib.Width (4 blocks of 50pt)", g["ib"].Width, 50)
}

// A float with clear starts a new line: the widest line wins.
func TestContentWidthsFloatClearBreaksRow(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+floatItems(3, "left", "50pt", "")+floatItems(1, "left", "50pt", "clear:left")+`</ul></div></body>`)
	boxNear(t, "ib.Width (3 floats, then a cleared one)", g["ib"].Width, 150)
}

// A non-float block child ends the float line.
func TestContentWidthsFloatBlockChildBreaksRow(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatItems(1, "left", "50pt", "")+`<div style="width:20pt;height:5pt"></div>`+
		floatItems(1, "left", "50pt", "")+`</div></body>`)
	boxNear(t, "ib.Width (float, block, float)", g["ib"].Width, 50)
}

// Floats of different widths: the line is their sum.
func TestContentWidthsFloatMixedWidths(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+floatItems(1, "left", "30pt", "")+floatItems(1, "left", "50pt", "")+floatItems(1, "left", "40pt", "margin-left:5pt")+`</ul></div></body>`)
	boxNear(t, "ib.Width (30 + 50 + 40 + 5 margin)", g["ib"].Width, 125)
}

// The widest float, not the sum, is the min-content width: a table
// squeezed below max-content keeps its cell as wide as that float.
func TestContentWidthsFloatMinContentWidest(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table style="width:10pt;border-spacing:0">`+
		`<tr><td id="c" style="padding:0">`+
		floatItems(1, "left", "30pt", "")+floatItems(1, "left", "50pt", "")+floatItems(1, "left", "40pt", "")+
		`</td></tr></table></body>`)
	boxNear(t, "c.Width (widest float)", g["c"].Width, 50)
}

// Children of a flex container are flex items: float is ignored for
// them, so they are measured one by one, not grouped into a float line.
// A squeezed table cell keeps the sum of the items' min-content widths.
func TestContentWidthsFloatFlexItemsNotGrouped(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table style="width:10pt;border-spacing:0">`+
		`<tr><td id="c" style="padding:0"><div style="display:flex">`+
		`<div style="float:left;width:30pt;height:10pt">x</div>`+
		`<div style="float:left;width:50pt;height:10pt">x</div>`+
		`</div></td></tr></table></body>`)
	boxNear(t, "c.Width (sum of flex items)", g["c"].Width, 80)
}

// Whitespace between floats (as in real markup) does not break the line.
func TestContentWidthsFloatWhitespaceBetweenItems(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+"\n"+floatItems(1, "left", "50pt", "")+"\n"+floatItems(1, "left", "50pt", "")+"\n"+`</ul></div></body>`)
	boxNear(t, "ib.Width (2 floats with whitespace)", g["ib"].Width, 100)
}

// float:right sums like float:left.
func TestContentWidthsFloatRight(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="ib" style="display:inline-block">`+
		floatUL+floatItems(4, "right", "50pt", "")+`</ul></div></body>`)
	boxNear(t, "ib.Width (4 right floats of 50pt)", g["ib"].Width, 200)
}
