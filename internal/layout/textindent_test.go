package layout

import (
	"testing"
)

// Issue #832: the mainichi.jp header logo is an <a> whose text is
// hidden with the classic text-indent:-99em + overflow:hidden
// technique while the logo itself is a background image. text-indent
// had no implementation at all, so the link text painted on top of
// the background logo and the logo looked doubled. text-indent shifts
// the first line of a block's inline content (lengths, and
// percentages of the containing block width; it is inherited).

func TestTextIndentShiftsFirstLine832(t *testing.T) {
	mk := func(style string) []TextItem {
		return textItems(run(t, `<body style="margin:0"><p style="width:200px;`+style+`">Hello</p>`))
	}
	base := mk("")
	if len(base) != 1 {
		t.Fatalf("base: got %d text items, want 1", len(base))
	}
	ind := mk("text-indent:50px")
	if len(ind) != 1 {
		t.Fatalf("indented: got %d text items, want 1", len(ind))
	}
	nearPt(t, "indent dx", ind[0].X-base[0].X, 37.5) // 50px
	// A percentage indent refers to the containing block width (200px).
	pct := mk("text-indent:50%")
	if len(pct) != 1 {
		t.Fatalf("pct: got %d text items, want 1", len(pct))
	}
	nearPt(t, "indent pct dx", pct[0].X-base[0].X, 75) // 100px
}

// The logo pattern: a large negative indent pushes the first line
// far to the left, out of the box (which clips it with
// overflow:hidden).
func TestTextIndentNegativeHidesLogoText832(t *testing.T) {
	items := textItems(run(t, `<body style="margin:0"><div style="width:180px;height:40px;overflow:hidden">`+
		`<a href="/" style="display:block;width:180px;height:40px;font-size:16px;text-indent:-99em">ABCD</a></div>`))
	if len(items) != 1 {
		t.Fatalf("got %d text items, want 1", len(items))
	}
	// -99em at 16px font = -1584px = -1188pt: far outside the box.
	if items[0].X > -500 {
		t.Errorf("logo text X = %v, want < -500 (pushed out of the box)", items[0].X)
	}
}

// Only the first line moves: a second line (after a forced break)
// keeps the normal start.
func TestTextIndentOnlyFirstLine832(t *testing.T) {
	items := textItems(run(t, `<body style="margin:0"><p style="width:200px;text-indent:50px">One<br>Two</p>`))
	var one, two *TextItem
	for i := range items {
		switch items[i].Text {
		case "One":
			one = &items[i]
		case "Two":
			two = &items[i]
		}
	}
	if one == nil || two == nil {
		t.Fatalf("got %d text items, want One and Two", len(items))
	}
	nearPt(t, "first line dx", one.X-two.X, 37.5) // 50px on the first line only
}

// A wrapped (not force-broken) paragraph: the continuation lines of
// the same paragraph start at the normal edge, not the indent.
func TestTextIndentWrappedContinuation832(t *testing.T) {
	items := textItems(run(t, `<body style="margin:0"><p style="width:100px;text-indent:40px">aaaa bbbb cccc dddd eeee ffff gggg hhhh</p>`))
	if len(items) < 2 {
		t.Fatalf("got %d text items, want a wrapped paragraph", len(items))
	}
	first := items[0]
	nearPt(t, "wrapped first line dx", first.X, 30) // 40px
	for _, it := range items[1:] {
		if it.Y > first.Y && it.X > 1 {
			t.Errorf("continuation line %q at X=%v, want ~0 (indent is first-line only)", it.Text, it.X)
		}
	}
}

// An indent at or beyond the line width leaves the first line empty;
// the text starts on the next line at the full width instead of
// overflowing on one line.
func TestTextIndentBeyondWidth832(t *testing.T) {
	items := textItems(run(t, `<body style="margin:0"><p style="width:100px;text-indent:300px">Hello world</p>`))
	if len(items) == 0 {
		t.Fatal("no text items")
	}
	for _, it := range items {
		if it.X > 1 {
			t.Errorf("text %q at X=%v, want ~0 (first line empty, text at full width)", it.Text, it.X)
		}
	}
	base := textItems(run(t, `<body style="margin:0"><p style="width:100px">Hello world</p>`))
	if len(base) == 0 {
		t.Fatal("no base text items")
	}
	// The indented paragraph is one line taller (the empty first line).
	if items[0].Y <= base[0].Y {
		t.Errorf("text Y = %v, want below the unindented Y %v (empty first line)", items[0].Y, base[0].Y)
	}
}
