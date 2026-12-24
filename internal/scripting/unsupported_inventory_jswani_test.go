//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #248: inventory of the "Notable unimplemented members on
// existing objects" list in docs/unsupported.md. Every member the
// document lists as unimplemented must actually be absent (undefined
// / throwing), and the members removed from the list in the #248
// inventory (innerText, childNodes, attributes, dataset,
// getAttributeNames in Issue #831, and createTreeWalker in Issue
// #828) must actually work. If a future change implements a listed member (or
// breaks a removed one), this test fails and the document must be
// updated in the same change.
func TestUnsupportedInventory248(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a" class="x" data-foo-bar="baz"><p id="p1">one</p><span>two</span></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(`
var el = document.getElementById("a");
var missing = [];
function absent(label, v){ if (v !== undefined) missing.push(label + "=" + typeof v); }
// document: every listed member is absent.
["visibilityState","hidden","scripts"].forEach(function(k){ absent("document."+k, document[k]); });
// Element.outerHTML was implemented in Issue #866 stage 6: the
// getter serializes the element, the setter replaces it.
if (typeof el.outerHTML !== "string" || el.outerHTML.indexOf('id="a"') < 0) works.push("outerHTML");
// matches() was implemented with the prototype query methods (Issue #541).
if (typeof el.matches !== "function" || !el.matches("div")) works.push("el.matches=function");
// URLSearchParams.sort and XMLHttpRequest.upload are absent.
absent("URLSearchParams.sort", new URLSearchParams().sort);
absent("xhr.upload", new XMLHttpRequest().upload);
if (new XMLHttpRequest().responseXML !== null) missing.push("xhr.responseXML not null");
["arraybuffer","blob"].forEach(function(v){
  var x = new XMLHttpRequest(); x.responseType = v;
  if (x.responseType !== "") missing.push("xhr.responseType " + v + " accepted: " + x.responseType);
});
// Members removed from the list in #248 must work.
var works = [];
// xhr.responseType "document" was implemented in Issue #907.
var xd = new XMLHttpRequest(); xd.responseType = "document";
if (xd.responseType !== "document") works.push("xhr.responseType document");
// document.referrer was implemented in #372: it must be a string.
if (typeof document.referrer !== "string") works.push("referrer");
if (el.dataset.fooBar !== "baz") works.push("dataset");
// dataset is a live view: attribute changes show through, and
// dataset writes land back in the attributes.
el.setAttribute("data-foo-bar", "qux");
if (el.dataset.fooBar !== "qux") works.push("dataset-live-get");
el.dataset.newProp = "v";
if (el.getAttribute("data-new-prop") !== "v") works.push("dataset-live-set");
// ChildNode.before / after / replaceWith were implemented in #397:
// check them on a detached host so el's children stay untouched.
var host = document.createElement("div");
var h1 = document.createElement("i"); var h2 = document.createElement("u");
host.append(h1, h2);
h1.after("mid");
if (host.childNodes.length !== 3 || host.childNodes[1].textContent !== "mid") works.push("after");
h2.before("pre");
if (host.childNodes.length !== 4 || host.childNodes[2].textContent !== "pre") works.push("before");
host.childNodes[2].replaceWith("post");
if (host.childNodes.length !== 4 || host.childNodes[2].textContent !== "post") works.push("replaceWith");
// Node.replaceChild was implemented in #727: it swaps the child
// and returns the replaced one, detached.
var rc = document.createElement("s");
var replaced = host.replaceChild(rc, host.childNodes[1]);
if (!replaced || replaced.textContent !== "mid" || replaced.parentNode !== null || host.childNodes[1] !== rc || host.childNodes.length !== 4) works.push("replaceChild");
if (!el.childNodes || el.childNodes.length !== 2) works.push("childNodes");
// ParentNode children / element traversal were implemented in #587.
if (!el.children || el.children.length !== 2 || el.childElementCount !== 2) works.push("children");
if (!el.firstElementChild || el.firstElementChild.id !== "p1") works.push("firstElementChild");
if (!el.lastElementChild || el.lastElementChild.tagName !== "SPAN") works.push("lastElementChild");
var p1 = document.getElementById("p1");
if (!p1.nextElementSibling || p1.nextElementSibling.tagName !== "SPAN") works.push("nextElementSibling");
if (!el.lastElementChild.previousElementSibling || el.lastElementChild.previousElementSibling.id !== "p1") works.push("previousElementSibling");
// children and the getAttributeNames result were snapshots: a
// previously returned array does not change when the element
// does, a fresh read does. childNodes joined attributes as the
// exception in Issue #866 stage 6: one persistent, live NodeList
// per node (attributes since stage 3). children followed in the
// final phase of Issue #866: HTMLCollection is a live proxy now,
// so a held collection tracks the element too.
var cn = el.childNodes; var at = el.attributes; var ch = el.children;
var an = el.getAttributeNames();
el.appendChild(document.createElement("b"));
el.setAttribute("title", "t");
if (cn !== el.childNodes || cn.length !== 3 || el.childNodes.length !== 3) works.push("childNodes-live");
if (ch.length !== 3 || el.children.length !== 3) works.push("children-live");
if (at.length !== 5 || el.attributes !== at || el.attributes.length !== 5) works.push("attributes-live");
if (an.join(",") !== "id,class,data-foo-bar,data-new-prop" || el.getAttributeNames().join(",") !== "id,class,data-foo-bar,data-new-prop,title") works.push("getAttributeNames-snapshot:" + an.join(","));
// Element.getAttributeNames was implemented in #831: it returns
// a snapshot of the attribute names in attribute list order.
if (typeof el.getAttributeNames !== "function") works.push("getAttributeNames-type");
else if (el.getAttributeNames().join(",") !== "id,class,data-foo-bar,data-new-prop,title") works.push("getAttributeNames:" + el.getAttributeNames().join(","));
// document.createTreeWalker was implemented in #828: a walker over
// el with SHOW_ELEMENT visits its element children in order (the
// <b> above was appended to el earlier in this test).
if (typeof document.createTreeWalker !== "function") works.push("createTreeWalker-type");
else {
  var tw = document.createTreeWalker(el, NodeFilter.SHOW_ELEMENT);
  var twNames = [];
  var twn;
  while ((twn = tw.nextNode()) !== null) twNames.push(twn.tagName);
  if (twNames.join(",") !== "P,SPAN,B") works.push("createTreeWalker:" + twNames.join(","));
}
// document.styleSheets was implemented in #490: it must be a list.
if (!document.styleSheets || document.styleSheets.length !== 0) works.push("styleSheets");
// document.readyState was implemented in #518: after Run it is "complete".
if (document.readyState !== "complete") works.push("readyState");
if (el.innerText !== "onetwo") works.push("innerText=" + el.innerText);
if (navigator.sendBeacon("https://example.com/", "x") !== true) works.push("sendBeacon");
missing.join(",") + "|" + works.join(",");
`, "inventory248")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("no value")
	}
	parts := strings.Split(got, "|")
	if len(parts) != 2 || parts[0] != "" || parts[1] != "" {
		t.Errorf("inventory mismatch (missing-should-be-absent | broken-should-work): %q", got)
	}
}
