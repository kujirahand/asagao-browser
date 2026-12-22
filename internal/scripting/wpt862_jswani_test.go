//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #862: the three blockers behind the WPT traversal baseline —
// TreeWalker / NodeIterator toString, the Document constructor, and
// createCDATASection (plus createProcessingInstruction, which the
// WPT common setup also needs).
func TestWPT862Blockers(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"><p id="p1">one</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
// a. toStringTag on walker / iterator objects
var w = document.createTreeWalker(document.getElementById("root"));
eq("walker-toString", w.toString(), "[object TreeWalker]");
eq("walker-String", String(w), "[object TreeWalker]");
var it = document.createNodeIterator(document.getElementById("root"));
eq("iter-toString", it.toString(), "[object NodeIterator]");
eq("iter-String", String(it), "[object NodeIterator]");
// b. new Document()
var d = null, derr = "";
try { d = new Document(); } catch (e) { derr = e.name + ": " + e.message; }
if (d === null) bad.push("new-Document-threw: " + derr);
if (d !== null) {
  eq("doc-nodeType", d.nodeType, 9);
  eq("doc-nodeName", d.nodeName, "#document");
  if (d.documentElement !== null) bad.push("doc-documentElement-not-null");
  eq("doc-contentType", d.contentType, "application/xml");
  if (typeof d.createElement !== "function") bad.push("doc-createElement-missing");
  var el = d.createElement("root-el");
  eq("doc-created-tag", el.tagName.toLowerCase(), "root-el");
  // c. createCDATASection on the new document
  var cd = d.createCDATASection("1234");
  eq("cdata-nodeType", cd.nodeType, 4);
  eq("cdata-nodeName", cd.nodeName, "#cdata-section");
  eq("cdata-data", cd.data, "1234");
  eq("cdata-textContent", cd.textContent, "1234");
  // CDATA sections are picked up by SHOW_CDATA_SECTION walkers and
  // counted as character data in textContent.
  var p = document.createElement("p");
  // The CDATA section comes from the XML document d: an HTML
  // document's createCDATASection throws NotSupportedError
  // (Issue #866), so the node is adopted from d here.
  p.appendChild(d.createCDATASection("5678"));
  eq("cdata-in-html-textContent", p.textContent, "5678");
  var seen = [];
  var w2 = document.createTreeWalker(p, NodeFilter.SHOW_CDATA_SECTION);
  var n; while ((n = w2.nextNode()) !== null) seen.push(n.nodeType + ":" + n.data);
  eq("cdata-walk", seen.join(","), "4:5678");
  // createProcessingInstruction (needed by the WPT common setup)
  var pi = d.createProcessingInstruction("whippoorwill", "chirp chirp");
  eq("pi-nodeType", pi.nodeType, 7);
  eq("pi-target", pi.target, "whippoorwill");
  eq("pi-data", pi.data, "chirp chirp");
}
// Document-level children (Issue #862): a document's child list is
// its doctype, its root element and nodes appended to the document
// itself; their parentNode is the document and they sibling through
// the list.
var rootEl = document.documentElement;
eq("docElem-parent", rootEl.parentNode, document);
if (document.doctype === null) bad.push("main-doctype-null");
eq("doctype-name", document.doctype && document.doctype.name, "html");
eq("firstChild-is-doctype", document.firstChild, document.doctype);
eq("rootEl-prevSibling", rootEl.previousSibling, document.doctype);
var c = document.createComment("tail");
document.appendChild(c);
eq("appended-parent", c.parentNode, document);
eq("rootEl-nextSibling", rootEl.nextSibling, c);
eq("doc-lastChild", document.lastChild, c);
document.removeChild(c);
eq("removed-nextSibling", rootEl.nextSibling, null);
var err = "";
try { document.appendChild(document.createElement("html2")); } catch (e) { err = e.name; }
eq("second-element-throws", err, "HierarchyRequestError");
// hasChildNodes on node wrappers
eq("hasChildNodes-yes", rootEl.hasChildNodes(), true);
eq("hasChildNodes-no", document.createElement("x").hasChildNodes(), false);
bad.join(",");
`, "wpt862-test")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("no result")
	}
	if got != "" {
		t.Fatalf("failures: %s", got)
	}
}
