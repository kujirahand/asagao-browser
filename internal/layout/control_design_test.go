package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// Issue #637: icon-only buttons such as the Wikipedia table of contents
// toggle (Codex cdx-button--icon-only) must honor min/max sizes, paint
// their mask icon and respect the author's border.

func ctrlNear(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// maskIconSpan is a Codex-style icon: a 20px span painted with a
// background color through a mask image.
func maskIconSpan() string {
	return `<span style="display:inline-block;width:20px;height:20px;background-color:#202122;mask-image:url(` +
		circleMaskURI() + `);mask-size:20px;mask-position:center;mask-repeat:no-repeat"></span>`
}

// iconOnlyButton is the toggle's markup: an icon-only button with a
// visually hidden label. style is appended to the button's style.
func iconOnlyButton(style string) string {
	return `<button style="padding:0;background-color:transparent;` + style + `">` + maskIconSpan() +
		`<span style="position:absolute;width:1px;height:1px;overflow:hidden">Toggle</span></button>`
}

func lineItemsAll(pages []*Page) []LineItem {
	var out []LineItem
	for _, p := range pages {
		for _, it := range p.Items {
			if li, ok := it.(LineItem); ok {
				out = append(out, li)
			}
		}
	}
	return out
}

func sameColor(a, b css.Color) bool {
	return ctrlNear(a.R, b.R) && ctrlNear(a.G, b.G) && ctrlNear(a.B, b.B) && ctrlNear(a.Alpha(), b.Alpha())
}

func TestControlMinSizeIconOnlyButton(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+iconOnlyButton("min-width:32px;min-height:32px;border:1px solid transparent")+`</body>`)
	c := controlByKind(t, pages, "button")
	if !ctrlNear(c.W, 24) || !ctrlNear(c.H, 24) {
		t.Errorf("icon-only button = %v x %v pt, want 24 x 24 (32px)", c.W, c.H)
	}
}

func TestControlMaxSizeShrinks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><input type="text" style="max-width:50px;max-height:10px"></body>`)
	c := controlByKind(t, pages, "text")
	if !ctrlNear(c.W, 37.5) || !ctrlNear(c.H, 7.5) {
		t.Errorf("text input = %v x %v pt, want 37.5 x 7.5", c.W, c.H)
	}
	pages = run(t, `<body style="margin:0"><button style="max-width:40px">A rather long button label</button></body>`)
	if c := controlByKind(t, pages, "button"); !ctrlNear(c.W, 30) {
		t.Errorf("button width = %v pt, want 30 (max-width 40px)", c.W)
	}
	// A percentage max-width resolves against the containing block.
	pages = run(t, `<body style="margin:0"><div style="width:100px"><input type="text" style="max-width:100%"></div></body>`)
	if c := controlByKind(t, pages, "text"); !ctrlNear(c.W, 75) {
		t.Errorf("text input width = %v pt, want 75 (max-width 100%% of 100px)", c.W)
	}
	// min-width wins over max-width.
	pages = run(t, `<body style="margin:0"><input type="text" style="min-width:60px;max-width:20px"></body>`)
	if c := controlByKind(t, pages, "text"); !ctrlNear(c.W, 45) {
		t.Errorf("text input width = %v pt, want 45 (min-width wins)", c.W)
	}
}

// Without binding limits a control keeps its default size.
func TestControlSizeUnchangedWithoutLimits(t *testing.T) {
	for _, tc := range []struct{ kind, plain, limited string }{
		{"text", `<input type="text">`, `<input type="text" style="min-width:1px;max-width:1000px;min-height:1px;max-height:1000px">`},
		{"button", `<button>Go</button>`, `<button style="min-width:1px;max-width:1000px;min-height:1px;max-height:1000px">Go</button>`},
		{"checkbox", `<input type="checkbox">`, `<input type="checkbox" style="min-width:1px;max-width:1000px">`},
	} {
		a := controlByKind(t, run(t, `<body style="margin:0">`+tc.plain+`</body>`), tc.kind)
		b := controlByKind(t, run(t, `<body style="margin:0">`+tc.limited+`</body>`), tc.kind)
		if !ctrlNear(a.W, b.W) || !ctrlNear(a.H, b.H) {
			t.Errorf("%s: %v x %v with non-binding limits, want %v x %v", tc.kind, b.W, b.H, a.W, a.H)
		}
	}
	c := controlByKind(t, run(t, `<body style="margin:0"><input type="checkbox"></body>`), "checkbox")
	if !ctrlNear(c.W, 10) || !ctrlNear(c.H, 10) {
		t.Errorf("checkbox = %v x %v, want 10 x 10", c.W, c.H)
	}
}

func TestControlButtonMaskIcon(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+iconOnlyButton("min-width:32px;min-height:32px")+`</body>`)
	c := controlByKind(t, pages, "button")
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the tinted mask icon)", len(bgs))
	}
	bg := bgs[0]
	if !strings.HasPrefix(bg.Src, "data:image/png;base64,") {
		t.Fatalf("icon src = %.40s, want a tinted PNG data URI", bg.Src)
	}
	// The 20px (15pt) icon is centered in the 24pt button.
	if !ctrlNear(bg.W, 15) || !ctrlNear(bg.H, 15) ||
		!ctrlNear(bg.X, c.X+4.5) || !ctrlNear(bg.Y, c.Y+4.5) {
		t.Errorf("icon box = (%v,%v) %v x %v, want 15 x 15 centered in %+v", bg.X, bg.Y, bg.W, bg.H, c)
	}
}

func TestControlFrameBorder(t *testing.T) {
	// A transparent author border draws no frame lines.
	pages := run(t, `<body style="margin:0">`+iconOnlyButton("border:1px solid transparent")+`</body>`)
	if ls := lineItemsAll(pages); len(ls) != 0 {
		t.Errorf("transparent border drew %d lines: %+v", len(ls), ls)
	}
	// An explicit color is used, at the CSS width.
	pages = run(t, `<body style="margin:0"><button style="border:2px solid red">Go</button></body>`)
	ls := lineItemsAll(pages)
	if len(ls) != 4 {
		t.Fatalf("red border drew %d lines, want 4", len(ls))
	}
	red := css.Color{R: 1, A: 1, HasAlpha: true}
	for _, li := range ls {
		if !sameColor(li.Color, red) || !ctrlNear(li.LineWidth, 1.5) {
			t.Errorf("line %+v, want red at 1.5pt", li)
		}
	}
	// A side with border-style none draws nothing.
	pages = run(t, `<body style="margin:0"><button style="border:1px solid red;border-left:none">Go</button></body>`)
	if ls := lineItemsAll(pages); len(ls) != 3 {
		t.Errorf("border-left:none drew %d lines, want 3", len(ls))
	}
	// Without an author border the fixed gray frame stays.
	for _, src := range []string{`<button>Go</button>`, `<input type="text">`} {
		ls := lineItemsAll(run(t, `<body style="margin:0">`+src+`</body>`))
		if len(ls) != 4 {
			t.Fatalf("%s: %d frame lines, want 4", src, len(ls))
		}
		for _, li := range ls {
			if !sameColor(li.Color, ctrlBorderColor) || !ctrlNear(li.LineWidth, ctrlBorderWidth) {
				t.Errorf("%s: line %+v, want the default gray frame", src, li)
			}
		}
	}
}

// An explicit border: none (or border-style: none, or border: 0 from a
// stylesheet) removes the frame: an explicit style is distinguishable
// from the UA default through BorderStyleSet.
func TestControlFrameBorderNone(t *testing.T) {
	for _, src := range []string{
		`<button style="border:none">Go</button>`,
		`<button style="border-style:none">Go</button>`,
		`<button style="border-top-style:none;border-right-style:none;border-bottom-style:none;border-left-style:none">Go</button>`,
	} {
		if ls := lineItemsAll(run(t, `<body style="margin:0">`+src+`</body>`)); len(ls) != 0 {
			t.Errorf("%s: %d frame lines, want 0", src, len(ls))
		}
	}
	pages := run(t, `<style>button { border: 0 }</style><body style="margin:0"><button>Go</button></body>`)
	if ls := lineItemsAll(pages); len(ls) != 0 {
		t.Errorf("stylesheet border: 0: %d frame lines, want 0", len(ls))
	}
}

// A border color on its own draws nothing: in CSS a border needs a
// style, and the initial style is none.
func TestControlFrameBorderColorOnly(t *testing.T) {
	pages := run(t, `<body style="margin:0"><button style="border-color:red">Go</button></body>`)
	if ls := lineItemsAll(pages); len(ls) != 0 {
		t.Errorf("border-color only: %d frame lines, want 0", len(ls))
	}
}

// A mask icon larger than the button in one dimension is shrunk by a
// single scale factor, keeping its aspect ratio.
func TestControlButtonMaskIconShrunkKeepsRatio(t *testing.T) {
	wide := `<span style="display:inline-block;width:40px;height:10px;background-color:#202122;mask-image:url(` +
		circleMaskURI() + `);mask-size:40px 10px;mask-position:center;mask-repeat:no-repeat"></span>`
	src := `<button style="padding:0;background-color:transparent;max-width:20px">` + wide +
		`<span style="position:absolute;width:1px;height:1px;overflow:hidden">Toggle</span></button>`
	pages := run(t, `<body style="margin:0">`+src+`</body>`)
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1", len(bgs))
	}
	bg := bgs[0]
	// The 30pt-wide icon is scaled to the 15pt (20px) button width, and
	// the height follows the same 0.5 factor: 7.5pt -> 3.75pt.
	if !ctrlNear(bg.W, 15) || !ctrlNear(bg.H, 3.75) {
		t.Errorf("shrunk icon = %v x %v pt, want 15 x 3.75 (aspect kept)", bg.W, bg.H)
	}
}
