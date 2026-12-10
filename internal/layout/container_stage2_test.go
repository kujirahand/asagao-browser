package layout

import (
	"fmt"
	"testing"
)

// Issue #662 stage 2a: @container conditions are evaluated against the
// container's laid-out content box. The viewport is 800pt wide throughout,
// so any answer that follows the viewport instead of the container would be
// "wide". 1px = 0.75pt.

// cq2Fills lays out src on the 800pt viewport and returns the widths of the
// filled boxes in paint order.
func cq2Fills(t *testing.T, src string) []float64 {
	t.Helper()
	var out []float64
	for _, f := range fills(layoutWithMedia(t, src, 800, 1000)) {
		out = append(out, f.W)
	}
	return out
}

// cq2Width expects exactly one filled box and returns its width.
func cq2Width(t *testing.T, src string) float64 {
	t.Helper()
	ws := cq2Fills(t, src)
	if len(ws) != 1 {
		t.Fatalf("fills = %v, want exactly 1", ws)
	}
	return ws[0]
}

const cq2Style = `<style>
.c{container-type:inline-size}
.b{width:50px;background:#f00}
@container (min-width:400px){.b{width:200px}}
</style>`

func TestContainerQuerySwitchesWithContainerWidth(t *testing.T) {
	for _, tc := range []struct {
		px   string
		want float64
	}{{"300px", 37.5}, {"500px", 150}} {
		src := cq2Style + `<div class="c" style="width:` + tc.px + `"><div class="b">A</div></div>`
		if got := cq2Width(t, src); !posNearEq(got, tc.want) {
			t.Errorf("container %s: box = %v, want %v", tc.px, got, tc.want)
		}
	}
}

// The condition reads the content box, not the border box: a 420px wide
// container with 30px padding on both sides has a 360px content box.
func TestContainerQueryUsesContentBox(t *testing.T) {
	src := cq2Style + `<div class="c" style="width:420px;box-sizing:border-box;padding:0 30px"><div class="b">A</div></div>`
	if got := cq2Width(t, src); !posNearEq(got, 37.5) {
		t.Errorf("box in a 360px content box = %v, want 37.5", got)
	}
}

// A container with width:auto is as wide as its parent allows; the query
// sees the width fixed at layout time.
func TestContainerQueryAutoWidthContainer(t *testing.T) {
	for _, tc := range []struct {
		px   string
		want float64
	}{{"300px", 37.5}, {"500px", 150}} {
		src := cq2Style + `<div style="width:` + tc.px + `"><div class="c"><div class="b">A</div></div></div>`
		if got := cq2Width(t, src); !posNearEq(got, tc.want) {
			t.Errorf("auto container in a %s parent: box = %v, want %v", tc.px, got, tc.want)
		}
	}
}

// An outer container's query widens the inner container, whose own query is
// then evaluated against the new width.
func TestContainerQueryNestedContainers(t *testing.T) {
	src := `<style>
.c{container-type:inline-size}
.i{width:300px}
.b{width:50px;background:#f00}
@container (min-width:400px){.i{width:450px}}
@container (min-width:400px){.b{width:100px}}
</style>
<div class="c" style="width:500px"><div class="c i"><div class="b">A</div></div></div>`
	if got := cq2Width(t, src); !posNearEq(got, 75) {
		t.Errorf("box in a widened inner container = %v, want 75", got)
	}
	// With a narrow outer container the inner one stays 300px wide.
	narrow := `<style>
.c{container-type:inline-size}
.i{width:300px}
.b{width:50px;background:#f00}
@container (min-width:400px){.i{width:450px}}
@container (min-width:400px){.b{width:100px}}
</style>
<div class="c" style="width:350px"><div class="c i"><div class="b">A</div></div></div>`
	if got := cq2Width(t, narrow); !posNearEq(got, 37.5) {
		t.Errorf("box in an unchanged inner container = %v, want 37.5", got)
	}
}

// A query that turns a box into a block: the inline wrapper around it must
// be promoted to a block container again after the re-style, so the box
// keeps its width.
func TestContainerQueryDisplayChangeRepromotes(t *testing.T) {
	src := `<style>
.c{container-type:inline-size}
.x{display:inline;width:100px;background:#f00}
@container (min-width:400px){.x{display:block}}
</style>
<div class="c" style="width:%s"><span><div class="x">A</div></span></div>`
	wide := cq2Width(t, fmt.Sprintf(src, "500px"))
	if !posNearEq(wide, 75) {
		t.Errorf("block box in a wide container = %v, want 75", wide)
	}
	narrow := cq2Width(t, fmt.Sprintf(src, "300px"))
	if narrow >= 75 {
		t.Errorf("inline box in a narrow container = %v, want narrower than 75", narrow)
	}
}

func TestContainerQueryDisplayNone(t *testing.T) {
	src := `<style>
.c{container-type:inline-size}
.x{width:100px;background:#f00}
@container (min-width:400px){.x{display:none}}
</style>
<div class="c" style="width:%s"><div class="x">A</div></div>`
	if ws := cq2Fills(t, fmt.Sprintf(src, "500px")); len(ws) != 0 {
		t.Errorf("display:none box in a wide container painted fills %v", ws)
	}
	if got := cq2Width(t, fmt.Sprintf(src, "300px")); !posNearEq(got, 75) {
		t.Errorf("box in a narrow container = %v, want 75", got)
	}
}

// A named query skips containers of other names: the nearest container is
// 300px wide, but the query reads the 500px "card" one further out.
func TestContainerQueryNamedContainer(t *testing.T) {
	src := `<style>
.c{container-type:inline-size}
.b{width:50px;background:#f00}
@container card (min-width:400px){.b{width:200px}}
</style>
<div class="c" style="container-name:card;width:500px"><div class="c" style="width:300px"><div class="b">A</div></div></div>`
	if got := cq2Width(t, src); !posNearEq(got, 150) {
		t.Errorf("named query = %v, want 150 (the card container is 500px)", got)
	}
	// The same query without any "card" ancestor never matches.
	none := `<style>
.c{container-type:inline-size}
.b{width:50px;background:#f00}
@container card (min-width:400px){.b{width:200px}}
</style>
<div class="c" style="width:500px"><div class="b">A</div></div>`
	if got := cq2Width(t, none); !posNearEq(got, 37.5) {
		t.Errorf("named query without a matching container = %v, want 37.5", got)
	}
}

// Without a container ancestor an @container rule does not apply, however
// wide the viewport is.
func TestContainerQueryWithoutContainerDoesNotApply(t *testing.T) {
	src := cq2Style + `<div style="width:500px"><div class="b">A</div></div>`
	if got := cq2Width(t, src); !posNearEq(got, 37.5) {
		t.Errorf("box without a container = %v, want 37.5", got)
	}
}

// Stage 2b: a text-only inline-block with a container-type takes the
// atomic box path (it would otherwise stay an ordinary inline and never
// establish a container), so containment collapses its auto width to
// its padding: 2 x 10px = 15pt, however long its text is.
func TestContainerTextOnlyInlineBlockIsAtomicAndContained(t *testing.T) {
	src := `<style>
.c{display:inline-block;container-type:inline-size;padding:10px;background:#f00}
</style>
<p><span class="c">this is deliberately long text that must not widen the box</span></p>`
	if got := cq2Width(t, src); !posNearEq(got, 15) {
		t.Errorf("text-only inline-block container width = %v, want 15 (padding only)", got)
	}
}

// Stage 2b: @container resolves against a text-only inline-block
// container. The query enlarges the child's text inside the 200px
// container (max-width: 300px matches) and leaves it at the default
// size inside the 400px one, so the background fills differ.
func TestContainerTextOnlyInlineBlockResolvesQuery(t *testing.T) {
	src := `<style>
.c{display:inline-block;container-type:inline-size}
.b{background:#f00}
@container (max-width:300px){.b{font-size:48px}}
</style>
<p><span class="c" style="width:%s"><span class="b">A</span></span></p>`
	narrow := cq2Width(t, fmt.Sprintf(src, "200px"))
	wide := cq2Width(t, fmt.Sprintf(src, "400px"))
	if narrow <= wide*2 {
		t.Errorf("query did not switch: narrow fill %v, wide fill %v", narrow, wide)
	}
}
