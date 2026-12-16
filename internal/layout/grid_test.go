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

// Issue #441: a named grid nested in a flex item must contribute the
// sum of its columns to the item's intrinsic width. Primer's button
// content is a three-column grid (icon, label, trailing icon) inside
// a flex button; measuring the grid as its widest child alone dropped
// the icon column, the button came out too narrow, and the label
// wrapped mid-word inside it.
func TestNamedGridIntrinsicWidthInFlexItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<a style="display:flex;min-width:max-content;padding:0 12px;gap:8px">`+
		`<span style="display:grid;flex:1 0 auto;grid-template-columns:min-content minmax(0, auto) min-content;grid-template-areas:'leading text trailing'">`+
		`<span style="grid-area:leading;display:flex;margin-right:8px"><svg width="16" height="16"><path d="M0 0h16v16H0z"/></svg></span>`+
		`<span style="grid-area:text;word-break:break-word">Notifications</span>`+
		`</span></a></div></body>`)
	pos := textPos(pages[0])
	n, ok := pos["Notifications"]
	if !ok {
		t.Fatalf("label split into fragments: %v", pos)
	}
	if n[0] < 12+6 {
		// The label starts after the 16px (12pt) icon and its 8px
		// (6pt) right margin; a smaller offset means the icon column
		// took no room in the grid's own layout.
		t.Errorf("label x = %v, want at least 18 (icon + margin)", n[0])
	}
}

// Issue #441: a grid item with grid-column: span N must cover all N
// tracks. Primer's brand grid is repeat(12, minmax(0, 1fr)) with a
// single child spanning 12; placing the child in the first track
// alone squeezed the page hero into one twelfth of the width.
func TestGridColumnSpanCoversAllTracks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:repeat(12, minmax(0, 1fr));width:480px">`+
		`<div style="grid-column:auto/span 12"><p style="margin:0">Full width hero text</p></div>`+
		`<div style="grid-column:span 6"><p style="margin:0">Half</p></div>`+
		`<div><p style="margin:0">Cell</p></div></div></body>`)
	pos := textPos(pages[0])
	if _, ok := pos["Full width hero text"]; !ok {
		t.Fatalf("full-width text wrapped or missing: %v", pos)
	}
	if got := pos["Full width hero text"][0]; got != 0 {
		t.Errorf("span-12 text x = %v, want 0", got)
	}
	// The span-6 item starts a new row at the left edge, and the
	// plain item flows into the cell right of it (track width 30pt).
	if pos["Half"][1] <= pos["Full width hero text"][1] || pos["Half"][0] != 0 {
		t.Errorf("span-6 item at %v, want a new row at x=0", pos["Half"])
	}
	if pos["Cell"][1] != pos["Half"][1] || pos["Cell"][0] != 6*30 {
		t.Errorf("plain item at %v, want same row as Half at x=180", pos["Cell"])
	}
}

// A definite column whose span runs past the last track is cut
// there; the placement scan must still terminate.
func TestGridColumnSpanPastLastTrackTerminates(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:100px 100px 100px;width:300px">`+
		`<div style="grid-column:2 / span 3"><p style="margin:0">Cut</p></div></div></body>`)
	pos := textPos(pages[0])
	if got := pos["Cut"][0]; got != 75 {
		t.Errorf("cut item x = %v, want 75 (second track)", got)
	}
}

// A grid measured intrinsically (here as a flex item) whose only
// item spans every column must still take the item's width: the
// span's deficit is shared between the columns it crosses.
func TestNamedGridSpanningItemIntrinsicWidth(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<div style="display:grid;grid-template-columns:repeat(4, minmax(0, 1fr))">`+
		`<div style="grid-column:1 / -1"><p style="margin:0">Spanning hero text</p></div></div>`+
		`<div><p style="margin:0">After</p></div></div></body>`)
	pos := textPos(pages[0])
	span, ok := pos["Spanning hero text"]
	if !ok {
		t.Fatalf("spanning text wrapped: the grid measured too narrow: %v", pos)
	}
	if pos["After"][1] != span[1] || pos["After"][0] <= span[0] {
		t.Errorf("After at %v, want on the same row right of the spanning text at %v", pos["After"], span)
	}
}

// A grid-column start line beyond the explicit grid must not panic.
// Per CSS Grid (implicit grid), such a placement creates implicit
// auto-sized columns, so the item lands to the right of the explicit
// tracks instead of clamping onto the last one (Issue #761; seen on
// github.com, where a definite line met a smaller template).
func TestGridColumnBeyondExplicitGridCreatesImplicitTracks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:100px 100px 100px;width:300px">`+
		`<div style="grid-column:3"><p style="margin:0">Third</p></div>`+
		`<div style="grid-column:5"><p style="margin:0">Implicit</p></div></div></body>`)
	pos := textPos(pages[0])
	if pos["Implicit"][0] <= pos["Third"][0] {
		t.Errorf("implicit-column item x = %v, want right of the third track at %v", pos["Implicit"][0], pos["Third"][0])
	}
}

// Issue #761: Mynavi News' .c-gridList has one explicit column
// (grid-template-columns:auto) but places items in columns 2 and 3
// and rows 1-4 explicitly. Implicit columns must be created so the
// cards do not pile up. Assertions are relative, since auto track
// widths depend on content.
func TestGridImplicitColumnsFromDefinitePlacement(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:600px;display:grid;grid-template-columns:auto;grid-template-rows:auto">`+
		`<div style="grid-column:1/2;grid-row:1/4">ONE<br>ONE2<br>ONE3<br>ONE4</div>`+
		`<div style="grid-column:2/3;grid-row:1/2">TWO</div>`+
		`<div style="grid-column:2/3;grid-row:2/3">THREE</div>`+
		`<div style="grid-column:2/3;grid-row:3/4">FOUR</div>`+
		`<div style="grid-column:3/4;grid-row:1/2">FIVE</div></div></body>`)
	pos := textPos(pages[0])
	for _, k := range []string{"ONE", "TWO", "THREE", "FOUR", "FIVE"} {
		if _, ok := pos[k]; !ok {
			t.Fatalf("missing text %q: %v", k, pos)
		}
	}
	one, two, three, four, five := pos["ONE"], pos["TWO"], pos["THREE"], pos["FOUR"], pos["FIVE"]
	for _, k := range []string{"TWO", "THREE", "FOUR", "FIVE"} {
		if pos[k][0] <= one[0] {
			t.Errorf("%s x = %v, want right of ONE at %v", k, pos[k][0], one[0])
		}
	}
	for _, k := range []string{"THREE", "FOUR"} {
		if pos[k][0] != two[0] {
			t.Errorf("%s x = %v, want the same column as TWO at %v", k, pos[k][0], two[0])
		}
	}
	// TWO, THREE and FOUR sit on distinct rows, strictly ordered in
	// one direction (no overlap).
	d1, d2 := three[1]-two[1], four[1]-three[1]
	if d1 == 0 || d2 == 0 || (d1 > 0) != (d2 > 0) {
		t.Errorf("TWO/THREE/FOUR y = %v, %v, %v, want distinct ordered rows", two[1], three[1], four[1])
	}
	if five[0] <= two[0] {
		t.Errorf("FIVE x = %v, want right of TWO at %v", five[0], two[0])
	}
	if five[1] != two[1] {
		t.Errorf("FIVE y = %v, want the same row as TWO at %v", five[1], two[1])
	}
}

// Issue #761: a grid with implicit columns inside a flex item must
// not collapse in intrinsic sizing; both columns stay side by side.
func TestGridImplicitColumnsInFlexItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:600px"><div>`+
		`<div style="display:grid;grid-template-columns:auto">`+
		`<div style="grid-column:1">LEFT</div><div style="grid-column:2">RIGHT</div></div></div></div></body>`)
	pos := textPos(pages[0])
	if pos["RIGHT"][0] <= pos["LEFT"][0] {
		t.Errorf("RIGHT x = %v, want right of LEFT at %v", pos["RIGHT"][0], pos["LEFT"][0])
	}
	if pos["RIGHT"][1] != pos["LEFT"][1] {
		t.Errorf("RIGHT y = %v, want the same row as LEFT at %v", pos["RIGHT"][1], pos["LEFT"][1])
	}
}

// Issue #761: the intrinsic width of a grid (measured when it is a
// flex item with auto width) must count implicit columns too, i.e.
// namedGridWidths has to include them. Otherwise the grid is measured
// as one column wide, its sibling After lands on top of RIGHT, and the
// two overlap. With two columns counted, After sits right of RIGHT on
// the same line.
func TestGridImplicitColumnsIntrinsicWidthInFlexItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<div style="display:grid;grid-template-columns:auto">`+
		`<div style="grid-column:1">LEFT</div><div style="grid-column:2">RIGHT</div></div>`+
		`<div>After</div></div></body>`)
	pos := textPos(pages[0])
	if pos["After"][0] <= pos["RIGHT"][0] {
		t.Errorf("After x = %v, want right of RIGHT at %v", pos["After"][0], pos["RIGHT"][0])
	}
	if !flexNear(pos["After"][1], pos["RIGHT"][1]) {
		t.Errorf("After y = %v, want the same row as RIGHT at %v", pos["After"][1], pos["RIGHT"][1])
	}
}

// Issue #438: when the flex factors sum to less than 1, only that
// fraction of the free space is distributed (CSS Grid §7.7): in a
// 770px container, 0.25fr 0.25fr gives two 192.5px tracks and the
// rest of the width stays empty.
func TestGridFlexFactorsBelowOneLeaveRemainder(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:0.25fr 0.25fr;width:770px">`+
		`<div>L</div><div>R</div></div></body>`)
	pos := textPos(pages[0])
	if got := pos["R"][0]; !flexNear(got, 192.5*0.75) {
		t.Errorf("R x = %v, want %v (a 192.5px first track)", got, 192.5*0.75)
	}
	if pos["R"][1] != pos["L"][1] {
		t.Errorf("R should share L's row: %v", pos)
	}
}

// Issue #438: fr tracks other than 1fr share the free space in
// proportion to their factors (dev.to's two-column layout is
// 2fr 5fr). Each item holds a 1fr 1fr grid, so the start of its
// second half shows the item's width: 770px splits into 220px and
// 550px, side by side.
func TestGridFlexFactorsShareFreeSpace(t *testing.T) {
	half := func(a, b string) string {
		return `<div style="display:grid;grid-template-columns:1fr 1fr">` +
			`<p style="margin:0">` + a + `</p><p style="margin:0">` + b + `</p></div>`
	}
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:2fr 5fr;width:770px">`+
		`<div>`+half("A1", "A2")+`</div><div>`+half("B1", "B2")+`</div></div></body>`)
	pos := textPos(pages[0])
	for _, want := range []struct {
		text string
		x    float64 // pt
	}{
		{"A1", 0},
		{"A2", 110 * 0.75},
		{"B1", 220 * 0.75},
		{"B2", (220 + 275) * 0.75},
	} {
		got, ok := pos[want.text]
		if !ok {
			t.Fatalf("%s missing: %v", want.text, pos)
		}
		if !flexNear(got[0], want.x) {
			t.Errorf("%s x = %v, want %v", want.text, got[0], want.x)
		}
		if got[1] != pos["A1"][1] {
			t.Errorf("%s y = %v, want the same row as A1 (%v)", want.text, got[1], pos["A1"][1])
		}
	}
}

// Issue #761: an item whose grid-column is "auto / 5" has end line 5
// and span 1, so it starts at the 4th track. The grid has only three
// explicit columns, so that track is implicit and starts at 300px.
func TestGridColumnEndLineOnlyPlacement(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:100px 100px 100px;width:300px">`+
		`<div style="grid-column:auto / 5">EndOnly</div></div></body>`)
	pos := textPos(pages[0])
	got, ok := pos["EndOnly"]
	if !ok {
		t.Fatalf("EndOnly missing: %v", pos)
	}
	if want := 300 * 0.75; !flexNear(got[0], want) {
		t.Errorf("EndOnly x = %v, want %v", got[0], want)
	}
}

// Issue #761: negative lines count from the end of the explicit grid,
// so grid-column:-1 names the last explicit line. Using that line as
// the start leaves no explicit track to occupy, so the item lands in
// the implicit column right after the explicit ones (x = 300px).
func TestGridColumnNegativeStartLineAtExplicitEnd(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:100px 100px 100px;width:300px">`+
		`<div style="grid-column:-1">NegEnd</div></div></body>`)
	pos := textPos(pages[0])
	got, ok := pos["NegEnd"]
	if !ok {
		t.Fatalf("NegEnd missing: %v", pos)
	}
	if want := 300 * 0.75; !flexNear(got[0], want) {
		t.Errorf("NegEnd x = %v, want %v", got[0], want)
	}
}

// Issue #827: grid-template-rows was dropped, so every row collapsed
// to its content height. On Yomiuri Shimbun's front page the header
// grid declares rows of 80px and 48px; with the rows ignored, the
// global navigation belt rendered one row too high, in white text on
// the white part of the header, and its indigo band stayed empty.
func TestGridTemplateRowsFixedSizes(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-template-columns:100px 100px;grid-template-rows:80px 48px"><div>A</div><div>B</div><div>C</div><div>D</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["C"][1]-pos["A"][1], 60) || !flexNear(pos["D"][1], pos["C"][1]) {
		t.Fatalf("second row should start 80px (60pt) below the first: %v", pos)
	}
}

func TestGridTemplateRowsWithAreasAndDefiniteHeight(t *testing.T) {
	pages := run(t, `<style>
		body { margin: 0 }
		section { display: grid; width: 320px; height: 128px;
			grid-template-areas: "logo subnav" "belt belt";
			grid-template-columns: 100px 1fr;
			grid-template-rows: 80px 48px }
	</style><section>
		<div style="grid-area:logo">Logo</div>
		<div style="grid-area:subnav">Sub</div>
		<div style="grid-area:belt">Belt</div>
	</section>`)
	pos := textPos(pages[0])
	if !flexNear(pos["Belt"][1]-pos["Logo"][1], 60) || !flexNear(pos["Sub"][1], pos["Logo"][1]) {
		t.Fatalf("belt should sit in the 80px first row's next track: %v", pos)
	}
}

func TestGridTemplateRowsFlexSharesDefiniteHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;height:200px;grid-template-columns:100px;grid-template-rows:1fr 1fr"><div>A</div><div>B</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1]-pos["A"][1], 75) {
		t.Fatalf("two 1fr rows in a 200px grid should split at 100px (75pt): %v", pos)
	}
}

func TestGridTemplateRowsInShorthand(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-template:'a' 80px 'b' 48px / 100px"><div style="grid-area:a">A</div><div style="grid-area:b">B</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1]-pos["A"][1], 60) {
		t.Fatalf("shorthand row size 80px should separate the rows by 60pt: %v", pos)
	}
}

// Issue #827 (review follow-up): a minmax(<length>, <flex>) row
// keeps its length as a floor even when the grid's height is
// indefinite: the row is 100px tall although its content is one
// short line.
func TestGridTemplateRowsMinmaxFloorIndefiniteHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-template-columns:100px;grid-template-rows:minmax(100px, 1fr) 20px"><div>A</div><div>B</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1]-pos["A"][1], 75) {
		t.Fatalf("minmax(100px, 1fr) row should floor at 100px (75pt) without a definite height: %v", pos)
	}
}

// The size of an fr is found from the space the non-flex rows
// leave, not from what remains after subtracting the flex rows'
// minimums: minmax(40px, 1fr) and 1fr in a 100px grid split 50/50.
func TestGridTemplateRowsFlexFoundFromNonFlexSpace(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;height:100px;grid-template-columns:100px;grid-template-rows:minmax(40px, 1fr) 1fr"><div>A</div><div>B</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1]-pos["A"][1], 37.5) {
		t.Fatalf("rows should split 50px/50px (37.5pt): %v", pos)
	}
}

// A flex row whose minimum exceeds its share is frozen at the
// minimum and the other row takes what is left: minmax(80px, 1fr)
// and 1fr in a 100px grid give 80px and 20px.
func TestGridTemplateRowsFlexFrozenAtMinimum(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;height:100px;grid-template-columns:100px;grid-template-rows:minmax(80px, 1fr) 1fr"><div>A</div><div>B</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1]-pos["A"][1], 60) {
		t.Fatalf("first row should freeze at 80px (60pt): %v", pos)
	}
}

// A spanning item's excess is distributed over its spanned rows
// before the flex resolution, so two 1fr rows in a 200px grid stay
// equal (100px each) under a 150px spanning item.
func TestGridTemplateRowsSpanningItemAcrossFlexRows(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;height:200px;grid-template-columns:100px 100px;grid-template-rows:1fr 1fr;grid-template-areas:'a b' 'a c'"><div style="grid-area:a"><div style="height:150px"></div></div><div style="grid-area:b">B</div><div style="grid-area:c">C</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["C"][1]-pos["B"][1], 75) {
		t.Fatalf("rows should stay 100px (75pt) each under the spanning item: %v", pos)
	}
}

// grid-template-rows: none after a grid-template shorthand clears
// the shorthand's row sizes (the rows fall back to content height).
func TestGridTemplateRowsNoneClearsShorthand(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-template:'a' 80px 'b' 48px / 100px;grid-template-rows:none"><div style="grid-area:a">A</div><div style="grid-area:b">B</div></section></body>`)
	pos := textPos(pages[0])
	if d := pos["B"][1] - pos["A"][1]; d <= 0 || d >= 30 {
		t.Fatalf("rows should be content-sized after grid-template-rows: none, got delta %v in %v", d, pos)
	}
}

// Row sizes written in a grid-template-areas value are not part of
// that property's grammar and must not size the rows.
func TestGridTemplateAreasRowSizesIgnored(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-template-columns:100px;grid-template-areas:'a' 80px 'b' 48px"><div style="grid-area:a">A</div><div style="grid-area:b">B</div></section></body>`)
	pos := textPos(pages[0])
	if d := pos["B"][1] - pos["A"][1]; d <= 0 || d >= 30 {
		t.Fatalf("rows should be content-sized, got delta %v in %v", d, pos)
	}
}

// grid-template-rows alone does not turn a column-flow grid into a
// named grid: the items still flow down the rows and across.
func TestGridTemplateRowsAloneKeepsColumnFlow(t *testing.T) {
	pages := run(t, `<body style="margin:0"><section style="display:grid;width:400px;grid-auto-flow:column;grid-template-rows:80px 48px"><div>A</div><div>B</div><div>C</div></section></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][1], pos["A"][1]) || pos["B"][0] <= pos["A"][0] {
		t.Fatalf("column flow should place B beside A, not below: %v", pos)
	}
}
