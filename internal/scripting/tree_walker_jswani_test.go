//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #828: document.createTreeWalker / NodeFilter.
func TestTreeWalker828(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="root"><p id="p1">one<b id="b1">bold</b></p>mid<span id="s1">two</span><!--c--></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function names(list){ return list.join(","); }
function collect(w){ var out=[]; var n; while ((n = w.nextNode()) !== null) out.push(n.nodeType === 3 ? "#text:" + n.textContent : n.nodeName); return out; }
var root = document.getElementById("root");
// NodeFilter constants
eq("FILTER_ACCEPT", NodeFilter.FILTER_ACCEPT, 1);
eq("FILTER_REJECT", NodeFilter.FILTER_REJECT, 2);
eq("FILTER_SKIP", NodeFilter.FILTER_SKIP, 3);
eq("SHOW_ALL", NodeFilter.SHOW_ALL, 4294967295);
eq("SHOW_ELEMENT", NodeFilter.SHOW_ELEMENT, 1);
eq("SHOW_ATTRIBUTE", NodeFilter.SHOW_ATTRIBUTE, 2);
eq("SHOW_TEXT", NodeFilter.SHOW_TEXT, 4);
eq("SHOW_CDATA_SECTION", NodeFilter.SHOW_CDATA_SECTION, 8);
eq("SHOW_ENTITY_REFERENCE", NodeFilter.SHOW_ENTITY_REFERENCE, 16);
eq("SHOW_ENTITY", NodeFilter.SHOW_ENTITY, 32);
eq("SHOW_PROCESSING_INSTRUCTION", NodeFilter.SHOW_PROCESSING_INSTRUCTION, 64);
eq("SHOW_COMMENT", NodeFilter.SHOW_COMMENT, 128);
eq("SHOW_DOCUMENT", NodeFilter.SHOW_DOCUMENT, 256);
eq("SHOW_DOCUMENT_TYPE", NodeFilter.SHOW_DOCUMENT_TYPE, 512);
eq("SHOW_DOCUMENT_FRAGMENT", NodeFilter.SHOW_DOCUMENT_FRAGMENT, 1024);
eq("SHOW_NOTATION", NodeFilter.SHOW_NOTATION, 2048);
if (typeof document.createTreeWalker !== "function") bad.push("createTreeWalker-not-function");
// SHOW_ELEMENT only, default filter
var w = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
eq("whatToShow", w.whatToShow, 1);
if (w.root !== root) bad.push("root-prop");
if (w.filter !== null) bad.push("filter-prop-not-null");
if (w.currentNode !== root) bad.push("currentNode-initial");
eq("elements", names(collect(w)), "P,B,SPAN");
if (w.nextNode() !== null) bad.push("end-not-null");
if (w.currentNode === root) bad.push("currentNode-after-end");
// SHOW_TEXT only
var wt = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
eq("texts", names(collect(wt)), "#text:one,#text:bold,#text:mid,#text:two");
// SHOW_ALL (default whatToShow when omitted)
var wa = document.createTreeWalker(root);
eq("default-whatToShow", wa.whatToShow, 4294967295);
eq("all", names(collect(wa)), "P,#text:one,B,#text:bold,#text:mid,SPAN,#text:two,#comment");
// Combined bits: element + comment
var wc = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_COMMENT);
eq("elem+comment", names(collect(wc)), "P,B,SPAN,#comment");
// Function filter: SKIP the <p> (its children are still visited)
var wf = document.createTreeWalker(root, NodeFilter.SHOW_ALL, function(n){ return n.nodeName === "P" ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT; });
eq("filter-fn-skip", names(collect(wf)), "#text:one,B,#text:bold,#text:mid,SPAN,#text:two,#comment");
// acceptNode object filter: REJECT the <p> subtree entirely
var wo = document.createTreeWalker(root, NodeFilter.SHOW_ALL, { acceptNode: function(n){ return n.nodeName === "P" ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT; } });
if (wo.filter === null || typeof wo.filter.acceptNode !== "function") bad.push("filter-prop-object");
eq("filter-obj-reject", names(collect(wo)), "#text:mid,SPAN,#text:two,#comment");
// previousNode reverse traversal
var wp = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
collect(wp); // walk to the end; currentNode is SPAN
var prev = [];
var pn;
while ((pn = wp.previousNode()) !== null) prev.push(pn.nodeName);
// previousNode climbs back to root itself when root is accepted
// (DOM spec previousNode steps 4-5), then stops.
eq("prev", names(prev), "B,P,DIV");
if (wp.currentNode !== root) bad.push("prev-end-current-not-root");
if (wp.previousNode() !== null) bad.push("prev-end-not-null");
// createTreeWalker without a node root throws a catchable TypeError.
var terr = false;
try { document.createTreeWalker(); } catch (e) { terr = (e.name === "TypeError"); }
if (!terr) bad.push("no-root-no-typeerror");
var terr2 = false;
try { document.createTreeWalker({}); } catch (e) { terr2 = (e.name === "TypeError"); }
if (!terr2) bad.push("bad-root-no-typeerror");
// A filter that re-enters the same walker throws InvalidStateError
// instead of recursing forever (the active flag in "filter a node").
var wact = document.createTreeWalker(root, NodeFilter.SHOW_ALL, function(n){ wact.nextNode(); return NodeFilter.FILTER_ACCEPT; });
var ierr = false;
try { wact.nextNode(); } catch (e) { ierr = (e.name === "InvalidStateError"); }
if (!ierr) bad.push("reentrant-filter-no-invalidstate");
// currentNode setter moves the start position
var ws = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
ws.currentNode = document.getElementById("p1");
var after = ws.nextNode();
if (!after || after.nodeName !== "B") bad.push("setter-next:" + (after && after.nodeName));
ws.currentNode = root;
var first = ws.nextNode();
if (!first || first.nodeName !== "P") bad.push("setter-root-next:" + (first && first.nodeName));
// root itself is not returned by nextNode even when it matches whatToShow
var wr = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
var seenRoot = false;
var nn; while ((nn = wr.nextNode()) !== null) { if (nn === root) seenRoot = true; }
if (seenRoot) bad.push("root-returned");
// filter exceptions propagate
var threw = false;
var we = document.createTreeWalker(root, NodeFilter.SHOW_ALL, function(n){ throw new Error("boom"); });
try { we.nextNode(); } catch (e) { threw = (e.message === "boom"); }
if (!threw) bad.push("filter-exception-not-propagated");
// parentNode / firstChild / lastChild basics
var wq = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
var fc = wq.firstChild();
if (!fc || fc.nodeName !== "P") bad.push("firstChild:" + (fc && fc.nodeName));
wq.currentNode = root;
var lc = wq.lastChild();
if (!lc || lc.nodeName !== "SPAN") bad.push("lastChild:" + (lc && lc.nodeName));
wq.currentNode = document.getElementById("b1");
var par = wq.parentNode();
if (!par || par.nodeName !== "P") bad.push("parentNode:" + (par && par.nodeName));
var par2 = wq.parentNode();
if (par2 !== root) bad.push("parentNode-root:" + (par2 && par2.nodeName));
bad.join(",");
`, "treeWalker828")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("no value")
	}
	if got != "" {
		t.Errorf("treeWalker mismatches: %s", got)
	}
}
