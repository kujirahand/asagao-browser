package browser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func labelTab(t *testing.T, body string) *Tab {
	t.Helper()
	page := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(page, []byte("<!DOCTYPE html><html><body>"+body+"</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	tab := NewTab(nil)
	t.Cleanup(tab.Close)
	if err := tab.Get(page); err != nil {
		t.Fatal(err)
	}
	return tab
}

func byID(t *testing.T, tab *Tab, id string) *dom.Node {
	t.Helper()
	n := findNode(tab.Doc().Body, func(n *dom.Node) bool { return n.Attr["id"] == id })
	if n == nil {
		t.Fatalf("no element #%s", id)
	}
	return n
}

func isChecked(n *dom.Node) bool {
	if n.FormChecked != nil {
		return *n.FormChecked
	}
	_, ok := n.Attr["checked"]
	return ok
}

func activate(t *testing.T, tab *Tab, n *dom.Node) {
	t.Helper()
	nav, err := tab.Activate(n)
	if err != nil {
		t.Fatal(err)
	}
	if nav {
		t.Fatal("label activation must not navigate")
	}
}

func TestActivateLabelTogglesCheckbox(t *testing.T) {
	tab := labelTab(t, `<label id=l><input type=checkbox id=c></label>`)
	c := byID(t, tab, "c")
	activate(t, tab, byID(t, tab, "l"))
	if !isChecked(c) {
		t.Fatal("not checked after first click")
	}
	activate(t, tab, byID(t, tab, "l"))
	if isChecked(c) {
		t.Fatal("still checked after second click")
	}
}

func TestActivateLabelChildNodeToggles(t *testing.T) {
	tab := labelTab(t, `<label><input type=checkbox id=c><img id=i src="x.png" width=10 height=10></label>`)
	activate(t, tab, byID(t, tab, "i"))
	if !isChecked(byID(t, tab, "c")) {
		t.Fatal("clicking the img did not check the box")
	}
}

func TestActivateLabelFor(t *testing.T) {
	tab := labelTab(t, `<label id=l for=c>x</label><input type=checkbox id=c>`)
	activate(t, tab, byID(t, tab, "l"))
	if !isChecked(byID(t, tab, "c")) {
		t.Fatal("label[for] did not check the box")
	}
}

func TestActivateCheckboxItselfNoExtraToggle(t *testing.T) {
	tab := labelTab(t, `<label><input type=checkbox id=c></label>`)
	c := byID(t, tab, "c")
	// Activate on the control must not toggle: the driver's Click does
	// the pre-activation toggle itself.
	activate(t, tab, c)
	if isChecked(c) {
		t.Fatal("Activate on the checkbox toggled it")
	}
}

func TestActivateLabelRadioExclusive(t *testing.T) {
	tab := labelTab(t, `<label id=la><input type=radio name=g id=a></label><label id=lb><input type=radio name=g id=b></label>`)
	a, b := byID(t, tab, "a"), byID(t, tab, "b")
	activate(t, tab, byID(t, tab, "la"))
	if !isChecked(a) || isChecked(b) {
		t.Fatalf("after la: a=%v b=%v", isChecked(a), isChecked(b))
	}
	activate(t, tab, byID(t, tab, "lb"))
	if isChecked(a) || !isChecked(b) {
		t.Fatalf("after lb: a=%v b=%v", isChecked(a), isChecked(b))
	}
	activate(t, tab, byID(t, tab, "lb"))
	if !isChecked(b) {
		t.Fatal("radio must stay checked on repeat click")
	}
}
