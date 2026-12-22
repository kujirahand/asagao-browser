//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #866, stage 3: the Attr node model — attributes are unique
// by (namespace, local name) and keep insertion order, the
// NamedNodeMap is a persistent live object with the WebIDL named
// property behaviour, and Attr objects are real Nodes (cloneNode,
// isEqualNode, ownerDocument, instanceof Attr).
func TestWPT866AttrModel(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function show(v){ if (v === undefined) return "undefined"; if (v === null) return "null"; if (typeof v === "object") return Object.prototype.toString.call(v); return String(v); }
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + show(a) + " want " + show(b)); }
function ok(label, c){ if (!c) bad.push(label + ": not ok"); }

// --- (namespace, local name) identity, first-by-name semantics ---
var el = document.createElement("baz");
el.setAttributeNS("ab", "attr", "fail");
el.setAttributeNS("kl", "attr", "pass");
eq("dup-length", el.attributes.length, 2);
eq("dup-get", el.getAttribute("attr"), "fail");
eq("dup-getNS-ab", el.getAttributeNS("ab", "attr"), "fail");
eq("dup-getNS-kl", el.getAttributeNS("kl", "attr"), "pass");
el.setAttribute("attr", "pass");
eq("dup-set-first", el.getAttributeNS("ab", "attr"), "pass");
eq("dup-names", el.getAttributeNames().join(","), "attr,attr");
el.toggleAttribute("attr");
eq("dup-toggle-first", el.attributes.length, 1);
eq("dup-toggle-left", el.getAttributeNS("kl", "attr"), "pass");

// Setting via another prefix replaces in place and keeps the prefix.
var e2 = document.createElement("baz");
e2.setAttributeNS("a", "foo:bar", "X");
e2.setAttributeNS("a", "quux:bar", "Y");
eq("prefix-length", e2.attributes.length, 1);
eq("prefix-kept", e2.attributes[0].prefix, "foo");
eq("prefix-value", e2.attributes[0].value, "Y");

// Insertion order, not name order.
var e3 = document.createElement("div");
e3.setAttribute("foo", "1");
e3.setAttribute("bar", "2");
eq("order-0", e3.attributes[0].name, "foo");
eq("order-1", e3.attributes[1].name, "bar");
eq("order-names", e3.getAttributeNames().join(","), "foo,bar");
e3.setAttribute("foo", "3");
eq("order-stable", e3.getAttributeNames().join(","), "foo,bar");

// setAttribute("pre:fix") keeps the whole name as the local name.
var e4 = document.createElement("div");
e4.setAttribute("pre:fix", "v1");
eq("colon-local", e4.attributes[0].localName, "pre:fix");
eq("colon-ns", e4.attributes[0].namespaceURI, null);

// A namespaced attribute does not leak into the plain-name slot.
var e5 = document.createElement("div");
e5.setAttribute("style", "color: green");
e5.setAttributeNS("foo", "style", "color: red");
eq("ns-style-plain", e5.getAttribute("style"), "color: green");
eq("ns-style-ns", e5.getAttributeNS("foo", "style"), "color: red");

// A non-HTML element does not lowercase attribute names in the
// non-namespace methods.
var fe = document.createElementNS("http://www.example.com", "foo");
fe.setAttribute("A", "test");
eq("foreign-case-get", fe.getAttribute("A"), "test");
ok("foreign-case-ns", fe.hasAttributeNS("", "A"));
eq("foreign-case-lower-miss", fe.getAttribute("a"), null);

// --- NamedNodeMap: persistent, live, WebIDL named properties ---
var m = document.createElement("div");
var map = m.attributes;
eq("nnm-identity", m.attributes, map);
eq("nnm-empty", map.length, 0);
var a1 = document.createAttribute("attr1");
map.setNamedItem(a1);
eq("nnm-live-length", map.length, 1);
eq("nnm-named", map.attr1, a1);
eq("nnm-item", map.item(0), a1);
var rm = map.removeNamedItem("attr1");
eq("nnm-remove", rm, a1);
eq("nnm-after-remove", map.length, 0);
eq("nnm-gone", map.attr1, undefined);

// Method names and length are not shadowed by attributes.
var m2 = document.createElement("div");
m2.setAttributeNS("foo", "item", "x");
m2.setAttributeNS("foo", "toString", "x");
m2.setAttributeNS("foo", "length", "x");
eq("nnm-item-type", typeof map2Item(m2), "function");
function map2Item(e){ return e.attributes.item; }
eq("nnm-tostring-type", typeof m2.attributes.toString, "function");
eq("nnm-length-intact", m2.attributes.length, 3);

// Own property names: indices enumerable, names not, no "length".
var m3 = document.createElement("div");
m3.setAttribute("a", "");
m3.setAttribute("b", "");
eq("own-names", Object.getOwnPropertyNames(m3.attributes).join(","), "0,1,a,b");
var en = [];
for (var p in m3.attributes) { if (m3.attributes.hasOwnProperty(p)) en.push(p); }
eq("own-enumerable", en.join(","), "0,1");
ok("own-attr-instance", m3.attributes.a instanceof Attr);

// --- Attr as a Node ---
var host = document.createElement("div");
host.setAttribute("foo", "bar");
var at = host.getAttributeNode("foo");
ok("attr-instanceof-attr", at instanceof Attr);
ok("attr-instanceof-node", at instanceof Node);
eq("attr-nodetype", at.nodeType, 2);
eq("attr-parent", at.parentNode, null);
eq("attr-children", at.childNodes.length, 0);
eq("attr-firstchild", at.firstChild, null);
eq("attr-owner", at.ownerElement, host);
eq("attr-ownerdoc", at.ownerDocument, document);
var cl = at.cloneNode();
ok("attr-clone-detached", cl !== at && cl.ownerElement === null);
eq("attr-clone-value", cl.value, "bar");
eq("attr-clone-name", cl.name, "foo");
ok("attr-equal", at.isEqualNode(host.getAttributeNode("foo")));
var h2 = document.createElement("div");
h2.setAttributeNS("ns", "p:foo", "bar");
var h3 = document.createElement("div");
h3.setAttributeNS("ns", "q:foo", "bar");
ok("attr-equal-prefix-free", h2.getAttributeNodeNS("ns", "foo").isEqualNode(h3.getAttributeNodeNS("ns", "foo")));
host.removeAttribute("foo");
eq("attr-detached-owner", at.ownerElement, null);
eq("attr-detached-value", at.value, "bar");

// Element isEqualNode compares attributes by namespace/local/value.
var i1 = document.createElement("element");
i1.setAttributeNS("namespace", "prefix:localName", "value");
var i2 = document.createElement("element");
i2.setAttributeNS("namespace", "prefix2:localName", "value");
ok("isequal-attr-prefix", i1.isEqualNode(i2));

// Attribute errors are DOMExceptions with the legacy code.
var code = -1, isExc = false;
try { document.createElement("div").setAttribute("", "x"); } catch (e) { code = e.code; isExc = e instanceof DOMException; }
eq("exc-code", code, 5);
ok("exc-instance", isExc);

// setAttributeNode replacement keeps the replaced attribute's
// position in the list.
var so = document.createElement("div");
so.setAttribute("a", "1");
so.setAttribute("c", "2");
var repl = document.createAttribute("a");
repl.value = "9";
var oldA = so.setAttributeNode(repl);
eq("replace-order", so.getAttributeNames().join(","), "a,c");
eq("replace-value", so.getAttribute("a"), "9");
eq("replace-old", oldA && oldA.value, "1");
ok("replace-old-detached", !!oldA && oldA.ownerElement === null);

// Document.isEqualNode compares the child lists pairwise.
var dEmpty1 = document.implementation.createDocument("", "");
var dEmpty2 = document.implementation.createDocument("", "");
ok("doc-equal-empty", dEmpty1.isEqualNode(dEmpty2));
var dHtml = document.implementation.createDocument(
  "http://www.w3.org/1999/xhtml", "html",
  document.implementation.createDocumentType("html", "", ""));
dHtml.documentElement.appendChild(dHtml.createElement("head"));
dHtml.documentElement.appendChild(dHtml.createElement("body"));
ok("doc-equal-html", dHtml.isEqualNode(document.implementation.createHTMLDocument()));
ok("doc-equal-null", !dHtml.isEqualNode(null));

// el.style assignment forwards to cssText ([PutForwards]).
var se = document.createElement("foo");
se.style = "color: red; background-color: green";
eq("style-putforwards", se.hasAttribute("style"), true);
eq("style-toggle", se.toggleAttribute("style"), false);

// importNode accepts an Attr.
var imp = document.implementation.createDocument(null, "", null);
var src = document.createElement("div");
src.setAttributeNS("ns", "p:a", "v");
var imported = imp.importNode(src.getAttributeNodeNS("ns", "a"), false);
eq("import-attr-name", imported.name, "p:a");
eq("import-attr-ns", imported.namespaceURI, "ns");
eq("import-attr-value", imported.value, "v");
eq("import-attr-owner", imported.ownerElement, null);

// Documents have isEqualNode (children compared deeply).
var d1 = document.implementation.createDocument("", "");
var d2 = document.implementation.createDocument("", "");
ok("doc-isequal", d1.isEqualNode(d2));
d1.appendChild(document.createComment("data"));
ok("doc-isequal-deep", !d1.isEqualNode(d2));
d2.appendChild(document.createComment("data"));
ok("doc-isequal-deep2", d1.isEqualNode(d2));

bad.join("\n");
`, "wpt866attr")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("attr model failures:\n%s", got)
	}
}
