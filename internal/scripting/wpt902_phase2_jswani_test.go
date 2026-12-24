//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #902 stage 2: StaticRange, the Attr-rooted insert/surround
// validity check, the spec normalize steps for trailing empty text
// nodes, Selection.setBaseAndExtent, clonable shadow root cloning,
// declarative shadow roots and Range.expand.
func TestWPT902Phase2(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="container"></div>`+
		`<div id="decl"><span id="dh"><template shadowrootmode="open"><span id="din">inside</span></template></span></div>`+
		`<div id="declc"><span id="ch"><template shadowrootmode="closed"><span id="cin">secret</span></template></span></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); } }

// --- StaticRange -------------------------------------------------------
eq("staticrange-typeof", typeof StaticRange, "function");
var host = document.createElement("div");
host.innerHTML = "abc<span>def</span>ghi";
var text = host.firstChild;
var sr = new StaticRange({startContainer: text, startOffset: 1, endContainer: text, endOffset: 2});
eq("sr-startContainer", sr.startContainer, text);
eq("sr-startOffset", sr.startOffset, 1);
eq("sr-endContainer", sr.endContainer, text);
eq("sr-endOffset", sr.endOffset, 2);
eq("sr-collapsed", sr.collapsed, false);
var srInv = new StaticRange({startContainer: host, startOffset: 1, endContainer: document.body, endOffset: 0});
eq("sr-inverted-ok", srInv.endContainer, document.body);
var srBig = new StaticRange({startContainer: host, startOffset: 0, endContainer: host, endOffset: 15});
eq("sr-big-offset", srBig.endOffset, 15);
throws("sr-doctype", "InvalidNodeTypeError", function(){
  var dt = document.implementation.createDocumentType("html", "", "");
  return new StaticRange({startContainer: dt, startOffset: 0, endContainer: dt, endOffset: 0});
});
throws("sr-attr", "InvalidNodeTypeError", function(){
  var a = host.getAttributeNode("id") || document.createElement("div");
  var el = document.createElement("div"); el.setAttribute("x", "abc");
  return new StaticRange({startContainer: el.getAttributeNode("x"), startOffset: 0, endContainer: text, endOffset: 0});
});
throws("sr-noarg", "TypeError", function(){ return new StaticRange(); });
throws("sr-missing", "TypeError", function(){ return new StaticRange({startOffset: 0, endContainer: host, endOffset: 0}); });
throws("sr-null", "TypeError", function(){ return new StaticRange({startContainer: null, startOffset: 0, endContainer: host, endOffset: 0}); });
eq("sr-tag", Object.prototype.toString.call(sr), "[object StaticRange]");

// --- insertNode / surroundContents into an Attr-rooted range -----------
function attributeNode() {
  var el = document.createElement("div");
  el.setAttribute("x", "abc");
  return el.getAttributeNode("x");
}
throws("insertNode-attr-root", "HierarchyRequestError", function(){
  var range = new Range();
  range.selectNodeContents(attributeNode());
  range.insertNode(document.createElement("span"));
});
throws("surroundContents-attr-root", "HierarchyRequestError", function(){
  var range = new Range();
  range.selectNodeContents(attributeNode());
  range.surroundContents(document.createElement("span"));
});

// --- normalize: trailing empty text node (spec steps) -------------------
var ndiv = document.createElement("div");
ndiv.append("a", "");
var nr = document.createRange();
nr.setStartBefore(ndiv.lastChild);
nr.setEnd(ndiv.lastChild, 0);
ndiv.normalize();
eq("normalize-trail-collapsed", nr.collapsed, true);
eq("normalize-trail-container", nr.startContainer, ndiv);
eq("normalize-trail-offset", nr.startOffset, 1);
// Intervening empty text node: the merge point is the survivor.
var ndiv2 = document.createElement("div");
ndiv2.append("a", "", "b");
var first2 = ndiv2.childNodes[0], empty2 = ndiv2.childNodes[1];
var nr2 = document.createRange();
nr2.setStartBefore(empty2);
nr2.setEnd(empty2, 0);
ndiv2.normalize();
eq("normalize-mid-collapsed", nr2.collapsed, true);
eq("normalize-mid-container", nr2.startContainer, first2);
eq("normalize-mid-offset", nr2.startOffset, 1);
eq("normalize-mid-data", first2.data, "ab");

// --- Selection.setBaseAndExtent -----------------------------------------
eq("sbae-typeof", typeof getSelection().setBaseAndExtent, "function");
var container = document.getElementById("container");
container.innerHTML = "<p>abcdef</p><div><span>UnassignedText</span></div>";
var p = container.querySelector("p");
var hostEl = container.querySelector("div");
var shadowRoot = hostEl.attachShadow({mode: "open"});
shadowRoot.innerHTML = "<span>InnerText</span>";
// Same-tree: reversed anchor/focus still yields ordered boundaries.
var sel = getSelection();
sel.setBaseAndExtent(p.firstChild, 4, p.firstChild, 1);
var srange = sel.getRangeAt(0);
eq("sbae-sametree-start", srange.startOffset, 1);
eq("sbae-sametree-end", srange.endOffset, 4);
throws("sbae-oob", "IndexSizeError", function(){
  sel.setBaseAndExtent(p.firstChild, 99, p.firstChild, 0);
});
// Cross-tree: contents operations must not touch either tree.
sel.setBaseAndExtent(p.firstChild, 3, shadowRoot.firstChild.firstChild, 5);
var crange = sel.getRangeAt(0);
var cfrag = crange.cloneContents();
eq("sbae-cross-clone-empty", cfrag.childNodes.length, 0);
crange.deleteContents();
eq("sbae-cross-parent-intact", container.innerHTML, "<p>abcdef</p><div><span>UnassignedText</span></div>");
eq("sbae-cross-shadow-intact", hostEl.shadowRoot.innerHTML, "<span>InnerText</span>");
sel.setBaseAndExtent(shadowRoot.firstChild.firstChild, 5, p.firstChild, 3);
var crange2 = sel.getRangeAt(0);
var cfrag2 = crange2.extractContents();
eq("sbae-cross-extract-empty", cfrag2.childNodes.length, 0);
eq("sbae-cross-parent-intact2", container.innerHTML, "<p>abcdef</p><div><span>UnassignedText</span></div>");
eq("sbae-cross-shadow-intact2", hostEl.shadowRoot.innerHTML, "<span>InnerText</span>");

// --- clonable shadow roots clone with the host ---------------------------
container.innerHTML = "<p>abcdef</p><div><span>UnassignedText</span></div>";
var p2 = container.querySelector("p");
var host2 = container.querySelector("div");
var sr2 = host2.attachShadow({mode: "open", clonable: true});
sr2.innerHTML = "<span>InnerText</span>";
var clone = host2.cloneNode(true);
if (!clone.shadowRoot) bad.push("clonable-clone: no shadow root on clone");
else {
  if (clone.shadowRoot === sr2) bad.push("clonable-clone: shadow root shared with original");
  eq("clonable-clone-html", clone.shadowRoot.innerHTML, "<span>InnerText</span>");
}
var host3 = document.createElement("div");
var sr3 = host3.attachShadow({mode: "open"});
sr3.innerHTML = "<span>InnerText</span>";
var clone3 = host3.cloneNode(true);
eq("nonclonable-clone-shadow", clone3.shadowRoot, null);
// Range cloneContents over a clonable host (WPT clonable case).
var rr = document.createRange();
rr.setStart(p2.firstChild, 3);
rr.setEnd(host2, 1);
var rfrag = rr.cloneContents();
var rdiv = rfrag.querySelector("div");
if (!rdiv || !rdiv.shadowRoot) bad.push("clonable-range: no shadow root in fragment");
else eq("clonable-range-html", rdiv.shadowRoot.innerHTML, "<span>InnerText</span>");

// --- declarative shadow roots ---------------------------------------------
var dh = document.getElementById("dh");
if (!dh.shadowRoot) bad.push("decl-open: shadowRoot is null");
else {
  var din = dh.shadowRoot.getElementById("din");
  if (!din) bad.push("decl-open: getElementById inside shadow failed");
  else eq("decl-open-text", din.textContent, "inside");
}
eq("decl-open-light-children", dh.childNodes.length, 0);
eq("decl-open-no-template", dh.querySelector("template"), null);
var ch = document.getElementById("ch");
eq("decl-closed-shadowRoot", ch.shadowRoot, null);
var anyRoot = ch.attachShadow === undefined ? null : null; // cannot re-attach; checked via range below

// --- Range.expand -----------------------------------------------------------
eq("expand-typeof", typeof document.createRange().expand, "function");
var wc = document.createElement("div");
wc.innerHTML = "<span>host</span>world";
var wtext = wc.childNodes[1];
var wr = document.createRange();
wr.setStart(wtext, 0);
wr.collapse(true);
wr.expand("word");
eq("expand-word-tostring", wr.toString(), "world");
eq("expand-word-start", wr.startContainer, wtext);
eq("expand-word-end-offset", wr.endOffset, 5);
wr.expand("sentence");
eq("expand-sentence-tostring", wr.toString(), "world");
// Sentence expansion trims surrounding whitespace (WPT
// Range-expand-shadow #5: the text node "world\n" expands to "world").
var tc = document.createElement("div");
tc.innerHTML = "<span>host</span>world\n";
var ttext = tc.childNodes[1];
var tr = document.createRange();
tr.setStart(ttext, 0);
tr.collapse(true);
tr.expand("sentence");
eq("expand-sentence-trim", tr.toString(), "world");
// Inside a shadow root, expansion stays inside.
var ihost = document.createElement("div");
var iroot = ihost.attachShadow({mode: "open"});
iroot.innerHTML = "<span>inside</span>";
document.body.appendChild(ihost);
var ir = document.createRange();
ir.setStart(iroot.firstChild.firstChild, 2);
ir.collapse(true);
ir.expand("word");
eq("expand-shadow-start-root", ir.startContainer.getRootNode(), iroot);
eq("expand-shadow-end-root", ir.endContainer.getRootNode(), iroot);
ir.expand("document");
eq("expand-document-start", ir.startContainer, iroot);
eq("expand-document-end-offset", ir.endOffset, 1);
// display:none document: expansion is a no-op.
var hidden = document.createElement("div");
hidden.textContent = "hidden";
document.body.appendChild(hidden);
document.documentElement.style.display = "none";
var hr = document.createRange();
hr.setStart(hidden, 0);
hr.collapse(true);
hr.expand("word");
document.documentElement.style.display = "";
eq("expand-none-start", hr.startContainer, hidden);
eq("expand-none-end", hr.endContainer, hidden);

bad.join("\n");
`, "wpt902-phase2")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if !has {
		t.Fatal("eval returned no value")
	}
	if strings.TrimSpace(got) != "" {
		t.Errorf("phase2 failures:\n%s", got)
	}
}
