//go:build browser

package viewer

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestResolveTargetName(t *testing.T) {
	cases := []struct {
		own     string
		present bool
		base    string
		want    string
	}{
		{"_blank", true, "_self", "_blank"},
		{"", true, "_blank", ""}, // explicit empty target blocks the base
		{"  named ", true, "", "named"},
		{"", false, "_blank", "_blank"},
		{"", false, "", ""},
	}
	for _, c := range cases {
		if got := resolveTargetName(c.own, c.present, c.base); got != c.want {
			t.Errorf("resolveTargetName(%q, %v, %q) = %q, want %q", c.own, c.present, c.base, got, c.want)
		}
	}
}

func TestTargetOpensNewTab(t *testing.T) {
	for _, target := range []string{"", "_self", "_SELF", "_parent", "_top", " _self "} {
		if targetOpensNewTab(target) {
			t.Errorf("targetOpensNewTab(%q) = true, want false", target)
		}
	}
	for _, target := range []string{"_blank", "_BLANK", "named", "_unknown"} {
		if !targetOpensNewTab(target) {
			t.Errorf("targetOpensNewTab(%q) = false, want true", target)
		}
	}
}

func TestLinkTargetNameWithBase(t *testing.T) {
	doc := parseDoc(t, `<html><head><base target="_blank"></head><body>
<a id="a1" href="/x">x</a>
<a id="a2" href="/y" target="_self">y</a>
<a id="a3" href="/z" target="">z</a>
</body></html>`)
	st := &browserState{}
	st.page.parsed = mustParsed(t, doc)
	if got := st.linkTargetName(byIDAttr(t, doc, "a1")); got != "_blank" {
		t.Errorf("a1 target = %q, want _blank (from base)", got)
	}
	if got := st.linkTargetName(byIDAttr(t, doc, "a2")); got != "_self" {
		t.Errorf("a2 target = %q, want _self", got)
	}
	if got := st.linkTargetName(byIDAttr(t, doc, "a3")); got != "" {
		t.Errorf("a3 target = %q, want empty (explicit empty blocks base)", got)
	}
}

func TestSubmitTargetName(t *testing.T) {
	doc := parseDoc(t, `<html><head><base target="_blank"></head><body>
<form id="f1" action="/s"><input id="b1" type="submit"></form>
<form id="f2" action="/s" target="_self"><input id="b2" type="submit"></form>
<form id="f3" action="/s"><input id="b3" type="submit" formtarget="named"></form>
</body></html>`)
	st := &browserState{}
	st.page.doc = mustGioDoc(t, doc)
	if got := st.submitTargetName(byIDAttr(t, doc, "b1")); got != "_blank" {
		t.Errorf("b1 target = %q, want _blank (from base)", got)
	}
	if got := st.submitTargetName(byIDAttr(t, doc, "b2")); got != "_self" {
		t.Errorf("b2 target = %q, want _self (form target)", got)
	}
	if got := st.submitTargetName(byIDAttr(t, doc, "b3")); got != "named" {
		t.Errorf("b3 target = %q, want named (formtarget)", got)
	}
}

// Issue #806: a submission whose target names an iframe of the same
// document (tag-manager beacon forms post into a hidden iframe) must be
// dropped, never navigated in the top page or opened as a tab. A name
// with no matching frame keeps the existing behaviour.
func TestSubmitDispositionInPageFrame(t *testing.T) {
	doc := parseDoc(t, `<html><body>
<iframe name="beacon" style="display:none"></iframe>
</body></html>`)
	st := &browserState{}
	st.page.parsed = mustParsed(t, doc)
	cases := []struct {
		target string
		want   submitDisp
	}{
		{"beacon", submitSkipFrame},
		{" beacon ", submitSkipFrame},
		{"missing", submitNewTab},
		{"_blank", submitNewTab},
		{"", submitSameTab},
		{"_self", submitSameTab},
		{"_top", submitSameTab},
	}
	for _, c := range cases {
		if got := st.submitDisposition(c.target); got != c.want {
			t.Errorf("submitDisposition(%q) = %v, want %v", c.target, got, c.want)
		}
	}
}

func mustParsed(t *testing.T, doc *dom.Document) *giobackend.Parsed {
	t.Helper()
	return &giobackend.Parsed{Doc: doc}
}

func mustGioDoc(t *testing.T, doc *dom.Document) *giobackend.Document {
	t.Helper()
	return &giobackend.Document{DOM: doc}
}

func byIDAttr(t *testing.T, doc *dom.Document, id string) *dom.Node {
	t.Helper()
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == id && found == nil {
			found = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	if found == nil {
		t.Fatalf("no element with id %q", id)
	}
	return found
}
