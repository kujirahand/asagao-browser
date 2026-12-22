//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #866, final phase: the live HTMLCollection proxy, the
// small DOM fixes, the CSS selector additions, window named
// access, form association and the shadow / template behaviours
// the WPT dom/nodes remainder needed. Each test drives a page
// script that records mismatches and returns them; an empty
// result (just "OK") is a pass.

func eval866(t *testing.T, html, src string) string {
	t.Helper()
	log, _ := collectLog()
	doc := parseDoc(t, html)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b) { if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function ok(label, a) { if (!a) bad.push(label + ": got " + a); }
` + src + `
bad.join("\n") || "OK";
`, "wpt866-final-test")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if !has {
		t.Fatal("eval: no value")
	}
	return got
}

func check866(t *testing.T, html, src string) {
	t.Helper()
	if got := eval866(t, html, src); got != "OK" {
		t.Errorf("mismatches:\n%s", strings.TrimSpace(got))
	}
}

func TestLiveHTMLCollection866(t *testing.T) {
	check866(t, `<!doctype html><div id="c"><span id="s1" name="n1"></span><span></span></div>`, `
var c = document.getElementById("c");
var l = c.getElementsByTagName("span");
eq("len0", l.length, 2);
var s3 = document.createElement("span");
c.appendChild(s3);
eq("live-len", l.length, 3);
eq("live-idx", l[2], s3);
s3.remove();
eq("live-shrink", l.length, 2);
// Indexed assignment is refused: sloppy mode ignores it, strict
// mode throws a TypeError, for in-range and out-of-range alike.
l[0] = "foopy";
eq("assign-kept", l[0].id, "s1");
l[9] = "foopy";
eq("assign-oob", l.length, 2);
var strictResult = (function() {
  "use strict";
  try { l[0] = "foopy"; return "no-throw"; } catch (e) { return e.name; }
})();
eq("assign-strict", strictResult, "TypeError");
// Own property names are the indices and the supported names
// only: no length / item / namedItem leakage.
eq("own-names", Object.getOwnPropertyNames(l).join(","), "0,1,s1,n1");
// Descriptors: indices enumerable, named properties not.
eq("desc-idx-enum", Object.getOwnPropertyDescriptor(l, "0").enumerable, true);
eq("desc-named-enum", Object.getOwnPropertyDescriptor(l, "s1").enumerable, false);
eq("desc-idx-writable", Object.getOwnPropertyDescriptor(l, "0").writable, false);
// Named access: id wins over name, both reach the elements.
eq("named-id", l.namedItem("s1"), l[0]);
eq("named-name", l.namedItem("n1"), l[0]);
eq("named-prop", l.s1, l[0]);
// item() converts its argument like a WebIDL unsigned long.
eq("item-string", l.item("foo"), l[0]);
eq("item-nan", l.item(NaN), l[0]);
eq("item-oob", l.item(99), null);
// An expando shadows the prototype method when no element
// carries the name.
l.item = 42;
eq("expando", l.item, 42);
`)
}

func TestCollectionNamedNSRestriction866(t *testing.T) {
	check866(t, `<!doctype html><div id="c"></div>`, `
var c = document.getElementById("c");
var pre = document.createElementNS("", "pre");
pre.setAttribute("name", "w");
pre.setAttribute("id", "z");
c.appendChild(pre);
var l = c.getElementsByTagName("pre");
eq("one", l.length, 1);
// A name attribute is only exposed for HTML-namespace elements;
// an id is exposed in any namespace.
eq("name-ns", l.namedItem("w"), null);
eq("name-ns-prop", l.w, undefined);
eq("id-ns", l.namedItem("z"), pre);
eq("id-ns-prop", l.z, pre);
`)
}

func TestSmallDOMFixes866(t *testing.T) {
	check866(t, `<!doctype html><div id="c"></div>`, `
// createCDATASection throws on an HTML document, works on an
// XML one.
var errName = "";
try { document.createCDATASection("x"); } catch (e) { errName = e.name; }
eq("cdata-html", errName, "NotSupportedError");
var xd = new Document();
eq("cdata-xml", xd.createCDATASection("x").nodeType, 4);
// A plain new Document() is not an XMLDocument instance.
eq("doc-not-xml", xd instanceof XMLDocument, false);
eq("doc-is-doc", xd instanceof Document, true);
// insertBefore of a Document into a document with a null
// reference must throw, not silently pass.
var err2 = "";
try { document.insertBefore(xd, null); } catch (e) { err2 = e.name; }
eq("insert-doc", err2, "HierarchyRequestError");
// Attr answers isSameNode.
var el = document.createElement("div");
el.setAttribute("a", "1");
var at = el.getAttributeNode("a");
eq("attr-same", at.isSameNode(at), true);
eq("attr-same-other", at.isSameNode(el), false);
// A doctype removed from its document keeps its ownerDocument.
var dt = document.doctype;
var owner = dt.ownerDocument;
document.removeChild(dt);
eq("doctype-owner", dt.ownerDocument, owner);
`)
}

func TestValidityPseudos866(t *testing.T) {
	check866(t, `<!doctype html><form id="f"><fieldset id="fs"><input id="i" required></fieldset></form>`, `
var i = document.getElementById("i");
var fs = document.getElementById("fs");
var f = document.getElementById("f");
ok("input-invalid", i.matches(":invalid"));
ok("fieldset-invalid", fs.matches(":invalid"));
ok("form-invalid", f.matches(":invalid"));
ok("input-required", i.matches(":required"));
ok("input-not-optional", !i.matches(":optional"));
ok("input-not-valid", !i.matches(":valid"));
i.value = "x";
ok("input-valid-now", i.matches(":valid"));
ok("form-valid-now", f.matches(":valid"));
ok("fieldset-valid-now", fs.matches(":valid"));
// :invalid is a valid selector now (it used to throw).
document.querySelector(":invalid");
document.querySelector(":read-only");
ok("body-readonly", document.body.matches(":read-only"));
`)
}

func TestWindowNamedAccess866(t *testing.T) {
	check866(t, `<!doctype html><div id="widget"></div><img name="pic">`, `
eq("by-id", widget, document.getElementById("widget"));
eq("by-name", pic, document.querySelector("img"));
// Built-ins are never overwritten by an element name.
eq("builtin-safe", typeof document, "object");
`)
}

func TestFormAssociation866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
var form = document.createElement("form");
form.id = "owner";
var input = document.createElement("input");
input.name = "field";
input.required = true;
input.setAttribute("form", "owner");
document.body.append(form, input);
eq("input-form", input.form, form);
eq("elements-len", form.elements.length, 1);
eq("elements-0", form.elements[0], input);
ok("elements-type", form.elements instanceof HTMLFormControlsCollection);
eq("form-invalid", form.checkValidity(), false);
eq("input-invalid", input.checkValidity(), false);
ok("formdata-has", new FormData(form).has("field"));
input.value = "v";
eq("form-valid", form.checkValidity(), true);
// An ancestor form owns without any form attribute.
var form2 = document.createElement("form");
var input2 = document.createElement("input");
form2.appendChild(input2);
document.body.appendChild(form2);
eq("ancestor-form", input2.form, form2);
// A form attribute naming nothing means no owner at all.
var input3 = document.createElement("input");
input3.setAttribute("form", "missing");
form2.appendChild(input3);
eq("missing-form", input3.form, null);
`)
}

func TestSlotting866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
var host = document.createElement("div");
var root = host.attachShadow({ mode: "open" });
var slot = document.createElement("slot");
slot.name = "target";
root.appendChild(slot);
var child = document.createElement("span");
child.setAttribute("slot", "target");
host.appendChild(child);
document.body.appendChild(host);
eq("assigned-slot", child.assignedSlot, slot);
eq("assigned-nodes", slot.assignedNodes().length, 1);
eq("assigned-nodes-0", slot.assignedNodes()[0], child);
eq("assigned-elements", slot.assignedElements().length, 1);
eq("slot-name", slot.name, "target");
var plain = document.createElement("span");
host.appendChild(plain);
eq("default-none", plain.assignedSlot, null);
eq("child-slot", child.slot, "target");
`)
}

func TestNoBrowsingContext866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
var doc = document.implementation.createHTMLDocument();
var iframe = doc.createElement("iframe");
doc.body.appendChild(iframe);
eq("cw-null", iframe.contentWindow, null);
eq("cd-null", iframe.contentDocument, null);
// The windowless body's proxied handlers read null.
doc.body.onload = "1 + 2";
eq("body-onload", doc.body.onload, null);
eq("default-view", doc.defaultView, null);
// The main document's iframes do have a content window.
var mine = document.createElement("iframe");
document.body.appendChild(mine);
ok("cw-main", mine.contentWindow !== null);
ok("cd-main", mine.contentDocument !== null);
`)
}

func TestTemplateScriptRetention866(t *testing.T) {
	check866(t, `<!doctype html><div id="container"><div id="target"></div><b></b></div>
<template><span>New </span><script>document.querySelector('b').remove();</script><span>content</span></template>`, `
// The script stays inside the template contents (it did not
// run at parse time: the <b> is still there).
var content = document.querySelector("template").content;
eq("content-children", content.childNodes.length, 3);
ok("b-before", document.querySelector("b") !== null);
document.getElementById("target").replaceWith(content.cloneNode(true));
ok("b-after", document.querySelector("b") === null);
var container = document.getElementById("container");
ok("script-in-tree", container.querySelector("script") !== null);
container.querySelector("script").remove();
eq("final-html", container.innerHTML, "<span>New </span><span>content</span>");
`)
}

func TestShadowConnectivity866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
var host = document.createElement("div");
var root = host.attachShadow({ mode: "open" });
var inner = document.createElement("span");
root.appendChild(inner);
eq("disc-connected", inner.isConnected, false);
eq("disc-root", inner.getRootNode(), root);
document.body.appendChild(host);
eq("connected", inner.isConnected, true);
eq("composed-root", inner.getRootNode({ composed: true }), document);
eq("plain-root", inner.getRootNode(), root);
`)
}
