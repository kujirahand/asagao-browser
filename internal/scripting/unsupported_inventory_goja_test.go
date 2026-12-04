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
// inventory (innerText, childNodes, attributes, dataset) must
// actually work. If a future change implements a listed member (or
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
["readyState","visibilityState","hidden","forms","images","links","scripts","styleSheets","getElementsByClassName","getElementsByName","createDocumentFragment","createComment","createElementNS","write","writeln"].forEach(function(k){ absent("document."+k, document[k]); });
// Element / Node: every listed member is absent.
["outerHTML","children","firstChild","lastChild","firstElementChild","lastElementChild","nextSibling","previousSibling","nextElementSibling","previousElementSibling","matches","closest","contains","cloneNode","replaceChild","replaceWith","append","prepend","before","after","getElementsByClassName","getAttributeNames"].forEach(function(k){ absent("el."+k, el[k]); });
// URLSearchParams.sort and XMLHttpRequest.upload are absent.
absent("URLSearchParams.sort", new URLSearchParams().sort);
absent("xhr.upload", new XMLHttpRequest().upload);
if (new XMLHttpRequest().responseXML !== null) missing.push("xhr.responseXML not null");
["arraybuffer","blob","document"].forEach(function(v){
  var x = new XMLHttpRequest(); x.responseType = v;
  if (x.responseType !== "") missing.push("xhr.responseType " + v + " accepted: " + x.responseType);
});
// Members removed from the list in #248 must work.
var works = [];
// document.referrer was implemented in #372: it must be a string.
if (typeof document.referrer !== "string") works.push("referrer");
if (el.dataset.fooBar !== "baz") works.push("dataset");
// dataset is a live view: attribute changes show through, and
// dataset writes land back in the attributes.
el.setAttribute("data-foo-bar", "qux");
if (el.dataset.fooBar !== "qux") works.push("dataset-live-get");
el.dataset.newProp = "v";
if (el.getAttribute("data-new-prop") !== "v") works.push("dataset-live-set");
if (!el.childNodes || el.childNodes.length !== 2) works.push("childNodes");
// childNodes / attributes are snapshots: a previously returned
// array does not change when the element does, a fresh read does.
var cn = el.childNodes; var at = el.attributes;
el.appendChild(document.createElement("b"));
el.setAttribute("title", "t");
if (cn.length !== 2 || el.childNodes.length !== 3) works.push("childNodes-snapshot");
if (at.length !== 4 || el.attributes.length !== 5) works.push("attributes-snapshot");
if (el.innerText !== "onetwo") works.push("innerText=" + el.innerText);
if (navigator.sendBeacon("https://example.com/", "x") !== false) works.push("sendBeacon");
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
