//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #907 (domparsing frameless documents): scripts parsed into
// a document with no browsing context are already started and must
// not run when their nodes are moved into the live document.

func TestParseHTMLUnsafeInertScripts(t *testing.T) {
	got := runJS(t, `
var doc = Document.parseHTMLUnsafe("<body><script>window.__pu = (window.__pu || 0) + 1;</" + "script><p id='x'>hi</p></body>");
console.log("body:", !!doc.body, "found:", !!doc.querySelector("script"), "p:", doc.querySelector("#x").textContent);
var s = doc.querySelector("script");
document.body.appendChild(document.importNode(s, true));
console.log("ran:", window.__pu || 0);
`)
	want := "log: body: true found: true p: hi|log: ran: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDocumentOpenWriteCloseFrameless(t *testing.T) {
	got := runJS(t, `
var doc = document.implementation.createHTMLDocument();
doc.open();
doc.write("<script>window.__ow = (window.__ow || 0) + 1;</" + "script><p id='y'>written</p>");
doc.close();
console.log("p:", doc.querySelector("#y") ? doc.querySelector("#y").textContent : "missing");
var s = doc.querySelector("script");
if (s) document.body.appendChild(document.importNode(s, true));
console.log("ran:", window.__ow || 0);
`)
	want := "log: p: written|log: ran: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestXHRDataURLDocument(t *testing.T) {
	got := runJS(t, `
var xhr = new XMLHttpRequest();
xhr.responseType = "document";
xhr.open("GET", "data:text/html,<script>window.__xd = 1;</" + "script><p id='z'>data doc</p>", false);
xhr.send();
var doc = xhr.responseXML;
console.log("doc:", !!doc, "p:", doc && doc.querySelector("#z") ? doc.querySelector("#z").textContent : "missing");
var s = doc ? doc.querySelector("script") : null;
if (s) document.body.appendChild(document.importNode(s, true));
console.log("ran:", window.__xd || 0);
`)
	want := "log: doc: true p: data doc|log: ran: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if strings.Contains(got, "error:") {
		t.Errorf("unexpected error in log: %q", got)
	}
}

// Issue #907 (insertion methods): setHTMLUnsafe / setHTML on the
// html element replace head and body; the *HTML insertion methods
// throw HierarchyRequestError in html-element contexts before any
// sanitizer validation.

func TestSetHTMLUnsafeOnHtmlElement(t *testing.T) {
	got := runJS(t, `
var doc = document.implementation.createHTMLDocument("t");
var html = doc.documentElement;
html.setHTMLUnsafe("<head><title>x</title></head><body><p>new</p></body>");
console.log("kids:", html.childNodes.length, html.firstChild.tagName, html.lastChild.tagName, doc.body.innerHTML);
console.log("title:", doc.querySelector("title") ? doc.querySelector("title").textContent : "gone");
`)
	want := "log: kids: 2 HEAD BODY <p>new</p>|log: title: x"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestInsertionMethodsHierarchyErrors(t *testing.T) {
	got := runJS(t, `
function name(fn) { try { fn(); return "no-throw"; } catch (e) { return e.name; } }
var doc = document.implementation.createHTMLDocument();
var html = doc.documentElement;
console.log("appendHTML html:", name(() => html.appendHTML("<p>x</p>")));
console.log("prependHTML html:", name(() => html.prependHTML("<p>x</p>")));
console.log("beforeHTML head:", name(() => doc.head.beforeHTML("<p>x</p>")));
console.log("afterHTML body:", name(() => doc.body.afterHTML("<p>x</p>")));
console.log("replaceWithHTML head:", name(() => doc.head.replaceWithHTML("<p>x</p>")));
var dv = doc.createElement("div");
dv.appendHTML("<p>ok</p>");
console.log("appendHTML div:", dv.innerHTML === "<p>ok</p>" ? "works" : "wrong");
`)
	want := "log: appendHTML html: HierarchyRequestError|log: prependHTML html: HierarchyRequestError|log: beforeHTML head: HierarchyRequestError|log: afterHTML body: HierarchyRequestError|log: replaceWithHTML head: HierarchyRequestError|log: appendHTML div: works"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestSetHTMLUnsafeRunScriptsOption(t *testing.T) {
	got := runJS(t, `
var d1 = document.createElement("div");
d1.setHTMLUnsafe("<script>window.__rs = (window.__rs || 0) + 1;</" + "script>", { runScripts: true });
document.body.appendChild(d1);
console.log("closed ran:", window.__rs || 0);
var d2 = document.createElement("div");
d2.setHTMLUnsafe("<script>window.__rs2 = (window.__rs2 || 0) + 1;", { runScripts: true });
document.body.appendChild(d2);
console.log("unclosed ran:", window.__rs2 || 0);
var d3 = document.createElement("div");
d3.setHTMLUnsafe("<script>window.__rs3 = (window.__rs3 || 0) + 1;</" + "script>");
document.body.appendChild(d3);
console.log("default ran:", window.__rs3 || 0);
`)
	want := "log: closed ran: 1|log: unclosed ran: 0|log: default ran: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: a dynamically inserted script with a data: URL runs
// and fires load (the frameless tests await a sentinel data:
// script's load event). Like any external script it runs in a task of
// its own, after the inserting script.
func TestDynamicDataURLScript(t *testing.T) {
	got := runDisclosure(t, readDoc, `
window.__ds = 0;
var sc = document.createElement("script");
sc.src = "data:text/javascript,window.__ds = 1";
sc.onload = function() { console.log("loaded:", window.__ds); };
document.body.appendChild(sc);
console.log("inserted:", window.__ds);
`)
	want := "log: inserted: 0|log: loaded: 1"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
