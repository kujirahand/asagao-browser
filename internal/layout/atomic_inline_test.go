package layout

import "testing"

// Sizes are in pt (tableBoxes lays out A4 with body margin 0): 450pt and
// 75pt are the 600px and 100px of the investigated pages.

// An inline-block with block-level children is an atomic inline-level box:
// three 33.3% cells sit side by side instead of stacking (Issue #609).
func TestAtomicInlineBlockCellsFlowSideBySide(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<div id="a" style="display:inline-block;width:33.3%"><div style="height:75pt"></div></div>`+
		`<div id="b" style="display:inline-block;width:33.3%"><div style="height:75pt"></div></div>`+
		`<div id="c" style="display:inline-block;width:33.3%"><div style="height:75pt"></div></div>`+
		`</div></body>`)
	a, b, c, w := g["a"], g["b"], g["c"], g["w"]
	boxNear(t, "a.Width", a.Width, 450*0.333)
	boxNear(t, "b.Y", b.Y, a.Y)
	boxNear(t, "c.Y", c.Y, a.Y)
	if !(a.X < b.X && b.X < c.X) {
		t.Errorf("X not increasing: %v %v %v", a.X, b.X, c.X)
	}
	boxNear(t, "a.Height", a.Height, 75)
	// The line box adds only the strut's descent below the 75pt cells.
	if w.Height < 75 || w.Height > 95 {
		t.Errorf("wrap height = %v, want about 75", w.Height)
	}
}

// Atomic cells inside a display:inline parent flow along the lines too.
func TestAtomicInlineBlockCellsInInlineParent(t *testing.T) {
	cell := func(id string) string {
		return `<div id="` + id + `" style="display:inline-block;width:30%"><div style="height:75pt"></div></div>`
	}
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span>`+cell("a1")+` `+cell("a2")+` `+cell("a3")+`<br>`+
		cell("b1")+` `+cell("b2")+` `+cell("b3")+`</span></div></body>`)
	a1, a2, a3 := g["a1"], g["a2"], g["a3"]
	b1, b2, b3 := g["b1"], g["b2"], g["b3"]
	boxNear(t, "a2.Y", a2.Y, a1.Y)
	boxNear(t, "a3.Y", a3.Y, a1.Y)
	boxNear(t, "b2.Y", b2.Y, b1.Y)
	boxNear(t, "b3.Y", b3.Y, b1.Y)
	if !(a1.X < a2.X && a2.X < a3.X) || !(b1.X < b2.X && b2.X < b3.X) {
		t.Errorf("cells do not flow horizontally: %v %v %v / %v %v %v", a1.X, a2.X, a3.X, b1.X, b2.X, b3.X)
	}
	if b1.Y < a1.Y+75 {
		t.Errorf("second row Y = %v, want at least %v", b1.Y, a1.Y+75)
	}
	boxNear(t, "b1.X", b1.X, a1.X)
}

// An inline-block holding only text keeps flowing along the line as before:
// it stays a single line of text.
func TestAtomicInlineBlockTextOnlyUnchanged(t *testing.T) {
	plain := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`日本語 日本語 日本語</div></body>`)["w"].Height
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span style="display:inline-block;width:100pt">日本語</span> `+
		`<span style="display:inline-block;width:100pt">日本語</span> `+
		`<span style="display:inline-block;width:100pt">日本語</span></div></body>`)
	boxNear(t, "wrap height", g["w"].Height, plain)
}

// An inline-block whose children are all inline is not atomic: it is not
// promoted either, so the line height stays that of the text.
func TestAtomicInlineBlockInlineChildrenNotAtomic(t *testing.T) {
	plain := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`日本語</div></body>`)["w"].Height
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span style="display:inline-block"><b>日本語</b></span></div></body>`)
	boxNear(t, "wrap height", g["w"].Height, plain)
}

// An atomic box next to plain text sits on the shared baseline: the box is
// taller than the text, so it starts at the top of the line instead of being
// pushed down by its height (a swapped ascent/descent would shift Y by tens
// of pt), and the line adds only the strut's descent below it.
func TestAtomicInlineBlockBaselineAlignment(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`text <span id="a" style="display:inline-block"><div style="height:60pt">A</div></span></div></body>`)
	a, w := g["a"], g["w"]
	if a.Y < w.Y-0.5 || a.Y > w.Y+5 {
		t.Errorf("a.Y = %v, want near the line top %v", a.Y, w.Y)
	}
	boxNear(t, "a.Height", a.Height, 60)
	if w.Height < 60 || w.Height > 72 {
		t.Errorf("wrap height = %v, want about 60 plus a strut", w.Height)
	}
}

// Without a width, an atomic inline-block shrinks to fit its content: the
// 120pt child plus 10pt padding on both sides gives a 140pt border box, and
// the next sibling follows right after it.
func TestAtomicInlineBlockShrinkToFit(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span id="a" style="display:inline-block;padding:0 10pt"><div style="width:120pt;height:30pt"></div></span>`+
		`<span id="n" style="display:inline-block"><div style="width:50pt;height:30pt"></div></span></div></body>`)
	a, n := g["a"], g["n"]
	boxNear(t, "a.Width", a.Width, 120+2*10)
	boxNear(t, "n.X", n.X, a.X+140)
	boxNear(t, "n.Width", n.Width, 50)
}

// The shrink-to-fit width is capped by the available width: with long
// multi-word text, max-content far exceeds the 200pt wrap while min-content
// (the longest word) is well below it, so the box is exactly 200pt wide and
// the text wraps. min(max(min-content, avail), max-content) with min and max
// swapped would give the max-content width instead.
func TestAtomicInlineBlockShrinkToFitCappedByAvail(t *testing.T) {
	text := ""
	for i := 0; i < 60; i++ {
		text += "alpha beta gamma delta "
	}
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:200pt;font-size:10pt">`+
		`<div id="a" style="display:inline-block"><div>`+text+`</div></div></div></body>`)
	oneLine := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:200pt;font-size:10pt">`+
		`<div id="a" style="display:inline-block"><div>alpha</div></div></div></body>`)["a"].Height
	a := g["a"]
	boxNear(t, "a.Width", a.Width, 200)
	if a.Height < oneLine*2 {
		t.Errorf("a.Height = %v, want wrapped text taller than one line (%v)", a.Height, oneLine)
	}
}

// Margins of an atomic box count in the line: the next box advances by the
// width plus both side margins, and the margin-top pushes the box down.
func TestAtomicInlineBlockMargins(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span id="a" style="display:inline-block;width:50pt;margin:10pt"><div style="height:40pt">A</div></span>`+
		`<span id="b" style="display:inline-block;width:50pt;margin:10pt"><div style="height:40pt">B</div></span></div></body>`)
	a, b, w := g["a"], g["b"], g["w"]
	boxNear(t, "a.Width", a.Width, 50)
	boxNear(t, "b.X", b.X, a.X+50+2*10)
	boxNear(t, "a.Y", a.Y, w.Y+10)
	boxNear(t, "b.Y", b.Y, a.Y)
	if w.Height < 40+2*10 {
		t.Errorf("wrap height = %v, want at least %v", w.Height, 40+2*10)
	}
}

// An explicit height, padding and border of the inline-block count in the
// atomic box's border box.
func TestAtomicInlineBlockBoxModel(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<div id="c" style="display:inline-block;width:100pt;height:40pt;padding:5pt;border:2pt solid #000">`+
		`<div style="height:10pt"></div></div></div></body>`)
	c, w := g["c"], g["w"]
	boxNear(t, "c.Width", c.Width, 100+2*5+2*2)
	boxNear(t, "c.Height", c.Height, 40+2*5+2*2)
	if w.Height < c.Height {
		t.Errorf("wrap height = %v, want at least %v", w.Height, c.Height)
	}
}

// Inline-flex list items (the tabelog pattern) flow along the line instead
// of stacking one per row (Issue #609).
func TestAtomicInlineFlexListItemsFlow(t *testing.T) {
	item := func(id string) string {
		return `<li id="` + id + `" style="display:inline-flex;margin:9pt 9pt 0 0;border:0.75pt solid #000;font-size:9pt">` +
			`<a href="#" style="padding:5.25pt 10.5pt">ラーメン店</a></li>`
	}
	g := tableBoxes(t, `<body style="margin:0"><ul id="u" style="width:450pt;margin:0;padding:0;list-style:none">`+
		item("i1")+item("i2")+item("i3")+item("i4")+item("i5")+item("i6")+`</ul></body>`)
	i1, i2, i3 := g["i1"], g["i2"], g["i3"]
	boxNear(t, "i2.Y", i2.Y, i1.Y)
	boxNear(t, "i3.Y", i3.Y, i1.Y)
	if !(i1.X < i2.X && i2.X < i3.X) {
		t.Errorf("X not increasing: %v %v %v", i1.X, i2.X, i3.X)
	}
	// Stacked, the six items would take six rows of i1's height plus margin.
	rows := i1.Height + 9
	if h := g["u"].Height; h <= 0 || h >= 3*rows {
		t.Errorf("ul height = %v, want under 3 rows (%v); 6 stacked rows would be %v", h, 3*rows, 6*rows)
	}
}

// Text-only inline-flex boxes sit on one line.
func TestAtomicInlineFlexTextOnlySideBySide(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<span id="a" style="display:inline-flex">日本語</span>`+
		`<span id="b" style="display:inline-flex">日本語</span>`+
		`<span id="c" style="display:inline-flex">日本語</span></div></body>`)
	a, b, c := g["a"], g["b"], g["c"]
	boxNear(t, "b.Y", b.Y, a.Y)
	boxNear(t, "c.Y", c.Y, a.Y)
	if !(a.X < b.X && b.X < c.X) {
		t.Errorf("X not increasing: %v %v %v", a.X, b.X, c.X)
	}
}

// An explicit height gives the inline-flex box exactly that border-box height.
func TestAtomicInlineFlexExplicitHeight(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<span id="f" style="display:inline-flex;height:40pt">日本語</span></div></body>`)
	boxNear(t, "f.Height", g["f"].Height, 40)
}

// An inline-flex in the middle of a text line stays on that line: its Y range
// lies within the wrapper, which keeps a single row of height.
func TestAtomicInlineFlexInTextLine(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`before <span id="f" style="display:inline-flex">日本語</span> after</div></body>`)
	w, f := g["w"], g["f"]
	if f.Y < w.Y-0.01 || f.Y+f.Height > w.Y+w.Height+0.01 {
		t.Errorf("inline-flex y range [%v, %v] outside the line [%v, %v]", f.Y, f.Y+f.Height, w.Y, w.Y+w.Height)
	}
	if f.X <= w.X {
		t.Errorf("f.X = %v, want after the leading text (> %v)", f.X, w.X)
	}
	if w.Height >= 2*f.Height {
		t.Errorf("wrapper height = %v, want a single line around box height %v", w.Height, f.Height)
	}
}

// vertical-align:top on an inline-flex aligns its top to the line top, while
// the baseline one next to a 100pt-tall atomic box sits well below it. If the
// inline-flex were not resolved as an inline-level box, the top box would not
// land on the line top.
func TestAtomicInlineFlexVerticalAlignTop(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`<span id="big" style="display:inline-block;width:50pt"><div style="height:100pt"></div></span>`+
		`<span id="t" style="display:inline-flex;height:30pt;vertical-align:top">日本語</span>`+
		`<span id="b" style="display:inline-flex;height:30pt">日本語</span></div></body>`)
	w, top, base := g["w"], g["t"], g["b"]
	if top.Y < w.Y-1 || top.Y > w.Y+1 {
		t.Errorf("vertical-align:top Y = %v, want the line top %v (within 1pt)", top.Y, w.Y)
	}
	boxNear(t, "t.Height", top.Height, 30)
	boxNear(t, "b.Height", base.Height, 30)
	if base.Y < w.Y+5 {
		t.Errorf("baseline inline-flex Y = %v, want well below the line top %v", base.Y, w.Y)
	}
}

// Text of an absolutely positioned descendant placed outside the atomic box
// must not drag the baseline down and make the line tall.
func TestAtomicInlineBlockAbsoluteChildKeepsLineShort(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="w" style="width:450pt;font-size:10pt">`+
		`前 <span style="display:inline-block;position:relative">`+
		`<div style="position:absolute;top:200pt">絶対</div><div>通常</div></span> 後</div>`+
		`<div id="next">次</div></body>`)
	if h := g["w"].Height; h >= 30 {
		t.Errorf("w.Height = %v, want < 30", h)
	}
	if y := g["next"].Y; y >= 30 {
		t.Errorf("next.Y = %v, want < 30", y)
	}
}

// Atomic boxes nest: both the inner and the outer one get a size.
func TestAtomicInlineBlockNested(t *testing.T) {
	// An atomic box inside a block child of another atomic box: the
	// inner box is measured by a scratch pass nested inside the outer
	// one's scratch pass.
	g := tableBoxes(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<div id="o" style="display:inline-block"><div><div id="i" style="display:inline-block">`+
		`<div style="height:40pt;width:60pt"></div></div></div></div></div></body>`)
	o, i := g["o"], g["i"]
	if !near(i.Width, 60) || !near(i.Height, 40) {
		t.Errorf("inner = %vx%v, want 60x40", i.Width, i.Height)
	}
	if o.Width < i.Width || o.Height < i.Height {
		t.Errorf("outer %vx%v does not contain inner %vx%v", o.Width, o.Height, i.Width, i.Height)
	}
	// An inline-block whose content is another inline-block stays on
	// the inline path (no block content), but the inner atomic box must
	// still size the line it sits on.
	g2 := tableBoxes(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<div style="display:inline-block"><div id="i2" style="display:inline-block">`+
		`<div style="height:40pt;width:60pt"></div></div></div></div><div id="next">N</div></body>`)
	if i2 := g2["i2"]; !near(i2.Width, 60) || !near(i2.Height, 40) {
		t.Errorf("inner (inline path) = %vx%v, want 60x40", i2.Width, i2.Height)
	}
	if y := g2["next"].Y; y < 40 {
		t.Errorf("next block y = %v, want >= 40 (the line grew to fit the inner box)", y)
	}
}

// A float child inside an atomic box stays inside it.
func TestAtomicInlineBlockFloatChild(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<div id="a" style="display:inline-block;width:200pt">`+
		`<div style="float:left;width:50pt;height:10pt"></div><div>本文</div></div></div></body>`)
	a := g["a"]
	boxNear(t, "a.Width", a.Width, 200)
	if a.Height >= 30 {
		t.Errorf("a.Height = %v, want < 30", a.Height)
	}
}

// The atomic box's own background is painted exactly once.
func TestAtomicInlineBlockBackgroundPaintedOnce(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:450pt;font-size:10pt">`+
		`<div style="display:inline-block;background:rgba(255,0,0,0.5)"><div>中身</div></div></div></body>`)
	n := 0
	for _, f := range fills(pages) {
		if bgNear(f.Fill.R, 1) && bgNear(f.Fill.G, 0) && bgNear(f.Fill.B, 0) && bgNear(f.Fill.Alpha(), 0.5) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("red fills = %d, want 1", n)
	}
}
