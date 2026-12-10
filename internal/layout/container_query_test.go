package layout

import "testing"

// cqFill lays out src on an 800pt wide, 1000pt tall viewport and returns the
// width of the single filled box (Issue #662 stage 1).
func cqFill(t *testing.T, src string) float64 {
	t.Helper()
	return fillWidth(t, layoutWithMedia(t, src, 800, 1000))
}

// cqw resolves against the nearest container-type: inline-size ancestor's
// content width: 400px = 300pt, so 50cqw = 150pt.
func TestCqwResolvesAgainstContainer(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px"><div style="width:50cqw;background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 150) {
		t.Errorf("50cqw in a 400px container = %v, want 150", got)
	}
}

// Without a container cqw falls back to the viewport (800pt wide: 400pt).
func TestCqwFallsBackToViewport(t *testing.T) {
	src := `<div style="width:400px"><div style="width:50cqw;background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 400) {
		t.Errorf("50cqw without a container = %v, want 400", got)
	}
}

// container-type: normal does not establish a container.
func TestContainerTypeNormalDoesNotEstablish(t *testing.T) {
	src := `<div style="container-type:normal;width:400px"><div style="width:50cqw;background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 400) {
		t.Errorf("50cqw under container-type:normal = %v, want 400 (viewport)", got)
	}
}

func TestContainerTypeSizeAndShorthand(t *testing.T) {
	for _, decl := range []string{
		"container-type:size",
		"container-type:inline-size block-size",
		"container:sidebar / inline-size",
		"container:inline-size",
	} {
		src := `<div style="` + decl + `;width:400px"><div style="width:50cqw;background:#f00">A</div></div>`
		if got := cqFill(t, src); !posNearEq(got, 150) {
			t.Errorf("%s: 50cqw = %v, want 150", decl, got)
		}
	}
}

// The nearest container wins: the outer one is 600pt, the inner 300pt.
func TestNestedContainersNearestWins(t *testing.T) {
	src := `<div style="container-type:inline-size;width:800px">` +
		`<div style="container-type:inline-size;width:400px">` +
		`<div style="width:50cqw;background:#f00">A</div></div></div>`
	if got := cqFill(t, src); !posNearEq(got, 150) {
		t.Errorf("50cqw in nested containers = %v, want 150 (inner container)", got)
	}
}

// After a container closes, later siblings resolve against the enclosing
// container (or the viewport) again.
func TestContainerPopsAfterClose(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px"><div style="width:10px">x</div></div>` +
		`<div style="width:50cqw;background:#f00">A</div>`
	if got := cqFill(t, src); !posNearEq(got, 400) {
		t.Errorf("50cqw after a closed container = %v, want 400 (viewport)", got)
	}
}

// A container's own lengths resolve against the enclosing container, not
// against itself.
func TestContainerOwnWidthUsesAncestorContainer(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px">` +
		`<div style="container-type:inline-size;width:50cqw">` +
		`<div style="width:100cqw;background:#f00">A</div></div></div>`
	if got := cqFill(t, src); !posNearEq(got, 150) {
		t.Errorf("100cqw in a 50cqw container = %v, want 150", got)
	}
}

// The GitHub case from Issue #662: a width of min(calc(100cqw - 64px),
// 71.25rem) follows the container (300pt - 48pt = 252pt; 71.25rem = 855pt).
func TestCqwInCalcAndMin(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px">` +
		`<div style="width:min(calc(100cqw - 64px), 71.25rem);background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 252) {
		t.Errorf("min(calc(100cqw - 64px), 71.25rem) = %v, want 252", got)
	}
}

// Stage 1 containerizes only the width part of cqmin: min(container width,
// viewport height) / 100 = min(300, 1000) / 100 per unit.
func TestCqminUsesContainerWidth(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px"><div style="width:10cqmin;background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 30) {
		t.Errorf("10cqmin = %v, want 30", got)
	}
}

// A 0-wide container is still a container: cqw resolves against 0, not
// against the viewport (review finding: the width alone is no sentinel).
func TestZeroWidthContainerStillEstablishes(t *testing.T) {
	src := `<div style="container-type:inline-size;width:0px"><div style="width:calc(100cqw + 10px);background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 7.5) {
		t.Errorf("calc(100cqw + 10px) in a 0-wide container = %v, want 7.5", got)
	}
}

// The container width cqw resolves against is the content width: a
// 400px container with 20px padding still gives 50cqw = 150pt.
func TestContainerWidthIsContentWidth(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px;padding:20px"><div style="width:50cqw;background:#f00">A</div></div>`
	if got := cqFill(t, src); !posNearEq(got, 150) {
		t.Errorf("50cqw in a padded 400px container = %v, want 150 (content width)", got)
	}
}

// An ineligible inner container (display:table) is skipped for cqw too:
// 50cqw resolves against the outer container (400px = 300pt), not the
// table box's 900px.
func TestCqwSkipsIneligibleTableContainer(t *testing.T) {
	src := `<div style="container-type:inline-size;width:400px"><div style="display:table;container-type:inline-size;width:900px"><div style="width:50cqw;background:#f00">A</div></div></div>`
	if got := cqFill(t, src); !posNearEq(got, 150) {
		t.Errorf("50cqw with an ineligible table container = %v, want 150 (outer container)", got)
	}
}

// A flex item is blockified, so an inline span flex item establishes a
// container: 50cqw in its subtree resolves against its 300px (= 225pt).
func TestCqwResolvesAgainstFlexItemContainer(t *testing.T) {
	src := `<div style="display:flex"><span style="container-type:inline-size;width:300px"><div style="width:50cqw;background:#f00">A</div></span></div>`
	if got := cqFill(t, src); !posNearEq(got, 112.5) {
		t.Errorf("50cqw in a flex-item container = %v, want 112.5", got)
	}
}
