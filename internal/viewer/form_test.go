//go:build browser

package viewer

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/gesture"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func loadWidgets(t *testing.T, body string) *browserState {
	t.Helper()
	path := filepath.Join(t.TempDir(), "form.html")
	if err := os.WriteFile(path, []byte("<html><body><form>"+body+"</form></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := giobackend.LoadHTML(path)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatalf("LoadHTML: %v", err)
	}
	return &browserState{
		pageWidgets: pageWidgets{widgets: buildControlWidgets(doc), selects: buildSelectWidgets(doc)},
		checks:      form.NewState(doc.DOM),
	}
}

func widgetByKind(t *testing.T, st *browserState, kind string) *controlWidget {
	t.Helper()
	for _, w := range st.widgets {
		if w.ctrl.Kind == kind {
			return w
		}
	}
	t.Fatalf("no widget of kind %q", kind)
	return nil
}

func TestBuildControlWidgets(t *testing.T) {
	st := loadWidgets(t, `<input type="text" name="q" value="hello">
<textarea name="t">line1
line2</textarea>
<input type="password" name="p" value="secret">
<input type="checkbox" name="c">`)
	if len(st.widgets) != 3 {
		t.Fatalf("got %d widgets, want 3 (text, textarea, password)", len(st.widgets))
	}
	if w := widgetByKind(t, st, "text"); w.ed.Text() != "hello" || !w.ed.SingleLine {
		t.Errorf("text: Text=%q SingleLine=%v, want hello/true", w.ed.Text(), w.ed.SingleLine)
	}
	if w := widgetByKind(t, st, "textarea"); w.ed.Text() != "line1\nline2" || w.ed.SingleLine {
		t.Errorf("textarea: Text=%q SingleLine=%v, want line1\\nline2/false", w.ed.Text(), w.ed.SingleLine)
	}
	if w := widgetByKind(t, st, "password"); w.ed.Mask == 0 {
		t.Error("password: Mask not set")
	}
	for _, w := range st.widgets {
		if w.ctrl.Kind == "checkbox" {
			t.Error("checkbox got an Editor")
		}
	}
}

func TestCollectEdits(t *testing.T) {
	st := loadWidgets(t, `<input type="text" name="q" value="hello">`)
	w := widgetByKind(t, st, "text")
	if n := len(st.collectEdits().Value); n != 0 {
		t.Errorf("unchanged: %d edits, want 0", n)
	}
	w.ed.SetText("changed")
	e := st.collectEdits()
	if v, ok := e.Value[w.ctrl.Node]; !ok || v != "changed" {
		t.Errorf("changed: Value = %v, want changed", e.Value)
	}
	w.ed.SetText("hello")
	if n := len(st.collectEdits().Value); n != 0 {
		t.Errorf("restored: %d edits, want 0", n)
	}
}

func TestControlPlaceholder(t *testing.T) {
	if got := controlPlaceholder(nil, true); got != "" {
		t.Errorf("nil node = %q, want empty", got)
	}
	noAttr := &dom.Node{Tag: "input", Attr: map[string]string{}}
	if got := controlPlaceholder(noAttr, true); got != "" {
		t.Errorf("missing placeholder = %q, want empty", got)
	}
	single := &dom.Node{Tag: "input", Attr: map[string]string{"placeholder": "a\r\nb\nc"}}
	if got := controlPlaceholder(single, true); got != "abc" {
		t.Errorf("singleLine = %q, want %q", got, "abc")
	}
	multi := &dom.Node{Tag: "textarea", Attr: map[string]string{"placeholder": "line1\nline2"}}
	if got := controlPlaceholder(multi, false); got != "line1\nline2" {
		t.Errorf("multiline = %q, want %q", got, "line1\nline2")
	}
}

func TestLayoutPlaceholder(t *testing.T) {
	sh := text.NewShaper()
	newGtx := func(w, h int) (layout.Context, op.CallOp) {
		ops := new(op.Ops)
		gtx := layout.Context{
			Ops:         ops,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(w, h)),
		}
		return gtx, colorMaterial(ops, editorHintColor)
	}

	gtx, hintM := newGtx(120, 24)
	d := layoutPlaceholder(gtx, sh, unit.Sp(12), "Search...", true, hintM)
	if d.Size.X <= 0 || d.Size.Y <= 0 {
		t.Fatalf("singleLine placeholder dims = %v, want positive", d.Size)
	}

	// Single-line placeholder does not wrap even in a narrow box; outer clip handles overflow.
	gtxNarrow, hintNarrow := newGtx(20, 24)
	dNarrow := layoutPlaceholder(gtxNarrow, sh, unit.Sp(12), "Very long placeholder text", true, hintNarrow)
	if dNarrow.Size.X <= 20 {
		t.Errorf("narrow singleLine placeholder width = %d, want > 20 (unwrapped)", dNarrow.Size.X)
	}

	// Multiline textarea placeholder renders across lines.
	gtxMulti, hintMulti := newGtx(120, 60)
	dMulti := layoutPlaceholder(gtxMulti, sh, unit.Sp(12), "line1\nline2", false, hintMulti)
	if dMulti.Size.Y <= d.Size.Y {
		t.Errorf("multiline placeholder height = %d, want > single-line %d", dMulti.Size.Y, d.Size.Y)
	}

	// Degenerate inputs return empty dimensions without panicking.
	gtxZero, hintZero := newGtx(4, 24)
	if got := layoutPlaceholder(gtxZero, sh, unit.Sp(12), "Notes", false, hintZero); got.Size != (image.Point{}) {
		t.Errorf("too-narrow textarea placeholder dims = %v, want zero", got.Size)
	}
	if got := layoutPlaceholder(gtx, sh, 0, "Search", true, hintM); got.Size != (image.Point{}) {
		t.Errorf("zero-size placeholder dims = %v, want zero", got.Size)
	}
}

func TestLayoutControlsPlaceholder(t *testing.T) {
	st := loadWidgets(t, `<input type="text" name="q" placeholder="Search">
<input type="password" name="p" placeholder="Secret">
<input type="text" name="f" value="filled" placeholder="Hidden">
<textarea name="t" placeholder="Notes"></textarea>`)
	sh := text.NewShaper()
	runLayout := func() {
		ops := new(op.Ops)
		gtx := layout.Context{
			Ops:         ops,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(600, 400)),
		}
		textM, selectM := editorMaterials(ops)
		st.layoutControls(gtx, sh, 0, textM, selectM)
	}

	runLayout()
	// Typing into the empty text box clears the placeholder; emptying restores it.
	w := widgetByKind(t, st, "text")
	w.ed.SetText("typed")
	runLayout()
	w.ed.SetText("")
	runLayout()
}

func TestCaretFromAdvances(t *testing.T) {
	adv := []float64{10, 10, 10}
	for _, c := range []struct {
		x    float64
		want int
	}{
		{-5, 0}, {0, 0}, {4, 0}, {6, 1}, {14, 1}, {16, 2}, {25, 2}, {26, 3}, {500, 3},
	} {
		if got := caretFromAdvances(adv, c.x); got != c.want {
			t.Errorf("caretFromAdvances(x=%v) = %d, want %d", c.x, got, c.want)
		}
	}
	if got := caretFromAdvances(nil, 10); got != 0 {
		t.Errorf("空の行 = %d, want 0", got)
	}
}

func TestPointInEditorArea(t *testing.T) {
	rect := image.Rect(100, 50, 300, 80)
	padX, dy := 4, 6
	for _, c := range []struct {
		name string
		pos  image.Point
		want bool
	}{
		{"枠の上部（Editor に届かない）", image.Pt(150, 52), false},
		{"枠の左端（Editor に届かない）", image.Pt(102, 70), false},
		{"Editor の左上", image.Pt(104, 56), true},
		{"枠の中ほど", image.Pt(200, 65), true},
		{"枠の下部（クリップ内）", image.Pt(200, 79), true},
		{"枠の外", image.Pt(200, 90), false},
		{"枠の下にはみ出した Editor 領域", image.Pt(200, 83), false},
	} {
		if got := pointInEditorArea(c.pos, rect, padX, dy); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// dy が負のときは枠の下部が Editor に届かない。
	if pointInEditorArea(image.Pt(200, 79), rect, 0, -6) {
		t.Error("dy<0: 枠の下部は Editor に届かないはず")
	}
}

func TestHandleFocusClickDeadStrip(t *testing.T) {
	st := loadWidgets(t, `<input type="text" name="q" value="hello">`)
	w := widgetByKind(t, st, "text")
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Source: router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600)),
	}
	textM, selectM := editorMaterials(&ops)
	st.layoutControls(gtx, text.NewShaper(), w.page, textM, selectM)
	router.Frame(&ops)

	// Force a dead strip: the editor sits 10px below the top of a
	// 200x30 box at the origin, so clicks at y < 10 never reach it.
	w.hitRect = image.Rect(0, 0, 200, 30)
	w.hitPadX = 4
	w.hitDY = 10
	w.hitShaper = text.NewShaper()
	w.hitFontSize = 12

	// A click inside the editor's own area is the editor's business:
	// the catcher must not move the caret or steal the handling.
	w.ed.SetCaret(0, 0)
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(100, 20)})
	if s, _ := w.ed.Selection(); s != 0 {
		t.Errorf("in-area click moved the caret to %d, want 0 (untouched)", s)
	}

	// A click in the top dead strip focuses the editor and puts the
	// caret near the click: x=190 is past the end of "hello".
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(190, 2)})
	if s, e := w.ed.Selection(); s != 5 || e != 5 {
		t.Errorf("caret = %d, %d; want 5, 5 (end of hello)", s, e)
	}
	// And the focus must be real: typed text lands at the caret.
	// (Same call order as TestPlaintextEditorUpdatesDOMThroughInput:
	// the focus command is delivered on the next router frame. The
	// EditEvent carries the caret range, as the OS IME fills it in.)
	st.pollEdits(gtx)
	router.Frame(&ops)
	router.Queue(key.EditEvent{Text: "!", Range: key.Range{Start: 5, End: 5}})
	st.pollEdits(gtx)
	if got := w.ed.Text(); got != "hello!" {
		t.Errorf("after dead-strip click, typing gave %q; want %q", got, "hello!")
	}
}

// deadStripWidget はデッドストリップのある部品を用意します。枠は
// (0,0)-(200,30)、Editor は 10px 下にずれている設定です。
func deadStripWidget(t *testing.T, body, kind string) (*browserState, *controlWidget, layout.Context) {
	t.Helper()
	st := loadWidgets(t, body)
	w := widgetByKind(t, st, kind)
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Source: new(input.Router).Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600)),
	}
	w.hitRect = image.Rect(0, 0, 200, 30)
	w.hitPadX = 4
	w.hitDY = 10
	w.hitShaper = text.NewShaper()
	w.hitFontSize = 12
	return st, w, gtx
}

func TestHandleFocusClickHiDPI(t *testing.T) {
	st, w, gtx := deadStripWidget(t, `<input type="text" name="q" value="hello">`, "text")
	// まず等倍で文字列の中ほどをクリックし、キャレット位置を取る。
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(22, 2)})
	want, _ := w.ed.Selection()
	if want <= 0 || want >= 5 {
		t.Fatalf("1x caret = %d; want a mid-string position for this test", want)
	}
	// ウィンドウの Metric が HiDPI (PxPerSp=2) でも、計測は描画時の
	// 1pt = 1px で行うのでキャレットは同じ位置になる。
	gtx.Metric = unit.Metric{PxPerDp: 2, PxPerSp: 2}
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(22, 2)})
	if s, _ := w.ed.Selection(); s != want {
		t.Errorf("HiDPI caret = %d; want %d (same as 1x)", s, want)
	}
}

func TestHandleFocusClickPassword(t *testing.T) {
	st, w, gtx := deadStripWidget(t, `<input type="password" name="p" value="secret">`, "password")
	// マスク文字で実測するので、右端のクリックは末尾に届く。
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(190, 2)})
	if s, e := w.ed.Selection(); s != 6 || e != 6 {
		t.Errorf("caret = %d, %d; want 6, 6 (end of secret)", s, e)
	}
}

func TestHandleFocusClickTextareaBottomRow(t *testing.T) {
	st, w, gtx := deadStripWidget(t, "<textarea name=\"b\">ab\ncd\nef</textarea>", "textarea")
	w.hitRect = image.Rect(0, 0, 200, 90)
	// 左端の帯の下の方をクリックすると、最終行の先頭に入る。
	st.handleFocusClick(gtx, w, gesture.ClickEvent{Kind: gesture.KindClick, Position: image.Pt(2, 80)})
	if s, e := w.ed.Selection(); s != 6 || e != 6 {
		t.Errorf("caret = %d, %d; want 6, 6 (start of last line)", s, e)
	}
}
