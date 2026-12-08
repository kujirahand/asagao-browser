package layout

import "testing"

// px converts CSS pixels to the layout's points.
func px(v float64) float64 { return v * 0.75 }

// With box-sizing: border-box, width and height both include padding and
// border (Issue #532); content-box keeps adding them.
func TestBoxSizingBlockHeight(t *testing.T) {
	const box = `width:330px;height:71px;padding:19px 24px;border:1px solid #000;`
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="bb" style="box-sizing:border-box;`+box+`"></div>`+
		`<div id="cb" style="box-sizing:content-box;`+box+`"></div></body>`)
	boxNear(t, "border-box width", g["bb"].Width, px(330))
	boxNear(t, "border-box height", g["bb"].Height, px(71))
	boxNear(t, "content-box width", g["cb"].Width, px(380))
	boxNear(t, "content-box height", g["cb"].Height, px(111))
}

// flex: 0 0 330px and height: 71px on border-box items give 330x71 boxes,
// so the wrapping container is two 71px rows plus a 30px gap tall.
func TestBoxSizingFlexItems(t *testing.T) {
	item := `<div class="i"></div>`
	g := tableBoxes(t, `<style>*{box-sizing:border-box}`+
		`.i{flex:0 0 330px;height:71px;padding:19px 24px;border:1px solid #000}</style>`+
		`<body style="margin:0"><div id="c" style="display:flex;flex-wrap:wrap;gap:30px;width:715px">`+
		`<div id="a" class="i"></div>`+item+item+item+`</div></body>`)
	boxNear(t, "item width", g["a"].Width, px(330))
	boxNear(t, "item height", g["a"].Height, px(71))
	boxNear(t, "container height", g["c"].Height, px(172))
}

// In a column container the basis is a height, so border-box takes the
// vertical padding and border off it.
func TestBoxSizingFlexColumnBasis(t *testing.T) {
	g := tableBoxes(t, `<style>*{box-sizing:border-box}</style>`+
		`<body style="margin:0"><div style="display:flex;flex-direction:column;height:300px">`+
		`<div id="a" style="flex:0 0 100px;padding:10px 0;border:1px solid #000"></div></div></body>`)
	boxNear(t, "item height", g["a"].Height, px(100))
}

// A percentage flex-basis in a column container resolves against the
// container's content height, and border-box still includes the item's
// own padding and border in the result.
func TestBoxSizingFlexColumnPercentBasis(t *testing.T) {
	g := tableBoxes(t, `<style>*{box-sizing:border-box}</style>`+
		`<body style="margin:0"><div style="display:flex;flex-direction:column;height:300px">`+
		`<div id="a" style="flex:0 0 50%;padding:10px 0;border:1px solid #000"></div></div></body>`)
	boxNear(t, "item height", g["a"].Height, px(150))
}

// An absolutely positioned element's specified height is its border box
// under border-box, and a percentage height resolves against the
// parent's content height.
func TestBoxSizingAbsoluteAndPercentHeight(t *testing.T) {
	g := tableBoxes(t, `<style>*{box-sizing:border-box}</style>`+
		`<body style="margin:0"><div style="position:relative;height:200px;padding:10px">`+
		`<div id="abs" style="position:absolute;top:0;left:0;height:80px;padding:10px 0;border:1px solid #000"></div>`+
		`<div id="pct" style="height:50%;padding:10px 0;border:1px solid #000"></div>`+
		`</div></body>`)
	boxNear(t, "absolute height", g["abs"].Height, px(80))
	boxNear(t, "percent height", g["pct"].Height, px(90))
}
