//go:build asagao_js

package scripting

import (
	"testing"
)

// MutationObserver tests (Issue #391). Each test runs a script in
// a test session and then performs the mutations through a second
// eval job: delivery happens at the microtask checkpoint at the
// end of that job, so the assertions read the state the callback
// recorded into globals.

const mutationDoc = `<html><body><div id="parent"><p id="kid">hello</p></div><div id="other"></div></body></html>`

func evalMutation(t *testing.T, ts *testSession, src string) string {
	t.Helper()
	got, _, err := ts.eval(src, "mutation-test")
	if err != nil {
		t.Fatalf("eval %q: %v (logs %s)", src, err, ts.logs.String())
	}
	return got
}

// (1)+(7): childList additions and removals are batched into one
// asynchronous delivery, with addedNodes / removedNodes / target
// and the sibling fields set; nothing is delivered synchronously.
func TestMutationObserverChildList(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var calls = [];
var ob = new MutationObserver(function(records, observer) {
  calls.push({ records: records, self: observer === ob });
});
var parent = document.getElementById("parent");
ob.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	got := evalMutation(t, ts, `
var kid = document.getElementById("kid");
var added = document.createElement("span");
added.id = "new";
parent.appendChild(added);
var syncCalls = calls.length;
parent.removeChild(kid);
"sync=" + syncCalls`)
	if got != "sync=0" {
		t.Fatalf("callback fired synchronously: %q", got)
	}
	got = evalMutation(t, ts, `
var r = calls[0].records;
[
  "calls=" + calls.length,
  "self=" + calls[0].self,
  "n=" + r.length,
  "t0=" + r[0].type + "/" + r[0].target.id + "/add=" + r[0].addedNodes.length +
    "/" + r[0].addedNodes[0].id + "/rem=" + r[0].removedNodes.length +
    "/prev=" + (r[0].previousSibling && r[0].previousSibling.id) +
    "/next=" + r[0].nextSibling,
  "t1=" + r[1].type + "/" + r[1].target.id + "/add=" + r[1].addedNodes.length +
    "/rem=" + r[1].removedNodes.length + "/" + r[1].removedNodes[0].id +
    "/prev=" + r[1].previousSibling + "/next=" + (r[1].nextSibling && r[1].nextSibling.id),
  "ns=" + r[0].attributeNamespace + "/an=" + r[0].attributeName + "/old=" + r[0].oldValue,
].join(" ")`)
	want := "calls=1 self=true n=2 " +
		"t0=childList/parent/add=1/new/rem=0/prev=kid/next=null " +
		"t1=childList/parent/add=0/rem=1/kid/prev=null/next=new " +
		"ns=null/an=null/old=null"
	if got != want {
		t.Errorf("childList delivery:\n got %q\nwant %q", got, want)
	}
}

// A document fragment insertion is one record for all its children.
func TestMutationObserverFragmentInsertion(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.addedNodes.map(function(n) { return n.tagName; }).join("+")); });
});
ob.observe(document.getElementById("other"), { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var frag = document.createDocumentFragment();
frag.appendChild(document.createElement("i"));
frag.appendChild(document.createElement("b"));
document.getElementById("other").appendChild(frag);
"done"`)
	// A fragment insertion is a single record whose addedNodes
	// are all the fragment's children (Sol review of #391).
	if got := evalMutation(t, ts, `seen.join(",")`); got != "I+B" {
		t.Errorf("fragment insertion records = %q, want %q", got, "I+B")
	}
}

// (2): attributes, honoring attributeFilter and attributeOldValue,
// through setAttribute, removeAttribute, classList, dataset and
// the style object.
func TestMutationObserverAttributes(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) {
    seen.push(r.type + ":" + r.attributeName + "=" + r.oldValue);
  });
});
var el = document.getElementById("other");
el.setAttribute("title", "one");
ob.observe(el, { attributes: true, attributeFilter: ["title", "class", "data-x", "style"], attributeOldValue: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var el = document.getElementById("other");
el.setAttribute("title", "two");
el.setAttribute("id", "renamed");
el.removeAttribute("title");
el.classList.add("big");
el.dataset.x = "1";
el.style.display = "none";
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "attributes:title=one,attributes:title=two,attributes:class=null," +
		"attributes:data-x=null,attributes:style=null"
	if got != want {
		t.Errorf("attribute records:\n got %q\nwant %q", got, want)
	}
}

// (3): characterData on a text node, with the old value; an
// element's textContent change is a childList record instead.
func TestMutationObserverCharacterData(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var kid = document.getElementById("kid");
var text = kid.childNodes[0];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) {
    seen.push(r.type + "@" + (r.target.id || r.target.nodeName) + "=" + r.oldValue +
      "/add=" + r.addedNodes.length + "/rem=" + r.removedNodes.length);
  });
});
ob.observe(text, { characterData: true, characterDataOldValue: true });
ob.observe(kid, { childList: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
document.getElementById("kid").childNodes[0].textContent = "world";
document.getElementById("kid").textContent = "replaced";
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "characterData@#text=hello/add=0/rem=0,childList@kid=null/add=1/rem=1"
	if got != want {
		t.Errorf("characterData records:\n got %q\nwant %q", got, want)
	}
}

// (4): subtree observation reports descendant changes with the
// actual mutated node as the record target; innerHTML replacement
// is one childList record with all old and new children.
func TestMutationObserverSubtreeAndInnerHTML(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) {
    seen.push(r.type + "@" + (r.target.id || r.target.tagName) +
      "/add=" + r.addedNodes.length + "/rem=" + r.removedNodes.length);
  });
});
ob.observe(document.getElementById("parent"), { childList: true, attributes: true, subtree: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var kid = document.getElementById("kid");
kid.setAttribute("title", "deep");
kid.appendChild(document.createElement("em"));
document.getElementById("parent").innerHTML = "<span>a</span><span>b</span>";
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "attributes@kid/add=0/rem=0,childList@kid/add=1/rem=0,childList@parent/add=2/rem=1"
	if got != want {
		t.Errorf("subtree records:\n got %q\nwant %q", got, want)
	}
}

// (5): after disconnect, no records are delivered; disconnect also
// discards records that were pending.
func TestMutationObserverDisconnect(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var calls = 0;
var ob = new MutationObserver(function() { calls++; });
var parent = document.getElementById("parent");
ob.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	got := evalMutation(t, ts, `
parent.appendChild(document.createElement("i"));
ob.disconnect();
parent.appendChild(document.createElement("b"));
"calls=" + calls`)
	if got != "calls=0" {
		t.Errorf("disconnect: %q, want calls=0", got)
	}
	// The first eval reads calls before its own microtask checkpoint,
	// so read again after it: a delivery that disconnect failed to
	// discard would have fired by now.
	if got := evalMutation(t, ts, `"calls=" + calls`); got != "calls=0" {
		t.Errorf("disconnect after checkpoint: %q, want calls=0", got)
	}
}

// (6): takeRecords returns the pending records and empties the
// queue, so the callback is not invoked for them afterwards.
func TestMutationObserverTakeRecords(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var calls = 0;
var taken = null;
var ob = new MutationObserver(function() { calls++; });
var parent = document.getElementById("parent");
ob.observe(parent, { childList: true });
`}})
	ts.waitJob(t)
	got := evalMutation(t, ts, `
var el = document.createElement("u");
parent.appendChild(el);
taken = ob.takeRecords();
"taken=" + taken.length + "/" + taken[0].type + "/" + taken[0].addedNodes[0].tagName +
  "/again=" + ob.takeRecords().length`)
	if got != "taken=1/childList/U/again=0" {
		t.Fatalf("takeRecords: %q", got)
	}
	if got := evalMutation(t, ts, `"calls=" + calls`); got != "calls=0" {
		t.Errorf("callback after takeRecords: %q, want calls=0", got)
	}
}

// Re-observing the same target replaces the registration, and the
// constructor and observe validate their arguments.
func TestMutationObserverReplaceAndValidation(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.type); });
});
var el = document.getElementById("other");
ob.observe(el, { childList: true });
ob.observe(el, { attributes: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var el = document.getElementById("other");
el.appendChild(document.createElement("i"));
el.setAttribute("title", "x");
"done"`)
	if got := evalMutation(t, ts, `seen.join(",")`); got != "attributes" {
		t.Errorf("replaced registration records = %q, want %q", got, "attributes")
	}
	got := evalMutation(t, ts, `
var out = [];
try { new MutationObserver(42); out.push("ctor-ok"); } catch (e) { out.push(e.name); }
try { ob.observe(el, {}); out.push("observe-ok"); } catch (e) { out.push(e.name); }
try { ob.observe(el); out.push("noopts-ok"); } catch (e) { out.push(e.name); }
out.join(",")`)
	if got != "TypeError,TypeError,TypeError" {
		t.Errorf("validation = %q, want TypeError,TypeError,TypeError", got)
	}
	// attributeOldValue alone implies attributes (spec default).
	got = evalMutation(t, ts, `
seen = [];
ob.observe(el, { attributeOldValue: true });
el.setAttribute("title", "y");
"queued"`)
	if got != "queued" {
		t.Fatalf("implied attributes eval: %q", got)
	}
	if got := evalMutation(t, ts, `seen.join(",")`); got != "attributes" {
		t.Errorf("attributeOldValue-implied records = %q, want attributes", got)
	}
}

// Sol review of #391: with two matching registrations, oldValue
// comes from the registration that asked for it, not from the
// first one registered; an explicit false contradicting
// attributeOldValue is a TypeError.
func TestMutationObserverOldValueAcrossRegistrations(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.attributeName + "=" + r.oldValue); });
});
var parent = document.getElementById("parent");
var kid = document.getElementById("kid");
kid.setAttribute("title", "before");
ob.observe(parent, { subtree: true, attributes: true });
ob.observe(kid, { attributes: true, attributeOldValue: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `document.getElementById("kid").setAttribute("title", "after"); "done"`)
	if got := evalMutation(t, ts, `seen.join(",")`); got != "title=before" {
		t.Errorf("oldValue across registrations = %q, want %q", got, "title=before")
	}
	got := evalMutation(t, ts, `
var out = [];
try { ob.observe(kid, { childList: true, attributes: false, attributeOldValue: true }); out.push("ok"); } catch (e) { out.push(e.name); }
try { ob.observe(kid, { childList: true, characterData: false, characterDataOldValue: true }); out.push("ok"); } catch (e) { out.push(e.name); }
out.join(",")`)
	if got != "TypeError,TypeError" {
		t.Errorf("contradictory options = %q, want TypeError,TypeError", got)
	}
}

// Sol review of #391: a node removed from an observed subtree is
// still reported when it changes before the delivery checkpoint
// (transient registered observers), and stops being reported
// after that delivery.
func TestMutationObserverTransientRemovedNode(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.type + ":" + (r.attributeName || "") + "@" + r.target.id); });
});
var parent = document.getElementById("parent");
ob.observe(parent, { subtree: true, childList: true, attributes: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var kid = document.getElementById("kid");
parent.removeChild(kid);
kid.setAttribute("title", "gone");
"done"`)
	if got := evalMutation(t, ts, `seen.join(",")`); got != "childList:@parent,attributes:title@kid" {
		t.Errorf("transient records = %q, want %q", got, "childList:@parent,attributes:title@kid")
	}
	// After the delivery the transient registration is gone. A
	// second session holds the removed node in a global so it can
	// be mutated after its removal was delivered.
	ts2 := newTestSession(t, mutationDoc)
	ts2.run([]Script{{Name: "s", Source: `
var seen2 = [];
var held = null;
var ob2 = new MutationObserver(function(records) {
  records.forEach(function(r) { seen2.push(r.type); });
});
var parent2 = document.getElementById("parent");
held = document.getElementById("kid");
ob2.observe(parent2, { subtree: true, childList: true, attributes: true });
`}})
	ts2.waitJob(t)
	evalMutation(t, ts2, `
var p = document.getElementById("parent");
p.removeChild(held);
"done"`)
	evalMutation(t, ts2, `held.setAttribute("title", "after-delivery"); "done"`)
	if got := evalMutation(t, ts2, `seen2.join(",")`); got != "childList" {
		t.Errorf("post-delivery transient records = %q, want only the removal %q", got, "childList")
	}
}

// Element.toggleAttribute (Issue #500): toggle, force (including an
// explicit undefined), lowercase names and attribute mutation records.
func TestToggleAttribute(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.type + ":" + r.attributeName); });
});
var el = document.getElementById("kid");
ob.observe(el, { attributes: true });
`}})
	ts.waitJob(t)
	got := evalMutation(t, ts, `
var out = [];
out.push(el.toggleAttribute("hidden"));
out.push(JSON.stringify(el.getAttribute("hidden")));
out.push(el.toggleAttribute("hidden"));
out.push(el.hasAttribute("hidden"));
out.push(el.toggleAttribute("hidden", true));
out.push(el.toggleAttribute("hidden", true));
out.push(el.toggleAttribute("hidden", false));
out.push(el.toggleAttribute("hidden", false));
out.push(el.toggleAttribute("hidden", undefined));
out.push(el.toggleAttribute("hidden", undefined));
out.push(el.toggleAttribute("DATA-X"));
out.push(el.hasAttribute("data-x"));
out.push(el.toggleAttribute("hidden", 1));
out.push(el.toggleAttribute("hidden", 0));
out.push(el.toggleAttribute("hidden", null));
out.join(",")`)
	want := `true,"",false,false,true,true,false,false,true,false,true,true,true,false,false`
	if got != want {
		t.Errorf("toggleAttribute results:\n got %q\nwant %q", got, want)
	}
	got = evalMutation(t, ts, `seen.join(",")`)
	want = "attributes:hidden,attributes:hidden,attributes:hidden,attributes:hidden,attributes:hidden,attributes:hidden,attributes:data-x,attributes:hidden,attributes:hidden"
	if got != want {
		t.Errorf("mutation records:\n got %q\nwant %q", got, want)
	}
}
