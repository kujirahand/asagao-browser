package layout

import (
	"math"
	"strings"
	"testing"
)

// allRects collects every RectItem on the pages.
func allRects(pages []*Page) []RectItem {
	var out []RectItem
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok {
				out = append(out, r)
			}
		}
	}
	return out
}

// allLines collects every LineItem on the pages.
func allLines(pages []*Page) []LineItem {
	var out []LineItem
	for _, p := range pages {
		out = append(out, lineItems(p)...)
	}
	return out
}

// firstFill returns the first filled RectItem (the control's background).
func firstFill(t *testing.T, pages []*Page) RectItem {
	t.Helper()
	for _, r := range allRects(pages) {
		if r.Fill != nil {
			return r
		}
	}
	t.Fatal("no filled RectItem")
	return RectItem{}
}

func countFills(pages []*Page) int {
	n := 0
	for _, r := range allRects(pages) {
		if r.Fill != nil {
			n++
		}
	}
	return n
}

func hasText(pages []*Page, s string) bool {
	for _, ti := range textItems(pages) {
		if ti.Text == s {
			return true
		}
	}
	return false
}

func nearF(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestTextInputValueAndFrame(t *testing.T) {
	pages := run(t, `<input type="text" value="hello">`)
	if !hasText(pages, "hello") {
		t.Errorf("want TextItem hello, got %v", textItems(pages))
	}
	if len(allLines(pages)) != 4 {
		t.Errorf("got %d border lines, want 4", len(allLines(pages)))
	}
	box := firstFill(t, pages)
	if box.H < 6 {
		t.Errorf("height = %v, want > 6", box.H)
	}
	base := box.W
	pages = run(t, `<input type="text" size="40">`)
	if wide := firstFill(t, pages); wide.W <= base || !nearF(wide.H, box.H) {
		t.Errorf("size=40: w=%v h=%v, want wider than %v with h=%v", wide.W, wide.H, base, box.H)
	}
}

func TestPasswordDrawsBullets(t *testing.T) {
	pages := run(t, `<input type="password" value="abc">`)
	if !hasText(pages, "•••") {
		t.Errorf("want bullets, got %v", textItems(pages))
	}
	if hasText(pages, "abc") {
		t.Error("password value must not be drawn")
	}
}

func TestHiddenInputDrawsNothing(t *testing.T) {
	pages := run(t, `<input type="hidden" value="secret">`)
	if n := len(allRects(pages)) + len(allLines(pages)) + len(textItems(pages)); n != 0 {
		t.Errorf("hidden input produced %d items", n)
	}
}

func TestCheckboxAndRadioChecked(t *testing.T) {
	for _, typ := range []string{"checkbox", "radio"} {
		off := len(allRects(run(t, `<input type="`+typ+`">`)))
		on := len(allRects(run(t, `<input type="`+typ+`" checked>`)))
		if on != off+1 {
			t.Errorf("%s: %d rects checked vs %d unchecked, want one more", typ, on, off)
		}
	}
	box := firstFill(t, run(t, `<input type="checkbox">`))
	if !nearF(box.W, 10) || !nearF(box.H, 10) {
		t.Errorf("checkbox size = %vx%v, want 10x10", box.W, box.H)
	}
}

func TestCheckMarkIsIdentifiable(t *testing.T) {
	for _, typ := range []string{"checkbox", "radio"} {
		var marks, others int
		for _, r := range allRects(run(t, `<input type="`+typ+`" checked>`)) {
			if r.Control != nil {
				if r.Control.Tag != "input" || r.Control.Attr["type"] != typ {
					t.Errorf("%s: mark Control = %+v", typ, r.Control)
				}
				marks++
			} else {
				others++
			}
		}
		if marks != 1 {
			t.Errorf("%s: %d marks with Control, want 1", typ, marks)
		}
		if others == 0 {
			t.Errorf("%s: the frame should be a RectItem without Control", typ)
		}
	}
	for _, r := range allRects(run(t, `<input type="checkbox">`)) {
		if r.Control != nil {
			t.Errorf("unchecked checkbox has a mark with Control: %+v", r)
		}
	}
}

func TestSubmitLabel(t *testing.T) {
	if !hasText(run(t, `<input type="submit" value="Go">`), "Go") {
		t.Error("want label Go")
	}
	if !hasText(run(t, `<input type="submit">`), "Submit") {
		t.Error("want default label Submit")
	}
	if !hasText(run(t, `<button>  Send   it </button>`), "Send it") {
		t.Error("want button label Send it")
	}
}

func TestSelectDrawsSelectedOption(t *testing.T) {
	pages := run(t, `<select><option>One</option><option selected>Two</option></select>`)
	if !hasText(pages, "Two") || hasText(pages, "One") {
		t.Errorf("want Two only, got %v", textItems(pages))
	}
	pages = run(t, `<select><option>One</option><option>Two</option></select>`)
	if !hasText(pages, "One") || hasText(pages, "Two") {
		t.Errorf("want One only, got %v", textItems(pages))
	}
}

func TestTextareaRowsChangeHeight(t *testing.T) {
	h2 := firstFill(t, run(t, `<textarea rows="2">a</textarea>`)).H
	h3 := firstFill(t, run(t, `<textarea rows="3">a</textarea>`)).H
	if h3 <= h2 {
		t.Errorf("rows=3 height %v, want > rows=2 height %v", h3, h2)
	}
	pages := run(t, "<textarea rows=\"2\">l1\nl2\nl3</textarea>")
	if !hasText(pages, "l1") || !hasText(pages, "l2") || hasText(pages, "l3") {
		t.Errorf("want rows limited to 2 lines, got %v", textItems(pages))
	}
}

func TestControlCSSWidth(t *testing.T) {
	box := firstFill(t, run(t, `<input type="text" style="width: 200px">`))
	if !nearF(box.W, 150) {
		t.Errorf("width = %v, want 150pt", box.W)
	}
}

func textY(t *testing.T, pages []*Page, s string) float64 {
	t.Helper()
	for _, ti := range textItems(pages) {
		if ti.Text == s {
			return ti.Y
		}
	}
	t.Fatalf("no TextItem %q", s)
	return 0
}

func TestHiddenInputDoesNotAffectLayout(t *testing.T) {
	// A hidden input generates no box, so a block holding only one
	// lays out exactly like the same block left empty. (The block's
	// own margins still apply, as they do for any empty block; that
	// is the engine's general empty-block behavior, not an effect
	// of the input.)
	with := textY(t, run(t, `<p>a</p><p><input type="hidden" name="h"></p><p>b</p>`), "b")
	empty := textY(t, run(t, `<p>a</p><p></p><p>b</p>`), "b")
	if !nearF(with, empty) {
		t.Errorf("b at y=%v with hidden input, %v with an empty block", with, empty)
	}
	// Inline, a hidden input between words moves nothing either.
	// (The text items themselves may split at the element boundary,
	// as they do at any inline element; the glyphs stay in place, so
	// compare the start position and the set of baselines.)
	startAndBaselines := func(src string) (float64, map[float64]bool) {
		items := textItems(run(t, src))
		if len(items) == 0 {
			t.Fatal("no text items")
		}
		ys := map[float64]bool{}
		for _, ti := range items {
			ys[ti.Y] = true
		}
		return items[0].X, ys
	}
	xWith, ysWith := startAndBaselines(`<p>a <input type="hidden" name="h"> b</p>`)
	xWithout, ysWithout := startAndBaselines(`<p>a b</p>`)
	if !nearF(xWith, xWithout) {
		t.Errorf("inline text starts at x=%v with hidden input, %v without", xWith, xWithout)
	}
	if len(ysWith) != len(ysWithout) {
		t.Fatalf("inline baselines = %v with hidden input, %v without", ysWith, ysWithout)
	}
	for y := range ysWith {
		if !ysWithout[y] {
			t.Errorf("baseline %v with hidden input not present without", y)
		}
	}
}

func TestTinyControlNoNegativeRects(t *testing.T) {
	for _, h := range []string{
		`<input type="checkbox" checked style="width: 2pt; height: 2pt">`,
		`<input type="radio" checked style="width: 2pt; height: 2pt">`,
		`<select style="width: 2pt; height: 2pt"><option>One</option></select>`,
	} {
		for _, r := range allRects(run(t, h)) {
			if r.W < 0 || r.H < 0 {
				t.Errorf("%s: negative rect %vx%v", h, r.W, r.H)
			}
		}
	}
}

func TestPlaceholder(t *testing.T) {
	gray := func(pages []*Page, s string) bool {
		for _, ti := range textItems(pages) {
			if ti.Text == s {
				return nearF(ti.Color.R, 0.55)
			}
		}
		return false
	}
	pages := run(t, `<input type="text" placeholder="Name">`)
	if !hasText(pages, "Name") || !gray(pages, "Name") {
		t.Errorf("want gray placeholder Name, got %v", textItems(pages))
	}
	pages = run(t, `<input type="text" value="Bob" placeholder="Name">`)
	if !hasText(pages, "Bob") || hasText(pages, "Name") {
		t.Errorf("want value Bob only, got %v", textItems(pages))
	}
	pages = run(t, `<input type="password" placeholder="Secret">`)
	if !hasText(pages, "Secret") {
		t.Errorf("want plain password placeholder, got %v", textItems(pages))
	}
	pages = run(t, `<textarea placeholder="Notes"></textarea>`)
	if !hasText(pages, "Notes") || !gray(pages, "Notes") {
		t.Errorf("want gray textarea placeholder, got %v", textItems(pages))
	}
	pages = run(t, `<textarea placeholder="Notes">real</textarea>`)
	if !hasText(pages, "real") || hasText(pages, "Notes") {
		t.Errorf("want textarea content only, got %v", textItems(pages))
	}
}

func TestControlCSSHeight(t *testing.T) {
	box := firstFill(t, run(t, `<input type="text" style="height: 40px">`))
	if !nearF(box.H, 30) {
		t.Errorf("height = %v, want 30pt", box.H)
	}
}

func TestControlInlineWithText(t *testing.T) {
	pages := run(t, `<p>Name: <input type="text" value="Bob"> end</p>`)
	var name, bob, end *TextItem
	items := textItems(pages)
	for i := range items {
		switch {
		case strings.HasPrefix(items[i].Text, "Name"):
			name = &items[i]
		case items[i].Text == "Bob":
			bob = &items[i]
		case strings.HasSuffix(items[i].Text, "end"):
			end = &items[i]
		}
	}
	if name == nil || bob == nil || end == nil {
		t.Fatalf("missing text items: %v", items)
	}
	box := firstFill(t, pages)
	if !(name.X < box.X && box.X < bob.X && bob.X < box.X+box.W && box.X+box.W <= end.X+0.01) {
		t.Errorf("order wrong: name=%v box=%v..%v bob=%v end=%v", name.X, box.X, box.X+box.W, bob.X, end.X)
	}
	if !nearF(name.Y, end.Y) {
		t.Errorf("text baselines differ: %v vs %v", name.Y, end.Y)
	}
}

func TestTextItemControl(t *testing.T) {
	pages := run(t, `<p>plain</p><input type="text" value="hello"><select><option>Two</option></select>`)
	want := map[string]string{"plain": "", "hello": "input", "Two": "select"}
	seen := map[string]bool{}
	for _, ti := range textItems(pages) {
		tag, ok := want[ti.Text]
		if !ok {
			continue
		}
		seen[ti.Text] = true
		got := ""
		if ti.Control != nil {
			got = ti.Control.Tag
		}
		if got != tag {
			t.Errorf("TextItem %q: Control tag = %q, want %q", ti.Text, got, tag)
		}
	}
	for s := range want {
		if !seen[s] {
			t.Errorf("no TextItem %q", s)
		}
	}
}

func TestButtonColors(t *testing.T) {
	// Default button inside a white-text parent gets black text on gray background.
	pages := run(t, `<div style="color: white"><button>OK</button></div>`)
	box := firstFill(t, pages)
	if !nearF(box.Fill.R, 240.0/255) || !nearF(box.Fill.G, 240.0/255) || !nearF(box.Fill.B, 240.0/255) {
		t.Errorf("default button fill = %+v, want #f0f0f0", box.Fill)
	}
	items := textItems(pages)
	if len(items) != 1 || items[0].Text != "OK" {
		t.Fatalf("got text items %+v, want single OK", items)
	}
	if items[0].Color.R != 0 || items[0].Color.G != 0 || items[0].Color.B != 0 {
		t.Errorf("default button text color = %+v, want black", items[0].Color)
	}

	// Author-styled button honors both background-color and color.
	pages = run(t, `<button style="background-color: #0066cc; color: white">Go</button>`)
	box = firstFill(t, pages)
	if !nearF(box.Fill.R, 0) || !nearF(box.Fill.G, 0x66/255.0) || !nearF(box.Fill.B, 0xcc/255.0) {
		t.Errorf("styled button fill = %+v, want #0066cc", box.Fill)
	}
	items = textItems(pages)
	if len(items) != 1 || items[0].Text != "Go" {
		t.Fatalf("got text items %+v, want single Go", items)
	}
	if !nearF(items[0].Color.R, 1) || !nearF(items[0].Color.G, 1) || !nearF(items[0].Color.B, 1) {
		t.Errorf("styled button text color = %+v, want white", items[0].Color)
	}

	// Transparent button emits no background fill.
	pages = run(t, `<button style="background-color: transparent; color: white">Ghost</button>`)
	if n := countFills(pages); n != 0 {
		t.Errorf("transparent button emitted %d fills, want 0", n)
	}
	items = textItems(pages)
	if len(items) != 1 || !nearF(items[0].Color.R, 1) || !nearF(items[0].Color.G, 1) || !nearF(items[0].Color.B, 1) {
		t.Errorf("transparent button text = %+v, want white", items)
	}

	// Submit input inside a white-text parent also gets black text on gray background.
	pages = run(t, `<div style="color: white"><input type="submit" value="Send"></div>`)
	box = firstFill(t, pages)
	if !nearF(box.Fill.R, 240.0/255) || !nearF(box.Fill.G, 240.0/255) || !nearF(box.Fill.B, 240.0/255) {
		t.Errorf("submit fill = %+v, want #f0f0f0", box.Fill)
	}
	items = textItems(pages)
	if len(items) != 1 || items[0].Color.R != 0 || items[0].Color.G != 0 || items[0].Color.B != 0 {
		t.Errorf("submit text = %+v, want black", items)
	}
}

// A control inside a positioned, z-indexed ancestor must paint above that
// ancestor's background (Issue #502).
func TestButtonFacePaintsAbovePositionedAncestorBackground(t *testing.T) {
	pages := run(t, `<div style="position:absolute;z-index:15;left:0;top:0;width:300px;height:100px;background-color:#ff0000">
<button style="background-color:#0000ff;color:#fff">Submit</button></div>`)
	items := pages[0].Items
	bg := rectIndex(items, 1, 0, 0)
	face := rectIndex(items, 0, 0, 1)
	if bg < 0 || face < 0 {
		t.Fatalf("rects not found: ancestor=%d face=%d", bg, face)
	}
	if face < bg {
		t.Errorf("button face (index %d) is painted before ancestor background (index %d)", face, bg)
	}
}

func TestProgressBarPaintsAbovePositionedAncestorBackground(t *testing.T) {
	pages := run(t, `<div style="position:absolute;z-index:15;left:0;top:0;width:300px;height:100px;background-color:#ff0000">
<progress value="50" max="100"></progress></div>`)
	items := pages[0].Items
	bg := rectIndex(items, 1, 0, 0)
	bar := rectIndex(items, progressColor.R, progressColor.G, progressColor.B)
	if bg < 0 || bar < 0 {
		t.Fatalf("rects not found: ancestor=%d bar=%d", bg, bar)
	}
	if bar < bg {
		t.Errorf("progress bar (index %d) is painted before ancestor background (index %d)", bar, bg)
	}
}
