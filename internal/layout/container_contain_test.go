// Issue #662 stage 2b: inline-size containment, 1px = 0.75pt.
// Viewport is 800pt via layoutWithMedia where relevant.
package layout

import (
	"strings"
	"testing"
)

func TestContainBlockifiedInlineFloat(t *testing.T) {
	pages := run(t, `<body style="margin:0"><span style="float:left;container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</span></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "float width", got[0].W, 20*0.75)
}

func TestContainBlockifiedInlineAbspos(t *testing.T) {
	pages := run(t, `<body style="margin:0"><span style="position:absolute;left:0;top:0;container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</span></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "abspos width", got[0].W, 20*0.75)
}

func TestContainBlockifiedInlineFlexItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex"><span style="container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</span></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "flex item width", got[0].W, 20*0.75)
}

func TestContainInFlowInlineNotContained(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div><span style="container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</span></div></body>`)
	got := fills(pages)
	for _, fill := range got {
		if fill.W > 100 {
			return
		}
	}
	t.Fatalf("inline fills = %#v, want a width > 100", got)
}

func TestContainGridExplicitTracks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;width:max-content;grid-template-columns:100px 100px;container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "grid width", got[0].W, 200*0.75)
}

func TestContainGridFixedPlusFlex(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;width:max-content;grid-template-columns:100px 1fr;container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "grid width", got[0].W, 100*0.75)
}

func TestContainGridExplicitTracksGap(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;width:max-content;grid-template-columns:100px 100px;column-gap:20px;container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "grid width", got[0].W, 220*0.75)
}

func TestContainFlowingButton(t *testing.T) {
	pages := run(t, `<body style="margin:0"><button style="float:left;container-type:inline-size;padding:10px;background:#f00"><div style="height:10px">x</div></button></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "button width", got[0].W, 20*0.75)
}

func TestContainNormalFlowAutoWidth(t *testing.T) {
	pages := layoutWithMedia(t, `<body style="margin:0"><div style="container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`, 800, 1000)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "container width", got[0].W, 800)
}

func TestContainFloatCollapses(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "float width", got[0].W, 20*0.75)
}

func TestContainAbsposShrinkToFit(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="position:absolute;left:0;top:0;container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "absolute width", got[0].W, 20*0.75)
}

func TestContainWidthKeywords(t *testing.T) {
	pages := run(t, `<body style="margin:0">
<div style="container-type:inline-size;width:max-content;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="container-type:inline-size;width:fit-content;padding:10px;background:#0f0">`+
		strings.Repeat("long content ", 30)+`</div>
</body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "max-content width", got[0].W, 20*0.75)
	posNear(t, "fit-content width", got[1].W, 20*0.75)
}

func TestContainMinWidthWins(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;container-type:inline-size;padding:10px;min-width:200px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	// min-width sizes the content box, so the border box adds the padding.
	posNear(t, "min-width", got[0].W, 220*0.75)
}

func TestContainFlexItems(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:600px">
<div style="container-type:inline-size;flex:none;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="container-type:inline-size;padding:10px;background:#0f0">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="container-type:inline-size;flex:1;background:#00f">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="container-type:inline-size;flex:1;background:#ff0">`+
		strings.Repeat("long content ", 30)+`</div>
</div></body>`)
	got := fills(pages)
	if len(got) != 4 {
		t.Fatalf("fills = %d, want 4", len(got))
	}
	posNear(t, "item A width", got[0].W, 20*0.75)
	posNear(t, "item B width", got[1].W, 20*0.75)
	if !posNearEq(got[2].W, got[3].W) {
		t.Errorf("items C and D widths = %v, %v, want equal", got[2].W, got[3].W)
	}
	posNear(t, "item C width", got[2].W, (600*0.75-2*(20*0.75))/2)
}

func TestContainFlexAutoMinimum(t *testing.T) {
	pages := run(t, `<style>
		.p { display:flex; width:100px; }
		.c { container-type:inline-size; width:200px; background:#f00; }
	</style><div class="p"><div class="c">aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</div></div>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	// Size containment makes the automatic minimum zero, allowing the
	// hypothetical 200px flex item to shrink to its 100px parent.
	posNear(t, "flex item width", got[0].W, 100*0.75)
}

func TestContainGridTracksEqual(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:1fr 1fr;width:400px">
<div style="container-type:inline-size;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="background:#0f0">short</div>
</div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "first grid cell width", got[0].W, 200*0.75)
	posNear(t, "second grid cell width", got[1].W, 200*0.75)
}

func TestContainGridAutoTrack(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;grid-template-columns:auto 1fr;width:400px">
<div style="container-type:inline-size;padding:10px;background:#f00">`+
		strings.Repeat("long content ", 30)+`</div>
<div style="background:#0f0">plain</div>
</div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "auto track width", got[0].W, 20*0.75)
	posNear(t, "remaining track width", got[1].W, 400*0.75-20*0.75)
}

func TestContainNestedInFloat(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;background:#f00">
<div style="container-type:inline-size;padding:10px;background:#0f0">`+
		strings.Repeat("long content ", 30)+`</div>
</div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "outer float width", got[0].W, 20*0.75)
}

func TestContainNestedContainersQuery(t *testing.T) {
	// The base width must be a class rule: an inline style would override the
	// matching @container rule in the cascade.
	src := `<style>
.c{container-type:inline-size}
.b{width:50px;background:#f00}
@container (min-width:300px){.b{width:100px}}
</style>
<div class="c" style="width:400px"><div class="c"><div class="b">A</div></div></div>`

	// The inner container is width:auto, so its content width is the outer
	// container's 400px and the query (evaluated against the inner container
	// at layout time) matches.
	if got, want := cq2Width(t, src), 100*0.75; got != want {
		t.Errorf("query child width = %.2f, want %.2f", got, want)
	}
}

func TestContainPercentWidth(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:400px">
<div style="container-type:inline-size;width:50%;background:#f00">text</div>
</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "percent width", got[0].W, 200*0.75)
}

func TestContainHeightFromContent(t *testing.T) {
	pages := run(t, `<style>
		body { margin:0; }
		.c { float:left; container-type:inline-size; padding:0; background:#f00; }
		.f { float:left; width:50px; height:5px; background:#00f; }
		.clear { clear:both; height:5px; background:#0f0; }
	</style><div class="c"><div style="height:10px"></div><div style="height:10px"></div><div style="height:10px"></div></div><div class="f"></div><div class="clear"></div>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	// The zero-width container background is not emitted; the next float's
	// position indirectly proves that the container collapsed inline.
	posNear(t, "second float x", got[0].X, 0)
	posNear(t, "second float width", got[0].W, 50*0.75)
	// Clearing floats observes the container's content-derived block height.
	posNear(t, "cleared block y", got[1].Y, 30*0.75)
}

func TestContainSizeTypeBothAxes(t *testing.T) {
	// container-type: size contains both axes, so the height is the padding alone.
	pages := run(t, `<body style="margin:0"><div style="float:left;container-type:size;padding:10px;background:#f00">
<div style="height:10px"></div><div style="height:10px"></div><div style="height:10px"></div>
</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "container width", got[0].W, 20*0.75)
	posNear(t, "container height", got[0].H, 20*0.75)
}

func TestContainExclusions(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		pages := run(t, `<body style="margin:0"><table style="float:left;container-type:inline-size;padding:10px;background:#f00"><tr><td>`+
			strings.Repeat("long content ", 30)+`</td></tr></table></body>`)
		got := fills(pages)
		if len(got) == 0 {
			t.Fatal("fills = 0, want table background")
		}
		if got[0].W <= 100 {
			t.Errorf("table width = %v, want > 100", got[0].W)
		}
	})

	t.Run("replaced", func(t *testing.T) {
		src := solidDataURI(t, 40, 20, "png")
		pages := run(t, `<body style="margin:0"><div style="float:left;background:#f00"><img src="`+
			src+`" style="container-type:inline-size"></div></body>`)
		got := fills(pages)
		if len(got) != 1 {
			t.Fatalf("fills = %d, want 1", len(got))
		}
		posNear(t, "float width", got[0].W, 40*0.75)
	})

	t.Run("table-cell", func(t *testing.T) {
		pages := run(t, `<body style="margin:0"><table style="background:#f00"><tr><td style="container-type:inline-size;padding:10px">`+
			strings.Repeat("long content ", 30)+`</td></tr></table></body>`)
		got := fills(pages)
		if len(got) == 0 {
			t.Fatal("fills = 0, want table background")
		}
		if got[0].W <= 100 {
			t.Errorf("table width = %v, want > 100", got[0].W)
		}
	})
}

func TestContainStableAcrossQueryRestyle(t *testing.T) {
	src := `<style>
@container (min-width:100px) {.b { width:120px }}
</style>
<div style="float:left;container-type:inline-size;padding:10px;background:#f00">
  <div class="b" style="width:50px;background:#0f0"></div>
</div>`
	first := fills(layoutWithMedia(t, src, 800, 1000))
	second := fills(layoutWithMedia(t, src, 800, 1000))
	if len(first) != len(second) {
		t.Fatalf("fill counts = %d, %d", len(first), len(second))
	}
	for i := range first {
		if !posNearEq(first[i].X, second[i].X) ||
			!posNearEq(first[i].Y, second[i].Y) ||
			!posNearEq(first[i].W, second[i].W) ||
			!posNearEq(first[i].H, second[i].H) {
			t.Errorf("fill %d differs: first=%+v second=%+v", i, first[i], second[i])
		}
	}
	if len(first) == 0 {
		t.Fatal("fills = 0, want container background")
	}
	posNear(t, "first container width", first[0].W, 20*0.75)
	posNear(t, "second container width", second[0].W, 20*0.75)
}
