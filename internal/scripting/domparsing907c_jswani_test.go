//go:build asagao_js

package scripting

import "testing"

// Issue #907 (WPT svg-template): a template element in the SVG
// namespace is an ordinary element — no content property, and its
// children are its own.
func TestSVGTemplateIsOrdinaryElement(t *testing.T) {
	got := runJS(t, `
var p = new DOMParser();
var doc = p.parseFromString("<!DOCTYPE html><svg><template>text</template></svg>", "text/html");
var t1 = doc.querySelector("template");
console.log("parsed:", t1.textContent, t1.namespaceURI, "content" in t1);
var doc2 = document.implementation.createHTMLDocument();
doc2.body.innerHTML = "<svg><template></template></svg>";
var t2 = doc2.querySelector("template");
t2.innerHTML = "text";
console.log("fragment:", t2.textContent, t2.namespaceURI, "content" in t2);
var t3 = document.createElement("template");
t3.innerHTML = "<p>html</p>";
console.log("html template:", t3.content !== undefined, t3.content.firstChild.tagName);
`)
	want := "log: parsed: text http://www.w3.org/2000/svg false|log: fragment: text http://www.w3.org/2000/svg false|log: html template: true P"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
