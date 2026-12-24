//go:build asagao_js

package scripting

// Tests for safe parsing and sanitization (Issue #953, part 2):
// Document.parseHTML / Document.parseHTMLUnsafe and Element.setHTML /
// setHTMLUnsafe (and the other insertion methods) taking a sanitizer
// option, the safe / unsafe defaults ("default" for the safe methods, no
// sanitizer for the unsafe ones), the removal of unsafe content by the
// safe methods whatever the config allows, and scripts staying inert.
// Expectations follow the vendored WPT files in
// testdata/wpt/sanitizer-api (sanitizer-parseHTML.html,
// sanitizer-basic-filtering.html, sanitizer-boolean-defaults.html,
// sethtml-safety.html, sethtml-replace-with-children.html and
// sanitizer-base-immutable.html).

import "testing"

// sanitizeParseHelpers is appended to sanitizerTestHelpers. mk makes a
// detached div, set runs method on a fresh div and returns its innerHTML,
// SC closes a script element without ending the Go-embedded source, and
// unchanged compares two configs by their JSON.
const sanitizeParseHelpers = `
var SC = "</" + "script>";
function mk() { return document.createElement("div"); }
function set(method, html, opts) {
  var d = mk();
  if (opts === undefined) d[method](html); else d[method](html, opts);
  return d.innerHTML;
}
function body(doc) { return doc.body === null ? "no-body" : doc.body.innerHTML; }
function unchanged(a, b) { return JSON.stringify(a) === JSON.stringify(b); }
`

func runSanitizeParseJS(t *testing.T, src string) string {
	t.Helper()
	return runSanitizerJS(t, sanitizeParseHelpers+src)
}

// Document.parseHTML exists and sanitizes with the built-in safe default
// configuration when no options (or no sanitizer member) are given:
// scripts, event handler attributes, javascript: URLs and comments go.
func TestParseHTMLDefaultSanitizes(t *testing.T) {
	got := runSanitizeParseJS(t, `
console.log(typeof Document.parseHTML, typeof Document.parseHTMLUnsafe);
var src = "<div title='t'>a<!--c-->b<p onclick='alert(1)'>p</p>" +
  "<script>window.__ph = 1;" + SC +
  "<a href='javascript:alert(2)'>j</a><a href='https://example.org/'>ok</a></div>";
var doc = Document.parseHTML(src);
console.log(doc instanceof Document, doc.contentType, doc.documentElement.tagName, !!doc.head);
console.log(body(doc));
console.log(doc.querySelector("script") === null, window.__ph === undefined);
console.log(body(Document.parseHTML(src, {})) === body(doc));
console.log(body(Document.parseHTML(src, {sanitizer: "default"})) === body(doc));
console.log(body(Document.parseHTML(src, {sanitizer: new Sanitizer()})) === body(doc));`)
	checkSanitizerLog(t, got,
		"log: function function",
		"log: true text/html HTML true",
		`log: <div title="t">ab<p>p</p><a>j</a><a href="https://example.org/">ok</a></div>`,
		"log: true true",
		"log: true",
		"log: true",
		"log: true")
}

// A SanitizerConfig dictionary, a Sanitizer instance and "default" all
// select the configuration Document.parseHTML uses.
func TestParseHTMLWithConfig(t *testing.T) {
	got := runSanitizeParseJS(t, `
var src = "<div><span>drop<b>x</b></span><p id='k'>keep</p><!--c--></div>";
console.log(body(Document.parseHTML(src, {sanitizer: {removeElements: ["span"]}})));
console.log(body(Document.parseHTML(src, {sanitizer: new Sanitizer({removeElements: ["span"]})})));
console.log(body(Document.parseHTML(src, {sanitizer: "default"})));
// The "all" group of sanitizer-parseHTML.html.
var doc = Document.parseHTML("<div>text", {sanitizer: {elements: ["html", "body", "div"]}});
console.log(doc.documentElement.innerHTML);
doc = Document.parseHTML("<div>text", {sanitizer: {elements: ["body", "div"]}});
console.log(doc.documentElement === null);
doc = Document.parseHTML("<div>text", {sanitizer: {elements: ["html", "div"]}});
console.log(doc.documentElement.tagName, doc.documentElement.childNodes.length, doc.body === null);
doc = Document.parseHTML("x<p>y", {sanitizer: {replaceWithChildrenElements: ["head", "body"]}});
console.log(doc.documentElement.innerHTML);
doc = Document.parseHTML("<body><body onload='alert(1)'>Hello", {sanitizer: {attributes: []}});
console.log(doc.body.hasAttribute("onload"), body(doc));
console.log(throwsType(function () {
  Document.parseHTML("<html onload='3 + 3'><div>a", {sanitizer:
    {replaceWithChildrenElements: ["html"], elements: ["head", "body", "div"]}});
}));`)
	checkSanitizerLog(t, got,
		// The Sanitizer constructor uses permissive defaults, so the
		// instance keeps comments; the dictionary does not.
		`log: <div><p id="k">keep</p></div>`,
		`log: <div><p id="k">keep</p><!--c--></div>`,
		"log: <div><span>drop<b>x</b></span><p>keep</p></div>",
		"log: <body><div>text</div></body>",
		"log: true",
		"log: HTML 0 true",
		"log: x<p>y</p>",
		"log: false Hello",
		"log: TypeError")
}

// The safe parseHTML strips unsafe content even when the config allows
// it, and leaves the passed Sanitizer and the default config untouched
// (sanitizer-base-immutable.html).
func TestParseHTMLRemovesUnsafeFromConfig(t *testing.T) {
	got := runSanitizeParseJS(t, `
var initialDefault = new Sanitizer().get();
var s = new Sanitizer({
  elements: ["html", "head", "body", {name: "div", attributes: ["id", "onclick"]}, "script"],
  attributes: ["onload"],
  javascriptURLs: true
});
var before = s.get();
var doc = Document.parseHTML(
  "<div id='d' onclick='alert(1)' onload='alert(2)'><script>alert(3)" + SC + "</div>", {sanitizer: s});
console.log(body(doc));
console.log(doc.querySelector("script") === null, doc.querySelector("#d").hasAttribute("onclick"));
console.log(unchanged(s.get(), before), unchanged(new Sanitizer().get(), initialDefault));
doc = Document.parseHTML("<div><iframe src='https://example.org/'></iframe><embed><object></object></div>",
  {sanitizer: {}});
console.log(body(doc));`)
	checkSanitizerLog(t, got,
		`log: <div id="d"></div>`,
		"log: true false",
		"log: true true",
		"log: <div></div>")
}

// Document.parseHTMLUnsafe does not sanitize without a sanitizer member,
// and sanitizes with permissive defaults when one is given.
func TestParseHTMLUnsafeSanitizer(t *testing.T) {
	got := runSanitizeParseJS(t, `
var src = "<div>a<!-- xx -->b<script>s" + SC + "<p onclick='x()'>p</p></div>";
var raw = '<div>a<!-- xx -->b<script>s' + SC + '<p onclick="x()">p</p></div>';
console.log(body(Document.parseHTMLUnsafe(src)) === raw);
console.log(body(Document.parseHTMLUnsafe(src, {})) === raw);
// An empty config removes nothing for the unsafe method.
console.log(body(Document.parseHTMLUnsafe(src, {sanitizer: {}})) === raw);
console.log(body(Document.parseHTMLUnsafe(src, {sanitizer: {removeElements: ["script"], comments: false}})));
console.log(body(Document.parseHTMLUnsafe(src, {sanitizer: "default"})));
console.log(body(Document.parseHTMLUnsafe(src, {sanitizer: new Sanitizer({removeElements: ["p"]})})) ===
  '<div>a<!-- xx -->b<script>s' + SC + '</div>');
var d = "<div data-xyz='1' id='2' title='3'>";
console.log(body(Document.parseHTMLUnsafe(d, {sanitizer: {attributes: ["id"]}})));
console.log(body(Document.parseHTML(d, {sanitizer: {attributes: ["id"]}})));
var doc = Document.parseHTMLUnsafe("x<p>y", {sanitizer: {replaceWithChildrenElements: ["head", "body"]}});
console.log(doc.documentElement.innerHTML);
console.log(throwsType(function () {
  Document.parseHTMLUnsafe("<html onload='2 + 2'><div>a", {sanitizer:
    {replaceWithChildrenElements: ["html"], removeElements: []}});
}));`)
	checkSanitizerLog(t, got,
		"log: true",
		"log: true",
		"log: true",
		`log: <div>ab<p onclick="x()">p</p></div>`,
		"log: <div>ab<p>p</p></div>",
		"log: true",
		`log: <div data-xyz="1" id="2"></div>`,
		`log: <div id="2"></div>`,
		"log: x<p>y</p>",
		"log: TypeError")
}

// Element.setHTML sanitizes with the built-in safe default configuration
// when no sanitizer is given; elements outside the allow list are removed
// with their children (sethtml-safety.html, sanitizer-base-immutable.html).
func TestSetHTMLDefaultSanitizes(t *testing.T) {
	got := runSanitizeParseJS(t, `
var src = "<p title='t' onclick='alert(1)'>a<b>b</b><!--c--></p><script>window.__s1 = 1;" + SC +
  "<a href='javascript:alert(2)'>j</a><a href='https://example.org/'>ok</a>";
console.log(set("setHTML", src));
console.log(set("setHTML", src, {}) === set("setHTML", src),
  set("setHTML", src, {sanitizer: "default"}) === set("setHTML", src),
  set("setHTML", src, {sanitizer: new Sanitizer()}) === set("setHTML", src));
console.log(set("setHTML", "<div>Hello<script>World" + SC + "xxx"));
console.log(set("setHTML", "<div>hello</div><custom-tag>world</custom-tag>"));
console.log(set("setHTML", "<p data-x='1' data-y='2'>d</p>"));
var d = mk();
d.setHTML("<svg>Hello<script>World" + SC + "xxx");
console.log(d.innerHTML, d.firstChild.namespaceURI === SVG);
var host = mk();
var root = host.attachShadow({mode: "open"});
root.setHTML("<p onclick='x()'>s</p><script>window.__s2 = 1;" + SC);
console.log(root.innerHTML);
console.log(window.__s1 === undefined, window.__s2 === undefined);`)
	checkSanitizerLog(t, got,
		`log: <p title="t">a<b>b</b></p><a>j</a><a href="https://example.org/">ok</a>`,
		"log: true true true",
		"log: <div>Helloxxx</div>",
		"log: <div>hello</div>",
		"log: <p>d</p>",
		"log: <svg>Helloxxx</svg> true",
		"log: <p>s</p>",
		"log: true true")
}

// Element.setHTML with a config: allowed elements and attributes stay,
// removeElements drops the subtree, replaceWithChildrenElements unwraps
// (sanitizer-basic-filtering.html).
func TestSetHTMLWithConfig(t *testing.T) {
	got := runSanitizeParseJS(t, `
var src = "<div><p>Hello <b>World!</b>";
console.log(set("setHTML", src, {sanitizer: {}}));
console.log(set("setHTML", src, {sanitizer: {elements: ["div", "p"]}}));
console.log(set("setHTML", src, {sanitizer: {elements: ["div", "b"]}}));
console.log(set("setHTML", src, {sanitizer: {removeElements: ["b"]}}));
console.log(set("setHTML", src, {sanitizer: {replaceWithChildrenElements: ["p"]}}));
var a = "<p id='hello' style='font-weight: bold'>x";
console.log(set("setHTML", a, {sanitizer: {}}));
console.log(set("setHTML", a, {sanitizer: {attributes: ["style"]}}));
console.log(set("setHTML", a, {sanitizer: {removeAttributes: ["style"]}}));
var e = "<div style='font-weight: bold' class='bourgeoisie'>";
console.log(set("setHTML", e, {sanitizer: {elements: [{name: "div", attributes: ["style"]}]}}));
console.log(set("setHTML", e, {sanitizer: {elements: [{name: "div", removeAttributes: ["style"]}]}}));
console.log(set("setHTML", "a <!-- comment --> b", {sanitizer: {comments: true}}));
console.log(set("setHTML", "a <!-- comment --> b", {sanitizer: {comments: false}}));
console.log(set("setHTML", "<div><span>x</span>y</div>", {sanitizer: new Sanitizer({removeElements: ["span"]})}));
console.log(set("setHTML", "<a href='https://example.org/' onclick='2+2' one='two'>",
  {sanitizer: {elements: ["a"], attributes: ["href", "onclick", "one"]}}));
console.log(throwsType(function () {
  mk().setHTML("<p>x", {sanitizer: {elements: ["p"], removeElements: ["b"]}});
}));`)
	checkSanitizerLog(t, got,
		"log: <div><p>Hello <b>World!</b></p></div>",
		"log: <div><p>Hello </p></div>",
		"log: <div></div>",
		"log: <div><p>Hello </p></div>",
		"log: <div>Hello <b>World!</b></div>",
		`log: <p id="hello" style="font-weight: bold">x</p>`,
		`log: <p style="font-weight: bold">x</p>`,
		`log: <p id="hello">x</p>`,
		`log: <div style="font-weight: bold"></div>`,
		`log: <div class="bourgeoisie"></div>`,
		"log: a <!-- comment --> b",
		"log: a  b",
		"log: <div>y</div>",
		`log: <a href="https://example.org/" one="two"></a>`,
		"log: TypeError")
}

// A modified Sanitizer passed to setHTML is used as is, without changing
// the default configuration or the instance (sanitizer-base-immutable.html).
func TestSetHTMLSanitizerInstanceImmutable(t *testing.T) {
	got := runSanitizeParseJS(t, `
var initialDefault = new Sanitizer().get();
var modified = new Sanitizer();
modified.removeElement("div");
modified.allowElement("custom-tag");
var src = "<div>hello</div><custom-tag>world</custom-tag>";
console.log(set("setHTML", src, {sanitizer: modified}));
console.log(set("setHTML", src));
console.log(unchanged(new Sanitizer().get(), initialDefault));
var s = new Sanitizer({
  elements: [{name: "div", attributes: ["id", "onclick"]}, "script", "iframe", "a"],
  attributes: ["title", "onload"],
  javascriptURLs: true
});
var before = s.get();
console.log(set("setHTML",
  "<div id='d' onclick='alert(1)' onload='alert(2)'><script>alert(3)" + SC +
  "<iframe id='f'></iframe><a id='link' href='javascript:alert(4)'>link</a></div>", {sanitizer: s}));
console.log(unchanged(s.get(), before), s.get().javascriptURLs);
var r = new Sanitizer({removeElements: ["span"], removeAttributes: ["data-drop"], javascriptURLs: true});
var rb = r.get();
console.log(set("setHTML",
  "<div onclick='alert(1)'><span>dropped</span><script>alert(2)" + SC + "<p data-drop='1'>kept</p></div>",
  {sanitizer: r}));
console.log(unchanged(r.get(), rb), unchanged(new Sanitizer().get(), initialDefault));`)
	checkSanitizerLog(t, got,
		"log: <custom-tag>world</custom-tag>",
		"log: <div>hello</div>",
		"log: true",
		// a has no per-element attributes here, and id is not global.
		`log: <div id="d"><a>link</a></div>`,
		"log: true true",
		"log: <div><p>kept</p></div>",
		"log: true true")
}

// replaceWithChildrenElements hoists the children into the target, owned
// by the target's document (sethtml-replace-with-children.html).
func TestSetHTMLReplaceWithChildren(t *testing.T) {
	got := runSanitizeParseJS(t, `
["setHTML", "setHTMLUnsafe"].forEach(function (method) {
  var target = mk();
  document.body.appendChild(target);
  target[method]('<div><span id="child">text</span></div>',
    {sanitizer: {replaceWithChildrenElements: ["div"]}});
  var span = target.querySelector("#child");
  console.log(method, span !== null && span.ownerDocument === document, target.innerHTML);
  target.remove();
});`)
	checkSanitizerLog(t, got,
		`log: setHTML true <span id="child">text</span>`,
		`log: setHTMLUnsafe true <span id="child">text</span>`)
}

// Element.setHTMLUnsafe does not sanitize without a sanitizer member and
// sanitizes, without removing unsafe content, when one is given.
func TestSetHTMLUnsafeSanitizer(t *testing.T) {
	got := runSanitizeParseJS(t, `
var src = "<p onclick='x()'>a<!--c--></p><script>window.__u = 1;" + SC +
  "<a href='javascript:void(0)'>l</a>";
var raw = '<p onclick="x()">a<!--c--></p><script>window.__u = 1;' + SC +
  '<a href="javascript:void(0)">l</a>';
console.log(set("setHTMLUnsafe", src) === raw, set("setHTMLUnsafe", src, {}) === raw,
  set("setHTMLUnsafe", src, {sanitizer: {}}) === raw);
console.log(set("setHTMLUnsafe", src, {sanitizer: {removeElements: ["script"]}}));
console.log(set("setHTMLUnsafe", src, {sanitizer: "default"}));
console.log(set("setHTMLUnsafe", src, {sanitizer: new Sanitizer()}));
console.log(set("setHTMLUnsafe", "<div><p>Hello <b>World!</b>", {sanitizer: {elements: ["div", "p"]}}));
console.log(set("setHTMLUnsafe", "<div><p>Hello <b>World!</b>", {sanitizer: {replaceWithChildrenElements: ["p"]}}));
console.log(set("setHTMLUnsafe", "<div>Hello<script>World" + SC + "xxx", {sanitizer: {elements: ["div", "script"]}}) ===
  "<div>Hello<script>World" + SC + "xxx</div>");
console.log(window.__u === undefined);`)
	checkSanitizerLog(t, got,
		"log: true true true",
		`log: <p onclick="x()">a<!--c--></p><a href="javascript:void(0)">l</a>`,
		"log: <p>a</p><a>l</a>",
		"log: <p>a</p><a>l</a>",
		"log: <div><p>Hello </p></div>",
		"log: <div>Hello <b>World!</b></div>",
		"log: true",
		"log: true")
}

// sanitizer-boolean-defaults.html: how comments, dataAttributes and
// javascriptURLs (set, unset, or defaulted by the safe / unsafe method)
// change what setHTML and setHTMLUnsafe keep.
func TestSetHTMLBooleanDefaults(t *testing.T) {
	got := runSanitizeParseJS(t, `
function pair(html, needle, opts) {
  return [set("setHTMLUnsafe", html, opts).indexOf(needle) >= 0,
          set("setHTML", html, opts).indexOf(needle) >= 0].join(",");
}
var c = "<!--bla-->";
console.log("comments", pair(c, "<!--"), pair(c, "<!--", {sanitizer: {}}),
  pair(c, "<!--", {sanitizer: {comments: true}}), pair(c, "<!--", {sanitizer: {comments: false}}));
var d = "<div data-foo='bar'>";
console.log("data", pair(d, "data-foo"), pair(d, "data-foo", {sanitizer: {}}),
  pair(d, "data-foo", {sanitizer: {attributes: [], dataAttributes: true}}),
  pair(d, "data-foo", {sanitizer: {attributes: [], dataAttributes: false}}),
  pair(d, "data-foo", {sanitizer: {attributes: []}}));
var j = "<a href='javascript:alert(1)'>";
console.log("js", pair(j, "javascript:"), pair(j, "javascript:", {sanitizer: new Sanitizer()}),
  pair(j, "javascript:", {sanitizer: {}}), pair(j, "javascript:", {sanitizer: new Sanitizer({})}),
  pair(j, "javascript:", {sanitizer: {javascriptURLs: true}}),
  pair(j, "javascript:", {sanitizer: new Sanitizer({javascriptURLs: true})}),
  pair(j, "javascript:", {sanitizer: {javascriptURLs: false}}),
  pair(j, "javascript:", {sanitizer: new Sanitizer({javascriptURLs: false})}));`)
	// Each pair is "unsafe,safe".
	checkSanitizerLog(t, got,
		"log: comments true,false true,false true,true false,false",
		"log: data true,false true,true true,true false,false true,false",
		"log: js true,false false,false true,false true,false true,false true,false false,false false,false")
}

// Scripts never run from the safe methods (they are removed, and the
// already-started marking stays), event handler attributes are gone, and
// setHTMLUnsafe runs a kept script only with runScripts.
func TestSanitizedScriptsStayInert(t *testing.T) {
	got := runSanitizeParseJS(t, `
var main = document.getElementById("main");
var configs = [undefined, {sanitizer: {}}, {sanitizer: {removeElements: []}},
  {sanitizer: new Sanitizer({elements: ["script", "p"]})},
  {sanitizer: {elements: ["script", "p"], attributes: ["onclick"]}}];
configs.forEach(function (opts) {
  var src = "<p onclick='window.__clk = (window.__clk || 0) + 1'>p</p>" +
    "<script>window.__run = (window.__run || 0) + 1;" + SC;
  if (opts === undefined) main.setHTML(src); else main.setHTML(src, opts);
});
var p = main.querySelector("p");
p.dispatchEvent(new Event("click"));
console.log(main.querySelector("script") === null, p.hasAttribute("onclick"), p.onclick === null);
console.log(window.__run || 0, window.__clk || 0);
["appendHTML", "prependHTML", "beforeHTML", "afterHTML", "replaceWithHTML"].forEach(function (m) {
  var parent = mk();
  main.appendChild(parent);
  var recv = parent;
  if (m === "beforeHTML" || m === "afterHTML" || m === "replaceWithHTML") {
    recv = mk();
    parent.appendChild(recv);
  }
  recv[m]("<div id='d' onclick='x()'><script>window.__ins = (window.__ins || 0) + 1;" + SC + "<p>k</p></div>",
    {sanitizer: {elements: [{name: "div", attributes: ["id", "onclick"]}, "script", "p"]}});
  console.log(m, parent.querySelector("script") === null, parent.querySelector("#d").hasAttribute("onclick"));
});
console.log(window.__ins || 0);
// setHTMLUnsafe keeps a script its sanitizer allows, inert unless runScripts.
var u1 = mk();
u1.setHTMLUnsafe("<script>window.__u1 = 1;" + SC + "<b>x</b>", {sanitizer: {removeElements: ["b"]}});
document.body.appendChild(u1);
console.log(u1.innerHTML === "<script>window.__u1 = 1;" + SC, window.__u1 || 0);
var u2 = mk();
u2.setHTMLUnsafe("<script>window.__u2 = 1;" + SC + "<b>x</b>",
  {sanitizer: {removeElements: ["b"]}, runScripts: true});
document.body.appendChild(u2);
console.log(window.__u2 || 0);`)
	checkSanitizerLog(t, got,
		"log: true false true",
		"log: 0 0",
		"log: appendHTML true false",
		"log: prependHTML true false",
		"log: beforeHTML true false",
		"log: afterHTML true false",
		"log: replaceWithHTML true false",
		"log: 0",
		"log: true 0",
		"log: 1")
}
