//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #866 stage 4: the DOM Range API (document.createRange and the
// full AbstractRange / Range surface), including live boundary-point
// adjustment when the tree or character data changes.
func TestWPT866Range(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="root"><p id="p1">Hello, world</p><p id="p2">second</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); } }
var root = document.getElementById("root");
var p1 = document.getElementById("p1"), p2 = document.getElementById("p2");
var t1 = p1.firstChild, t2 = p2.firstChild;

// --- creation and initial state -------------------------------------
if (typeof document.createRange !== "function") bad.push("createRange-not-function");
if (typeof Range !== "function") bad.push("Range-global-not-function");
var r = document.createRange();
if (!(r instanceof Range)) bad.push("not-instanceof-Range");
eq("initial-startContainer", r.startContainer, document);
eq("initial-startOffset", r.startOffset, 0);
eq("initial-endContainer", r.endContainer, document);
eq("initial-collapsed", r.collapsed, true);
eq("constants", [Range.START_TO_START, Range.START_TO_END, Range.END_TO_END, Range.END_TO_START].join(","), "0,1,2,3");
eq("proto-constants", [r.START_TO_START, r.END_TO_START].join(","), "0,3");

// --- setStart / setEnd and validation --------------------------------
r.setStart(t1, 5);
eq("setStart-container", r.startContainer, t1);
eq("setStart-offset", r.startOffset, 5);
eq("setStart-end-follows", r.endOffset, 5); // end was before start: moved
r.setEnd(t1, 7);
eq("toString-part", r.toString(), ", ");
throws("setStart-oob", "IndexSizeError", function(){ r.setStart(t1, 99); });
throws("setStart-doctype", "InvalidNodeTypeError", function(){ r.setStart(document.implementation.createDocumentType("html", "", ""), 0); });
throws("setEnd-oob", "IndexSizeError", function(){ r.setEnd(root, 99); });

// Setting the start past the end collapses the end to the start, and
// vice versa.
r.setEnd(t2, 3);
r.setStart(t2, 5);
eq("start-past-end-end", r.endOffset, 5);
eq("start-past-end-collapsed", r.collapsed, true);
r.setStart(t1, 4); // start past end: both move to (t1, 4)
r.setEnd(t1, 2);   // end before start: start moves back to the end
eq("end-before-start-start", r.startOffset, 2);
eq("end-before-start-collapsed", r.collapsed, true);

// --- selectNode / selectNodeContents / Before / After ----------------
r.selectNode(p1);
eq("selectNode-start", r.startContainer, root);
eq("selectNode-startOffset", r.startOffset, 0);
eq("selectNode-endOffset", r.endOffset, 1);
eq("selectNode-toString", r.toString(), "Hello, world");
r.selectNodeContents(p1);
eq("selectNodeContents-start", r.startContainer, p1);
eq("selectNodeContents-endOffset", r.endOffset, 1);
r.setStartBefore(p2);
eq("setStartBefore-offset", r.startOffset, 1);
r.setEndAfter(p1);
eq("setEndAfter-offset", r.endOffset, 1);
eq("commonAncestor", r.commonAncestorContainer, root);
throws("selectNode-detached", "InvalidNodeTypeError", function(){ document.createRange().selectNode(document.createElement("x")); });

// --- collapse / cloneRange -------------------------------------------
r.selectNodeContents(root);
r.collapse(true);
eq("collapse-toStart", r.endContainer, r.startContainer);
eq("collapse-toStart-off", r.endOffset, r.startOffset);
r.setEnd(t2, 6);
var rc = r.cloneRange();
eq("cloneRange-start", rc.startContainer, r.startContainer);
eq("cloneRange-endOffset", rc.endOffset, 6);
rc.setStart(t2, 0);
eq("cloneRange-independent", r.startContainer === t2, false);
r.detach(); // no-op, must not throw

// --- boundary point comparison ---------------------------------------
r.selectNodeContents(root);
r.setStart(t1, 2); r.setEnd(t1, 8);
eq("comparePoint-before", r.comparePoint(t1, 0), -1);
eq("comparePoint-inside", r.comparePoint(t1, 5), 0);
eq("comparePoint-after", r.comparePoint(t2, 0), 1);
// Corrected in Issue #902: the DOM spec (and WPT Range-comparePoint)
// require a WrongDocumentError when the point's root differs from
// the range's root; the old expectation of -1 was wrong.
throws("comparePoint-other-doc", "WrongDocumentError", function(){ r.comparePoint(new Document(), 0); });
eq("isPointInRange-in", r.isPointInRange(t1, 8), true);
eq("isPointInRange-out", r.isPointInRange(t1, 9), false);
eq("intersectsNode-p1", r.intersectsNode(p1), true);
eq("intersectsNode-p2", r.intersectsNode(p2), false);
eq("intersectsNode-text", r.intersectsNode(t1), true);
var r2 = document.createRange();
r2.selectNode(p2);
eq("cbp-start-to-start", r.compareBoundaryPoints(Range.START_TO_START, r2), -1);
eq("cbp-end-to-end", r.compareBoundaryPoints(Range.END_TO_END, r2), -1);
eq("cbp-end-to-start", r.compareBoundaryPoints(Range.END_TO_START, r2), -1);
var r3 = document.createRange();
r3.setStart(t1, 2); r3.setEnd(t1, 3);
eq("cbp-equal-start", r.compareBoundaryPoints(Range.START_TO_START, r3), 0);
throws("cbp-bad-how", "NotSupportedError", function(){ r.compareBoundaryPoints(9, r2); });

// --- cloneContents / extractContents / deleteContents -----------------
r.selectNodeContents(root);
r.setStart(t1, 7); r.setEnd(t2, 3);
var frag = r.cloneContents();
eq("cloneContents-children", frag.childNodes.length, 2);
eq("cloneContents-first", frag.childNodes[0].textContent, "world");
eq("cloneContents-second", frag.childNodes[1].textContent, "sec");
eq("cloneContents-original-intact", p1.textContent + "|" + p2.textContent, "Hello, world|second");
var frag2 = r.extractContents();
eq("extractContents-first", frag2.childNodes[0].textContent, "world");
eq("extractContents-p1-after", p1.textContent, "Hello, ");
eq("extractContents-p2-after", p2.textContent, "ond");
eq("extractContents-range-collapsed", r.collapsed, true);
eq("extractContents-range-at", r.startContainer, root);
eq("extractContents-range-off", r.startOffset, 1);
r.selectNode(p2);
r.deleteContents();
eq("deleteContents-p2-gone", p2.parentNode, null);
eq("deleteContents-range", r.startContainer, root);
eq("deleteContents-range-off", r.startOffset, 1);

// CharacterData-only range: deleteContents replaces data in place.
// (t1 now holds "Hello, " after the extractContents test above.)
var rd = document.createRange();
rd.setStart(t1, 0); rd.setEnd(t1, 5);
rd.deleteContents();
eq("deleteContents-text", t1.data, ", ");
eq("deleteContents-text-node-kept", t1.parentNode, p1);

// --- insertNode / surroundContents ------------------------------------
var host = document.createElement("div");
var ht = document.createTextNode("Hello, world");
host.appendChild(ht);
root.appendChild(host);
var ri = document.createRange();
ri.setStart(ht, 5);
var b = document.createElement("b");
ri.insertNode(b);
eq("insertNode-parent", b.parentNode, host);
eq("insertNode-split-before", ht.data, "Hello");
eq("insertNode-split-after", b.nextSibling.data, ", world");
var sp1 = document.createElement("p"); sp1.textContent = "aaa";
var sp2 = document.createElement("p"); sp2.textContent = "bbb";
root.appendChild(sp1); root.appendChild(sp2);
throws("surroundContents-partial-element", "InvalidStateError", function(){
  var rs = document.createRange();
  rs.setStart(sp1.firstChild, 1); rs.setEnd(sp2.firstChild, 2);
  rs.surroundContents(document.createElement("i"));
});
throws("surroundContents-fragment-parent", "InvalidNodeTypeError", function(){
  var rs = document.createRange(); rs.selectNode(b);
  rs.surroundContents(document.createDocumentFragment());
});
var rs2 = document.createRange();
rs2.selectNode(b);
var wrap1 = document.createElement("u");
rs2.surroundContents(wrap1);
eq("surroundContents-parent", b.parentNode, wrap1);
eq("surroundContents-in-place", wrap1.parentNode, host);

// --- live adjustment: insertion and removal ---------------------------
var box = document.createElement("div");
var c1 = document.createElement("i"), c2 = document.createElement("i");
box.appendChild(c1); box.appendChild(c2);
var rl = document.createRange();
rl.setStart(box, 1); rl.setEnd(box, 2);
var np = document.createElement("p");
box.insertBefore(np, c2);
// Insert steps compare against the reference child's index: a
// boundary AT that index stays put (the new node lands after it),
// a boundary past it shifts by one.
eq("live-insert-start", rl.startOffset, 1);
eq("live-insert-end", rl.endOffset, 3);
box.removeChild(np);
eq("live-remove-shift-start", rl.startOffset, 1);
eq("live-remove-shift-end", rl.endOffset, 2);
rl.selectNodeContents(c1);
box.removeChild(c1);
eq("live-remove-desc-start", rl.startContainer, box);
eq("live-remove-desc-off", rl.startOffset, 0);
eq("live-remove-desc-end", rl.endContainer, box);

// --- live adjustment: replace data ------------------------------------
var host2 = document.createElement("div");
var t3 = document.createTextNode("abcdef");
host2.appendChild(t3);
var rr = document.createRange();
rr.setStart(t3, 2); rr.setEnd(t3, 5);
t3.deleteData(0, 3);
eq("live-replace-inside-start", rr.startOffset, 0);
eq("live-replace-inside-end", rr.endOffset, 2);
t3.insertData(0, "XY");
eq("live-insertdata-start", rr.startOffset, 0);
eq("live-insertdata-end", rr.endOffset, 4);
t3.data = "z";
eq("live-dataset-start", rr.startOffset, 0);
eq("live-dataset-end", rr.endOffset, 0);

// --- live adjustment: splitText ---------------------------------------
var t4 = document.createTextNode("Hello, world");
var holder = document.createElement("div");
holder.appendChild(t4);
var rsp = document.createRange();
rsp.setStart(holder, 0); rsp.setEnd(holder, 1);
var tail = t4.splitText(5);
eq("split-tail", tail.data, ", world");
eq("split-range-start-node", rsp.startContainer, holder);
eq("split-range-start-off", rsp.startOffset, 0);
eq("split-range-end-node", rsp.endContainer, holder);
eq("split-range-end-off", rsp.endOffset, 2);
eq("split-range-text", rsp.toString(), "Hello, world");
var rsp2 = document.createRange();
rsp2.setStart(t4, 0); rsp2.setEnd(t4, 12 - 7);
var tail2 = t4.splitText(2);
eq("split2-head", t4.data, "He");
eq("split2-tail", tail2.data, "llo");
eq("split2-range-end-in-tail", rsp2.endContainer, tail2);
eq("split2-range-end-off", rsp2.endOffset, 3);

// --- live adjustment: normalize ---------------------------------------
var df = document.createDocumentFragment();
var tn = document.createTextNode("Hello, world");
df.appendChild(tn);
var tn2 = tn.splitText(7);
var rn = document.createRange();
rn.selectNode(tn2);
df.normalize();
eq("normalize-merged", df.firstChild.data, "Hello, world");
eq("normalize-range-text", rn.toString(), "world");
eq("normalize-range-start-node", rn.startContainer, df.firstChild);
eq("normalize-range-start-off", rn.startOffset, 7);

// --- ranges on other documents ----------------------------------------
var xmlDoc = new DOMParser().parseFromString("<root><a>x</a></root>", "application/xml");
if (typeof xmlDoc.createRange !== "function") bad.push("xml-doc-createRange-missing");
var xr = xmlDoc.createRange();
xr.selectNodeContents(xmlDoc.documentElement);
eq("xml-range-toString", xr.toString(), "x");
var created = document.implementation.createHTMLDocument("t");
if (typeof created.createRange !== "function") bad.push("created-doc-createRange-missing");

// --- Selection still works with real ranges ---------------------------
var sel = document.getSelection();
sel.removeAllRanges();
var rsel = document.createRange();
rsel.selectNodeContents(p2);
sel.addRange(rsel);
eq("selection-rangeCount", sel.rangeCount, 1);
eq("selection-getRangeAt", sel.getRangeAt(0), rsel);

bad.join("\n");
`, "wpt866-range")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if !has {
		t.Fatal("eval returned no value")
	}
	if strings.TrimSpace(got) != "" {
		t.Errorf("range failures:\n%s", got)
	}
}

// Issue #902 stage 1: the boundary-condition order of comparePoint,
// isPointInRange and compareBoundaryPoints, per the DOM spec steps
// the WPT dom/ranges matrix files encode:
//   - comparePoint: root check (WrongDocumentError) comes before the
//     doctype check, which comes before the offset check.
//   - isPointInRange: a different root returns false before any of
//     the throwing checks.
//   - compareBoundaryPoints: `how` is converted per WebIDL
//     (unsigned short) before the supported-value check, which comes
//     before the root check.
func TestWPT902RangeCompare(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"><p id="p1">Hello, world</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); } }
var p1 = document.getElementById("p1");
var t1 = p1.firstChild;
var r = document.createRange();
r.setStart(t1, 2); r.setEnd(t1, 8);

// --- comparePoint: root check first ----------------------------------
var dd = document.createElement("div");
dd.appendChild(document.createTextNode("detached"));
throws("cp-detached-root", "WrongDocumentError", function(){ r.comparePoint(dd, 0); });
var fd = document.implementation.createHTMLDocument("f");
throws("cp-foreign-body", "WrongDocumentError", function(){ r.comparePoint(fd.body, 0); });
// A doctype that is its own root: the root check fires before the
// doctype check.
var dtFree = document.implementation.createDocumentType("html", "", "");
throws("cp-doctype-free-root-first", "WrongDocumentError", function(){ r.comparePoint(dtFree, 0); });
// The document's own doctype: doctype check before the offset check
// (offset 5 exceeds the doctype's length 0, yet InvalidNodeTypeError
// must win).
throws("cp-doctype-before-offset", "InvalidNodeTypeError", function(){ r.comparePoint(document.doctype, 5); });
throws("cp-doctype", "InvalidNodeTypeError", function(){ r.comparePoint(document.doctype, 0); });
throws("cp-oob", "IndexSizeError", function(){ r.comparePoint(t1, 99); });
eq("cp-before", r.comparePoint(t1, 0), -1);
eq("cp-inside", r.comparePoint(t1, 5), 0);
eq("cp-after", r.comparePoint(t1, 9), 1);

// --- isPointInRange: different root returns false, never throws ------
eq("ipr-detached-root", r.isPointInRange(dd, 0), false);
eq("ipr-doctype-free", r.isPointInRange(dtFree, 0), false);
eq("ipr-oob-other-root", r.isPointInRange(dd, 99), false);
throws("ipr-doctype", "InvalidNodeTypeError", function(){ r.isPointInRange(document.doctype, 0); });
throws("ipr-oob", "IndexSizeError", function(){ r.isPointInRange(t1, 99); });
eq("ipr-in", r.isPointInRange(t1, 8), true);
eq("ipr-out", r.isPointInRange(t1, 9), false);

// --- compareBoundaryPoints: WebIDL unsigned short conversion ---------
var r2 = document.createRange();
r2.setStart(t1, 2); r2.setEnd(t1, 3);
// Values converting to 0 (START_TO_START; the two starts are equal).
eq("cbp-nan", r.compareBoundaryPoints(NaN, r2), 0);
eq("cbp-inf", r.compareBoundaryPoints(Infinity, r2), 0);
eq("cbp-neg-inf", r.compareBoundaryPoints(-Infinity, r2), 0);
eq("cbp-65536", r.compareBoundaryPoints(65536, r2), 0);
eq("cbp-neg-65536", r.compareBoundaryPoints(-65536, r2), 0);
eq("cbp-half", r.compareBoundaryPoints(0.5, r2), 0);
eq("cbp-null", r.compareBoundaryPoints(null, r2), 0);
eq("cbp-undefined", r.compareBoundaryPoints(undefined, r2), 0);
eq("cbp-quasit", r.compareBoundaryPoints("quasit", r2), 0);
// Values converting to 1 (START_TO_END: this end (t1,8) vs r2's
// start (t1,2) is after).
eq("cbp-string1", r.compareBoundaryPoints("1", r2), 1);
eq("cbp-true", r.compareBoundaryPoints(true, r2), 1);
// Values converting outside 0..3 still throw NotSupportedError.
throws("cbp-neg1", "NotSupportedError", function(){ r.compareBoundaryPoints(-1, r2); });
throws("cbp-4", "NotSupportedError", function(){ r.compareBoundaryPoints(4, r2); });
// The how check precedes the root check; a valid how against a
// foreign range throws WrongDocumentError.
var fr = fd.createRange();
throws("cbp-badhow-foreign", "NotSupportedError", function(){ r.compareBoundaryPoints(4, fr); });
throws("cbp-foreign-root", "WrongDocumentError", function(){ r.compareBoundaryPoints(0, fr); });

bad.join("\n");
`, "wpt902-range-compare")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if !has {
		t.Fatal("eval returned no value")
	}
	if strings.TrimSpace(got) != "" {
		t.Errorf("range compare failures:\n%s", got)
	}
}
