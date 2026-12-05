package layout

import "testing"

func TestResponsiveGridColumns(t *testing.T) {
	for _, tc := range []struct {
		name, columns, width string
		secondX              float64
		thirdWraps           bool
	}{
		{"desktop", "repeat(auto-fill, minmax(280px, 1fr))", "960px", 242.5, false},
		{"tablet", "repeat(auto-fill, minmax(280px, 1fr))", "600px", 228.75, true},
		{"mobile", "1fr", "400px", 0, true},
		{"collapse empty tracks", "repeat(auto-fit, minmax(180px, 1fr))", "960px", 242.5, false},
		{"keep empty tracks", "repeat(auto-fill, minmax(180px, 1fr))", "960px", 145.5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, `<body style="margin:0"><section style="display:grid;gap:10px;width:`+tc.width+
				`;grid-template-columns:`+tc.columns+`"><div>A</div><div>B</div><div>C</div></section></body>`)
			pos := textPos(pages[0])
			if !flexNear(pos["B"][0], tc.secondX) || (pos["C"][1] > pos["A"][1]) != tc.thirdWraps {
				t.Fatalf("unexpected grid positions: %v", pos)
			}
		})
	}
}

// Issue #389: an integer repeat() expands at parse time, so the
// Tailwind form repeat(4, minmax(0, 1fr)) lays out four columns.
func TestGridRepeatColumns(t *testing.T) {
	for _, tc := range []struct {
		name, columns string
		fourAcross    bool
	}{
		{"tailwind minmax", "repeat(4, minmax(0, 1fr))", true},
		{"fr", "repeat(4, 1fr)", true},
		{"fixed", "repeat(2, 100px)", false},
		{"mixed", "repeat(2, 50px 1fr)", true},
		{"nested is invalid", "repeat(2, repeat(2, 1fr))", false},
		{"zero is invalid", "repeat(0, 1fr)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, `<body style="margin:0"><section style="display:grid;gap:10px;width:800px;grid-template-columns:`+tc.columns+`"><div>A</div><div>B</div><div>C</div><div>D</div></section></body>`)
			pos := textPos(pages[0])
			sameRow := pos["B"][1] == pos["A"][1] && pos["B"][0] > pos["A"][0]
			if tc.fourAcross {
				if !sameRow || pos["D"][1] != pos["A"][1] || pos["D"][0] <= pos["C"][0] {
					t.Fatalf("want A B C D across one row, got %v", pos)
				}
			} else if tc.columns == "repeat(2, 100px)" {
				if !sameRow || pos["C"][1] <= pos["A"][1] {
					t.Fatalf("want A B across, C wrapped, got %v", pos)
				}
			} else {
				// An invalid track list leaves a single column.
				if sameRow {
					t.Fatalf("want stacked items for %s, got %v", tc.columns, pos)
				}
			}
		})
	}
}

func TestEmptyClipHidesPositionedCardLabel(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;position:relative">Visible
		<span style="position:absolute;width:1px;height:1px;clip:rect(0, 0, 0, 0)">Hidden</span>
		<span style="position:absolute;top:20px;clip:rect(0 0 0 0);clip:auto">Reset</span>
	</div></body>`)
	pos := textPos(pages[0])
	if len(pos) != 2 {
		t.Fatalf("expected only visible text and reset label, got %v", pos)
	}
	for _, label := range []string{"Visible", "Reset"} {
		if _, ok := pos[label]; !ok {
			t.Errorf("missing %q in %v", label, pos)
		}
	}
}

func TestGridStretchAlignsFlexCardFooters(t *testing.T) {
	pages := run(t, `<style>
		body { margin:0 }
		section { display:grid; width:600px; grid-template-columns:repeat(auto-fill, minmax(280px, 1fr)) }
		article { display:flex; flex-direction:column; padding:12px }
		div { flex:1 }
	</style><section><article><div>Short</div><footer>A</footer></article>
	<article><div>Longer<br>description</div><footer>B</footer></article></section>`)
	pos := textPos(pages[0])
	if pos["B"][0] <= pos["A"][0] || !flexNear(pos["A"][1], pos["B"][1]) {
		t.Fatalf("footers should align across the row: %v", pos)
	}
}

func TestGridPercentageRowGapUsesDefiniteHeight(t *testing.T) {
	pages := layoutWithFonts(t, `<body style="margin:0">
	<section style="display:grid;height:200px;row-gap:10%">
		<div>A</div><div>B</div>
	</section></body>`, Options{}, invoiceFonts(t))
	pos := textPos(pages[0])
	if gap := pos["B"][1] - pos["A"][1]; gap <= 15 {
		t.Fatalf("row baselines should be separated by the 15pt gap plus line height: %v", pos)
	}
}

func TestGridAbsoluteChildIgnoresFlexDirection(t *testing.T) {
	pages := layoutWithFonts(t, `<body style="margin:0">
	<section style="display:grid;position:relative;width:600px;flex-direction:row-reverse">
		<div>A</div><span style="position:absolute">B</span>
	</section></body>`, Options{}, invoiceFonts(t))
	pos := textPos(pages[0])
	if !flexNear(pos["A"][0], pos["B"][0]) {
		t.Fatalf("absolute child should start at the grid origin: %v", pos)
	}
}

func TestNamedGridPlacesItemsByArea(t *testing.T) {
	pages := run(t, `<style>
		body { margin: 0 }
		section { display: grid; width: 320px; gap: 8px;
			grid-template: "icon title end" 1fr "icon detail end" / min-content minmax(0,auto) 60px }
	</style><section>
		<div style="grid-area:title">Title</div>
		<div style="grid-area:detail">Detail</div>
		<div style="grid-area:end">End</div>
		<div style="grid-area:icon;width:16px">X</div>
	</section>`)
	pos := textPos(pages[0])
	if len(pos) != 4 || !flexNear(pos["Title"][0], 18) || pos["X"][0] != 0 ||
		!flexNear(pos["Title"][1], pos["X"][1]) ||
		pos["Detail"][0] != pos["Title"][0] || pos["Detail"][1] <= pos["Title"][1] ||
		pos["End"][0] != 195 {
		t.Fatalf("unexpected named grid positions: %v", pos)
	}
}

func TestNamedGridAreasAndColumnsLonghands(t *testing.T) {
	pages := run(t, `<style>
		body { margin: 0 }
		section { display: grid; width: 320px;
			grid-template-areas: "status title info" "status detail info";
			grid-template-columns: min-content minmax(30%, 1fr) minmax(0, max-content) }
	</style><section>
		<div style="grid-area:title">Title</div>
		<div style="grid-area:detail">Detail</div>
		<div style="grid-area:info">Info</div>
		<div style="grid-area:status;width:16px">X</div>
	</section>`)
	pos := textPos(pages[0])
	if len(pos) != 4 || !flexNear(pos["Title"][0], 12) || pos["X"][0] != 0 ||
		!flexNear(pos["Title"][1], pos["X"][1]) ||
		pos["Info"][0] <= pos["Title"][0] || pos["Detail"][1] <= pos["Title"][1] {
		t.Fatalf("unexpected named grid positions: %v", pos)
	}
}
