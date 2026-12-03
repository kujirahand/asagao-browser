package layout

import (
	"testing"
)

// Issue #288: a flex item that is a form control or a replaced element
// must be drawn as that control or image and registered as a Control,
// not flowed as an ordinary block container (which drew nothing for an
// input and leaked a button's or select's content as plain text).

func TestFlexInputControl(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<input name="nums" value="HELLO-B2"><div>B</div></div></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	if c.Kind != "text" || c.Node.Attr["name"] != "nums" {
		t.Errorf("control = %+v, want the text input", c)
	}
	if c.W <= 0 || c.H <= 0 {
		t.Errorf("control size = %gx%g, want positive", c.W, c.H)
	}
	// The value is drawn as the control's own text, at the control.
	var val *TextItem
	for i, ti := range textItems(pages) {
		if ti.Text == "HELLO-B2" {
			val = &textItems(pages)[i]
		}
	}
	if val == nil {
		t.Fatal("input value HELLO-B2 not drawn")
	}
	if val.Control == nil || val.Control.Attr["name"] != "nums" {
		t.Errorf("value TextItem Control = %+v, want the input", val.Control)
	}
	// The following item starts at or after the control's right edge.
	pos := textPos(pages[0])
	if pos["B"][0] < c.X+c.W-0.6 {
		t.Errorf("B x = %v, want >= control right edge %v", pos["B"][0], c.X+c.W)
	}
}

func TestFlexButtonSelectTextarea(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:500px">`+
		`<input name="a" value="v"><button name="b">GO</button>`+
		`<select name="s"><option>OPT1</option></select>`+
		`<textarea name="t">TA-TEXT</textarea></div></body>`)
	if got := ctrlNames(pages[0]); got != "a,b,s,t" {
		t.Fatalf("control order = %s, want a,b,s,t", got)
	}
	var kinds []string
	for _, c := range allControls(pages) {
		kinds = append(kinds, c.Kind)
	}
	want := "text,button,select,textarea"
	got := ""
	for i, k := range kinds {
		if i > 0 {
			got += ","
		}
		got += k
	}
	if got != want {
		t.Errorf("kinds = %s, want %s", got, want)
	}
	// The controls' labels are drawn exactly once each, as control
	// text — the pre-fix layout leaked them as plain text (and for a
	// select/textarea drew no frame at all).
	for _, label := range []string{"GO", "OPT1", "TA-TEXT"} {
		n, plain := 0, 0
		for _, ti := range textItems(pages) {
			if ti.Text == label {
				n++
				if ti.Control == nil {
					plain++
				}
			}
		}
		if n != 1 || plain != 0 {
			t.Errorf("label %q drawn %d times (%d as plain text), want once as control text", label, n, plain)
		}
	}
	// Controls sit side by side in order, without overlap.
	cs := allControls(pages)
	for i := 1; i < len(cs); i++ {
		if cs[i].X < cs[i-1].X+cs[i-1].W-0.6 {
			t.Errorf("control %d x = %v overlaps previous right edge %v", i, cs[i].X, cs[i-1].X+cs[i-1].W)
		}
	}
}

func TestFlexProgressMeterRange(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<progress value="0.5"></progress><meter value="0.5"></meter><input type="range" name="r"></div></body>`)
	var kinds []string
	for _, c := range allControls(pages) {
		kinds = append(kinds, c.Kind)
	}
	if len(kinds) != 3 || kinds[0] != "progress" || kinds[1] != "meter" || kinds[2] != "range" {
		t.Errorf("kinds = %v, want [progress meter range]", kinds)
	}
}

func TestFlexImageItem(t *testing.T) {
	uri := testPNGDataURI(t, 40, 20)
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<img width="50" height="40" src="`+uri+`"><div>B</div></div></body>`)
	items := imageItems(pages)
	if len(items) != 1 {
		t.Fatalf("image items = %d, want 1", len(items))
	}
	// width/height attributes are hints: 50x40 px = 37.5x30 pt.
	if !flexNear(items[0].W, 37.5) || !flexNear(items[0].H, 30) {
		t.Errorf("image size = %gx%g, want 37.5x30", items[0].W, items[0].H)
	}
	pos := textPos(pages[0])
	if pos["B"][0] < items[0].X+items[0].W-0.6 {
		t.Errorf("B x = %v, want at or after image right edge %v", pos["B"][0], items[0].X+items[0].W)
	}
}

func TestFlexCanvasItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;align-items:flex-start">`+
		`<canvas width="20" height="10"></canvas><div>B</div></div></body>`)
	items := imageItems(pages)
	if len(items) != 1 {
		t.Fatalf("image items = %d, want 1 (the canvas)", len(items))
	}
	if !flexNear(items[0].W, 15) || !flexNear(items[0].H, 7.5) {
		t.Errorf("canvas size = %gx%g, want 15x7.5", items[0].W, items[0].H)
	}
}

func TestFlexColumnControls(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;width:300px">`+
		`<input name="a" value="v"><button name="b">GO</button></div></body>`)
	cs := allControls(pages)
	if len(cs) != 2 {
		t.Fatalf("Controls = %d, want 2", len(cs))
	}
	if !(cs[1].Y > cs[0].Y) {
		t.Errorf("column controls not stacked: a y=%v b y=%v", cs[0].Y, cs[1].Y)
	}
}

func TestFlexControlCSSWidthAndGrow(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<input name="a" style="width:200px"><div>B</div></div></body>`)
	cs := allControls(pages)
	if len(cs) != 1 || !flexNear(cs[0].W, 150) {
		t.Fatalf("CSS-width control = %+v, want W=150 (200px)", cs)
	}
	pages = run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<input name="a" style="flex-grow:1"><div style="width:100px">B</div></div></body>`)
	cs = allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	// The container is 300pt wide; the div takes 75pt, the growing
	// input takes the rest.
	if !flexNear(cs[0].W, 225) {
		t.Errorf("grown control W = %v, want 225", cs[0].W)
	}
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 225) {
		t.Errorf("B x = %v, want 225 (after the grown input)", pos["B"][0])
	}
}

func TestFlexHiddenInputTakesNoSpace(t *testing.T) {
	// A hidden input generates no box: even with flex-grow it is not
	// a flex item, so the following item starts at the left edge. It
	// is still registered as a hidden Control.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<input type="hidden" name="h" style="flex:1"><div style="width:100px">B</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 0) {
		t.Errorf("B x = %v, want 0 (hidden input takes no space)", pos["B"][0])
	}
	if got := ctrlNames(pages[0]); got != "h" {
		t.Errorf("controls = %q, want the hidden input registered", got)
	}
}

func TestFlexControlBackgroundAndBorder(t *testing.T) {
	// The goroawase shape: the input carries its own background and
	// border, which are painted as the item's box decorations in
	// addition to the control's frame and value.
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<input name="a" value="4649" style="background:#ff0;border:2px solid #00f"></div></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	found := false
	for _, ti := range textItems(pages) {
		if ti.Text == "4649" {
			found = true
		}
	}
	if !found {
		t.Error("value 4649 not drawn")
	}
}
