//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #860: document.createNodeIterator / NodeIterator.
func TestNodeIterator860(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="root"><p id="p1">one<b id="b1">bold</b></p>mid<span id="s1">two</span><!--c--></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function label(n){ return n === null ? "null" : (n.nodeType === 3 ? "#text:" + n.textContent : n.nodeName); }
function collect(it){ var out=[]; var n; while ((n = it.nextNode()) !== null) out.push(label(n)); return out; }
var root = document.getElementById("root");
if (typeof document.createNodeIterator !== "function") bad.push("createNodeIterator-not-function");
if (typeof NodeIterator !== "function") bad.push("NodeIterator-global-not-function");

// Initial state: reference is root, pointer before it.
var it = document.createNodeIterator(root);
if (it.root !== root) bad.push("root-prop");
eq("default-whatToShow", it.whatToShow, 4294967295);
if (it.filter !== null) bad.push("filter-prop-not-null");
if (it.referenceNode !== root) bad.push("reference-initial-not-root");
eq("pointer-initial", it.pointerBeforeReferenceNode, true);
eq("previous-at-start", it.previousNode(), null);

// Full forward walk (SHOW_ALL by default), root first, flat tree order.
eq("all", collect(it).join(","), "DIV,P,#text:one,B,#text:bold,#text:mid,SPAN,#text:two,#comment");
eq("next-after-end", it.nextNode(), null);
if (it.referenceNode === root) bad.push("reference-after-end-is-root");
eq("pointer-after-end", it.pointerBeforeReferenceNode, false);
// Walking back returns the same nodes in reverse, root last.
var back = [];
var bn;
while ((bn = it.previousNode()) !== null) back.push(label(bn));
eq("back", back.join(","), "#comment,#text:two,SPAN,#text:mid,#text:bold,B,#text:one,P,DIV");
eq("pointer-after-full-back", it.pointerBeforeReferenceNode, true);
if (it.referenceNode !== root) bad.push("reference-after-back-not-root");
eq("previous-after-start", it.previousNode(), null);
eq("next-again", label(it.nextNode()), "DIV");

// SHOW_ELEMENT only.
var ie = document.createNodeIterator(root, NodeFilter.SHOW_ELEMENT);
eq("elements", collect(ie).join(","), "DIV,P,B,SPAN");
eq("whatToShow-element", ie.whatToShow, 1);
// SHOW_TEXT only.
var itx = document.createNodeIterator(root, NodeFilter.SHOW_TEXT);
eq("texts", collect(itx).join(","), "#text:one,#text:bold,#text:mid,#text:two");

// Function filter: REJECT the <p>; a NodeIterator still descends into
// it (reject and skip are equivalent for iterators).
var ifr = document.createNodeIterator(root, NodeFilter.SHOW_ALL, function(n){ return n.nodeName === "P" ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT; });
eq("filter-fn-reject-p", collect(ifr).join(","), "DIV,#text:one,B,#text:bold,#text:mid,SPAN,#text:two,#comment");
if (typeof ifr.filter !== "function") bad.push("filter-prop-not-function");
// Object filter: SKIP the <span>.
var ifo = document.createNodeIterator(root, NodeFilter.SHOW_ALL, { acceptNode: function(n){ return n.nodeName === "SPAN" ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT; } });
eq("filter-obj-skip-span", collect(ifo).join(","), "DIV,P,#text:one,B,#text:bold,#text:mid,#text:two,#comment");
if (ifo.filter === null || typeof ifo.filter.acceptNode !== "function") bad.push("filter-prop-object");

// detach() is a no-op: the iterator keeps working afterwards.
var idt = document.createNodeIterator(root, NodeFilter.SHOW_ELEMENT);
eq("detach-returns", idt.detach(), undefined);
eq("detach-then-next", label(idt.nextNode()), "DIV");
eq("detach-then-next2", label(idt.nextNode()), "P");

// Invalid root arguments throw a catchable TypeError.
var terr = false;
try { document.createNodeIterator(); } catch (e) { terr = (e.name === "TypeError"); }
if (!terr) bad.push("no-root-no-typeerror");
var terr2 = false;
try { document.createNodeIterator({}); } catch (e) { terr2 = (e.name === "TypeError"); }
if (!terr2) bad.push("bad-root-no-typeerror");

// A filter that re-enters the same iterator's filtering gets an
// InvalidStateError (the traverser active flag), as with TreeWalker.
var reName = "";
var ir = document.createNodeIterator(root, NodeFilter.SHOW_ALL, function(n){
  try { ir.nextNode(); } catch (e) { reName = e.name; }
  return NodeFilter.FILTER_ACCEPT;
});
ir.nextNode();
eq("reentrant-filter", reName, "InvalidStateError");

// --- Removal outside filtering (pre-remove steps) ---
function buildTree(){
  var r = document.createElement("div");
  var a = document.createElement("a-el");
  var b = document.createElement("b-el");
  var c = document.createElement("c-el");
  r.append(a, b, c);
  return { root: r, a: a, b: b, c: c };
}
// Removing the reference node itself: it has no previous sibling, so
// the reference retargets to its parent (the root), pointer after it.
var t1 = buildTree();
var i1 = document.createNodeIterator(t1.root, NodeFilter.SHOW_ELEMENT);
i1.nextNode(); // root
i1.nextNode(); // a
t1.a.remove();
if (i1.referenceNode !== t1.root) bad.push("remove-ref-retarget: " + label(i1.referenceNode));
eq("remove-ref-pointer", i1.pointerBeforeReferenceNode, false);
eq("remove-ref-next", i1.nextNode(), t1.b);
eq("remove-ref-next2", i1.nextNode(), t1.c);
eq("remove-ref-end", i1.nextNode(), null);

// Removing an unrelated node leaves the reference alone.
var t2 = buildTree();
var i2 = document.createNodeIterator(t2.root, NodeFilter.SHOW_ELEMENT);
i2.nextNode(); i2.nextNode(); // at a
t2.c.remove();
if (i2.referenceNode !== t2.a) bad.push("remove-unrelated-moved-ref");
eq("remove-unrelated-next", i2.nextNode(), t2.b);
eq("remove-unrelated-end", i2.nextNode(), null);

// Removing an ancestor of the reference: the reference retargets to
// the last inclusive descendant of the removed node's previous
// sibling.
var r3 = document.createElement("div");
var a3 = document.createElement("a-el"); var a31 = document.createElement("a1-el");
var b3 = document.createElement("b-el"); var b31 = document.createElement("b1-el");
a3.append(a31); b3.append(b31); r3.append(a3, b3);
var i3 = document.createNodeIterator(r3, NodeFilter.SHOW_ELEMENT);
for (var k = 0; k < 5; k++) i3.nextNode(); // root, a, a1, b, b1
if (i3.referenceNode !== b31) bad.push("remove-ancestor-setup: " + label(i3.referenceNode));
b3.remove();
if (i3.referenceNode !== a31) bad.push("remove-ancestor-retarget: " + label(i3.referenceNode));
eq("remove-ancestor-pointer", i3.pointerBeforeReferenceNode, false);
eq("remove-ancestor-next", i3.nextNode(), null);
eq("remove-ancestor-prev", i3.previousNode(), a31);

// Removing the root itself does not adjust the reference.
var t4 = buildTree();
var i4 = document.createNodeIterator(t4.root, NodeFilter.SHOW_ELEMENT);
i4.nextNode();
t4.root.remove();
if (i4.referenceNode !== t4.root) bad.push("remove-root-moved-ref");

// --- Removal during filtering (WPT removal-during-filtering) ---
var t5 = buildTree();
var removed5 = false;
var i5 = document.createNodeIterator(t5.root, NodeFilter.SHOW_ELEMENT, {
  acceptNode: function(node){
    if (node === t5.b) { t5.b.remove(); removed5 = true; }
    return NodeFilter.FILTER_ACCEPT;
  }
});
eq("filt-first", i5.nextNode(), t5.root);
eq("filt-second", i5.nextNode(), t5.a);
var ret5 = i5.nextNode();
eq("filt-removed-flag", removed5, true);
if (ret5 !== t5.b) bad.push("filt-return-not-b");
if (i5.referenceNode !== t5.a) bad.push("filt-reference-not-a: " + label(i5.referenceNode));
eq("filt-pointer", i5.pointerBeforeReferenceNode, false);
eq("filt-continues", i5.nextNode(), t5.c);

// Pointer-before branch: removing an ancestor of the in-flight
// candidate during previousNode() filtering, with no following node
// within the root, moves the reference to the last in-tree node
// before the removed subtree and flips the pointer.
var r6 = document.createElement("div");
var a6 = document.createElement("a-el"); var a61 = document.createElement("a1-el");
var b6 = document.createElement("b-el"); var b61 = document.createElement("b1-el");
a6.append(a61); b6.append(b61); r6.append(a6, b6);
var armed6 = false;
var i6 = document.createNodeIterator(r6, NodeFilter.SHOW_ELEMENT, {
  acceptNode: function(node){
    if (armed6 && node === b61) { b6.remove(); }
    return NodeFilter.FILTER_ACCEPT;
  }
});
for (var m = 0; m < 5; m++) i6.nextNode(); // root, a, a1, b, b1
armed6 = true;
var ret6 = i6.previousNode();
if (ret6 !== b61) bad.push("filt-prev-return-not-b1");
if (i6.referenceNode !== a61) bad.push("filt-prev-reference-not-a1: " + label(i6.referenceNode));
eq("filt-prev-pointer", i6.pointerBeforeReferenceNode, false);
bad.join(",");
`, "nodeIterator860")
	if err != nil {
		t.Fatal(err)
	}
	if !has || got != "" {
		t.Fatalf("bad = %q (has=%v)", got, has)
	}
}
