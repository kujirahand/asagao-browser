//go:build asagao_js

package scripting

import (
	"testing"
)

// Regression tests for the PR #960 review findings (Issue #956):
// MutationObserver delivery must take each observer's records at
// that observer's turn, from the pending-observer set fixed at the
// start of the notify round in creation order; slotchange follows
// effective assignment changes, and in a manual-mode root also
// changes to the manual assignment list; and cloned shadow trees
// must keep assignedNodes and assignedSlot consistent.

// (Review 1-1a) A record queued for a later observer by an earlier
// observer's callback is delivered to that observer in the same
// notify round: records are taken when the observer's turn comes,
// not all upfront.
func TestReview960CrossObserverDelivery(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__ob2Calls = [];
window.__mutated = false;
var parent = document.getElementById("parent");
var ob1 = new MutationObserver(function(records) {
  if (!window.__mutated) {
    window.__mutated = true;
    parent.appendChild(document.createElement("i"));
  }
});
var ob2 = new MutationObserver(function(records) {
  window.__ob2Calls.push(records.length);
});
ob1.observe(parent, { childList: true });
ob2.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `window.__ob2Calls.join(",")`)
	if got != "2" {
		t.Errorf("ob2 deliveries = %q, want one delivery of 2 records (the record added by ob1's callback must arrive in the same round)", got)
	}
}

// (Review 1-1b) disconnect() called on a later observer from an
// earlier observer's callback prevents that observer's callback:
// its records were not taken yet, so emptying them takes effect.
// The notify delivers in creation order (DOM 4.3), so the acting
// observer is created first here; with the records taken upfront
// instead of at each observer's turn, the disconnect would come
// too late and ob2 would still fire.
func TestReview960CallbackDisconnect(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__ob1Calls = 0;
window.__ob2Calls = 0;
var parent = document.getElementById("parent");
var ob1 = new MutationObserver(function(records) { window.__ob1Calls++; ob2.disconnect(); });
var ob2 = new MutationObserver(function(records) { window.__ob2Calls++; });
ob1.observe(parent, { childList: true });
ob2.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `"ob1=" + window.__ob1Calls + ",ob2=" + window.__ob2Calls`)
	if got != "ob1=1,ob2=0" {
		t.Errorf("callback counts = %q, want ob1=1,ob2=0 (ob1 fires; disconnect during its callback must suppress ob2's pending delivery)", got)
	}
}

// (Review 1-1b) takeRecords() called on a later observer from an
// earlier observer's callback returns its pending records and
// suppresses its callback. As in the disconnect test above, the
// acting observer is created first, since delivery follows
// creation order.
func TestReview960CallbackTakeRecords(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__taken = -1;
window.__ob2Calls = 0;
var parent = document.getElementById("parent");
var ob1 = new MutationObserver(function(records) {
  window.__taken = ob2.takeRecords().length;
});
var ob2 = new MutationObserver(function(records) { window.__ob2Calls++; });
ob1.observe(parent, { childList: true });
ob2.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `"taken=" + window.__taken + ",calls=" + window.__ob2Calls`)
	if got != "taken=1,calls=0" {
		t.Errorf("takeRecords during an earlier callback: %q, want taken=1,calls=0", got)
	}
}

// (Review 2-1) In a named-mode root, assign() records a manual
// list the named distribution never reads, so it must not fire
// slotchange. In a manual-mode root the manual list itself is
// what checkSlotSignals watches, so an assign() that changes it
// fires even before the node is a child of the host, and moving
// the node under the host fires again through the effective
// assignment.
func TestReview960NamedAssignNoSlotChange(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	// Setup in its own job: giving c1 a slot attribute is itself an
	// effective assignment change, whose slotchange is delivered at
	// this job's checkpoint, before any listener exists.
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open"});
root.innerHTML = '<slot id="s1" name="named1"></slot>';
document.getElementById("c1").setAttribute("slot", "named1");`)
	evalSlot956(t, ts, `
var s1 = document.getElementById("host").shadowRoot.querySelector("#s1");
window.__n = 0;
s1.addEventListener("slotchange", function () { window.__n++; });
// c1 is already effectively assigned by name; recording it in the
// manual list changes no effective assignment.
s1.assign(document.getElementById("c1"));`)
	got := evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=0" {
		t.Fatalf("named-mode assign with unchanged effective assignment fired slotchange: %q", got)
	}
	// Manual mode: assign() fires when the slot's manual list
	// changes (the behaviour WPT's cross-shadow-root test pins
	// down), even while the node is not yet a child of the host.
	evalSlot956(t, ts, `
var host2 = document.getElementById("other");
var root2 = host2.attachShadow({mode: "open", slotAssignment: "manual"});
root2.innerHTML = '<slot id="s2"></slot>';
var s2 = root2.querySelector("#s2");
window.__n2 = 0;
s2.addEventListener("slotchange", function () { window.__n2++; });
s2.assign(document.getElementById("c2"));`)
	got = evalSlot956(t, ts, `"n2=" + window.__n2`)
	if got != "n2=1" {
		t.Fatalf("manual assign did not fire slotchange: %q", got)
	}
	// Moving the node under the host changes the effective
	// assignment (find slottables) and fires again.
	evalSlot956(t, ts, `
document.getElementById("other").appendChild(document.getElementById("c2"));`)
	got = evalSlot956(t, ts, `"n2=" + window.__n2`)
	if got != "n2=2" {
		t.Fatalf("effective assignment change did not fire slotchange: %q", got)
	}
}

// (Review 2-1, WPT imperative-slot-api-cross-shadow-root) Moving a
// node between slots of different manual roots fires slotchange on
// both slots: the losing slot's effective assignment changes, and
// the gaining slot's manual list changes even though the node is
// not a child of its host. The setup assign runs in its own job,
// so its signal is delivered (to no listeners) before the
// listeners are registered: the counts below can only come from
// the move itself, which is what gives this test the power to
// catch a missing signal on the losing slot (Round 3, finding 4).
func TestReview960CrossRootAssignFiresBoth(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var hostX = document.getElementById("host");
var srX = hostX.attachShadow({mode: "open", slotAssignment: "manual"});
srX.innerHTML = '<slot id="a"></slot>';
var hostY = document.getElementById("other");
var srY = hostY.attachShadow({mode: "open", slotAssignment: "manual"});
srY.innerHTML = '<slot id="b"></slot>';
var slotA = srX.querySelector("#a"), slotB = srY.querySelector("#b");
var node = document.getElementById("c1");
window.__slotA = slotA; window.__slotB = slotB; window.__node = node;
slotA.assign(node);`)
	evalSlot956(t, ts, `
window.__a = 0; window.__b = 0;
window.__slotA.addEventListener("slotchange", function () { window.__a++; });
window.__slotB.addEventListener("slotchange", function () { window.__b++; });
window.__slotB.assign(window.__node);`)
	got := evalSlot956(t, ts, `"a=" + window.__a + ",b=" + window.__b`)
	if got != "a=1,b=1" {
		t.Errorf("cross-root assign: %q, want a=1,b=1", got)
	}
}

// (Review 3-2) A cloned host's slots must agree between
// assignedNodes() and assignedSlot: the clone does not inherit the
// original's manual assignment, so moving the original node under
// the clone's host must not make it appear in the clone slot's
// assignedNodes while its assignedSlot stays null.
func TestReview960CloneManualConsistency(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual", clonable: true});
root.innerHTML = '<slot id="s1"></slot>';
var s1 = root.querySelector("#s1");
var c1 = document.getElementById("c1");
s1.assign(c1);
var clone = host.cloneNode(true);
var croot = clone.shadowRoot;
var cs1 = croot.querySelector("#s1");
function has(nodes, n) { return nodes.indexOf(n) >= 0; }
if (c1.assignedSlot !== s1) bad.push("clone disturbed the original assignment");
if (cs1.assignedNodes().length !== 0) {
  bad.push("clone slot assignedNodes not empty: " + cs1.assignedNodes().length);
}
if (has(cs1.assignedNodes(), c1)) bad.push("clone slot lists original node before move");
// The clone's own copy of c1 is not manually assigned anywhere.
var cc1 = clone.querySelector("#c1");
if (cc1.assignedSlot !== null) bad.push("cloned child has an assignedSlot");
clone.appendChild(c1);
var listed = has(cs1.assignedNodes(), c1);
var slotted = c1.assignedSlot === cs1;
if (listed !== slotted) bad.push("inconsistent after move: listed=" + listed + ",assignedSlot=" + c1.assignedSlot);
// The original assignment is untouched by the clone.
if (c1.assignedSlot !== null && !listed) bad.push("moved node kept a stale slot");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// (Review 2-2) slotchange delivery follows the order slots were
// signalled in (the DOM's signal slot list), not tree order. The
// signal slots are a per-notify set: the second round must follow
// the second round's own signal order, not the order the slots
// happened to be signalled in for the first time in the session
// (Round 3, finding 1).
func TestReview960SlotChangeSignalOrder(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot><slot id="s2"></slot>';
var s1 = root.querySelector("#s1"), s2 = root.querySelector("#s2");
window.__s1 = s1; window.__s2 = s2;
window.__order = [];
s1.addEventListener("slotchange", function () { window.__order.push("s1"); });
s2.addEventListener("slotchange", function () { window.__order.push("s2"); });
// Signal s2 before s1 within one task.
s2.assign(document.getElementById("c2"));
s1.assign(document.getElementById("c1"));`)
	got := evalSlot956(t, ts, `window.__order.join("+")`)
	if got != "s2+s1" {
		t.Errorf("slotchange order = %q, want signal order s2+s1", got)
	}
	// Second round, signalled in the opposite order: s1 first
	// (its manual list changes), then s2 (cleared).
	evalSlot956(t, ts, `
window.__s1.assign(document.getElementById("c3"));
window.__s2.assign();`)
	got = evalSlot956(t, ts, `window.__order.join("+")`)
	if got != "s2+s1+s1+s2" {
		t.Errorf("slotchange order after round 2 = %q, want s2+s1+s1+s2 (each round follows its own signal order)", got)
	}
}

// (Review 3-3) "Find flattened slottables" yields slottables
// (elements and text nodes) only: a comment in a slot's fallback
// content is not a slottable, so it shows up in neither the
// flattened assignedNodes nor assignedElements.
func TestReview960AssignedElementsExcludesComment(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("other");
var root = host.attachShadow({mode: "open"});
root.innerHTML = '<slot id="s1"><!-- note --><span id="fb">x</span></slot>';
var s1 = root.querySelector("#s1");
var flat = s1.assignedNodes({flatten: true});
var els = s1.assignedElements({flatten: true});
if (flat.length !== 1 || flat[0].id !== "fb") {
  bad.push("flatten nodes=" + flat.map(function (n) { return n.nodeName; }).join("+"));
}
if (els.length !== 1 || els[0].id !== "fb") {
  bad.push("flatten elements=" + els.map(function (n) { return n.nodeName; }).join("+"));
}
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// (Round 3, finding 2a) An observer that was not pending when the
// notify round began must not be delivered in that round, even
// when an earlier observer's callback queues records for it: the
// DOM's notify mutation observers works from the pending-observer
// set fixed at the start of the round, so its delivery waits for
// the next round. Both notifies are microtasks and drain within
// one checkpoint, so the round boundary is observed from inside
// ob1's callback: a promise continuation queued there runs after
// this round's deliveries but before the next round's notify, and
// snapshots ob2's call count at that point.
func TestReview960NonPendingObserverNextRound(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__ob1Calls = 0;
window.__ob2Calls = 0;
window.__snap = -1;
var parent = document.getElementById("parent");
var other = document.getElementById("other");
var ob1 = new MutationObserver(function(records) {
  window.__ob1Calls++;
  Promise.resolve().then(function () { window.__snap = window.__ob2Calls; });
  other.appendChild(document.createElement("i"));
});
ob1.observe(parent, { childList: true });
var ob2 = new MutationObserver(function(records) { window.__ob2Calls++; });
ob2.observe(other, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `"ob1=" + window.__ob1Calls + ",snap=" + window.__snap + ",ob2=" + window.__ob2Calls`)
	if got != "ob1=1,snap=0,ob2=1" {
		t.Errorf("pending-set delivery: %q, want ob1=1,snap=0,ob2=1 (ob2 fires only in the next round, after the snapshot)", got)
	}
}

// (Round 3, finding 2b) The notify round delivers observers in
// creation order, not in the order they called observe().
func TestReview960CreationOrderDelivery(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__order = [];
var parent = document.getElementById("parent");
var obA = new MutationObserver(function(records) { window.__order.push("A"); });
var obB = new MutationObserver(function(records) { window.__order.push("B"); });
// Register in the opposite order of creation.
obB.observe(parent, { childList: true });
obA.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `window.__order.join("+")`)
	if got != "A+B" {
		t.Errorf("delivery order = %q, want creation order A+B", got)
	}
}

// (Review 2-3) A mutation at a host that lives inside another
// shadow tree re-evaluates the slots of both trees (noteSlotChange
// checks the target's own root context and the root of the tree
// containing it). Appending a <slot> element to the inner host
// makes that slot a member of the outer tree — where the outer
// host's child c1 is assigned to it by name — and at the same time
// a light child of the inner host, assigned to the inner tree's
// own slot: both slots must fire, each through a different root.
func TestReview960NestedShadowRootsReevaluated(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var r1 = host.attachShadow({mode: "open"});
r1.innerHTML = '<div id="h2"></div><slot id="plain" name="n2"></slot>';
var h2 = r1.querySelector("#h2");
var r2 = h2.attachShadow({mode: "open"});
r2.innerHTML = '<slot id="inner"></slot>';
window.__h2 = h2;
window.__inner = r2.querySelector("#inner");
window.__plain = r1.querySelector("#plain");
document.getElementById("c1").setAttribute("slot", "n1");`)
	evalSlot956(t, ts, `
window.__ns = 0; window.__ninner = 0; window.__nplain = 0;
window.__inner.addEventListener("slotchange", function () { window.__ninner++; });
window.__plain.addEventListener("slotchange", function () { window.__nplain++; });
var s = document.createElement("slot");
s.setAttribute("name", "n1");
s.addEventListener("slotchange", function () { window.__ns++; });
window.__h2.appendChild(s);`)
	got := evalSlot956(t, ts, `"s=" + window.__ns + ",inner=" + window.__ninner + ",plain=" + window.__nplain`)
	// inner fires twice: its own slotchange, plus the appended
	// slot's slotchange bubbling through its assigned slot (the
	// flattened-tree event path of Issue #959; verified by the
	// event targets inner and s). Before #959 the path followed
	// the parent chain only and inner saw just its own event.
	if got != "s=1,inner=2,plain=0" {
		t.Errorf("append slot to inner host: %q, want s=1,inner=2,plain=0 (both trees re-evaluated)", got)
	}
}

// (Round 3, WPT imperative-slot-api-slotchange "Signal a slot
// change should be done in tree order") One assign() that moves
// nodes off several slots of the same tree signals them in tree
// order: the DOM runs "assign slottables for a tree" in tree
// order, so the signal order comes from the tree, not from the
// order the moved nodes were listed in the assign() call (and not
// from the order the slots were first signalled in the session,
// which is what the setup assigns below would leave behind:
// they run s2 first, so a session-cumulative first-signal order
// would deliver s2 before s1 and fail this test on its own).
func TestReview960AssignSignalsInTreeOrder(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	// Setup in its own job: c2 on s2 first, then c1 on s1,
	// delivered (to no listeners) at this job's checkpoint.
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot><slot id="s2"></slot><slot id="s3"></slot>';
var s1 = root.querySelector("#s1"), s2 = root.querySelector("#s2"), s3 = root.querySelector("#s3");
window.__s1 = s1; window.__s2 = s2; window.__s3 = s3;
s2.assign(document.getElementById("c2"));
s1.assign(document.getElementById("c1"));`)
	evalSlot956(t, ts, `
window.__order = [];
window.__s1.addEventListener("slotchange", function () { window.__order.push("s1"); });
window.__s2.addEventListener("slotchange", function () { window.__order.push("s2"); });
window.__s3.addEventListener("slotchange", function () { window.__order.push("s3"); });
window.__s3.assign(document.getElementById("c2"), document.getElementById("c1"));`)
	got := evalSlot956(t, ts, `window.__order.join("+")`)
	if got != "s1+s2+s3" {
		t.Errorf("slotchange order = %q, want tree order s1+s2+s3", got)
	}
}

// (Review 2-1 boundary cases) In a manual root, slotchange
// follows the manual list itself: reordering nodes that are not
// children of the host still fires (the list changed), and
// clearing an assignment with assign() fires as well.
func TestReview960ManualListBoundarySignals(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var host = document.getElementById("other");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot>';
var s1 = root.querySelector("#s1");
window.__s1 = s1;
window.__n = 0;
s1.addEventListener("slotchange", function () { window.__n++; });
// Neither c1 nor c2 is a child of this host: the effective
// assignment stays empty throughout this test.
var c1 = document.getElementById("c1"), c2 = document.getElementById("c2");
window.__c1 = c1; window.__c2 = c2;
s1.assign(c1, c2);`)
	got := evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=1" {
		t.Fatalf("manual assign of non-children: %q, want n=1", got)
	}
	// Order-only change of the manual list.
	evalSlot956(t, ts, `window.__s1.assign(window.__c2, window.__c1);`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=2" {
		t.Fatalf("order-only manual change: %q, want n=2", got)
	}
	// assign() with no arguments clears the list and fires.
	evalSlot956(t, ts, `window.__s1.assign();`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=3" {
		t.Errorf("assign() clear: %q, want n=3", got)
	}
}

// (Round 4, finding 1) Adding a transient registration on its own
// must schedule the "notify mutation observers" microtask: the
// observer below watches subtree attributes only (no childList),
// so removing a child queues no record for it, but the removal
// still gives it a transient registration on the removed node,
// and an observer with transient registered observers is a
// pending mutation observer (DOM 4.3). The notify has to run at
// the next checkpoint to end that registration; otherwise the
// registration survives past the checkpoint and a change made to
// the removed node from a promise continuation queued after the
// removal is reported, which the spec does not allow (the
// transient registration ends at the first notify after the
// removal, before that continuation runs).
func TestReview960TransientOnlySchedulesNotify(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__seen = [];
var parent = document.getElementById("parent");
window.__kid = document.getElementById("kid");
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { window.__seen.push(r.type + ":" + (r.attributeName || "")); });
});
ob.observe(parent, { subtree: true, attributes: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var p = document.getElementById("parent");
p.removeChild(window.__kid);
Promise.resolve().then(function() { window.__kid.setAttribute("title", "late"); });
"done"`)
	got := evalMutation(t, ts, `window.__seen.join(",")`)
	if got != "" {
		t.Errorf("records after transient-only removal = %q, want none (the transient registration must end at the checkpoint the removal scheduled)", got)
	}
}

// (Round 4, finding 2) disconnect() must not remove the observer
// from the pending mutation observers: the DOM's disconnect steps
// (4.3.1) only empty the record queue and remove registrations.
// An observer that was pending, disconnects and re-observes
// before the notify therefore stays in the round's notify list,
// so a record an earlier observer's callback queues for it is
// taken at its own turn and delivered in the same round (the
// order A,P,B below), instead of the observer being dropped from
// the list and the record deferred to a later round (A,B,P).
func TestReview960DisconnectReobserveBeforeNotify(t *testing.T) {
	ts := newTestSession(t, `<html><body><div id="ta"></div><div id="tp"></div><div id="tb"></div></body></html>`)
	ts.run([]Script{{Name: "s", Source: `
window.__order = [];
var tA = document.getElementById("ta");
var tP = document.getElementById("tp");
var tB = document.getElementById("tb");
window.__tA = tA; window.__tP = tP; window.__tB = tB;
var A = new MutationObserver(function(records) {
  window.__order.push("A");
  window.__tP.appendChild(document.createElement("x"));
});
var P = new MutationObserver(function(records) { window.__order.push("P"); });
var B = new MutationObserver(function(records) { window.__order.push("B"); });
window.__P = P;
A.observe(tA, { childList: true });
P.observe(tP, { childList: true });
B.observe(tB, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
window.__tP.appendChild(document.createElement("i"));
window.__tA.appendChild(document.createElement("i"));
window.__tB.appendChild(document.createElement("i"));
window.__P.disconnect();
window.__P.observe(window.__tP, { childList: true });
"done"`)
	got := evalMutation(t, ts, `window.__order.join(",")`)
	if got != "A,P,B" {
		t.Errorf("delivery order = %q, want A,P,B (a disconnected + re-observed pending observer stays in the round's notify list)", got)
	}
}
