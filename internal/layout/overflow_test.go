package layout

import (
	"math"
	"strings"
	"testing"
)

// itemSeq renders a page's items as a compact sequence for
// structural assertions: "clip" for a ClipItem start, "end" for its
// close, "text:<content>" for text, "rect" for a filled rect.
func itemSeq(pg *Page) []string {
	var out []string
	for _, it := range pg.Items {
		switch v := it.(type) {
		case ClipItem:
			if v.End {
				out = append(out, "end")
			} else {
				out = append(out, "clip")
			}
		case TextItem:
			out = append(out, "text:"+v.Text)
		case RectItem:
			if v.Fill != nil {
				out = append(out, "rect")
			}
		}
	}
	return out
}

func clipRects(pg *Page) []ClipItem {
	var out []ClipItem
	for _, it := range pg.Items {
		if c, ok := it.(ClipItem); ok && !c.End {
			out = append(out, c)
		}
	}
	return out
}

// clipSpan returns the [start, end) indexes in seq covered by the
// first clip pair, or (-1, -1).
func clipSpan(seq []string) (int, int) {
	start := -1
	for i, s := range seq {
		if s == "clip" && start < 0 {
			start = i
		}
		if s == "end" && start >= 0 {
			return start, i
		}
	}
	return start, -1
}

func textIndex(seq []string, want string) int {
	for i, s := range seq {
		if s == "text:"+want {
			return i
		}
	}
	return -1
}

// Issue #384: content overflowing an overflow:hidden box is
// wrapped in a clip to the box's padding box; following content is
// not clipped.
func TestOverflowHiddenClipsContent384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px;overflow:hidden"><p>one</p><p>two</p><p>three</p></div><p>after</p></body>`)
	seq := itemSeq(pages[0])
	start, end := clipSpan(seq)
	if start < 0 || end < 0 {
		t.Fatalf("no clip pair in %v", seq)
	}
	for _, want := range []string{"one", "two", "three"} {
		if i := textIndex(seq, want); i < start || i > end {
			t.Errorf("%q at %d, want inside the clip [%d,%d] in %v", want, i, start, end, seq)
		}
	}
	if i := textIndex(seq, "after"); i < end {
		t.Errorf("following text at %d, want after the clip end %d in %v", i, end, seq)
	}
	clips := clipRects(pages[0])
	if len(clips) != 1 || math.Abs(clips[0].H-30) > 0.01 {
		t.Errorf("clips = %v, want one clip of height 30pt (40px)", clips)
	}
}

// Without a non-visible overflow nothing is clipped.
func TestOverflowVisibleNoClip384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px"><p>one</p><p>two</p></div></body>`)
	if n := len(clipRects(pages[0])); n != 0 {
		t.Errorf("clips = %d, want 0", n)
	}
}

// Nested overflow boxes clip to the intersection of both padding
// boxes.
func TestOverflowNestedIntersection384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:100px;overflow:hidden"><div style="height:200px;overflow:hidden"><p>deep</p></div></div></body>`)
	clips := clipRects(pages[0])
	if len(clips) != 1 {
		t.Fatalf("clips = %v, want a single intersected clip", clips)
	}
	if math.Abs(clips[0].H-75) > 0.01 {
		t.Errorf("clip height = %v, want 75 (the outer box's 100px)", clips[0].H)
	}
}

// The Kakaku shape from Issue #384: an image-replacement heading
// (height:0 with padding-top) clips its text to the padding box.
func TestOverflowImageReplacementHeading384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><h2 style="height:0;padding-top:16px;overflow:hidden">見出し</h2></body>`)
	clips := clipRects(pages[0])
	if len(clips) != 1 || math.Abs(clips[0].H-12) > 0.01 {
		t.Fatalf("clips = %v, want one clip of height 12pt (16px)", clips)
	}
	seq := itemSeq(pages[0])
	start, end := clipSpan(seq)
	if i := textIndex(seq, "見出し"); i < start || i > end {
		t.Errorf("heading text not inside the clip: %v", seq)
	}
}

// A relative shift moves the clip with the content.
func TestOverflowRelativeShift384(t *testing.T) {
	mk := func(top string) []ClipItem {
		pages := run(t, `<body style="margin:0"><div style="position:relative;top:`+top+`"><div style="height:40px;overflow:hidden"><p>one</p><p>two</p></div></div></body>`)
		return clipRects(pages[0])
	}
	a, b := mk("0px"), mk("20px")
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("clips = %v / %v, want one each", a, b)
	}
	if math.Abs((b[0].Y-a[0].Y)-15) > 0.01 {
		t.Errorf("clip Y shift = %v, want 15 (20px)", b[0].Y-a[0].Y)
	}
}

// An absolutely positioned child whose containing block is the
// overflow box itself is clipped by it.
func TestOverflowAbsposChild384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="position:relative;height:40px;overflow:hidden"><div style="position:absolute;top:30px;left:0">abs</div></div></body>`)
	seq := itemSeq(pages[0])
	start, end := clipSpan(seq)
	if start < 0 {
		t.Fatalf("no clip pair in %v", seq)
	}
	if i := textIndex(seq, "abs"); i < start || i > end {
		t.Errorf("abs text not inside the clip: %v", seq)
	}
}

// An absolutely positioned child whose containing block is outside
// the overflow box (here the initial containing block) is not
// clipped by it.
func TestOverflowAbsposOutsideCB384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px;overflow:hidden"><div style="position:absolute;top:200px;left:0">far</div></div><p>x</p></body>`)
	seq := itemSeq(pages[0])
	start, end := clipSpan(seq)
	i := textIndex(seq, "far")
	if i < 0 {
		t.Fatalf("abs text missing: %v", seq)
	}
	if start >= 0 && i > start && i < end {
		t.Errorf("outside-CB abs text inside the clip: %v", seq)
	}
}

// One non-visible axis is enough: the other axis computes to auto,
// so both axes clip.
func TestOverflowOneAxis384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px;overflow-x:hidden"><p>one</p></div></body>`)
	if n := len(clipRects(pages[0])); n != 1 {
		t.Errorf("clips = %d, want 1", n)
	}
	pages = run(t, `<body style="margin:0"><div style="height:40px;overflow:visible hidden"><p>one</p></div></body>`)
	if n := len(clipRects(pages[0])); n != 1 {
		t.Errorf("two-value overflow: clips = %d, want 1", n)
	}
}

// A clipped box split across pages keeps a balanced clip pair on
// every page it touches.
func TestOverflowPageSplitBalanced384(t *testing.T) {
	var body strings.Builder
	body.WriteString(`<body style="margin:0"><div style="height:3000px;overflow:hidden">`)
	for i := 0; i < 120; i++ {
		body.WriteString(`<p>line</p>`)
	}
	body.WriteString(`</div><p>tail</p></body>`)
	pages := run(t, body.String())
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want a split", len(pages))
	}
	for pi, pg := range pages {
		depth := 0
		for _, it := range pg.Items {
			if c, ok := it.(ClipItem); ok {
				if c.End {
					depth--
				} else {
					depth++
				}
				if depth < 0 {
					t.Fatalf("page %d: clip closed before opened", pi)
				}
			}
		}
		if depth != 0 {
			t.Errorf("page %d: %d clips left open", pi, depth)
		}
	}
	// The second page's lines are clipped too.
	seq := itemSeq(pages[1])
	if start, _ := clipSpan(seq); start < 0 {
		t.Errorf("page 2 has no clip pair: %.80v", seq)
	}
}

// A clip axis next to a visible axis stays one-axis (CSS Overflow
// 3 computed values): overflow-x:clip clips only horizontally, so
// the emitted clip's vertical extent is unbounded.
func TestOverflowClipAxisOnly384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px;overflow-x:clip"><p>one</p></div></body>`)
	clips := clipRects(pages[0])
	if len(clips) != 1 {
		t.Fatalf("clips = %v, want 1", clips)
	}
	if clips[0].H < 1e5 {
		t.Errorf("clip height = %v, want an unbounded extent (no vertical clip)", clips[0].H)
	}
	if math.Abs(clips[0].W-595.28) > 1 {
		t.Errorf("clip width = %v, want the padding box width (about 595)", clips[0].W)
	}
	// And the reverse pairing, via the two-value shorthand.
	pages = run(t, `<body style="margin:0"><div style="height:40px;overflow:visible clip"><p>one</p></div></body>`)
	clips = clipRects(pages[0])
	if len(clips) != 1 || clips[0].W < 1e5 || math.Abs(clips[0].H-30) > 0.01 {
		t.Errorf("clips = %v, want one clip with unbounded width and height 30", clips)
	}
}

// A sticky subtree rooted inside the box moves in a different
// frame, so it is not stamped with the box's clip; ordinary content
// next to it still is.
func TestOverflowStickyInsideNotClipped384(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:40px;overflow:hidden"><p>plain</p><div style="position:sticky;top:0"><p>sticky</p></div></div></body>`)
	seq := itemSeq(pages[0])
	start, end := clipSpan(seq)
	if start < 0 {
		t.Fatalf("no clip pair in %v", seq)
	}
	if i := textIndex(seq, "plain"); i < start || i > end {
		t.Errorf("plain text not inside the clip: %v", seq)
	}
	if i := textIndex(seq, "sticky"); i > start && i < end {
		t.Errorf("sticky text inside the clip: %v", seq)
	}
}
