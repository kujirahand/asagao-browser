//go:build asagao_js

package scripting

import "testing"

// Rakuten's bundles (and pixiv's, Issue #397) died on four missing
// document APIs: createComment, write, getElementsByName and
// getElementsByClassName. These tests pin the implemented behavior.

func TestCreateComment(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a"><p>hi</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
var c = document.createComment("secret");
if (c.nodeType !== 8) bad.push("nodeType=" + c.nodeType);
if (c.nodeName !== "#comment") bad.push("nodeName=" + c.nodeName);
if (c.data !== "secret") bad.push("data=" + c.data);
if (c.textContent !== "secret") bad.push("textContent=" + c.textContent);
c.data = "changed";
if (c.textContent !== "changed") bad.push("data set -> " + c.textContent);
var a = document.getElementById("a");
a.appendChild(c);
if (a.childNodes.length !== 2) bad.push("childNodes=" + a.childNodes.length);
if (a.childNodes[1] !== c) bad.push("child identity");
// A comment contributes nothing to the parent's text.
if (a.textContent !== "hi") bad.push("parent text=" + a.textContent);
bad.join(",");
`, "comment")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("createComment failures: %s", got)
	}
}

func TestGetElementsByName(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<form><input name="a"><input name="a"><input name="b"><input name=""></form>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
if (document.getElementsByName("a").length !== 2) bad.push("a=" + document.getElementsByName("a").length);
if (document.getElementsByName("b").length !== 1) bad.push("b");
if (document.getElementsByName("zzz").length !== 0) bad.push("zzz");
// An explicit name="" attribute matches an empty query; a missing
// attribute does not.
if (document.getElementsByName("").length !== 1) bad.push("empty=" + document.getElementsByName("").length);
bad.join(",");
`, "byname")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("getElementsByName failures: %s", got)
	}
}

func TestGetElementsByClassName(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="root"><p class="x y">1</p><p class="x">2</p><span class="y z">3</span></div><p class="x">4</p>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function n(v) { return v.length; }
if (n(document.getElementsByClassName("x")) !== 3) bad.push("doc x=" + n(document.getElementsByClassName("x")));
if (n(document.getElementsByClassName("x y")) !== 1) bad.push("doc x y");
if (n(document.getElementsByClassName("z")) !== 1) bad.push("doc z");
if (n(document.getElementsByClassName("")) !== 0) bad.push("doc empty");
if (n(document.getElementsByClassName("w")) !== 0) bad.push("doc w");
var root = document.getElementById("root");
if (n(root.getElementsByClassName("x")) !== 2) bad.push("el x=" + n(root.getElementsByClassName("x")));
if (n(root.getElementsByClassName("x y")) !== 1) bad.push("el x y");
bad.join(",");
`, "byclass")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("getElementsByClassName failures: %s", got)
	}
}

// TestReplaceWithSelf checks the ChildNode.replaceWith corner cases
// found in the Sol review of Issue #397: passing the node itself must
// keep it in place, with the other arguments arranged around it.
func TestReplaceWithSelf(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="host"><p id="x">X</p><p id="tail">T</p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
var host = document.getElementById("host");
var x = document.getElementById("x");
x.replaceWith(x);
if (x.parentNode !== host || host.childNodes.length !== 2) bad.push("self only");
var a = document.createElement("a"); a.textContent = "A";
var b = document.createElement("b"); b.textContent = "B";
x.replaceWith(a, x, b);
if (host.textContent !== "AXBT") bad.push("around self: " + host.textContent);
x.replaceWith("gone");
if (host.textContent !== "AgoneBT" || x.parentNode !== null) bad.push("plain replace: " + host.textContent);
bad.join(",");
`, "replacewithself")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("replaceWith failures: %s", got)
	}
}

func TestDocumentWrite(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<p>orig</p>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
document.write("<p id='w1'>hello</p>");
var w = document.getElementById("w1");
if (!w || w.textContent !== "hello") bad.push("written element");
document.write("<span>", "world", "</span>");
if (document.body.textContent.indexOf("world") < 0) bad.push("multi-arg");
document.writeln("<i>line</i>");
if (document.body.textContent.indexOf("line") < 0) bad.push("writeln");
// Writing appends; the original content stays.
if (document.body.textContent.indexOf("orig") < 0) bad.push("orig kept");
bad.join(",");
`, "docwrite")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("document.write failures: %s", got)
	}
}
