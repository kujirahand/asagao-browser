// Issue #662 stage 3 PR-4: size containment from the contain property
// and the contain-intrinsic-* sizes at the layout gates.
// 1px = 0.75pt.

package layout

import (
	"strings"
	"testing"
)

func TestContainPropFloatCollapsesBothAxes(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:size;padding:10px;background:#f00">`+strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "width", got[0].W, 20*0.75)
	posNear(t, "height", got[0].H, 20*0.75)
}

func TestContainPropInlineSizeOnly(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:inline-size;padding:10px;background:#f00"><div style="height:30px"></div></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "width", got[0].W, 20*0.75)
	posNear(t, "height", got[0].H, 50*0.75)
}

func TestContainPropContentDoesNotContain(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:content;padding:10px;background:#f00">`+strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	if got[0].W <= 100 {
		t.Errorf("width = %g, want content-driven width greater than 100", got[0].W)
	}
}

func TestContainIntrinsicSizeFloat(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:size;contain-intrinsic-size:300px 200px;background:#f00">`+strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "width", got[0].W, 300*0.75)
	posNear(t, "height", got[0].H, 200*0.75)
}

func TestContainIntrinsicWidthFloat(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:inline-size;contain-intrinsic-width:120px;padding:10px;background:#f00">`+strings.Repeat("long content ", 30)+`</div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "width", got[0].W, 140*0.75)
}

func TestContainIntrinsicHeightBlock(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="contain:size;contain-intrinsic-height:80px;background:#f00"><div style="height:30px;background:#00f"></div></div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	posNear(t, "parent height", got[0].H, 80*0.75)
}

func TestContainIntrinsicOnContainerType(t *testing.T) {
	t.Run("inline size width", func(t *testing.T) {
		pages := run(t, `<body style="margin:0"><div style="float:left;container-type:inline-size;contain-intrinsic-width:120px;padding:10px;background:#f00">`+strings.Repeat("long content ", 30)+`</div></body>`)
		got := fills(pages)
		if len(got) != 1 {
			t.Fatalf("fills = %d, want 1", len(got))
		}
		posNear(t, "width", got[0].W, 140*0.75)
	})

	t.Run("size height", func(t *testing.T) {
		pages := run(t, `<body style="margin:0"><div style="container-type:size;contain-intrinsic-height:80px;background:#f00"><div style="height:30px"></div></div></body>`)
		got := fills(pages)
		if len(got) != 1 {
			t.Fatalf("fills = %d, want 1", len(got))
		}
		posNear(t, "height", got[0].H, 80*0.75)
	})
}

func TestContainDoesNotEstablishContainer(t *testing.T) {
	// The parent's padding keeps its own (height-contained) fill
	// non-empty: with an auto height contained to 0 and no padding, the
	// parent's background rect has zero height and is not emitted.
	pages := run(t, `<body style="margin:0"><div style="contain:size;width:400px;padding:5px;background:#f00"><div style="width:100cqw;height:10px;background:#00f"></div></div></body>`)
	got := fills(pages)
	if len(got) != 2 {
		t.Fatalf("fills = %d, want 2", len(got))
	}
	if got[1].W == 400*0.75 {
		t.Errorf("child width = %g, want viewport fallback rather than 400px container", got[1].W)
	}
	if got[1].W <= 400*0.75 {
		t.Errorf("child width = %g, want greater than parent content width %g", got[1].W, 400*0.75)
	}
}

func TestContainIntrinsicBorderBoxFloat(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;contain:size;contain-intrinsic-width:120px;contain-intrinsic-height:80px;padding:10px;box-sizing:border-box;background:#f00"></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "width", got[0].W, 140*0.75)
	posNear(t, "height", got[0].H, 100*0.75)
}

func TestContainIntrinsicBorderBoxBlockHeight(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="contain:size;contain-intrinsic-height:80px;padding:10px;box-sizing:border-box;background:#f00"><div style="height:200px"></div></div></body>`)
	got := fills(pages)
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	posNear(t, "height", got[0].H, 100*0.75)
}
