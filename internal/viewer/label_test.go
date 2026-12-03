//go:build browser

package viewer

import (
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func parseBody(t *testing.T, src string) *dom.Node {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader("<html><body>" + src + "</body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	return doc.Body
}

func findByID(n *dom.Node, id string) *dom.Node {
	if !n.IsText() && n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if f := findByID(c, id); f != nil {
			return f
		}
	}
	return nil
}

func TestLabelTarget(t *testing.T) {
	body := parseBody(t, `
		<label id="l1" for="a">A</label><input id="a" type="checkbox">
		<label id="l2">B <span><input id="b" type="text"></span></label>
		<label id="l3" for="p">C</label><p id="p">not labelable</p>
		<label id="l4" for="missing">D</label>
		<label id="l5">E</label>
		<label id="l6" for="h">F</label><input id="h" type="hidden">
		<label id="l7" for="">G <input id="g" type="checkbox"></label>`)
	tests := []struct {
		label, want string // want "" means nil
	}{
		{"l1", "a"},
		{"l2", "b"},
		{"l3", ""},
		{"l4", ""},
		{"l5", ""},
		{"l6", ""},
		// A present-but-empty for never falls back to the wrapped
		// control (the spec ties the label to the for value alone).
		{"l7", ""},
	}
	for _, tc := range tests {
		got := labelTarget(body, findByID(body, tc.label))
		switch {
		case tc.want == "" && got != nil:
			t.Errorf("%s: target = %s, want nil", tc.label, got.Attr["id"])
		case tc.want != "" && (got == nil || got.Attr["id"] != tc.want):
			t.Errorf("%s: target = %v, want %s", tc.label, got, tc.want)
		}
	}
}

func TestToggleDetailsOpen(t *testing.T) {
	body := parseBody(t, `<details id="d"><summary id="s">S</summary>body</details><div id="x"></div>`)
	sum, details := findByID(body, "s"), findByID(body, "d")
	if d, open := toggleDetailsOpen(sum); d != details || !open {
		t.Fatalf("first toggle = %v, %v", d, open)
	}
	if _, ok := details.Attr["open"]; !ok {
		t.Error("open attribute not set")
	}
	if d, open := toggleDetailsOpen(sum); d != details || open {
		t.Fatalf("second toggle = %v, %v", d, open)
	}
	if _, ok := details.Attr["open"]; ok {
		t.Error("open attribute not removed")
	}
	if d, _ := toggleDetailsOpen(findByID(body, "x")); d != nil {
		t.Error("toggle on a non-summary child of a non-details returned a details")
	}
}

// A label click on a checkbox toggles it through activateLabeled, and
// on a submit control it produces the form's request.
func TestActivateLabeled(t *testing.T) {
	st := loadSubmitPage(t, `<label for="a">A</label><input id="a" type="checkbox" name="a" value="1">`, "https://example.com/form")
	body := st.page.doc.DOM.Body
	label := findNode(body, func(n *dom.Node) bool { return n.Tag == "label" })
	target := labelTarget(body, label)
	if target == nil {
		t.Fatal("no label target")
	}
	if _, ok := st.activateLabeled(layout.Context{}, target); ok {
		t.Error("checkbox activation returned a request")
	}
	if !st.checks.Checked(target) {
		t.Error("checkbox not checked after label activation")
	}

	st2 := loadSubmitPage(t, `<form action="/go"><label for="s">Send</label><input id="s" type="submit" name="s" value="1"></form>`, "https://example.com/form")
	body2 := st2.page.doc.DOM.Body
	label2 := findNode(body2, func(n *dom.Node) bool { return n.Tag == "label" })
	target2 := labelTarget(body2, label2)
	if target2 == nil {
		t.Fatal("no submit label target")
	}
	req, ok := st2.activateLabeled(layout.Context{}, target2)
	if !ok || !strings.Contains(req.URL, "/go") {
		t.Errorf("submit via label = %v, %q", ok, req.URL)
	}
}

// activatedInside sees marks on descendants, not on siblings or
// ancestors, which is what keeps a summary from toggling when a label
// or control inside it was the real click target.
func TestActivatedInside(t *testing.T) {
	body := parseBody(t, `<details><summary id="s">S <label id="l">L <input id="c" type="checkbox"></label></summary><p id="p">body</p></details>`)
	st := &browserState{}
	sum := findByID(body, "s")
	if st.activatedInside(sum) {
		t.Fatal("nothing marked yet")
	}
	st.markActivated(findByID(body, "c"))
	if !st.activatedInside(sum) {
		t.Error("mark on a descendant of the summary not seen")
	}
	if st.activatedInside(findByID(body, "p")) {
		t.Error("mark seen inside an unrelated subtree")
	}
	if st.activatedInside(findByID(body, "c")) != true {
		t.Error("the marked node itself counts as inside")
	}
}
