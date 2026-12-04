package layout

import (
	"testing"
)

// fitItem lays out a 40x20 px (30x15 pt) image with the given style and
// returns its only ImageItem.
func fitItem(t *testing.T, style string) ImageItem {
	t.Helper()
	uri := testPNGDataURI(t, 40, 20)
	items := imageItems(run(t, `<body><p>x <img src="`+uri+`" style="`+style+`"></p></body>`))
	if len(items) != 1 {
		t.Fatalf("%q: got %d image items, want 1", style, len(items))
	}
	return items[0]
}

// checkFit compares the object-fit result of style with the same box laid
// out without object-fit: the concrete rect must have size (w, h) at offset
// (dx, dy) from the box, and a clip equal to the box iff clip is set.
func checkFit(t *testing.T, box, fit string, w, h, dx, dy float64, clip bool) {
	t.Helper()
	base := fitItem(t, box)
	if base.ClipW != 0 || base.ClipH != 0 {
		t.Fatalf("%q: box item must not be clipped: %+v", box, base)
	}
	it := fitItem(t, box+";"+fit)
	if !near(it.W, w) || !near(it.H, h) {
		t.Errorf("%q: size = %vx%v, want %vx%v", fit, it.W, it.H, w, h)
	}
	if !near(it.X-base.X, dx) || !near(it.Y-base.Y, dy) {
		t.Errorf("%q: offset = %v,%v, want %v,%v", fit, it.X-base.X, it.Y-base.Y, dx, dy)
	}
	if clip {
		if !near(it.ClipX, base.X) || !near(it.ClipY, base.Y) || !near(it.ClipW, base.W) || !near(it.ClipH, base.H) {
			t.Errorf("%q: clip = %v,%v %vx%v, want box %v,%v %vx%v", fit,
				it.ClipX, it.ClipY, it.ClipW, it.ClipH, base.X, base.Y, base.W, base.H)
		}
	} else if it.ClipW > 0 || it.ClipH > 0 {
		t.Errorf("%q: unexpected clip %v,%v %vx%v", fit, it.ClipX, it.ClipY, it.ClipW, it.ClipH)
	}
}

func TestObjectFitFillDefault(t *testing.T) {
	it := fitItem(t, "width:200px;height:200px")
	if !near(it.W, 150) || !near(it.H, 150) || it.ClipW != 0 {
		t.Errorf("fill: %+v", it)
	}
	it = fitItem(t, "width:200px;height:200px;object-fit:fill;object-position:left top")
	if !near(it.W, 150) || !near(it.H, 150) || it.ClipW != 0 {
		t.Errorf("explicit fill: %+v", it)
	}
}

func TestObjectFitContain(t *testing.T) {
	checkFit(t, "display:block;width:200px;height:200px", "object-fit:contain", 150, 75, 0, 37.5, false)
}

func TestObjectFitCover(t *testing.T) {
	// Box 75x150 pt: scale 10 -> 300x150, centred horizontally.
	checkFit(t, "display:block;width:100px;height:200px", "object-fit:cover", 300, 150, -112.5, 0, true)
}

func TestObjectFitNone(t *testing.T) {
	// Larger box: intrinsic size, centred, no clip.
	checkFit(t, "display:block;width:200px;height:200px", "object-fit:none", 30, 15, 60, 67.5, false)
	// Box 15x7.5 pt is smaller than the image: clipped.
	checkFit(t, "display:block;width:20px;height:10px", "object-fit:none", 30, 15, -7.5, -3.75, true)
}

func TestObjectFitScaleDown(t *testing.T) {
	checkFit(t, "display:block;width:200px;height:200px", "object-fit:scale-down", 30, 15, 60, 67.5, false)
	// Box 15x15 pt: shrinks like contain to 15x7.5.
	checkFit(t, "display:block;width:20px;height:20px", "object-fit:scale-down", 15, 7.5, 0, 3.75, false)
}

func TestObjectPosition(t *testing.T) {
	sq := "display:block;width:200px;height:200px"
	checkFit(t, sq, "object-fit:contain;object-position:left top", 150, 75, 0, 0, false)
	checkFit(t, sq, "object-fit:contain;object-position:right bottom", 150, 75, 0, 75, false)
	checkFit(t, sq, "object-fit:contain;object-position:0% 100%", 150, 75, 0, 75, false)

	// Box 300x75 pt: contain gives 150x75, 150 pt of free width.
	wide := "display:block;width:400px;height:100px"
	checkFit(t, wide, "object-fit:contain;object-position:left top", 150, 75, 0, 0, false)
	checkFit(t, wide, "object-fit:contain;object-position:right bottom", 150, 75, 150, 0, false)
	checkFit(t, wide, "object-fit:contain;object-position:10px", 150, 75, 7.5, 0, false)
}

func TestObjectPositionCover(t *testing.T) {
	// Box 75x150 pt: cover gives 300x150, so the free width is -225 pt
	// and percentages resolve against that negative space.
	box := "display:block;width:100px;height:200px"
	checkFit(t, box, "object-fit:cover;object-position:right bottom", 300, 150, -225, 0, true)
	checkFit(t, box, "object-fit:cover;object-position:25% 50%", 300, 150, -56.25, 0, true)
	checkFit(t, box, "object-fit:cover;object-position:-10px 0px", 300, 150, -7.5, 0, true)
}

// TestImageItemTranslateClip: an iframe's content moves as a whole, so
// translate must shift an ImageItem's clip together with its rect.
func TestImageItemTranslateClip(t *testing.T) {
	it := translate(ImageItem{X: 1, Y: 2, W: 30, H: 40, ClipX: 3, ClipY: 4, ClipW: 50, ClipH: 60}, 10, 20)
	im, ok := it.(ImageItem)
	if !ok {
		t.Fatalf("translate returned %T, want ImageItem", it)
	}
	if im.X != 11 || im.Y != 22 || im.ClipX != 13 || im.ClipY != 24 {
		t.Errorf("translated = %+v", im)
	}
}
