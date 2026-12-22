//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #831: Element.getAttributeNames() returns the element's
// attribute names as a snapshot array. Issue #866 stage 3 changed
// the order from name order to the attribute list (insertion)
// order, matching the live NamedNodeMap. It is exposed on element
// nodes only, like attributes.
func TestGetAttributeNames831(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a" title="t" class="x" data-z="1">hi</div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
var el = document.getElementById("a");
if (typeof el.getAttributeNames !== "function") bad.push("not-a-function");
// Names come back in attribute list order, like the live
// NamedNodeMap.
var names = el.getAttributeNames();
if (!Array.isArray(names)) bad.push("not-array");
if (names.join(",") !== "id,title,class,data-z") bad.push("order:" + names.join(","));
var attrNames = [];
for (var i = 0; i < el.attributes.length; i++) attrNames.push(el.attributes[i].name);
if (names.join(",") !== attrNames.join(",")) bad.push("attributes-mismatch:" + attrNames.join(","));
// An element without attributes returns an empty array.
var empty = document.createElement("span");
var en = empty.getAttributeNames();
if (!Array.isArray(en) || en.length !== 0) bad.push("empty:" + JSON.stringify(en));
// The result is a snapshot: later mutations do not change a
// previously returned array, but a fresh call reflects them.
el.setAttribute("alt", "y");
if (names.join(",") !== "id,title,class,data-z") bad.push("snapshot-mutated:" + names.join(","));
if (el.getAttributeNames().join(",") !== "id,title,class,data-z,alt") bad.push("after-set:" + el.getAttributeNames().join(","));
el.removeAttribute("title");
if (el.getAttributeNames().join(",") !== "id,class,data-z,alt") bad.push("after-remove:" + el.getAttributeNames().join(","));
// Non-element nodes are not elements: no getAttributeNames. The
// comment / fragment / doctype wrappers carry sentinel tags, and a
// doctype even keeps publicId / systemId in its attribute map, so
// they must not leak through the element branch.
if (typeof document.createTextNode("x").getAttributeNames !== "undefined") bad.push("text-node-exposed");
if (typeof document.createComment("c").getAttributeNames !== "undefined") bad.push("comment-exposed");
if (typeof document.createDocumentFragment().getAttributeNames !== "undefined") bad.push("fragment-exposed");
if (typeof document.implementation.createDocumentType("html", "pub", "sys").getAttributeNames !== "undefined") bad.push("doctype-exposed");
bad.join(",");
`, "getAttributeNames831")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("no value")
	}
	if got != "" {
		t.Errorf("getAttributeNames mismatches: %s", got)
	}
}
