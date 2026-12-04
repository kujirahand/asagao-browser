//go:build browser

package viewer

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		widgets: buildControlWidgets(doc),
		checks:  form.NewState(doc.DOM),
		selects: buildSelectWidgets(doc),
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
