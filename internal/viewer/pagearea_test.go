//go:build browser

package viewer

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
)

// TestPageAreaListSize checks that the page list reports exactly the padded
// page area. The page bodies are scaled by that width while the controls are
// scaled by the width given to each list item, so the two must agree.
func TestPageAreaListSize(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Constraints: pageAreaConstraints(884, 600)}
	list := layout.List{Axis: layout.Vertical}
	itemW := 0
	dims := list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		itemW = gtx.Constraints.Max.X
		return layout.Dimensions{Size: image.Pt(itemW, 1000)}
	})
	if itemW != 884 || dims.Size.X != itemW {
		t.Errorf("item width = %d, list width = %d, want both 884", itemW, dims.Size.X)
	}
}
