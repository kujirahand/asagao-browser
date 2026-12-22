//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #866, stage 5: MutationObserver record details — records
// are queued for spec-visible no-op writes (same-value attribute
// and characterData writes), delivery is a real microtask ordered
// with promise jobs, childList mutations that the spec performs
// as one operation (fragment insertion, replaceChild,
// replaceChildren) produce one combined record, observe() option
// implication is presence-based, and records are MutationRecord
// instances.
func TestWPT866Mutation(t *testing.T) {
	ts := newTestSession(t, mutationDoc)
	ts.run([]Script{{Name: "s", Source: `
window.__m = {};
function fmtRecs(all) {
  return all.map(function(d) {
    return d.map(function(r) {
      return r.type + ":add" + r.addedNodes.length + "/rem" + r.removedNodes.length;
    }).join(",");
  }).join("|");
}
`}})
	ts.waitJob(t)

	// --- A: no-op attribute writes still queue records ---
	got := evalMutation(t, ts, `
var el = document.createElement("div");
el.setAttribute("id", "n02");
var recs = [];
var mo = new MutationObserver(function(r) { recs.push(r); });
mo.observe(el, { attributes: true, attributeOldValue: true });
el.setAttribute("id", "n02");
el.classList.add("x");
el.classList.add("x");
el.classList.replace("x", "x");
window.__m.a = recs;
"done"`)
	if got != "done" {
		t.Fatalf("setup A: %q", got)
	}
	got = evalMutation(t, ts, `
var d = window.__m.a;
"d=" + d.length + " n=" + (d.length ? d[0].length : -1) +
  " old0=" + (d.length && d[0].length ? d[0][0].oldValue : "?") +
  " name0=" + (d.length && d[0].length ? d[0][0].attributeName : "?")`)
	if want := "d=1 n=4 old0=n02 name0=id"; got != want {
		t.Errorf("same-value attribute writes: got %q want %q", got, want)
	}

	// --- A: no-op characterData writes still queue records ---
	got = evalMutation(t, ts, `
var c = document.createComment("data");
var recs = [];
var mo = new MutationObserver(function(r) { recs.push(r); });
mo.observe(c, { characterData: true, characterDataOldValue: true });
c.data = "data";
c.deleteData(0, 0);
c.replaceData(0, 0, "");
window.__m.cd = recs;
"done"`)
	if got != "done" {
		t.Fatalf("setup A2: %q", got)
	}
	got = evalMutation(t, ts, `
var d = window.__m.cd;
"d=" + d.length + " n=" + (d.length ? d[0].length : -1) +
  " olds=" + (d.length ? d[0].map(function(r) { return r.oldValue; }).join(",") : "?")`)
	if want := "d=1 n=3 olds=data,data,data"; got != want {
		t.Errorf("no-op characterData writes: got %q want %q", got, want)
	}

	// --- B: delivery is ordered with promise jobs ---
	got = evalMutation(t, ts, `
var called = 0;
var div1 = document.createElement("div");
document.body.appendChild(div1);
var m2 = new MutationObserver(function() { called++; });
m2.observe(div1, { attributes: true });
div1.setAttribute("data-test", "test");
Promise.resolve().then(function() { window.__m.calledAtThen = called; });
"queued"`)
	if got != "queued" {
		t.Fatalf("setup B: %q", got)
	}
	got = evalMutation(t, ts, `"calledAtThen=" + window.__m.calledAtThen`)
	if want := "calledAtThen=1"; got != want {
		t.Errorf("delivery before promise continuation: got %q want %q", got, want)
	}

	// --- B: two observers across awaits see one record each ---
	got = evalMutation(t, ts, `
window.__m.seq = [];
(async function() {
  var el = document.createElement("div");
  var m = new MutationObserver(function(records) { window.__m.seq.push("cb1 n=" + records.length); m.disconnect(); });
  m.observe(el, { childList: true });
  el.textContent = "foo";
  await Promise.resolve();
  window.__m.seq.push("after-await1");
  var m2 = new MutationObserver(function(records) { window.__m.seq.push("cb2 n=" + records.length); m2.disconnect(); });
  m2.observe(el, { childList: true });
  el.textContent = "foo";
  await Promise.resolve();
  window.__m.seq.push("after-await2");
})();
"started"`)
	if got != "started" {
		t.Fatalf("setup B2: %q", got)
	}
	got = evalMutation(t, ts, `window.__m.seq.join(",")`)
	if want := "cb1 n=1,after-await1,cb2 n=1,after-await2"; got != want {
		t.Errorf("await sequence: got %q want %q", got, want)
	}

	// --- C: fragment insertion queues one record on the fragment ---
	got = evalMutation(t, ts, `
var frag = document.createDocumentFragment();
frag.appendChild(document.createElement("i"));
frag.appendChild(document.createElement("b"));
var recs = [];
var mo = new MutationObserver(function(r) { recs.push(r); });
mo.observe(frag, { childList: true });
var host = document.createElement("div");
host.appendChild(frag);
window.__m.frag = recs;
"done"`)
	if got != "done" {
		t.Fatalf("setup C1: %q", got)
	}
	got = evalMutation(t, ts, `
var d = window.__m.frag;
"fmt=" + fmtRecs(d) + " prev=" + (d.length && d[0].length ? d[0][0].previousSibling : "?") +
  " next=" + (d.length && d[0].length ? d[0][0].nextSibling : "?")`)
	if want := "fmt=childList:add0/rem2 prev=null next=null"; got != want {
		t.Errorf("fragment insertion record: got %q want %q", got, want)
	}

	// --- C: replaceChild queues one combined record ---
	got = evalMutation(t, ts, `
var p1 = document.createElement("p");
var a1 = document.createElement("a1");
p1.appendChild(a1);
var newn = document.createElement("new");
var r1 = [];
var o1 = new MutationObserver(function(r) { r1.push(r); });
o1.observe(p1, { childList: true });
p1.replaceChild(newn, a1);
var p2 = document.createElement("p");
var b1 = document.createElement("b1");
var b2 = document.createElement("b2");
p2.append(b1, b2);
var r2 = [];
var o2 = new MutationObserver(function(r) { r2.push(r); });
o2.observe(p2, { childList: true });
p2.replaceChild(b2, b1);
var p3 = document.createElement("p");
var x = document.createElement("span");
p3.appendChild(x);
var r3 = [];
var o3 = new MutationObserver(function(r) { r3.push(r); });
o3.observe(p3, { childList: true });
p3.replaceChild(x, x);
window.__m.r1 = r1; window.__m.r2 = r2; window.__m.r3 = r3;
window.__m.p3ok = p3.firstChild === x;
"done"`)
	if got != "done" {
		t.Fatalf("setup C2: %q", got)
	}
	got = evalMutation(t, ts, `
"r1=" + fmtRecs(window.__m.r1) + " r2=" + fmtRecs(window.__m.r2) +
  " r2prev=" + (window.__m.r2.length && window.__m.r2[0].length ? window.__m.r2[0][0].previousSibling.tagName : "?") +
  " r3=" + fmtRecs(window.__m.r3) + " p3ok=" + window.__m.p3ok`)
	want := "r1=childList:add1/rem1 r2=childList:add0/rem1,childList:add1/rem1 r2prev=B1 r3=childList:add0/rem1,childList:add1/rem0 p3ok=true"
	if got != want {
		t.Errorf("replaceChild records: got %q want %q", got, want)
	}

	// --- C: replaceChildren is one replace-all record ---
	got = evalMutation(t, ts, `
var prev = document.createElement("div");
var ins1 = document.createElement("test1");
var ins2 = document.createElement("test2");
prev.append(ins1, ins2);
var par = document.createElement("div");
par.append(document.createElement("test3"), document.createElement("test4"));
var prevRecs = [], parRecs = [];
var po = new MutationObserver(function(r) { prevRecs.push(r); });
po.observe(prev, { childList: true });
var oo = new MutationObserver(function(r) { parRecs.push(r); });
oo.observe(par, { childList: true });
par.replaceChildren(...prev.children);
var solo = document.createElement("div");
var only = document.createElement("only");
solo.appendChild(only);
var soloRecs = [];
var so = new MutationObserver(function(r) { soloRecs.push(r); });
so.observe(solo, { childList: true });
solo.replaceChildren(only);
window.__m.prev = prevRecs; window.__m.par = parRecs; window.__m.solo = soloRecs;
"done"`)
	if got != "done" {
		t.Fatalf("setup C3: %q", got)
	}
	got = evalMutation(t, ts, `
"prev=" + fmtRecs(window.__m.prev) + " par=" + fmtRecs(window.__m.par) + " solo=" + fmtRecs(window.__m.solo)`)
	want = "prev=childList:add0/rem1,childList:add0/rem1 par=childList:add2/rem2 solo=childList:add1/rem1"
	if got != want {
		t.Errorf("replaceChildren records: got %q want %q", got, want)
	}

	// --- D: oldValue options imply their type by presence ---
	got = evalMutation(t, ts, `
var out = [];
var mo = new MutationObserver(function() {});
var t1 = document.createElement("div");
try { mo.observe(t1, { attributeOldValue: false }); out.push("aov-ok"); } catch (e) { out.push("aov-throw"); }
try { mo.observe(t1, { characterDataOldValue: false }); out.push("cdov-ok"); } catch (e) { out.push("cdov-throw"); }
var recs = [];
var mo2 = new MutationObserver(function(r) { recs.push(r); });
var t2 = document.createElement("div");
mo2.observe(t2, { attributeOldValue: false });
t2.setAttribute("k", "v");
var tn = document.createTextNode("abc");
var mo3 = new MutationObserver(function(r) { recs.push(r); });
mo3.observe(tn, { characterDataOldValue: false });
tn.data = "abd";
window.__m.dOut = out; window.__m.dRecs = recs;
"out=" + out.join(",")`)
	if want := "out=aov-ok,cdov-ok"; got != want {
		t.Errorf("presence implication: got %q want %q", got, want)
	}
	got = evalMutation(t, ts, `
var d = window.__m.dRecs;
"n=" + d.length + " types=" + d.map(function(x) { return x.map(function(r) { return r.type + "/" + r.oldValue; }).join(","); }).join("|")`)
	if want := "n=2 types=attributes/null|characterData/null"; got != want {
		t.Errorf("implied observation delivers without oldValue: got %q want %q", got, want)
	}

	// --- E: records are MutationRecord instances ---
	got = evalMutation(t, ts, `
var out = [];
var t3 = document.createElement("div");
var mo = new MutationObserver(function(records) {
  out.push("inst=" + (records[0] instanceof MutationRecord));
  out.push("tag=" + Object.prototype.toString.call(records[0]));
});
mo.observe(t3, { childList: true });
t3.appendChild(document.createElement("i"));
try { new MutationRecord(); out.push("ctor-ok"); } catch (e) { out.push("ctor-" + e.name); }
out.push("typeof=" + typeof MutationRecord);
window.__m.eOut = out;
"done"`)
	if got != "done" {
		t.Fatalf("setup E: %q", got)
	}
	got = evalMutation(t, ts, `window.__m.eOut.join(",")`)
	if want := "ctor-TypeError,typeof=function,inst=true,tag=[object MutationRecord]"; got != want {
		t.Errorf("MutationRecord global: got %q want %q", got, want)
	}
}
