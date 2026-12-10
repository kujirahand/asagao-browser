package layout

import "testing"

func TestAspectRatioHeightFromWidth(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="gh" style="width:600px;aspect-ratio:984/840"></div>`+
		`<div id="hd" style="width:300px;aspect-ratio:16/9"></div>`+
		`</body>`)
	boxNear(t, "984/840 width", g["gh"].Width, px(600))
	boxNear(t, "984/840 height", g["gh"].Height, px(600*840.0/984.0))
	boxNear(t, "16/9 width", g["hd"].Width, px(300))
	boxNear(t, "16/9 height", g["hd"].Height, px(168.75))
}

func TestAspectRatioWidthFromHeight(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="a" style="height:200px;aspect-ratio:2/1"></div>`+
		`</body>`)
	boxNear(t, "width from height", g["a"].Width, px(400))
	boxNear(t, "height stays 200", g["a"].Height, px(200))
}

func TestAspectRatioBothSpecifiedWins(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="a" style="width:300px;height:100px;aspect-ratio:1/1"></div>`+
		`</body>`)
	boxNear(t, "specified width", g["a"].Width, px(300))
	boxNear(t, "specified height", g["a"].Height, px(100))
}

func TestAspectRatioPercentHeightChild(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="p" style="width:300px;aspect-ratio:16/9">`+
		`<div id="c" style="height:100%"></div>`+
		`</div></body>`)
	boxNear(t, "parent height", g["p"].Height, px(168.75))
	boxNear(t, "child height", g["c"].Height, px(168.75))
}

func TestAspectRatioHeightClampTransfersToWidth(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="a" style="height:200px;max-height:100px;aspect-ratio:1"></div>`+
		`<div id="m" style="height:50px;min-height:120px;aspect-ratio:1"></div>`+
		`</body>`)
	boxNear(t, "max-height width", g["a"].Width, px(100))
	boxNear(t, "max-height height", g["a"].Height, px(100))
	boxNear(t, "min-height width", g["m"].Width, px(120))
	boxNear(t, "min-height height", g["m"].Height, px(120))
}

func TestAspectRatioClampedHeightIsDefiniteForChildren(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="p" style="width:300px;aspect-ratio:1;max-height:100px">`+
		`<div id="c" style="height:100%"></div>`+
		`</div></body>`)
	boxNear(t, "parent height", g["p"].Height, px(100))
	boxNear(t, "child height", g["c"].Height, px(100))
}

func TestAspectRatioBorderBox(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="p" style="box-sizing:border-box;width:200px;padding:10px;aspect-ratio:1/1">`+
		`<div id="c" style="height:100%"></div>`+
		`</div></body>`)
	boxNear(t, "border-box width", g["p"].Width, px(200))
	boxNear(t, "border-box height", g["p"].Height, px(200))
	boxNear(t, "content height via child", g["c"].Height, px(180))
}

func TestAspectRatioUnresolvablePercentHeight(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div style="width:550px">`+
		`<div id="full" style="aspect-ratio:1000/420;height:100%;width:100%"></div>`+
		`</div>`+
		`<div style="width:550px">`+
		`<div id="half" style="aspect-ratio:1000/420;height:50%;width:100%"></div>`+
		`</div>`+
		`</body>`)
	boxNear(t, "height:100% width", g["full"].Width, px(550))
	boxNear(t, "height:100% height from ratio", g["full"].Height, px(231))
	boxNear(t, "height:50% width", g["half"].Width, px(550))
	boxNear(t, "height:50% height from ratio", g["half"].Height, px(231))
}

func TestAspectRatioDefinitePercentHeightNotOverridden(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div style="width:550px;height:200px">`+
		`<div id="c" style="width:100%;height:100%;aspect-ratio:1000/420"></div>`+
		`</div></body>`)
	boxNear(t, "width stays 550", g["c"].Width, px(550))
	boxNear(t, "resolved height stays 200", g["c"].Height, px(200))
}

func TestAspectRatioUnresolvablePercentHeightPublishesDefinite(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div style="width:550px">`+
		`<div id="outer" style="aspect-ratio:1000/420;height:100%">`+
		`<div id="inner" style="height:100%"></div>`+
		`</div></div></body>`)
	boxNear(t, "outer height", g["outer"].Height, px(231))
	boxNear(t, "inner height", g["inner"].Height, px(231))
}
