//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
