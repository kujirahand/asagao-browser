package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

const cqRed = "#ff0000"

func cqCompute(t *testing.T, src string) (*dom.Document, *Computed) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	env := Media{Type: "screen", Width: 800, Height: 600}
	return doc, ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: env})
}

func isRed(t *testing.T, c *Computed, n *dom.Node) bool {
	t.Helper()
	return c.Style(n).Color == mustColor(t, cqRed)
}

func TestParseContainerQuery(t *testing.T) {
	for _, c := range []struct {
		in    string
		name  string
		axes  uint8
		never bool
	}{
		{"(min-width: 400px)", "", cqAxisInline, false},
		{"Sidebar (min-width: 400px)", "Sidebar", cqAxisInline, false},
		{"not (min-width: 400px)", "", cqAxisInline, false},
		{"card not (max-width: 400px)", "card", cqAxisInline, false},
		{"(400px <= width <= 800px)", "", cqAxisInline, false},
		{"(min-inline-size: 400px) and (max-inline-size: 900px)", "", cqAxisInline, false},
		{"(min-height: 100px)", "", cqAxisBlock, false},
		{"(height < 300px)", "", cqAxisBlock, false},
		{"(block-size >= 200px)", "", cqAxisBlock, false},
		{"(100px <= block-size <= 200px)", "", cqAxisBlock, false},
		{"(inline-size > 100px)", "", cqAxisInline, false},
		{"(block-size)", "", cqAxisBlock, false},
		{"(inline-size)", "", cqAxisInline, false},
		{"(min-width: 100px) and (max-block-size: 900px)", "", cqAxisInline | cqAxisBlock, false},
		{"style(--x: 1)", "", 0, true},
		{"card style(--x: 1)", "", 0, true},
		{"scroll-state(stuck: top)", "", 0, true},
		{"(orientation: landscape)", "", 0, true},
		{"(min-width: 1px) or (max-width: 5px)", "", 0, true},
		{"(min-width: bogus)", "", 0, true},
		{"", "", 0, true},
	} {
		q := parseContainerQuery(c.in)
		if q.never != c.never {
			t.Errorf("%q: never = %v, want %v", c.in, q.never, c.never)
			continue
		}
		if c.never {
			continue
		}
		if q.name != c.name || q.axes != c.axes {
			t.Errorf("%q: name %q axes %d, want %q %d", c.in, q.name, q.axes, c.name, c.axes)
		}
	}
}

func TestContainerQueryStaysUnevaluatedInRules(t *testing.T) {
	env := Media{Type: "screen", Width: 800, Height: 600}
	rules, _ := parseSheetEnv(`@container a (min-width: 1px) { p { color: red } @container (max-width: 9px) { b { color: blue } } } i { color: green }`, nil, &env)
	if len(rules) != 3 {
		t.Fatalf("got %d rules, want 3", len(rules))
	}
	if len(rules[0].cq) != 1 || rules[0].cq[0].name != "a" {
		t.Errorf("p rule cq = %+v", rules[0].cq)
	}
	if len(rules[1].cq) != 2 || rules[1].cq[0].name != "a" || rules[1].cq[1].name != "" {
		t.Errorf("nested b rule cq = %+v", rules[1].cq)
	}
	if len(rules[2].cq) != 0 {
		t.Errorf("i rule outside @container has cq %+v", rules[2].cq)
	}

	// The condition does not depend on the media environment, and an
	// @container inside @media follows the @media.
	small := Media{Type: "screen", Width: 50, Height: 50}
	rules, _ = parseSheetEnv(`@container (min-width: 1px) { p { color: red } } @media (min-width: 100px) { @container (min-width: 1px) { b { color: blue } } }`, nil, &small)
	if len(rules) != 1 || len(rules[0].cq) != 1 {
		t.Errorf("small env: got %d rules, want only the top-level @container rule", len(rules))
	}
	rules, _ = parseSheetEnv(`@media (min-width: 100px) { @container (min-width: 1px) { b { color: blue } } }`, nil, &env)
	if len(rules) != 1 || len(rules[0].cq) != 1 {
		t.Errorf("@container inside @media: %+v", rules)
	}

	// Without an environment @container is skipped with a warning.
	w := &warn.Collector{}
	rules, _ = parseSheetEnv(`@container (min-width: 1px) { p { color: red } }`, w, nil)
	if len(rules) != 0 || !w.Has("css-at-rule") {
		t.Errorf("nil env: %d rules, warning %v", len(rules), w.Has("css-at-rule"))
	}
}

func TestContainerSelection(t *testing.T) {
	// No container: false, with no fallback to the viewport (800px wide).
	doc, c := cqCompute(t, `<style>@container (min-width: 1px) { p { color: `+cqRed+` } }</style><p>x</p>`)
	if isRed(t, c, find(doc.Body, "p")) {
		t.Error("@container without a container applied")
	}

	// A name that does not match is skipped, even when it is nearer.
	doc, c = cqCompute(t, `<style>
		.a { container: a / inline-size; width: 600px }
		.b { container-type: inline-size; width: 100px }
		@container a (min-width: 500px) { p.x { color: `+cqRed+` } }
		@container (min-width: 500px) { p.y { color: `+cqRed+` } }
	</style><div class="a"><div class="b"><p class="x">x</p><p class="y">y</p></div></div>`)
	if !isRed(t, c, find(doc.Body, "p")) {
		t.Error("named query did not skip the unnamed nearer container")
	}
	if isRed(t, c, findAll(doc.Body, "p")[1]) {
		t.Error("unnamed query used a farther container instead of the nearest")
	}

	// A height query skips an inline-size container.
	doc, c = cqCompute(t, `<style>
		.a { container-type: size; width: 600px; height: 400px }
		.b { container-type: inline-size; width: 100px }
		@container (min-height: 300px) { p { color: `+cqRed+` } }
	</style><div class="a"><div class="b"><p>x</p></div></div>`)
	if !isRed(t, c, find(doc.Body, "p")) {
		t.Error("height query did not skip the inline-size container")
	}

	// A size container with an auto height does not answer a height query.
	doc, c = cqCompute(t, `<style>
		.a { container-type: size; width: 600px }
		@container (min-height: 0.5px) { p { color: `+cqRed+` } }
	</style><div class="a"><p>x</p></div>`)
	if isRed(t, c, find(doc.Body, "p")) {
		t.Error("height query applied to an auto-height container")
	}

	// An element is not its own container; its ::before is queried
	// against the originating element.
	doc, c = cqCompute(t, `<style>
		.c { container-type: inline-size; width: 600px }
		@container (min-width: 500px) { .c { color: `+cqRed+` } .c::before { content: "x" } }
	</style><div class="c"></div>`)
	div := find(doc.Body, "div")
	if isRed(t, c, div) {
		t.Error("an element queried itself")
	}
	if len(c.generated[div]) == 0 {
		t.Error("::before did not use its originating element as the container")
	}
}

func TestContainerInitialApproximation(t *testing.T) {
	for _, tc := range []struct {
		name, css string
		want      bool
	}{
		{"absolute width", "width: 600px", true},
		{"too narrow", "width: 400px", false},
		{"percentage width", "width: 50%", false},
		{"auto width", "", false},
		{"border-box content", "width: 600px; box-sizing: border-box; padding: 0 50px", true},
		{"border-box too small", "width: 600px; box-sizing: border-box; padding: 0 60px", false},
		{"border-box border", "width: 600px; box-sizing: border-box; border: 50px solid black", true},
	} {
		doc, c := cqCompute(t, `<style>
			.c { container-type: inline-size; `+tc.css+` }
			@container (min-width: 500px) { p { color: `+cqRed+` } }
		</style><div class="c"><p>x</p></div>`)
		if got := isRed(t, c, find(doc.Body, "p")); got != tc.want {
			t.Errorf("%s: applied = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestResolveContainer(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.c { container-type: inline-size }
		@container (min-width: 400px) { p { color: `+cqRed+` } }
	</style><div class="c"><p>x</p></div>`)
	div, p := find(doc.Body, "div"), find(doc.Body, "p")
	if isRed(t, c, p) {
		t.Fatal("auto-width container matched before layout")
	}
	p0 := c.Style(p)
	if c.ContainerRewalks() != 0 {
		t.Errorf("rewalks before any resolve = %d", c.ContainerRewalks())
	}

	if !c.ResolveContainer(div, 500, 0, false) {
		t.Fatal("500px did not change the result")
	}
	p1 := c.Style(p)
	if !isRed(t, c, p) || p1 == p0 {
		t.Errorf("after 500px: red %v, new Style %v", isRed(t, c, p), p1 != p0)
	}
	rewalks := c.ContainerRewalks()
	if rewalks == 0 {
		t.Error("ContainerRewalks did not count the re-styled nodes")
	}

	// The same result: nothing changes, the Style pointer stays.
	if c.ResolveContainer(div, 600, 0, false) {
		t.Error("an unchanged result reported a change")
	}
	if c.Style(p) != p1 || c.ContainerRewalks() != rewalks {
		t.Error("an unchanged result touched the styles")
	}

	// Back to the first state: the original Style is restored from the
	// snapshot, without a fresh re-cascade.
	if !c.ResolveContainer(div, 300, 0, false) {
		t.Fatal("300px did not change the result")
	}
	if isRed(t, c, p) || c.Style(p) != p0 {
		t.Error("300px did not restore the first snapshot")
	}
	beforeRestore := c.ContainerRewalks()
	if !c.ResolveContainer(div, 450, 0, false) {
		t.Fatal("450px did not change the result")
	}
	if c.Style(p) != p1 {
		t.Error("A -> B -> A did not restore the snapshot Style")
	}
	// Restoring still scans the subtree twice (capture the current state,
	// then clear + restore the snapshot), and both scans are charged:
	// flipping between snapshots must not be free. The subtree here has
	// 2 nodes (the <p> and its text), so one restore call charges 2
	// scans x 2 nodes = 4; the capture scan alone would charge only 2.
	if d := c.ContainerRewalks() - beforeRestore; d < 4 {
		t.Errorf("snapshot restore charged %d, want >= 4 (capture + restore scans)", d)
	}
}

func TestResolveContainerNoDependents(t *testing.T) {
	// A container no evaluated query refers to.
	doc, c := cqCompute(t, `<style>
		.d { container-type: inline-size }
		@container (min-width: 1px) { p.x { color: `+cqRed+` } }
	</style><div class="d"><p>x</p></div>`)
	if c.ResolveContainer(find(doc.Body, "div"), 500, 0, false) {
		t.Error("a container without dependent queries changed")
	}
	// A document without @container rules.
	doc, c = cqCompute(t, `<style>.d { container-type: inline-size }</style><div class="d"><p>x</p></div>`)
	if c.cq != nil {
		t.Error("cq state allocated without @container rules")
	}
	if c.ResolveContainer(find(doc.Body, "div"), 500, 0, false) {
		t.Error("ResolveContainer changed a document without @container")
	}
	var nilComputed *Computed
	if nilComputed.ResolveContainer(nil, 1, 1, false) || nilComputed.ContainerRewalks() != 0 {
		t.Error("nil Computed must be inert")
	}
}

func TestResolveContainerHeight(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.c { container-type: size; width: 600px }
		@container (min-height: 300px) { p { color: `+cqRed+` } }
	</style><div class="c"><p>x</p></div>`)
	div, p := find(doc.Body, "div"), find(doc.Body, "p")
	if c.ResolveContainer(div, 600, 400, false) || isRed(t, c, p) {
		t.Error("an unknown height answered a height query")
	}
	if !c.ResolveContainer(div, 600, 400, true) || !isRed(t, c, p) {
		t.Error("a definite height did not answer the height query")
	}
}

func TestResolveContainerNested(t *testing.T) {
	// The outer container's result changes the inner container's width,
	// so the inner queries are evaluated again afterwards.
	doc, c := cqCompute(t, `<style>
		.o { container: outer / inline-size }
		.i { container: inner / inline-size }
		@container outer (min-width: 400px) { .i { color: `+cqRed+` } }
		@container inner (min-width: 100px) { p { font-weight: bold } }
	</style><div class="o"><div class="i"><p>x</p></div></div>`)
	o, i, p := find(doc.Body, "div"), findAll(doc.Body, "div")[1], find(doc.Body, "p")
	c.ResolveContainer(o, 500, 0, false)
	if !isRed(t, c, i) {
		t.Fatal("outer query not applied to the inner container")
	}
	if !c.ResolveContainer(i, 150, 0, false) || c.Style(p).FontWeight != 700 {
		t.Error("inner query not resolved after the outer re-walk")
	}
	if c.ResolveContainer(i, 160, 0, false) {
		t.Error("unchanged inner result reported a change")
	}
}

func TestContainerNameCaseAndValues(t *testing.T) {
	s := defaultStyle()
	s.apply("container-name", "Card Sidebar", 12)
	if len(s.ContainerName) != 2 || s.ContainerName[0] != "Card" || s.ContainerName[1] != "Sidebar" {
		t.Errorf("container-name = %v, want case kept", s.ContainerName)
	}
	s.apply("container-name", "1abc", 12)
	s.apply("container-name", "inline-size", 12)
	s.apply("container-name", "a none", 12)
	if len(s.ContainerName) != 2 {
		t.Errorf("an invalid container-name changed the value to %v", s.ContainerName)
	}
	s.apply("container", "Wide / size", 12)
	if len(s.ContainerName) != 1 || s.ContainerName[0] != "Wide" || s.ContainerType != "size" {
		t.Errorf("container shorthand: names %v type %q", s.ContainerName, s.ContainerType)
	}
	s.apply("container-name", "none", 12)
	if s.ContainerName != nil {
		t.Errorf("container-name: none = %v", s.ContainerName)
	}
	s.apply("container-name", "Keep", 12)
	if inheritFrom(s).ContainerName != nil {
		t.Error("container-name must not be inherited")
	}
	if !supported["container-name"]("Card Sidebar") || supported["container-name"]("2x") {
		t.Error("container-name validator")
	}
	if got := expandProp("container"); len(got) != 2 || got[1] != "container-name" {
		t.Errorf("expandProp(container) = %v", got)
	}

	// Names are case-sensitive in @container.
	doc, c := cqCompute(t, `<style>
		.c { container: Card / inline-size; width: 600px }
		@container Card (min-width: 500px) { p.a { color: `+cqRed+` } }
		@container card (min-width: 500px) { p.b { color: `+cqRed+` } }
	</style><div class="c"><p class="a">a</p><p class="b">b</p></div>`)
	ps := findAll(doc.Body, "p")
	if !isRed(t, c, ps[0]) || isRed(t, c, ps[1]) {
		t.Errorf("case-sensitive names: Card %v card %v", isRed(t, c, ps[0]), isRed(t, c, ps[1]))
	}
}

func TestContainerRulesSurviveSheetCacheAcrossMedia(t *testing.T) {
	text := `@container (min-width: 500px) { p { color: red } }`
	for _, m := range []Media{
		{Type: "screen", Width: 800, Height: 600},
		{Type: "screen", Width: 300, Height: 600},
		{Type: "print", Width: 800, Height: 600},
	} {
		m := m
		rules, _ := parseSheetCached(text, &warn.Collector{}, &m, newSheetState())
		if len(rules) != 1 || len(rules[0].cq) != 1 {
			t.Errorf("media %+v: rules %+v", m, rules)
		}
	}
}

// Stage 2b: an ineligible ancestor (a table box, a table-internal box,
// an in-flow inline) never becomes the query container; selection
// continues outward, as in Blink.

func TestContainerEligibilitySkipsIneligibleAncestors(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.outer { container-type: inline-size; width: 300px }
		.mid { display: table; container-type: inline-size; width: 900px }
		@container (max-width: 500px) { p { color: `+cqRed+` } }
	</style>
	<div class="outer"><div class="mid"><p>x</p></div></div>`)

	p := find(doc.Body, "p")
	if !isRed(t, c, p) {
		t.Fatal("query should use the eligible outer container, not the display:table one")
	}
}

func TestContainerEligibilityInFlowInlineIsNotContainer(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.c { display: inline; container-type: inline-size; width: 900px }
		@container (max-width: 500px) { p { color: `+cqRed+` } }
	</style>
	<span class="c"><p>x</p></span>`)

	p := find(doc.Body, "p")
	if isRed(t, c, p) {
		t.Fatal("an in-flow inline must not establish a query container")
	}
}

func TestContainerEligibilityFloatedInlineIsContainer(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.c { display: inline; float: left; container-type: inline-size; width: 300px }
		@container (max-width: 500px) { p { color: `+cqRed+` } }
	</style>
	<span class="c"><p>x</p></span>`)

	p := find(doc.Body, "p")
	if !isRed(t, c, p) {
		t.Fatal("a floated inline must establish a query container")
	}
}

func TestContainerEligibilityTableCellIsNotContainer(t *testing.T) {
	doc, c := cqCompute(t, `<style>
		.c { display: table-cell; container-type: inline-size; width: 900px }
		@container (max-width: 500px) { p { color: `+cqRed+` } }
	</style>
	<div class="c"><p>x</p></div>`)

	p := find(doc.Body, "p")
	if isRed(t, c, p) {
		t.Fatal("a table-cell must not establish a query container")
	}
}

func TestContainerEligibilityFlexItemInlineIsContainer(t *testing.T) {
	doc, c := cqCompute(t, `
		<style>
			div { display: flex }
			span { container-type: inline-size; width: 300px }
			@container (max-width: 500px) {
				p { color: #ff0000 }
			}
		</style>
		<div><span><p>text</p></span></div>
	`)
	span := find(doc.Body, "span")
	p := find(doc.Body, "p")
	if !c.ContainerEligible(span, c.Style(span)) {
		t.Fatal("flex-item inline span should be container-eligible")
	}
	if !isRed(t, c, p) {
		t.Fatal("p should match the flex item's container query")
	}
}

func TestContainerEligibilityReplacedElementIsNotContainer(t *testing.T) {
	doc, c := cqCompute(t, `
		<style>
			div { container-type: inline-size; width: 300px }
			img { container-type: inline-size; width: 900px }
		</style>
		<div><img src="x"></div>
	`)
	outer := find(doc.Body, "div")
	img := find(doc.Body, "img")
	if c.ContainerEligible(img, c.Style(img)) {
		t.Fatal("img should not be container-eligible")
	}

	// img cannot have descendants, so start selection at img: it must skip img
	// and resolve to the outer container, as cqw/@container resolution does.
	if got := c.cqContainer(img, parseContainerQuery("(min-width: 1px)")); got != outer {
		t.Fatalf("cqContainer(img) = %v, want outer div %v", got, outer)
	}
}

func TestContainerCqwSkipsIneligibleInnerContainer(t *testing.T) {
	doc, c := cqCompute(t, `
		<style>
			.outer { container-type: inline-size; width: 300px }
			.mid {
				display: table;
				container-type: inline-size;
				width: 900px;
			}
		</style>
		<div class="outer"><div class="mid"><p>text</p></div></div>
	`)
	outer := find(doc.Body, "div")
	p := find(doc.Body, "p")

	// blockWH pushes only ContainerEligible ancestors for cqw resolution, so
	// cqw selects the same inline-axis container as cqContainer.
	if got := c.cqContainer(p.Parent, parseContainerQuery("(min-width: 1px)")); got != outer {
		t.Fatalf("cqContainer(p.Parent) = %v, want outer div %v", got, outer)
	}
}

func TestResolveContainerIneligibleReturnsFalse(t *testing.T) {
	doc, c := cqCompute(t, `
		<style>
			.outer { container-type: inline-size; width: 300px }
			.mid { display: table; container-type: inline-size }
			@container (max-width: 500px) {
				p { color: #ff0000 }
			}
		</style>
		<div class="outer"><div class="mid"><p>text</p></div></div>
	`)
	mid := findClass(doc.Body, "mid")
	if mid == nil {
		t.Fatal("mid div not found")
	}
	if c.ResolveContainer(mid, 100, 0, false) {
		t.Fatal("ResolveContainer returned true for an ineligible table container")
	}
}

func TestContainerQueryHeightZeroFrame(t *testing.T) {
	frame := &cqFrame{w: 100, h: 0, wKnown: true, hKnown: true}

	if !parseContainerQuery("(max-height: 100px)").holds(frame) {
		t.Error("(max-height: 100px) does not hold")
	}
	if parseContainerQuery("(min-height: 1px)").holds(frame) {
		t.Error("(min-height: 1px) holds")
	}
}

func TestContainerInitialApproximationHeight(t *testing.T) {
	tests := []struct {
		name      string
		extra     string
		condition string
		want      bool
	}{
		{"auto height max-height", "", "(max-height: 100px)", true},
		{"auto height min-height", "", "(min-height: 1px)", false},
		{"min-height raises", "min-height: 200px", "(min-height: 150px)", true},
		{"min-height caps max", "min-height: 200px", "(max-height: 100px)", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, computed := cqCompute(t, `<style>.c { container-type: size; `+tt.extra+` } @container `+tt.condition+` { p { color: `+cqRed+` } }</style><div class="c"><p>x</p></div>`)
			if got := isRed(t, computed, find(doc.Body, "p")); got != tt.want {
				t.Errorf("isRed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestContainerInitialApproximationIntrinsicBorderBox(t *testing.T) {
	tests := []struct {
		name      string
		condition string
		want      bool
	}{
		{"min-height below intrinsic", "(min-height: 90px)", true},
		{"max-height below intrinsic", "(max-height: 90px)", false},
		{"min-height at intrinsic", "(min-height: 100px)", true},
		{"max-height at intrinsic", "(max-height: 100px)", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, computed := cqCompute(t, `<style>.c { container-type: size; box-sizing: border-box; padding: 10px; border: 5px solid #000000; contain-intrinsic-height: 100px } @container `+tt.condition+` { p { color: `+cqRed+` } }</style><div class="c"><p>x</p></div>`)
			if got := isRed(t, computed, find(doc.Body, "p")); got != tt.want {
				t.Errorf("isRed = %v, want %v", got, tt.want)
			}
		})
	}
}
