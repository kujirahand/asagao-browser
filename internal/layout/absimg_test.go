package layout

import (
	"math"
	"testing"
)

// Issue #763: an absolutely positioned <img> (the aspect-ratio thumbnail
// box used by news.mynavi.jp) never painted: layoutAbsolute laid the box
// out through blockWH, but the replaced element's own pImage prim was
// never created, so no ImageItem reached the page.

func absImgItems(t *testing.T, src string) []ImageItem {
	t.Helper()
	return imageItems(run(t, src))
}

func TestAbsoluteImageDraws(t *testing.T) {
	uri := testPNGDataURI(t, 60, 40)
	cases := []struct {
		name      string
		src       string
		want      [4]float64 // x, y, w, h in points
		wantItems int
	}{
		{
			"absolute explicit size",
			`<body style="margin:0"><img src="` + uri + `" style="position:absolute;left:100px;top:50px;width:80px;height:30px">`,
			[4]float64{75, 37.5, 60, 22.5}, 1,
		},
		{
			"absolute width only keeps intrinsic ratio",
			`<body style="margin:0"><img src="` + uri + `" style="position:absolute;left:10px;top:10px;width:100px">`,
			[4]float64{7.5, 7.5, 75, 50}, 1,
		},
		{
			"fixed explicit size",
			`<body style="margin:0"><img src="` + uri + `" style="position:fixed;left:100px;top:50px;width:80px;height:30px">`,
			[4]float64{75, 37.5, 60, 22.5}, 1,
		},
		{
			"absolute broken src draws nothing",
			`<body style="margin:0"><img src="missing-763.png" style="position:absolute;left:100px;top:50px;width:80px;height:30px">`,
			[4]float64{}, 0,
		},
		{
			"absolute canvas",
			`<body style="margin:0"><canvas width="40" height="20" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></canvas>`,
			[4]float64{75, 37.5, 60, 22.5}, 1,
		},
		{
			"absolute svg",
			`<body style="margin:0"><svg width="40" height="20" style="position:absolute;left:100px;top:50px;width:80px;height:30px"><rect width="40" height="20" fill="#f00"/></svg>`,
			[4]float64{75, 37.5, 60, 22.5}, 1,
		},
		{
			"absolute height:0 draws nothing",
			`<body style="margin:0"><img src="` + uri + `" style="position:absolute;left:100px;top:50px;width:100px;height:0">`,
			[4]float64{}, 0,
		},
		{
			"absolute max-height clamps explicit height",
			`<body style="margin:0"><img src="` + uri + `" style="position:absolute;left:0;top:0;width:100px;height:100px;max-height:50px">`,
			[4]float64{0, 0, 75, 37.5}, 1,
		},
		{
			"absolute with padding",
			`<body style="margin:0"><img src="` + uri + `" style="position:absolute;padding:10px;left:100px;top:50px;width:80px;height:30px">`,
			[4]float64{82.5, 45, 60, 22.5}, 1,
		},
		{
			"absolute bottom anchored in relative parent",
			`<body style="margin:0"><div style="position:relative;height:200px"><img src="` + uri + `" style="position:absolute;bottom:0;left:0;width:80px;height:30px"></div>`,
			[4]float64{0, 127.5, 60, 22.5}, 1,
		},
		{
			"absolute top and bottom stretch height",
			`<body style="margin:0"><div style="position:relative;height:200px"><img src="` + uri + `" style="position:absolute;top:0;bottom:0;left:0;width:80px"></div>`,
			[4]float64{0, 0, 60, 150}, 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items := absImgItems(t, tc.src)
			if len(items) != tc.wantItems {
				t.Fatalf("got %d image items, want %d", len(items), tc.wantItems)
			}
			if tc.wantItems == 0 {
				return
			}
			it := items[0]
			if math.Abs(it.X-tc.want[0]) > 0.5 || math.Abs(it.Y-tc.want[1]) > 0.5 ||
				math.Abs(it.W-tc.want[2]) > 0.5 || math.Abs(it.H-tc.want[3]) > 0.5 {
				t.Errorf("image = (%g,%g,%g,%g), want about (%g,%g,%g,%g)",
					it.X, it.Y, it.W, it.H, tc.want[0], tc.want[1], tc.want[2], tc.want[3])
			}
		})
	}
}

// The mynavi thumbnail pattern: an aspect-ratio box (height:0 +
// padding-top) holding an absolutely positioned img with
// object-fit:cover, clipped by the box's overflow:hidden.
func TestAbsoluteImageInAspectRatioBox(t *testing.T) {
	uri := testPNGDataURI(t, 60, 40)
	src := `<html><head><style>
.cover{width:40%;max-width:138px}
.imgbox{position:relative;width:100%;height:0;padding-top:66.66%;overflow:hidden}
.imgbox img{position:absolute;top:0;right:0;bottom:0;left:0;width:100%;height:100%;object-fit:cover}
.imgbox img{height:auto}
</style></head><body style="margin:0"><div style="width:330px"><div class="cover"><div class="imgbox"><img src="` + uri + `"></div></div></div></body></html>`
	pages := run(t, src)
	items := imageItems(pages)
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	it := items[0]
	// 330px node, 40% cover = 132px = 99pt wide; padding-top 66.66%
	// of that = 66pt tall.
	if math.Abs(it.X) > 0.5 || math.Abs(it.Y) > 0.5 ||
		math.Abs(it.W-99) > 0.5 || math.Abs(it.H-66) > 0.5 {
		t.Errorf("image = (%g,%g,%g,%g), want about (0,0,99,66)", it.X, it.Y, it.W, it.H)
	}
	// object-fit:cover keeps the box as the item's own clip.
	if math.Abs(it.ClipW-99) > 0.5 || math.Abs(it.ClipH-65.99) > 0.5 {
		t.Errorf("item clip = %gx%g, want about 99x65.99", it.ClipW, it.ClipH)
	}
	// The overflow:hidden box must clip the image to its padding box.
	found := false
	for _, p := range pages {
		for _, item := range p.Items {
			if c, ok := item.(ClipItem); ok && !c.End &&
				math.Abs(c.X) < 0.5 && math.Abs(c.Y) < 0.5 &&
				math.Abs(c.W-99) < 0.5 && math.Abs(c.H-66) < 0.5 {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no clip for the aspect-ratio box found in %+v", pages[0].Items)
	}
}

// object-fit:cover on a mismatched box: the item keeps the box as its
// clip and the fitted image rect inside it.
func TestAbsoluteImageObjectFitCover(t *testing.T) {
	uri := testPNGDataURI(t, 40, 20)
	src := `<body style="margin:0"><img src="` + uri + `" style="position:absolute;left:10px;top:10px;width:80px;height:30px;object-fit:cover">`
	items := absImgItems(t, src)
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	it := items[0]
	// Box 60x22.5pt; a 2:1 image covering it is 60pt wide and 30pt
	// tall, centered, so it overflows vertically and is clipped
	// to the box.
	if math.Abs(it.ClipW-60) > 0.5 || math.Abs(it.ClipH-22.5) > 0.5 {
		t.Errorf("clip = (%g,%g,%g,%g), want box 60x22.5 at (7.5,7.5)", it.ClipX, it.ClipY, it.ClipW, it.ClipH)
	}
	if math.Abs(it.W-60) > 0.5 || math.Abs(it.H-30) > 0.5 {
		t.Errorf("fitted image = %gx%g, want 60x30", it.W, it.H)
	}
}
