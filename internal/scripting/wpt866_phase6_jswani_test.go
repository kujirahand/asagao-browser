//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #866, stage 6: the name-validation rewrite (the current DOM
// "validate and extract" with its valid namespace prefix / attribute
// local name / element local name / doctype name productions), the
// per-document DOMImplementation (createDocumentType ownerDocument),
// the createDocument fixes (doctype adoption, contentType by
// namespace, argument conversion), and the document-factory
// ownership / Node-properties cluster.
func TestWPT866Phase6Names(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function fmt(v){ if (v === null) return "null"; if (typeof v === "object") return "[" + (v.nodeName || "object") + "]"; return JSON.stringify(v); }
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + fmt(a) + " want " + fmt(b)); }
function ok(label, fn){ try { fn(); } catch (e) { bad.push(label + ": threw " + e.name); } }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); } }
var EX = "http://example.com/", XMLNS = "http://www.w3.org/2000/xmlns/", XML = "http://www.w3.org/XML/1998/namespace";
// validate and extract, element context (createElementNS).
ok("cens-brace-mid", function(){ document.createElementNS(null, "f}oo"); });
throws("cens-brace-first", "InvalidCharacterError", function(){ document.createElementNS(null, "}foo"); });
ok("cens-lt-mid", function(){ document.createElementNS(null, "f<oo"); });
throws("cens-gt", "InvalidCharacterError", function(){ document.createElementNS(null, "foo>"); });
throws("cens-digit", "InvalidCharacterError", function(){ document.createElementNS(null, "1foo"); });
ok("cens-combining-first", function(){ document.createElementNS(null, "\u0BC6foo"); });
ok("cens-ffff-first", function(){ document.createElementNS(null, "\uFFFFfoo"); });
ok("cens-nonchar-mid", function(){ document.createElementNS(null, "f\uFFFFoo"); });
throws("cens-double-colon-null-ns", "NamespaceError", function(){ document.createElementNS(null, "f:o:o"); });
var dc = null; try { dc = document.createElementNS(EX, "f:o:o"); } catch (e) { bad.push("cens-double-colon: threw " + e.name); dc = {prefix: null, localName: null}; }
eq("cens-double-colon-prefix", dc.prefix, "f");
eq("cens-double-colon-local", dc.localName, "o:o");
var zd = null; try { zd = document.createElementNS(EX, "0:a"); } catch (e) { bad.push("cens-digit-prefix-threw: " + e.name); zd = {prefix: null, localName: null}; }
eq("cens-digit-prefix", zd.prefix, "0");
eq("cens-digit-prefix-local", zd.localName, "a");
throws("cens-digit-local", "InvalidCharacterError", function(){ document.createElementNS(EX, "a:0"); });
var pl = null; try { pl = document.createElementNS(EX, "prefix::local"); } catch (e) { bad.push("cens-prefix-colon-threw: " + e.name); pl = {prefix: null, localName: null}; }
eq("cens-prefix-colon-prefix", pl.prefix, "prefix");
eq("cens-prefix-colon-local", pl.localName, ":local");
throws("cens-leading-colon", "InvalidCharacterError", function(){ document.createElementNS(null, ":foo"); });
throws("cens-trailing-colon", "InvalidCharacterError", function(){ document.createElementNS(null, "foo:"); });
throws("cens-empty-prefix-with-ns", "InvalidCharacterError", function(){ document.createElementNS(EX, ":foo"); });
throws("cens-xmlns-name-null-ns", "NamespaceError", function(){ document.createElementNS(null, "xmlns"); });
throws("cens-xmlns-ns-plain", "NamespaceError", function(){ document.createElementNS(XMLNS, "f1oo"); });
throws("cens-xmlns-ns-invalid-local", "InvalidCharacterError", function(){ document.createElementNS(XMLNS, "1foo"); });
ok("cens-xmlns-ns-xmlns", function(){ document.createElementNS(XMLNS, "xmlns"); });
ok("cens-xml-ns-xml-prefix", function(){ document.createElementNS(XML, "xml:foo"); });
throws("cens-slash-prefix", "InvalidCharacterError", function(){ document.createElementNS(EX, "a/b:c"); });
// createElement uses the same element local name production.
throws("ce-slash", "InvalidCharacterError", function(){ document.createElement("f/o"); });
ok("ce-lt", function(){ document.createElement("f<oo"); });
// Attribute context (createAttributeNS / setAttributeNS): the local
// name only bans whitespace, NUL, /, = and >.
ok("cans-digit-local", function(){ document.createAttributeNS(EX, "a:1x"); });
throws("cans-eq-local", "InvalidCharacterError", function(){ document.createAttributeNS(EX, "a:b=c"); });
throws("cans-gt-local", "InvalidCharacterError", function(){ document.createAttributeNS(EX, "a:b>c"); });
ok("cans-colon-local", function(){ document.createAttributeNS(EX, "a:b:c"); });
var host = document.createElement("div");
ok("sans-digit", function(){ host.setAttributeNS(EX, "1foo", "v"); });
eq("sans-digit-get", host.getAttributeNS(EX, "1foo"), "v");
// createDocumentType: valid doctype name (only whitespace, NUL and
// > are banned; the empty string is allowed).
ok("cdt-lt", function(){ document.implementation.createDocumentType("edi:<", "", ""); });
ok("cdt-digit", function(){ document.implementation.createDocumentType("1foo", "", ""); });
ok("cdt-brace", function(){ document.implementation.createDocumentType("{", "", ""); });
ok("cdt-empty", function(){ document.implementation.createDocumentType("", "", ""); });
throws("cdt-gt", "InvalidCharacterError", function(){ document.implementation.createDocumentType("edi:>", "", ""); });
throws("cdt-space", "InvalidCharacterError", function(){ document.implementation.createDocumentType("edi:a ", "", ""); });
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: createProcessingInstruction validates its target
// against the XML Name production and its data against "?>";
// the document factories register their document as the created
// nodes' owner; and the Node-properties cluster (doctype
// textContent, wholeText, baseURI, documentURI, a document's null
// parentElement / ownerDocument).
func TestWPT866Phase6NodeProperties(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root">ab<span>c</span></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function fmt(v){ if (v === null) return "null"; if (typeof v === "object") return "[" + (v.nodeName || "object") + "]"; return JSON.stringify(v); }
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + fmt(a) + " want " + fmt(b)); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": did not throw"); } catch (e) { if (e.name !== name) bad.push(label + ": threw " + e.name + " want " + name); } }
// ProcessingInstruction validation (XML Name production).
var pi = document.createProcessingInstruction("xml:fail", "x");
eq("pi-target", pi.target, "xml:fail");
eq("pi-owner", pi.ownerDocument, document);
document.createProcessingInstruction(":", "x");
document.createProcessingInstruction("A\u00B7A", "x");
document.createProcessingInstruction("\u{1F600}", "x");
throws("pi-empty", "InvalidCharacterError", function(){ document.createProcessingInstruction("", "x"); });
throws("pi-dash", "InvalidCharacterError", function(){ document.createProcessingInstruction("-A", "x"); });
throws("pi-digit", "InvalidCharacterError", function(){ document.createProcessingInstruction("0A", "x"); });
throws("pi-space", "InvalidCharacterError", function(){ document.createProcessingInstruction("A B", "x"); });
throws("pi-aa", "InvalidCharacterError", function(){ document.createProcessingInstruction("\u00AA", "x"); });
throws("pi-037e", "InvalidCharacterError", function(){ document.createProcessingInstruction("\u037E", "x"); });
throws("pi-lone-surrogate", "InvalidCharacterError", function(){ document.createProcessingInstruction("\uD800", "x"); });
throws("pi-ffff", "InvalidCharacterError", function(){ document.createProcessingInstruction("\uFFFF", "x"); });
throws("pi-data-close", "InvalidCharacterError", function(){ document.createProcessingInstruction("A", "?>"); });
// Factory ownership on a detached XML document.
var xd = document.implementation.createDocument(null, "root", null);
eq("factory-text", xd.createTextNode("t").ownerDocument, xd);
eq("factory-comment", xd.createComment("c").ownerDocument, xd);
eq("factory-pi", xd.createProcessingInstruction("t", "d").ownerDocument, xd);
eq("factory-fragment", xd.createDocumentFragment().ownerDocument, xd);
eq("factory-cdata", xd.createCDATASection("x").ownerDocument, xd);
// DocumentType textContent is null and ignores assignment.
var dt = document.implementation.createDocumentType("html", "", "");
eq("doctype-textcontent", dt.textContent, null);
dt.textContent = "b";
eq("doctype-textcontent-after-set", dt.textContent, null);
eq("doctype-nodevalue-untouched", dt.name, "html");
// textContent on a PI / Comment sets the data.
var pi2 = document.createProcessingInstruction("t", "abc");
pi2.textContent = "def";
eq("pi-textcontent-set", pi2.data, "def");
var cm = document.createComment("abc");
cm.textContent = "def";
eq("comment-textcontent-set", cm.data, "def");
// wholeText over contiguous text nodes.
var host = document.createElement("div");
host.appendChild(document.createTextNode("ab"));
host.appendChild(document.createTextNode("cd"));
host.appendChild(document.createElement("span"));
host.appendChild(document.createTextNode("ef"));
eq("wholetext-first", host.childNodes[0].wholeText, "abcd");
eq("wholetext-second", host.childNodes[1].wholeText, "abcd");
eq("wholetext-after-element", host.childNodes[3].wholeText, "ef");
eq("wholetext-detached", document.createTextNode("solo").wholeText, "solo");
// Document surface.
eq("doc-parentElement", document.parentElement, null);
eq("doc-ownerDocument", document.ownerDocument, null);
eq("doc-documentURI", document.documentURI, "about:blank");
// Node.baseURI falls back to the document URL.
eq("baseuri-element", document.getElementById("root").baseURI, "about:blank");
eq("baseuri-text", document.createTextNode("x").baseURI, "about:blank");
eq("baseuri-detached-doc", xd.documentElement.baseURI, "about:blank");
eq("doc-baseURI", document.baseURI, "about:blank");
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: element interfaces follow the namespace — an element
// in a foreign namespace is a plain Element even when its local
// name matches an HTML interface, an unknown HTML element is an
// HTMLUnknownElement, and the legacy interface constructors
// (HTMLDirectoryElement and friends) exist.
func TestWPT866Phase6Interfaces(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
var XHTML = "http://www.w3.org/1999/xhtml";
var foreign = document.createElementNS("test", "span");
eq("foreign-not-html", foreign instanceof HTMLElement, false);
eq("foreign-not-span", foreign instanceof HTMLSpanElement, false);
eq("foreign-is-element", foreign instanceof Element, true);
var nonns = document.createElementNS(null, "div");
eq("nullns-not-html", nonns instanceof HTMLElement, false);
eq("nullns-is-element", nonns instanceof Element, true);
var unk = document.createElementNS(XHTML, "SPAN");
eq("unknown-is-unknown", unk instanceof HTMLUnknownElement, true);
eq("unknown-is-html", unk instanceof HTMLElement, true);
eq("unknown-not-span", unk instanceof HTMLSpanElement, false);
var known = document.createElementNS(XHTML, "span");
eq("known-is-span", known instanceof HTMLSpanElement, true);
eq("legacy-dir", document.createElement("dir") instanceof HTMLDirectoryElement, true);
eq("legacy-font", document.createElement("font") instanceof HTMLFontElement, true);
eq("legacy-frame", document.createElement("frame") instanceof HTMLFrameElement, true);
eq("legacy-param", document.createElement("param") instanceof HTMLParamElement, true);
eq("custom-name-is-html", document.createElement("my-el") instanceof HTMLElement, true);
eq("custom-name-not-unknown", document.createElement("my-el") instanceof HTMLUnknownElement, false);
eq("parsed-div", document.getElementById("root") instanceof HTMLDivElement, true);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: pre-insertion validity — the mutation methods throw
// the spec's DOMExceptions in the spec's order, Node.prototype
// carries the methods (so .call(parent, ...) works), Document
// objects have the full ParentNode/Node mutation set, and
// Node.isSameNode / DocumentFragment.getElementById exist.
func TestWPT866Phase6Validity(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function throws(label, name, fn) {
  try { fn(); } catch (e) {
    if (e && e.name === name) return;
    bad.push(label + ": threw " + (e && e.name)); return;
  }
  bad.push(label + ": did not throw");
}
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
var H = "HierarchyRequestError", NF = "NotFoundError";
var div = document.createElement("div");
var text = document.createTextNode("t");
throws("append-to-text", H, () => text.appendChild(div));
throws("append-to-comment", H, () => document.createComment("c").appendChild(div));
throws("append-to-doctype", H, () => document.doctype.appendChild(div));
throws("insert-into-text", H, () => text.insertBefore(div, null));
throws("ancestor", H, () => document.body.appendChild(document.documentElement));
var outer = document.createElement("div"), inner = document.createElement("div");
outer.appendChild(inner);
throws("ancestor2", H, () => inner.appendChild(outer));
throws("remove-nonchild", NF, () => div.removeChild(document.createElement("span")));
throws("insertbefore-badref", NF, () => div.insertBefore(document.createElement("span"), document.createElement("b")));
// The shared ordering battery, through Node.prototype as the WPT
// files call it.
var insertBefore = Node.prototype.insertBefore;
var replaceChild = Node.prototype.replaceChild;
eq("proto-methods", typeof insertBefore, "function");
var illegalParent = document.createTextNode("x");
throws("order-parent-type", H, () => insertBefore.call(illegalParent, div, document.createElement("i")));
var p2 = document.createElement("div"), n2 = document.createElement("div");
n2.appendChild(p2);
throws("order-ancestor", H, () => insertBefore.call(p2, n2, document.createElement("i")));
var doc2 = document.implementation.createHTMLDocument("t2");
throws("order-membership", NF, () => insertBefore.call(div, doc2, document.createElement("i")));
throws("order-membership-rc", NF, () => replaceChild.call(div, doc2, document.createElement("i")));
throws("order-parent-type-rc", H, () => replaceChild.call(illegalParent, div, document.createElement("i")));
// Document-level constraints.
var d = document.implementation.createDocument(null, "root", null);
throws("doc-text", H, () => d.appendChild(d.createTextNode("t")));
throws("doc-second-element", H, () => d.appendChild(d.createElement("second")));
throws("doc-node", H, () => d.appendChild(doc2));
var dh = document.implementation.createHTMLDocument("t");
var dtd = dh.childNodes[0].cloneNode();
throws("doctype-after-element", H, () => dh.appendChild(dtd));
var d3 = document.implementation.createDocument(null, null, null);
var dtd3 = document.implementation.createDocumentType("html", "", "");
d3.appendChild(dtd3);
throws("element-before-doctype", H, () => d3.insertBefore(d3.createElement("e"), dtd3));
d3.insertBefore(d3.createElement("e"), null);
eq("element-after-doctype", d3.documentElement.localName, "e");
throws("doc-frag-two-elements", H, () => {
  var d4 = document.implementation.createDocument(null, null, null);
  var f = d4.createDocumentFragment();
  f.appendChild(d4.createElement("a"));
  f.appendChild(d4.createElement("b"));
  d4.appendChild(f);
});
throws("doc-frag-text", H, () => {
  var d4 = document.implementation.createDocument(null, null, null);
  var f = d4.createDocumentFragment();
  f.appendChild(d4.createTextNode("t"));
  d4.appendChild(f);
});
// Document replaceChild / append / prepend / replaceChildren.
eq("doc-replaceChild-type", typeof dh.replaceChild, "function");
eq("doc-append-type", typeof dh.append, "function");
eq("doc-prepend-type", typeof dh.prepend, "function");
eq("doc-replaceChildren-type", typeof dh.replaceChildren, "function");
var d5 = document.implementation.createDocument(null, null, null);
var el5 = d5.createElement("only");
d5.append(el5);
eq("doc-append-el", d5.documentElement, el5);
d5.replaceChildren();
eq("doc-replaceChildren-empties", d5.documentElement, null);
// isSameNode and DocumentFragment.getElementById.
eq("isSameNode-self", div.isSameNode(div), true);
eq("isSameNode-other", div.isSameNode(document.createElement("div")), false);
var frag = document.createDocumentFragment();
var fel = document.createElement("div");
fel.id = "inside";
frag.appendChild(fel);
eq("frag-getElementById", frag.getElementById("inside"), fel);
eq("frag-getElementById-miss", frag.getElementById("nope"), null);
eq("doc-getRootNode", document.getElementById("root").getRootNode(), document);
eq("detached-getRootNode", div.getRootNode(), div);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: DOMTokenList — the update steps keep a present class
// attribute as "" when the token set empties, tokens split on
// ASCII whitespace only, indexed access is live, contains()
// converts null/undefined like WebIDL, and replace() checks
// emptiness before whitespace.
func TestWPT866Phase6ClassList(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); }
function throws(label, name, fn) {
  try { fn(); } catch (e) {
    if (e && e.name === name) return;
    bad.push(label + ": threw " + (e && e.name)); return;
  }
  bad.push(label + ": did not throw");
}
var el = document.createElement("div");
el.setAttribute("class", "a");
el.classList.remove("a");
eq("emptied-keeps-attr", el.getAttribute("class"), "");
eq("emptied-length", el.classList.length, 0);
var el2 = document.createElement("div");
el2.classList.remove("a");
eq("absent-stays-absent", el2.getAttribute("class"), null);
var el3 = document.createElement("div");
el3.setAttribute("class", "a b");
eq("index0", el3.classList[0], "a");
eq("index1", el3.classList[1], "b");
el3.setAttribute("class", "c");
eq("index-after-setattr", el3.classList[0], "c");
eq("index-stale", el3.classList[1], undefined);
var cl = el3.classList;
cl.add("d");
eq("index-after-add", cl[1], "d");
cl.remove("c", "d");
eq("index-after-remove", cl[0], undefined);
var el4 = document.createElement("div");
el4.setAttribute("class", "null undefined");
eq("contains-null", el4.classList.contains(null), true);
eq("contains-undefined", el4.classList.contains(undefined), true);
eq("contains-missing", el4.classList.contains("x"), false);
throws("replace-empty-first", "SyntaxError", () => el4.classList.replace(" ", ""));
throws("replace-ws", "InvalidCharacterError", () => el4.classList.replace("a", " "));
// ASCII whitespace splitting: VT () is part of a token,
// NBSP too; TAB/LF/FF/CR/SPACE separate.
var el5 = document.createElement("div");
el5.setAttribute("class", "ab c");
eq("vt-token-count", el5.classList.length, 2);
eq("vt-token", el5.classList[0], "ab");
var host = document.getElementById("root");
var kid = document.createElement("span");
kid.setAttribute("class", "pq");
host.appendChild(kid);
eq("gebcn-vt-full", host.getElementsByClassName("pq").length, 1);
eq("gebcn-vt-part", host.getElementsByClassName("p").length, 0);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: selectors — invalid selectors throw SyntaxError
// DOMExceptions, namespace-qualified type/attribute selectors
// follow the DOM rules (specific prefixes are invalid, *| is any
// namespace, no prefix matches the local name), and identifier
// escapes handle EOF, NUL and non-ASCII characters per CSS
// Syntax.
func TestWPT866Phase6Selectors(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function throws(label, name, fn) {
  try { fn(); } catch (e) {
    if (e && e.name === name) return;
    bad.push(label + ": threw " + (e && e.name)); return;
  }
  bad.push(label + ": did not throw");
}
throws("qs-invalid", "SyntaxError", () => document.querySelector(" //MAIN MENU"));
throws("matches-invalid", "SyntaxError", () => document.body.matches(" //MAIN MENU"));
var domStr = '<?xml version="1.0"?>\n<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xml:lang="en" id="target"><dc:title></dc:title></cp:coreProperties>';
var xdoc = new DOMParser().parseFromString(domStr, "application/xml");
var target = xdoc.getElementById("target");
eq("ns-noprefix", xdoc.querySelector("coreProperties"), target);
eq("ns-star", xdoc.querySelector("*|coreProperties"), target);
eq("ns-case", xdoc.querySelector("coreproperties"), null);
throws("ns-prefix", "SyntaxError", () => xdoc.querySelector("cp|coreProperties"));
eq("ns-prefix-is", xdoc.querySelector(":is(cp|coreProperties)"), null);
eq("attr-noprefix", xdoc.querySelector("[lang]"), null);
eq("attr-star", xdoc.querySelector("[*|lang]"), target);
throws("attr-prefix", "SyntaxError", () => xdoc.querySelector("[xml|lang]"));
eq("attr-prefix-is", xdoc.querySelector(":is([xml|lang])"), null);
var h = document.createElementNS("urn:ns", "h");
eq("matches-star-ns", h.matches("*|h"), true);
eq("matches-plain-ns", h.matches("h"), true);
// Identifier escapes: a trailing backslash yields U+FFFD, an
// escaped NUL yields U+FFFD, and non-ASCII characters are
// identifier characters.
var host = document.getElementById("root");
var s1 = document.createElement("span");
s1.id = "eof�";
host.appendChild(s1);
eq("escape-eof", document.querySelector("#eof\\"), s1);
var s2 = document.createElement("span");
s2.id = " ";
host.appendChild(s2);
eq("escape-em-space", document.querySelector("# "), s2);
var s3 = document.createElement("span");
s3.id = "ab�c";
host.appendChild(s3);
eq("escape-nul", document.querySelector("#ab\\\u0000c"), s3);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: smaller inventory items — removeChild with a Document
// argument is a NotFoundError, Attr nodes have baseURI, Document
// objects expose the ParentNode element-children accessors,
// CharacterData nodes have element-sibling accessors,
// Element.prototype[Symbol.unscopables] lists the ChildNode /
// ParentNode methods, insertAdjacent* throw the spec's errors,
// and getElementById converts null/undefined like WebIDL.
func TestWPT866Phase6SmallItems(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"><p id="null"></p></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function throws(label, name, fn) {
  try { fn(); } catch (e) {
    if (e && e.name === name) return;
    bad.push(label + ": threw " + (e && e.name)); return;
  }
  bad.push(label + ": did not throw");
}
var div = document.createElement("div");
throws("removeChild-doc", "NotFoundError", () => div.removeChild(document));
var at = div.getAttributeNode("id");
div.setAttribute("id", "x");
at = div.getAttributeNode("id");
eq("attr-baseURI", at.baseURI, "about:blank");
eq("doc-children", document.children.length, 1);
eq("doc-childElementCount", document.childElementCount, 1);
eq("doc-firstElementChild", document.firstElementChild, document.documentElement);
eq("doc-lastElementChild", document.lastElementChild, document.documentElement);
var host = document.getElementById("root");
var t1 = document.createTextNode("t");
var mid = document.createElement("span");
host.appendChild(t1);
host.appendChild(mid);
eq("text-nextElementSibling", t1.nextElementSibling, mid);
eq("span-prevElementSibling", mid.previousElementSibling, document.getElementById("null"));
var c1 = document.createComment("c");
host.insertBefore(c1, mid);
eq("comment-nextElementSibling", c1.nextElementSibling, mid);
var un = Element.prototype[Symbol.unscopables];
eq("unscopables-before", un.before, true);
eq("unscopables-append", un.append, true);
eq("unscopables-remove", un.remove, true);
var target = document.createElement("div");
host.appendChild(target);
throws("adjacent-bad-object", "TypeError", () => target.insertAdjacentElement("afterbegin", document.doctype));
throws("adjacent-bad-position", "SyntaxError", () => target.insertAdjacentElement("heeeee", document.createElement("i")));
throws("adjacent-bad-position-text", "SyntaxError", () => target.insertAdjacentText("hoooo", "x"));
var rootEl = document.implementation.createHTMLDocument("t").documentElement;
throws("adjacent-doclevel", "HierarchyRequestError", () => rootEl.insertAdjacentElement("beforebegin", document.createElement("i")));
throws("adjacent-doclevel-text", "HierarchyRequestError", () => rootEl.insertAdjacentText("beforebegin", "x"));
eq("getElementById-null", document.getElementById(null), document.getElementById("null"));
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: Node.childNodes is one live NodeList per node (and
// per document): the same object on every access, reflecting
// later mutations through a held reference.
func TestWPT866Phase6ChildNodes(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
var el = document.createElement("p");
eq("identity", el.childNodes === el.childNodes, true);
var children = el.childNodes;
eq("empty-length", children.length, 0);
var c1 = document.createElement("p");
el.appendChild(c1);
eq("live-length", children.length, 1);
eq("live-item", children.item(0), c1);
eq("live-index", children[0], c1);
var c2 = document.createComment("c");
el.appendChild(c2);
eq("live-length-2", children.length, 2);
eq("live-item-2", children.item(1), c2);
eq("no-third", 2 in children, false);
eq("item-oob", children.item(2), null);
el.removeChild(c1);
eq("live-after-remove", children.length, 1);
eq("live-shift", children[0], c2);
el.textContent = "x";
eq("live-after-text", children.length, 1);
eq("live-text-kind", children[0].nodeType, 3);
eq("instanceof", children instanceof NodeList, true);
var frag = document.createDocumentFragment();
var fc = frag.childNodes;
frag.appendChild(document.createElement("i"));
eq("frag-live", fc.length, 1);
var dchildren = document.childNodes;
eq("doc-identity", document.childNodes === dchildren, true);
eq("doc-live", dchildren.length, 2);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6 (second batch): WebIDL argument handling for
// CharacterData and the node factories, ChildNode before/after
// with the context object among the arguments, prototype-level
// DocumentFragment.getElementById, Node.isConnected,
// Document.defaultView, document cloning keeping its content
// type, createHTMLDocument's verbatim title text node,
// Element.outerHTML, and getElementsByTagName("*") matching
// elements only.
func TestWPT866Phase6SmallItems2(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"><p id="x">hi</p><!--c--></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + a + " want " + b); }
function throws(label, name, fn){ try { fn(); bad.push(label + ": no throw"); } catch (e) { if (e.name !== name && !(name === "TypeError" && e instanceof TypeError)) bad.push(label + ": threw " + e.name); } }
var t1 = document.createTextNode("ab");
throws("appendData-arity", "TypeError", function(){ t1.appendData(); });
throws("substringData-arity", "TypeError", function(){ t1.substringData(); });
throws("insertData-arity", "TypeError", function(){ t1.insertData(0); });
t1.data = null;
eq("data-null", t1.data, "");
eq("createTextNode-null", document.createTextNode(null).data, "null");
eq("createTextNode-undefined", document.createTextNode(undefined).data, "undefined");
eq("createComment-null", document.createComment(null).data, "null");
var host = document.createElement("div");
var kid = document.createElement("i");
host.appendChild(kid);
kid.after("text", kid);
eq("after-self", host.innerHTML, "text<i></i>");
var host2 = document.createElement("div");
var kid2 = document.createElement("i");
host2.appendChild(kid2);
kid2.before(kid2, "text");
eq("before-self-first", host2.innerHTML, "<i></i>text");
var frag = document.createDocumentFragment();
var inner = document.createElement("b");
inner.id = "deep";
frag.appendChild(inner);
eq("frag-proto-type", typeof DocumentFragment.prototype.getElementById, "function");
eq("frag-proto-call", DocumentFragment.prototype.getElementById.call(frag, "deep"), inner);
var root = document.getElementById("root");
eq("connected-el", root.isConnected, true);
eq("connected-doc", document.isConnected, true);
var detached = document.createElement("span");
eq("detached-connected", detached.isConnected, false);
var orphanParent = document.createElement("div");
orphanParent.appendChild(detached);
eq("detached-subtree", detached.isConnected, false);
document.body.appendChild(orphanParent);
eq("attached-subtree", detached.isConnected, true);
var xdoc = document.implementation.createDocument(null, null, null);
eq("created-defaultView", xdoc.defaultView, null);
var xclone = xdoc.cloneNode(true);
eq("clone-contentType", xclone.contentType, "application/xml");
var hdoc = document.implementation.createHTMLDocument("");
var title = hdoc.querySelector("title");
eq("html-title-children", title.childNodes.length, 1);
eq("html-title-data", title.firstChild.data, "");
var hdoc2 = document.implementation.createHTMLDocument("a\rb");
eq("html-title-verbatim", hdoc2.querySelector("title").firstChild.data, "a\rb");
eq("html-title-null", document.implementation.createHTMLDocument(null).querySelector("title").firstChild.data, "null");
var victim = document.getElementById("x");
eq("outerHTML-get", victim.outerHTML, '<p id="x">hi</p>');
victim.outerHTML = "<div id='y'>new</div>";
eq("outerHTML-set-find", document.getElementById("y") !== null && document.getElementById("y").textContent, "new");
eq("outerHTML-set-old-gone", document.getElementById("x"), null);
var star = document.getElementById("root").getElementsByTagName("*");
var tags = [];
for (var i = 0; i < star.length; i++) tags.push(star[i].nodeType);
eq("star-elements-only", tags.join(","), "1");
bad.join("\n");
`, "wpt866-phase6b")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}

// Stage 6: createDocumentType's doctype is owned by the document
// whose implementation created it, and createDocument adopts a
// doctype instead of throwing WrongDocumentError.
func TestWPT866Phase6CreateDocument(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<!doctype html><div id="root"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function fmt(v){ if (v === null) return "null"; if (typeof v === "object") return "[" + (v.nodeName || "object") + "]"; return JSON.stringify(v); }
function eq(label, a, b){ if (a !== b) bad.push(label + ": got " + fmt(a) + " want " + fmt(b)); }
function ok(label, fn){ try { fn(); } catch (e) { bad.push(label + ": threw " + e.name + ": " + e.message); } }
// ownerDocument of a created doctype follows the implementation's
// document, for the main document and for a detached one alike.
var dt1 = document.implementation.createDocumentType("foo", "", "");
eq("cdt-owner-main", dt1.ownerDocument, document);
var htmlDoc = document.implementation.createHTMLDocument("t");
var dt2 = htmlDoc.implementation.createDocumentType("bar", "", "");
eq("cdt-owner-detached", dt2.ownerDocument, htmlDoc);
// createDocument takes a doctype that already belongs to a
// document (it is moved), and one created by another document's
// implementation.
ok("cdoc-fresh-doctype", function(){ document.implementation.createDocument(null, "foo", document.implementation.createDocumentType("foo", "", "")); });
ok("cdoc-used-doctype", function(){
  var dt = document.implementation.createDocumentType("bar", "", "");
  document.implementation.createDocument(null, null, dt);
  document.implementation.createDocument(null, null, dt);
});
ok("cdoc-foreign-doctype", function(){
  var other = document.implementation.createDocument(null, null, null);
  var dt = other.implementation.createDocumentType("baz", "", "");
  document.implementation.createDocument(null, null, dt);
});
var moved = null;
try { moved = document.implementation.createDocument(null, null, document.doctype); } catch (e) { bad.push("cdoc-moved: threw " + e.name); }
if (moved) eq("cdoc-moved-owner", moved.doctype.ownerDocument, moved);
// contentType follows the namespace argument, even with no root
// element.
eq("cdoc-ct-xhtml", document.implementation.createDocument("http://www.w3.org/1999/xhtml", "", null).contentType, "application/xhtml+xml");
eq("cdoc-ct-svg", document.implementation.createDocument("http://www.w3.org/2000/svg", "", null).contentType, "image/svg+xml");
eq("cdoc-ct-mathml", document.implementation.createDocument("http://www.w3.org/1998/Math/MathML", "", null).contentType, "application/xml");
eq("cdoc-ct-xml", document.implementation.createDocument(null, "foo", null).contentType, "application/xml");
// qualifiedName conversion: null is the empty string
// ([LegacyNullToEmptyString]); undefined becomes "undefined".
eq("cdoc-qname-null", document.implementation.createDocument(null, null, null).documentElement, null);
var und = document.implementation.createDocument(null, undefined, null);
eq("cdoc-qname-undefined", und.documentElement && und.documentElement.localName, "undefined");
// A non-DocumentType doctype argument is a TypeError.
var typeErr = false;
try { document.implementation.createDocument(null, null, false); } catch (e) { typeErr = e instanceof TypeError; }
eq("cdoc-doctype-typeerror", typeErr, true);
bad.join("\n");
`, "wpt866-phase6")
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if got != "" {
		t.Errorf("failures:\n%s", got)
	}
}
