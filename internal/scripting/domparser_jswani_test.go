//go:build asagao_js

package scripting

import "testing"

func TestDOMParserHTML(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString("<title>T</title><p>hi</p>", "text/html");
console.log(doc.contentType, doc.documentElement.tagName, doc.body.textContent, doc.title);
console.log(doc.createElement("x").namespaceURI);
console.log(doc instanceof XMLDocument, doc instanceof Document);`)
	want := "log: text/html HTML hi T|log: http://www.w3.org/1999/xhtml|log: false true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDOMParserXML(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString(
  '<?pi one?><root xmlns="urn:d" xmlns:p="urn:p"><p:child a="1"/></root>', "text/xml");
// Issue #907: parseFromString creates a Document, not an XMLDocument
// (HTML Standard); WPT asserts this too, so the expectation changed
// from true to false.
console.log(doc.contentType, doc instanceof XMLDocument);
console.log(doc.childNodes.length, doc.childNodes[0].nodeType, doc.childNodes[0].target);
var r = doc.documentElement;
console.log(r.tagName, r.namespaceURI, r.firstChild.tagName, r.firstChild.namespaceURI, r.firstChild.getAttribute("a"));
console.log(doc.createElement("x").namespaceURI);`)
	want := "log: text/xml false|log: 2 7 pi|log: root urn:d p:child urn:p 1|log: null"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDOMParserXHTML(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString("<html xmlns='http://www.w3.org/1999/xhtml'><body/></html>", "application/xhtml+xml");
console.log(doc.contentType, doc.createElement("x").namespaceURI, doc.documentElement.namespaceURI);`)
	want := "log: application/xhtml+xml http://www.w3.org/1999/xhtml http://www.w3.org/1999/xhtml"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDOMParserErrorDocument(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString("<root><unclosed>", "application/xml");
console.log(doc.documentElement.tagName, doc.documentElement.namespaceURI, doc.contentType);
var ok = false;
try { new DOMParser().parseFromString("<x/>", "text/plain"); } catch (e) { ok = e instanceof TypeError; }
console.log(ok);`)
	want := "log: parsererror http://www.mozilla.org/newlayout/xml/parsererror.xml application/xml|log: true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDOMParserImportNode(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString("<root><kid>text</kid></root>", "text/xml");
var el = document.importNode(doc.documentElement, true);
console.log(el.tagName, el.textContent, el.ownerDocument === document);
var el2 = doc.importNode(document.getElementById("main"), false);
console.log(el2.ownerDocument === doc, el2.tagName);`)
	want := "log: root text true|log: true div"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: a DOMParser document inherits the URL of the document
// associated with the DOMParser (the HTML Standard's parseFromString
// steps), for every supported type, including error documents.
func TestDOMParserDocumentURL(t *testing.T) {
	got := runJS(t, `
var types = ["text/html", "text/xml", "application/xml", "application/xhtml+xml", "image/svg+xml"];
var out = [];
for (var i = 0; i < types.length; i++) {
  var doc = new DOMParser().parseFromString("<html></html>", types[i]);
  out.push(doc.URL === document.URL && doc.documentURI === document.URL &&
           doc.baseURI === document.URL && doc.location === null);
}
var err = new DOMParser().parseFromString("<foo>", "text/xml");
out.push(err.URL === document.URL);
console.log(out.join(" "));`)
	want := "log: true true true true true true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: DOMParser documents use the Document interface, not
// XMLDocument (the HTML Standard creates a Document in
// parseFromString; WPT DOMParser-parseFromString-xml.html asserts
// "Should not be XMLDocument" for parsed and error documents alike).
func TestDOMParserNotXMLDocument(t *testing.T) {
	got := runJS(t, `
var types = ["text/xml", "application/xml", "application/xhtml+xml", "image/svg+xml"];
var out = [];
for (var i = 0; i < types.length; i++) {
  var doc = new DOMParser().parseFromString("<foo/>", types[i]);
  out.push(doc instanceof Document, doc instanceof XMLDocument);
  var err = new DOMParser().parseFromString("<foo>", types[i]);
  out.push(err instanceof XMLDocument);
}
console.log(out.join(" "));`)
	want := "log: true false false true false false true false false true false false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: Document.rootElement returns the document element when
// it is an SVG element, and null otherwise.
func TestDocumentRootElement(t *testing.T) {
	got := runJS(t, `
var svg = new DOMParser().parseFromString("<svg xmlns='http://www.w3.org/2000/svg'><rect/></svg>", "text/xml");
console.log(svg.rootElement === svg.documentElement, svg.rootElement.tagName);
var xml = new DOMParser().parseFromString("<foo/>", "text/xml");
console.log(xml.rootElement);
console.log(document.rootElement);`)
	want := "log: true svg|log: null|log: null"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907: a DOMParser HTML document exposes its style elements
// through document.styleSheets, as CSSStyleSheet objects with rules.
func TestDOMParserStyleSheets(t *testing.T) {
	got := runJS(t, `
var doc = new DOMParser().parseFromString(
  "<style>div { color: green; } p { color: red; }</style><style>a { color: blue; }</style>", "text/html");
console.log(doc.styleSheets.length);
console.log(doc.styleSheets[0] instanceof CSSStyleSheet, doc.styleSheets[0].cssRules.length);`)
	want := "log: 2|log: true 2"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
