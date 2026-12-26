//go:build asagao_js

package scripting

import (
	"testing"
)

// Tests for the imperative slot API (slot.assign) and the
// slotchange event (Issue #956). The evalSlot helpers follow the
// mutation-test pattern: mutations happen in one eval job and the
// assertions read the recorded globals in a later job, after the
// microtask checkpoint at the end of the first job has delivered
// any slotchange events.

const slot956Doc = `<html><body>
<div id="host"><div id="c1"></div><div id="c2"></div><div id="c3"></div></div>
<div id="other"></div>
</body></html>`

func evalSlot956(t *testing.T, ts *testSession, src string) string {
	t.Helper()
	got, _, err := ts.eval(src, "slot956-test")
	if err != nil {
		t.Fatalf("eval %q: %v (logs %s)", src, err, ts.logs.String())
	}
	return got
}

// attachShadow accepts slotAssignment, ShadowRoot.slotAssignment
// reports it, and an invalid value is a TypeError (WebIDL enum).
func TestSlotAssignmentProperty956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
function throws(f) { try { f(); } catch (e) { return e instanceof TypeError; } return false; }
var h1 = document.getElementById("host");
var r1 = h1.attachShadow({mode: "open", slotAssignment: "manual"});
if (r1.slotAssignment !== "manual") bad.push("manual=" + r1.slotAssignment);
var h2 = document.getElementById("other");
var r2 = h2.attachShadow({mode: "open"});
if (r2.slotAssignment !== "named") bad.push("default=" + r2.slotAssignment);
var h3 = document.createElement("div");
if (!throws(function () { h3.attachShadow({mode: "open", slotAssignment: "exceptional"}); })) {
  bad.push("invalid slotAssignment did not throw TypeError");
}
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// Manual assignment: assign() controls assignedNodes in argument
// order, assignedSlot follows, duplicates collapse to the first
// occurrence, and assign() with no arguments clears the slot.
func TestSlotAssignManualBasics956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot><slot id="s2"></slot>';
var s1 = root.querySelector("#s1"), s2 = root.querySelector("#s2");
var c1 = document.getElementById("c1"), c2 = document.getElementById("c2"), c3 = document.getElementById("c3");
function ids(nodes) { return nodes.map(function (n) { return n.id; }).join("+"); }
if (ids(s1.assignedNodes()) !== "") bad.push("pre=" + ids(s1.assignedNodes()));
s1.assign(c2, c3, c1);
if (ids(s1.assignedNodes()) !== "c2+c3+c1") bad.push("order=" + ids(s1.assignedNodes()));
if (ids(s1.assignedElements()) !== "c2+c3+c1") bad.push("elements=" + ids(s1.assignedElements()));
if (c1.assignedSlot !== s1 || c2.assignedSlot !== s1) bad.push("assignedSlot");
s1.assign(c1, c1, c2, c2);
if (ids(s1.assignedNodes()) !== "c1+c2") bad.push("dup=" + ids(s1.assignedNodes()));
// Put c3 back on s1 first, so the next step is a genuine
// cross-slot move through the manualOf bookkeeping (Review 6-2).
s1.assign(c3, c1, c2);
if (ids(s1.assignedNodes()) !== "c3+c1+c2") bad.push("reassign=" + ids(s1.assignedNodes()));
s2.assign(c3);
if (ids(s1.assignedNodes()) !== "c1+c2") bad.push("after-move=" + ids(s1.assignedNodes()));
if (c3.assignedSlot !== s2) bad.push("moved assignedSlot");
s1.assign();
if (ids(s1.assignedNodes()) !== "") bad.push("clear=" + ids(s1.assignedNodes()));
if (c1.assignedSlot !== null) bad.push("cleared assignedSlot");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// assign() validates its arguments: a sequence is not accepted in
// place of variadic nodes, and nodes that are neither Element nor
// Text throw a TypeError. Assigning a node that belongs to another
// host is allowed; it stays hidden until the node moves under this
// slot's host.
func TestSlotAssignValidation956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot>';
var s1 = root.querySelector("#s1");
var c1 = document.getElementById("c1"), c2 = document.getElementById("c2");
function throwsType(f) { try { f(); } catch (e) { return e instanceof TypeError; } return false; }
if (!throwsType(function () { s1.assign([c1, c2]); })) bad.push("sequence accepted");
if (!throwsType(function () { s1.assign([]); })) bad.push("empty sequence accepted");
if (!throwsType(function () { s1.assign(document.createComment("x")); })) bad.push("comment accepted");
if (!throwsType(function () { s1.assign(document.createDocumentFragment()); })) bad.push("fragment accepted");
var foreign = document.getElementById("other").appendChild(document.createElement("div"));
foreign.id = "fx";
s1.assign(c1, foreign, c2);
function ids(nodes) { return nodes.map(function (n) { return n.id; }).join("+"); }
if (ids(s1.assignedNodes()) !== "c1+c2") bad.push("foreign visible=" + ids(s1.assignedNodes()));
if (foreign.assignedSlot !== null) bad.push("foreign assignedSlot");
host.appendChild(foreign);
if (ids(s1.assignedNodes()) !== "c1+fx+c2") bad.push("after move=" + ids(s1.assignedNodes()));
if (foreign.assignedSlot !== s1) bad.push("moved assignedSlot");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// slotchange fires asynchronously when assign() changes a slot's
// assigned nodes: not synchronously, exactly once per checkpoint,
// not at all for a no-change assign, and on both slots when a node
// is reassigned from one to the other.
func TestSlotChangeOnAssign956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open", slotAssignment: "manual"});
root.innerHTML = '<slot id="s1"></slot><slot id="s2"></slot>';
var s1 = root.querySelector("#s1"), s2 = root.querySelector("#s2");
var c1 = document.getElementById("c1"), c2 = document.getElementById("c2");
window.__n1 = 0; window.__n2 = 0;
s1.addEventListener("slotchange", function () { window.__n1++; });
s2.addEventListener("slotchange", function () { window.__n2++; });
s1.assign(c1);
"sync=" + window.__n1`)
	if got != "sync=0" {
		t.Fatalf("slotchange fired synchronously: %q", got)
	}
	got = evalSlot956(t, ts, `"n1=" + window.__n1 + ",n2=" + window.__n2`)
	if got != "n1=1,n2=0" {
		t.Fatalf("after assign: %q", got)
	}
	// A no-change assign must not fire again.
	evalSlot956(t, ts, `
var root = document.getElementById("host").shadowRoot;
root.querySelector("#s1").assign(document.getElementById("c1"));`)
	got = evalSlot956(t, ts, `"n1=" + window.__n1`)
	if got != "n1=1" {
		t.Fatalf("no-change assign fired: %q", got)
	}
	// Reassigning c1 to s2 fires on both slots; clearing s2 fires.
	evalSlot956(t, ts, `
var root = document.getElementById("host").shadowRoot;
root.querySelector("#s2").assign(document.getElementById("c1"));`)
	got = evalSlot956(t, ts, `"n1=" + window.__n1 + ",n2=" + window.__n2`)
	if got != "n1=2,n2=1" {
		t.Fatalf("after reassign: %q", got)
	}
	evalSlot956(t, ts, `
var root = document.getElementById("host").shadowRoot;
root.querySelector("#s2").assign();`)
	got = evalSlot956(t, ts, `"n2=" + window.__n2`)
	if got != "n2=2" {
		t.Fatalf("after clear: %q", got)
	}
}

// In named mode, slotchange follows distribution changes from DOM
// mutations: appending or removing a host child, changing a
// child's slot attribute, and renaming the slot. Several changes
// inside one task are coalesced into one event.
func TestSlotChangeOnNamedMutations956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open"});
root.innerHTML = '<slot id="s1" name="named1"></slot>';
var s1 = root.querySelector("#s1");
window.__n = 0;
s1.addEventListener("slotchange", function () { window.__n++; });
var d = document.createElement("div");
d.setAttribute("slot", "named1");
host.appendChild(d);
// The second append must change s1's assignment too, or the
// coalescing assertion below proves nothing (Review 6-3).
var d2 = document.createElement("div");
d2.setAttribute("slot", "named1");
host.appendChild(d2);
"sync=" + window.__n`)
	if got != "sync=0" {
		t.Fatalf("slotchange fired synchronously: %q", got)
	}
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=1" {
		t.Fatalf("two appends must coalesce into one event: %q", got)
	}
	evalSlot956(t, ts, `
var host = document.getElementById("host");
host.querySelector("[slot=named1]").remove();`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=2" {
		t.Fatalf("removal must fire: %q", got)
	}
	evalSlot956(t, ts, `
var host = document.getElementById("host");
var c1 = document.getElementById("c1");
c1.setAttribute("slot", "named1");`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=3" {
		t.Fatalf("slot attribute change must fire: %q", got)
	}
	evalSlot956(t, ts, `
var root = document.getElementById("host").shadowRoot;
root.querySelector("#s1").setAttribute("name", "other-name");`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=4" {
		t.Fatalf("slot rename must fire: %q", got)
	}
}

// Changing a slot's fallback content signals a slot change even
// though its (non-flattened) assigned nodes stay empty.
func TestSlotChangeOnFallback956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	evalSlot956(t, ts, `
var host = document.getElementById("other");
var root = host.attachShadow({mode: "open"});
root.innerHTML = '<slot id="s1"><span id="fb">fallback</span></slot>';
var s1 = root.querySelector("#s1");
window.__n = 0;
s1.addEventListener("slotchange", function () { window.__n++; });
s1.appendChild(document.createElement("div"));`)
	got := evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=1" {
		t.Fatalf("fallback append must fire: %q", got)
	}
	evalSlot956(t, ts, `
var root = document.getElementById("other").shadowRoot;
root.querySelector("#fb").remove();`)
	got = evalSlot956(t, ts, `"n=" + window.__n`)
	if got != "n=2" {
		t.Fatalf("fallback removal must fire: %q", got)
	}
}

// Named distribution is first-slot-wins, and flatten expands
// assigned slots recursively.
func TestSlotDistributionFirstWinsFlatten956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open"});
root.innerHTML = '<slot id="a"></slot><slot id="b"></slot>';
var a = root.querySelector("#a"), b = root.querySelector("#b");
function ids(nodes) { return nodes.map(function (n) { return n.id; }).join("+"); }
if (ids(a.assignedNodes()) !== "c1+c2+c3") bad.push("first=" + ids(a.assignedNodes()));
if (ids(b.assignedNodes()) !== "") bad.push("second=" + ids(b.assignedNodes()));
a.remove();
if (ids(b.assignedNodes()) !== "c1+c2+c3") bad.push("after remove=" + ids(b.assignedNodes()));
// Flatten: an assigned node that is itself a slot element is
// replaced by that slot's own flattened assigned nodes.
var outerHost = document.createElement("div");
var outerChild = document.createElement("span"); outerChild.id = "leaf2";
outerHost.appendChild(outerChild);
var outerShadow = outerHost.attachShadow({mode: "open"});
var innerHost = document.createElement("div");
var outerSlot = document.createElement("slot");
var innerChild = document.createElement("b"); innerChild.id = "leaf3";
outerShadow.appendChild(innerHost);
innerHost.appendChild(outerSlot);
innerHost.appendChild(innerChild);
var innerShadow = innerHost.attachShadow({mode: "open"});
var innerSlot = document.createElement("slot");
innerShadow.appendChild(innerSlot);
var plain = innerSlot.assignedNodes();
if (plain.length !== 2 || plain[0] !== outerSlot || plain[1] !== innerChild) {
  bad.push("nested assigned=" + ids(plain));
}
if (ids(innerSlot.assignedNodes({flatten: true})) !== "leaf2+leaf3") {
  bad.push("nested flatten=" + ids(innerSlot.assignedNodes({flatten: true})));
}
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}

// assignedSlot returns null for slots in closed trees, and follows
// manual assignment in manual mode.
func TestAssignedSlotClosedManual956(t *testing.T) {
	ts := newTestSession(t, slot956Doc)
	got := evalSlot956(t, ts, `
var bad = [];
var host = document.getElementById("host");
var c1 = document.getElementById("c1");
var root = host.attachShadow({mode: "closed"});
root.innerHTML = '<slot id="s1"></slot>';
if (c1.assignedSlot !== null) bad.push("closed assignedSlot not null");
var host2 = document.getElementById("other");
var root2 = host2.attachShadow({mode: "open", slotAssignment: "manual"});
root2.innerHTML = '<slot id="s2"></slot>';
var kid = host2.appendChild(document.createElement("div"));
if (kid.assignedSlot !== null) bad.push("manual pre-assign not null");
root2.querySelector("#s2").assign(kid);
if (kid.assignedSlot !== root2.querySelector("#s2")) bad.push("manual assignedSlot");
bad.join(",")`)
	if got != "" {
		t.Errorf("failures: %s", got)
	}
}
