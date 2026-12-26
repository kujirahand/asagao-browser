//go:build asagao_js

package scripting

import (
	"testing"
)

// Regression tests for the PR #960 review findings (Issue #956):
// MutationObserver delivery must take each observer's records at
// that observer's turn, slotchange must follow effective assignment
// changes only, and cloned shadow trees must keep assignedNodes
// and assignedSlot consistent.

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
func TestReview960CallbackDisconnect(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__ob2Calls = 0;
var parent = document.getElementById("parent");
var ob2 = new MutationObserver(function(records) { window.__ob2Calls++; });
var ob1 = new MutationObserver(function(records) { ob2.disconnect(); });
ob1.observe(parent, { childList: true });
ob2.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("parent").appendChild(document.createElement("b"));
"done"`)
	got := evalMutation(t, ts, `"" + window.__ob2Calls`)
	if got != "0" {
		t.Errorf("ob2 calls = %q, want 0 (disconnect during an earlier callback must suppress the pending delivery)", got)
	}
}

// (Review 1-1b) takeRecords() called on a later observer from an
// earlier observer's callback returns its pending records and
// suppresses its callback.
func TestReview960CallbackTakeRecords(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__taken = -1;
window.__ob2Calls = 0;
var parent = document.getElementById("parent");
var ob2 = new MutationObserver(function(records) { window.__ob2Calls++; });
var ob1 = new MutationObserver(function(records) {
  window.__taken = ob2.takeRecords().length;
});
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

// (Review 2-1) slotchange follows the effective assignment only:
// assign() on a named-mode slot records a manual list the named
// distribution ignores, and assign() of a node that is not a child
// of a manual root's host changes nothing either, so neither may
// fire. An assign() that does change the effective assignment
// still fires.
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
// not a child of its host.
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
slotA.assign(node);
window.__a = 0; window.__b = 0;
slotA.addEventListener("slotchange", function () { window.__a++; });
slotB.addEventListener("slotchange", function () { window.__b++; });
slotB.assign(node);`)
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
// signalled in (the DOM's signal slot list), not tree order.
func TestReview960SlotChangeSignalOrder(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot><slot id="s2"></slot>';
var s1 = root.querySelector("#s1"), s2 = root.querySelector("#s2");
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
}

// (Review 3-3) assignedElements() returns elements only: a comment
// in a slot's fallback content shows up in flattened assignedNodes
// but must not leak into assignedElements.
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
if (flat.length !== 2) bad.push("flatten nodes=" + flat.length);
if (els.length !== 1 || els[0].id !== "fb") {
  bad.push("flatten elements=" + els.map(function (n) { return n.nodeName; }).join("+"));
}
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
