//go:build asagao_js

package scripting

import "testing"

func evalShadow(t *testing.T, html, script string) string {
	t.Helper()
	log, _ := collectLog()
	s := NewSession(parseDoc(t, html), nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(script, "shadow")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAttachShadowOpen(t *testing.T) {
	got := evalShadow(t, `<div id="a">light</div>`, `
var bad = [];
var el = document.getElementById("a");
var r = el.attachShadow({mode: "open"});
if (r.nodeType !== 11) bad.push("nodeType=" + r.nodeType);
if (el.shadowRoot !== r) bad.push("shadowRoot identity");
if (r.host !== el) bad.push("host");
var p = document.createElement("p");
p.id = "inner";
p.textContent = "shadow";
r.appendChild(p);
if (r.childNodes.length !== 1) bad.push("childNodes=" + r.childNodes.length);
if (r.querySelector("#inner") !== p) bad.push("querySelector");
if (el.childNodes.length !== 1 || el.textContent !== "light") bad.push("light DOM changed");
if (document.getElementById("inner")) bad.push("shadow content leaked into document");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

func TestAttachShadowClosedAndInternals(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div><div id="b"></div>`, `
var bad = [];
var el = document.getElementById("a");
var r = el.attachShadow({mode: "closed"});
if (el.shadowRoot !== null) bad.push("closed shadowRoot visible");
var i = el.attachInternals();
if (typeof i !== "object" || i === null) bad.push("internals");
if (i.shadowRoot !== r) bad.push("internals.shadowRoot");
if (el.attachInternals() !== i) bad.push("internals identity");
var other = document.getElementById("b");
if (other.shadowRoot !== null) bad.push("unattached shadowRoot");
if (other.attachInternals().shadowRoot !== null) bad.push("unattached internals.shadowRoot");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

func TestAttachShadowErrors(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div>`, `
var bad = [];
var el = document.getElementById("a");
function throws(f) { try { f(); } catch (e) { return true; } return false; }
if (!throws(function () { el.attachShadow(); })) bad.push("no args");
if (!throws(function () { el.attachShadow({}); })) bad.push("no mode");
if (!throws(function () { el.attachShadow({mode: "bogus"}); })) bad.push("bad mode");
el.attachShadow({mode: "open"});
if (!throws(function () { el.attachShadow({mode: "open"}); })) bad.push("double attach");
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// The invoker polyfill saves HTMLElement.prototype.attachShadow and
// attachInternals and replaces them with wrappers that call the saved
// original; the original must exist.
func TestAttachShadowPolyfillWrap(t *testing.T) {
	got := evalShadow(t, `<div id="a"></div>`, `
var bad = [];
var origShadow = HTMLElement.prototype.attachShadow;
var origInternals = HTMLElement.prototype.attachInternals;
if (typeof origShadow !== "function") bad.push("no attachShadow on prototype");
if (typeof origInternals !== "function") bad.push("no attachInternals on prototype");
var calls = 0;
HTMLElement.prototype.attachShadow = function (init) { calls++; return origShadow.call(this, init); };
HTMLElement.prototype.attachInternals = function () { calls++; return origInternals.call(this); };
var el = document.getElementById("a");
var r = el.attachShadow({mode: "open"});
if (r.host !== el) bad.push("host via wrapper");
if (el.attachInternals().shadowRoot !== r) bad.push("internals via wrapper");
if (calls !== 2) bad.push("calls=" + calls);
bad.join(",");
`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
