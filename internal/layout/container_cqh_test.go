// Issue #662 stage 3 PR-3: cqh / cqi / cqb resolve against the container height.
package layout

import "testing"

func cqhBox(t *testing.T, src string) RectItem {
	t.Helper()
	got := fills(layoutWithMedia(t, src, 800, 1000))
	if len(got) != 1 {
		t.Fatalf("fills = %d, want 1", len(got))
	}
	return got[0]
}

func TestCqhResolvesAgainstSizeContainerHeight(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="height:50cqh;background:#f00">A</div></div>`)
	posNear(t, "child height", box.H, 200*0.75/2)
}

func TestCqminCqmaxUseBothContainerAxes(t *testing.T) {
	minBox := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="width:100cqmin;height:10px;background:#f00">A</div></div>`)
	posNear(t, "cqmin width", minBox.W, 200*0.75)

	maxBox := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="width:100cqmax;height:10px;background:#f00">A</div></div>`)
	posNear(t, "cqmax width", maxBox.W, 400*0.75)
}

func TestCqhAxesResolveIndependently(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="container-type:inline-size;width:200px"><div style="width:50cqw;height:50cqh;background:#f00">A</div></div></div>`)
	posNear(t, "child width", box.W, 200*0.75/2)
	posNear(t, "child height", box.H, 200*0.75/2)
}

func TestCqhFallsBackToViewportUnderInlineSizeContainer(t *testing.T) {
	minBox := cqhBox(t, `<div style="container-type:inline-size;width:400px"><div style="width:10cqmin;height:10cqh;background:#f00">A</div></div>`)
	posNear(t, "cqmin width", minBox.W, 400*0.75/10)
	posNear(t, "cqh height", minBox.H, 1000/10)

	maxBox := cqhBox(t, `<div style="container-type:inline-size;width:400px"><div style="width:10cqmax;height:10px;background:#f00">A</div></div>`)
	posNear(t, "cqmax width", maxBox.W, 1000/10)
}

func TestCqhInAutoHeightSizeContainerIsZero(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size"><div style="height:calc(50cqh + 10px);background:#f00">A</div></div>`)
	posNear(t, "child height", box.H, 10*0.75)
}

func TestCqhInCalcAgainstSizeContainer(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="height:calc(100cqh - 10px);background:#f00">A</div></div>`)
	posNear(t, "child height", box.H, 200*0.75-10*0.75)
}

func TestContainerOwnHeightUsesOuterContainer(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="container-type:size;height:50cqh;background:#f00"></div></div>`)
	posNear(t, "inner height", box.H, 200*0.75/2)
}

func TestCqiCqbInLayout(t *testing.T) {
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="width:50cqi;height:50cqb;background:#f00">A</div></div>`)
	posNear(t, "child width", box.W, 400*0.75/2)
	posNear(t, "child height", box.H, 200*0.75/2)
}

func TestContainerOwnMinHeightUsesOuterContainer(t *testing.T) {
	// A container's min-height resolves against its enclosing container.
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="container-type:size;min-height:50cqh;background:#f00"></div></div>`)
	posNear(t, "inner height", box.H, 200*0.75/2)
}

func TestContainerOwnMaxHeightUsesOuterContainer(t *testing.T) {
	// A container's max-height resolves against its enclosing container.
	box := cqhBox(t, `<div style="container-type:size;width:400px;height:200px"><div style="container-type:size;height:300px;max-height:50cqh;background:#f00"></div></div>`)
	posNear(t, "inner height", box.H, 200*0.75/2)
}
