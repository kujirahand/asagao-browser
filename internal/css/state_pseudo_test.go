package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// TestStatePseudoClassesWithEnv checks that dynamic pseudo-classes such as
// :target and :focus ask MatchEnv.State, so querySelector(":target") works
// instead of throwing.
func TestStatePseudoClassesWithEnv(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="wrap"><p id="sec">x</p><input id="in"></div><p id="other">y</p>`))
	if err != nil {
		t.Fatal(err)
	}
	byID := func(id string) *dom.Node {
		var found *dom.Node
		var walk func(*dom.Node)
		walk = func(n *dom.Node) {
			if found == nil && n.Attr["id"] == id {
				found = n
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return found
	}
	target, focused := byID("sec"), byID("in")
	env := &MatchEnv{State: func(name string, n *dom.Node) bool {
		switch name {
		case "target":
			return n == target
		case "focus":
			return n == focused
		case "focus-within":
			for a := focused; a != nil; a = a.Parent {
				if a == n {
					return true
				}
			}
		}
		return false
	}}
	tests := []struct {
		sel  string
		node string
		want bool
	}{
		{":target", "sec", true},
		{":target", "other", false},
		{"p:target", "sec", true},
		{"div :target", "sec", true},
		{"input:focus", "in", true},
		{"input:not(:focus)", "in", false},
		{"p:not(:focus)", "other", true},
		{"div:focus-within", "wrap", true},
		{"p:hover", "sec", false},
		{":is(:target, :focus)", "in", true},
	}
	for _, tt := range tests {
		m, ok := CompileSelectorEnv(tt.sel, env)
		if !ok {
			t.Errorf("CompileSelectorEnv(%q) failed", tt.sel)
			continue
		}
		if got := m.Matches(byID(tt.node)); got != tt.want {
			t.Errorf("%s on #%s = %v, want %v", tt.sel, tt.node, got, tt.want)
		}
	}
}

func TestAnyLinkPseudoClass(t *testing.T) {
	html := `<p><a href="/x">1</a><a name="n">2</a></p>`
	if got := matchingTexts(t, html, "a:any-link", "a"); !sameStrings(got, []string{"1"}) {
		t.Errorf("a:any-link = %v, want [1]", got)
	}
	if got := matchingTexts(t, html, "a:link", "a"); !sameStrings(got, []string{"1"}) {
		t.Errorf("a:link = %v, want [1]", got)
	}
}
