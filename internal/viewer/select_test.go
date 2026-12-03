//go:build browser

package viewer

import (
	"reflect"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func selectedTexts(st *browserState, sel *dom.Node) []string {
	var out []string
	for _, o := range st.checks.Selected(sel) {
		out = append(out, optionText(o))
	}
	return out
}

func TestSelectOpenChooseClose(t *testing.T) {
	st := loadWidgets(t, `<select name="s"><option value="1">One</option><option value="2" selected>Two</option><option value="3">Three</option></select>`)
	if len(st.selects) != 1 {
		t.Fatalf("got %d select widgets, want 1", len(st.selects))
	}
	sw := st.selects[0]
	sel := sw.ctrl.Node
	if !st.openSelect(sw) || st.open != sw || len(st.rows) != 3 {
		t.Fatalf("open: open=%v rows=%d, want the select and 3 rows", st.open, len(st.rows))
	}
	st.chooseOption(st.rows[2].opt)
	if st.open != nil || st.rows != nil {
		t.Error("single select stayed open after choosing")
	}
	if got := selectedTexts(st, sel); !reflect.DeepEqual(got, []string{"Three"}) {
		t.Errorf("selected %v, want [Three]", got)
	}
	e := st.collectEdits()
	if len(e.Selected) != 3 || !e.Selected[st.checks.Options(sel)[2]] {
		t.Errorf("collectEdits().Selected = %v, want all 3 options with Three selected", e.Selected)
	}
}

func TestSelectOutsideClickCloses(t *testing.T) {
	st := loadWidgets(t, `<select name="s"><option>One</option><option>Two</option></select>`)
	sw := st.selects[0]
	st.openSelect(sw)
	st.closeSelect() // what a click outside the panel (or Esc) does
	if st.open != nil || st.rows != nil || st.dismiss != nil {
		t.Error("dropdown still open after closing")
	}
	if got := selectedTexts(st, sw.ctrl.Node); !reflect.DeepEqual(got, []string{"One"}) {
		t.Errorf("selected %v, want the unchanged [One]", got)
	}
	if n := len(st.collectEdits().Selected); n != 0 {
		t.Errorf("closing without choosing made %d select edits", n)
	}
}

func TestSelectMultipleStaysOpen(t *testing.T) {
	st := loadWidgets(t, `<select name="m" multiple><option>A</option><option>B</option></select>`)
	sw := st.selects[0]
	st.openSelect(sw)
	st.chooseOption(st.rows[0].opt)
	st.chooseOption(st.rows[1].opt)
	if st.open != sw {
		t.Fatal("multiple select closed after choosing")
	}
	if got := selectedTexts(st, sw.ctrl.Node); !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Errorf("selected %v, want [A B]", got)
	}
	st.chooseOption(st.rows[0].opt)
	if got := selectedTexts(st, sw.ctrl.Node); !reflect.DeepEqual(got, []string{"B"}) {
		t.Errorf("after toggling A off: %v, want [B]", got)
	}
}

func TestSelectDisabled(t *testing.T) {
	st := loadWidgets(t, `<select name="s"><option>One</option><option disabled>Two</option></select><select name="d" disabled><option>X</option></select>`)
	st.openSelect(st.selects[0])
	st.chooseOption(st.rows[1].opt)
	if st.open == nil {
		t.Error("choosing a disabled option closed the dropdown")
	}
	if got := selectedTexts(st, st.selects[0].ctrl.Node); !reflect.DeepEqual(got, []string{"One"}) {
		t.Errorf("selected %v, want [One]", got)
	}
	if st.openSelect(st.selects[1]) || st.open != nil {
		t.Error("a disabled select opened")
	}
}
