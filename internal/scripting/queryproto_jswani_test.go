//go:build asagao_js

package scripting

import "testing"

// A popover-style polyfill: save the prototype originals and replace
// them, with defineProperty (writable: false), by wrappers that rewrite
// ":popover-open" into an attribute selector.
const queryPolyfill = `
function fix(sel) { return String(sel).split(":popover-open").join("[popover-open]"); }
function patch(proto, name) {
  var orig = proto[name];
  if (typeof orig !== "function") throw new Error("no original for " + name);
  Object.defineProperty(proto, name, {
    value: function(sel) { return orig.call(this, fix(sel)); },
    writable: false, configurable: true
  });
}
patch(DocumentFragment.prototype, "querySelectorAll");
patch(DocumentFragment.prototype, "querySelector");
patch(Element.prototype, "querySelector");
patch(Element.prototype, "querySelectorAll");
patch(Element.prototype, "matches");
patch(Element.prototype, "closest");
`

func TestQueryMethodsSurvivePrototypePatch(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div>`, queryPolyfill+`
var bad = [];
var r = document.getElementById("a").attachShadow({mode: "open"});
var p = document.createElement("p");
p.setAttribute("popover-open", "");
r.appendChild(p);
var n = r.querySelectorAll("p:popover-open");
if (n.length !== 1 || n[0] !== p) bad.push("shadow querySelectorAll");
if (r.querySelector("p:popover-open") !== p) bad.push("shadow querySelector");

var el = document.createElement("div");
var c = document.createElement("span");
c.setAttribute("popover-open", "");
el.appendChild(c);
if (el.querySelector("span:popover-open") !== c) bad.push("el querySelector");
if (el.querySelectorAll("span:popover-open").length !== 1) bad.push("el querySelectorAll");
if (!c.matches("span:popover-open")) bad.push("matches");
if (c.matches("div")) bad.push("matches negative");
if (c.closest("div:not(.x)") !== el) bad.push("closest");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

func TestMatchesAndQueriesWithoutPatch(t *testing.T) {
	got := evalShadow(t, `<div id="a" class="k"><p id="p">x</p></div>`, `
var bad = [];
var a = document.getElementById("a");
var p = document.getElementById("p");
if (!a.matches("div.k")) bad.push("matches true");
if (a.matches("p")) bad.push("matches false");
if (!p.matches("#a > p")) bad.push("matches combinator");
if (a.querySelector("p") !== p) bad.push("querySelector");
if (a.querySelectorAll("p").length !== 1) bad.push("querySelectorAll");
if (p.closest(".k") !== a) bad.push("closest");
if (p.closest("table") !== null) bad.push("closest null");
if (document.querySelector("#p") !== p) bad.push("document.querySelector");
if (document.querySelectorAll("p").length !== 1) bad.push("document.querySelectorAll");
if (document.querySelector("html") !== document.documentElement) bad.push("document html");
var threw = false;
try { Element.prototype.matches.call({}, "p"); } catch (e) { threw = e instanceof TypeError; }
if (!threw) bad.push("illegal invocation");
// The query methods live on the prototypes, not on the wrappers, so
// polyfills that save and wrap the prototype originals find them.
if (typeof Element.prototype.querySelector !== "function") bad.push("Element.prototype.querySelector");
if (typeof Element.prototype.closest !== "function") bad.push("Element.prototype.closest");
if (typeof DocumentFragment.prototype.querySelectorAll !== "function") bad.push("DocumentFragment.prototype.querySelectorAll");
if (typeof Document.prototype.querySelector !== "function") bad.push("Document.prototype.querySelector");
if (a.hasOwnProperty("querySelector")) bad.push("own querySelector");
var dthrew = false;
try { Document.prototype.querySelector.call({}, "p"); } catch (e) { dthrew = e instanceof TypeError; }
if (!dthrew) bad.push("document illegal invocation");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
