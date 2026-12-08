//go:build browser

package viewer

import (
	"net/url"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func setField(t *testing.T, st *browserState, name, val string) *dom.Node {
	t.Helper()
	for _, w := range st.widgets {
		if w.ctrl.Node.Attr["name"] == name {
			w.ed.SetText(val)
			return w.ctrl.Node
		}
	}
	t.Fatalf("no field %q", name)
	return nil
}

func TestImplicitSubmitDefaultButton(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/search"><input type="text" name="q"><input type="submit" name="go" value="Go"></form>`, "https://example.com/")
	n := setField(t, st, "q", "asagao")
	req, ok := st.tryImplicitSubmit(n)
	if !ok {
		t.Fatal("implicit submission did not happen")
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/search" || u.Query().Get("q") != "asagao" || u.Query().Get("go") != "Go" {
		t.Errorf("url = %q", req.URL)
	}
}

func TestImplicitSubmitNoButtonSingleField(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/search"><input name="q"></form>`, "https://example.com/")
	n := setField(t, st, "q", "x")
	req, ok := st.tryImplicitSubmit(n)
	if !ok {
		t.Fatal("implicit submission did not happen")
	}
	u, _ := url.Parse(req.URL)
	if u.Path != "/search" || u.Query().Get("q") != "x" {
		t.Errorf("url = %q", req.URL)
	}
}

func TestImplicitSubmitNoButtonTwoFields(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/login"><input name="user"><input type="password" name="pw"></form>`, "https://example.com/")
	n := setField(t, st, "user", "a")
	if _, ok := st.tryImplicitSubmit(n); ok {
		t.Error("two blocking fields without a default button must not submit")
	}
}

func TestImplicitSubmitOutsideForm(t *testing.T) {
	st := loadSubmitPage(t, `<input name="q"><form action="/x"><input type="submit"></form>`, "https://example.com/")
	n := setField(t, st, "q", "a")
	if _, ok := st.tryImplicitSubmit(n); ok {
		t.Error("field outside a form must not submit")
	}
}

func TestImplicitSubmitDefaultButtonWithTwoFields(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/login"><input name="user"><input type="password" name="pw"><input type="submit" name="go" value="in"></form>`, "https://example.com/")
	n := setField(t, st, "user", "a")
	req, ok := st.tryImplicitSubmit(n)
	if !ok {
		t.Fatal("default button must allow submission")
	}
	u, _ := url.Parse(req.URL)
	if u.Query().Get("user") != "a" || u.Query().Get("go") != "in" {
		t.Errorf("url = %q", req.URL)
	}
}

func TestImplicitSubmitDisabledDefaultButton(t *testing.T) {
	// The default button is the first submit button in tree order even
	// when disabled; a disabled default button blocks implicit
	// submission instead of falling back to a later button or to a
	// submitter-less submission.
	st := loadSubmitPage(t, `<form action="/search"><input name="q"><input type="submit" name="go" value="Go" disabled></form>`, "https://example.com/")
	n := setField(t, st, "q", "x")
	if _, ok := st.tryImplicitSubmit(n); ok {
		t.Error("disabled default button must block implicit submission")
	}
	st = loadSubmitPage(t, `<form action="/search"><input name="q"><input type="submit" name="first" value="1" disabled><input type="submit" name="second" value="2"></form>`, "https://example.com/")
	n = setField(t, st, "q", "x")
	if _, ok := st.tryImplicitSubmit(n); ok {
		t.Error("disabled first submit button must block implicit submission, not fall through to the second")
	}
}

func TestImplicitSubmitDisabledField(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/search"><input name="q" disabled><input type="submit" name="go" value="Go"></form>`, "https://example.com/")
	n := setField(t, st, "q", "x")
	if _, ok := st.tryImplicitSubmit(n); ok {
		t.Error("a disabled field must not submit implicitly")
	}
}

func TestControlWidgetsSubmitFlag(t *testing.T) {
	st := loadSubmitPage(t, `<form><input name="q"><textarea name="t"></textarea></form>`, "https://example.com/")
	for _, w := range st.widgets {
		want := w.ctrl.Kind != "textarea"
		if w.ed.Submit != want {
			t.Errorf("%s: Submit = %v, want %v", w.ctrl.Node.Attr["name"], w.ed.Submit, want)
		}
	}
}
