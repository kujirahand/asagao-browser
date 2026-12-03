//go:build browser

package viewer

import (
	"strings"
	"testing"

	"github.com/kujirahand/html2pdf-go/internal/dom"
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
		<label id="l6" for="h">F</label><input id="h" type="hidden">`)
	tests := []struct {
		label, want string // want "" means nil
	}{
		{"l1", "a"},
		{"l2", "b"},
		{"l3", ""},
		{"l4", ""},
		{"l5", ""},
		{"l6", ""},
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
