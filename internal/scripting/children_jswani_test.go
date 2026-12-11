//go:build asagao_js

package scripting

import "testing"

// Issue #587: ParentNode.children and friends were undefined, so GitHub's
// `template.content.cloneNode(true).children[0]` threw.
func TestParentNodeChildren587(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="d"><span id="s1">a</span>text<span id="s2">b</span><!--c--></div><div id="e"></div><template id="t"><li class="x">item</li></template>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b) { if (a !== b) bad.push(label + "=" + a + "!=" + b); }
var d = document.getElementById("d");
var s1 = document.getElementById("s1");
var s2 = document.getElementById("s2");
eq("children.length", d.children.length, 2);
eq("children[0]", d.children[0], s1);
eq("children[1]", d.children[1], s2);
eq("childElementCount", d.childElementCount, 2);
eq("firstElementChild", d.firstElementChild, s1);
eq("lastElementChild", d.lastElementChild, s2);
var e = document.getElementById("e");
eq("empty children", e.children.length, 0);
eq("empty count", e.childElementCount, 0);
eq("empty first", e.firstElementChild, null);
eq("empty last", e.lastElementChild, null);
var t = document.getElementById("t");
var li = t.content.cloneNode(true).children[0];
eq("template li", li && li.tagName, "LI");
eq("next of s1", s1.nextElementSibling, s2);
eq("prev of s2", s2.previousElementSibling, s1);
eq("prev of s1", s1.previousElementSibling, null);
eq("next of s2", s2.nextElementSibling, null);
eq("detached", document.createElement("i").nextElementSibling, null);
bad.join(",");
`, "children587")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
