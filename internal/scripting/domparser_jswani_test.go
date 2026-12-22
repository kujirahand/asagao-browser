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
console.log(doc.contentType, doc instanceof XMLDocument);
console.log(doc.childNodes.length, doc.childNodes[0].nodeType, doc.childNodes[0].target);
var r = doc.documentElement;
console.log(r.tagName, r.namespaceURI, r.firstChild.tagName, r.firstChild.namespaceURI, r.firstChild.getAttribute("a"));
console.log(doc.createElement("x").namespaceURI);`)
	want := "log: text/xml true|log: 2 7 pi|log: root urn:d p:child urn:p 1|log: null"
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
