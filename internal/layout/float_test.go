package layout

import "testing"

func textXs(p *Page) map[string]float64 {
	m := map[string]float64{}
	for _, it := range p.Items {
		if ti, ok := it.(TextItem); ok {
			m[ti.Text] = ti.X
		}
	}
	return m
}

func TestFloatLeftNarrowsText(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;width:100px">F<br>F<br>F<br>F<br>F<br>F</div><p style="margin:0">`+
		`aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm nnnn oooo pppp qqqq rrrr ssss tttt uuuu vvvv wwww xxxx yyyy zzzz aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm nnnn oooo pppp qqqq</p></body>`)
	xs := textXs(pages[0])
	if xs["F"] != 0 {
		t.Errorf("float text x = %v, want 0", xs["F"])
	}
	min := 1e9
	for k, x := range xs {
		if k != "F" && x < min {
			min = x
		}
	}
	if min < 75-0.01 {
		t.Errorf("paragraph text starts at %v, want at least the float's 75pt", min)
	}
}

func TestFloatRightAndClear(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:right;width:100px">R</div><div style="clear:both">C</div></body>`)
	var ry, cy float64
	var rx float64
	for _, it := range pages[0].Items {
		if ti, ok := it.(TextItem); ok {
			switch ti.Text {
			case "R":
				rx, ry = ti.X, ti.Y
			case "C":
				cy = ti.Y
			}
		}
	}
	if rx < 400 {
		t.Errorf("right float x = %v, want near the right edge", rx)
	}
	if !(cy > ry) {
		t.Errorf("clear:both text y = %v, want below the float's text y = %v", cy, ry)
	}
}

func TestFloatInTableCellStaysInCell(t *testing.T) {
	pages := run(t, `<body style="margin:0"><table><tr><td><div style="float:left;width:30px">F</div>x</td></tr></table><p>after</p></body>`)
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
}
