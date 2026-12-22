//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #866, stage 1: the namespace model — namespaceURI / prefix /
// localName on elements and attributes, the *NS factory and
// attribute methods, validate-and-extract errors, and
// DOMImplementation.createDocument with a namespace.
func TestWPT866Namespaces(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"><svg id="sv" viewBox="0 0 1 1"><a id="sa" xlink:href="#x"/></svg></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); if (!(e instanceof DOMException)) bad.push(label + ": not a DOMException"); } }
var XHTML = "http://www.w3.org/1999/xhtml", SVGNS = "http://www.w3.org/2000/svg", XLINK = "http://www.w3.org/1999/xlink";
// Parsed elements carry their namespaces.
var root = document.getElementById("root");
eq("html-ns", root.namespaceURI, XHTML);
eq("html-prefix", root.prefix, null);
eq("html-local", root.localName, "div");
var sv = document.getElementById("sv");
eq("svg-ns", sv.namespaceURI, SVGNS);
eq("svg-tag", sv.tagName, "svg");
var sa = document.getElementById("sa");
eq("xlink-attr", sa.getAttributeNS(XLINK, "href"), "#x");
eq("xlink-getAttribute", sa.getAttribute("xlink:href"), "#x");
var xa = sa.getAttributeNodeNS(XLINK, "href");
if (xa === null) bad.push("xlink-attrnode-null");
else {
  eq("xlink-attr-name", xa.name, "xlink:href");
  eq("xlink-attr-local", xa.localName, "href");
  eq("xlink-attr-prefix", xa.prefix, "xlink");
  eq("xlink-attr-ns", xa.namespaceURI, XLINK);
  eq("xlink-attr-owner", xa.ownerElement, sa);
}
// createElementNS: values, no case folding of the qualified name.
var e1 = document.createElementNS("test", "te:ST");
eq("cens-ns", e1.namespaceURI, "test");
eq("cens-prefix", e1.prefix, "te");
eq("cens-local", e1.localName, "ST");
eq("cens-tag", e1.tagName, "te:ST");
var e2 = document.createElementNS(XHTML, "I");
eq("cens-xhtml-tag", e2.tagName, "I");
eq("cens-xhtml-local", e2.localName, "I");
var e3 = document.createElementNS(null, "div");
eq("cens-null-ns", e3.namespaceURI, null);
eq("cens-null-tag", e3.tagName, "div");
// createElementNS validation.
throws("cens-invalid", "InvalidCharacterError", function(){ document.createElementNS(null, "1foo"); });
throws("cens-xmlns-mismatch", "NamespaceError", function(){ document.createElementNS("http://example.com/", "xmlns:foo"); });
throws("cens-xml-mismatch", "NamespaceError", function(){ document.createElementNS("http://example.com/", "xml:foo"); });
throws("cens-prefix-nonnull", "NamespaceError", function(){ document.createElementNS(null, "p:foo"); });
// createElement validation + ASCII-only lowering.
throws("ce-invalid", "InvalidCharacterError", function(){ document.createElement("1foo"); });
var e4 = document.createElement("aÇ");
eq("ce-nonascii-local", e4.localName, "aÇ");
// *NS attribute methods.
var el = document.createElement("div");
el.setAttributeNS("http://example.com/ns", "ex:attr", "v1");
eq("setns-get", el.getAttributeNS("http://example.com/ns", "attr"), "v1");
eq("setns-getq", el.getAttribute("ex:attr"), "v1");
eq("setns-has", el.hasAttributeNS("http://example.com/ns", "attr"), true);
var an = el.getAttributeNodeNS("http://example.com/ns", "attr");
eq("setns-attr-local", an.localName, "attr");
eq("setns-attr-prefix", an.prefix, "ex");
// Same namespace + local name under another prefix replaces.
el.setAttributeNS("http://example.com/ns", "other:attr", "v2");
eq("setns-replace", el.getAttributeNS("http://example.com/ns", "attr"), "v2");
eq("setns-replace-count", el.attributes.length, 1);
el.removeAttributeNS("http://example.com/ns", "attr");
eq("setns-removed", el.getAttributeNS("http://example.com/ns", "attr"), null);
// createAttribute / createAttributeNS + setAttributeNode(NS).
var at = document.createAttribute("DATA-X");
eq("cattr-name", at.name, "data-x");
at.value = "hello";
eq("cattr-value", at.value, "hello");
eq("cattr-owner", at.ownerElement, null);
var old = el.setAttributeNode(at);
eq("setnode-old", old, null);
eq("setnode-owner", at.ownerElement, el);
eq("setnode-get", el.getAttribute("data-x"), "hello");
var at2 = document.createAttributeNS("http://example.com/ns", "ex:flag");
at2.value = "on";
el.setAttributeNodeNS(at2);
eq("setnodens-get", el.getAttributeNS("http://example.com/ns", "flag"), "on");
var removed = el.removeAttributeNode(at2);
eq("removenode-same", removed, at2);
eq("removenode-owner", at2.ownerElement, null);
throws("setnode-inuse", "InUseAttributeError", function(){
  var other = document.createElement("span");
  other.setAttributeNode(at);
});
// getElementsByTagName(NS) case rules.
var host = document.createElement("div");
var st = document.createElementNS("test", "ST");
host.appendChild(st);
document.body.appendChild(host);
eq("bytag-exact", host.getElementsByTagName("ST").length, 1);
eq("bytag-nocase", host.getElementsByTagName("st").length, 0);
eq("bytagns", document.getElementsByTagNameNS("test", "ST").length, 1);
eq("bytagns-star", document.getElementsByTagNameNS("*", "ST").length, 1);
eq("bytagns-miss", document.getElementsByTagNameNS("test", "st").length, 0);
host.remove();
// lookupNamespaceURI / lookupPrefix / isDefaultNamespace.
var outer = document.createElementNS("http://example.com/o", "o:outer");
outer.setAttributeNS("http://www.w3.org/2000/xmlns/", "xmlns:ex", "http://example.com/ex");
var inner = document.createElement("span");
outer.appendChild(inner);
eq("lookup", inner.lookupNamespaceURI("ex"), "http://example.com/ex");
eq("lookup-xml", inner.lookupNamespaceURI("xml"), "http://www.w3.org/XML/1998/namespace");
eq("lookup-missing", inner.lookupNamespaceURI("nope"), null);
eq("lookupprefix", inner.lookupPrefix("http://example.com/ex"), "ex");
eq("isdefault-false", inner.isDefaultNamespace("http://example.com/ex"), false);
eq("isdefault-html", document.documentElement.isDefaultNamespace(XHTML), true);
// Loose createElement names, lookups on non-element nodes and Attr
// objects, isDefaultNamespace's nearest-element rule, and the
// interface of a prefixed createElementNS element.
eq("ce-loose-lt", document.createElement("f<oo").localName, "f<oo");
eq("ce-loose-colons", document.createElement("f:o:o").localName, "f:o:o");
eq("ce-loose-brace", document.createElement("foo}").tagName, "FOO}");
throws("ce-invalid-space", "InvalidCharacterError", function(){ document.createElement("fo o"); });
var fooEl = document.createElementNS("fooNamespace", "prefix:elem");
fooEl.setAttributeNS("http://www.w3.org/2000/xmlns/", "xmlns", "bazURI");
fooEl.setAttributeNS("http://www.w3.org/2000/xmlns/", "xmlns:bar", "barURI");
var cmt = document.createComment("c");
fooEl.appendChild(cmt);
eq("cmt-lookup", cmt.lookupNamespaceURI("bar"), "barURI");
eq("cmt-lookup-default", cmt.lookupNamespaceURI(null), "bazURI");
eq("cmt-isdefault", cmt.isDefaultNamespace("bazURI"), true);
var childEl = document.createElementNS("childNamespace", "childElem");
fooEl.appendChild(childEl);
eq("child-isdefault-own", childEl.isDefaultNamespace("childNamespace"), true);
eq("child-isdefault-notbaz", childEl.isDefaultNamespace("bazURI"), false);
eq("child-lookup-default", childEl.lookupNamespaceURI(null), "childNamespace");
var dattr = document.createAttribute("foo");
eq("attr-detached-lookup", dattr.lookupNamespaceURI("xml"), null);
eq("attr-detached-isdefault", dattr.isDefaultNamespace("x"), false);
document.body.setAttributeNode(dattr);
eq("attr-connected-lookup", dattr.lookupNamespaceURI("xml"), "http://www.w3.org/XML/1998/namespace");
var pdiv = document.createElementNS(XHTML, "foo:div");
eq("cens-prefixed-div", pdiv instanceof HTMLDivElement, true);
eq("cens-prefixed-local", pdiv.localName, "div");
// createDocument with a namespace.
var impl = document.implementation;
var xdoc = impl.createDocument(SVGNS, "svg:root", null);
eq("cd-proto", Object.getPrototypeOf(xdoc), XMLDocument.prototype);
eq("cd-contentType", xdoc.contentType, "image/svg+xml");
var de = xdoc.documentElement;
eq("cd-root-ns", de.namespaceURI, SVGNS);
eq("cd-root-prefix", de.prefix, "svg");
eq("cd-root-local", de.localName, "root");
eq("cd-root-tag", de.tagName, "svg:root");
eq("cd-root-owner", de.ownerDocument, xdoc);
eq("cd-createElement-case", xdoc.createElement("DIV").localName, "DIV");
var empty = impl.createDocument(null, "", null);
eq("cd-empty-root", empty.documentElement, null);
eq("cd-empty-type", empty.contentType, "application/xml");
throws("cd-invalid", "InvalidCharacterError", function(){ impl.createDocument(null, "1foo", null); });
var typeErr = "";
try { impl.createDocument(); } catch (e) { typeErr = e.name; }
eq("cd-missing-args", typeErr, "TypeError");
// Doctype association: since stage 6 a doctype passed to
// createDocument is moved, not rejected (the current spec has no
// WrongDocumentError here); the second document takes it over.
var dt = impl.createDocumentType("html", "", "");
var cdFirst = impl.createDocument(null, "html", dt);
var cdSecond = null;
try { cdSecond = impl.createDocument(null, "html", dt); } catch (e) { bad.push("cd-doctype-reuse: threw " + e.name); }
if (cdSecond !== null) {
  eq("cd-doctype-moved", cdSecond.doctype, dt);
  eq("cd-doctype-moved-owner", dt.ownerDocument, cdSecond);
  eq("cd-doctype-first-lost", cdFirst.doctype, null);
}
bad.join("\n");
`, "wpt866")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("namespace failures:\n%s", got)
	}
}
