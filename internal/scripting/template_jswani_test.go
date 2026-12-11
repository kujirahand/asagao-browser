//go:build asagao_js

package scripting

import "testing"

// Issue #542: template.content (HTMLTemplateElement.content). The
// template's content lives in a DocumentFragment outside the tree.
func evalTemplate(t *testing.T, html, script string) string {
	t.Helper()
	log, _ := collectLog()
	doc := parseDoc(t, html)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(script, "template-test")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	return got
}

func TestTemplateContentParsed542(t *testing.T) {
	got := evalTemplate(t, `<div id="host"></div><template id="t"><p class="a">one</p><span>two</span></template>`, `
var bad = [];
var t = document.getElementById("t");
var c = t.content;
if (!(c instanceof DocumentFragment)) bad.push("not DocumentFragment");
if (c.nodeType !== 11) bad.push("nodeType=" + c.nodeType);
if (c !== t.content) bad.push("content not stable");
if (c.childNodes.length !== 2) bad.push("content.childNodes=" + c.childNodes.length);
if (c.firstChild.tagName !== "P") bad.push("first=" + c.firstChild.tagName);
if (t.childNodes.length !== 0) bad.push("t.childNodes=" + t.childNodes.length);
if (t.innerHTML.indexOf("<p") !== 0) bad.push("innerHTML=" + t.innerHTML);
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateContentAppend542(t *testing.T) {
	got := evalTemplate(t, `<template id="t"><p>one</p></template>`, `
var bad = [];
var t = document.getElementById("t");
t.content.appendChild(document.createElement("b"));
if (t.content.childNodes.length !== 2) bad.push("len=" + t.content.childNodes.length);
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateContentClone542(t *testing.T) {
	got := evalTemplate(t, `<div id="host"></div><template id="t"><p>one</p><p>two</p></template>`, `
var bad = [];
var t = document.getElementById("t");
var host = document.getElementById("host");
host.appendChild(t.content.cloneNode(true));
if (host.childNodes.length !== 2) bad.push("host=" + host.childNodes.length);
if (t.content.childNodes.length !== 2) bad.push("content=" + t.content.childNodes.length);
host.appendChild(t.content);
if (host.childNodes.length !== 4) bad.push("host after move=" + host.childNodes.length);
if (t.content.childNodes.length !== 0) bad.push("content after move=" + t.content.childNodes.length);
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateCreatedInnerHTML542(t *testing.T) {
	got := evalTemplate(t, `<div></div>`, `
var bad = [];
var t = document.createElement("template");
if (!(t.content instanceof DocumentFragment)) bad.push("not fragment");
if (t.content.childNodes.length !== 0) bad.push("not empty");
t.innerHTML = "<li>a</li><li>b</li>";
if (t.content.childNodes.length !== 2) bad.push("len=" + t.content.childNodes.length);
if (t.childNodes.length !== 0) bad.push("t.childNodes=" + t.childNodes.length);
if (t.innerHTML !== "<li>a</li><li>b</li>") bad.push("innerHTML=" + t.innerHTML);
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateGitHubStyle542(t *testing.T) {
	got := evalTemplate(t, `<ul id="list"></ul><template id="tpl"></template>`, `
var tpl = document.getElementById("tpl");
var li = document.createElement("li");
li.textContent = "item";
tpl.content.appendChild(li);
var copy = tpl.content.cloneNode(true);
document.getElementById("list").appendChild(copy);
document.getElementById("list").childNodes.length + ":" + tpl.content.childNodes.length`)
	if got != "1:1" {
		t.Fatalf("got %q", got)
	}
}

func TestTemplateCloneNodeDeep542(t *testing.T) {
	got := evalTemplate(t, `<template id="t"><p>one</p><span>two</span></template>`, `
var bad = [];
var t = document.getElementById("t");
var d = t.cloneNode(true);
if (d.content.childNodes.length !== 2) bad.push("deep len=" + d.content.childNodes.length);
if (d.innerHTML !== t.innerHTML) bad.push("innerHTML=" + d.innerHTML);
if (d.content.firstChild === t.content.firstChild) bad.push("shared node");
d.content.removeChild(d.content.firstChild);
if (t.content.childNodes.length !== 2) bad.push("orig changed=" + t.content.childNodes.length);
t.content.appendChild(document.createElement("b"));
if (d.content.childNodes.length !== 1) bad.push("clone changed=" + d.content.childNodes.length);
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateCloneNodeShallow542(t *testing.T) {
	got := evalTemplate(t, `<template id="t"><p>one</p></template>`, `
var t = document.getElementById("t");
var s = t.cloneNode(false);
s.content.childNodes.length + ":" + t.content.childNodes.length`)
	if got != "0:1" {
		t.Fatalf("got %q", got)
	}
}

func TestTemplateQueryScope542(t *testing.T) {
	got := evalTemplate(t, `<div id="host"></div><template id="t"><p class="in">x</p></template>`, `
var bad = [];
if (document.querySelector(".in") !== null) bad.push("document sees content");
if (document.querySelectorAll("p").length !== 0) bad.push("querySelectorAll sees content");
var t = document.getElementById("t");
if (!t.content.querySelector(".in")) bad.push("content.querySelector misses");
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateNested542(t *testing.T) {
	got := evalTemplate(t, `<template id="o"><div class="a"></div><template id="i"><p class="b">x</p></template></template>`, `
var bad = [];
var o = document.getElementById("o");
if (o.content.querySelector(".b") !== null) bad.push("outer sees inner content");
if (!o.content.querySelector(".a")) bad.push("outer misses .a");
var i = o.content.querySelector("template");
if (!i) bad.push("no inner template");
else if (!i.content.querySelector(".b")) bad.push("inner content missing");
var d = o.cloneNode(true);
var di = d.content.querySelector("template");
if (!di || !di.content.querySelector(".b")) bad.push("nested clone lost content");
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}

func TestTemplateDynamicInnerHTML542(t *testing.T) {
	got := evalTemplate(t, `<div id="host"></div>`, `
var bad = [];
var host = document.getElementById("host");
host.innerHTML = '<template id="dyn"><p class="d">y</p></template>';
if (host.querySelector(".d") !== null) bad.push("host sees content");
var t = host.firstChild;
if (t.childNodes.length !== 0) bad.push("t.childNodes=" + t.childNodes.length);
if (t.content.childNodes.length !== 1) bad.push("content len=" + t.content.childNodes.length);
if (!t.content.querySelector(".d")) bad.push("content.querySelector misses");
bad.join(";") || "ok"`)
	if got != "ok" {
		t.Fatal(got)
	}
}
