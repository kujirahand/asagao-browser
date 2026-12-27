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

// The nested-slot slotchange case of Issue #959: the outer slot is
// itself assigned to the inner slot (the slot in the inner host's
// shadow tree). The inner slot receives its own slotchange first
// (target = inner slot) and then the outer slot's slotchange, which
// propagates from the outer slot through its assigned slot (target
// = outer slot); the outer slot receives only its own slotchange.
// Checked in both modes.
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

// stopPropagation() inside a closed shadow tree stops the listeners
// but not the walk over the event path: the remaining items still
// update the event's target, so after dispatch an event saved by an
// outside capture listener reports the host, never the closed tree's
// inner node (the DOM invoke updates target before the stop check;
// PR #963 review C-1).
func TestStopPropagationKeepsRetargeting959(t *testing.T) {
	for _, stop := range []string{"stopPropagation", "stopImmediatePropagation"} {
		ts := newTestSession(t, retarget959Doc)
		got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var inner = document.createElement("button");
sr.appendChild(inner);
var saved = null;
var after = [];
document.addEventListener("x", function (e) { saved = e; }, true);
inner.addEventListener("x", function (e) { e.`+stop+`(); });
inner.addEventListener("x", function () { after.push("inner2"); });
host.addEventListener("x", function () { after.push("host"); });
document.addEventListener("x", function () { after.push("doc"); });
inner.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
if (saved === null) bad.push("capture listener did not run");
else {
  if (saved.target !== host) bad.push("target=" + (saved.target === inner ? "inner" : String(saved.target)));
  if (saved.eventPhase !== 0) bad.push("phase=" + saved.eventPhase);
  if (saved.currentTarget !== null) bad.push("currentTarget not null");
}
var wantAfter = "`+stop+`" === "stopPropagation" ? "inner2" : "";
if (after.join(",") !== wantAfter) bad.push("after=" + after.join(","));
bad.join(",")`)
		if got != "" {
			t.Errorf("%s: failures: %s", stop, got)
		}
	}
}

// relatedTarget is a read-only accessor over the event state, like
// target: assigning to it has no effect, and freezing the event does
// not keep the dispatch from retargeting it, so an outside listener
// sees the host instead of a node inside the closed shadow tree. An
// interface without the member (a plain Event) has none, and
// initMouseEvent still sets it (PR #963 review M-1).
func TestRelatedTargetReadOnly959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var related = document.createElement("span");
sr.appendChild(related);
var outside = document.getElementById("host2");
var ev = new MouseEvent("x", {bubbles: true, composed: true, relatedTarget: related});
try { ev.relatedTarget = outside; } catch (e) {}
if (ev.relatedTarget !== related) bad.push("assignment changed relatedTarget");
var seen = "";
outside.addEventListener("x", function (e) {
  seen = (e.relatedTarget === host) + "/" + (e.relatedTarget === related);
});
var ev2 = new MouseEvent("x", {bubbles: true, composed: true, relatedTarget: related});
Object.freeze(ev2);
outside.dispatchEvent(ev2);
if (seen !== "true/false") bad.push("frozen seen(host/related)=" + seen);
if (new Event("x").relatedTarget !== undefined) bad.push("plain Event has relatedTarget");
var me = document.createEvent("MouseEvents");
if (me.relatedTarget !== null) bad.push("createEvent relatedTarget not null");
me.initMouseEvent("y", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, outside);
if (me.relatedTarget !== outside) bad.push("initMouseEvent relatedTarget not set");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// clearTargets nulls relatedTarget whatever it holds: a non-Node
// EventTarget is nulled together with target once a dispatch inside
// a shadow tree ends (PR #963 review M-2).
func TestClearTargetsNullsNonNodeRelated959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var inner = document.createElement("input");
sr.appendChild(inner);
var other = new EventTarget();
var during = null;
inner.addEventListener("x", function (e) { during = (e.relatedTarget === other); });
var ev = new FocusEvent("x", {bubbles: true, composed: false, relatedTarget: other});
inner.dispatchEvent(ev);
"during=" + during + " targetNull=" + (ev.target === null) + " relatedNull=" + (ev.relatedTarget === null)`)
	if want := "during=true targetNull=true relatedNull=true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// eventPhase of a composed, non-bubbling event: the capturing
// traversal reports AT_TARGET at every item with a shadow-adjusted
// target (the host and the target) and CAPTURING_PHASE elsewhere;
// the bubbling traversal runs only the items with a shadow-adjusted
// target, at AT_TARGET, so the shadow root's and the document's
// non-capture listeners do not run (PR #963 review m-5).
func TestEventPhaseNonBubblingComposed959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "open"});
var inner = document.createElement("div");
sr.appendChild(inner);
var log = [];
function listen(node, label, capture) {
  node.addEventListener("x", function (e) {
    log.push(label + (capture ? "-cap" : "-bub") + "=" + e.eventPhase);
  }, capture);
}
listen(document, "doc", true);
listen(host, "host", true);
listen(sr, "sr", true);
listen(inner, "in", true);
listen(inner, "in", false);
listen(sr, "sr", false);
listen(host, "host", false);
listen(document, "doc", false);
inner.dispatchEvent(new Event("x", {bubbles: false, composed: true}));
log.join(",")`)
	if want := "doc-cap=1,host-cap=2,sr-cap=1,in-cap=2,in-bub=2,host-bub=2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Moving the target out of its shadow tree mid-dispatch does not
// change the event path or the shadow-adjusted targets computed when
// the dispatch began: the document listener still sees the host as
// target, and composedPath() still starts at the moved node (open
// tree; PR #963 review m-4).
func TestTargetMovedOutOfShadowMidDispatch959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host2");
var sr = host.attachShadow({mode: "open"});
var inner = document.createElement("div");
sr.appendChild(inner);
inner.addEventListener("x", function () { document.body.appendChild(inner); });
var seen = "";
document.addEventListener("x", function (e) {
  var p = e.composedPath();
  seen = "targetIsHost=" + (e.target === host) + " path0IsInner=" + (p[0] === inner) +
    " movedToBody=" + (inner.parentNode === document.body);
});
inner.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
seen`)
	if want := "targetIsHost=true path0IsInner=true movedToBody=true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// composedPath() across two closed shadow trees joined by a nested
// slot (PR #963 review m-3). The tree is
//
//	document > body > H1 > L
//	H1's closed shadow root R1 > H2 > S1 (a slot; L is assigned to it)
//	H2's closed shadow root R2 > S2 (a slot; S1 is assigned to it)
//
// and a composed event is fired at L. The DOM "get the parent" steps
// give the event path (index: item, flags)
//
//	0 L, 1 S1 (slot-in-closed-tree: S1 is L's assigned slot and its
//	root R1 is closed), 2 S2 (slot-in-closed-tree: S2 is S1's assigned
//	slot in closed R2), 3 R2 (root-of-closed-tree), 4 H2,
//	5 R1 (root-of-closed-tree), 6 H1, 7 BODY, 8 HTML, 9 document,
//	10 window
//
// and only item 0 has a non-null shadow-adjusted target (L): L's
// root is the document, a shadow-including inclusive ancestor of
// every later item, so each of them is appended with a null
// shadow-adjusted target. The invoke takes the target from the
// nearest preceding item with a non-null one, which is item 0 for
// every item, so the effective event.target is L throughout and
// only item 0 runs at AT_TARGET. The
// capture order of the listeners is therefore document, H1, S2, S1
// and the bubble order S1, S2, H1, document.
//
// The composedPath() steps (hidden-subtree-level counting):
//   - document (index 9) and H1 (index 6): the scan from the end
//     meets no flag before the current target, so its level is 0.
//     Walking down, R1 raises the level to 1 and R2 to 2, hiding R1,
//     H2, R2 and S2; S2's slot flag lowers it to 1 (S1 still hidden)
//     and S1's to 0, so L shows again: L,H1,BODY,HTML,doc,win.
//   - S2 (index 2): the scan passes R1 and R2, so its level is 2.
//     Walking down, S1 shows (2 <= 2) and its slot flag lowers the
//     max to 1, then L shows; walking up, R2 shows and lowers the max
//     to 1, H2 and R1 show and R1 lowers it to 0, then the rest
//     shows: the full path.
//   - S1 (index 1): the scan passes R1 (1), R2 (2) and S2's slot flag
//     (1), so its level is 1. Walking down, L shows; walking up, S2's
//     slot flag raises the level to 2 (S2 hidden), R2 is hidden and
//     lowers it to 1, then H2, R1 (lowering the max to 0) and the
//     rest show: L,S1,H2,R1,H1,BODY,HTML,doc,win.
func TestComposedPathNestedClosedSlots959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var H1 = document.createElement("div"); H1.id = "H1";
var L = document.createElement("span"); L.id = "L";
H1.appendChild(L);
document.body.appendChild(H1);
var R1 = H1.attachShadow({mode: "closed"});
var H2 = document.createElement("div"); H2.id = "H2";
var S1 = document.createElement("slot"); S1.id = "S1";
H2.appendChild(S1);
R1.appendChild(H2);
var R2 = H2.attachShadow({mode: "closed"});
var S2 = document.createElement("slot"); S2.id = "S2";
R2.appendChild(S2);
function name(n) {
  if (n === window) return "win";
  if (n === document) return "doc";
  if (n === R1) return "R1";
  if (n === R2) return "R2";
  return n.id || n.nodeName;
}
var order = [];
var paths = {};
function listen(node, label) {
  node.addEventListener("x", function (e) {
    order.push(label + "-cap:" + name(e.target));
    paths[label] = e.composedPath().map(name).join(",");
  }, true);
  node.addEventListener("x", function (e) {
    order.push(label + "-bub:" + name(e.target));
    var p = e.composedPath().map(name).join(",");
    if (p !== paths[label]) bad.push(label + " bubble path=" + p);
  });
}
listen(document, "doc");
listen(H1, "H1");
listen(S1, "S1");
listen(S2, "S2");
L.dispatchEvent(new Event("x", {bubbles: true, composed: true}));
var wantOrder = "doc-cap:L,H1-cap:L,S2-cap:L,S1-cap:L,S1-bub:L,S2-bub:L,H1-bub:L,doc-bub:L";
if (order.join(",") !== wantOrder) bad.push("order=" + order.join(","));
var want = {
  doc: "L,H1,BODY,HTML,doc,win",
  H1: "L,H1,BODY,HTML,doc,win",
  S2: "L,S1,S2,R2,H2,R1,H1,BODY,HTML,doc,win",
  S1: "L,S1,H2,R1,H1,BODY,HTML,doc,win"
};
for (var k in want) {
  if (paths[k] !== want[k]) bad.push(k + "=" + paths[k]);
}
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// A document-level child of the main document other than the
// document element (here a comment inserted before it) has the
// document as its parent, so a bubbling event from it reaches the
// document and the window (PR #963 review, Issue #959).
func TestDocumentLevelChildPropagates959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var comment = document.createComment("test");
document.insertBefore(comment, document.documentElement);
var seen = [];
document.addEventListener("x", function (e) { seen.push("doc:" + (e.target === comment)); });
window.addEventListener("x", function () { seen.push("win"); });
comment.dispatchEvent(new Event("x", {bubbles: true}));
"parent=" + (comment.parentNode === document) + " " + seen.join(",")`)
	if want := "parent=true doc:true,win"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A relatedTarget inside a closed shadow tree is retargeted per
// event-path item, not only at the target: when the event is
// dispatched at an element outside that tree, the document's
// capture and bubble listeners (ancestors of the target) also see
// the host, never the span inside the closed tree. This guards the
// per-item relatedTarget retargeting in buildEventPath: a mutation
// that puts the unadjusted relatedNode on every item survived the
// tests that observe only at the target itself, but is caught here
// because the observation is at an ancestor listener.
func TestRelatedTargetRetargetedAtAncestor959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var span = document.createElement("span");
sr.appendChild(span);
var host2 = document.getElementById("host2");
var seen = [];
function listen(label, capture) {
  document.addEventListener("x", function (e) {
    seen.push(label + "=" + (e.relatedTarget === host) + "/" + (e.relatedTarget === span));
  }, capture);
}
listen("doc-cap", true);
listen("doc-bub", false);
host2.dispatchEvent(new MouseEvent("x", {bubbles: true, composed: true, relatedTarget: span}));
seen.join(",")`)
	if want := "doc-cap=true/false,doc-bub=true/false"; got != want {
		t.Errorf("got %q, want %q (host/span)", got, want)
	}
}

// Document's get the parent returns null for an event of type
// "load" (DOM Standard; the browsing-context clause is OR'ed with
// it), so a load event dispatched at the document, or at an element
// in it, stops at the document: window's capture and bubble
// listeners do not run and composedPath() has no window. Another
// type still reaches the window (PR #963 review round 2, M-3).
func TestLoadEventStopsAtDocument959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var seen = [];
window.addEventListener("load", function () { seen.push("win-cap"); }, true);
window.addEventListener("load", function () { seen.push("win-bub"); });
document.addEventListener("load", function (e) {
  seen.push("doc:pathWin=" + e.composedPath().includes(window));
});
document.dispatchEvent(new Event("load", {bubbles: true}));
if (seen.join(",") !== "doc:pathWin=false") bad.push("document=" + seen.join(","));
seen = [];
var el = document.getElementById("host2");
el.dispatchEvent(new Event("load", {bubbles: true}));
if (seen.join(",") !== "doc:pathWin=false") bad.push("element=" + seen.join(","));
var other = [];
window.addEventListener("x", function (e) { other.push("win:" + e.composedPath().includes(window)); });
document.dispatchEvent(new Event("x", {bubbles: true}));
if (other.join(",") !== "win:true") bad.push("non-load=" + other.join(","));
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// MouseEvent.prototype.initMouseEvent borrowed onto an event that
// is no MouseEvent fails the Web IDL brand check with a TypeError.
// It must not set an internal relatedTarget the event has no
// accessor for: that would make the next dispatch be suppressed by
// the relatedTarget retargeting check, so the host listener would
// not run (PR #963 review round 2, m-1).
func TestInitMouseEventBorrowedThrows959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var inner = document.createElement("span");
sr.appendChild(inner);
var init = MouseEvent.prototype.initMouseEvent;
function borrow(ev) {
  try {
    init.call(ev, "x", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, inner);
  } catch (e) { return e instanceof TypeError; }
  return false;
}
var ev = new Event("x");
var threw = borrow(ev);
var uiThrew = borrow(document.createEvent("UIEvents"));
var ran = false;
host.addEventListener("x", function () { ran = true; });
host.dispatchEvent(ev);
"threw=" + threw + " uiThrew=" + uiThrew + " relatedVisible=" + (ev.relatedTarget !== undefined) + " listenerRan=" + ran`)
	if want := "threw=true uiThrew=true relatedVisible=false listenerRan=true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The brand check lets real MouseEvents through, WheelEvent (a
// MouseEvent subinterface) and createEvent("MouseEvents") included:
// initMouseEvent sets relatedTarget, and a dispatch from outside the
// closed shadow tree that holds it retargets it onto the host (PR
// #963 review round 2, m-1).
func TestInitMouseEventSetsRelatedTarget959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var inner = document.createElement("span");
sr.appendChild(inner);
var outside = document.getElementById("host2");
[["MouseEvent", new MouseEvent("y")], ["WheelEvent", new WheelEvent("y")],
 ["createEvent", document.createEvent("MouseEvents")]].forEach(function (c) {
  var label = c[0], ev = c[1];
  ev.initMouseEvent("x", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, inner);
  if (ev.relatedTarget !== inner) bad.push(label + " relatedTarget not set");
  var seen = "";
  var f = function (e) { seen = (e.relatedTarget === host) + "/" + (e.relatedTarget === inner); };
  outside.addEventListener("x", f);
  outside.dispatchEvent(ev);
  outside.removeEventListener("x", f);
  if (seen !== "true/false") bad.push(label + " seen(host/inner)=" + seen);
});
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// The DOM invoke updates relatedTarget, like target, before its
// stop-propagation check, so a stopped propagation still walks the
// remaining path items and leaves relatedTarget at the last item's
// retargeted value (PR #963 review round 2, m-2). The tree is
//
//	host > light (light DOM, assigned to the slot)
//	host's closed shadow root > slot, related
//
// and a bubbling, composed MouseEvent with relatedTarget = related is
// dispatched at light. The path is light, slot, shadow root, host,
// BODY, HTML, document, window; related retargets to related itself
// at the slot and the shadow root (its root is a shadow-including
// inclusive ancestor of them) and to the host everywhere else. The
// slot's bubble listener sees related and stops propagation, so no
// later listener runs; the walk then goes on over shadow root ..
// window, and the last item (window) sets relatedTarget to host. The
// target stays light (item 0 is the only item with a non-null
// shadow-adjusted target), and clearTargets is false (light and host
// are both in the document tree), so both values survive the
// dispatch. Moving the relatedTarget update after the stop check
// would leave relatedTarget at related, the slot's value, which this
// catches by observing after the dispatch rather than in a listener.
func TestStopPropagationUpdatesRelatedTarget959(t *testing.T) {
	for _, stop := range []string{"stopPropagation", "stopImmediatePropagation"} {
		ts := newTestSession(t, retarget959Doc)
		got := evalRetarget959(t, ts, `
var bad = [];
var host = document.getElementById("host");
var light = document.getElementById("light");
var sr = host.attachShadow({mode: "closed"});
var slot = document.createElement("slot");
var related = document.createElement("span");
sr.appendChild(slot);
sr.appendChild(related);
var atSlot = null;
var after = [];
slot.addEventListener("x", function (e) {
  atSlot = (e.relatedTarget === related);
  e.`+stop+`();
});
slot.addEventListener("x", function () { after.push("slot2"); });
host.addEventListener("x", function () { after.push("host"); });
document.addEventListener("x", function () { after.push("doc"); });
var ev = new MouseEvent("x", {bubbles: true, composed: true, relatedTarget: related});
light.dispatchEvent(ev);
if (atSlot !== true) bad.push("slot saw relatedTarget related=" + atSlot);
if (ev.target !== light) bad.push("target not light");
if (ev.relatedTarget !== host)
  bad.push("relatedTarget=" + (ev.relatedTarget === related ? "related" : String(ev.relatedTarget)));
var wantAfter = "`+stop+`" === "stopPropagation" ? "slot2" : "";
if (after.join(",") !== wantAfter) bad.push("after=" + after.join(","));
bad.join(",")`)
		if got != "" {
			t.Errorf("%s: failures: %s", stop, got)
		}
	}
}

// The initMouseEvent brand is fixed when the event is created, not
// read off its live prototype chain: a plain Event whose prototype
// is later set to MouseEvent.prototype is still no MouseEvent, so the
// call throws a TypeError and sets no internal relatedTarget, and the
// host listener still runs (PR #963 review round 3, C-1).
func TestInitMouseEventProtoSwapBypass959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var host = document.getElementById("host");
var sr = host.attachShadow({mode: "closed"});
var inner = document.createElement("span");
sr.appendChild(inner);
var ev = new Event("x");
Object.setPrototypeOf(ev, MouseEvent.prototype);
var threw = false;
try {
  MouseEvent.prototype.initMouseEvent.call(ev, "x", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, inner);
} catch (e) { threw = e instanceof TypeError; }
var ran = false;
host.addEventListener("x", function () { ran = true; });
host.dispatchEvent(ev);
"threw=" + threw + " listenerRan=" + ran`)
	if want := "threw=true listenerRan=true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The converse of the test above: a real MouseEvent keeps its brand
// after its prototype is swapped for an unrelated object, so
// initMouseEvent (taken from MouseEvent.prototype and called on it)
// is not rejected and sets type and relatedTarget (PR #963 review
// round 3, C-1).
func TestInitMouseEventAfterProtoSwap959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var related = document.getElementById("host2");
var ev = new MouseEvent("orig");
Object.setPrototypeOf(ev, {});
var threw = "none";
try {
  MouseEvent.prototype.initMouseEvent.call(ev, "x", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, related);
} catch (e) { threw = String(e); }
var ok = (ev.relatedTarget === related);
"threw=" + threw + " type=" + ev.type + " related=" + ok`)
	if want := "threw=none type=x related=true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A createEvent event's own initMouseEvent works on its `this`, like
// the prototype method: borrowed onto a plain Event it brand-checks
// that receiver and throws, leaving both events unchanged, instead of
// silently re-initializing the event it was read from (PR #963 review
// round 3, C-2).
func TestCreateEventOwnInitBorrowedThrows959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var source = document.createEvent("MouseEvents");
source.initEvent("orig", true, true);
var plain = new Event("plainorig");
var threw = false;
try {
  source.initMouseEvent.call(plain, "changed", true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, null);
} catch (e) { threw = e instanceof TypeError; }
"threw=" + threw + " sourceType=" + source.type + " plainType=" + plain.type`)
	if want := "threw=true sourceType=orig plainType=plainorig"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Borrowing between two real MouseEvents initializes the receiver
// only: mouseA's own initMouseEvent called on mouseB sets mouseB's
// type, coordinates and relatedTarget and leaves mouseA as it was.
// The other createEvent own init methods (initEvent, initUIEvent,
// initKeyboardEvent, initCustomEvent) resolve `this` the same way
// (PR #963 review round 3, C-2).
func TestCreateEventOwnInitActsOnReceiver959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var related = document.getElementById("host2");
var mouseA = document.createEvent("MouseEvents");
mouseA.initMouseEvent("a", false, false, window, 0, 0, 0, 1, 2, false, false, false, false, 0, null);
var mouseB = new MouseEvent("b");
mouseA.initMouseEvent.call(mouseB, "changed", true, true, window, 0, 0, 0, 30, 40, false, false, false, false, 0, related);
if (mouseB.type !== "changed" || !mouseB.bubbles || mouseB.clientX !== 30 || mouseB.relatedTarget !== related)
  bad.push("mouseB=" + mouseB.type + "/" + mouseB.bubbles + "/" + mouseB.clientX);
if (mouseA.type !== "a" || mouseA.bubbles || mouseA.clientX !== 1 || mouseA.relatedTarget !== null)
  bad.push("mouseA=" + mouseA.type + "/" + mouseA.bubbles + "/" + mouseA.clientX);
[["initEvent", "Events"], ["initUIEvent", "UIEvents"], ["initKeyboardEvent", "KeyboardEvents"],
 ["initCustomEvent", "CustomEvent"]].forEach(function (c) {
  var src = document.createEvent(c[1]);
  src.initEvent("src", false, false);
  var dst = document.createEvent(c[1]);
  src[c[0]].call(dst, "dst", true, false);
  if (src.type !== "src" || dst.type !== "dst") bad.push(c[0] + " src=" + src.type + " dst=" + dst.type);
  var threw = false;
  try { src[c[0]].call({}, "obj", true, false); } catch (e) { threw = e instanceof TypeError; }
  if (!threw) bad.push(c[0] + " non-event receiver did not throw");
});
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// Event creation never walks the script-controlled prototype chain
// to decide the MouseEvent brand: with a Proxy whose getPrototypeOf
// trap records the call spliced above Event.prototype, constructing
// an Event must neither fire the trap nor hang (PR #963 review round
// 4, D-1).
func TestEventConstructNoProxyTrap959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var trapFired = false;
var proxy = new Proxy({}, {
  getPrototypeOf: function () { trapFired = true; return null; }
});
var saved = Object.getPrototypeOf(Event.prototype);
Object.setPrototypeOf(Event.prototype, proxy);
var constructed = false, errName = "";
try { var ev = new Event("x"); constructed = (ev.type === "x"); }
catch (e) { errName = "" + e; }
Object.setPrototypeOf(Event.prototype, saved);
"constructed=" + constructed + " trapFired=" + trapFired + " err=" + errName`)
	if want := "constructed=true trapFired=false err="; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A prototype chain forged before construction does not create the
// MouseEvent brand: a subclass of Event whose prototype is re-pointed
// at MouseEvent.prototype is still no MouseEvent, so initMouseEvent
// throws and leaves the event alone. The brand of the real
// interfaces survives the same kind of tampering: a WheelEvent built
// after WheelEvent.prototype's parent is swapped, and a MouseEvent
// built by Reflect.construct with an unrelated newTarget, still pass
// (PR #963 review round 4, D-1).
func TestMouseBrandNotForgedByChain959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var init = MouseEvent.prototype.initMouseEvent;
function initArgs(type) {
  return [type, true, true, window, 0, 0, 0, 0, 0, false, false, false, false, 0, null];
}
class FakeMouse extends Event {}
Object.setPrototypeOf(FakeMouse.prototype, MouseEvent.prototype);
var fake = new FakeMouse("orig");
var threw = false;
try { init.apply(fake, initArgs("changed")); } catch (e) { threw = e instanceof TypeError; }
if (!threw || fake.type !== "orig") bad.push("fake threw=" + threw + " type=" + fake.type);

var savedWheel = Object.getPrototypeOf(WheelEvent.prototype);
Object.setPrototypeOf(WheelEvent.prototype, Event.prototype);
var wheel = new WheelEvent("w");
Object.setPrototypeOf(WheelEvent.prototype, savedWheel);
try { init.apply(wheel, initArgs("wheel2")); } catch (e) { bad.push("wheel threw " + e); }
if (wheel.type !== "wheel2") bad.push("wheel type=" + wheel.type);

function Unrelated() {}
var reflected = Reflect.construct(MouseEvent, ["r"], Unrelated);
try { init.apply(reflected, initArgs("r2")); } catch (e) { bad.push("reflect threw " + e); }
if (reflected.type !== "r2") bad.push("reflect type=" + reflected.type);
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// An object that merely inherits from a real event is not an event:
// the event state is matched against its owner, so init methods
// called on Object.create(event) throw instead of rewriting the real
// event through the inherited state, and dispatchEvent rejects such
// an object too (PR #963 review round 4, D-2).
func TestInheritedEventStateRejected959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var src = document.createEvent("Events");
var real = new Event("orig");
var fake = Object.create(real);
var threw = false;
try { src.initEvent.call(fake, "changed", true, true); }
catch (e) { threw = e instanceof TypeError; }
if (!threw || real.type !== "orig") bad.push("initEvent threw=" + threw + " realType=" + real.type);
threw = false;
try { Event.prototype.initEvent.call(fake, "changed2", true, true); }
catch (e) { threw = e instanceof TypeError; }
if (!threw || real.type !== "orig") bad.push("proto initEvent threw=" + threw + " realType=" + real.type);
var ran = false;
document.body.addEventListener("orig", function () { ran = true; });
threw = false;
try { document.body.dispatchEvent(fake); } catch (e) { threw = e instanceof TypeError; }
if (!threw || ran) bad.push("dispatch threw=" + threw + " ran=" + ran);
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// The MouseEvent brand is decided at creation by the identity of the
// prototype the constructor was given, so re-pointing a genuine
// MouseEvent subclass at Event.prototype after the instance exists
// does not take the brand away: MouseEvent.prototype.initMouseEvent
// called on the instance is not rejected by the brand check and sets
// type, bubbles, cancelable, coordinates and relatedTarget (regression
// guard for the creation-time brand, PR #963 review round 4, D-1).
func TestMouseBrandSurvivesSubclassProtoSwap959(t *testing.T) {
	ts := newTestSession(t, retarget959Doc)
	got := evalRetarget959(t, ts, `
var bad = [];
var related = document.getElementById("host2");
class RealMouse extends MouseEvent {}
var rm = new RealMouse("orig");
Object.setPrototypeOf(RealMouse.prototype, Event.prototype);
if (rm instanceof MouseEvent) bad.push("prototype swap did not take effect");
try {
  MouseEvent.prototype.initMouseEvent.call(rm, "changed", true, true, window, 0, 0, 0, 30, 40, false, false, false, false, 0, related);
} catch (e) { bad.push("threw " + e); }
if (rm.type !== "changed") bad.push("type=" + rm.type);
if (!rm.bubbles || !rm.cancelable) bad.push("bubbles=" + rm.bubbles + " cancelable=" + rm.cancelable);
if (rm.clientX !== 30 || rm.clientY !== 40) bad.push("client=" + rm.clientX + "," + rm.clientY);
if (rm.relatedTarget !== related) bad.push("relatedTarget not set");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
