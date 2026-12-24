//go:build asagao_js

package scripting

import "testing"

// Issue #954: the ShadowRoot interface is exposed as a global and
// shadow roots are its instances (prototype chain through
// DocumentFragment), as attach-shadow-non-html-namespace.html and
// Element-interface-attachShadow.html require.
func TestShadowRootGlobal954(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div>`, `
var bad = [];
if (typeof ShadowRoot !== "function") bad.push("ShadowRoot global: " + typeof ShadowRoot);
var el = document.getElementById("a");
var r = el.attachShadow({mode: "open"});
if (!(r instanceof ShadowRoot)) bad.push("not instanceof ShadowRoot");
if (!(r instanceof DocumentFragment)) bad.push("not instanceof DocumentFragment");
if (!(r instanceof Node)) bad.push("not instanceof Node");
if (Object.getPrototypeOf(ShadowRoot.prototype) !== DocumentFragment.prototype)
	bad.push("ShadowRoot.prototype does not chain to DocumentFragment.prototype");
if (Object.prototype.toString.call(r) !== "[object ShadowRoot]")
	bad.push("toString tag: " + Object.prototype.toString.call(r));
if (r.host !== el) bad.push("host");
if (el.shadowRoot !== r) bad.push("shadowRoot identity");
var threw = false;
try { new ShadowRoot(); } catch (e) { threw = e instanceof TypeError; }
if (!threw) bad.push("new ShadowRoot() must throw a TypeError");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// Issue #954: attachShadow lives on Element.prototype and validates
// the host per the DOM spec's "attach a shadow root" steps: a
// non-HTML namespace or a local name that is neither a valid shadow
// host name nor a valid custom element name throws a
// NotSupportedError DOMException.
func TestAttachShadowHostValidation954(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div>`, `
var bad = [];
if (!('attachShadow' in Element.prototype)) bad.push("attachShadow not on Element.prototype");
function expectNotSupported(el, label) {
	try {
		el.attachShadow({mode: "open"});
		bad.push(label + ": did not throw");
	} catch (e) {
		if (!(e instanceof DOMException)) bad.push(label + ": not a DOMException: " + e);
		else if (e.name !== "NotSupportedError") bad.push(label + ": name=" + e.name);
	}
}
var SVG = "http://www.w3.org/2000/svg";
var MATHML = "http://www.w3.org/1998/Math/MathML";
var XHTML = "http://www.w3.org/1999/xhtml";
// Non-HTML namespaces throw even for allowed names and custom names.
for (const ns of [SVG, MATHML, "http://example.com/custom", "", null]) {
	expectNotSupported(document.createElementNS(ns, "div"), "ns=" + ns + " div");
	expectNotSupported(document.createElementNS(ns, "my-element"), "ns=" + ns + " my-element");
}
// SVG elements see the method (it is on Element.prototype) but throw.
var svgDiv = document.createElementNS(SVG, "div");
if (typeof svgDiv.attachShadow !== "function") bad.push("SVG element has no attachShadow");
// HTML-namespace hosts outside the valid list throw.
expectNotSupported(document.createElement("a"), "a");
expectNotSupported(document.createElement("button"), "button");
expectNotSupported(document.createElementNS(XHTML, "foo"), "xhtml foo");
// HTML-namespace allowed hosts and custom element names succeed.
for (const name of ["article", "div", "span", "h1", "my-element"]) {
	try {
		var s = document.createElementNS(XHTML, name).attachShadow({mode: "closed"});
		if (!(s instanceof ShadowRoot)) bad.push(name + ": not a ShadowRoot");
	} catch (e) {
		bad.push(name + ": threw " + e);
	}
}
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
