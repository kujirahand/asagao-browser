//go:build asagao_js

package scripting

import (
	"testing"
)

// Tests for the flattened-tree event path, shadow retargeting and
// composedPath() (Issue #959). The dispatch algorithm builds the
// event path with the DOM "get the parent" steps (a slottable's
// parent in the path is its assigned slot; a shadow root's parent
// is its host unless the event is not composed and the shadow root
// is the target's root), keeps per-item shadow-adjusted targets,
// and composedPath() filters the stored path by the closed-tree
// visibility of the current target.

const retarget959Doc = `<html><body>
<div id="host"><span id="light"><b id="inner">x</b></span></div>
<div id="host2"></div>
</body></html>`

func evalRetarget959(t *testing.T, ts *testSession, src string) string {
	t.Helper()
	got, _, err := ts.eval(src, "retarget959-test")
	if err != nil {
		t.Fatalf("eval %q: %v (logs %s)", src, err, ts.logs.String())
	}
	return got
}

// An event fired inside a slottable travels through the assigned
// slot: the propagation path is inner -> light (the slottable) ->
// slot -> shadow root -> host -> ... -> document -> window, and
// composedPath() reports exactly that path at an outside listener.
func TestEventPathThroughAssignedSlot959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = '<slot id="s"></slot>';
var slot = sr.querySelector("#s");
var light = document.getElementById("light");
var inner = document.getElementById("inner");
function name(n) {
  if (n === window) return "win";
  if (n === document) return "doc";
  if (n === sr) return "sr";
  return n.id || n.nodeName;
}
var order = [];
var pathAtDoc = null;
function listen(node, label) {
  node.addEventListener("x", function (e) {
    order.push(label + ":" + name(e.target));
    if (label === "doc") pathAtDoc = e.composedPath().map(name).join(",");
  });
}
listen(inner, "inner");
listen(light, "light");
listen(slot, "slot");
listen(sr, "sr");
listen(host, "host");
listen(document, "doc");
inner.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
if (order.join(",") !== "inner:inner,light:inner,slot:inner,sr:inner,host:inner,doc:inner")
  bad.push("order=" + order.join(","));
if (pathAtDoc !== "inner,light,s,sr,host,BODY,HTML,doc,win")
  bad.push("pathAtDoc=" + pathAtDoc);
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// The nested-slot slotchange case of Issue #959: an outer slot
// that is itself assigned to an inner slot receives the inner
// slot's own slotchange first (target = inner slot) and then the
// outer slot's slotchange bubbling through the assigned slot
// (target = outer slot). Checked in both modes.
func TestNestedSlotSlotchange959(t *testing.T) {
	for _, mode := range []string{"open", "closed"} {
		ts := newTestSession(t, retarget959Doc)
		got := evalRetarget959(t, ts, `
var outerHost = document.createElement("div");
document.body.appendChild(outerHost);
var outerShadow = outerHost.attachShadow({mode: "`+mode+`"});
outerShadow.appendChild(document.createElement("span"));
var outerSlot = document.createElement("slot");
window.__outerCount = 0;
window.__outerTargets = [];
outerSlot.addEventListener("slotchange", function (e) {
  window.__outerCount++;
  window.__outerTargets.push(e.target === outerSlot ? "outer" : "?");
});
var innerHost = document.createElement("div");
innerHost.appendChild(outerSlot);
outerShadow.appendChild(innerHost);
var innerShadow = innerHost.attachShadow({mode: "`+mode+`"});
innerShadow.appendChild(document.createElement("span"));
var innerSlot = document.createElement("slot");
window.__innerCount = 0;
window.__innerTargets = [];
innerSlot.addEventListener("slotchange", function (e) {
  e.stopPropagation();
  window.__innerCount++;
  window.__innerTargets.push(e.target === innerSlot ? "inner" : (e.target === outerSlot ? "outer" : "?"));
});
innerShadow.appendChild(innerSlot);
outerHost.appendChild(document.createElement("span"));
"sync=" + window.__outerCount + "," + window.__innerCount`)
		if got != "sync=0,0" {
			t.Fatalf("%s: slotchange fired synchronously: %q", mode, got)
		}
		got = evalRetarget959(t, ts, `
"outer=" + window.__outerCount + "(" + window.__outerTargets.join("+") + ")" +
",inner=" + window.__innerCount + "(" + window.__innerTargets.join("+") + ")"`)
		if want := "outer=1(outer),inner=2(inner+outer)"; got != want {
			t.Errorf("%s: got %q, want %q", mode, got, want)
		}
	}
}

// In a closed shadow tree, listeners outside the tree see the
// target retargeted to the host and a composedPath() with the
// closed internals hidden, while a listener inside the tree sees
// the real target and the full path. After dispatch, the event's
// target is the host (the last shadow-adjusted target whose root
// is not a shadow root).
func TestEventRetargetClosedTree959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "closed"});
sr.innerHTML = '<div id="in"></div>';
var inner = sr.querySelector("#in");
function name(n) {
  if (n === window) return "win";
  if (n === document) return "doc";
  if (n === sr) return "sr";
  return n.id || n.nodeName;
}
var seen = {};
function listen(node, label) {
  node.addEventListener("x", function (e) {
    seen[label] = name(e.target) + "|" + e.composedPath().map(name).join(",");
  });
}
listen(inner, "inner");
listen(host, "host");
listen(document, "doc");
var ev = new Event("x", {bubbles: true, composed: true});
inner.dispatchEvent(ev);
if (seen.inner !== "in|in,sr,host2,BODY,HTML,doc,win")
  bad.push("inner=" + seen.inner);
if (!/^host2\|host2,/.test(seen.host || "")) bad.push("host=" + seen.host);
var hostPathTokens = (seen.host || "").split("|")[1].split(",");
if (hostPathTokens.indexOf("in") >= 0 || hostPathTokens.indexOf("sr") >= 0)
  bad.push("host path leaks closed tree: " + seen.host);
if (seen.doc !== seen.host) bad.push("doc=" + seen.doc + " host=" + seen.host);
if (ev.target !== host) bad.push("post-dispatch target=" + name(ev.target));
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// A non-composed event inside a shadow tree stops at the shadow
// root: the host and document listeners never run, and after
// dispatch the event's target is null (clearTargets).
func TestEventNonComposedStopsAtShadowRoot959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = '<div id="in"></div>';
var inner = sr.querySelector("#in");
var hits = [];
var pathAtSr = null;
inner.addEventListener("x", function () { hits.push("inner"); });
sr.addEventListener("x", function (e) {
  hits.push("sr");
  pathAtSr = e.composedPath().map(function (n) { return n === sr ? "sr" : (n.id || n.nodeName); }).join(",");
});
host.addEventListener("x", function () { hits.push("host"); });
document.addEventListener("x", function () { hits.push("doc"); });
var ev = new Event("x", {bubbles: true, composed: false});
inner.dispatchEvent(ev);
if (hits.join(",") !== "inner,sr") bad.push("hits=" + hits.join(","));
if (pathAtSr !== "in,sr") bad.push("pathAtSr=" + pathAtSr);
if (ev.target !== null) bad.push("post-dispatch target=" + (ev.target && (ev.target.id || ev.target.nodeName)));
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// With a relatedTarget inside the same shadow tree as the target,
// the event path stops at the shadow root (the dispatch
// algorithm's parent == relatedTarget truncation): the host and
// document listeners do not run even for a composed event.
func TestEventRelatedTargetTruncatesPath959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = '<div id="t"></div><div id="r"></div>';
var target = sr.querySelector("#t");
var related = sr.querySelector("#r");
var hits = [];
function listen(node, label) {
  node.addEventListener("my-focus", function (e) {
    hits.push(label + ":" + (e.relatedTarget === related ? "rel" : "?"));
  });
}
listen(target, "target");
listen(sr, "sr");
listen(host, "host");
listen(document, "doc");
target.dispatchEvent(new FocusEvent("my-focus", {bubbles: true, composed: true, relatedTarget: related}));
if (hits.join(",") !== "target:rel,sr:rel") bad.push("hits=" + hits.join(","));
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// composedPath() reports the path captured at dispatch time: a
// listener that mutates the DOM mid-dispatch does not change what
// a later listener sees.
func TestComposedPathAfterMutation959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = '<div id="in"></div>';
var inner = sr.querySelector("#in");
function name(n) {
  if (n === window) return "win";
  if (n === document) return "doc";
  if (n === sr) return "sr";
  return n.id || n.nodeName;
}
var pathAtDoc = null;
inner.addEventListener("x", function () { host.remove(); });
document.addEventListener("x", function (e) { pathAtDoc = e.composedPath().map(name).join(","); });
inner.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
if (pathAtDoc !== "in,sr,host,BODY,HTML,doc,win")
  bad.push("pathAtDoc=" + pathAtDoc);
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// Dispatch step 6: when the target is a shadow-including
// ancestor of the relatedTarget (the relatedTarget retargets
// onto the target itself), the dispatch is skipped entirely and
// no listener fires (WPT event-composed-path-with-related-
// target, "target is a shadow-including ancestor of
// relatedTarget").
func TestEventSkippedWhenRelatedTargetInsideTarget959(t *testing.T) {
	ts := newTestSession(t, `<div id="host"><span id="light">x</span></div>`)
	ts.run([]Script{{Name: "t", Source: `
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = "<div id='deep'>x</div>";
var deep = sr.querySelector("#deep");
var n = 0;
host.addEventListener("focus", function() { n++; });
document.addEventListener("focus", function() { n++; });
var ev = new FocusEvent("focus", {bubbles: true, composed: true, relatedTarget: deep});
var ret = host.dispatchEvent(ev);
console.log("skip", n, ret);
`}})
	want := "log: skip 0 true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// The synthetic click fired by HTMLElement.click() is composed
// (WPT event-composed, "A UA click event should not be
// scoped"): it crosses the shadow boundary to the host.
func TestElementClickComposed959(t *testing.T) {
	// The host stays detached, as in the WPT tree, so the
	// composed path is exactly [button, shadowRoot, host].
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var host = document.createElement("div");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = "<button id='btn'>x</button>";
var btn = sr.querySelector("#btn");
var seen = "";
host.addEventListener("click", function(e) { seen = "host:" + e.composedPath().length; });
btn.click();
console.log("click", seen);
`}})
	want := "log: click host:3"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Capturing listeners on ancestors outside a shadow tree run
// before the target's listeners, and bubbling listeners inside the
// tree run before the ancestors' bubbling listeners.
func TestCaptureOrderAcrossShadowTree959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "open"});
sr.innerHTML = '<div id="in"></div>';
var inner = sr.querySelector("#in");
var order = [];
document.addEventListener("x", function () { order.push("doc-cap"); }, true);
host.addEventListener("x", function () { order.push("host-cap"); }, true);
inner.addEventListener("x", function () { order.push("in-cap"); }, true);
inner.addEventListener("x", function () { order.push("in-bub"); });
sr.addEventListener("x", function () { order.push("sr-bub"); });
host.addEventListener("x", function () { order.push("host-bub"); });
document.addEventListener("x", function () { order.push("doc-bub"); });
inner.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
var want = "doc-cap,host-cap,in-cap,in-bub,sr-bub,host-bub,doc-bub";
if (order.join(",") !== want) bad.push("order=" + order.join(","));
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
